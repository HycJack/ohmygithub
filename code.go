package main

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// The tab a repository's detail can show: its code, and its README.
const (
	repoTabCode   = "code"
	repoTabReadme = "readme"
)

// codeKey names what the code tab shows: a repository, the version read and
// a directory.
type codeKey struct {
	Repo string
	Path string
	Ref  string
}

// fileKey names the file the code tab reads.
type fileKey struct {
	Repo string
	Path string
	Ref  string
}

// The versions a repository's code tab can read.
const (
	refDefault = "" // the default branch, as the repository page opens
	refLatest  = "@latest" // the newest commit of whatever is published
)

// openDir opens a folder of the repository: its path, relative to the
// root, and the version to read it in.
func (s *session) openDir(repo, dir, ref string) {
	s.codePath.Set(dir)
	s.codeRef.Set(ref)
	s.openFile.Set("")
}

// openFileIn opens a file of the repository, showing the folder it lives in
// behind it.
func (s *session) openFileIn(repo, file, ref string) {
	s.codeRef.Set(ref)
	s.codePath.Set(path.Dir(file))
	if s.codePath.Get() == "." {
		s.codePath.Set("")
	}
	s.openFile.Set(file)
}

// upDir is the folder above the one the code tab shows, "" at the root.
func upDir(dir string) string {
	parent := path.Dir(dir)
	if parent == "." || parent == "/" {
		return ""
	}
	return parent
}

// crumb is one step of a folder's path, from the repository's root.
type crumb struct {
	Name string
	Path string
}

// crumbs breaks a folder's path into the names its breadcrumb shows.
func crumbs(dir string) []crumb {
	if dir == "" {
		return nil
	}
	var out []crumb
	at := ""
	for _, part := range strings.Split(strings.Trim(dir, "/"), "/") {
		if part == "" {
			continue
		}
		if at == "" {
			at = part
		} else {
			at += "/" + part
		}
		out = append(out, crumb{Name: part, Path: at})
	}
	return out
}

// sortEntries orders a listing as GitHub's own does: folders first, each
// group by name, so a listing never moves around an unrelated file.
func sortEntries(list []fileEntry) []fileEntry {
	out := append([]fileEntry(nil), list...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Type == "dir") != (b.Type == "dir") {
			return a.Type == "dir"
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}

// The languages a README can be shown in, as the repository page's tabs
// name them. A README GitHub shows as prose is a plain one when a language
// tab has not been chosen.
const (
	readmeZh = "zh"
	readmeEn = "en"
)

// treeKey names a folder of the file tree: the repository, the version it
// is read at, and the folder's path.
type treeKey struct {
	Repo string
	Ref  string
	Path string
}

// treeState is the file list's state: which folders the user opened, what
// each of them holds once GitHub answered, and which are on their way. Its
// methods belong to the graph's goroutine, as the signal that holds it.
type treeState struct {
	open  map[treeKey]bool
	lists map[treeKey][]fileEntry
	busy  map[treeKey]bool
}

// newTreeState is the file list with every folder folded and nothing read.
func newTreeState() treeState {
	return treeState{
		open:  map[treeKey]bool{},
		lists: map[treeKey][]fileEntry{},
		busy:  map[treeKey]bool{},
	}
}

// treeOpen says whether the tree holds the folder open, and what it holds:
// ok is false while its contents are still on their way.
func (st treeState) treeOpen(key treeKey) ([]fileEntry, bool, bool) {
	if !st.open[key] {
		return nil, false, false
	}
	list, ok := st.lists[key]
	if !ok {
		return nil, true, false
	}
	return list, true, true
}

// treeToggle opens a folder of the file list where it stands, or folds it
// back. Opening asks GitHub for the folder's contents the first time, and
// keeps them for the rest of the session. What an earlier run kept for the
// folder opens it at once, and when GitHub will not answer, what it kept at
// any time still opens it: a flaky connection folds the row back with a
// note, it never hangs a folder open on its way.
func (s *session) treeToggle(cx *core.Scope, r repo, f fileEntry) {
	key := treeKey{Repo: r.FullName, Ref: s.codeRef.Get(), Path: f.Path}
	st := s.tree.Get()
	if st.open[key] {
		delete(st.open, key)
		s.tree.Set(st)
		return
	}
	st.open[key] = true
	if _, ok := st.lists[key]; ok || st.busy[key] {
		s.tree.Set(st)
		return
	}
	st.busy[key] = true
	s.tree.Set(st)
	ref := s.codeRef.Get()
	var list []fileEntry
	s.async(cx, func(ctx context.Context) error {
		var err error
		list, err = treeList(ctx, s.cl, s.cache, r.FullName, f.Path, ref)
		return err
	}, func(err error) {
		st := s.tree.Get()
		delete(st.busy, key)
		if err != nil {
			delete(st.open, key)
			s.tree.Set(st)
			s.fail(tr(cx).TreeFailed(), err)
			return
		}
		st.lists[key] = list
		s.tree.Set(st)
	})
}

// treeList reads a folder's listing the way the file list opens one: what
// an earlier run kept for the folder, fresh enough to trust, opens it
// without a round trip; otherwise GitHub is asked, and when GitHub will not
// answer, what an earlier run kept at any time still opens the folder. The
// answer is kept under the name the breadcrumb's listing uses, so the two
// ways of opening a folder warm each other.
func treeList(ctx context.Context, cl *Client, c *cache, fullName, path, ref string) ([]fileEntry, error) {
	key := treeCacheKey(fullName, path, ref)
	if c != nil {
		if kept, at, ok := readCache[[]fileEntry](c, key); ok && time.Since(at) < c.stale {
			return kept, nil
		}
	}
	list, err := cl.Contents(ctx, fullName, path, ref)
	if err != nil {
		if c != nil {
			if kept, _, ok := readCache[[]fileEntry](c, key); ok {
				return kept, nil
			}
		}
		return nil, err
	}
	if c != nil {
		writeCache(c, key, list)
	}
	return list, nil
}

// treeCacheKey is the name the cache keeps a folder's listing under.
func treeCacheKey(fullName, path, ref string) string {
	return fmt.Sprintf("tree:%s:%s@%s", fullName, path, ref)
}

// chooseReadme picks the README the repository page shows, and says which
// one it is: a Chinese README wins over the English one, as this app is
// read in Chinese, and any README beats none.
func chooseReadme(list []fileEntry, preferred string) (fileEntry, bool) {
	var chinese, plain, other fileEntry
	var hasChinese, hasPlain, hasOther bool
	for _, f := range list {
		if !readmeFile(f) {
			continue
		}
		switch languageOf(f.Name) {
		case "zh":
			if !hasChinese || f.Name < chinese.Name {
				chinese, hasChinese = f, true
			}
		case "en":
			if !hasOther || f.Name < other.Name {
				other, hasOther = f, true
			}
		case "plain", "":
			if !hasPlain || f.Name < plain.Name {
				plain, hasPlain = f, true
			}
		}
	}
	switch preferred {
	case readmeEn:
		if hasPlain {
			return plain, true
		}
		if hasOther {
			return other, true
		}
	case readmeZh:
		if hasChinese {
			return chinese, true
		}
	}
	if hasChinese {
		return chinese, true
	}
	if hasPlain {
		return plain, true
	}
	return other, hasOther
}

// readmeReadable says whether a README is one the view can show as prose:
// a Markdown or plain-text one, in UTF-8.
func readmeReadable(f fileEntry) bool {
	name := strings.ToLower(f.Name)
	return strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".markdown") ||
		strings.HasSuffix(name, ".mdown") || strings.HasSuffix(name, ".mkd") ||
		strings.HasSuffix(name, ".txt") || name == "readme"
}
