package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/nsgo/core"
)

// account is one GitHub identity the app keeps: the personal access token
// it sends, and what the API said about the token's owner, so the app can
// show a name before it asks again.
type account struct {
	Login  string `yaml:"login"`
	Name   string `yaml:"name"`
	Avatar string `yaml:"avatar"`
	Token  string `yaml:"token"`
}

// starGroup is a group of starred repositories the user made, by
// "owner/name": the app lists a repository in each group it is in.
type starGroup struct {
	ID    string   `yaml:"id"`
	Name  string   `yaml:"name"`
	Repos []string `yaml:"repos"`
}

// settings is settings.yaml, the file the app keeps beside its cache. It is
// YAML so the user can read and edit it by hand.
type settings struct {
	Accounts     []account   `yaml:"accounts"`
	Active       int         `yaml:"active"`
	Appearance   string      `yaml:"appearance"` // system, light or dark
	Page         string      `yaml:"page"`
	Pins         []string    `yaml:"pins"`
	StarGroups   []starGroup `yaml:"star_groups"`
	ActionsRepo  string      `yaml:"actions_repo"`
	PullScope    string      `yaml:"pull_scope"`
	InboxRefresh bool        `yaml:"inbox_auto_refresh"`
	ListWidth    core.Points `yaml:"list_width"`
	// ClosedSections names the sections the user folded away, the
	// navigation's groups and the lists' owner and star groups alike, so
	// the app opens them as they left them.
	ClosedSections []string `yaml:"closed_sections,omitempty"`
	// Language is the language the app shows, a BCP 47 tag such as
	// zh-Hans, or empty to follow the system's.
	Language string `yaml:"language,omitempty"`
}

// store holds the app's settings as one signal: a change replaces them,
// saves the file and tells whatever read them. Its methods belong to the
// graph's goroutine, as the signal's do; liveToken is the one read any
// goroutine may make.
type store struct {
	cx   *core.Scope
	path string
	doc  *core.Signal[settings]
	// signed is whether the settings hold an account, told apart from the
	// settings themselves so that saving a page or a width does not redraw
	// the window from its first screen.
	signed *core.Signal[bool]
	// live is the settings as a plain value, refreshed by the graph's
	// goroutine at every change: the goroutine that asks GitHub reads the
	// token from here, never from the signal.
	live atomic.Value
}

// newStore reads the settings in dir, or starts the app's defaults, and
// keeps them in a signal. A file that cannot be read is reported and
// replaced the next time the app saves.
func newStore(cx *core.Scope, dir string) *store {
	s := &store{cx: cx, path: filepath.Join(dir, "settings.yaml")}
	set := settings{Appearance: "system", Page: pagePulse, PullScope: scopeReview, InboxRefresh: true, ListWidth: 412}
	if dir != "" {
		// A file the user broke reads as no file: the defaults stand, and
		// the next change writes them whole.
		if data, err := os.ReadFile(s.path); err == nil {
			_ = yaml.Unmarshal(data, &set)
		}
	}
	set.normalize()
	s.doc = core.NewSignalFunc(cx, set, func(a, b settings) bool { return false })
	s.signed = core.NewSignal(cx, tokenOf(set) != "")
	s.live.Store(set)
	return s
}

// tokenOf is the token of the account the settings make the active one.
func tokenOf(set settings) string {
	if len(set.Accounts) == 0 || set.Active < 0 || set.Active >= len(set.Accounts) {
		return ""
	}
	return set.Accounts[set.Active].Token
}

// normalize repairs what an edited file may leave out of range.
func (s *settings) normalize() {
	if s.Active < 0 || s.Active >= len(s.Accounts) {
		s.Active = 0
	}
	switch s.Appearance {
	case "light", "dark", "system":
	default:
		s.Appearance = "system"
	}
	switch s.Page {
	case pagePulse, pageInbox, pagePulls, pageIssues, pageActions, pageRepos, pageStars:
	default:
		s.Page = pagePulse
	}
	if s.ListWidth < 300 || s.ListWidth > 640 {
		s.ListWidth = 412
	}
}

// get is the settings as they are, to read.
func (s *store) get() settings { return s.doc.Get() }

// update changes the settings through fn, saves them and notifies.
func (s *store) update(fn func(*settings)) {
	next := s.get()
	fn(&next)
	next.normalize()
	s.live.Store(next)
	signed := tokenOf(next) != ""
	s.doc.Set(next)
	if signed != s.signed.Get() {
		s.signed.Set(signed)
	}
	s.save(next)
}

// save writes the file, replacing it in one step so a crash cannot leave
// half of it.
func (s *store) save(set settings) {
	if s.path == "" {
		return
	}
	data, err := yaml.Marshal(set)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, s.path)
}

// active is the account in use, nil before one is added.
func (s *store) active() *account {
	set := s.get()
	if len(set.Accounts) == 0 || set.Active < 0 || set.Active >= len(set.Accounts) {
		return nil
	}
	a := set.Accounts[set.Active]
	return &a
}

// token is the token requests carry, empty without an account. It reads the
// signal, so it belongs to the graph's goroutine.
func (s *store) token() string {
	return tokenOf(s.get())
}

// liveToken is the token requests carry, read from any goroutine: the
// goroutine that asks GitHub takes it from the plain snapshot the graph's
// goroutine refreshes, and never touches the reactive graph.
func (s *store) liveToken() string {
	if set, ok := s.live.Load().(settings); ok {
		return tokenOf(set)
	}
	return ""
}

// login is the account's login, empty before one is added.
func (s *store) login() string {
	if a := s.active(); a != nil {
		return a.Login
	}
	return ""
}

// addAccount makes a the account in use, replacing one with its login.
func (s *store) addAccount(a account) {
	s.update(func(set *settings) {
		for i, have := range set.Accounts {
			if strings.EqualFold(have.Login, a.Login) {
				set.Accounts[i] = a
				set.Active = i
				set.normalize()
				return
			}
		}
		set.Accounts = append(set.Accounts, a)
		set.Active = len(set.Accounts) - 1
	})
}

// removeAccount drops the account at i and chooses another.
func (s *store) removeAccount(i int) {
	s.update(func(set *settings) {
		if i < 0 || i >= len(set.Accounts) {
			return
		}
		set.Accounts = append(set.Accounts[:i], set.Accounts[i+1:]...)
		if set.Active >= len(set.Accounts) {
			set.Active = len(set.Accounts) - 1
		}
	})
}

// useAccount makes the account at i the one requests carry.
func (s *store) useAccount(i int) {
	s.update(func(set *settings) {
		if i >= 0 && i < len(set.Accounts) {
			set.Active = i
		}
	})
}

// pinned reports whether a repository is pinned to the sidebar.
func (s *store) pinned(fullName string) bool {
	for _, p := range s.get().Pins {
		if strings.EqualFold(p, fullName) {
			return true
		}
	}
	return false
}

// pin adds a repository to the sidebar's pinned list, or takes it out.
func (s *store) pin(fullName string) bool {
	added := false
	s.update(func(set *settings) {
		kept := set.Pins[:0]
		for _, p := range set.Pins {
			if !strings.EqualFold(p, fullName) {
				kept = append(kept, p)
			}
		}
		if len(kept) == len(set.Pins) {
			kept = append(kept, fullName)
			added = true
		}
		set.Pins = kept
	})
	return added
}

// groupsList is the user's star groups.
func (m *store) groups() []starGroup { return m.get().StarGroups }

// addGroup makes a star group named name, empty.
func (m *store) addGroup(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	m.update(func(set *settings) {
		for _, g := range set.StarGroups {
			if strings.EqualFold(g.Name, name) {
				return
			}
		}
		set.StarGroups = append(set.StarGroups, starGroup{ID: newID(name), Name: name})
	})
}

// removeGroup drops the group with id.
func (m *store) removeGroup(id string) {
	m.update(func(set *settings) {
		kept := set.StarGroups[:0]
		for _, g := range set.StarGroups {
			if g.ID != id {
				kept = append(kept, g)
			}
		}
		set.StarGroups = kept
	})
}

// toggleInGroup files a repository under the group with id, or takes it
// out.
func (m *store) toggleInGroup(id, fullName string) {
	m.update(func(set *settings) {
		for i := range set.StarGroups {
			g := &set.StarGroups[i]
			if g.ID != id {
				continue
			}
			out := g.Repos[:0]
			had := false
			for _, r := range g.Repos {
				if strings.EqualFold(r, fullName) {
					had = true
					continue
				}
				out = append(out, r)
			}
			if !had {
				out = append(out, fullName)
			}
			g.Repos = out
		}
	})
}

// groupOf is the first group a repository is filed under, "" for none.
func (m *store) groupOf(fullName string) string {
	for _, g := range m.get().StarGroups {
		for _, r := range g.Repos {
			if strings.EqualFold(r, fullName) {
				return g.ID
			}
		}
	}
	return ""
}

// newID names a group the user made, from its name and the time.
func newID(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "group"
	}
	return id
}
