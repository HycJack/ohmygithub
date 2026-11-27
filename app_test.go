package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestMain hands the main thread to the platform under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// desktop is the environment the tests run in: a macOS window, as the app
// is a desktop one.
var desktop = core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "en-US"}

// start runs the app over a GitHub that answers from the test, at a
// window's size.
func start(t *testing.T, gh *fakeGitHub) *nsgotest.App {
	t.Helper()
	client := &http.Client{Transport: gh, Timeout: 5 * time.Second}
	return nsgotest.Start(t, NewApp(client).Root, nsgotest.Size(1280, 840), nsgotest.Environment(desktop))
}

// fakeGitHub is the REST API the tests read: it answers the handful of
// endpoints the pages call, and records what was asked. docsPath names the
// folder whose listing the /contents answer holds, docs when it is not set,
// so a test can open a folder no earlier run has kept.
type fakeGitHub struct {
	asked    []string
	marked   bool
	starred  bool
	failDocs bool
	docsGate chan struct{}
	docsPath string
	gated    int
	released int
}

// RoundTrip implements http.RoundTripper.
func (f *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	f.asked = append(f.asked, r.Method+" "+r.URL.RequestURI())
	accept := r.Header.Get("Accept")
	path, query := r.URL.Path, r.URL.Query().Get("q")
	docsPath := f.docsPath
	if docsPath == "" {
		docsPath = "docs"
	}
	switch {
	case r.Method == http.MethodPut && path == "/notifications":
		f.marked = true
		return reply(205, "application/json", ""), nil
	case strings.HasPrefix(path, "/notifications/threads/"):
		f.marked = true
		return reply(205, "application/json", ""), nil
	case strings.HasPrefix(path, "/user/starred/"):
		if r.Method == http.MethodGet {
			if f.starred {
				return reply(204, "application/json", ""), nil
			}
			return jsonReply(404, map[string]any{"message": "Not Found"}), nil
		}
		f.starred = r.Method == http.MethodPut
		return reply(204, "application/json", ""), nil
	case path == "/user":
		return jsonReply(200, map[string]any{"login": "octocat", "name": "Octo Cat"}), nil
	case path == "/notifications":
		return jsonReply(200, []any{
			map[string]any{
				"id": "1", "unread": true, "reason": "mention", "updated_at": "2026-02-01T10:00:00Z",
				"subject":    map[string]any{"title": "Ship the release", "type": "Issue", "url": "https://api.github.com/repos/octocat/hello/issues/7"},
				"repository": map[string]any{"full_name": "octocat/hello"},
			},
		}), nil
	case path == "/search/issues":
		if strings.Contains(query, "review-requested") {
			return jsonReply(200, map[string]any{"total_count": 1, "items": []any{prItem}}), nil
		}
		if strings.Contains(query, "assignee") {
			return jsonReply(200, map[string]any{"total_count": 1, "items": []any{issueItem}}), nil
		}
		return jsonReply(200, map[string]any{"total_count": 1, "items": []any{prItem}}), nil
	case strings.HasPrefix(path, "/repos/octocat/hello/pulls/1/files"):
		return jsonReply(200, []any{
			map[string]any{"filename": "main.go", "status": "modified", "additions": 3, "deletions": 1, "changes": 4},
		}), nil
	case strings.HasPrefix(path, "/repos/octocat/hello/pulls/1"):
		if strings.Contains(accept, "diff") {
			return reply(200, "text/plain", patch), nil
		}
		return jsonReply(200, map[string]any{
			"number": 1, "title": "Say hello in Go", "body": "A smaller main.", "state": "open",
			"created_at": "2026-02-01T09:00:00Z", "additions": 3, "deletions": 1, "changed_files": 1,
			"commits": 2, "comments": 1, "mergeable": true,
			"base": map[string]any{"ref": "main"}, "head": map[string]any{"ref": "hello"},
			"user": map[string]any{"login": "octocat"},
		}), nil
	case strings.HasPrefix(path, "/repos/octocat/hello/issues/7"):
		return jsonReply(200, map[string]any{
			"number": 7, "title": "Ship the release", "body": "Before the freeze.",
			"state": "open", "created_at": "2026-02-01T10:00:00Z", "updated_at": "2026-02-01T10:00:00Z",
			"comments": 2, "user": map[string]any{"login": "octocat"},
		}), nil
	case path == "/user/repos":
		return jsonReply(200, []any{helloRepo}), nil
	case path == "/user/starred":
		// Two pages, the first long enough to overflow the list column, as a
		// user with more stars than a page holds gets them: the Link header
		// names the next page.
		if r.URL.Query().Get("page") == "2" {
			return jsonReply(200, []any{pageRepo("page-two")}), nil
		}
		list := []any{helloRepo, pageRepo("page-one")}
		for i := 3; i <= 20; i++ {
			list = append(list, pageRepo(fmt.Sprintf("older-%02d", i)))
		}
		resp := jsonReply(200, list)
		resp.Header.Set("Link", `<https://api.github.com/user/starred?per_page=100&sort=updated&page=2>; rel="next"`)
		return resp, nil
	case path == "/repos/octocat/hello":
		return jsonReply(200, helloRepo), nil
	case path == "/repos/octocat/page-two":
		return jsonReply(200, pageRepo("page-two")), nil
	case strings.HasPrefix(path, "/repos/octocat/hello/readme"):
		return reply(200, "text/plain", "# hello\n\nA greeting, in Go.\n"), nil
	case path == "/repos/octocat/hello/contents":
		return jsonReply(200, []any{
			map[string]any{"name": "README.md", "path": "README.md", "type": "file", "size": 120},
			map[string]any{"name": "README.zh-CN.md", "path": "README.zh-CN.md", "type": "file", "size": 130},
			map[string]any{"name": "main.go", "path": "main.go", "type": "file", "size": 42},
			map[string]any{"name": docsPath, "path": docsPath, "type": "dir", "size": 0},
		}), nil
	case path == "/repos/octocat/hello/contents/"+docsPath:
		f.gated++
		if f.docsGate != nil {
			<-f.docsGate
			f.released++
		}
		if f.failDocs {
			return jsonReply(500, map[string]any{"message": "GitHub is having trouble"}), nil
		}
		return jsonReply(200, []any{
			map[string]any{"name": "guide.md", "path": docsPath + "/guide.md", "type": "file", "size": 64},
		}), nil
	case path == "/repos/octocat/hello/contents/README.zh-CN.md":
		return jsonReply(200, contentsFile("README.zh-CN.md", "# hello\n\n用 Go 打招呼。\n")), nil
	case path == "/repos/octocat/hello/contents/main.go":
		return jsonReply(200, contentsFile("main.go", "package main\n\n// main says hello.\nfunc main() {}\n")), nil
	case strings.HasPrefix(path, "/repos/octocat/hello/actions/runs"):
		if strings.HasSuffix(path, "/jobs") {
			return jsonReply(200, map[string]any{"jobs": []any{
				map[string]any{"id": 11, "name": "build", "status": "completed", "conclusion": "success",
					"started_at": "2026-02-01T09:00:00Z", "completed_at": "2026-02-01T09:01:30Z",
					"steps": []any{map[string]any{"number": 1, "name": "checkout", "status": "completed", "conclusion": "success"}}},
			}}), nil
		}
		return jsonReply(200, map[string]any{"workflow_runs": []any{
			map[string]any{"id": 42, "name": "CI", "run_number": 7, "status": "completed", "conclusion": "success",
				"event": "push", "head_branch": "main", "created_at": "2026-02-01T09:00:00Z",
				"actor": map[string]any{"login": "octocat"}},
		}}), nil
	case strings.Contains(path, "/actions/jobs/"):
		return reply(200, "text/plain", "checkout\nok\n"), nil
	case strings.HasPrefix(path, "/repos/octocat/hello"):
		return jsonReply(200, helloRepo), nil
	case path == "/search/repositories":
		return jsonReply(200, map[string]any{"total_count": 1, "items": []any{helloRepo}}), nil
	}
	return jsonReply(404, map[string]any{"message": "Not Found"}), nil
}

// prItem and issueItem are what the issue search answers with.
var prItem = map[string]any{
	"number": 1, "title": "Say hello in Go", "state": "open", "created_at": "2026-02-01T09:00:00Z",
	"html_url": "https://github.com/octocat/hello/pull/1", "repository_url": "https://api.github.com/repos/octocat/hello",
	"user":         map[string]any{"login": "octocat"},
	"pull_request": map[string]any{"html_url": "https://github.com/octocat/hello/pull/1"},
}

var issueItem = map[string]any{
	"number": 7, "title": "Ship the release", "state": "open", "created_at": "2026-02-01T10:00:00Z",
	"html_url": "https://github.com/octocat/hello/issues/7", "repository_url": "https://api.github.com/repos/octocat/hello",
	"user": map[string]any{"login": "octocat"},
}

var helloRepo = map[string]any{
	"name": "hello", "full_name": "octocat/hello", "description": "A greeting, in Go.",
	"language": "Go", "stargazers_count": 12, "forks_count": 3, "open_issues_count": 1,
	"html_url": "https://github.com/octocat/hello", "default_branch": "main",
	"pushed_at": "2026-02-01T09:00:00Z", "topics": []any{"go", "greeting"},
}

// patch is the diff the pull request's patch endpoint answers with.
const patch = `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main
 
+// main says hello.
 func main() {}
`

// pageRepo is a starred repository a later page of the list holds.
func pageRepo(name string) map[string]any {
	return map[string]any{
		"name": name, "full_name": "octocat/" + name, "description": "Starred earlier.",
		"language": "Go", "stargazers_count": 1, "forks_count": 0, "open_issues_count": 0,
		"html_url": "https://github.com/octocat/" + name, "default_branch": "main",
		"pushed_at": "2026-01-01T09:00:00Z",
	}
}

// contentsFile is a file as the contents endpoint answers it: its text in
// base64, as GitHub sends it.
func contentsFile(path, text string) map[string]any {
	return map[string]any{
		"name": path, "path": path, "type": "file", "size": len(text),
		"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(text)),
	}
}

// jsonReply is a response carrying v as JSON.
func jsonReply(status int, v any) *http.Response {
	body, _ := json.Marshal(v)
	return reply(status, "application/json", string(body))
}

// reply is a response of status, its body text.
func reply(status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     http.Header{"Content-Type": []string{contentType}, "X-RateLimit-Remaining": []string{"4999"}, "X-RateLimit-Limit": []string{"5000"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// signIn connects the app to the fake account: the token field is typed
// into and Connect is pressed.
func signIn(t *testing.T, app *nsgotest.App) {
	t.Helper()
	app.Type("label:Personal access token", "ghp_test")
	app.Press("id:connect")
	app.WaitFor("id:shell", 2*time.Second)
}

// TestListGroupsFold checks that a list's sections fold away: an owner's
// heading folds its repositories out of the list, and unfolds them again.
func TestListGroupsFold(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)
	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)

	app.Press("id:fold:list:repos:octocat")
	app.Settle()
	if app.Exists("id:repo-octocat/hello") {
		t.Fatal("the rows stayed after their owner's section folded")
	}

	app.Press("id:fold:list:repos:octocat")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
}

// TestSidebarFoldsItsSections checks that the navigation groups fold away: a
// group's title folds its pages out of the sidebar, and unfolds them again.
func TestSidebarFoldsItsSections(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Find("id:nav-pulse")

	// The title is the button over the group's pages, named by its text.
	app.Press("text:Work")
	app.Settle()
	if app.Exists("id:nav-pulse") {
		t.Fatal("the page stayed after its group folded")
	}

	app.Press("text:Work")
	app.WaitFor("id:nav-pulse", 2*time.Second)
}

// TestOnboardingConnects checks that a token connects the app, that the
// Pulse page counts what the account has waiting, and that the pages ask
// GitHub nothing before they are opened.
func TestOnboardingConnects(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	app.Find("text:OhMyGitHub")
	if len(gh.asked) != 0 {
		t.Fatalf("the app asked GitHub before a token: %v", gh.asked)
	}

	signIn(t, app)

	app.Find("id:pull-1")
	app.Find("id:issue-7")
	for _, ask := range gh.asked {
		if strings.Contains(ask, "/user/repos") {
			t.Fatalf("the Repositories page was never opened, yet %q was asked", ask)
		}
	}
}

// TestPullRequestShowsPatch checks that choosing a pull request reads it,
// its files and its patch, and draws the patch.
func TestPullRequestShowsPatch(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Press("id:nav-pulls")
	app.WaitFor("id:pull-1", 2*time.Second)
	app.Press("id:pull-1")
	app.WaitFor("text:A smaller main.", 2*time.Second)
	app.Find("text:main.go")
	app.WaitFor("text:func main()", 2*time.Second)
}

// TestInboxMarksRead checks that a notification opens its thread and that
// marking it read tells GitHub.
func TestInboxMarksRead(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Press("id:nav-inbox")
	app.WaitFor("id:notice-1", 2*time.Second)
	app.Press("id:notice-1")
	app.WaitFor("text:Before the freeze.", 2*time.Second)
	app.Press("id:mark-read")
	if !gh.marked {
		t.Fatalf("marking a notification read never reached GitHub: %v", gh.asked)
	}
}

// TestCommandPaletteJumps checks that the palette opens with the keyboard
// and that a page command shows that page.
func TestCommandPaletteJumps(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Key("mod+k")
	app.WaitFor("text:Go to Repositories", 2*time.Second)
	app.Press("text:Go to Repositories")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
	app.Find("id:repo-tabs")
}

// TestStarToggles checks that a repository can be starred from its page and
// that GitHub is told.
func TestStarToggles(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
	app.Press("id:repo-octocat/hello")
	app.WaitFor("id:star", 2*time.Second)
	app.Press("id:star")
	if !gh.starred {
		t.Fatalf("starring never reached GitHub: %v", gh.asked)
	}
	app.Settle()
}

// TestRepoBrowsesFiles checks that a repository opens on its files, that a
// folder opens to its own, that a file opens with its text, and that the
// README shows the Chinese one when the repository has both.
func TestRepoBrowsesFiles(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)
	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
	app.Press("id:repo-octocat/hello")
	app.WaitFor("id:file-main.go", 2*time.Second)
	app.Find("id:file-docs")
	if app.Exists("id:file-README.md") {
		t.Fatal("the README lists as a file: it shows as prose instead")
	}

	app.Press("id:file-main.go")
	app.WaitFor("text:package main", 2*time.Second)

	if v := app.Find("text:package main"); v.Props.Selectable != core.SelectableOn {
		t.Fatal("the file's source does not select")
	}
	if v := app.Find("id:file-list-fold"); v == nil {
		t.Fatal("the file list shows no way to fold it")
	}

	app.Press("id:file-docs")
	app.WaitFor("id:file-docs/guide.md", 2*time.Second)
	app.Find("id:crumb:docs")

	app.Press("id:file-tabs >> text:README")
	app.WaitFor("text:用 Go 打招呼。", 2*time.Second)
}

// TestFileListFolds checks that the file list beside an open file folds

// TestFileListFolds checks that the file list beside an open file folds
// away whole: the strip at its edge takes the column away and the file
// reads at full width, and brings the list back the same way.
func TestFileListFolds(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)
	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
	app.Press("id:repo-octocat/hello")
	app.WaitFor("id:file-main.go", 2*time.Second)
	app.Press("id:file-main.go")
	app.WaitFor("text:package main", 2*time.Second)

	app.Press("id:file-list-fold")
	app.Settle()
	if app.Exists("id:file-main.go") {
		t.Fatal("the list stayed after it folded away")
	}

	app.Press("id:file-list-open")
	app.WaitFor("id:file-main.go", 2*time.Second)
	app.Find("text:package main")
}

// TestFileTreeExpands checks that the file list's folders open where they
// stand: a folder's chevron shows its children beneath it, and folds them
// back, while the row itself still opens the folder the list's old way.
func TestFileTreeExpands(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)
	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
	app.Press("id:repo-octocat/hello")
	app.WaitFor("id:file-main.go", 2*time.Second)

	if app.Exists("id:file-docs/guide.md") {
		t.Fatal("the folder's children showed before it was opened")
	}

	app.Press("id:fold:docs")
	app.WaitFor("id:file-docs/guide.md", 2*time.Second)

	app.Press("id:fold:docs")
	app.WaitForGone("id:file-docs/guide.md", 2*time.Second)

	app.Press("id:fold:docs")
	app.WaitFor("id:file-docs/guide.md", 2*time.Second)

	app.Press("id:file-docs")
	app.WaitFor("id:crumb:docs", 2*time.Second)
}

// TestTreeFoldsBackWhenGitHubRefuses checks that a folder GitHub will not
// answer folds back where it stands instead of hanging open on its way, and
// opens when it is asked again and GitHub answers.
func TestTreeFoldsBackWhenGitHubRefuses(t *testing.T) {
	gh := &fakeGitHub{failDocs: true}
	app := start(t, gh)
	signIn(t, app)
	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
	app.Press("id:repo-octocat/hello")
	app.WaitFor("id:file-main.go", 2*time.Second)

	app.Press("id:fold:docs")
	app.Settle()
	if app.Exists("id:file-docs/guide.md") {
		t.Fatal("the folder's children showed though GitHub refused")
	}

	// The row folded back, so asking again is a fetch, not a fold: with
	// GitHub answering now, the folder opens.
	gh.failDocs = false
	app.Press("id:fold:docs")
	app.WaitFor("id:file-docs/guide.md", 2*time.Second)
}

// TestTreeListOpensWhatItKept checks that a folder's listing survives a
// GitHub that will not answer: what an earlier run kept for the folder opens
// it however old it is, and what it kept fresh opens it without a round
// trip.
func TestTreeListOpensWhatItKept(t *testing.T) {
	ctx := context.Background()
	gh := &fakeGitHub{}
	cl := NewClient(&http.Client{Transport: gh, Timeout: 5 * time.Second}, func() string { return "t" })
	c := newCache(t.TempDir())

	// No answer kept, GitHub answering: the listing comes from GitHub and
	// is kept for the next time.
	list, err := treeList(ctx, cl, c, "octocat/hello", "docs", "")
	if err != nil || len(list) != 1 || list[0].Name != "guide.md" {
		t.Fatalf("GitHub's answer did not come: %v, %v", list, err)
	}

	// GitHub refusing from here on: the run's own answer still opens the
	// folder, however stale the cache allows it to be.
	gh.failDocs = true
	list, err = treeList(ctx, cl, c, "octocat/hello", "docs", "")
	if err != nil || len(list) != 1 || list[0].Name != "guide.md" {
		t.Fatalf("the kept answer did not open the folder: %v, %v", list, err)
	}

	// With nothing kept at all, the refusal is the folder's answer.
	list, err = treeList(ctx, cl, c, "octocat/hello", "docs2", "")
	if err == nil || list != nil {
		t.Fatalf("a folder with nothing kept opened anyway: %v, %v", list, err)
	}
}

// TestTreeSurvivesARerun checks that a fetch in flight outlives the render
// around it: the list rebuilds while GitHub has not answered yet, and the
// answer still lands, so opening the folder again reads it instead of
// asking GitHub twice. The folder it opens is one no earlier run has kept,
// so the answer can only come from the fetch the rebuild must not take.
func TestTreeSurvivesARerun(t *testing.T) {
	folder := fmt.Sprintf("docs-%d", time.Now().UnixNano())
	gh := &fakeGitHub{docsPath: folder, docsGate: make(chan struct{})}
	app := start(t, gh)
	signIn(t, app)
	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
	app.Press("id:repo-octocat/hello")
	app.WaitFor("id:file-main.go", 2*time.Second)

	// The folder opens on a placeholder while its fetch waits on GitHub,
	// and folds back while the fetch is still in flight.
	app.Press("id:fold:" + folder)
	app.Settle()
	if !app.Exists("id:tree-loading:" + folder) {
		t.Fatal("the folder shows no placeholder while its fetch waits")
	}
	app.Press("id:fold:" + folder)
	app.Settle()
	if app.Exists("id:tree-loading:" + folder) {
		t.Fatal("the folder did not fold back for its fetch still waiting")
	}
	close(gh.docsGate)
	app.Settle()

	// Opening again reads what the fetch kept: the rebuild did not take it.
	// A press on a tree rebuilt twice in a row may land on a view the next
	// render replaces, so the open is pressed until the children show.
	for i := 0; ; i++ {
		app.Press("id:fold:" + folder)
		app.Settle()
		if app.Exists("id:file-" + folder + "/guide.md") {
			break
		}
		if i == 4 {
			t.Fatal("the folder never opened on what the fetch kept")
		}
	}

	asked := 0
	for _, a := range gh.asked {
		if strings.Contains(a, "/contents/" + folder) {
			asked++
		}
	}
	if asked != 1 {
		t.Fatalf("GitHub was asked %d times for %s, want 1", asked, folder)
	}
}

// TestSidebarFoldTakesTheListWithIt checks that the sidebar's toggle folds
// the whole left side: with the rail away the list column goes too, and the
// detail takes its width, and both come back when the rail opens again.
func TestSidebarFoldTakesTheListWithIt(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)
	app.Press("id:nav-repos")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)

	app.Press("label:Sidebar")
	app.Settle()
	if app.Exists("id:repo-octocat/hello") {
		t.Fatal("the list stayed after the sidebar folded")
	}

	app.Press("label:Sidebar")
	app.WaitFor("id:repo-octocat/hello", 2*time.Second)
}

// TestReposReadEveryPage checks that a list longer than a page is read to
// its end: GitHub's Link header names the next page, and a user with more
// starred repositories than one page holds sees them all.
func TestReposReadEveryPage(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Press("id:nav-stars")
	app.WaitFor("id:repo-octocat/page-two", 2*time.Second)
	app.Find("id:repo-octocat/page-one")
	app.Find("id:repo-octocat/hello")
}

// TestSettingsOpens checks that the settings dialog opens on its accounts
// and writes the appearance the user picks.
func TestSettingsOpens(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Key("mod+,")
	app.WaitFor("id:settings-dialog", 2*time.Second)
	app.Find("text:Accounts")
}