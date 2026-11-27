package main

import (
	"testing"
	"time"
)

// TestLanguageSwitch checks that the settings name the app's languages,
// and that picking one changes the words the window shows, the dialog's
// included: its own words are the catalogs' too, so they change with the
// pages behind it.
func TestLanguageSwitch(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Key("mod+,")
	app.WaitFor("id:settings-dialog", 2*time.Second)
	app.Press("id:settings-nav-appearance")
	app.WaitFor("id:language", 2*time.Second)

	app.Press("id:language")
	app.WaitFor("text:简体中文", 2*time.Second)
	app.Press("text:简体中文")

	// The dialog's own words are the new ones: the category shown, one
	// from the sidebar beside it, and the setting the pick was made on.
	app.WaitFor("id:settings-nav-account >> text:账户", 2*time.Second)
	app.Find("id:settings-nav-about >> text:关于")
	app.Find("id:settings-appearance-language")
}

// TestLanguageFromThePalette checks the palette's way to the setting: it
// opens the settings where the languages are chosen.
func TestLanguageFromThePalette(t *testing.T) {
	gh := &fakeGitHub{}
	app := start(t, gh)
	signIn(t, app)

	app.Key("mod+k")
	app.WaitFor("id:palette", 2*time.Second)
	app.Press("text:Language")
	app.WaitFor("id:language", 2*time.Second)
}
