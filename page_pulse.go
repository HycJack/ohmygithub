package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// pulsePage is the app's front door: what is waiting on the user, what
// GitHub sent lately, and the state of the account.
func (s *session) pulsePage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	tool := toolbar(cx, []core.Node{
		ui.Text(tr(cx).SubtitlePulse(), 12, ui.Regular, colors.Muted),
	})
	body := core.Scroll{Style: fillPage, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(18), Gap: 16, MinWidth: core.Pt(0), MaxWidth: core.Pt(1180)},
			Children: []core.Node{
				s.statRow(cx),
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 14, MinWidth: core.Pt(0), Wrap: core.Wrap},
					Children: []core.Node{
						core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(330), FlexBasis: core.Pct(30)},
							Children: []core.Node{s.pulseReviewsCard(cx)}},
						core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(330), FlexBasis: core.Pct(30)},
							Children: []core.Node{s.pulseAssignedCard(cx)}},
					}},
				s.pulseActivityCard(cx),
			}},
	}}
	return core.View{Style: fillColumn, Children: []core.Node{tool, body}}
}

// statRow is the four numbers the page leads with, each a dash until the
// answer it counts arrives.
func (s *session) statRow(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	notices := func() (unread, mentions int, known bool) {
		list, ok := s.notifs.Get()
		if !ok {
			return 0, 0, false
		}
		for _, n := range list {
			if n.Unread {
				unread++
			}
			if n.Reason == "mention" || n.Reason == "team_mention" {
				mentions++
			}
		}
		return unread, mentions, true
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 12, MinWidth: core.Pt(0), Wrap: core.Wrap},
		Children: []core.Node{
			statTile{Icon: lucide.Eye, Label: t.PulseReview(), Note: func() string { return t.NotePullRequests(0) },
				Count: func() (int, bool) { list, ok := s.pulseReviews.Get(); return len(list), ok },
				Tone:  func(*core.Scope) core.Color { return colors.Up() }}.Render(cx),
			statTile{Icon: lucide.CircleDot, Label: t.PulseAssigned(), Note: func() string { return t.PulseIssues() },
				Count: func() (int, bool) { list, ok := s.pulseAssigned.Get(); return len(list), ok },
				Tone:  func(*core.Scope) core.Color { return colors.Info() }}.Render(cx),
			statTile{Icon: lucide.Inbox, Label: t.PulseUnread(), Note: func() string { return t.PulseNotifications() },
				Count: func() (int, bool) { unread, _, known := notices(); return unread, known },
				Tone:  func(*core.Scope) core.Color { return colors.Accent() }}.Render(cx),
			statTile{Icon: lucide.AtSign, Label: t.PulseMentions(), Note: func() string { return t.PulseMentionOne() },
				Count: func() (int, bool) { _, mentions, known := notices(); return mentions, known },
				Tone:  func(*core.Scope) core.Color { return colors.Warn() }}.Render(cx),
		}}
}

// pulseReviews is the card of pull requests waiting on the user's review.
func (s *session) pulseReviewsCard(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	note := ui.Link{Text: t.ScopeAll(), Href: "#", OnPress: func() {
		s.pullState.Set("open")
		s.pullScope.Set(scopeReview)
		s.goPage(pagePulls)
	}}
	rows := load(cx, s, s.pulseReviews, func(cx *core.Scope, list []searchItem) core.Node {
		if len(list) == 0 {
			return emptyNote(cx, lucide.CheckCheck, tr(cx).EmptyReview(), tr(cx).EmptyReviewHint())
		}
		var nodes []core.Node
		for _, it := range list[:min(len(list), 5)] {
			nodes = append(nodes, s.itemRow(cx, it, kindPull))
		}
		return core.View{Children: nodes}
	})
	return card(cx, t.PulseReview(), note, rows, core.View{Style: core.Style{Padding: core.Symmetric(6, 12)},
		Children: []core.Node{mono("is:pr is:open review-requested:@me", 9.5, colors.Faint)}})
}

// pulseIssues is the card of issues assigned to the user.
func (s *session) pulseAssignedCard(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	note := ui.Link{Text: t.ScopeAll(), Href: "#", OnPress: func() {
		s.issueState.Set("open")
		s.issueScope.Set(scopeAssigned)
		s.goPage(pageIssues)
	}}
	rows := load(cx, s, s.pulseAssigned, func(cx *core.Scope, list []searchItem) core.Node {
		if len(list) == 0 {
			return emptyNote(cx, lucide.CheckCheck, tr(cx).EmptyAssigned(), tr(cx).EmptyAssignedHint())
		}
		var nodes []core.Node
		for _, it := range list[:min(len(list), 5)] {
			nodes = append(nodes, s.itemRow(cx, it, kindIssue))
		}
		return core.View{Children: nodes}
	})
	return card(cx, t.PulseAssigned(), note, rows, core.View{Style: core.Style{Padding: core.Symmetric(6, 12)},
		Children: []core.Node{mono("is:issue is:open assignee:@me", 9.5, colors.Faint)}})
}

// pulseActivity is the card of what GitHub sent lately.
func (s *session) pulseActivityCard(cx *core.Scope) core.Node {
	note := ui.Link{Text: tr(cx).NavInbox(), Href: "#", OnPress: func() { s.goPage(pageInbox) }}
	rows := load(cx, s, s.notifs, func(cx *core.Scope, list []notification) core.Node {
		if len(list) == 0 {
			return emptyNote(cx, lucide.BellOff, tr(cx).EmptyMatches(), tr(cx).EmptyInboxNone())
		}
		var nodes []core.Node
		for _, n := range list[:min(len(list), 7)] {
			nodes = append(nodes, s.noticeRow(cx, n))
		}
		return core.View{Children: nodes}
	})
	return card(cx, tr(cx).PulseRecent(), note, rows)
}
