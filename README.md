# OhMyGitHub

A desktop GitHub client, written in Go and drawn by NSGo's own views: no web
view, no browser engine, one binary per platform.

## What it does

- **Pulse** — what waits on you at a glance: reviews asked of you, issues
  assigned to you, unread notifications, and mentions, each a count that
  opens the page it comes from.
- **Inbox** — GitHub's notifications, thread by thread, with a thread's latest
  comment in place. Opening a notice marks it read.
- **Pull requests** — the ones you were asked to review, the ones you
  authored, all of them, or a search. A pull request shows its state, its
  branch, its commits, files and diff, its changed files with their counts,
  and whether GitHub can merge it.
- **Issues** — assigned to you, created by you, mentioning you, or a search,
  with labels and the body as Markdown.
- **Actions** — recent workflow runs, their jobs, and each step's log.
- **Repositories and Stars** — every repository the token can see, paged the
  way GitHub pages them, browsable file by file at any branch or tag, with the
  file's source, syntax colours and all, and the repository's README rendered.
  A file opens beside the folder it came from, so the text is read next to the
  list it was picked out of rather than below it. The list's edge strip folds
  the whole column away, and the file reads at full width, and brings the
  list back the same way. A folder of the file list
  unfolds where it stands: its chevron shows the files inside it beneath the
  row, and folds them back, while the row itself still opens the folder the
  list's old way. A README written in Chinese
  is preferred where a repository has one, so a project's own Chinese words
  show rather than its English translation.

A search shows what GitHub returns for it: its first page, newest updated
first.

The navigation is a rail of icons, each named in a tooltip, and its groups
fold away: press a group's title to put its pages aside, and the app opens it
that way next time. The sidebar's toggle folds the whole left side: with the
rail away, the list column goes too, and what you opened takes its width,
and both come back when the rail opens again. The repositories file
themselves under their owner and
the stars under their groups, and each of those sections folds away the same
way. Every list keeps its scroll offset while you pick through it, and a
detail pane loads only what it shows.

What GitHub answers is kept on disk, so a page opens on the last run's list at
once and asks GitHub again behind it: switching between Repositories and Stars
no longer waits on the network each time. Press `⌘R` to ask again straight
away, which is what a list does on its own once its answer is ten minutes old.

## Languages

The app says its own words in **English** and **简体中文**, and follows the
system's language until you choose one in **Settings → Appearance → Language**.
GitHub's own text — a title, a body, a label — stays as GitHub wrote it.

Reach the language from the command palette too: `⌘K`, then "language".

## Shortcuts

| Keys | What it does |
| --- | --- |
| `⌘1` … `⌘7` | Pulse, Inbox, Pull requests, Issues, Actions, Repositories, Stars |
| `⌘K` | The command palette: pages, repositories, accounts and actions |
| `⌘R` | Ask GitHub again for everything loaded |
| `⌘,` | Settings |

`Ctrl` stands in for `⌘` on Windows and Linux.

## Running it

```sh
go tool nsgo dev ./examples/ohmygithub
```

The app needs a GitHub token: a **personal access token** (classic) with the
`repo` and `notifications` scopes, or a fine-grained one with the same access.
Paste it on the first screen, or add more identities later from Settings →
Account. Each token is one account, and the account menu at the sidebar's foot
switches between them.

### Where it keeps things

| What | Where |
| --- | --- |
| Settings, accounts and tokens | `<app data>/settings.yaml` |
| What GitHub answered | `<app data>/cache/`, one file a list |
| Avatar images | In memory |

`settings.yaml` is YAML so you can read and edit it by hand. It holds each
token **in plain text**, which is what lets the app open without a keychain
prompt; treat the file as you would the token itself.

The cache is a convenience, not a source of truth: delete its directory at any
time and the app asks GitHub for everything on its next run. An answer is kept
30 days without being read before it is dropped, and it is never shown for
another account than the one it came from.

`OHMYGITHUB_API` points the app at another REST base, for a GitHub Enterprise
install or a test's fake.

## How it is built

| File | What it holds |
| --- | --- |
| `app.go` | The session: the page shown, what is selected, the filters, and the resources that ask GitHub for each page's data |
| `cache.go` | What GitHub answered, kept on disk so a page opens on it before the network answers |
| `shell.go` | The window: the icon rail, the header, the palette, the welcome board and the settings |
| `page_*.go` | One page each: its list column and the detail of what is selected |
| `rows.go`, `widgets.go`, `pages.go` | The parts a page is made of: rows, pills, notes, cards, skeletons and error panes |
| `github.go` | The REST client: paging through `Link`, errors as they are, and the rate limit as GitHub reports it |
| `resources.go` | A resource and its states — unanswered, answered, failed — each refetchable |
| `code.go` | A repository's files: the tree, a file's text, and which README to show |
| `store.go` | `settings.yaml` as one signal: a change saves and tells what read it; the token the fetch goroutines carry comes from a plain snapshot |
| `locales/` | `en.yaml` and `zh-Hans.yaml`, and the catalog the tool generates from them |

Each page builds its body in a `core.Dynamic` of its own, made once, so a
change in one place rebuilds that part and leaves the rest — the list's scroll
offset above all — where the user put it.

### Pictures

`TestScreenshots` walks the app the way the screenshots would be taken — a
pull request, a repository's files, a Chinese README, the palette, and the
settings before and after a change of language — and writes them where a
desktop can draw:

```sh
go tool nsgo test -target windows -run TestScreenshots -screenshots docs ./examples/ohmygithub
```

`-target` takes `macos`, `windows` or `linux`. Headless it checks the walk and
skips the pixels, so a plain run of the suite passes anywhere.

### Adding a word

The catalogues are the app's only source of words. Add a key to
`locales/en.yaml` and the same key to `locales/zh-Hans.yaml`, then run:

```sh
go tool nsgo i18n ./examples/ohmygithub
```

That writes `locales/catalog_gen.go`, whose `Messages` gains a method per key
(`msgs.NavPulse()`, `msgs.NoteUnread(unread, total)`, …). `tr(cx)` gives the
messages in the language showing, and the tool fails the build when the two
catalogues disagree or the code asks for a key neither has.

## Licence

MIT, as NSGo.
