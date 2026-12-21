package hosting

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

type bitbucketProvider struct {
	*apiClient
	at                                   shared.HostingRemote
	cloud                                bool
	path, pulls, web, project, remoteURL string
	caches                               *bitbucketCaches
	viewer                               func() *shared.CloudViewer
}

func (s *Service) bitbucketFor(r repository, settings shared.AppSettings) (provider, error) {
	cloud := r.Provider == shared.HostingProviderBitbucketCloud
	email := ""
	if cloud {
		if settings.BitbucketAuth == "" {
			return nil, nil
		}
		email = settings.BitbucketEmail
	} else if !slices.ContainsFunc(settings.BitbucketServers, func(v shared.HostingServer) bool { return v.URL == r.Server }) {
		return nil, nil
	}
	api, err := s.bbClient(r.Server, email, "")
	if err != nil {
		return nil, err
	}
	b := &bitbucketProvider{
		apiClient: api,
		at:        r.HostingRemote,
		cloud:     cloud,
		caches:    &s.bb,
		remoteURL: r.remoteURL,
		viewer: func() *shared.CloudViewer {
			// A missing profile does not prevent reading pull requests.
			who, _ := s.bbWho(api, r.Server, email)
			return who
		},
	}
	name := url.PathEscape(r.Name)
	if cloud {
		b.path = "/repositories/" + url.PathEscape(r.Owner) + "/" + name
		b.web = "https://bitbucket.org/" + r.Owner + "/" + r.Name
		b.pulls = b.path + "/pullrequests"
	} else {
		b.project = strings.ToUpper(r.Owner)
		if strings.HasPrefix(r.Owner, "~") {
			b.project = r.Owner
		}
		path := "/projects/" + url.PathEscape(b.project) + "/repos/" + name
		b.path = "/rest/api/1.0" + path
		b.web = r.Server + path
		b.pulls = b.path + "/pull-requests"
		if strings.HasPrefix(b.project, "~") {
			b.web = r.Server + "/users/" + url.PathEscape(strings.ToLower(b.project[1:])) + "/repos/" + name
		}
	}
	return b, nil
}

func (b *bitbucketProvider) pull(n int) string { return fmt.Sprintf("%s/%d", b.pulls, n) }

func pageValues(page object) []map[string]any {
	values := []map[string]any{}
	for _, v := range page.list("values") {
		if item := asObject(v); item != nil {
			values = append(values, item)
		}
	}
	return values
}

// Cloud pages link to the next URL; Data Center returns an offset instead.
func (b *bitbucketProvider) values(path string, limit int) ([]map[string]any, error) {
	var out []map[string]any
	first := path
	if !b.cloud {
		first += "?limit=100&start=0"
	}
	err := b.pages(first, limit, func(r apiResponse) (string, error) {
		page := asObject(decoded(r.json))
		out = append(out, pageValues(page)...)
		if b.cloud {
			return page.str("next"), nil
		}
		if _, ok := page["nextPageStart"].(float64); ok && page["isLastPage"] == false {
			return fmt.Sprintf("%s?limit=100&start=%d", path, page.num("nextPageStart")), nil
		}
		return "", nil
	})
	return out, err
}

func (b *bitbucketProvider) permission() string {
	q := url.QueryEscape(`repository.full_name="` + b.at.Owner + "/" + b.at.Name + `"`)
	page, err := b.read("/user/permissions/repositories?q=" + q)
	if err != nil {
		return ""
	}
	values := pageValues(page)
	if len(values) == 0 {
		return ""
	}
	return object(values[0]).str("permission")
}

func (b *bitbucketProvider) head(pr object) string {
	if b.cloud {
		return pr.child("source").child("commit").str("hash")
	}
	return pr.child("fromRef").str("latestCommit")
}

func (b *bitbucketProvider) builds(pr object) []shared.PullCheck {
	sha := strings.ToLower(b.head(pr))
	key := b.base + b.path + "@" + sha
	if runs, ok := b.caches.builds.get(key); ok {
		return runs
	}
	path := b.pull(pr.num("id")) + "/statuses?pagelen=50"
	if !b.cloud {
		if !commitID.MatchString(sha) {
			return []shared.PullCheck{}
		}
		path = "/rest/build-status/1.0/commits/" + sha
	}
	data, err := b.get(path)
	if err != nil {
		return []shared.PullCheck{}
	}
	runs := shared.BuildRuns(data)
	if sha != "" && !slices.ContainsFunc(runs, func(r shared.PullCheck) bool { return r.State == "running" }) {
		b.caches.builds.set(key, runs)
	}
	return runs
}

func viewerName(who *shared.CloudViewer) string {
	if who == nil {
		return ""
	}
	return who.Name
}

func (b *bitbucketProvider) activity(pr object, who *shared.CloudViewer) *shared.PullActivity {
	p := b.pull(pr.num("id"))
	key := b.base + p + string(encoded([]any{
		who, pr["updated_on"], pr["updatedDate"], pr["comment_count"],
		pr["version"], b.head(pr), pr["participants"], pr["reviewers"],
	}))
	if v, ok := b.caches.activity.get(key); ok {
		return &v
	}
	path, limit, param := p+"/activities", 1, "limit"
	if b.cloud {
		path, limit, param = p+"/activity?pagelen=50", 2, "pagelen"
	}
	events, err := b.values(path, limit)
	if err != nil {
		return nil
	}
	commits, err := b.read(fmt.Sprintf("%s/commits?%s=%d", p, param, shared.MaxActivityCommits+1))
	if err != nil {
		return nil
	}
	var a shared.PullActivity
	if b.cloud {
		a = shared.CloudActivity(events, pageValues(commits), who, pr.child("destination").child("branch").str("name"), shared.MaxActivityCommits)
	} else {
		a = shared.ServerActivity(events, pageValues(commits), viewerName(who), pr.child("toRef").str("displayId"), shared.MaxActivityCommits)
	}
	b.caches.activity.set(key, a)
	return &a
}

func (b *bitbucketProvider) mapped(m object, who *shared.CloudViewer, detail bool) (shared.PullRequest, bool) {
	var runs []shared.PullCheck
	if detail {
		if b.cloud {
			path := b.pull(m.num("id"))
			key := b.base + path + "@" + m.str("updated_on")
			if full, ok := b.caches.pulls.get(key); ok {
				m = full
			} else if full, err := b.read(path); err == nil {
				m = full
				b.caches.pulls.set(key, m)
			}
		}
		runs = b.builds(m)
	}
	var pr shared.PullRequest
	var ok bool
	if b.cloud {
		pr, ok = shared.CloudPull(encoded(m), who, runs)
	} else {
		pr, ok = shared.ServerPull(encoded(m), viewerName(who), runs, b.web)
	}
	if ok && detail && (pr.State == "open" || pr.State == "draft") {
		pr.Activity = b.activity(m, who)
	}
	return pr, ok
}

func (b *bitbucketProvider) strategies() shared.BitbucketMergeMethods {
	data, _ := b.get(b.path + "/settings/pull-requests")
	return shared.ServerMergeMethods(data)
}

func (b *bitbucketProvider) list() (*shared.RepoPullRequests, error) {
	who := b.viewer()
	out := &shared.RepoPullRequests{
		Provider:         b.at.Provider,
		Host:             serverHost(b.base),
		Owner:            b.at.Owner,
		Name:             b.at.Name,
		Remote:           b.at.Remote,
		WebURL:           b.web,
		Viewer:           viewerName(who),
		CanMerge:         true,
		ReportsConflicts: !b.cloud,
		MergeChecks:      !b.cloud,
		Pulls:            []shared.PullRequest{},
	}
	filters := []string{"OPEN&limit=50", "MERGED&order=NEWEST&limit=20", "DECLINED&order=NEWEST&limit=10"}
	if b.cloud {
		repo, err := b.read(b.path)
		if err != nil {
			return nil, err
		}
		out.Host = "bitbucket.org"
		out.DefaultBranch = cmp.Or(repo.child("mainbranch").str("name"), "main")
		perm := b.permission()
		out.CanMerge = perm == "" || perm == "admin" || perm == "write"
		filters = []string{"OPEN&pagelen=50", "MERGED&state=DECLINED&state=SUPERSEDED&sort=-updated_on&pagelen=30"}
	} else {
		def, _ := b.read(b.path + "/default-branch")
		out.DefaultBranch = cmp.Or(def.str("displayId"), "main")
		out.MergeMethods = b.strategies().Methods
	}
	for i, filter := range filters {
		page, err := b.read(b.pulls + "?state=" + filter)
		if err != nil {
			return nil, err
		}
		values := pageValues(page)
		if i == 0 && b.cloud {
			var branch object
			for _, v := range values {
				dest := object(v).child("destination").child("branch")
				if dest.str("name") == out.DefaultBranch {
					branch = dest
					break
				}
			}
			out.MergeMethods = shared.CloudMergeMethods(encoded(branch)).Methods
		}
		pulls := make([]shared.PullRequest, len(values))
		parallel(len(values), 6, func(j int) {
			// Cloud requires an additional request per pull to include reviewers.
			detail := i == 0 && (!b.cloud || j < 30)
			if pr, ok := b.mapped(values[j], who, detail); ok {
				pulls[j] = pr
			}
		})
		for _, pr := range pulls {
			if pr.Number != 0 {
				out.Pulls = append(out.Pulls, pr)
			}
		}
	}
	return out, nil
}

func (b *bitbucketProvider) commits(n int) ([]shared.PullCommit, error) {
	suffix := "/commits?limit=100"
	if b.cloud {
		suffix = "/commits?pagelen=100"
	}
	data, err := b.get(b.pull(n) + suffix)
	if err != nil {
		return nil, err
	}
	if b.cloud {
		return shared.CloudCommits(data), nil
	}
	return shared.ServerCommits(data), nil
}

func (b *bitbucketProvider) create(o shared.CreatePullOptions) (shared.PullRequest, error) {
	body := object{"title": o.Title, "description": o.Body}
	if b.cloud {
		body["source"] = object{"branch": object{"name": o.Head}}
		body["destination"] = object{"branch": object{"name": o.Base}}
		body["draft"], body["close_source_branch"] = o.Draft, false
	} else {
		repo := object{"slug": b.at.Name, "project": object{"key": b.project}}
		ref := func(branch string) object { return object{"id": "refs/heads/" + branch, "repository": repo} }
		body["fromRef"], body["toRef"] = ref(o.Head), ref(o.Base)
		if o.Draft {
			body["draft"] = true
		}
	}
	data, err := b.json("POST", b.pulls, body)
	if err != nil {
		return shared.PullRequest{}, err
	}
	pr, ok := b.mapped(asObject(decoded(data)), b.viewer(), false)
	if !ok {
		return pr, hostingError(shared.CodeUnknown, "Bitbucket created the pull request but its answer could not be read")
	}
	return pr, nil
}

func (b *bitbucketProvider) merge(n int, o shared.MergePullOptions) error {
	pr, err := b.read(b.pull(n))
	if err != nil {
		return err
	}
	if !shared.SameCommit(b.head(pr), o.HeadSHA) {
		return changedSinceLooked("Bitbucket", "pull request")
	}
	var methods shared.BitbucketMergeMethods
	if b.cloud {
		methods = shared.CloudMergeMethods(encoded(pr.child("destination")["branch"]))
	} else {
		methods = b.strategies()
	}
	id := methods.IDs[o.Method]
	if id == "" {
		return invalid("This repository does not allow merging that way")
	}
	path := b.pull(n) + "/merge"
	if !b.cloud {
		version := -1
		if _, ok := pr["version"].(float64); ok {
			version = pr.num("version")
		}
		return b.send("POST", fmt.Sprintf("%s?version=%d", path, version), object{"strategyId": id})
	}
	res, err := b.call("POST", path, object{"merge_strategy": id, "close_source_branch": false})
	if err != nil || res.status != 202 {
		return err
	}
	task := res.headers.Get("Location")
	if task == "" {
		return nil
	}
	for until := time.Now().Add(time.Minute); time.Now().Before(until); {
		time.Sleep(time.Second)
		status, err := b.read(task)
		if err != nil {
			return err
		}
		switch status.str("task_status") {
		case "SUCCESS":
			return nil
		case "FAILED", "ERROR":
			return hostingError(shared.CodeUnknown, "Bitbucket could not merge the pull request")
		}
	}
	return hostingError(shared.CodeNetwork, "Bitbucket is still merging the pull request. Check it on Bitbucket in a moment.")
}

func (b *bitbucketProvider) source(n int) (pullSource, error) {
	pr, err := b.read(b.pull(n))
	if err != nil {
		return pullSource{}, err
	}
	if b.cloud {
		from := pr.child("source")
		src := pullSource{head: from.child("branch").str("name")}
		fork, base := from.child("repository").str("full_name"), pr.child("destination").child("repository").str("full_name")
		if fork != "" && base != "" && fork != base {
			address, ok := CloudForkURL(b.remoteURL, fork)
			if !ok {
				return src, invalid("The fork cannot be fetched")
			}
			src.from, src.ref = address, "refs/heads/"+src.head
		}
		return src, nil
	}
	key := func(ref object) string {
		r := ref.child("repository")
		return r.child("project").str("key") + "/" + r.str("slug")
	}
	from := pr.child("fromRef")
	src := pullSource{head: from.str("displayId")}
	if !strings.EqualFold(key(from), key(pr.child("toRef"))) {
		src.from = b.at.Remote
		src.ref = fmt.Sprintf("refs/pull-requests/%d/from", n)
	}
	return src, nil
}

func (b *bitbucketProvider) mergeChecks(n int) (*shared.MergeChecks, error) {
	if b.cloud {
		return nil, nil
	}
	data, err := b.get(b.pull(n) + "/merge")
	if err != nil {
		return nil, err
	}
	return new(shared.ServerMergeChecks(data)), nil
}

// Bitbucket restricts branch rules to admins. A refusal means unknown,
// not an empty set of protected branches.
func (b *bitbucketProvider) protectedBranches() ([]string, bool, error) {
	path := "/rest/branch-permissions/2.0" + strings.TrimPrefix(b.path, "/rest/api/1.0") + "/restrictions?limit=100"
	if b.cloud {
		if p := b.permission(); p != "" && p != "admin" {
			return nil, false, nil
		}
		path = b.path + "/branch-restrictions?pagelen=100"
	}
	data, err := b.get(path)
	if err != nil {
		var e *shared.AdarError
		if errors.As(err, &e) && e.Code == shared.CodeAuthFailed {
			return nil, false, nil
		}
		return nil, false, unlessRefused(err)
	}
	if b.cloud {
		return shared.CloudProtected(data), true, nil
	}
	return shared.ServerProtected(data), true, nil
}
