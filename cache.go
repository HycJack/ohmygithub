package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// cacheHome is the directory the app keeps its answers in: its data
// directory, which the settings are already written to, and the cache
// directory where that one cannot be written. "" when neither takes a file,
// and then the app asks GitHub for everything, as it did before the cache.
func cacheHome(cx *core.Scope) string {
	dirs := []string{cx.DataDir(), cx.CacheDir()}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		probe := filepath.Join(dir, "cache")
		if err := os.MkdirAll(probe, 0o755); err != nil {
			continue
		}
		f, err := os.CreateTemp(probe, "probe")
		if err != nil {
			continue
		}
		_ = f.Close()
		_ = os.Remove(f.Name())
		return dir
	}
	return ""
}

// cache is the app's answers from GitHub, kept on disk between runs: a page
// opens on what GitHub said last time and asks again behind it, so the window
// shows its lists at once rather than after a round trip.
//
// One file per key, JSON inside, the key's hash as the file's name, since a
// key is a request's path and a file system takes no such name whole. Every
// entry records when GitHub gave it, so a reader can say how old what it
// shows is.
type cache struct {
	dir   string
	stale time.Duration
	// warned says whether a run has already reported the directory it
	// cannot write, so a failing disk is not reported for every answer.
	warned bool
}

// cacheKeep is how long an answer stays on disk without being read: long
// enough that the pages met again are still there, short enough that what the
// app stopped asking for goes.
const cacheKeep = 30 * 24 * time.Hour

// cacheEntry is what a key's file holds: the answer as GitHub gave it, and
// when it did.
type cacheEntry[T any] struct {
	Value T         `json:"value"`
	At    time.Time `json:"at"`
}

// newCache keeps its files under dir; an empty dir caches nothing.
func newCache(dir string) *cache {
	if dir != "" {
		dir = filepath.Join(dir, "cache")
	}
	return &cache{dir: dir, stale: 10 * time.Minute}
}

// file is where a key's answer is kept.
func (c *cache) file(key string) string {
	sum := sha1.Sum([]byte(key))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+".json")
}

// readCache answers what was kept for key, and when: ok is false with no
// entry, or one this build cannot read, which is dropped.
func readCache[T any](c *cache, key string) (T, time.Time, bool) {
	var zero T
	if c == nil || c.dir == "" {
		return zero, time.Time{}, false
	}
	data, err := os.ReadFile(c.file(key))
	if err != nil {
		return zero, time.Time{}, false
	}
	var entry cacheEntry[T]
	if err := json.Unmarshal(data, &entry); err != nil {
		// A file this build cannot read is one another build wrote: it
		// would fail every time, so it goes.
		_ = os.Remove(c.file(key))
		return zero, time.Time{}, false
	}
	return entry.Value, entry.At, true
}

// writeCache keeps value as key's answer, replacing what was there.
func writeCache[T any](c *cache, key string, value T) {
	if c == nil || c.dir == "" {
		return
	}
	data, err := json.Marshal(cacheEntry[T]{Value: value, At: time.Now()})
	if err != nil {
		return
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		c.warn("its directory could not be made", err)
		return
	}
	path := c.file(key)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		c.warn("an answer could not be written", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		c.warn("an answer could not be renamed into place", err)
	}
}

// warn says once a run that the cache keeps nothing, so a run on a disk it
// cannot write still works, only slower.
func (c *cache) warn(what string, err error) {
	if c.warned {
		return
	}
	c.warned = true
	log.Printf("ohmygithub: the cache keeps nothing, so every page asks GitHub again: %s: %v", what, err)
}

// sweepCache drops entries older than keep, so a cache the app no longer
// reads does not grow without end. It runs once a run, off the graph.
func sweepCache(c *cache, keep time.Duration) {
	if c == nil || c.dir == "" {
		return
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-keep)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(c.dir, e.Name()))
	}
}
