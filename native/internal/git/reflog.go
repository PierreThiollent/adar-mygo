package git

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// ReflogFormat is git log -g --date=unix's format: ref and time (%gD), commit, git's words for the move, subject,
// author.
const ReflogFormat = "%gD%x00%H%x00%gs%x00%s%x00%an"

// LostFormat is git log's format of a lost commit.
const LostFormat = "%H%x00%P%x00%s%x00%an%x00%ae%x00%ct"

// RawMove is an entry of a reflog.
type RawMove struct {
	// Ref is the reflog it is in: "HEAD" or "refs/heads/main".
	Ref  string
	SHA  string
	Date int64
	// Move is git's words ("reset: moving to HEAD~3").
	Move    string
	Subject string
	Author  string
}

// GroupInput is what GroupLostCommits groups.
type GroupInput struct {
	Moves    []RawMove
	Lost     []shared.LostCommit
	Branches map[string]bool
	// ExpireDays is how long git keeps lost commits (nil: never expire).
	ExpireDays *int
	Now        int64
}

var (
	reflogSHA      = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
	reflogSelector = regexp.MustCompile(`^(.+)@\{(\d+)\}$`)
	movePattern    = regexp.MustCompile(`(?i)^([a-z-]+(?: -i| --[a-z-]+)?)(?: \(([^)]*)\))?: ?(.*)$`)
	moveSHA        = regexp.MustCompile(`\b([0-9a-f]{7})[0-9a-f]{33,57}\b`)
	checkoutMove   = regexp.MustCompile(`^moving from (.+) to (.+)$`)
	detachedID     = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	expiryPattern  = regexp.MustCompile(`^(\d+)[.\s]*(day|week|month|year)s?`)
)

// ParseReflog reads lines of ReflogFormat, newest first in each reflog.
func ParseReflog(out string) []RawMove {
	moves := []RawMove{}
	for line := range strings.SplitSeq(out, "\n") {
		selector, rest, _ := strings.Cut(line, "\x00")
		sha, rest, _ := strings.Cut(rest, "\x00")
		m := reflogSelector.FindStringSubmatch(selector)
		if m == nil || !reflogSHA.MatchString(sha) {
			continue
		}
		date, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil {
			continue
		}
		move, rest, _ := strings.Cut(rest, "\x00")
		subject, rest, _ := strings.Cut(rest, "\x00")
		author, _, _ := strings.Cut(rest, "\x00")
		moves = append(moves, RawMove{Ref: m[1], SHA: sha, Date: date, Move: move, Subject: subject, Author: author})
	}
	return moves
}

// ParseLostCommits reads lines of LostFormat, ignoring malformed object IDs.
func ParseLostCommits(out string) []shared.LostCommit {
	commits := []shared.LostCommit{}
	for line := range strings.SplitSeq(out, "\n") {
		sha, rest, _ := strings.Cut(line, "\x00")
		if !reflogSHA.MatchString(sha) {
			continue
		}
		c := shared.LostCommit{SHA: sha, Parents: []string{}}
		parents, rest, _ := strings.Cut(rest, "\x00")
		for p := range strings.SplitSeq(parents, " ") {
			if reflogSHA.MatchString(p) {
				c.Parents = append(c.Parents, p)
			}
		}
		c.Subject, rest, _ = strings.Cut(rest, "\x00")
		c.Author, rest, _ = strings.Cut(rest, "\x00")
		c.Email, rest, _ = strings.Cut(rest, "\x00")
		date, _, _ := strings.Cut(rest, "\x00")
		c.Date, _ = strconv.ParseInt(strings.TrimSpace(date), 10, 64)
		commits = append(commits, c)
	}
	return commits
}

// DescribeMove classifies a reflog subject and abbreviates full object IDs in the detail.
func DescribeMove(move string) (shared.ReflogKind, string) {
	kind, detail := moveWords(move)
	return kind, moveSHA.ReplaceAllString(detail, "$1")
}

// moveWords separates Git's verb and variant from its explanation.
func moveWords(move string) (shared.ReflogKind, string) {
	m := movePattern.FindStringSubmatch(move)
	if m == nil {
		if name, ok := strings.CutPrefix(move, "merge "); ok && name != "" {
			return shared.ReflogKindMerge, name
		}
		return shared.ReflogKindOther, move
	}
	verb, variant := strings.ToLower(m[1]), m[2]
	detail := strings.TrimSpace(strings.ReplaceAll(m[3], "refs/heads/", ""))
	switch {
	case verb == "commit":
		switch variant {
		case "amend":
			return shared.ReflogKindAmend, detail
		case "merge":
			return shared.ReflogKindMerge, detail
		default:
			return shared.ReflogKindCommit, detail
		}
	case strings.HasPrefix(verb, "rebase") || verb == "pull --rebase":
		if variant != "" {
			if detail != "" {
				variant += ": " + detail
			}
			detail = variant
		}
		return shared.ReflogKindRebase, detail
	case strings.HasPrefix(verb, "pull"):
		return shared.ReflogKindPull, detail
	case strings.HasPrefix(verb, "merge"):
		return shared.ReflogKindMerge, detail
	case verb == "reset" || verb == "checkout" || verb == "cherry-pick" || verb == "revert" || verb == "branch":
		return shared.ReflogKind(verb), detail
	default:
		return shared.ReflogKindOther, move
	}
}

// departures records the newest moves away from a lost tip in branch and HEAD reflogs.
type departures struct{ branch, head *RawMove }

// indexMoves pairs each move with the next older entry in the same reflog.
// Visit refs in input order so equal timestamps retain Git's tie-break.
func indexMoves(moves []RawMove) (map[string]departures, map[string]int64) {
	byRef := make(map[string][]*RawMove)
	var refs []string
	lastSeen := make(map[string]int64)
	for i := range moves {
		m := &moves[i]
		if _, ok := byRef[m.Ref]; !ok {
			refs = append(refs, m.Ref)
		}
		byRef[m.Ref] = append(byRef[m.Ref], m)
		lastSeen[m.SHA] = max(lastSeen[m.SHA], m.Date)
	}
	away := make(map[string]departures)
	for _, ref := range refs {
		list := byRef[ref]
		seen := make(map[string]bool)
		for i := 1; i < len(list); i++ {
			sha, m := list[i].SHA, list[i-1]
			if m.SHA == sha || seen[sha] {
				continue
			}
			seen[sha] = true
			d := away[sha]
			if ref == "HEAD" {
				d.head = m
			} else if d.branch == nil || m.Date > d.branch.Date {
				d.branch = m
			}
			away[sha] = d
		}
	}
	return away, lastSeen
}

// lostGroup identifies the move responsible for a tip, preferring rewrites over resets.
func lostGroup(tip shared.LostCommit, d departures, branches map[string]bool) shared.LostGroup {
	g := shared.LostGroup{Kind: shared.LostGroupKindOther, Date: tip.Date}
	move := d.branch
	var branchKind, headKind shared.ReflogKind
	var detail string
	if d.branch != nil {
		branchKind, _ = DescribeMove(d.branch.Move)
	} else {
		move = d.head
	}
	if d.head != nil {
		headKind, detail = DescribeMove(d.head.Move)
	}
	branchRewrite := branchKind == shared.ReflogKindAmend || branchKind == shared.ReflogKindRebase
	switch {
	case branchRewrite || headKind == shared.ReflogKindAmend || headKind == shared.ReflogKindRebase:
		g.Kind = shared.LostGroupKindRewritten
		if !branchRewrite {
			move = d.head
		}
	case branchKind == shared.ReflogKindReset || d.branch == nil && headKind == shared.ReflogKindReset:
		g.Kind = shared.LostGroupKindReset
	case headKind == shared.ReflogKindCheckout:
		move = d.head
		if m := checkoutMove.FindStringSubmatch(detail); m != nil {
			if detachedID.MatchString(m[1]) {
				g.Kind = shared.LostGroupKindDetached
			} else if !branches[m[1]] {
				g.Kind = shared.LostGroupKindDeleted
				g.Branch = new(m[1])
				g.CanRestore = true
			}
		}
	}
	if d.branch != nil && (g.Kind == shared.LostGroupKindReset || g.Kind == shared.LostGroupKindRewritten) {
		g.Branch = new(strings.TrimPrefix(d.branch.Ref, "refs/heads/"))
	}
	if move != nil {
		g.Date = move.Date
		g.Move = move.Move
		g.To = new(move.SHA)
	}
	return g
}

// GroupLostCommits assigns each lost ancestor to the first tip that reaches it.
// Ordinary groups precede rewrites, newest first within each category.
func GroupLostCommits(in GroupInput) []shared.LostGroup {
	if len(in.Lost) == 0 {
		return []shared.LostGroup{}
	}
	lost := make(map[string]shared.LostCommit, len(in.Lost))
	parents := make(map[string]bool)
	for _, c := range in.Lost {
		lost[c.SHA] = c
		for _, p := range c.Parents {
			parents[p] = true
		}
	}
	away, lastSeen := indexMoves(in.Moves)
	groups := []shared.LostGroup{}
	for _, tip := range in.Lost {
		if parents[tip.SHA] {
			continue
		}
		// Remove each tip once, even if several searches reported it.
		commit, ok := lost[tip.SHA]
		if !ok {
			continue
		}
		delete(lost, tip.SHA)
		g := lostGroup(tip, away[tip.SHA], in.Branches)
		g.Commits = []shared.LostCommit{commit}
		groups = append(groups, g)
	}
	slices.SortStableFunc(groups, func(a, b shared.LostGroup) int {
		if a.Kind != b.Kind {
			if a.Kind == shared.LostGroupKindRewritten {
				return 1
			}
			if b.Kind == shared.LostGroupKindRewritten {
				return -1
			}
		}
		return cmp.Compare(b.Date, a.Date)
	})
	for i := range groups {
		g := &groups[i]
		// The growing slice doubles as a queue. Claim ancestors on discovery.
		var seen int64
		if g.To != nil {
			seen = g.Date
		}
		for j := 0; j < len(g.Commits); j++ {
			c := g.Commits[j]
			seen = max(seen, lastSeen[c.SHA])
			for _, p := range c.Parents {
				if ancestor, ok := lost[p]; ok {
					delete(lost, p)
					g.Commits = append(g.Commits, ancestor)
				}
			}
		}
		slices.SortStableFunc(g.Commits[1:], func(a, b shared.LostCommit) int { return cmp.Compare(b.Date, a.Date) })
		if in.ExpireDays != nil {
			if seen == 0 {
				seen = g.Date
			}
			age := int(math.Floor(float64(in.Now-seen) / 86400))
			g.DaysLeft = new(max(0, *in.ExpireDays-age))
		}
	}
	return groups
}

// ExpireDays parses gc.reflogExpireUnreachable; nil means never, the default is 30 days.
func ExpireDays(value *string) *int {
	if value == nil {
		return new(30)
	}
	v := strings.ToLower(strings.TrimSpace(*value))
	switch v {
	case "never", "false":
		return nil
	case "now", "all":
		return new(0)
	}
	m := expiryPattern.FindStringSubmatch(v)
	if m == nil {
		return new(30)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return new(30)
	}
	days := map[string]int{"day": 1, "week": 7, "month": 30, "year": 365}[m[2]]
	if n > math.MaxInt/days {
		return new(30)
	}
	return new(n * days)
}
