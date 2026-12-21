package hosting

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

type azureProvider struct {
	*apiClient
	at                 shared.HostingRemote
	project, path, web string
	viewer             func() *shared.AzureUser
	activity           *cache[azureActivity]
}

type azureActivity struct {
	at    time.Time
	value shared.PullActivity
}

func (s *Service) azureFor(at shared.HostingRemote, orgs []shared.AzureOrganization) (provider, error) {
	enabled := slices.ContainsFunc(orgs, func(org shared.AzureOrganization) bool { return org.URL == at.Server })
	if !enabled || !azureOrg.MatchString(at.Server) {
		return nil, nil
	}
	api, err := s.azureClient(at.Server, "")
	if err != nil {
		return nil, err
	}
	project := "/" + url.PathEscape(at.Owner)
	name := url.PathEscape(at.Name)
	return &azureProvider{
		apiClient: api,
		at:        at,
		project:   project,
		path:      project + "/_apis/git/repositories/" + name,
		web:       at.Server + project + "/_git/" + name,
		activity:  &s.azure.activity,
		viewer: func() *shared.AzureUser {
			// Reading a pull request does not require the user's profile.
			user, _ := s.azureWho(api)
			return user
		},
	}, nil
}

func versioned(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + "api-version=" + shared.AzureAPIVersion
}

func (a *azureProvider) pull(n int) string {
	return versioned(fmt.Sprintf("%s/pullrequests/%d", a.path, n))
}

func (a *azureProvider) resource(n int, suffix string) string {
	return versioned(fmt.Sprintf("%s/pullRequests/%d/%s", a.path, n, suffix))
}

func (a *azureProvider) repository() (shared.AzureRepo, error) {
	data, err := a.get(versioned(a.path))
	if err != nil {
		return shared.AzureRepo{}, err
	}
	repo, ok := shared.AzureRepoOf(data)
	if !ok {
		msg := "Azure DevOps: " + a.at.Owner + "/" + a.at.Name + " was not found, or this token has no access to it"
		return repo, hostingError(shared.CodeNotFound, msg)
	}
	return repo, nil
}

func (a *azureProvider) configurations() (json.RawMessage, error) {
	return a.get(versioned(a.project + "/_apis/policy/configurations"))
}

// Evaluations are preview-only. A missing policy response must not hide a pull request.
func (a *azureProvider) evaluations(repo shared.AzureRepo, n int) json.RawMessage {
	id := fmt.Sprintf("vstfs:///CodeReview/CodeReviewId/%s/%d", repo.ProjectID, n)
	path := a.project + "/_apis/policy/evaluations?artifactId=" + url.QueryEscape(id)
	data, _ := a.get(versioned(path) + "-preview.1")
	return data
}

func azureHead(pr object) string {
	return pr.child("lastMergeSourceCommit").str("commitId")
}

// A push or a vote invalidates the activity immediately. New comments have no
// marker on the list response, so refresh at least every five minutes.
func (a *azureProvider) followed(pr object, who *shared.AzureUser) *shared.PullActivity {
	n := pr.num("pullRequestId")
	key := a.base + a.pull(n) + string(encoded([]any{who, azureHead(pr), pr["reviewers"]}))
	if hit, ok := a.activity.get(key); ok && time.Since(hit.at) < 5*time.Minute {
		return &hit.value
	}
	threads, err := a.get(a.resource(n, "threads"))
	if err != nil {
		return nil
	}
	iterations, err := a.get(a.resource(n, "iterations"))
	if err != nil {
		return nil
	}
	limit := shared.MaxActivityCommits
	commits, err := a.get(a.resource(n, fmt.Sprintf("commits?$top=%d", limit+1)))
	if err != nil {
		return nil
	}
	base := strings.TrimPrefix(pr.str("targetRefName"), "refs/heads/")
	activity := shared.AzureActivity(decoded(threads), decoded(iterations), decoded(commits), who, base, limit)
	a.activity.set(key, azureActivity{time.Now(), activity})
	return &activity
}

func azureUserID(user *shared.AzureUser) string {
	if user == nil {
		return ""
	}
	return user.ID
}

func (a *azureProvider) mapped(m object, repo shared.AzureRepo, who *shared.AzureUser, detailed bool) shared.PullRequest {
	var extra shared.AzureExtra
	if detailed {
		n := m.num("pullRequestId")
		// Status visibility is independent of permission to read the pull request.
		statuses, _ := a.get(a.resource(n, "statuses"))
		extra.Evaluations = a.evaluations(repo, n)
		extra.Checks = shared.AzureChecks(statuses, extra.Evaluations, a.base+a.project+"/_build/results")
	}
	pr, ok := shared.AzurePull(encoded(m), azureUserID(who), extra, a.web)
	if !ok {
		return shared.PullRequest{}
	}
	if detailed && (pr.State == "open" || pr.State == "draft") {
		pr.Activity = a.followed(m, who)
	}
	return pr
}

func (a *azureProvider) list() (*shared.RepoPullRequests, error) {
	repo, err := a.repository()
	if err != nil {
		return nil, err
	}
	// Use Azure's default merge methods when branch policies are not visible.
	configs, _ := a.configurations()
	out := &shared.RepoPullRequests{
		Provider:         a.at.Provider,
		Host:             "dev.azure.com",
		Owner:            a.at.Owner,
		Name:             a.at.Name,
		Remote:           a.at.Remote,
		WebURL:           a.web,
		DefaultBranch:    repo.DefaultBranch,
		MergeMethods:     shared.AzureMergeMethods(configs, repo.ID, repo.DefaultBranch),
		CanMerge:         true,
		ReportsConflicts: true,
		MergeChecks:      true,
		Pulls:            []shared.PullRequest{},
	}
	who := a.viewer()
	if who != nil {
		out.Viewer = who.Login
	}
	for _, filter := range []string{"active&$top=50", "completed&$top=20", "abandoned&$top=10"} {
		page, err := a.read(versioned(a.path + "/pullrequests?searchCriteria.status=" + filter))
		if err != nil {
			return nil, err
		}
		values := page.list("value")
		pulls := make([]shared.PullRequest, len(values))
		parallel(len(values), 6, func(i int) {
			detailed := i < 30 && strings.HasPrefix(filter, "active")
			pulls[i] = a.mapped(asObject(values[i]), repo, who, detailed)
		})
		for _, pr := range pulls {
			if pr.Number != 0 {
				out.Pulls = append(out.Pulls, pr)
			}
		}
	}
	return out, nil
}

func (a *azureProvider) commits(n int) ([]shared.PullCommit, error) {
	data, err := a.get(a.resource(n, "commits?$top=100"))
	if err != nil {
		return nil, err
	}
	return shared.AzureCommits(data), nil
}

func (a *azureProvider) create(opts shared.CreatePullOptions) (shared.PullRequest, error) {
	data, err := a.json("POST", versioned(a.path+"/pullrequests"), object{
		"sourceRefName": "refs/heads/" + opts.Head,
		"targetRefName": "refs/heads/" + opts.Base,
		"title":         opts.Title,
		"description":   opts.Body,
		"isDraft":       opts.Draft,
	})
	if err != nil {
		return shared.PullRequest{}, err
	}
	pr, ok := shared.AzurePull(data, azureUserID(a.viewer()), shared.AzureExtra{}, a.web)
	if !ok {
		return pr, hostingError(shared.CodeUnknown, "Azure DevOps created the pull request but its answer could not be read")
	}
	return pr, nil
}

func (a *azureProvider) current(n int, commit string) (object, error) {
	pr, err := a.read(a.pull(n))
	if err != nil {
		return nil, err
	}
	if !shared.SameCommit(azureHead(pr), commit) {
		return nil, changedSinceLooked("Azure DevOps", "pull request")
	}
	return pr, nil
}

func (a *azureProvider) merge(n int, opts shared.MergePullOptions) error {
	strategy := shared.AzureMergeStrategy[opts.Method]
	if strategy == "" {
		return invalid("Azure DevOps does not complete pull requests by fast-forwarding")
	}
	pr, err := a.current(n, opts.HeadSHA)
	if err != nil {
		return err
	}
	// The server also checks the commit in case a push races this request.
	err = a.send("PATCH", a.pull(n), object{
		"status":                "completed",
		"lastMergeSourceCommit": object{"commitId": azureHead(pr)},
		"completionOptions":     object{"mergeStrategy": strategy, "deleteSourceBranch": false},
	})
	if err != nil {
		return err
	}
	return a.waitForMerge(n)
}

func (a *azureProvider) waitForMerge(n int) error {
	until := time.Now().Add(time.Minute)
	for time.Now().Before(until) {
		pr, err := a.read(a.pull(n))
		if err != nil {
			return err
		}
		if pr.str("status") == "completed" {
			return nil
		}
		switch pr.str("mergeStatus") {
		case "conflicts":
			return invalid("Azure DevOps could not complete it: it conflicts with the target branch")
		case "rejectedByPolicy", "failure":
			msg := "Azure DevOps could not complete it"
			if reason := pr.str("mergeFailureMessage"); reason != "" {
				msg += ": " + a.redact(reason)
			}
			return hostingError(shared.CodeUnknown, msg)
		}
		time.Sleep(time.Second)
	}
	return hostingError(shared.CodeNetwork, "Azure DevOps is still completing the pull request. Check it on Azure DevOps in a moment.")
}

func azureForkHost(host string) bool {
	host = strings.ToLower(host)
	return host == "dev.azure.com" || strings.HasSuffix(host, ".visualstudio.com")
}

func (a *azureProvider) source(n int) (pullSource, error) {
	pr, err := a.read(a.pull(n))
	if err != nil {
		return pullSource{}, err
	}
	src := pullSource{head: strings.TrimPrefix(pr.str("sourceRefName"), "refs/heads/")}
	fork := pr.child("forkSource").child("repository")
	if fork.str("name") == "" {
		return src, nil
	}
	u, err := url.Parse(fork.str("remoteUrl"))
	if err != nil || !u.IsAbs() {
		return src, invalid("Azure DevOps did not say where the fork is")
	}
	if u.Scheme != "https" || !azureForkHost(u.Hostname()) {
		return src, invalid("The fork is not on Azure DevOps")
	}
	u.User = nil
	src.from = u.String()
	src.ref = "refs/heads/" + src.head
	return src, nil
}

func (a *azureProvider) mergeChecks(n int) (*shared.MergeChecks, error) {
	data, err := a.get(a.pull(n))
	if err != nil {
		return nil, err
	}
	repo, err := a.repository()
	if err != nil {
		return nil, err
	}
	return new(shared.AzureMergeChecks(data, a.evaluations(repo, n))), nil
}

func (a *azureProvider) protectedBranches() ([]string, bool, error) {
	repo, err := a.repository()
	if err != nil {
		return nil, false, err
	}
	data, err := a.configurations()
	if err != nil {
		return nil, false, unlessRefused(err)
	}
	return shared.AzureProtected(data, repo.ID), true, nil
}
