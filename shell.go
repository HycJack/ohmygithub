package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/HycJack/ohmygithub/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// bindKeys gives the window its shortcuts: one per page, and the ones the
// palette and the settings show.
func (s *session) bindKeys(cx *core.Scope) {
	pages := []string{pagePulse, pageInbox, pagePulls, pageIssues, pageActions, pageRepos, pageStars}
	for i, page := range pages {
		page := page
		cx.OnKey(fmt.Sprintf("mod+%d", i+1), func() { s.goPage(page) })
	}
	cx.OnKey("mod+k", func() { s.paletteOpen.Set(true) })
	cx.OnKey("mod+r", s.refresh)
	cx.OnKey("mod+,", func() { s.settingsOpen.Set(true) })
}

// shell is the window: the sidebar, the header that names the page, and
// the page itself.
func (s *session) shell(cx *core.Scope) core.Node {
	return ui.SidebarShell{
		Variant:      ui.SidebarShellInset,
		Open:         s.sidebarOpen.Get,
		OnOpenChange: s.sidebarOpen.Set,
		ToggleLabel:  tr(cx).SidebarLabel(),
		ResizeLabel:  tr(cx).SidebarWidth(),
		DefaultWidth: sidebarWidth, MinWidth: sidebarWidth, MaxWidth: sidebarWidth,
		Sidebar: []core.Node{s.sidebar(cx)},
		Header:  []core.Node{core.Func(s.pageTitle)},
		Actions: []core.Node{core.Func(s.headerActions)},
		Content: []core.Node{s.pageSlot()},
		TestID:  "shell",
	}.Render(cx)
}

// pageSlot holds the page shown, its toolbar included. Each page keeps a
// Dynamic of its own, made once: a page re-rendered because something in it
// changed rebuilds its part only, so what it holds — the list's scroll
// offset, most of all — stays where the user put it. One Dynamic for all
// pages would rebuild the whole page on every change.
func (s *session) pageSlot() core.Node {
	var slots = map[string]core.Dynamic{}
	for _, p := range []struct {
		page string
		body func(cx *core.Scope) core.Node
	}{
		{pageInbox, s.inboxPage}, {pagePulls, s.pullsPage}, {pageIssues, s.issuesPage},
		{pageActions, s.actionsPage}, {pageRepos, s.reposPage}, {pageStars, s.starsPage},
		{pagePulse, s.pulsePage},
	} {
		slots[p.page] = core.Dynamic(p.body)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node { return slots[s.page.Get()](cx) })
}

// headerActions ends the header: the palette's opener, a refresh, and the
// settings.
func (s *session) headerActions(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	command := core.View{
		Role: core.RoleButton, Label: tr(cx).CommandLabel(), TestID: "command-trigger",
		OnPress: func(core.PressEvent) { s.paletteOpen.Set(true) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(26), Width: core.Pt(188),
			Padding: core.Symmetric(0, 8), CornerRadius: 8, BorderWidth: 1},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder()}
		},
		Children: []core.Node{
			ui.Icon(lucide.Search, 13, colors.Faint),
			ui.Text(tr(cx).CommandHint(), 12, ui.Regular, colors.Faint),
			core.View{Style: fill},
			mono(cx.KeyLabel("mod+k"), 10.5, colors.Faint),
		},
	}
	return row(6,
		command,
		ui.IconButton{Icon: lucide.RefreshCw, Label: tr(cx).Refresh(), Variant: ui.IconButtonGhost,
			Size: 26,
			OnPress: s.refresh, TestID: "refresh"},
		ui.IconButton{Icon: lucide.Settings, Label: "Settings", Variant: ui.IconButtonGhost,
			Size: 26,
			OnPress: func() { s.settingsOpen.Set(true) }, TestID: "settings"},
	)
}

// sidebar is the navigation, as icons alone: the pages, then the pinned
// repositories.
func (s *session) sidebar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	brand := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Padding: core.Symmetric(6, 0)}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(26), Height: core.Pt(26), CornerRadius: 7, AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter}, StyleFunc: func() core.Style { return core.Style{Background: colors.AccentFill()} },
			Children: []core.Node{ui.Icon(lucide.GitPullRequestArrow, 15, ui.Fixed(colors.OnAccent()))}},
	}}
	nav := ui.Sidebar{
		SectionsFunc: func() []ui.SidebarSection { return s.sections(cx) },
		Selected:     s.sidebarSelected,
		OnSelect:     s.choose,
		TestID:       "nav",
	}
	return core.View{Style: fillColumn, Children: []core.Node{
		brand,
		grow(nav),
		s.sidebarFooter(cx),
	}}
}

// sidebarWidth is the sidebar's width: one 32-point icon wide, with the
// padding a row needs on each side.
const sidebarWidth core.Points = 56

// sections is the navigation: the pages as icons, each named in a tooltip,
// and the pinned repositories.
func (s *session) sections(cx *core.Scope) []ui.SidebarSection {
	colors := ui.ColorsOf(cx)
	unread := 0
	if list, ok := s.notifs.Get(); ok {
		for _, n := range list {
			if n.Unread {
				unread++
			}
		}
	}
	// badged marks an icon with a count, as a dot at its corner: the
	// sidebar has no room beside it for the number.
	badged := func(icon func() *core.SVG, n int) core.Node {
		glyph := ui.Icon(icon, 17, colors.Accent)
		if n <= 0 {
			return glyph
		}
		return core.View{Style: core.Style{Width: core.Pt(21), Height: core.Pt(21), AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter, Position: core.Relative}, Children: []core.Node{glyph,
			core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(-1), Right: core.Pt(-1),
				Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 999},
				StyleFunc: func() core.Style { return core.Style{Background: colors.Accent()} }}}}
	}
	// item is one page: its icon, centered, named in a tooltip the pointer
	// shows and a reader says.
	item := func(id, text string, icon func() *core.SVG, n int) ui.SidebarItem {
		return ui.SidebarItem{ID: id, Text: text, Icon: icon, TestID: "nav-" + id,
			Content: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, FlexGrow: 1, MinWidth: core.Pt(0)},
				Tooltip:  tipBubble(cx, text),
				Children: []core.Node{badged(icon, n)}}}
	}
	t := tr(cx)
	// A group folds as the user left it: the settings keep which ones are
	// closed, so the sidebar opens on the same shape next run.
	workOpen, setWorkOpen := s.fold(cx, "work")
	codeOpen, setCodeOpen := s.fold(cx, "code")
	work := ui.SidebarSection{Title: t.NavWork(), Collapsible: true, TestID: "section-work",
		Open: workOpen, OnOpenChange: setWorkOpen,
		Items: []ui.SidebarItem{
			item(pagePulse, t.NavPulse(), lucide.Activity, 0),
			item(pageInbox, t.NavInbox(), lucide.Inbox, unread),
			item(pagePulls, t.NavPulls(), lucide.GitPullRequest, 0),
			item(pageIssues, t.NavIssues(), lucide.CircleDot, 0),
			item(pageActions, t.NavActions(), lucide.Play, 0),
		}}
	code := ui.SidebarSection{Title: t.NavCode(), Collapsible: true, TestID: "section-code",
		Open: codeOpen, OnOpenChange: setCodeOpen,
		Items: []ui.SidebarItem{
			item(pageRepos, t.NavRepos(), lucide.FolderGit, 0),
			item(pageStars, t.NavStars(), lucide.Star, 0),
		}}
	out := []ui.SidebarSection{work, code}
	if pins := s.st.get().Pins; len(pins) > 0 {
		items := make([]ui.SidebarItem, 0, len(pins))
		for _, full := range pins {
			full := full
			name := full
			if i := strings.LastIndex(full, "/"); i >= 0 {
				name = full[i+1:]
			}
			items = append(items, ui.SidebarItem{ID: "repo:" + full, Text: name, Icon: lucide.Bookmark,
				TestID: "pin-" + full,
				Content: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter,
					JustifyContent: core.JustifyCenter, FlexGrow: 1, MinWidth: core.Pt(0)},
					Children: []core.Node{ui.Icon(lucide.Bookmark, 16, colors.Faint)}},
				Menu: []core.Node{
					ui.MenuItem{Text: tr(cx).OpenOnGitHub(), Icon: lucide.ExternalLink, OnSelect: func() {
						s.openExternal(cx, "https://github.com/"+full)
					}},
					ui.MenuItem{Text: tr(cx).Unpin(), Icon: lucide.Pin, OnSelect: func() { s.st.pin(full) }},
				}})
		}
		pinsOpen, setPinsOpen := s.fold(cx, "pins")
		out = append(out, ui.SidebarSection{Title: tr(cx).PinPrefix(), Collapsible: true, TestID: "section-pins",
			Open: pinsOpen, OnOpenChange: setPinsOpen, Items: items})
	}
	return out
}

// fold is a section's folding state, made once per section and kept in the
// settings: the navigation's groups and the lists' sections open as the
// user left them.
func (s *session) fold(cx *core.Scope, name string) (func() bool, func(open bool)) {
	sig, ok := s.folds[name]
	if !ok {
		open := true
		for _, closed := range s.st.get().ClosedSections {
			if closed == name {
				open = false
			}
		}
		sig = core.NewSignal(cx, open)
		s.folds[name] = sig
	}
	return sig.Get, func(open bool) {
		sig.Set(open)
		s.st.update(func(set *settings) {
			kept := make([]string, 0, len(set.ClosedSections)+1)
			for _, closed := range set.ClosedSections {
				if closed != name {
					kept = append(kept, closed)
				}
			}
			if !open {
				kept = append(kept, name)
			}
			set.ClosedSections = kept
		})
	}
}

// sidebarSelected names the row the navigation marks: the page, or the
// repository a detail pane shows.
func (s *session) sidebarSelected() string {
	if s.page.Get() == pageRepos {
		if t := s.sel.Get(); t.Kind == kindRepo && s.st.pinned(t.Repo) {
			return "repo:" + t.Repo
		}
	}
	return s.page.Get()
}

// choose is what a navigation row does.
func (s *session) choose(id string) {
	if full, ok := strings.CutPrefix(id, "repo:"); ok {
		s.goPage(pageRepos)
		if prev := s.sel.Get(); prev != (target{Kind: kindRepo, Repo: full}) {
			s.sel.Set(target{Kind: kindRepo, Repo: full})
		}
		return
	}
	s.goPage(id)
}

// sidebarFooter is the account and the settings at the sidebar's foot, the
// account's name in the menu it opens rather than beside its avatar.
func (s *session) sidebarFooter(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	var account core.Node
	if a := s.st.active(); a != nil {
		account = ui.Menu{
			Face: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Width: core.Pt(30), Height: core.Pt(30), CornerRadius: 8},
				Tooltip:  tipBubble(cx, a.Login),
				Children: []core.Node{ui.Avatar{Name: a.Login, Image: core.Src(a.Avatar), Size: 22}}},
			Placement: core.PlaceBottom,
			Label:     tr(cx).SettingsAccount(),
			TestID:    "account-menu",
			Children:  s.accountItems(cx),
		}.Render(cx)
	} else {
		account = ui.IconButton{Icon: lucide.LogIn, Label: tr(cx).WelcomeTitle(), Variant: ui.IconButtonGhost,
			Size: 26,
			OnPress: func() { s.settingsOpen.Set(true) }, TestID: "connect"}
	}
	return core.View{Style: core.Style{Gap: 6, Padding: core.Edges{Left: 4, Right: 4, Top: 8, Bottom: 10}, Borders: core.Edges{Top: 1},
		AlignItems: core.AlignCenter},
		StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Top: colors.Line()}} },
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 2,
				MinHeight: core.Pt(30)},
				Children: []core.Node{account,
					ui.IconButton{Icon: lucide.Settings, Label: tr(cx).Settings(), Variant: ui.IconButtonGhost,
						Size: 24,
						OnPress: func() { s.settingsOpen.Set(true) }, TestID: "footer-settings"}}},
			s.rateLine(cx),
		}}
}

// rateLine is how much of GitHub's rate limit is left, as a count and a
// hairline of what remains.
// rateLine is how much of GitHub's rate limit is left, as a hairline of
// what remains: the count it stands for shows as the pointer rests on it.
func (s *session) rateLine(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	limit := s.cl.limit()
	if !limit.Known {
		return core.View{Style: core.Style{Padding: core.Edges{Bottom: 2}}}
	}
	share := 0.0
	if limit.Limit > 0 {
		share = float64(limit.Remaining) / float64(limit.Limit)
	}
	tone := colors.Up
	if share < 0.15 {
		tone = colors.Danger
	} else if share < 0.4 {
		tone = colors.Warn
	}
	return core.View{Style: core.Style{Padding: core.Edges{Left: 8, Right: 8}},
		Tooltip: tipBubble(cx, tr(cx).NoteApiRate(limit.Remaining, limit.Limit)),
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(30), Height: core.Pt(2), CornerRadius: 1, Overflow: core.Hidden, Background: colors.Track()},
				Children: []core.Node{core.View{Style: core.Style{Width: core.Pct(float32(share * 100)), Height: core.Pt(2), Background: tone()}}}},
		}}
}

// accountItems is the account menu: one checkable row per account, and
// what can be done with them.
func (s *session) accountItems(cx *core.Scope) []core.Node {
	set := s.st.get()
	items := make([]core.Node, 0, len(set.Accounts)+3)
	for i, a := range set.Accounts {
		i, a := i, a
		items = append(items, ui.MenuItem{
			Text: a.Login, Icon: lucide.User, Checked: func() bool { return s.st.get().Active == i },
			OnSelect: func() {
				s.st.useAccount(i)
				s.epoch.Update(func(e int) int { return e + 1 })
				s.toast(ui.ToastSuccess, tr(cx).SwitchedToast(a.Login), tr(cx).WelcomeReload())
			},
			TestID: "account-" + a.Login,
		})
	}
	items = append(items,
		core.View{Style: core.Style{Height: core.Pt(1), Margin: core.Symmetric(4, 0)},
			StyleFunc: func() core.Style { return core.Style{Background: ui.ColorsOf(cx).Line()} }},
		ui.MenuItem{Text: tr(cx).SettingsAddAccount(), Icon: lucide.Plus, OnSelect: func() {
			s.settingsCat.Set("account")
			s.settingsOpen.Set(true)
		}},
		ui.MenuItem{Text: tr(cx).Settings(), Icon: lucide.Settings, Shortcut: "mod+,", OnSelect: func() { s.settingsOpen.Set(true) }},
	)
	return items
}

// palette is the command palette: the pages, the accounts, what can be
// done now, and the repositories already in hand.
func (s *session) palette(cx *core.Scope) core.Node {
	command := ui.Command{
		Placeholder:       tr(cx).CommandPlaceholder(),
		SearchLabel:       tr(cx).CommandLabel(),
		Empty:             tr(cx).CommandNothing(),
		AutoFocus:         true,
		TestID:            "palette",
		Items:             func() []base.CommandItem { return s.commandItems(cx) },
		OnSelect:          func(id string) { s.paletteOpen.Set(false); s.runCommand(cx, id) },
		OnCancel:          func() { s.paletteOpen.Set(false) },
		OnHighlightChange: func(highlighted *string) {},
	}
	return ui.CommandDialog{
		Open:         s.paletteOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) { s.paletteOpen.Set(open) },
		Command:      command,
		TestID:       "command-dialog",
	}.Render(cx)
}

// commandItems is what the palette offers.
func (s *session) commandItems(cx *core.Scope) []base.CommandItem {
	words := tr(cx)
	titles := []struct{ page, label string }{
		{pagePulse, words.NavPulse()}, {pageInbox, words.NavInbox()}, {pagePulls, words.NavPulls()}, {pageIssues, words.NavIssues()},
		{pageActions, words.NavActions()}, {pageRepos, words.NavRepos()}, {pageStars, words.NavStars()},
	}
	items := make([]base.CommandItem, 0, 24)
	for i, t := range titles {
		items = append(items, base.CommandItem{ID: "page:" + t.page, Label: words.CommandGo(t.label), Group: words.CommandPages(),
			Shortcut: fmt.Sprintf("mod+%d", i+1), Icon: lucide.ArrowRight()})
	}
	items = append(items,
		base.CommandItem{ID: "act:refresh", Label: words.RefreshButton(), Group: words.CommandActionsGroup(), Shortcut: "mod+r", Icon: lucide.RefreshCw()},
		base.CommandItem{ID: "act:settings", Label: words.SettingsButton(), Group: words.CommandActionsGroup(), Shortcut: "mod+,", Icon: lucide.Settings()},
		base.CommandItem{ID: "act:language", Label: words.SettingsLanguage(), Group: words.CommandActionsGroup(), Icon: lucide.Languages()},
		base.CommandItem{ID: "act:github", Label: words.CommandGitHub(), Group: words.CommandActionsGroup(), Icon: lucide.ExternalLink()},
		base.CommandItem{ID: "act:markread", Label: words.MarkAllRead(), Group: words.CommandActionsGroup(), Icon: lucide.MailCheck()},
	)
	for i, a := range s.st.get().Accounts {
		i, a := i, a
		items = append(items, base.CommandItem{ID: fmt.Sprintf("account:%d", i), Label: words.SwitchAccount(a.Login), Group: words.SettingsAccounts(),
			Icon: lucide.User(), Checked: s.st.get().Active == i})
	}
	if list, ok := s.repos.Get(); ok {
		for _, r := range list[:min(len(list), 20)] {
			items = append(items, base.CommandItem{ID: "repo:" + r.FullName, Label: r.FullName, Group: words.CommandRepos(),
				Description: r.Description, Icon: lucide.FolderGit()})
		}
	}
	if list, ok := s.starred.Get(); ok {
		for _, r := range list[:min(len(list), 20)] {
			items = append(items, base.CommandItem{ID: "star:" + r.FullName, Label: r.FullName, Group: words.CommandStarred(),
				Description: r.Description, Icon: lucide.Star()})
		}
	}
	return items
}

// runCommand does what a palette row says.
func (s *session) runCommand(cx *core.Scope, id string) {
	switch {
	case strings.HasPrefix(id, "page:"):
		s.goPage(strings.TrimPrefix(id, "page:"))
	case strings.HasPrefix(id, "account:"):
		var i int
		fmt.Sscanf(strings.TrimPrefix(id, "account:"), "%d", &i)
		s.st.useAccount(i)
		s.epoch.Update(func(e int) int { return e + 1 })
	case strings.HasPrefix(id, "repo:"):
		full := strings.TrimPrefix(id, "repo:")
		s.goPage(pageRepos)
		s.sel.Set(target{Kind: kindRepo, Repo: full})
	case strings.HasPrefix(id, "star:"):
		full := strings.TrimPrefix(id, "star:")
		s.goPage(pageStars)
		s.sel.Set(target{Kind: kindRepo, Repo: full})
	case id == "act:refresh":
		s.refresh()
	case id == "act:settings":
		s.settingsOpen.Set(true)
	case id == "act:language":
		s.settingsCat.Set("appearance")
		s.settingsOpen.Set(true)
	case id == "act:github":
		s.openExternal(cx, "https://github.com")
	case id == "act:markread":
		s.markAllRead(cx)
	}
}

// markAllRead marks every notification read.
func (s *session) markAllRead(cx *core.Scope) {
	s.async(cx, func(ctx context.Context) error {
		return s.cl.MarkNotificationsRead(ctx)
	}, func(err error) {
		if err != nil {
			s.fail(tr(cx).MarkReadAllFailed(), err)
			return
		}
		s.notifs.Refetch()
		s.toast(ui.ToastSuccess, tr(cx).AllReadToast(), "")
	})
}

// async runs work away from the graph and hands its error back on it.
// async asks GitHub on a goroutine of its own and answers on the graph's,
// under the session's scope rather than the view's: the work outlives the
// part of the window that started it, and what it changes is the session.
// The context it hands the work is the session's own, taken once as the
// session was built: a context taken while a press runs belongs to the
// computation running then, and the next render of it cancels the work in
// flight.
func (s *session) async(_ *core.Scope, work func(context.Context) error, done func(error)) {
	cx := s.cx
	ctx := s.bg
	go func() {
		err := work(ctx)
		cx.Post(func() {
			if !cx.Disposed() {
				done(err)
			}
		})
	}()
}

// welcome is the board the app opens on before it has a token: what the
// app does, and the one field that connects it.
func (s *session) welcome(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	facts := []struct {
		icon  func() *core.SVG
		title string
		note  string
	}{
		{lucide.Bell, tr(cx).NavInbox(), tr(cx).SubtitleInbox()},
		{lucide.GitPullRequest, tr(cx).DiffsInPlace(), tr(cx).SubtitlePulls()},
		{lucide.Play, tr(cx).NavActions(), tr(cx).SubtitleActions()},
	}
	var factNodes []core.Node
	for _, f := range facts {
		factNodes = append(factNodes, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 10},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(26), Height: core.Pt(26), CornerRadius: 7, AlignItems: core.AlignCenter,
					JustifyContent: core.JustifyCenter}, StyleFunc: func() core.Style { return core.Style{Background: colors.Inset()} },
					Children: []core.Node{ui.Icon(f.icon, 14, colors.Accent)}},
				column(2,
					ui.Text(f.title, 12.5, ui.Semibold, colors.Text),
					ui.Text(f.note, 12, ui.Regular, colors.Muted),
				),
			}})
	}
	dir := cx.DataDir()
	form := core.View{Style: core.Style{Gap: 8},
		Children: []core.Node{
			ui.Input{Value: s.tokenDraft.Get, OnChange: s.tokenDraft.Set, Placeholder: tr(cx).WelcomeTokenPlaceholder(),
				Label: tr(cx).WelcomeTokenLabel(), Masked: true, ReturnKeyType: core.ReturnKeyGo,
				OnSubmit: func(string) { s.connect(cx, s.tokenDraft.Get()) }},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					ui.Button{Text: tr(cx).WelcomeConnect(), Variant: ui.ButtonPrimary, Icon: lucide.ArrowRight, Side: ui.ButtonHeight,
						OnPress: func() { s.connect(cx, s.tokenDraft.Get()) }, TestID: "connect"},
					ui.Link{Text: tr(cx).WelcomeCreate(), Href: "https://github.com/settings/tokens",
						OnOpen: func(href string) { s.openExternal(cx, href) }},
				}},
		}}
	note := ui.Text(tr(cx).WelcomeScopeNote(), 11, ui.Regular, colors.Faint)
	note.MaxLines = 3
	return core.View{Style: fillPage.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(24)}),
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(560), Gap: 18, Padding: core.All(24), CornerRadius: 16, BorderWidth: 1},
				StyleFunc: func() core.Style {
					return core.Style{Background: colors.Surface(), BorderColor: colors.Border(), Shadows: []core.BoxShadow{ui.Shadow(0, 6, 18, -8, colors.Border())}}
				},
				Children: []core.Node{
					row(10,
						core.View{Style: core.Style{Width: core.Pt(32), Height: core.Pt(32), CornerRadius: 9, AlignItems: core.AlignCenter,
							JustifyContent: core.JustifyCenter}, StyleFunc: func() core.Style { return core.Style{Background: colors.AccentFill()} },
							Children: []core.Node{ui.Icon(lucide.GitPullRequestArrow, 18, ui.Fixed(colors.OnAccent()))}},
						column(1,
							ui.Text(tr(cx).AppName(), 19, ui.Semibold, colors.Text),
							ui.Text(tr(cx).WelcomeTagline(), 12, ui.Regular, colors.Muted),
						),
					),
					column(11, factNodes...),
					core.View{Style: core.Style{Height: core.Pt(1)}, StyleFunc: func() core.Style { return core.Style{Background: colors.Line()} }},
					form,
					note,
					core.View{Style: core.Style{Display: core.DisplayNone}},
					mono("settings: "+dir, 10, colors.Faint),
				}},
		}}
}

// connect adds the account a token opens, and reloads everything with it.
func (s *session) connect(cx *core.Scope, draft string) {
	token := strings.TrimSpace(draft)
	if token == "" {
		s.toast(ui.ToastWarning, tr(cx).TokenNeeded(), tr(cx).WelcomePasteHint())
		return
	}
	client := NewClient(s.app.http, func() string { return token })
	var who user
	s.async(cx, func(ctx context.Context) error {
		var err error
		who, err = client.User(ctx)
		return err
	}, func(err error) {
		if err != nil {
			s.fail(tr(cx).RefusedToken(), err)
			return
		}
		s.st.addAccount(account{Login: who.Login, Name: who.Name, Avatar: who.AvatarURL, Token: token})
		s.tokenDraft.Set("")
		s.epoch.Update(func(e int) int { return e + 1 })
		s.toast(ui.ToastSuccess, tr(cx).ConnectedToast(who.Login), tr(cx).ConnectedToastNote())
	})
}

// settings is the settings dialog: the accounts, the look, the workspace,
// and where the app keeps what it knows.
func (s *session) settings(cx *core.Scope) core.Node {
	// The dialog keeps what it was built with, the overlay's words
	// included, so the language showing is read here, where the whole of
	// it is built: a change of language builds another one, as it builds
	// the pages again.
	cx.Env().Language()
	return ui.SettingsDialog{
		Open:         s.settingsOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) { s.settingsOpen.Set(open) },
		Label:        tr(cx).Settings(),
		TestID:       "settings-dialog",
		Content: func(narrow func() bool) core.Node {
			return ui.Settings{
				Categories:        s.settingCategories(cx),
				Category:          s.settingsCat,
				Title:             tr(cx).Settings(),
				SearchLabel:       tr(cx).SettingsSearch(),
				SearchPlaceholder: tr(cx).SettingsSearchPlaceholder(),
				ResultsTitle:      tr(cx).SettingsResults(),
				EmptyText:         tr(cx).SettingsEmpty(),
				CloseLabel:        tr(cx).SettingsClose(),
				OnClose:           func() { s.settingsOpen.Set(false) },
				Narrow:            narrow,
				TestID:            "settings",
			}.Render(cx)
		},
	}.Render(cx)
}

// settingCategories is what the settings dialog lists.
func (s *session) settingCategories(cx *core.Scope) []ui.SettingsCategory {
	colors := ui.ColorsOf(cx)
	set := s.st.get()
	var accounts []core.Node
	for i, a := range set.Accounts {
		i, a := i, a
		rowNode := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(8, 0)},
			Children: []core.Node{
				ui.Avatar{Name: a.Login, Image: core.Src(a.Avatar), Size: 26},
				grow(column(1,
					ui.Text(a.Login, 12.5, ui.Medium, colors.Text),
					ui.Text(tr(cx).TokenKind(), 11, ui.Regular, colors.Faint),
				)),
				func() core.Node {
					if set.Active == i {
						return pill(cx, tr(cx).SettingsInUse(), colors.Accent())
					}
					return ui.Button{Text: tr(cx).SettingsUse(), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: fmt.Sprintf("use-%d", i),
						OnPress: func() {
							s.st.useAccount(i)
							s.epoch.Update(func(e int) int { return e + 1 })
						}}
				}(),
				ui.IconButton{Icon: lucide.Trash, Label: tr(cx).SettingsRemoveAccount(a.Login), Variant: ui.IconButtonGhost,
					Size: 26,
					OnPress: func() {
						s.st.removeAccount(i)
						s.epoch.Update(func(e int) int { return e + 1 })
					}, TestID: fmt.Sprintf("remove-%d", i)},
			}}
		accounts = append(accounts, rowNode)
	}
	addRow := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Width: core.Pct(100)},
		Children: []core.Node{
			grow(ui.Input{Value: s.tokenDraft.Get, OnChange: s.tokenDraft.Set, Placeholder: tr(cx).SettingsTokenPlaceholder(),
				Label: tr(cx).TokenKind(), Masked: true, ReturnKeyType: core.ReturnKeyGo,
				OnSubmit: func(string) { s.connect(cx, s.tokenDraft.Get()) }}),
			ui.Button{Text: tr(cx).SettingsAddAccount(), Variant: ui.ButtonSecondary, TestID: "add-account",
				OnPress: func() { s.connect(cx, s.tokenDraft.Get()) }},
		}}
	accountItems := append([]core.Node{}, accounts...)
	if len(accounts) == 0 {
		accountItems = append(accountItems, core.View{Style: core.Style{Padding: core.Symmetric(6, 0)},
			Children: []core.Node{ui.Text(tr(cx).SettingsNoAccount(), 12, ui.Regular, colors.Muted)}})
	}
	accountItems = append(accountItems, addRow)

	appearance := ui.SettingsCategory{
		ID: "appearance", Title: tr(cx).SettingsAppearance(), Section: tr(cx).SettingsSectionApplication(), Icon: lucide.Palette,
		Groups: []ui.SettingsGroup{{
			Title: tr(cx).SettingsTheme(),
			Items: []ui.SettingsItem{
				{ID: "appearance", Title: tr(cx).SettingsAppearance(), Description: tr(cx).SettingsAppearanceDescription(),
					Control: ui.Tabs[string]{
						Value: func() string { return s.st.get().Appearance },
						Options: []ui.Option[string]{
							selectOption("system", tr(cx).SettingsSystem()), selectOption("light", tr(cx).SettingsLight()), selectOption("dark", tr(cx).SettingsDark()),
						},
						OnChange: func(mode string) {
							applyAppearance(workbench(), mode, cx)
							s.st.update(func(set *settings) { set.Appearance = mode })
						},
						TestID: "appearance",
					}},
			},
		}, {
			Title: tr(cx).SettingsLanguage(),
			Items: []ui.SettingsItem{
				{ID: "language", Title: tr(cx).SettingsLanguage(), Description: tr(cx).SettingsLanguageDescription(),
					Keywords: []string{"language", "locale", "中文", "English"},
					Control:  languageSelect(cx, s.st),
				},
			},
		}},
	}
	sync := ui.SettingsCategory{
		ID: "sync", Title: tr(cx).SettingsSync(), Section: tr(cx).SettingsSectionApplication(), Icon: lucide.RefreshCw,
		Groups: []ui.SettingsGroup{{
			Title: tr(cx).SettingsFreshness(),
			Items: []ui.SettingsItem{
				{ID: "refresh", Title: tr(cx).SettingsRefreshNow(), Description: tr(cx).SettingsRefreshDescription(),
					Control: ui.Button{Text: tr(cx).Refresh(), Variant: ui.ButtonSecondary, Icon: lucide.RefreshCw, Size: ui.SizeSmall,
						OnPress: s.refresh, TestID: "settings-refresh"}},
				{ID: "limit", Title: tr(cx).RateLimit(), Description: tr(cx).RateLimitDescription(),
					Control: func() core.Node {
						l := s.cl.limit()
						if !l.Known {
							return ui.Text(tr(cx).NoteApiUnknown(), 12, ui.Regular, ui.ColorsOf(cx).Faint)
						}
						return mono(tr(cx).NoteApiRate(l.Remaining, l.Limit), 12, ui.ColorsOf(cx).Muted)
					}(),
				},
			},
		}},
	}
	var pinNodes []core.Node
	for _, full := range set.Pins {
		full := full
		pinNodes = append(pinNodes, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(5, 0)},
			Children: []core.Node{grow(mono(full, 12, colors.Text)),
				ui.Button{Text: tr(cx).Unpin(), Variant: ui.ButtonGhost, Size: ui.SizeSmall, OnPress: func() { s.st.pin(full) }}}})
	}
	if len(pinNodes) == 0 {
		pinNodes = append(pinNodes, ui.Text(tr(cx).SettingsNoPins(), 12, ui.Regular, colors.Muted))
	}
	var groupNodes []core.Node
	for _, g := range set.StarGroups {
		g := g
		groupNodes = append(groupNodes, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(5, 0)},
			Children: []core.Node{grow(ui.Text(g.Name, 12.5, ui.Medium, colors.Text)),
				mono(fmt.Sprintf("%d", len(g.Repos)), 11.5, colors.Faint),
				ui.IconButton{Icon: lucide.Trash, Label: tr(cx).GroupRemoveLabel(g.Name), Variant: ui.IconButtonGhost,
					Size: 24,
					OnPress: func() { s.st.removeGroup(g.ID) }}}})
	}
	groupNodes = append(groupNodes, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{
			grow(ui.Input{Value: s.groupDraft.Get, OnChange: s.groupDraft.Set, Placeholder: tr(cx).SettingsNewGroup(),
				Label: tr(cx).SettingsNewGroup(), ReturnKeyType: core.ReturnKeyGo,
				OnSubmit: func(string) {
					s.st.addGroup(s.groupDraft.Get())
					s.groupDraft.Set("")
				}}),
			ui.Button{Text: tr(cx).SettingsCreate(), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "add-group",
				OnPress: func() {
					s.st.addGroup(s.groupDraft.Get())
					s.groupDraft.Set("")
				}},
		}})
	workspace := ui.SettingsCategory{
		ID: "workspace", Title: tr(cx).SettingsWorkspace(), Section: tr(cx).SettingsSectionApplication(), Icon: lucide.LayoutList,
		Groups: []ui.SettingsGroup{
			{Title: tr(cx).SettingsPins(), Items: []ui.SettingsItem{{ID: "pins", Title: tr(cx).SettingsPinned(), Keywords: []string{"pin", "sidebar"},
				Content: column(2, pinNodes...)}}},
			{Title: tr(cx).SettingsGroups(), Items: []ui.SettingsItem{{ID: "groups", Title: tr(cx).SettingsGroups(),
				Description: tr(cx).SettingsGroupsDescription(), Content: column(2, groupNodes...)}}},
		},
	}
	about := ui.SettingsCategory{
		ID: "about", Title: tr(cx).SettingsSectionAbout(), Section: tr(cx).SettingsSectionAbout(), Icon: lucide.Info,
		Groups: []ui.SettingsGroup{{
			Title: tr(cx).AppName(),
			Items: []ui.SettingsItem{
				{ID: "about", Title: tr(cx).SettingsAboutTitle(), Description: tr(cx).SettingsAboutDescription(),
					Control: mono("1.0", 12, colors.Muted)},
				{ID: "data", Title: tr(cx).SettingsDataFolder(), Description: tr(cx).SettingsDataFolderDescription(),
					Control: ui.Text(cx.DataDir(), 11.5, ui.Regular, colors.Muted)},
				{ID: "api", Title: tr(cx).SettingsApi(), Description: tr(cx).SettingsApiDescription(),
					Control: ui.Link{Text: "docs.github.com", Href: "https://docs.github.com/rest",
						OnOpen: func(href string) { s.openExternal(cx, href) }}},
			},
		}},
	}
	return []ui.SettingsCategory{
		{ID: "account", Title: tr(cx).SettingsAccount(), Section: tr(cx).SettingsSectionApplication(), Icon: lucide.User,
			Groups: []ui.SettingsGroup{{Title: tr(cx).SettingsAccounts(),
				Items: []ui.SettingsItem{{ID: "accounts", Title: tr(cx).SettingsAccounts(),
					Description: tr(cx).SettingsAccountsDescription(),
					Keywords:    []string{"token", "login", "account"},
					Content:     column(4, accountItems...)}}}}},
		appearance, sync, workspace, about,
	}
}

// languageSelect is the Language setting: the system's language, or one the
// app is written in, each named in itself.
func languageSelect(cx *core.Scope, st *store) core.Node {
	words := tr(cx)
	options := []ui.Option[string]{{Value: "", Label: words.SettingsLanguageSystem()}}
	for _, lang := range locales.Catalog.Languages() {
		options = append(options, ui.Option[string]{Value: lang, Label: locales.In(lang).LanguageName()})
	}
	return ui.Select[string]{
		Value:    func() string { return st.get().Language },
		Options:  options,
		OnChange: func(lang string) { setLanguage(cx, st, lang) },
		TestID:   "language",
		Style:    core.Style{Width: core.Pt(170)},
	}
}

// setLanguage shows the app in a language and keeps the choice: the
// window's own words are set now, and everything the app draws follows.
func setLanguage(cx *core.Scope, st *store, lang string) {
	cx.SetLocale(lang)
	st.update(func(set *settings) { set.Language = lang })
}
