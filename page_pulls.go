package main

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/ui/diff"
)

// pullsPage is the pull requests page: the search GitHub runs, its rows,
// and the pull request chosen with its description, files and patch.
func (s *session) pullsPage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	count := ""
	if list, ok := s.pulls.Get(); ok {
		count = t.NoteFound(len(list))
	}
	tool := toolbar(cx, []core.Node{
		ui.Tabs[string]{Value: s.pullState.Get, Options: []ui.Option[string]{
			selectOption("open", t.StateOpen()), selectOption("merged", t.StateMerged()), selectOption("closed", t.StateClosed()),
		}, OnChange: s.pullState.Set, TestID: "pull-state"},
		ui.Select[string]{Value: s.pullScope.Get, Options: []ui.Option[string]{
			selectOption(scopeReview, t.ScopeReview()), selectOption(scopeInvolved, t.ScopeInvolved()),
			selectOption(scopeMine, t.ScopeCreated()), selectOption(scopeAll, t.ScopeAll()),
		}, OnChange: func(v string) {
			s.pullScope.Set(v)
			s.st.update(func(set *settings) { set.PullScope = v })
		}, TestID: "pull-scope", Style: core.Style{Width: core.Pt(168)}},
		searchField(cx, s.pullQuery.Get, s.pullQuery.Set, t.FilterPullRequests(), "pull-search"),
	}, core.Text{Content: count, Style: core.Style{FontSize: 11.5}, StyleFunc: ui.Colored(colors.Faint)})
	list := s.listRows([]core.Node{s.pullList(cx)})
	return core.View{Style: fillColumn, Children: []core.Node{
		tool,
		s.split(cx, list, s.pullDetailPane(cx)),
	}}
}

// pullList is the column of pull requests the search found.
func (s *session) pullList(cx *core.Scope) core.Node {
	return load(cx, s, s.pulls, func(cx *core.Scope, list []searchItem) core.Node {
		t := tr(cx)
		var nodes []core.Node
		for _, it := range list {
			if !searchText(s.pullQuery.Get, it.Title+" "+it.repoName()) {
				continue
			}
			nodes = append(nodes, s.itemRow(cx, it, kindPull))
		}
		if len(nodes) == 0 {
			return emptyState(cx, lucide.GitPullRequest, t.EmptyPulls(), t.EmptyPullsHint())
		}
		return core.View{Children: nodes}
	})
}

// pullState is the state a pull request shows in.
func pullState(pr pullRequest) string {
	switch {
	case pr.Draft:
		return "draft"
	case pr.Merged:
		return "merged"
	case pr.State != "":
		return pr.State
	}
	return "open"
}

// pullDetail draws the pull request the selection names.
func (s *session) pullDetailPane(cx *core.Scope) core.Node {
	t := s.sel.Get()
	if t.Kind != kindPull || t.Repo == "" {
		return emptyState(cx, lucide.GitPullRequest, tr(cx).EmptyNoPull(),
			tr(cx).EmptyNoPullHint())
	}
	url := fmt.Sprintf("https://github.com/%s/pull/%d", t.Repo, t.Number)
	return detailScroll(load(cx, s, s.pullDetail, func(cx *core.Scope, pr pullRequest) core.Node {
		colors := ui.ColorsOf(cx)
		words := tr(cx)
		meta := []core.Node{
			statePill(cx, pullState(pr)),
			s.repoLink(cx, t.Repo),
			dot(cx),
			mono(fmt.Sprintf("#%d", pr.Number), 11.5, colors.Faint),
			dot(cx),
			ui.Avatar{Name: pr.User.Login, Image: core.Src(pr.User.AvatarURL), Size: 16},
			caption(pr.User.Login, colors.Muted),
			dot(cx),
			caption(words.OpenedAgo(ago(cx, pr.Created)), colors.Faint),
		}
		var parts []core.Node
		parts = append(parts, detailHead(cx, t.Repo, pr.Title, meta, []core.Node{s.openButton(cx, url), s.copyButton(cx, url)}))
		if chips := labelChips(cx, pr.Labels); chips != nil {
			parts = append(parts, chips)
		}
		parts = append(parts, s.branchLine(cx, pr))
		if body := strings.TrimSpace(pr.Body); body != "" {
			parts = append(parts, card(cx, words.DescriptionLabel(), nil,
				core.View{Style: core.Style{Padding: core.All(14)}, Children: []core.Node{s.md(cx, body)}}))
		}
		parts = append(parts, s.changesCard(cx, pr))
		parts = append(parts, s.filesCard(cx, t.Repo, t.Number))
		parts = append(parts, s.patchCard(cx, t.Repo, t.Number))
		return core.View{Style: core.Style{Gap: 13, MinWidth: core.Pt(0)}, Children: parts}
	}))
}

// branchLine is where a pull request goes from and to, and how big the
// change is.
func (s *session) branchLine(cx *core.Scope, pr pullRequest) core.Node {
	colors := ui.ColorsOf(cx)
	stat := ""
	if pr.Changed > 0 {
		stat = tr(cx).FileCount(pr.Changed)
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Wrap: core.Wrap,
		Padding: core.Symmetric(7, 10), CornerRadius: 9, BorderWidth: 1},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Inset(), BorderColor: colors.Line()}
		},
		Children: []core.Node{
			ui.Icon(lucide.GitBranch, 12, colors.Faint),
			mono(pr.Head.Ref, 11.5, colors.Muted),
			ui.Icon(lucide.ArrowLeft, 12, colors.Faint),
			mono(pr.Base.Ref, 11.5, colors.Text),
			core.View{Style: fill},
			mono(fmt.Sprintf("+%d", pr.Additions), 11.5, colors.Up),
			mono(fmt.Sprintf("-%d", pr.Deletions), 11.5, colors.Down),
			dot(cx),
			caption(stat, colors.Faint),
		}}
}

// changesCard is the line of numbers a pull request leads with: commits,
// files, comments.
func (s *session) changesCard(cx *core.Scope, pr pullRequest) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	fact := func(icon func() *core.SVG, value string, label string) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
			Children: []core.Node{ui.Icon(icon, 12, colors.Faint), mono(value, 12, colors.Text), caption(label, colors.Faint)}}
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, Wrap: core.Wrap},
		Children: []core.Node{
			fact(lucide.GitCommitHorizontal, fmt.Sprintf("%d", pr.Commits), tr(cx).CommitCount(pr.Commits)),
			fact(lucide.FileDiff, fmt.Sprintf("%d", pr.Changed), tr(cx).FileCount(pr.Changed)),
			fact(lucide.MessageSquare, fmt.Sprintf("%d", pr.Comments), tr(cx).CommentCount(pr.Comments)),
			core.View{Style: fill},
			// GitHub takes a moment to say whether it can merge, so an
			// absent answer says nothing rather than the wrong thing.
			func() core.Node {
				switch {
				case pr.Merged:
					return row(5, ui.Icon(lucide.GitMerge, 12, colors.Accent), caption(t.StateMerged(), colors.Accent))
				case pr.Mergeable == nil:
					return core.View{}
				case *pr.Mergeable:
					return row(5, ui.Icon(lucide.CheckCheck, 12, colors.Up), caption(t.ReadyToMerge(), colors.Up))
				}
				return row(5, ui.Icon(lucide.TriangleAlert, 12, colors.Warn), caption(t.NoCleanMerge(), colors.Warn))
			}(),
		}}
}

// filesCard lists the files a pull request changes, with what it does to
// each.
func (s *session) filesCard(cx *core.Scope, repo string, number int) core.Node {
	colors := ui.ColorsOf(cx)
	return load(cx, s, s.pullFiles, func(cx *core.Scope, files []pullFile) core.Node {
		if len(files) == 0 {
			t := tr(cx)
			return card(cx, t.FilesChanged(), nil, emptyNote(cx, lucide.FileDiff, t.NoFiles(), t.NoFilesNote()))
		}
		var rows []core.Node
		for _, f := range files {
			letter, tone := "M", colors.Warn
			switch f.Status {
			case "added":
				letter, tone = "A", colors.Up
			case "removed":
				letter, tone = "D", colors.Down
			case "renamed":
				letter, tone = "R", colors.Info
			}
			name := mono(f.Filename, 11.5, colors.Text)
			name.Style.FlexGrow, name.Style.FlexShrink, name.MaxLines = 1, 1, 1
			bar := 0.0
			if f.Changes > 0 {
				bar = float64(f.Additions) / float64(f.Changes)
			}
			rows = append(rows, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
				Padding: core.Symmetric(6, 12), Borders: core.Edges{Bottom: 1}},
				StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
				Children: []core.Node{
					ui.Text(letter, 10, ui.Bold, ui.Fixed(tone())),
					grow(name),
					core.View{Style: core.Style{Width: core.Pt(54), Height: core.Pt(3), CornerRadius: 2, Direction: core.Row,
						Overflow: core.Hidden, Background: colors.Track()}, Children: []core.Node{
						core.View{Style: core.Style{Width: core.Pct(float32(bar * 100)), Height: core.Pt(3), Background: colors.Up()}},
						core.View{Style: core.Style{Width: core.Pct(float32((1 - bar) * 100)), Height: core.Pt(3), Background: colors.Down()}},
					}},
					mono(fmt.Sprintf("+%d", f.Additions), 10.5, colors.Up),
					mono(fmt.Sprintf("-%d", f.Deletions), 10.5, colors.Down),
				}})
		}
		note := monoFunc(func() string { return tr(cx).FileCount(len(files)) }, 10, colors.Faint)
		return card(cx, tr(cx).FilesChanged(), note, core.View{Children: rows})
	})
}

// patchCard is the unified diff of a pull request, as GitHub writes it.
func (s *session) patchCard(cx *core.Scope, repo string, number int) core.Node {
	colors := ui.ColorsOf(cx)
	note := monoFunc(func() string {
		if patch, ok := s.pullDiff.Get(); ok {
			lines := strings.Count(patch, "\n")
			return tr(cx).FileLines(lines)
		}
		return ""
	}, 10, colors.Faint)
	return card(cx, tr(cx).Patch(), note, load(cx, s, s.pullDiff, func(cx *core.Scope, patch string) core.Node {
		if strings.TrimSpace(patch) == "" {
			return emptyNote(cx, lucide.FileDiff, tr(cx).NoPatch(), tr(cx).NoPatchNote())
		}
		return diff.View{Patch: func() string { return patch }, Unified: true, Selectable: true,
			FontSize: 11.5, LineHeight: 17, ContextLines: 3,
			Style: core.Style{Height: core.Pt(patchHeight(patch)), MinHeight: core.Pt(0), MinWidth: core.Pt(0)}}.Render(cx)
	}))
}

// patchHeight is how tall the patch shows, within what a page can hold: the
// diff's own scroller takes a height it cannot take from its lines.
func patchHeight(patch string) core.Points {
	lines := strings.Count(patch, "\n")
	height := core.Points(lines*17 + 24)
	return min(max(height, 160), 520)
}
