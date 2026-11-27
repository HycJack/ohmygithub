// Command ohmygithub is a desktop client for GitHub: notifications, pull
// requests with their patches, issues, workflow runs with their logs, and
// the account's repositories and stars, in one window that asks the REST
// API with a personal access token. It is the Oh My GitHub Desktop app
// written again in Go, drawn by NSGo's own views.
package main

import (
	"net/http"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	client := &http.Client{Timeout: 45 * time.Second}
	nsgo.Run(NewApp(client).Root,
		nsgo.WindowSize(1280, 840),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 960, MinHeight: 640}),
		nsgo.Appearance(core.AppearanceSystem),
	)
}
