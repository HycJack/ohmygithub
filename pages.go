package main

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// split lays a page out as the list of what it found and the detail of
// what is selected, the boundary between them draggable. The sidebar's
// toggle folds the whole left side: with the rail away, the list column
// goes too, and what is selected takes its width, and both come back when
// the rail opens again.
func (s *session) split(cx *core.Scope, list, detail core.Node) core.Node {
	if !s.sidebarOpen.Get() {
		return detail
	}
	return ui.ResizablePanelGroup{
		Panels: []base.ResizablePanel{
			{Size: s.listWidth.Get, MinSize: 300, MaxSize: 640, TestID: "list-panel",
				OnResize: s.resizeList,
				Style:    core.Style{Borders: core.Edges{Right: 0}},
				Children: []core.Node{list}},
			{MinSize: 380, TestID: "detail-panel", Children: []core.Node{detail}},
		},
		HandleLabel: tr(cx).ResizeList(),
		TestID:      "split",
	}.Render(cx)
}

// resizeList keeps the list column at the width the user dragged it to,
// and saves it once the dragging stops.
func (s *session) resizeList(width core.Points) {
	s.listWidth.Set(width)
	if s.widthStop != nil {
		s.widthStop()
	}
	s.widthStop = s.cx.AfterFunc(350*time.Millisecond, func() {
		s.st.update(func(set *settings) { set.ListWidth = width })
	})
}

// listRows is the list column: a scroller of rows, or the page's note
// while there are none. What rebuilds it is the page's Dynamic and the
// resource's, never a page around it, so choosing a row or a filter's
// answer arriving leaves the column where it was scrolled to.
func (s *session) listRows(children []core.Node) core.Node {
	return s.listScroll("", children)
}

// listScroll is listRows with a name for the column, for what tests and
// the app scroll by.
func (s *session) listScroll(testID string, children []core.Node) core.Node {
	return core.Scroll{Style: fillPage, TestID: testID, Children: []core.Node{core.View{Style: core.Style{MinWidth: core.Pt(0)}, Children: children}}}
}

// load shows what a resource holds once it has an answer, a skeleton
// while it waits and a way to ask again when it failed. It rebuilds on its
// own, so an answer replaces just this part of a page rather than the page
// around it, which would lose the scroll it keeps.
func load[T any](cx *core.Scope, s *session, res *core.Resource[T], body func(cx *core.Scope, v T) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if err := res.Err(); err != nil {
			return s.failurePane(cx, err, res.Refetch)
		}
		if v, ok := res.Get(); ok {
			return body(cx, v)
		}
		return loadingPane(cx, 6)
	})
}

// listRow is one row of a list column: a hairline apart from the next, a
// green edge marking the one whose detail shows.
func listRow(cx *core.Scope, selected func() bool, press func(), testID string, children []core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	marker := core.View{Style: core.Style{Width: core.Pt(2), FlexShrink: 0},
		StyleFunc: func() core.Style {
			if selected() {
				return core.Style{Background: colors.Accent()}
			}
			return core.Style{Background: core.Transparent}
		}}
	content := core.View{Style: core.Style{Gap: 5, Padding: core.Symmetric(9, 12), FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)},
		Children: children}
	return core.View{
		Role: core.RoleButton, TestID: testID,
		OnPress: func(core.PressEvent) {
			if press != nil {
				press()
			}
		},
		Style: core.Style{Direction: core.Row, MinWidth: core.Pt(0),
			Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style {
			bg := core.Transparent
			if selected() {
				bg = ui.Alpha(colors.Accent(), 0.07)
			}
			return core.Style{Background: bg, BorderColors: core.EdgeColors{Bottom: colors.Line()}}
		},
		Children: []core.Node{marker, content},
	}
}

// detailScroll is the detail column's scroller, padded inside it. Its width
// caps at what prose reads well at.
func detailScroll(children ...core.Node) core.Node {
	return core.Scroll{Style: fillPage, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(18), Gap: 14, MinWidth: core.Pt(0), MaxWidth: core.Pt(980)}, Children: children},
	}}
}

// detailWide is detailScroll without the prose width cap: a repository's
// card, its code and its file preview use the width the window gives them.
func detailWide(children ...core.Node) core.Node {
	return core.Scroll{Style: fillPage, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(18), Gap: 14, MinWidth: core.Pt(0)}, Children: children},
	}}
}

// detailHead is what a detail pane starts with: the repository and number
// above the title, the title, who and when, and the buttons at the end.
func detailHead(cx *core.Scope, kicker, title string, meta, actions []core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	head := ui.Text(title, 17, ui.Semibold, colors.Text)
	head.Style.LineHeightMultiple = 1.3
	var kickerNode core.Node = core.View{}
	if kicker != "" {
		kickerNode = mono(kicker, 11, colors.Faint)
	}
	var actionRow core.Node = core.View{}
	if len(actions) > 0 {
		actionRow = row(6, actions...)
	}
	return core.View{Style: core.Style{Gap: 7}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinWidth: core.Pt(0)},
			Children: []core.Node{kickerNode, core.View{Style: fill}, actionRow}},
		head,
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Wrap: core.Wrap}, Children: meta},
	}}
}

// openButton opens what a pane shows on GitHub.
func (s *session) openButton(cx *core.Scope, url string) core.Node {
	return ui.Button{Text: tr(cx).OpenButton(), Variant: ui.ButtonOutline, Size: ui.SizeSmall, Icon: lucide.ArrowUpRight,
		OnPress: func() { s.openExternal(cx, url) }, TestID: "open-external"}
}

// copyButton puts what a pane shows on the clipboard.
func (s *session) copyButton(cx *core.Scope, url string) core.Node {
	return ui.IconButton{Icon: lucide.Link, Label: tr(cx).CopyLink(), Variant: ui.IconButtonGhost,
		Size: 26,
		OnPress: func() { s.copyLink(cx, url) }, TestID: "copy-link"}
}

// repoLink is a repository's name as a link that opens its page.
func (s *session) repoLink(cx *core.Scope, full string) core.Node {
	colors := ui.ColorsOf(cx)
	btn := ui.Text(full, 11, ui.Medium, colors.Muted)
	btn.MaxLines = 1
	return core.View{Role: core.RoleButton, Label: tr(cx).OpenRepoLink(full), TestID: "repo-link:" + full,
		OnPress: func(core.PressEvent) {
			s.goPage(pageRepos)
			s.sel.Set(target{Kind: kindRepo, Repo: full})
		}, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{btn}}
}

// searchText is a list's filter, over what the page already loaded.
func searchText(query func() string, text string) bool {
	q := strings.ToLower(strings.TrimSpace(query()))
	return q == "" || strings.Contains(strings.ToLower(text), q)
}

// noteBar is a line of explanation under a toolbar.
func noteBar(cx *core.Scope, text string) core.Node {
	colors := ui.ColorsOf(cx)
	n := ui.Text(text, 11.5, ui.Regular, colors.Faint)
	n.MaxLines = 2
	return core.View{Style: core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 7, Bottom: 7},
		Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
		Children:  []core.Node{n}}
}

// emptyNote is a note inside a list column.
func emptyNote(cx *core.Scope, icon func() *core.SVG, title, detail string) core.Node {
	colors := ui.ColorsOf(cx)
	var parts []core.Node
	parts = append(parts, row(7, ui.Icon(icon, 14, colors.Faint), ui.Text(title, 12, ui.Semibold, colors.Muted)))
	if detail != "" {
		d := ui.Text(detail, 11.5, ui.Regular, colors.Faint)
		d.MaxLines = 2
		parts = append(parts, d)
	}
	return core.View{Style: core.Style{Padding: core.All(16), Gap: 6}, Children: parts}
}
