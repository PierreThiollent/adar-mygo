package hosting

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

type gitlabCaches struct {
	limits   sync.Map // server to *requestCooldown
	users    sync.Map
	jobs     cache[[]shared.PullCheck]
	forks    cache[string]
	activity cache[gitlabFollowed]
}

type gitlabFollowed struct {
	key      string
	activity shared.PullActivity
	answered bool
}

type gitlabProvider struct {
	*apiClient
	at        shared.HostingRemote
	path, web string
	caches    *gitlabCaches
	viewer    func() *shared.GitlabUser
}

func (s *Service) gitlabFor(at shared.HostingRemote, servers []shared.HostingServer) (provider, error) {
	for _, server := range servers {
		if server.URL != at.Server {
			continue
		}
		token, err := s.gitlabToken(server.URL, server.Auth)
		if err != nil {
			return nil, err
		}
		api := s.gitlabClient(server.URL, token)
		name := at.Owner + "/" + at.Name
		return &gitlabProvider{
			apiClient: api,
			at:        at,
			path:      "/projects/" + url.PathEscape(name),
			web:       server.URL + "/" + name,
			caches:    &s.gitlab,
			viewer: func() *shared.GitlabUser {
				// Keep the list available even if the profile cannot be read.
				who, _ := s.gitlabWho(server.URL, api)
				return who
			},
		}, nil
	}
	return nil, nil
}

func (g *gitlabProvider) mr(n int) string { return fmt.Sprintf("%s/merge_requests/%d", g.path, n) }

func (g *gitlabProvider) pipeline(p object) *shared.GitlabPipeline {
	id, project := p.num("id"), p.num("project_id")
	if id == 0 {
		return nil
	}
	out := &shared.GitlabPipeline{Status: p.str("status"), Jobs: []shared.PullCheck{}}
	if project == 0 {
		return out
	}
	path := fmt.Sprintf("/projects/%d/pipelines/%d/jobs?per_page=100", project, id)
	key := g.base + path
	if jobs, ok := g.caches.jobs.get(key); ok {
		out.Jobs = jobs
		return out
	}
	b, err := g.get(path)
	if err != nil {
		return out
	}
	out.Jobs = shared.GitlabJobs(b)
	switch out.Status {
	case "success", "failed", "canceled", "skipped":
		g.caches.jobs.set(key, out.Jobs)
	}
	return out
}

func (g *gitlabProvider) fork(m object) *string {
	id := m.num("source_project_id")
	if id == 0 || id == m.num("target_project_id") {
		return nil
	}
	path := fmt.Sprintf("/projects/%d", id)
	if name, ok := g.caches.forks.get(g.base + path); ok {
		return &name
	}
	v, err := g.read(path)
	if err != nil {
		return nil
	}
	name := v.str("path_with_namespace")
	if name == "" {
		return nil
	}
	g.caches.forks.set(g.base+path, name)
	return &name
}

func (g *gitlabProvider) follow(m object, approvers []shared.GitlabUser, who *shared.GitlabUser) (gitlabFollowed, bool) {
	p := g.mr(m.num("iid"))
	names := []string{}
	for _, a := range approvers {
		names = append(names, a.Username)
	}
	slices.Sort(names)
	key := string(encoded([]any{m["updated_at"], m["sha"], m["user_notes_count"], m["detailed_merge_status"], names}))
	id := g.base + p
	if who != nil {
		id += "/" + who.Username
	}
	if v, ok := g.caches.activity.get(id); ok && v.key == key {
		return v, true
	}
	var f gitlabFollowed
	notes, err := g.get(p + "/notes?sort=desc&order_by=created_at&per_page=100")
	if err != nil {
		return f, false
	}
	commits, err := g.get(fmt.Sprintf("%s/commits?per_page=%d", p, shared.MaxActivityCommits+1))
	if err != nil {
		return f, false
	}
	versions, err := g.get(p + "/versions")
	if err != nil {
		return f, false
	}
	reviewers, err := g.optional(p + "/reviewers")
	if err != nil {
		return f, false
	}
	f.key = key
	answers := shared.GitlabActivityAnswers{
		Notes:    decoded(notes),
		Commits:  decoded(commits),
		Versions: decoded(versions),
	}
	f.activity = shared.GitlabActivity(answers, who, m.str("target_branch"))
	for _, v := range asList(reviewers) {
		r := asObject(v)
		if who != nil && strings.EqualFold(r.child("user").str("username"), who.Username) {
			switch r.str("state") {
			case "reviewed", "requested_changes", "approved":
				f.answered = true
			}
			break
		}
	}
	g.caches.activity.set(id, f)
	return f, true
}

func (g *gitlabProvider) detailed(m object, who *shared.GitlabUser) (shared.PullRequest, bool) {
	path := g.mr(m.num("iid"))
	if full, err := g.read(path); err == nil {
		m = full
	}
	extra := shared.GitlabExtra{Pipeline: g.pipeline(m.child("head_pipeline")), Fork: g.fork(m)}
	if b, err := g.get(path + "/approvals"); err == nil {
		extra.Approvers = shared.GitlabApprovers(b)
	}
	pr, ok := shared.GitlabPull(encoded(m), who, extra, g.web)
	if ok && (pr.State == "open" || pr.State == "draft") {
		if f, ok := g.follow(m, extra.Approvers, who); ok {
			pr.Activity = &f.activity
			pr.ReviewRequested = pr.ReviewRequested && !f.answered
		}
	}
	return pr, ok
}

func (g *gitlabProvider) list() (*shared.RepoPullRequests, error) {
	project, err := g.get(g.path)
	if err != nil {
		return nil, err
	}
	p := asObject(decoded(project))
	permissions := p.child("permissions")
	access := max(permissions.child("project_access").num("access_level"), permissions.child("group_access").num("access_level"))
	_, known := p["permissions"]
	out := &shared.RepoPullRequests{
		Provider:         g.at.Provider,
		Host:             serverHost(g.at.Server),
		Owner:            g.at.Owner,
		Name:             g.at.Name,
		Remote:           g.at.Remote,
		WebURL:           g.web,
		DefaultBranch:    cmp.Or(p.str("default_branch"), "main"),
		MergeMethods:     shared.GitlabMergeMethods(project),
		CanMerge:         !known || access >= 30,
		ReportsConflicts: true,
		MergeChecks:      true,
		Pulls:            []shared.PullRequest{},
	}
	who := g.viewer()
	if who != nil {
		out.Viewer = who.Username
	}
	for _, state := range []struct {
		name  string
		count int
	}{{"opened", 50}, {"merged", 20}, {"closed", 10}} {
		b, err := g.get(fmt.Sprintf("%s/merge_requests?state=%s&order_by=updated_at&sort=desc&per_page=%d", g.path, state.name, state.count))
		if err != nil {
			return nil, err
		}
		list := asList(decoded(b))
		pulls := make([]shared.PullRequest, len(list))
		parallel(len(list), 6, func(i int) {
			if state.name == "opened" && i < 30 {
				pulls[i], _ = g.detailed(asObject(list[i]), who)
			} else {
				pulls[i], _ = shared.GitlabPull(encoded(list[i]), who, shared.GitlabExtra{}, g.web)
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

func (g *gitlabProvider) commits(n int) ([]shared.PullCommit, error) {
	b, err := g.get(g.mr(n) + "/commits?per_page=100")
	if err != nil {
		return nil, err
	}
	return shared.GitlabCommits(b), nil
}

func (g *gitlabProvider) create(o shared.CreatePullOptions) (shared.PullRequest, error) {
	if o.Draft {
		o.Title = "Draft: " + o.Title
	}
	b, err := g.json("POST", g.path+"/merge_requests", object{
		"source_branch":        o.Head,
		"target_branch":        o.Base,
		"title":                o.Title,
		"description":          o.Body,
		"remove_source_branch": false,
	})
	if err != nil {
		return shared.PullRequest{}, err
	}
	pr, ok := shared.GitlabPull(b, g.viewer(), shared.GitlabExtra{}, g.web)
	if !ok {
		return pr, hostingError(shared.CodeUnknown, "GitLab created the merge request but its answer could not be read")
	}
	return pr, nil
}

func (g *gitlabProvider) merge(n int, o shared.MergePullOptions) error {
	mr, err := g.read(g.mr(n))
	if err != nil {
		return err
	}
	sha := mr.str("sha")
	if !shared.SameCommit(sha, o.HeadSHA) {
		return changedSinceLooked("GitLab", "merge request")
	}
	project, err := g.get(g.path)
	if err != nil {
		return err
	}
	if !slices.Contains(shared.GitlabMergeMethods(project), o.Method) {
		return invalid("This project does not allow merging that way")
	}
	return g.send("PUT", g.mr(n)+"/merge", object{"sha": sha, "squash": o.Method == "squash", "should_remove_source_branch": false})
}

func (g *gitlabProvider) source(n int) (pullSource, error) {
	m, err := g.read(g.mr(n))
	if err != nil {
		return pullSource{}, err
	}
	src := pullSource{head: m.str("source_branch")}
	if m.num("source_project_id") != m.num("target_project_id") {
		src.from = g.at.Remote
		src.ref = fmt.Sprintf("refs/merge-requests/%d/head", n)
	}
	return src, nil
}

func (g *gitlabProvider) mergeChecks(n int) (*shared.MergeChecks, error) {
	b, err := g.get(g.mr(n))
	if err != nil {
		return nil, err
	}
	return new(shared.GitlabMergeChecks(b)), nil
}

func (g *gitlabProvider) protectedBranches() ([]string, bool, error) {
	b, err := g.get(g.path + "/protected_branches?per_page=100")
	if err != nil {
		return nil, false, unlessRefused(err)
	}
	return shared.GitlabProtected(b), true, nil
}
