package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// inboxPage is the notifications page: what GitHub sent, filtered to the
// unread ones or not, and the thread of the one chosen.
func (s *session) inboxPage(cx *core.Scope) core.Node {
	unread := 0
	if list, ok := s.notifs.Get(); ok {
		for _, n := range list {
			if n.Unread {
				unread++
			}
		}
	}
	t := tr(cx)
	markAll := ui.Button{Text: t.MarkAllRead(), Variant: ui.ButtonGhost, Size: ui.SizeSmall, Icon: lucide.MailCheck,
		Disabled: func() bool { return unread == 0 }, OnPress: func() { s.markAllRead(cx) }, TestID: "mark-all-read"}
	tool := toolbar(cx, []core.Node{
		ui.Tabs[bool]{Value: s.inboxAll.Get, Options: []ui.Option[bool]{
			selectOptionBool(false, t.InboxUnread()), selectOptionBool(true, t.InboxAll()),
		}, OnChange: s.inboxAll.Set, TestID: "inbox-tabs"},
		searchField(cx, s.inboxQuery.Get, func(v string) { s.inboxQuery.Set(v) }, t.FilterNotifications(), "inbox-search"),
	}, markAll)
	list := s.listRows([]core.Node{s.inboxList(cx)})
	return core.View{Style: fillColumn, Children: []core.Node{
		tool,
		s.split(cx, list, s.noticeDetail(cx)),
	}}
}

// selectOptionBool is a Tabs choice of a bool.
func selectOptionBool(value bool, label string) ui.Option[bool] {
	return ui.Option[bool]{Value: value, Label: label}
}

// inboxList is the column of notifications, filtered by the page's field.
func (s *session) inboxList(cx *core.Scope) core.Node {
	return load(cx, s, s.notifs, func(cx *core.Scope, list []notification) core.Node {
		t := tr(cx)
		query := s.inboxQuery.Get()
		var nodes []core.Node
		for _, n := range list {
			if !searchText(func() string { return query }, n.Subject.Title+" "+n.Repository.FullName+" "+n.Reason) {
				continue
			}
			nodes = append(nodes, s.noticeRow(cx, n))
		}
		if len(nodes) == 0 {
			if s.inboxAll.Get() {
				return emptyState(cx, lucide.BellOff, t.EmptyMatches(), t.EmptyInboxNone())
			}
			return emptyState(cx, lucide.CheckCheck, t.EmptyInbox(), t.EmptyInboxHint())
		}
		return core.View{Children: nodes}
	})
}

// noticeDetail shows the thread a notification points at, its state, and
// what can be done with it.
func (s *session) noticeDetail(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	words := tr(cx)
	t := s.sel.Get()
	if t.Kind != kindNotice {
		return emptyState(cx, lucide.Inbox, words.SubtitleInbox(),
			words.EmptyNoNoticeHint())
	}
	var found *notification
	if list, ok := s.notifs.Get(); ok {
		for i := range list {
			if list[i].ID == t.ID {
				found = &list[i]
				break
			}
		}
	}
	title, repo, kindOf, updated, unread := words.EmptyNoNotice(), t.Repo, "Issue", "", false
	if found != nil {
		title, repo, kindOf, updated, unread = found.Subject.Title, found.Repository.FullName, found.Subject.Type, found.UpdatedAt, found.Unread
	}
	url := fmt.Sprintf("https://github.com/%s/issues/%d", repo, t.Number)
	if t.Number == 0 {
		url = "https://github.com/notifications"
	}
	meta := []core.Node{
		func() core.Node {
			if unread {
				return pill(cx, words.InboxUnread(), colors.Accent())
			}
			return pill(cx, words.MarkRead(), colors.Faint())
		}(),
		s.repoLink(cx, repo),
	}
	if found != nil {
		meta = append(meta, dot(cx), caption(noticeReason(words, found.Reason), colors.Muted))
	}
	meta = append(meta, dot(cx), caption(titleCase(strings.ReplaceAll(kindOf, "PullRequest", "Pull request")), colors.Faint))
	if updated != "" {
		meta = append(meta, dot(cx), mono(ago(cx, updated), 11, colors.Faint))
	}
	actions := []core.Node{s.openButton(cx, url), s.copyButton(cx, url)}
	if unread {
		actions = append([]core.Node{ui.Button{Text: words.MarkRead(), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, Icon: lucide.Check,
			OnPress: func() { s.markThreadRead(cx, t.ID) }, TestID: "mark-read"}}, actions...)
	}
	var parts []core.Node
	parts = append(parts, detailHead(cx, repo, title, meta, actions))
	if t.Number > 0 {
		parts = append(parts, load(cx, s, s.noticeOne, func(cx *core.Scope, is issue) core.Node {
			if strings.TrimSpace(is.Body) == "" {
				return card(cx, words.ThreadNoText(), nil, emptyNote(cx, lucide.MessageSquare, words.ThreadNoText(), words.ThreadNoTextNote()))
			}
			return card(cx, words.DescriptionLabel(), nil, core.View{Style: core.Style{Padding: core.All(14)}, Children: []core.Node{
				s.md(cx, is.Body),
			}})
		}))
	} else {
		parts = append(parts, card(cx, words.DescriptionLabel(), nil, emptyNote(cx, lucide.Bell, words.OpenOnGitHub(),
			words.NoThreadBody())))
	}
	return detailScroll(parts...)
}

// markThreadRead marks one notification read and reloads the list.
func (s *session) markThreadRead(cx *core.Scope, id string) {
	s.async(cx, func(ctx context.Context) error {
		return s.cl.MarkThreadRead(ctx, id)
	}, func(err error) {
		if err != nil {
			s.fail(tr(cx).MarkReadFailed(), err)
			return
		}
		s.notifs.Refetch()
	})
}

// md is a run of Markdown drawn as the app's prose, its links opening in
// the browser.
func (s *session) md(cx *core.Scope, markdown string) core.Node {
	return ui.TextView{Markdown: markdown, Selectable: true,
		OnLinkPress: func(e textview.LinkPressEvent) { s.openExternal(cx, e.URL) }}.Render(cx)
}
