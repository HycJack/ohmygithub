package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/HycJack/ohmygithub/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// fillPage is the style a page fills its room with.
var fillPage = core.Style{Width: core.Pct(100), Height: core.Pct(100), MinWidth: core.Pt(0), MinHeight: core.Pt(0)}

// tipBubble is what the pointer shows over an icon that has no room for its
// name: the name on a small bubble of the text's own color.
func tipBubble(cx *core.Scope, text string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{CornerRadius: 6, Padding: core.Symmetric(4, 8)},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Text(), Shadows: ui.FinOf(cx).Raised().Shadows} },
		Children:  []core.Node{ui.Text(text, 11.5, ui.Medium, ui.Fixed(colors.Background()))}}
}

// fillColumn is a page laid out top to bottom.
var fillColumn = core.Style{Width: core.Pct(100), Height: core.Pct(100), MinWidth: core.Pt(0), MinHeight: core.Pt(0), Direction: core.Column}

// fill is the style a part takes the room left in its row or column.
var fill = core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)}

// row is a row of parts centered on their own line.
func row(gap core.Points, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: gap, MinWidth: core.Pt(0)}, Children: children}
}

// column is a stack of parts.
func column(gap core.Points, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Gap: gap, MinWidth: core.Pt(0)}, Children: children}
}

// spaced is a row whose parts are pushed to its ends.
func spaced(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinWidth: core.Pt(0)}, Children: children}
}

// grow is a part that takes the room its row leaves.
func grow(n core.Node) core.Node {
	return core.View{Style: fill, Children: []core.Node{n}}
}

// mono is a run of text in the fixed-pitch font, for a slug, a ref or a
// count, with its figures as wide as each other so columns line up.
func mono(text string, size core.Points, c func() core.Color) core.Text {
	return ui.Tabular(core.Text{Content: text, Style: core.Style{FontFamily: core.FontMonospace, FontSize: size}, StyleFunc: ui.Colored(c)})
}

// monoFunc is mono with text that follows what it reads.
func monoFunc(fn func() string, size core.Points, c func() core.Color) core.Text {
	return ui.Tabular(core.Text{ContentFunc: fn, Style: core.Style{FontFamily: core.FontMonospace, FontSize: size}, StyleFunc: ui.Colored(c)})
}

// caption is the small note under a row's title.
func caption(text string, c func() core.Color) core.Text {
	t := ui.Text(text, 11.5, ui.Regular, c)
	t.MaxLines = 1
	return t
}

// pageTitle heads a page in the window's header: its name, and a line of
// numbers and words beside it.
func (s *session) pageTitle(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	titles := map[string]string{
		pagePulse: t.NavPulse(), pageInbox: t.NavInbox(), pagePulls: t.NavPulls(), pageIssues: t.NavIssues(),
		pageActions: t.NavActions(), pageRepos: t.NavRepos(), pageStars: t.NavStars(),
	}
	page := s.page.Get()
	title := titles[page]
	if title == "" {
		title = t.AppName()
	}
	titleNode := ui.Text(title, 15, ui.Semibold, colors.Text)
	titleNode.MaxLines = 1
	parts := []core.Node{titleNode}
	if note := s.pageNote(t); note != "" {
		parts = append(parts, ui.Text("·", 13, ui.Regular, colors.Faint))
		noteNode := ui.Text(note, 12, ui.Regular, colors.Muted)
		noteNode.MaxLines = 1
		parts = append(parts, noteNode)
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinWidth: core.Pt(0)}, Children: parts}
}

// pageNote is what the header says beside the page's name: how many rows
// the page found.
func (s *session) pageNote(t locales.Messages) string {
	switch s.page.Get() {
	case pageInbox:
		if list, ok := s.notifs.Get(); ok {
			unread := 0
			for _, n := range list {
				if n.Unread {
					unread++
				}
			}
			return t.NoteUnread(unread, len(list))
		}
	case pagePulls:
		if list, ok := s.pulls.Get(); ok {
			return t.NotePullRequests(len(list))
		}
	case pageIssues:
		if list, ok := s.issues.Get(); ok {
			return t.NoteIssues(len(list))
		}
	case pageRepos:
		if list, ok := s.repos.Get(); ok {
			return t.NoteRepos(len(list))
		}
	case pageStars:
		if list, ok := s.starred.Get(); ok {
			return t.NoteStars(len(list))
		}
	case pageActions:
		if repo := s.actionsAt.Get(); repo != "" {
			return repo
		}
		return t.NoteChooseRepo()
	}
	return ""
}

// toolbar is the strip under the window's header: a page's filters on the
// left, its numbers on the right.
func toolbar(cx *core.Scope, left []core.Node, right ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	nodes := append([]core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: left}}, right...)
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Padding: core.Symmetric(10, 16),
			Borders: core.Edges{Bottom: 1}, MinHeight: core.Pt(48)},
		StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
		Children:  nodes,
	}
}

// searchField is a filter over what a page already loaded, with the
// search glyph in it.
func searchField(cx *core.Scope, value func() string, onChange func(string), placeholder, testID string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Width: core.Pt(210),
		Padding: core.Edges{Left: 8, Right: 8}, CornerRadius: 8, BorderWidth: 1},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder()}
		}, Children: []core.Node{
			ui.Icon(lucide.Search, 13, colors.Faint),
			core.View{Style: fill, TestID: testID, Children: []core.Node{
				ui.Input{Value: value, OnChange: onChange, Placeholder: placeholder, Label: placeholder,
					Role: core.RoleSearchField, ReturnKeyType: core.ReturnKeySearch,
					Style: core.Style{Height: core.Pt(26), BorderWidth: 0, Padding: core.Edges{Left: 0}, FontSize: 12.5,
						Background: core.Transparent}},
			}},
		}}
}

// card is a flat surface under a title: the app's section, over the page.
func card(cx *core.Scope, title string, note core.Node, children ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	var nodes []core.Node
	if title != "" {
		head := []core.Node{ui.Text(title, 12, ui.Semibold, colors.Text)}
		if note != nil {
			head = append(head, core.View{Style: fill})
			head = append(head, note)
		}
		nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: core.Symmetric(9, 12), Borders: core.Edges{Bottom: 1}},
			StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
			Children:  head})
	}
	nodes = append(nodes, children...)
	return core.View{Style: core.Style{CornerRadius: 12, BorderWidth: 1, Overflow: core.Hidden, MinWidth: core.Pt(0)},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Surface(), BorderColor: colors.Border()} },
		Children:  nodes}
}

// statTile is one number the page leads with: its glyph and what it
// counts, the count itself, and a line of what it is made of. A count the
// app has no answer for yet shows a dash, never a zero it did not read.
type statTile struct {
	Icon  func() *core.SVG
	Label string
	Count func() (n int, known bool)
	Note  func() string
	Tone  func(cx *core.Scope) core.Color
}

// Render implements core.Node.
func (t statTile) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	tone := colors.Accent
	if t.Tone != nil {
		chosen := t.Tone(cx)
		tone = func() core.Color { return chosen }
	}
	value := core.Text{ContentFunc: func() string {
		if t.Count == nil {
			return "—"
		}
		n, known := t.Count()
		if !known {
			return "—"
		}
		return fmt.Sprintf("%d", n)
	}, Style: core.Style{FontSize: 26, FontWeight: ui.Semibold, FontFamily: core.FontMonospace}, StyleFunc: ui.Colored(colors.Text)}
	detail := core.Text{ContentFunc: func() string {
		if t.Note != nil {
			return t.Note()
		}
		return ""
	}, Style: core.Style{FontSize: 11.5}, StyleFunc: ui.Colored(colors.Faint), MaxLines: 1}
	return core.View{Style: core.Style{CornerRadius: 12, BorderWidth: 1, Padding: core.All(14), Gap: 6, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(140)},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Surface(), BorderColor: colors.Border()} },
		Children: []core.Node{
			row(7, ui.Icon(t.Icon, 13, tone), ui.Text(t.Label, 11, ui.Semibold, colors.Muted)),
			value,
			detail,
		}}
}

// stateWord says a state in words: an issue's or a pull request's, or a
// job's. A state the app has no word for shows as GitHub spells it.
func stateWord(t locales.Messages, state string) string {
	switch state {
	case "open":
		return t.StateOpen()
	case "merged":
		return t.StateMerged()
	case "closed":
		return t.StateClosed()
	case "draft":
		return t.StateDraft()
	case "failure", "failed":
		return t.StateFailed()
	case "success", "passed":
		return t.StatePassed()
	case "running", "in_progress":
		return t.StateRunning()
	case "queued":
		return t.StateQueued()
	case "cancelled":
		return t.StateCancelled()
	case "skipped":
		return t.StateSkipped()
	case "neutral":
		return t.StateNeutral()
	}
	return titleCase(state)
}

// statePill is the capsule a pull request's or an issue's state shows in.
func statePill(cx *core.Scope, state string) core.Node {
	colors := ui.ColorsOf(cx)
	tone := colors.Muted
	switch state {
	case "open", "success", "passed":
		tone = colors.Up
	case "merged":
		tone = colors.Accent
	case "closed", "failure", "failed":
		tone = colors.Danger
	case "running", "queued", "in_progress":
		tone = colors.Warn
	}
	return pill(cx, stateWord(tr(cx), state), tone())
}

// pill is a small capsule in tone.
func pill(cx *core.Scope, text string, tone core.Color) core.Node {
	node := ui.Text(text, 10.5, ui.Semibold, ui.Fixed(tone))
	node.MaxLines = 1
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Padding: core.Symmetric(2, 7),
		CornerRadius: 999, Background: ui.Alpha(tone, 0.14)}, Children: []core.Node{node}}
}

// labelChips are a pull request's labels, each as wide as its name, in the
// color the repository gave it.
func labelChips(cx *core.Scope, labels []label) core.Node {
	colors := ui.ColorsOf(cx)
	var chips []core.Node
	for _, l := range labels {
		c := colors.Muted()
		if parsed, err := core.ParseColor("#" + strings.TrimPrefix(l.Color, "#")); err == nil {
			c = parsed
			if !cx.Dark() {
				c = ui.Mix(parsed, colors.Text(), 0.35)
			}
		}
		chip := ui.Text(l.Name, 10.5, ui.Medium, ui.Fixed(c))
		chip.MaxLines = 1
		chips = append(chips, core.View{Style: core.Style{Padding: core.Symmetric(1.5, 6), CornerRadius: 999,
			BorderWidth: 1, BorderColor: ui.Alpha(c, 0.5), Background: ui.Alpha(c, 0.12)}, Children: []core.Node{chip}})
	}
	if len(chips) == 0 {
		return nil
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 5}, Children: chips}
}

// authorRow is who did it, when, and where: a small avatar, the login,
// then notes.
func authorRow(cx *core.Scope, login, avatar string, notes ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	parts := []core.Node{ui.Avatar{Name: login, Image: core.Src(avatar), Size: 18}}
	name := ui.Text(login, 12, ui.Medium, colors.Muted)
	name.MaxLines = 1
	parts = append(parts, name)
	for _, n := range notes {
		parts = append(parts, n)
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0), Wrap: core.Wrap}, Children: parts}
}

// dot separates notes on a line.
func dot(cx *core.Scope) core.Node {
	return ui.Text("·", 11, ui.Regular, ui.ColorsOf(cx).Faint)
}

// plural says n of what, in the form English uses: "1 file", "3 files".
func plural(n int, what string) string {
	return fmt.Sprintf("%d %s", n, pluralWord(n, what))
}

// pluralWord is the word alone, singular when n is one.
func pluralWord(n int, what string) string {
	if n == 1 {
		return what
	}
	return what + "s"
}

// ago says how long ago an RFC 3339 moment was, in the shortest words
// that say it.
func ago(cx *core.Scope, stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return tr(cx).AgoJustNow()
	case d < time.Hour:
		return tr(cx).AgoMinutes(fmt.Sprintf("%d", int(d.Minutes())))
	case d < 24*time.Hour:
		return tr(cx).AgoHours(fmt.Sprintf("%d", int(d.Hours())))
	case d < 30*24*time.Hour:
		return tr(cx).AgoDays(fmt.Sprintf("%d", int(d.Hours()/24)))
	case d < 365*24*time.Hour:
		return tr(cx).AgoMonths(fmt.Sprintf("%d", int(d.Hours()/(24*30))))
	}
	return tr(cx).AgoYears(fmt.Sprintf("%d", int(d.Hours()/(24*365))))
}

// titleCase capitalizes a word GitHub writes in lower case.
func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// emptyState fills a pane with a glyph, a sentence and a hint.
func emptyState(cx *core.Scope, icon func() *core.SVG, title, detail string) core.Node {
	colors := ui.ColorsOf(cx)
	var detailNode core.Node = core.View{}
	if detail != "" {
		d := ui.Text(detail, 12.5, ui.Regular, colors.Muted)
		d.Style.TextAlign = core.TextAlignCenter
		d.MaxLines = 3
		detailNode = d
	}
	head := ui.Text(title, 13.5, ui.Semibold, colors.Text)
	head.Style.TextAlign = core.TextAlignCenter
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 10,
		Padding: core.All(32), MinHeight: core.Pt(180)},
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 20, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, Background: colors.Inset()}, Children: []core.Node{ui.Icon(icon, 18, colors.Faint)}},
			head,
			detailNode,
		}}
}

// loadingPane is a skeleton of rows while a page's first answer comes.
func loadingPane(cx *core.Scope, rows int) core.Node {
	var parts []core.Node
	for i := 0; i < rows; i++ {
		parts = append(parts, core.View{Style: core.Style{Padding: core.Symmetric(11, 16), Borders: core.Edges{Bottom: 1}},
			StyleFunc: func() core.Style {
				return core.Style{BorderColors: core.EdgeColors{Bottom: ui.ColorsOf(cx).Line()}}
			}, Children: []core.Node{ui.Skeleton{Lines: 2, Avatar: true, Label: tr(cx).Loading()}}})
	}
	return core.View{Children: parts}
}

// failurePane says what went wrong and offers to ask again.
func (s *session) failurePane(cx *core.Scope, err error, retry func()) core.Node {
	colors := ui.ColorsOf(cx)
	title := ui.Text(tr(cx).CouldNotReach(), 13, ui.Semibold, colors.Text)
	detail := ui.Text(err.Error(), 12, ui.Regular, colors.Muted)
	detail.MaxLines = 4
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 10, Padding: core.All(28)},
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 20, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, Background: ui.Alpha(colors.Danger(), 0.14)},
				Children: []core.Node{ui.Icon(lucide.CircleAlert, 18, colors.Danger)}},
			title, detail,
			ui.Button{Text: tr(cx).TryAgain(), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: retry, TestID: "retry"},
		}}
}

// sectionLabel is the small capital heading a column of a detail pane has.
func sectionLabel(text string, c func() core.Color) core.Text {
	t := ui.Text(strings.ToUpper(text), 10.5, ui.Semibold, c)
	t.Style.LetterSpacing = 0.6
	return t
}

// kv is one named fact of a detail pane: a caption at the start, the value
// at the end.
func kv(cx *core.Scope, name, value string, valueText core.Text) core.Node {
	colors := ui.ColorsOf(cx)
	valueText.Content = value
	valueText.Style.TextAlign = core.TextAlignEnd
	valueText.MaxLines = 1
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinWidth: core.Pt(0)},
		Children: []core.Node{grow(caption(name, colors.Muted)), valueText}}
}

// selectChoice is a label for a Select's options.
func selectOption(value, label string) ui.Option[string] {
	return ui.Option[string]{Value: value, Label: label}
}

// listSection is a foldable run of rows in a list column: the heading folds
// the rows away and back, and the app keeps which sections are folded in its
// settings, as it keeps the navigation's. The heading carries the count, so
// a folded section still says what it holds.
func (s *session) listSection(cx *core.Scope, id, title string, count int, rows []core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	open, toggle := s.fold(cx, id)
	chevron := lucide.ChevronRight
	if open() {
		chevron = lucide.ChevronDown
	}
	head := base.Button{Label: title, OnPress: func(core.PressEvent) { toggle(!open()) },
		TestID:  "fold:" + id,
		Style:   core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, FlexGrow: 1,
			Padding: core.Edges{Left: 14, Right: 12, Top: 8, Bottom: 4}, CornerRadius: 8, Cursor: core.CursorDefault},
		StyleFunc: func() core.Style { return core.Style{FocusVisible: ui.FocusRing(cx, -2)} },
		Children: []core.Node{
			ui.Icon(chevron, 12, colors.Faint),
			sectionLabel(title, colors.Faint),
			mono(strconv.Itoa(count), 10, colors.Faint),
		}}
	if !open() {
		return core.View{Children: []core.Node{head}}
	}
	return core.View{Children: []core.Node{head, core.View{Children: rows}}}
}
