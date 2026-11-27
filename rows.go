package main

import (
	"fmt"
	"strings"

	"github.com/HycJack/ohmygithub/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// stateIcon is the glyph that says a pull request's or an issue's state, in
// the state's color. An issue is a circle, as GitHub draws it, and only a
// pull request gets the arrows.
func stateIcon(cx *core.Scope, state, kind string) core.Node {
	colors := ui.ColorsOf(cx)
	icon, tone := lucide.CircleDot, colors.Muted
	if kind == kindIssue {
		switch state {
		case "open":
			icon, tone = lucide.CircleDot, colors.Up
		default:
			icon, tone = lucide.CircleCheck, colors.Muted
		}
		return ui.Icon(icon, 15, tone)
	}
	switch state {
	case "open", "success":
		icon, tone = lucide.GitPullRequestArrow, colors.Up
	case "merged":
		icon, tone = lucide.GitMerge, colors.Accent
	case "closed", "failure":
		icon, tone = lucide.GitPullRequestClosed, colors.Danger
	case "draft":
		icon, tone = lucide.GitPullRequestDraft, colors.Muted
	case "running", "queued", "in_progress":
		icon, tone = lucide.Clock, colors.Warn
	case "cancelled":
		icon, tone = lucide.CircleSlash, colors.Muted
	}
	return ui.Icon(icon, 15, tone)
}

// itemState is what a search item's state shows: a draft is a draft, a
// pull request that merged is merged.
func itemState(it searchItem, kind string) string {
	switch {
	case kind == kindPull && it.Draft:
		return "draft"
	case kind == kindPull && it.PullRequest.MergedAt != "":
		return "merged"
	case it.State == "":
		return "open"
	}
	return it.State
}

// itemRow is a pull request or an issue in a list: its state, its title,
// the repository and number under it, how long ago it moved.
func (s *session) itemRow(cx *core.Scope, it searchItem, kind string) core.Node {
	colors := ui.ColorsOf(cx)
	repo := it.repoName()
	state := itemState(it, kind)
	title := ui.Text(it.Title, 12.5, ui.Medium, colors.Text)
	title.MaxLines = 2
	sub := row(6,
		ui.Icon(lucide.User, 10, colors.Faint),
		caption(it.User.Login, colors.Faint),
		dot(cx),
		mono(fmt.Sprintf("%s#%d", repo, it.Number), 10.5, colors.Faint),
	)
	tail := row(8,
		mono(ago(cx, it.UpdatedAt), 10.5, colors.Faint),
	)
	if it.Comments > 0 {
		tail = row(3, ui.Icon(lucide.MessageSquare, 10, colors.Faint), mono(fmt.Sprintf("%d", it.Comments), 10.5, colors.Faint), core.View{Style: core.Style{Width: core.Pt(4)}}, mono(ago(cx, it.UpdatedAt), 10.5, colors.Faint))
	}
	lines := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, MinWidth: core.Pt(0)},
			Children: []core.Node{stateIcon(cx, state, kind), grow(title), tail}},
		sub,
	}
	if chips := labelChips(cx, it.Labels); chips != nil {
		lines = append(lines, core.View{Style: core.Style{Margin: core.Edges{Top: 1}}, Children: []core.Node{chips}})
	}
	selected := func() bool {
		t := s.sel.Get()
		return t.Kind == kind && t.Repo == repo && t.Number == it.Number
	}
	press := func() {
		s.sel.Set(target{Kind: kind, Repo: repo, Number: it.Number})
	}
	return listRow(cx, selected, press, fmt.Sprintf("%s-%d", kind, it.Number), lines)
}

// noticeIcon is the glyph a notification's subject type shows.
func noticeIcon(kind string) func() *core.SVG {
	switch kind {
	case "PullRequest":
		return lucide.GitPullRequest
	case "Discussion":
		return lucide.MessagesSquare
	case "Release":
		return lucide.Tag
	case "Commit":
		return lucide.GitCommitHorizontal
	case "CheckSuite":
		return lucide.Play
	case "RepositoryVulnerabilityAlert":
		return lucide.ShieldAlert
	}
	return lucide.CircleDot
}

// noticeReason says why GitHub sent a notification.
func noticeReason(t locales.Messages, reason string) string {
	switch reason {
	case "review_requested":
		return t.ReasonReviewRequested()
	case "mention":
		return t.ReasonMention()
	case "team_mention":
		return t.ReasonTeamMention()
	case "assign":
		return t.ReasonAssign()
	case "author":
		return t.ReasonAuthor()
	case "comment":
		return t.ReasonComment()
	case "ci_activity":
		return t.ReasonCiActivity()
	case "state_change":
		return t.ReasonStateChange()
	case "subscribed":
		return t.ReasonSubscribed()
	case "manual":
		return t.ReasonManual()
	case "security_alert":
		return t.ReasonSecurityAlert()
	}
	return t.ReasonOther()
}

// subjectNumber is the number a notification's subject is, 0 when its API
// URL names none.
func subjectNumber(url string) int {
	i := strings.LastIndex(url, "/")
	if i < 0 {
		return 0
	}
	return int(parseID(url[i+1:]))
}

// noticeRow is one notification: its type, its title, the repository it
// came from and why it came.
func (s *session) noticeRow(cx *core.Scope, n notification) core.Node {
	colors := ui.ColorsOf(cx)
	title := ui.Text(n.Subject.Title, 12.5, ui.Medium, colors.Text)
	title.MaxLines = 2
	unread := core.View{Style: core.Style{Width: core.Pt(5), Height: core.Pt(5), CornerRadius: 2.5},
		StyleFunc: func() core.Style {
			if n.Unread {
				return core.Style{Background: colors.Accent()}
			}
			return core.Style{Background: core.Transparent}
		}}
	lines := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, MinWidth: core.Pt(0)},
			Children: []core.Node{ui.Icon(noticeIcon(n.Subject.Type), 15, colors.Accent), grow(title), unread}},
		row(6,
			caption(n.Repository.FullName, colors.Faint),
			dot(cx),
			caption(noticeReason(tr(cx), n.Reason), colors.Muted),
			core.View{Style: fill},
			mono(ago(cx, n.UpdatedAt), 10.5, colors.Faint),
		),
	}
	number := subjectNumber(n.Subject.URL)
	repo := n.Repository.FullName
	selected := func() bool {
		t := s.sel.Get()
		return t.Kind == kindNotice && t.ID == n.ID
	}
	press := func() {
		s.sel.Set(target{Kind: kindNotice, Repo: repo, Number: number, ID: n.ID})
	}
	return listRow(cx, selected, press, "notice-"+n.ID, lines)
}

// runIcon is the glyph of a workflow run's state.
func runIcon(status, conclusion string) func() *core.SVG {
	switch {
	case status != "completed":
		return lucide.Clock
	case conclusion == "success":
		return lucide.CircleCheck
	case conclusion == "failure":
		return lucide.CircleX
	case conclusion == "cancelled":
		return lucide.CircleSlash
	}
	return lucide.CircleDot
}

// runTone is the color of a workflow run's state.
func runTone(colors ui.Colors, status, conclusion string) func() core.Color {
	switch {
	case status != "completed":
		return colors.Warn
	case conclusion == "success":
		return colors.Up
	case conclusion == "failure":
		return colors.Danger
	}
	return colors.Muted
}

// runRow is one workflow run: its state, its name, its branch, the event
// that started it and when.
func (s *session) runRow(cx *core.Scope, run workflowRun) core.Node {
	colors := ui.ColorsOf(cx)
	name := ui.Text(run.Name, 12.5, ui.Medium, colors.Text)
	name.MaxLines = 2
	state := run.Conclusion
	if run.Status != "completed" {
		state = "running"
	}
	lines := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, MinWidth: core.Pt(0)},
			Children: []core.Node{
				ui.Icon(runIcon(run.Status, run.Conclusion), 15, runTone(colors, run.Status, run.Conclusion)),
				grow(name),
				core.View{Style: core.Style{Width: core.Pt(6)}},
				statePill(cx, state),
			}},
		row(6,
			mono(fmt.Sprintf("#%d", run.Number), 10.5, colors.Faint),
			dot(cx),
			caption(run.Branch, colors.Muted),
			dot(cx),
			caption(run.Event, colors.Faint),
			core.View{Style: fill},
			mono(ago(cx, run.Created), 10.5, colors.Faint),
		),
	}
	selected := func() bool {
		t := s.sel.Get()
		return t.Kind == kindRun && t.ID == fmt.Sprintf("%d", run.ID)
	}
	press := func() {
		s.logJob.Set(0)
		s.sel.Set(target{Kind: kindRun, Repo: s.actionsAt.Get(), ID: fmt.Sprintf("%d", run.ID), Number: run.Number})
	}
	return listRow(cx, selected, press, fmt.Sprintf("run-%d", run.ID), lines)
}

// repoRow is one repository: its name, its description, and its language,
// stars and last push.
func (s *session) repoRow(cx *core.Scope, r repo) core.Node {
	colors := ui.ColorsOf(cx)
	name := ui.Text(r.Name, 12.5, ui.Medium, colors.Text)
	name.MaxLines = 1
	bits := []core.Node{grow(name)}
	if r.Private {
		bits = append(bits, pill(cx, tr(cx).RepoPrivate(), colors.Faint()))
	}
	if r.Fork {
		bits = append(bits, pill(cx, tr(cx).RepoFork(), colors.Faint()))
	}
	lines := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0)},
			Children: append(bits, mono(ago(cx, r.PushedAt), 10.5, colors.Faint))},
		row(4, caption(r.Owner.Login+"/", colors.Faint), ui.Text(" ", 1, ui.Regular, colors.Faint)),
	}
	if d := strings.TrimSpace(r.Description); d != "" {
		desc := ui.Text(d, 11.5, ui.Regular, colors.Muted)
		desc.MaxLines = 2
		lines[1] = desc
	} else {
		lines = lines[:1]
	}
	var facts []core.Node
	if r.Language != "" {
		facts = append(facts, row(4,
			core.View{Style: core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: languageColor(r.Language)}},
			caption(r.Language, colors.Faint)))
	}
	if r.Stars > 0 {
		facts = append(facts, row(3, ui.Icon(lucide.Star, 10, colors.Faint), mono(fmt.Sprintf("%d", r.Stars), 10.5, colors.Faint)))
	}
	if r.Forks > 0 {
		facts = append(facts, row(3, ui.Icon(lucide.GitFork, 10, colors.Faint), mono(fmt.Sprintf("%d", r.Forks), 10.5, colors.Faint)))
	}
	if len(facts) > 0 {
		lines = append(lines, row(10, facts...))
	}
	selected := func() bool {
		t := s.sel.Get()
		return t.Kind == kindRepo && t.Repo == r.FullName
	}
	press := func() { s.sel.Set(target{Kind: kindRepo, Repo: r.FullName}) }
	return listRow(cx, selected, press, "repo-"+r.FullName, lines)
}

// languageColor is a rough color for a repository's language, from
// GitHub's own colors.
func languageColor(name string) core.Color {
	switch name {
	case "Go":
		return core.RGB(0x00add8)
	case "TypeScript":
		return core.RGB(0x3178c6)
	case "JavaScript":
		return core.RGB(0xf1e05a)
	case "Python":
		return core.RGB(0x3572a5)
	case "Rust":
		return core.RGB(0xdea584)
	case "Swift":
		return core.RGB(0xf05138)
	case "Kotlin":
		return core.RGB(0xa97bff)
	case "Java":
		return core.RGB(0xb07219)
	case "C":
		return core.RGB(0x555555)
	case "C++":
		return core.RGB(0xf34b7d)
	case "C#":
		return core.RGB(0x178600)
	case "Ruby":
		return core.RGB(0x701516)
	case "PHP":
		return core.RGB(0x4f5d95)
	case "Shell":
		return core.RGB(0x89e051)
	case "HTML":
		return core.RGB(0xe34c26)
	case "CSS":
		return core.RGB(0x563d7c)
	case "Dart":
		return core.RGB(0x00b4ab)
	case "Elixir":
		return core.RGB(0x6e4a7e)
	case "Zig":
		return core.RGB(0xec915c)
	}
	return core.RGB(0x8b949e)
}
