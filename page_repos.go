package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// reposPage is the repositories page: the account's own and the ones it
// starred, a search over all of GitHub, and the repository chosen with its
// README.
func (s *session) reposPage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	note := ""
	if list, ok := s.repos.Get(); ok {
		note = t.NoteRepos(len(list))
	}
	if found, ok := s.found.Get(); ok && strings.TrimSpace(s.repoSearch.Get()) != "" {
		note = t.NoteFoundOnGitHub(len(found))
	}
	tool := toolbar(cx, []core.Node{
		ui.Tabs[string]{Value: s.repoTab.Get, Options: []ui.Option[string]{
			selectOption("mine", t.RepoMine()), selectOption("starred", t.RepoStarred()),
		}, OnChange: s.repoTab.Set, TestID: "repo-tabs"},
		s.searchSubmit(cx, t.SearchRepositories(), "repo-search"),
	}, core.Text{Content: note, Style: core.Style{FontSize: 11.5}, StyleFunc: ui.Colored(colors.Faint)})
	list := s.listScroll("list-scroll", []core.Node{s.repoList(cx)})
	return core.View{Style: fillColumn, Children: []core.Node{
		tool,
		s.split(cx, list, s.repoDetailPane(cx)),
	}}
}

// searchSubmit is a field that asks GitHub on Return, not as it is typed,
// so each search costs one request.
func (s *session) searchSubmit(cx *core.Scope, placeholder, testID string) core.Node {
	colors := ui.ColorsOf(cx)
	pending := func() bool {
		return strings.TrimSpace(s.repoQuery.Get()) != strings.TrimSpace(s.repoSearch.Get())
	}
	hint := core.Text{ContentFunc: func() string {
		if s.repoQuery.Get() == "" {
			return ""
		}
		if pending() {
			return tr(cx).ReturnToSearch()
		}
		return ""
	}, Style: core.Style{FontSize: 10}, StyleFunc: ui.Colored(colors.Faint)}
	return row(6,
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Width: core.Pt(230),
			Padding: core.Edges{Left: 8, Right: 4}, CornerRadius: 8, BorderWidth: 1},
			StyleFunc: func() core.Style { return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder()} },
			Children: []core.Node{
				ui.Icon(lucide.Search, 13, colors.Faint),
				grow(ui.Input{Value: s.repoQuery.Get, OnChange: s.repoQuery.Set, Placeholder: placeholder,
					Label: placeholder, Role: core.RoleSearchField, ReturnKeyType: core.ReturnKeySearch,
					OnSubmit: s.submitSearch,
					Style: core.Style{Height: core.Pt(26), BorderWidth: 0, Padding: core.Edges{Left: 0}, FontSize: 12.5,
						Background: core.Transparent}}),
				ui.IconButton{Icon: lucide.ArrowRight, Label: tr(cx).Search(), Variant: ui.IconButtonGhost,
					Size: 22,
					OnPress: func() { s.submitSearch(s.repoQuery.Get()) }, TestID: testID + "-go"},
			}},
		hint,
	)
}

// submitSearch asks GitHub for repositories matching the field.
func (s *session) submitSearch(query string) {
	if strings.TrimSpace(query) == "" {
		s.repoSearch.Set("")
		return
	}
	s.repoSearch.Set(strings.TrimSpace(query))
}

// repoList is the column of repositories: the search's results while it
// has a query, the tab's repositories otherwise.
func (s *session) repoList(cx *core.Scope) core.Node {
	query := strings.TrimSpace(s.repoSearch.Get())
	if query != "" {
		return load(cx, s, s.found, func(cx *core.Scope, list []repo) core.Node {
			if len(list) == 0 {
				return emptyState(cx, lucide.Search, tr(cx).EmptyFound(), tr(cx).EmptyFoundHint())
			}
			var nodes []core.Node
			for _, r := range list {
				nodes = append(nodes, s.repoRow(cx, r))
			}
			return core.View{Children: nodes}
		})
	}
	return load(cx, s, s.repos, func(cx *core.Scope, list []repo) core.Node {
		// The rows group by owner, and each owner's section folds: a token
		// that sees the account's, its organizations' and its collaborations'
		// repositories reads its own first, with the rest a fold away.
		var owners []string
		byOwner := map[string][]core.Node{}
		for _, r := range list {
			if !searchText(s.repoQuery.Get, r.FullName+" "+r.Description+" "+r.Language) {
				continue
			}
			owner := r.FullName
			if i := strings.Index(owner, "/"); i > 0 {
				owner = owner[:i]
			}
			if _, ok := byOwner[owner]; !ok {
				owners = append(owners, owner)
			}
			byOwner[owner] = append(byOwner[owner], s.repoRow(cx, r))
		}
		if len(owners) == 0 {
			if s.repoTab.Get() == "starred" {
				return emptyState(cx, lucide.Star, tr(cx).EmptyStars(), tr(cx).EmptyStarsHint())
			}
			return emptyState(cx, lucide.FolderGit, tr(cx).EmptyRepos(),
				tr(cx).EmptyReposHint())
		}
		var nodes []core.Node
		for _, o := range owners {
			nodes = append(nodes, s.listSection(cx, "list:repos:"+o, o, len(byOwner[o]), byOwner[o]))
		}
		return core.View{Children: nodes}
	})
}

// repoDetailPane draws the repository the selection names: its facts, its
// topics, the groups it is filed under, and its README.
func (s *session) repoDetailPane(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		t := s.sel.Get()
		if t.Kind != kindRepo || t.Repo == "" {
			return emptyState(cx, lucide.FolderGit, "No repository selected",
				"Choose one to read its README, its numbers, and its languages.")
		}
		return s.repoDetail(cx)
	})
}

// repoDetail draws the repository chosen.
func (s *session) repoDetail(cx *core.Scope) core.Node {
	return detailWide(load(cx, s, s.repoOne, func(cx *core.Scope, r repo) core.Node {
		colors := ui.ColorsOf(cx)
		url := r.HTMLURL
		if url == "" {
			url = "https://github.com/" + r.FullName
		}
		meta := []core.Node{s.repoLink(cx, r.FullName)}
		if r.Private {
			meta = append(meta, pill(cx, tr(cx).RepoPrivate(), colors.Faint()))
		}
		if r.Fork {
			meta = append(meta, pill(cx, tr(cx).RepoFork(), colors.Faint()))
		}
		if r.Archived {
			meta = append(meta, pill(cx, tr(cx).RepoArchived(), colors.Warn()))
		}
		if r.Language != "" {
			meta = append(meta, dot(cx), row(4, core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4,
				Background: languageColor(r.Language)}}, caption(r.Language, colors.Muted)))
		}
		meta = append(meta, dot(cx), caption(tr(cx).Pushed(ago(cx, r.PushedAt)), colors.Faint))

		starred := false
		if v, ok := s.starredNow.Get(); ok {
			starred = v
		}
		starLabel, starIcon := tr(cx).RepoStar(), lucide.Star
		if starred {
			starLabel, starIcon = tr(cx).RepoStarred(), lucide.StarOff
		}
		pinned := s.st.pinned(r.FullName)
		pinLabel := tr(cx).Pin()
		if pinned {
			pinLabel = tr(cx).Unpin()
		}
		actions := []core.Node{
			s.openButton(cx, url),
			ui.Button{Text: starLabel, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, Icon: starIcon,
				OnPress: func() { s.setStar(cx, r.FullName, !starred) }, TestID: "star"},
			ui.Button{Text: pinLabel, Variant: ui.ButtonGhost, Size: ui.SizeSmall, Icon: lucide.Pin,
				OnPress: func() {
					added := s.st.pin(r.FullName)
					if added {
						s.toast(ui.ToastSuccess, tr(cx).PinnedNames(r.FullName), tr(cx).PinnedNote())
					} else {
						s.toast(ui.ToastInfo, tr(cx).UnpinnedNames(r.FullName), "")
					}
				}, TestID: "pin"},
			s.copyButton(cx, url),
		}
		var parts []core.Node
		parts = append(parts, detailHead(cx, "", r.FullName, meta, actions))
		if d := strings.TrimSpace(r.Description); d != "" {
			parts = append(parts, ui.Text(d, 12.5, ui.Regular, colors.Muted))
		}
		parts = append(parts, s.repoStats(cx, r))
		if len(r.Topics) > 0 {
			var chips []core.Node
			for _, topic := range r.Topics {
				chips = append(chips, pill(cx, topic, colors.Info()))
			}
			parts = append(parts, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 6}, Children: chips})
		}
		if starred {
			parts = append(parts, s.groupsCard(cx, r.FullName))
		}
		parts = append(parts, s.repoTabs(cx, r))
		return core.View{Style: core.Style{Gap: 13, MinWidth: core.Pt(0)}, Children: parts}
	}))
}

// repoTabs is what a repository's detail shows under its facts: its code,
// with the files of the folder the code tab is on, or its README.
func (s *session) repoTabs(cx *core.Scope, r repo) core.Node {
	colors := ui.ColorsOf(cx)
	show := func(view string) {
		s.repoView.Set(view)
		s.codeQuery.Set("")
	}
	tabs := row(8,
		ui.Tabs[string]{Value: s.repoView.Get, Options: []ui.Option[string]{
			selectOption(repoTabCode, tr(cx).Code()), selectOption(repoTabReadme, "README"),
		}, OnChange: show, TestID: "file-tabs"})
	var body core.Node = core.View{}
	if s.repoView.Get() == repoTabReadme {
		body = s.readmePane(cx, r)
	} else {
		body = s.codePane(cx, r)
	}
	return core.View{Style: core.Style{Gap: 10, MinWidth: core.Pt(0)}, Children: []core.Node{
		row(10, tabs, core.View{Style: fill}, mono(s.branchName(cx), 11, colors.Faint)),
		body,
	}}
}

// branchName is the version the code tab reads: the repository's default
// branch until a tab of it is chosen.
func (s *session) branchName(cx *core.Scope) string {
	switch s.codeRef.Get() {
	case refDefault:
		return ""
	case refLatest:
		return tr(cx).VersionLatest()
	}
	return s.codeRef.Get()
}

// codePane is the code tab: where in the repository the folder is, the
// folders and files it holds, the file opened from it, and the way back to
// the default branch.
func (s *session) codePane(cx *core.Scope, r repo) core.Node {
	colors := ui.ColorsOf(cx)
	dir := s.codePath.Get()
	ref := s.codeRef.Get()
	branch := r.DefaultBr
	if branch == "" {
		branch = tr(cx).VersionBranch()
	}
	later := ref != refDefault
	head := []core.Node{ui.Text(tr(cx).Code(), 12, ui.Semibold, colors.Text)}
	if later {
		head = append(head, pill(cx, s.branchName(cx), colors.Info()))
	}
	head = append(head, core.View{Style: fill})
	if later {
		head = append(head, ui.Button{Text: tr(cx).VersionBack(branch), Variant: ui.ButtonGhost, Size: ui.SizeSmall,
			Icon: lucide.CornerUpLeft, OnPress: func() { s.openDir(r.FullName, "", refDefault) }, TestID: "code-branch-back"})
	} else if dir != "" {
		head = append(head, ui.Button{Text: tr(cx).DirUp(), Variant: ui.ButtonGhost, Size: ui.SizeSmall, Icon: lucide.ArrowUp,
			OnPress: func() { s.openDir(r.FullName, upDir(dir), ref) }, TestID: "code-up"})
	}
	if !later {
		head = append(head, s.versionSelect(cx, r))
	}

	parts := []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
		Padding: core.Symmetric(9, 12), Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
		Children:  head}}
	if dir != "" && !later {
		parts = append(parts, s.breadcrumb(cx, r, dir))
	}

	var listing core.Node
	if dir == "" && !later {
		listing = core.View{Children: []core.Node{s.versionsRow(cx, r),
			load(cx, s, s.rootFiles, func(cx *core.Scope, list []fileEntry) core.Node {
				return s.dirListing(cx, r, "", list)
			})}}
	} else {
		listing = load(cx, s, s.dirFiles, func(cx *core.Scope, list []fileEntry) core.Node {
			return s.dirListing(cx, r, dir, list)
		})
	}

	// A file open puts the folder beside it, each in a column that scrolls
	// on its own: the file's text is read next to the list it was picked
	// from, never below it, where it would be scrolled past. The strip at
	// the list's edge folds the whole column away, and the file reads at
	// full width, and brings the list back the same way.
	if file := s.openFile.Get(); file != "" {
		listCol := core.View{Style: core.Style{Width: core.Pct(38), FlexShrink: 0, MinWidth: core.Pt(150),
			Borders: core.Edges{Right: 1}, Overflow: core.Hidden},
			StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Right: colors.Line()}} },
			Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(3, 6)},
					Children: []core.Node{ui.IconButton{Icon: lucide.PanelLeftClose, Label: tr(cx).FileListHide(),
						Variant: ui.IconButtonGhost, Size: 22,
						OnPress:  func() { s.fileListOpen.Set(false) }, TestID: "file-list-fold"}}},
				core.Scroll{Style: fillPage, Children: []core.Node{core.View{Style: core.Style{MinWidth: core.Pt(0)}, Children: []core.Node{listing}}}},
			}}
		fileCol := core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Overflow: core.Hidden},
			Children: []core.Node{load(cx, s, s.fileOne, func(cx *core.Scope, f fileContent) core.Node {
				return s.fileCard(cx, f, ref)
			})}}
		if !s.fileListOpen.Get() {
			listCol = core.View{Style: core.Style{Width: core.Pt(28), FlexShrink: 0,
				AlignItems: core.AlignStart, Padding: core.Edges{Top: 3},
				Borders: core.Edges{Right: 1}, Overflow: core.Hidden},
				StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Right: colors.Line()}} },
				Children: []core.Node{ui.IconButton{Icon: lucide.PanelLeftOpen, Label: tr(cx).FileListShow(),
					Variant: ui.IconButtonGhost, Size: 22,
					OnPress:  func() { s.fileListOpen.Set(true) }, TestID: "file-list-open"}}}
		}
		parts = append(parts, core.View{Style: core.Style{Direction: core.Row, FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
			Children: []core.Node{listCol, fileCol}})
		return card(cx, "", nil, parts...)
	}
	parts = append(parts, listing)
	return card(cx, "", nil, parts...)
}

// versionSelect offers the versions the repository's code can be read at:
// its default branch, and its newest release.
func (s *session) versionSelect(cx *core.Scope, r repo) core.Node {
	branch := r.DefaultBr
	if branch == "" {
		branch = tr(cx).VersionBranch()
	}
	return ui.Select[string]{Value: func() string {
		if v := s.codeRef.Get(); v != refDefault {
			return v
		}
		return refDefault
	}, Options: []ui.Option[string]{
		selectOption(refDefault, branch), selectOption(refLatest, tr(cx).VersionLatest()),
	}, OnChange: func(v string) { s.openDir(r.FullName, "", v) }, TestID: "code-version",
		Style: core.Style{Width: core.Pt(170)}}
}

// versionsRow is the line under a repository's root listing that says the
// code shown is the default branch's, and offers the release instead.
func (s *session) versionsRow(cx *core.Scope, r repo) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(7, 12),
		Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Inset(), BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
		Children: []core.Node{
			ui.Icon(lucide.GitBranch, 12, colors.Faint),
			mono(r.DefaultBr, 11, colors.Muted),
			core.View{Style: fill},
			ui.Link{Text: tr(cx).VersionLatest(), Href: "#", OnPress: func() { s.openDir(r.FullName, "", refLatest) }},
		}}
}

// breadcrumb is the path of the folder the code tab shows, each step a way
// back to it.
func (s *session) breadcrumb(cx *core.Scope, r repo, dir string) core.Node {
	colors := ui.ColorsOf(cx)
	steps := []core.Node{
		core.View{Role: core.RoleButton, Label: tr(cx).DirRoot(), TestID: "crumb-root",
			OnPress:          func(core.PressEvent) { s.openDir(r.FullName, "", s.codeRef.Get()) },
			Style:            core.Style{Direction: core.Row, AlignItems: core.AlignCenter},
			Children:         []core.Node{mono(r.Name, 11, colors.Muted)}},
	}
	for _, c := range crumbs(dir) {
		c := c
		steps = append(steps, ui.Icon(lucide.ChevronRight, 11, colors.Faint))
		label := ui.Text(c.Name, 11, ui.Medium, colors.Muted)
		label.MaxLines = 1
		steps = append(steps, core.View{Role: core.RoleButton, Label: tr(cx).DirOpen(c.Path), TestID: "crumb:" + c.Path,
			OnPress:  func(core.PressEvent) { s.openDir(r.FullName, c.Path, s.codeRef.Get()) },
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter},
			Children: []core.Node{label}})
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Wrap: core.Wrap,
		Padding: core.Symmetric(7, 12), Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
		Children:  steps}
}

// dirListing is a folder's rows: its folders first, then its files, each
// opening, and the one open marked. A folder the tree holds open keeps its
// children where it stands, each nested a step further in.
func (s *session) dirListing(cx *core.Scope, r repo, dir string, list []fileEntry) core.Node {
	query := s.codeQuery.Get()
	shown := make([]fileEntry, 0, len(list))
	for _, f := range sortEntries(list) {
		if searchText(s.codeQuery.Get, f.Name) {
			shown = append(shown, f)
		}
	}
	if len(shown) == 0 {
		if len(list) == 0 {
			return emptyNote(cx, lucide.FolderOpen, tr(cx).EmptyMatches(), tr(cx).EmptyFolderHint())
		}
		return emptyNote(cx, lucide.FileSearch, tr(cx).EmptyFound(), tr(cx).EmptyNoFileMatches(strings.TrimSpace(query)))
	}
	return core.View{Children: s.treeRows(cx, r, shown, dir, 0)}
}

// treeRows draws the rows of a folder's listing: a folder the tree holds
// open is followed by its own rows, nested a step further in.
func (s *session) treeRows(cx *core.Scope, r repo, list []fileEntry, dir string, depth int) []core.Node {
	var rows []core.Node
	for _, f := range list {
		if f.Type != "dir" {
			rows = append(rows, s.fileRow(cx, r, f, dir, depth))
			continue
		}
		rows = append(rows, s.dirRow(cx, r, f, depth))
		key := treeKey{Repo: r.FullName, Ref: s.codeRef.Get(), Path: f.Path}
		children, open, ready := s.tree.Get().treeOpen(key)
		if open && ready {
			rows = append(rows, s.treeRows(cx, r, sortEntries(children), f.Path, depth+1)...)
			continue
		}
		if open {
			rows = append(rows, s.treeLoadingRow(cx, f, depth+1))
		}
	}
	return rows
}

// treeLoadingRow is the placeholder under a folder whose contents are still
// on their way.
func (s *session) treeLoadingRow(cx *core.Scope, f fileEntry, depth int) core.Node {
	colors := ui.ColorsOf(cx)
	return indentRow(core.View{TestID: "tree-loading:" + f.Path,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: core.Edges{Left: 34, Top: 6, Bottom: 6}},
		Children: []core.Node{
			ui.Spinner{Size: 11},
			caption(f.Name, colors.Faint),
		}}, depth)
}

// indentRow nests a row depth steps into the tree: the row keeps its width,
// its content moves in.
func indentRow(node core.Node, depth int) core.Node {
	if depth == 0 {
		return node
	}
	return core.View{Style: core.Style{Padding: core.Edges{Left: core.Points(float32(depth) * 14)}},
		Children: []core.Node{node}}
}

// dirRow is one folder of the file list: a chevron that opens and folds its
// children where they stand, then the row itself, which still opens the
// folder the list's old way.
func (s *session) dirRow(cx *core.Scope, r repo, f fileEntry, depth int) core.Node {
	colors := ui.ColorsOf(cx)
	ref := s.codeRef.Get()
	chevron := lucide.ChevronRight
	if s.tree.Get().open[treeKey{Repo: r.FullName, Ref: ref, Path: f.Path}] {
		chevron = lucide.ChevronDown
	}
	fold := core.View{Role: core.RoleButton, Label: tr(cx).DirOpen(f.Path), TestID: "fold:" + f.Path,
		OnPress: func(core.PressEvent) { s.treeToggle(cx, r, f) },
		Style:   core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(2, 2)},
		Children: []core.Node{ui.Icon(chevron, 12, colors.Faint)}}
	return indentRow(listRow(cx, func() bool { return false },
		func() { s.openDir(r.FullName, f.Path, ref) },
		"file-"+f.Path, []core.Node{
			row(8,
				fold,
				ui.Icon(lucide.Folder, 14, colors.Accent),
				grow(fileName(f.Name, colors.Text)),
				mono(fileSize(cx, f), 10.5, colors.Faint),
			),
		}), depth)
}

// fileRow is one entry of a folder: its glyph, its name and its size.
func (s *session) fileRow(cx *core.Scope, r repo, f fileEntry, dir string, depth int) core.Node {
	colors := ui.ColorsOf(cx)
	ref := s.codeRef.Get()
	icon, tone := lucide.FileCode, colors.Faint
	switch {
	case f.Type == "submodule":
		icon, tone = lucide.FolderGit, colors.Muted
	case readmeFile(f):
		icon, tone = lucide.FileText, colors.Info
	}
	open := func() {
		if f.Type == "submodule" {
			s.toast(ui.ToastInfo, tr(cx).SubmoduleIs(f.Name), tr(cx).SubmoduleNote())
			return
		}
		s.openFileIn(r.FullName, f.Path, ref)
	}
	picked := func() bool { return s.openFile.Get() == f.Path }
	node := listRow(cx, picked, open, "file-"+f.Path, []core.Node{
		row(8,
			ui.Icon(icon, 14, ui.Fixed(tone())),
			grow(fileName(f.Name, colors.Text)),
			mono(fileSize(cx, f), 10.5, colors.Faint),
		),
	})
	return indentRow(node, depth)
}

// fileName is a listing's name, on one line.
func fileName(name string, c func() core.Color) core.Text {
	t := ui.Text(name, 12.5, ui.Medium, c)
	t.MaxLines = 1
	return t
}

// fileSize is what a folder entry says of its size: bytes for a file, and
// the kind for what is not one.
func fileSize(cx *core.Scope, f fileEntry) string {
	switch f.Type {
	case "dir":
		return tr(cx).Folder()
	case "submodule":
		return tr(cx).Submodule()
	}
	switch {
	case f.Size < 1024:
		return fmt.Sprintf("%d B", f.Size)
	case f.Size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(f.Size)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(f.Size)/(1024*1024))
	}
}

// fileCard is a file opened from a folder: its name and size, and its text
// in a pane that scrolls on its own, with its own way to the raw file.
func (s *session) fileCard(cx *core.Scope, f fileContent, ref string) core.Node {
	colors := ui.ColorsOf(cx)
	name := f.Path
	head := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
		Padding: core.Symmetric(9, 12), Borders: core.Edges{Bottom: 1}},
		StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
		Children: []core.Node{
			ui.Icon(lucide.FileCode, 13, colors.Faint),
			grow(mono(name, 11, colors.Text)),
			caption(fileSize(cx, fileEntry{Size: f.Size}), colors.Faint),
			ui.IconButton{Icon: lucide.X, Label: tr(cx).CloseFile(), Variant: ui.IconButtonGhost, Size: 22,
				OnPress: func() { s.openFile.Set("") }, TestID: "file-close"},
		}}
	var body core.Node
	switch {
	case f.Binary:
		body = emptyNote(cx, lucide.File, tr(cx).FileBinary(),
			tr(cx).FileBinaryNote())
	case f.Text == "" && f.Size > 0:
		body = emptyNote(cx, lucide.FileSearch, tr(cx).FileTooBig(),
			tr(cx).FileTooBigNote())
	case f.Text == "":
		body = emptyNote(cx, lucide.File, tr(cx).FileEmpty(), tr(cx).FileEmptyNote())
	default:
		body = codeLines(cx, f.Text)
	}
	open := f.Path
	if ref != refDefault {
		open += "?ref=" + ref
	}
	return core.View{Style: core.Style{CornerRadius: 10, BorderWidth: 1, Overflow: core.Hidden, MinWidth: core.Pt(0),
		FlexGrow: 1, MinHeight: core.Pt(0)},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} },
		Children:  []core.Node{head, grow(body)}}
}

// codeLines draws a file's text with its line numbers as wide as the count
// needs, so the figures line up down the file. The source selects together,
// one run across the lines, and copies without the numbers.
func codeLines(cx *core.Scope, text string) core.Node {
	colors := ui.ColorsOf(cx)
	selection := cx.Palette().Selection
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	width := core.Points(len(fmt.Sprintf("%d", len(lines)))*7 + 16)
	cells := make([]core.Node, 0, len(lines))
	for i, line := range lines {
		number := mono(fmt.Sprintf("%d", i+1), 11, colors.Faint)
		number.Style.TextAlign = core.TextAlignEnd
		number.Style.Width = core.Pt(width)
		number.MaxLines = 1
		number.Selectable = core.SelectableOff
		body := core.Text{Content: line, Style: core.Style{FontFamily: core.FontMonospace, FontSize: 11.5, MinWidth: core.Pt(0), SelectionColor: selection}}
		body.StyleFunc = ui.Colored(colors.Code)
		body.MaxLines = 1
		cells = append(cells, core.View{Style: core.Style{Direction: core.Row, Gap: 10, MinWidth: core.Pt(0)}, Children: []core.Node{number, body}})
	}
	inner := core.View{Style: core.Style{Gap: 2, Padding: core.Symmetric(10, 12), MinWidth: core.Pt(0), SelectionColor: selection,
		UserSelect: core.UserSelectText},
		Selectable: true, Children: cells}
	return core.Scroll{Style: core.Style{FlexGrow: 1, Width: core.Pct(100), MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Inset()} },
		Children:  []core.Node{inner}}
}

// readmePane is the README tab: the README's prose, and the way to read
// the other language when a repository keeps one.
func (s *session) readmePane(cx *core.Scope, r repo) core.Node {
	colors := ui.ColorsOf(cx)
	return load(cx, s, s.readmeChoice, func(cx *core.Scope, doc readmeDoc) core.Node {
		var body core.Node
		if strings.TrimSpace(doc.Text) == "" {
			body = emptyNote(cx, lucide.FileText, tr(cx).NoReadme(),
				tr(cx).NoReadmeNote())
		} else {
			body = s.md(cx, doc.Text)
		}
		return card(cx, "README", caption(doc.Name, colors.Faint),
			core.View{Style: core.Style{Padding: core.All(14)}, Children: []core.Node{body}})
	})
}
func (s *session) repoStats(cx *core.Scope, r repo) core.Node {
	colors := ui.ColorsOf(cx)
	stat := func(icon func() *core.SVG, value int, label string) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
			Children: []core.Node{ui.Icon(icon, 12, colors.Faint), mono(fmt.Sprintf("%d", value), 12, colors.Text), caption(label, colors.Faint)}}
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, Wrap: core.Wrap,
		Padding: core.Symmetric(8, 12), CornerRadius: 9, BorderWidth: 1},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Inset(), BorderColor: colors.Line()} },
		Children: []core.Node{
			stat(lucide.Star, r.Stars, tr(cx).StatStars()),
			stat(lucide.GitFork, r.Forks, tr(cx).StatForks()),
			stat(lucide.CircleDot, r.Issues, tr(cx).StatIssues()),
			stat(lucide.Eye, r.Watchers, tr(cx).StatWatch()),
			core.View{Style: fill},
			mono(r.DefaultBr, 11.5, colors.Faint),
		}}
}

// setStar stars a repository or takes the star back, then reloads what
// shows it.
func (s *session) setStar(cx *core.Scope, fullName string, on bool) {
	s.async(cx, func(ctx context.Context) error {
		return s.cl.Star(ctx, fullName, on)
	}, func(err error) {
		if err != nil {
			s.fail(tr(cx).StarFailed(), err)
			return
		}
		s.starredNow.Refetch()
		s.starred.Refetch()
		if on {
			s.toast(ui.ToastSuccess, tr(cx).StarredNames(fullName), "")
			return
		}
		s.toast(ui.ToastInfo, tr(cx).UnstarredNames(fullName), "")
	})
}

// groupsCard files a starred repository under the user's star groups.
func (s *session) groupsCard(cx *core.Scope, fullName string) core.Node {
	colors := ui.ColorsOf(cx)
	groups := s.st.groups()
	if len(groups) == 0 {
		return core.View{}
	}
	chips := make([]core.Node, 0, len(groups))
	for _, g := range groups {
		g := g
		on := false
		for _, r := range g.Repos {
			if strings.EqualFold(r, fullName) {
				on = true
			}
		}
		label := g.Name
		variant := ui.ButtonGhost
		if on {
			variant = ui.ButtonSecondary
			label = "✓ " + g.Name
		}
		chips = append(chips, ui.Button{Text: label, Variant: variant, Size: ui.SizeSmall,
			OnPress: func() { s.st.toggleInGroup(g.ID, fullName) }, TestID: "group-" + g.ID})
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Wrap: core.Wrap},
		Children: append([]core.Node{caption(tr(cx).GroupsLabel(), colors.Faint)}, chips...)}
}
