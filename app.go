package main

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/HycJack/ohmygithub/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// The pages the sidebar shows, by the name the settings file keeps.
const (
	pagePulse   = "pulse"
	pageInbox   = "inbox"
	pagePulls   = "pulls"
	pageIssues  = "issues"
	pageActions = "actions"
	pageRepos   = "repos"
	pageStars   = "stars"
)

// What a list of pull requests or issues searches, as the search field's
// choices name it.
const (
	scopeReview   = "review"
	scopeInvolved = "involved"
	scopeMine     = "mine"
	scopeAll      = "all"

	scopeAssigned = "assigned"
	scopeMentions = "mentions"
)

// Kinds of thing a detail pane shows.
const (
	kindPull   = "pull"
	kindIssue  = "issue"
	kindRun    = "run"
	kindRepo   = "repo"
	kindNotice = "notice"
)

// App is what the app is made of apart from its reactive graph: the HTTP
// client its API calls go through, which a test replaces.
type App struct {
	http *http.Client
}

// NewApp returns the app, asking GitHub through hc.
func NewApp(hc *http.Client) *App { return &App{http: hc} }

// Root builds the app: settings and the GitHub client, a session of page
// state and resources, and the window's shell with the app's overlays.
func (a *App) Root(cx *core.Scope) core.Node {
	st := newStore(cx, cx.DataDir())
	applyAppearance(workbench(), st.get().Appearance, cx)
	cx.SetLocale(st.get().Language)
	s := newSession(cx, a, st)
	s.bindKeys(cx)
	return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
		core.Show{
			When: s.signedIn,
			Then: func(cx *core.Scope) core.Node { return s.shell(cx) },
			Else: func(cx *core.Scope) core.Node { return s.welcome(cx) },
		},
		// The overlays take their words as they are built, so each is built
		// by a Dynamic of its own: changing the language rebuilds them as
		// it rebuilds the shell and the pages.
		core.Dynamic(s.palette),
		core.Dynamic(s.settings),
		core.Dynamic(s.groupDialog),
		ui.Toasts{Toaster: s.toaster, Placement: ui.ToastBottomEnd, Inset: 16, CloseLabel: tr(cx).SettingsClose(), TestID: "toasts"}.Render(cx),
	}}
}

// tr is the app's words in the language it shows. A node built again, as
// a page is when its language changes, says them again.
func tr(cx *core.Scope) locales.Messages { return locales.For(cx) }

// target names what a detail pane shows.
type target struct {
	Kind   string
	Repo   string
	Number int
	ID     string
}

// session is one run of the app's reactive state: the page shown, the
// filters, what is selected, and the resources that ask GitHub for the
// data each of them shows.
type session struct {
	app *App
	st  *store
	cl  *Client
	cx  *core.Scope
	// bg is the session's own context, taken once as the session is built:
	// it lasts as long as the session does, however often the window's
	// computations run again. A context taken while a press runs belongs to
	// the computation running then, and the next render of it cancels the
	// work in flight, which is what async hands the work instead.
	bg context.Context
	// cache is what GitHub answered last run, so a list shows at once and
	// asks again behind it.
	cache *cache

	page      *core.Signal[string]
	epoch     *core.Signal[int]
	sel       *core.Signal[target]
	visited   map[string]*core.Signal[bool]
	// folds is which navigation groups are open, made once per group so
	// they keep their state as the sections are built again.
	folds     map[string]*core.Signal[bool]
	widthStop func() bool


	sidebarOpen  *core.Signal[bool]
	paletteOpen  *core.Signal[bool]
	settingsOpen *core.Signal[bool]
	settingsCat  *core.Signal[string]
	tokenDraft   *core.Signal[string]
	groupDraft   *core.Signal[string]
	groupOpen    *core.Signal[bool]

	pullState  *core.Signal[string]
	pullScope  *core.Signal[string]
	pullQuery  *core.Signal[string]
	issueState *core.Signal[string]
	issueScope *core.Signal[string]
	issueQuery *core.Signal[string]
	inboxAll   *core.Signal[bool]
	inboxQuery *core.Signal[string]
	repoTab    *core.Signal[string]
	repoLang   *core.Signal[string]
	repoQuery  *core.Signal[string]
	repoSearch *core.Signal[string]

	// What a repository's detail shows: its code, or its README, the
	// folder and file the code tab is on, the version it reads, and which
	// README the page shows when a repository has more than one.
	repoView   *core.Signal[string]
	codePath   *core.Signal[string]
	codeRef    *core.Signal[string]
	openFile   *core.Signal[string]
	readmePick *core.Signal[string]
	codeQuery  *core.Signal[string]
	// tree is the file list's folders the user opened, and what each holds
	// once GitHub answered, so a folder opens where it stands instead of
	// taking the whole list somewhere else.
	tree *core.Signal[treeState]
	// fileListOpen is whether the file list shows beside the file it came
	// from: the strip at its edge folds the whole list away, and the file
	// takes the width.
	fileListOpen *core.Signal[bool]

	starGroup  *core.Signal[string]
	starQuery  *core.Signal[string]
	actionsAt  *core.Signal[string]
	listWidth  *core.Signal[core.Points]
	logJob     *core.Signal[int64]

	toaster *ui.Toaster

	me            *core.Resource[user]
	notifs        *core.Resource[[]notification]
	pulseReviews  *core.Resource[[]searchItem]
	pulseAssigned *core.Resource[[]searchItem]
	pulls         *core.Resource[[]searchItem]
	issues        *core.Resource[[]searchItem]
	repos         *core.Resource[[]repo]
	starred       *core.Resource[[]repo]
	found         *core.Resource[[]repo]
	runs          *core.Resource[[]workflowRun]
	pullDetail    *core.Resource[pullRequest]
	pullDiff      *core.Resource[string]
	pullFiles     *core.Resource[[]pullFile]
	issueOne      *core.Resource[issue]
	noticeOne     *core.Resource[issue]
	repoOne       *core.Resource[repo]
	readmeChoice  *core.Resource[readmeDoc]
	rootFiles     *core.Resource[[]fileEntry]
	dirFiles      *core.Resource[[]fileEntry]
	fileOne       *core.Resource[fileContent]
	jobs          *core.Resource[[]job]
	logs          *core.Resource[string]
	starredNow    *core.Resource[bool]
}

// lazyResource loads in the background once the page that shows it has
// been opened, and again when the session's epoch changes: refresh bumps
// it, and so does another account.
type lazySrc[S comparable] struct {
	Key   S
	Epoch int
}

// lazy loads what fetch returns once gate allows it, for each epoch.
func lazy[T any](cx *core.Scope, s *session, gate func() bool, epoch func() int, name func(time.Time) string,
	fetch func(context.Context) (T, error)) *core.Resource[T] {
	return lazyKeyed(cx, s, gate, epoch, func() struct{} { return struct{}{} },
		func(_ struct{}, _ time.Time) string { return name(time.Now()) },
		func(ctx context.Context, _ struct{}) (T, error) { return fetch(ctx) })
}

// lazyKeyed is lazy for a resource whose load depends on key, such as the
// filter a search takes. What an earlier run kept for the key is what the
// resource holds before its first load ends, so a page opens on what GitHub
// said last time and asks again behind it.
func lazyKeyed[S comparable, T any](cx *core.Scope, s *session, gate func() bool, epoch func() int, key func() S,
	name func(S, time.Time) string, fetch func(context.Context, S) (T, error)) *core.Resource[T] {
	initial := func(k S, ok bool) T {
		var zero T
		if s == nil || s.cache == nil || !ok {
			return zero
		}
		if kept, _, hit := readCache[T](s.cache, name(k, time.Now())); hit {
			return kept
		}
		return zero
	}
	var warm S
	warmOK := false
	if gate != nil {
		warmOK = gate()
		if warmOK && key != nil {
			warm = key()
		}
	}
	// The gate and the key are read once here, outside any computation:
	// this runs while the session is built, where no scope tracks reads.
	return core.NewResourceWithValue(cx, initial(warm, warmOK),
		func() (lazySrc[S], bool) {
			if !gate() {
				return lazySrc[S]{}, false
			}
			return lazySrc[S]{Key: key(), Epoch: epoch()}, true
		},
		func(ctx context.Context, src lazySrc[S], info core.ResourceInfo) (T, error) {
			// A refetch asks GitHub, which is what refresh and an account
			// change are for; so does the first load of a key whose kept
			// answer is older than the cache allows, or which has none.
			key := ""
			if s != nil && s.cache != nil {
				key = name(src.Key, time.Now())
			}
			if key != "" && !info.Refetching {
				if kept, at, ok := readCache[T](s.cache, key); ok && time.Since(at) < s.cache.stale {
					return kept, nil
				}
			}
			v, err := fetch(ctx, src.Key)
			if err == nil && key != "" {
				writeCache(s.cache, key, v)
			}
			return v, err
		})
}

// newSession builds a run of the app: its state, its client and the
// resources each page shows, none of which loads before its page opens.
func newSession(cx *core.Scope, a *App, st *store) *session {
	s := &session{
		app: a, st: st, cx: cx, bg: cx.Context(),
		// The answers are kept on disk beside the settings, and in the
		// cache directory the platform gives the app where the data one
		// cannot be written: a page opens on the last run's list at once.
		cache:   newCache(cacheHome(cx)),
		page:    core.NewSignal(cx, st.get().Page),
		epoch:   core.NewSignal(cx, 0),
		sel:     core.NewSignal(cx, target{}),
		visited: map[string]*core.Signal[bool]{},
		folds:   map[string]*core.Signal[bool]{},


		sidebarOpen:  core.NewSignal(cx, true),
		paletteOpen:  core.NewSignal(cx, false),
		settingsOpen: core.NewSignal(cx, false),
		settingsCat:  core.NewSignal(cx, "account"),
		tokenDraft:   core.NewSignal(cx, ""),
		groupDraft:   core.NewSignal(cx, ""),
		groupOpen:    core.NewSignal(cx, false),

		pullState:  core.NewSignal(cx, "open"),
		pullScope:  core.NewSignal(cx, st.get().PullScope),
		pullQuery:  core.NewSignal(cx, ""),
		issueState: core.NewSignal(cx, "open"),
		issueScope: core.NewSignal(cx, scopeMine),
		issueQuery: core.NewSignal(cx, ""),
		inboxAll:   core.NewSignal(cx, false),
		inboxQuery: core.NewSignal(cx, ""),
		repoTab:    core.NewSignal(cx, "mine"),
		repoLang:   core.NewSignal(cx, ""),
		repoQuery:  core.NewSignal(cx, ""),
		repoSearch: core.NewSignal(cx, ""),

		repoView:   core.NewSignal(cx, repoTabCode),
		codePath:   core.NewSignal(cx, ""),
		codeRef:    core.NewSignal(cx, refDefault),
		openFile:   core.NewSignal(cx, ""),
		readmePick: core.NewSignal(cx, ""),
		codeQuery:  core.NewSignal(cx, ""),
		tree:       core.NewSignalFunc(cx, newTreeState(), func(a, b treeState) bool { return false }),
		fileListOpen: core.NewSignal(cx, true),

		starGroup:  core.NewSignal(cx, ""),
		starQuery:  core.NewSignal(cx, ""),
		actionsAt:  core.NewSignal(cx, st.get().ActionsRepo),
		listWidth:  core.NewSignal(cx, st.get().ListWidth),
		logJob:     core.NewSignal(cx, int64(0)),
		toaster:    ui.NewToaster(cx),
	}
	for _, page := range []string{pagePulse, pageInbox, pagePulls, pageIssues, pageActions, pageRepos, pageStars} {
		s.visited[page] = core.NewSignal(cx, page == st.get().Page)
	}
	s.cl = NewClient(a.http, st.liveToken)
	s.load(cx)

	// What the app no longer reads goes once a run, away from the graph.
	if s.cache != nil {
		kept := s.cache
		go sweepCache(kept, cacheKeep)
	}

	return s
}

// gate is the "has this page been opened" state, which keeps a resource
// from loading before the user could see it, and the account it needs: a
// page opened before the app has a token waits for one.
func (s *session) gate(page string) func() bool {
	v := s.visited[page]
	return func() bool { return v.Get() && s.st.token() != "" }
}

// gateAny is gate for what more than one page shows: the repository list
// fills the Actions page's Select as well as the Repositories page.
func (s *session) gateAny(pages ...string) func() bool {
	gates := make([]func() bool, 0, len(pages))
	for _, page := range pages {
		gates = append(gates, s.gate(page))
	}
	return func() bool {
		for _, open := range gates {
			if open() {
				return true
			}
		}
		return false
	}
}

// goPage shows a page, remembering it and marking it as opened.
func (s *session) goPage(page string) {
	if v, ok := s.visited[page]; ok {
		v.Set(true)
	}
	s.page.Set(page)
	s.st.update(func(set *settings) { set.Page = page })
}

// refresh asks every loaded resource again.
func (s *session) refresh() {
	s.epoch.Update(func(e int) int { return e + 1 })
	s.toast(ui.ToastSuccess, tr(s.cx).Refreshed(), tr(s.cx).RefreshedNote())
}

// toast shows a note at the window's bottom end.
func (s *session) toast(kind ui.ToastType, title, detail string) {
	s.toaster.Show(ui.ToastContent{Type: kind, Title: title, Description: detail})
}

// fail reports an error the app cannot show in place, and logs it, so the
// run's console holds what a toast said after the toast is gone.
func (s *session) fail(title string, err error) {
	if err == nil {
		return
	}
	log.Printf("ohmygithub: %s: %v", title, err)
	s.toaster.Show(ui.ToastContent{Type: ui.ToastError, Title: title, Description: err.Error(), Duration: 8e9})
}

// signedIn is whether the app has an account to ask GitHub with. It reads
// the store's own signal rather than the settings, so that saving a page
// does not rebuild the window's shell.
func (s *session) signedIn() bool { return s.st.signed.Get() }

// openExternal opens a URL in the user's browser.
func (s *session) openExternal(cx *core.Scope, url string) {
	if strings.TrimSpace(url) == "" {
		return
	}
	cx.OpenURL(url, func(ok bool) {
		if !ok {
			s.toast(ui.ToastWarning, tr(cx).NothingOpened(), url)
		}
	})
}

// copyLink puts a URL on the clipboard.
func (s *session) copyLink(cx *core.Scope, url string) {
	cx.SetClipboard(url)
	s.toast(ui.ToastSuccess, tr(cx).LinkCopied(), url)
}
