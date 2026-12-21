package main

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"golang.org/x/text/unicode/norm"
)

var (
	reflogTarget      = regexp.MustCompile(`moving (?:from .+ )?to (.+)$`)
	reflogHash        = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	combiningMarks    = regexp.MustCompile(`[\x{0300}-\x{036f}]`)
	recoverySeparator = regexp.MustCompile(`[^a-z0-9]+`)
)

// groupTitle summarises how commits were lost.
func groupTitle(g shared.LostGroup) string {
	n := len(g.Commits)
	commits := pluralize(n, "commit", "commits")
	branch := derefString(g.Branch)
	switch g.Kind {
	case "reset":
		return cmp.Or(branch, "HEAD") + " moved back " + commits
	case "deleted":
		return branch + " was deleted with " + commits
	case "detached":
		return commits + " made on a detached HEAD"
	case "rewritten":
		if n == 1 {
			return "An old version of a commit you rewrote"
		}
		return fmt.Sprintf("%d old versions of commits you rewrote", n)
	default:
		return commits + " left behind"
	}
}

// groupDetail describes the move that left commits behind.
func groupDetail(g shared.LostGroup) string {
	target := moveTarget(g.Move)
	var from string
	if len(g.Commits) > 0 {
		from = reflogShort(g.Commits[0].SHA)
	}
	switch g.Kind {
	case "reset":
		text := "From " + from + " to " + reflogShort(derefString(g.To))
		if target != "" && !reflogHash.MatchString(target) {
			text += " (reset to " + target + ")"
		}
		return text
	case "deleted":
		text := "Its last commit, " + from + ", was checked out before you left it"
		if target != "" {
			text += " for " + target
		}
		return text
	case "detached":
		if target != "" {
			return "Then you checked out " + target
		}
		return "No branch was checked out"
	case "rewritten":
		if strings.Contains(g.Move, "amend") {
			return "Amended: the new version is on the branch"
		}
		return "Rebased: the new versions are on the branch"
	default:
		return cmp.Or(g.Move, "No reflog says what left it behind")
	}
}

func reflogShort(sha string) string {
	return sha[:min(7, len(sha))]
}

// moveTarget extracts the checkout destination.
func moveTarget(move string) string {
	match := reflogTarget.FindStringSubmatch(move)
	if match == nil {
		return ""
	}
	return strings.TrimPrefix(match[1], "refs/heads/")
}

// moveDetail describes a move without repeating the subject.
func moveDetail(m shared.ReflogEntry) string {
	if m.Detail != m.Subject {
		return m.Detail
	}
	switch m.Kind {
	case "commit":
		return "new commit"
	case "amend":
		return "amended"
	case "cherry-pick":
		return "picked"
	case "revert":
		return "reverted"
	}
	return m.Detail
}

// keptText describes remaining reflog retention.
func keptText(days *int) string {
	switch {
	case days == nil:
		return ""
	case *days <= 0:
		return "git may forget them at its next cleanup"
	case *days == 1:
		return "kept 1 more day"
	default:
		return fmt.Sprintf("kept %d more days", *days)
	}
}

// recoveredName suggests a free recovery branch name.
func recoveredName(commit shared.LostCommit, taken []string) string {
	subject := norm.NFKD.String(strings.ToLower(commit.Subject))
	subject = combiningMarks.ReplaceAllString(subject, "")
	slug := strings.Trim(recoverySeparator.ReplaceAllString(subject, "-"), "-")
	slug = strings.TrimRight(slug[:min(40, len(slug))], "-")
	base := "recovered/" + cmp.Or(slug, reflogShort(commit.SHA))

	used := make(map[string]bool, len(taken))
	for _, name := range taken {
		used[name] = true
	}
	name := base
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

// splitGroups separates rewritten commits from other losses.
func splitGroups(groups []shared.LostGroup) (shown, rewritten []shared.LostGroup) {
	for _, group := range groups {
		if group.Kind == "rewritten" {
			rewritten = append(rewritten, group)
		} else {
			shown = append(shown, group)
		}
	}
	return shown, rewritten
}

// rewrittenText labels the folded group of rewritten commits.
func rewrittenText(count int) string {
	if count == 1 {
		return "1 old version of a commit you amended or rebased"
	}
	return fmt.Sprintf("%d old versions of commits you amended or rebased", count)
}

// reflogGroupOf finds the group containing a lost commit.
func reflogGroupOf(groups []shared.LostGroup, sha string) *shared.LostGroup {
	for i := range groups {
		for _, commit := range groups[i].Commits {
			if commit.SHA == sha {
				return &groups[i]
			}
		}
	}
	return nil
}
