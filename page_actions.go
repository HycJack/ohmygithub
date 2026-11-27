package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// repoOptions is the repositories a page's Select offers: what the account
// already loaded, the pinned ones, and the one chosen.
func (s *session) repoOptions() []ui.Option[string] {
	seen := map[string]bool{}
	var opts []ui.Option[string]
	add := func(full string) {
		if full == "" || seen[full] {
			return
		}
		seen[full] = true
		opts = append(opts, ui.Option[string]{Value: full, Label: full})
	}
	if list, ok := s.repos.Get(); ok {
		for _, r := range list {
			add(r.FullName)
		}
	}
	for _, full := range s.st.get().Pins {
		add(full)
	}
	add(s.actionsAt.Get())
	return opts
}

// actionsPage is the workflows page: the runs of one repository, and the
// jobs and logs of the run chosen.
func (s *session) actionsPage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := tr(cx)
	repo := s.actionsAt.Get()
	tool := toolbar(cx, []core.Node{
		ui.Select[string]{Value: s.actionsAt.Get, Options: s.repoOptions(), Placeholder: t.EmptyPickRepo(),
			OnChange: func(v string) {
				s.actionsAt.Set(v)
				s.logJob.Set(0)
				s.st.update(func(set *settings) { set.ActionsRepo = v })
			}, TestID: "actions-repo", Style: core.Style{Width: core.Pt(280)}},
	}, core.Text{ContentFunc: func() string {
		if list, ok := s.runs.Get(); ok && repo != "" {
			return tr(cx).NoteRuns(len(list))
		}
		return ""
	}, Style: core.Style{FontSize: 11.5}, StyleFunc: ui.Colored(colors.Faint)})
	var body core.Node
	if repo == "" {
		body = emptyState(cx, lucide.Play, t.EmptyPickRepo(),
			t.EmptyPickRepoHint())
	} else {
		list := s.listRows([]core.Node{s.runList(cx)})
		body = s.split(cx, list, s.runDetail(cx))
	}
	return core.View{Style: fillColumn, Children: []core.Node{tool, body}}
}

// runList is the column of a repository's workflow runs.
func (s *session) runList(cx *core.Scope) core.Node {
	return load(cx, s, s.runs, func(cx *core.Scope, list []workflowRun) core.Node {
		if len(list) == 0 {
			return emptyState(cx, lucide.Play, tr(cx).EmptyRuns(),
				tr(cx).EmptyRunsHint())
		}
		var nodes []core.Node
		for _, run := range list {
			nodes = append(nodes, s.runRow(cx, run))
		}
		return core.View{Children: nodes}
	})
}

// runDetail draws the run the selection names: its facts, its jobs, their
// steps, and the log of the job asked for.
func (s *session) runDetail(cx *core.Scope) core.Node {
	t := s.sel.Get()
	if t.Kind != kindRun || t.Repo == "" {
		return emptyState(cx, lucide.Play, tr(cx).EmptyNoRun(),
			tr(cx).EmptyNoRunHint())
	}
	var run *workflowRun
	if list, ok := s.runs.Get(); ok {
		for i := range list {
			if fmt.Sprintf("%d", list[i].ID) == t.ID {
				run = &list[i]
				break
			}
		}
	}
	if run == nil {
		return loadingPane(cx, 4)
	}
	colors := ui.ColorsOf(cx)
	url := run.HTMLURL
	state := run.Conclusion
	if run.Status != "completed" {
		state = "running"
	}
	meta := []core.Node{
		statePill(cx, state),
		s.repoLink(cx, t.Repo),
		dot(cx),
		mono(fmt.Sprintf("#%d", run.Number), 11.5, colors.Faint),
	}
	if run.Actor.Login != "" {
		meta = append(meta, dot(cx),
			ui.Avatar{Name: run.Actor.Login, Image: core.Src(run.Actor.AvatarURL), Size: 16},
			caption(run.Actor.Login, colors.Muted))
	}
	if when := ago(cx, run.Created); when != "" {
		meta = append(meta, dot(cx), caption(tr(cx).StartedBy(when), colors.Faint))
	}
	var parts []core.Node
	parts = append(parts, detailHead(cx, t.Repo, run.Name, meta, []core.Node{s.openButton(cx, url), s.copyButton(cx, url)}))
	parts = append(parts, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Wrap: core.Wrap},
		Children: []core.Node{
			row(5, ui.Icon(lucide.GitBranch, 12, colors.Faint), mono(run.Branch, 11.5, colors.Muted)),
			row(5, ui.Icon(lucide.Zap, 12, colors.Faint), caption(run.Event, colors.Faint)),
			row(5, ui.Icon(lucide.GitCommitHorizontal, 12, colors.Faint), mono(shortSHA(run.Commit.ID), 11.5, colors.Muted)),
		}})
	parts = append(parts, s.jobsCards(cx, t))
	return detailScroll(parts...)
}

// shortSHA is a commit's first seven characters, as git writes it.
func shortSHA(sha string) string {
	if len(sha) <= 7 {
		return sha
	}
	return sha[:7]
}

// jobsCards is every job of a run, with its steps and its log.
func (s *session) jobsCards(cx *core.Scope, t target) core.Node {
	colors := ui.ColorsOf(cx)
	return load(cx, s, s.jobs, func(cx *core.Scope, jobs []job) core.Node {
		if len(jobs) == 0 {
			t := tr(cx)
			return card(cx, t.Jobs(), nil, emptyNote(cx, lucide.Play, t.NoJobYet(), t.NoJobNote()))
		}
		var nodes []core.Node
		for _, j := range jobs {
			j := j
			jstate := j.Conclusion
			if j.Status != "completed" {
				jstate = "running"
			}
			var steps []core.Node
			for _, st := range j.Steps {
				steps = append(steps, s.stepRow(cx, st))
			}
			var stepBox core.Node = core.View{}
			if len(steps) > 0 {
				stepBox = core.View{Style: core.Style{Gap: 1, Padding: core.Edges{Left: 10, Top: 4, Bottom: 6}}, Children: steps}
			}
			logging := s.logJob.Get() == j.ID
			openLabel := tr(cx).ShowLog()
			if logging {
				openLabel = tr(cx).HideLog()
			}
			nodes = append(nodes, card(cx, "", nil,
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(8, 12)},
					Children: []core.Node{
						ui.Icon(runIcon(j.Status, j.Conclusion), 14, runTone(colors, j.Status, j.Conclusion)),
						grow(ui.Text(j.Name, 12.5, ui.Medium, colors.Text)),
						mono(span(j.Started, j.Completed), 10.5, colors.Faint),
						statePill(cx, jstate),
						ui.Button{Text: openLabel, Variant: ui.ButtonGhost, Size: ui.SizeSmall, Icon: lucide.Terminal,
							OnPress: func() {
								if logging {
									s.logJob.Set(0)
									return
								}
								s.logJob.Set(j.ID)
							}, TestID: fmt.Sprintf("log-%d", j.ID)},
					}},
				stepBox,
				func() core.Node {
					if !logging {
						return core.View{}
					}
					return s.logPane(cx, t.Repo, j.ID)
				}(),
			))
		}
		return core.View{Style: core.Style{Gap: 10, MinWidth: core.Pt(0)}, Children: nodes}
	})
}

// stepRow is one step of a job: its number, its name, and how it went.
func (s *session) stepRow(cx *core.Scope, st step) core.Node {
	colors := ui.ColorsOf(cx)
	tone := colors.Faint
	icon := lucide.Circle
	switch st.Conclusion {
	case "success":
		icon, tone = lucide.Check, colors.Up
	case "failure":
		icon, tone = lucide.X, colors.Danger
	case "skipped":
		icon, tone = lucide.CircleSlash, colors.Faint
	}
	if st.Status != "completed" {
		icon, tone = lucide.Clock, colors.Warn
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, Padding: core.Symmetric(3, 2)},
		Children: []core.Node{
			ui.Icon(icon, 11, tone),
			grow(caption(st.Name, colors.Muted)),
			mono(span(st.Started, st.Completed), 10, colors.Faint),
		}}
}

// logPane is a job's log, the last lines of it, in the fixed-pitch font.
func (s *session) logPane(cx *core.Scope, repo string, jobID int64) core.Node {
	colors := ui.ColorsOf(cx)
	_ = repo
	return load(cx, s, s.logs, func(cx *core.Scope, text string) core.Node {
		lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
		shown := lines
		note := tr(cx).FileLines(len(lines))
		if len(lines) > 400 {
			shown = lines[len(lines)-400:]
			note = tr(cx).FileLastLines(400, len(lines))
		}
		body := ui.Text(strings.Join(shown, "\n"), 10.5, ui.Regular, colors.Code)
		body.Style.FontFamily = core.FontMonospace
		body.Style.LineHeightMultiple = 1.45
		return core.View{Style: core.Style{Borders: core.Edges{Top: 1}, Gap: 0},
			StyleFunc: func() core.Style {
				return core.Style{BorderColors: core.EdgeColors{Top: colors.Line()}, Background: colors.Field()}
			},
			Children: []core.Node{
				core.View{Style: core.Style{Padding: core.Symmetric(4, 12), Borders: core.Edges{Bottom: 1}},
					StyleFunc: func() core.Style { return core.Style{BorderColors: core.EdgeColors{Bottom: colors.Line()}} },
					Children:  []core.Node{mono(note, 9.5, colors.Faint)}},
				core.Scroll{Style: core.Style{Height: core.Pt(logHeight(len(shown)))}, Children: []core.Node{
					core.View{Style: core.Style{Padding: core.All(10)}, Children: []core.Node{body}},
				}},
			}}
	})
}

// logHeight is how tall a log shows: all of what it holds, within what a
// page can hold, since the log's own scroller takes the height its lines
// cannot.
func logHeight(lines int) core.Points {
	return min(max(core.Points(lines*16+20), 120), 320)
}

// span says how long between two RFC 3339 moments took, "" when either is
// missing.
func span(start, end string) string {
	if start == "" || end == "" {
		return ""
	}
	a, err1 := time.Parse(time.RFC3339, start)
	b, err2 := time.Parse(time.RFC3339, end)
	if err1 != nil || err2 != nil {
		return ""
	}
	d := b.Sub(a)
	switch {
	case d < time.Second:
		return "<1s"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}
