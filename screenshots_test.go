package main

import (
	"testing"
)

// TestScreenshots walks the app the way README.md's pictures do, and
// leaves the walk checked even where there are no pixels to take: run it
// with `go tool nsgo test -target windows -run TestScreenshots
// ./examples/ohmygithub` to write them.
func TestScreenshots(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	pullRequest := func() {
		app.Press("id:nav-pulls")
		app.WaitFor("id:pull-1", 2e9)
		app.Press("id:pull-1")
		app.WaitFor("text:func main()", 2e9)
	}
	repo := func() {
		app.Press("id:nav-repos")
		app.WaitFor("id:repo-octocat/hello", 2e9)
		app.Press("id:repo-octocat/hello")
		app.WaitFor("text:main.go", 2e9)
	}
	readme := func() {
		app.Press("id:file-tabs >> text:README")
		app.WaitFor("text:用 Go 打招呼。", 2e9)
	}
	palette := func() {
		app.Key("mod+k")
		app.WaitFor("id:palette", 2e9)
	}
	settings := func(category string) {
		app.Press("id:settings")
		app.WaitFor("id:settings-dialog", 2e9)
		app.Press("id:settings-nav-" + category)
		app.WaitFor("id:settings-nav-"+category, 2e9)
	}
	language := func() {
		app.Press("id:language")
		app.WaitFor("text:简体中文", 2e9)
		app.Press("text:简体中文")
		app.WaitFor("id:settings-nav-account >> text:账户", 2e9)
	}
	shoot := func(name string) {
		app.Settle()
		app.Screenshot("ohmygithub/" + name + ".png")
	}

	shoot("pulse")
	pullRequest()
	shoot("pull-request")
	repo()
	shoot("repository")
	readme()
	shoot("readme")
	palette()
	shoot("palette")
	app.Key("escape")
	settings("appearance")
	shoot("settings")
	language()
	shoot("settings-chinese")
}
