package main

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// starsPage is the stars page: what the account starred, filed under the
// groups the user made, and the repository chosen.
func (s *session) starsPage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	options := []ui.Option[string]{selectOption("", t.StarAll())}
	for _, g := range s.st.groups() {
		options = append(options, selectOption(g.ID, g.Name))
	}
	options = append(options, selectOption("none", t.StarUngrouped()))
	count := ""
	if list, ok := s.starred.Get(); ok {
		count = t.NoteStars(len(list))
	}
	tool := toolbar(cx, []core.Node{
		ui.Select[string]{Value: s.starGroup.Get, Options: options, OnChange: s.starGroup.Set,
			TestID: "star-filter", Style: core.Style{Width: core.Pt(170)}},
		searchField(cx, s.starQuery.Get, s.starQuery.Set, t.FilterStars(), "star-search"),
	}, core.Text{Content: count, Style: core.Style{FontSize: 11.5}, StyleFunc: ui.Colored(colors.Faint)},
		ui.Button{Text: t.SettingsNewGroup(), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, Icon: lucide.FolderPlus,
			OnPress: func() { s.groupOpen.Set(true) }, TestID: "new-group"})
	list := s.listScroll("list-scroll", []core.Node{s.starList(cx)})
	return core.View{Style: fillColumn, Children: []core.Node{
		tool,
		s.split(cx, list, s.repoDetailPane(cx)),
	}}
}

// starBucket is a group's starred repositories as the list shows them.
type starBucket struct {
	id    string
	title string
	repos []repo
}

// starList is the column of stars, one heading per group.
func (s *session) starList(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return load(cx, s, s.starred, func(cx *core.Scope, list []repo) core.Node {
		filter := s.starGroup.Get()
		groups := s.st.groups()
		query := s.starQuery.Get()
		matches := func(r repo) bool {
			return searchText(func() string { return query }, r.FullName+" "+r.Description+" "+r.Language)
		}
		var buckets []starBucket
		for _, g := range groups {
			b := starBucket{id: g.ID, title: g.Name}
			for _, r := range list {
				if !matches(r) {
					continue
				}
				for _, full := range g.Repos {
					if strings.EqualFold(full, r.FullName) {
						b.repos = append(b.repos, r)
						break
					}
				}
			}
			if len(b.repos) > 0 || filter == g.ID {
				buckets = append(buckets, b)
			}
		}
		loose := starBucket{id: "loose", title: tr(cx).StarUngrouped()}
		for _, r := range list {
			if matches(r) && s.st.groupOf(r.FullName) == "" {
				loose.repos = append(loose.repos, r)
			}
		}
		if len(loose.repos) > 0 || filter == "none" || filter == "" {
			buckets = append(buckets, loose)
		}
		if filter != "" && filter != "none" {
			var kept []starBucket
			for _, b := range buckets {
				for _, g := range groups {
					if g.ID == filter && b.title == g.Name {
						kept = append(kept, b)
					}
				}
			}
			buckets = kept
		}
		var nodes []core.Node
		for _, b := range buckets {
			var rows []core.Node
			if len(b.repos) == 0 {
				rows = append(rows, core.View{Style: core.Style{Padding: core.Edges{Left: 14, Right: 12, Bottom: 10}},
					Children: []core.Node{caption(tr(cx).EmptyRepoFiles(), colors.Faint)}})
			}
			for _, r := range b.repos {
				rows = append(rows, s.repoRow(cx, r))
			}
			nodes = append(nodes, s.listSection(cx, "list:stars:"+b.id, b.title, len(b.repos), rows))
		}
		if len(buckets) == 0 {
			return emptyState(cx, lucide.Star, tr(cx).EmptyStarsGroups(), tr(cx).EmptyStarsGroupsHint())
		}
		return core.View{Children: nodes}
	})
}

// groupDialog asks for a new star group's name.
func (s *session) groupDialog(cx *core.Scope) core.Node {
	create := func() {
		s.st.addGroup(s.groupDraft.Get())
		s.groupDraft.Set("")
		s.groupOpen.Set(false)
	}
	return ui.Dialog{
		Open:         s.groupOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) { s.groupOpen.Set(open) },
		Title:        tr(cx).SettingsNewGroup(),
		Description:  tr(cx).SettingsGroupsDescription(),
		OnConfirm:    create,
		Label:        tr(cx).SettingsNewGroup(),
		TestID:       "group-dialog",
		Children: []core.Node{
			ui.Input{Value: s.groupDraft.Get, OnChange: s.groupDraft.Set, Placeholder: tr(cx).GroupNamePlaceholder(),
				Label: tr(cx).GroupName(), AutoFocus: true, ReturnKeyType: core.ReturnKeyGo,
				OnSubmit: func(string) { create() }},
		},
		Footer: []core.Node{
			ui.Button{Text: tr(cx).GroupCancel(), Variant: ui.ButtonGhost, OnPress: func() { s.groupOpen.Set(false) }},
			ui.Button{Text: tr(cx).GroupCreate(), Variant: ui.ButtonPrimary, OnPress: create, TestID: "create-group"},
		},
	}.Render(cx)
}
