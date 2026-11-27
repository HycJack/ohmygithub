package main

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// issuesPage is the issues page: the search GitHub runs, its rows, and the
// issue chosen with its description.
func (s *session) issuesPage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	count := ""
	if list, ok := s.issues.Get(); ok {
		count = t.NoteFound(len(list))
	}
	tool := toolbar(cx, []core.Node{
		ui.Tabs[string]{Value: s.issueState.Get, Options: []ui.Option[string]{
			selectOption("open", t.StateOpen()), selectOption("closed", t.StateClosed()),
		}, OnChange: s.issueState.Set, TestID: "issue-state"},
		ui.Select[string]{Value: s.issueScope.Get, Options: []ui.Option[string]{
			selectOption(scopeAssigned, t.ScopeMine()), selectOption(scopeMine, t.ScopeCreated()),
			selectOption(scopeMentions, t.ScopeInvolved()), selectOption(scopeAll, t.ScopeAll()),
		}, OnChange: s.issueScope.Set, TestID: "issue-scope", Style: core.Style{Width: core.Pt(168)}},
		searchField(cx, s.issueQuery.Get, s.issueQuery.Set, t.FilterIssues(), "issue-search"),
	}, core.Text{Content: count, Style: core.Style{FontSize: 11.5}, StyleFunc: ui.Colored(colors.Faint)})
	list := s.listRows([]core.Node{s.issueList(cx)})
	return core.View{Style: fillColumn, Children: []core.Node{
		tool,
		s.split(cx, list, s.issueDetail(cx)),
	}}
}

// issueList is the column of issues the search found.
func (s *session) issueList(cx *core.Scope) core.Node {
	return load(cx, s, s.issues, func(cx *core.Scope, list []searchItem) core.Node {
		t := tr(cx)
		var nodes []core.Node
		for _, it := range list {
			if !searchText(s.issueQuery.Get, it.Title+" "+it.repoName()) {
				continue
			}
			nodes = append(nodes, s.itemRow(cx, it, kindIssue))
		}
		if len(nodes) == 0 {
			return emptyState(cx, lucide.CircleDot, t.EmptyIssues(), t.EmptyIssuesHint())
		}
		return core.View{Children: nodes}
	})
}

// issueDetail draws the issue the selection names.
func (s *session) issueDetail(cx *core.Scope) core.Node {
	t := s.sel.Get()
	if t.Kind != kindIssue || t.Repo == "" {
		return emptyState(cx, lucide.CircleDot, tr(cx).EmptyNoIssue(),
			tr(cx).EmptyNoIssueHint())
	}
	url := fmt.Sprintf("https://github.com/%s/issues/%d", t.Repo, t.Number)
	return detailScroll(load(cx, s, s.issueOne, func(cx *core.Scope, is issue) core.Node {
		colors := ui.ColorsOf(cx)
		words := tr(cx)
		meta := []core.Node{
			statePill(cx, is.State),
			s.repoLink(cx, t.Repo),
			dot(cx),
			mono(fmt.Sprintf("#%d", is.Number), 11.5, colors.Faint),
			dot(cx),
			ui.Avatar{Name: is.User.Login, Image: core.Src(is.User.AvatarURL), Size: 16},
			caption(is.User.Login, colors.Muted),
			dot(cx),
			caption(words.OpenedAgo(ago(cx, is.Created)), colors.Faint),
		}
		if is.Comments > 0 {
			meta = append(meta, dot(cx), caption(words.NoteComments(is.Comments), colors.Faint))
		}
		var parts []core.Node
		parts = append(parts, detailHead(cx, t.Repo, is.Title, meta, []core.Node{s.openButton(cx, url), s.copyButton(cx, url)}))
		if chips := labelChips(cx, is.Labels); chips != nil {
			parts = append(parts, chips)
		}
		body := strings.TrimSpace(is.Body)
		if body == "" {
			body = words.NoDescription()
		}
		parts = append(parts, card(cx, words.DescriptionLabel(), nil,
			core.View{Style: core.Style{Padding: core.All(14)}, Children: []core.Node{s.md(cx, body)}}))
		parts = append(parts, card(cx, words.Facts(), nil,
			core.View{Style: core.Style{Padding: core.All(12), Gap: 8}, Children: []core.Node{
				kv(cx, words.PullState(), stateWord(words, is.State), ui.Text("", 12, ui.Medium, colors.Text)),
				kv(cx, words.Opened(), ago(cx, is.Created), ui.Text("", 12, ui.Regular, colors.Muted)),
				kv(cx, words.LastChange(), ago(cx, is.Updated), ui.Text("", 12, ui.Regular, colors.Muted)),
				kv(cx, words.LastChange(), fmt.Sprintf("%d", is.Comments), mono("", 12, colors.Muted)),
			}}))
		return core.View{Style: core.Style{Gap: 13, MinWidth: core.Pt(0)}, Children: parts}
	}))
}
