package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheKeepsAnAnswerBetweenRuns(t *testing.T) {
	dir := t.TempDir()

	type item struct {
		Name  string `json:"name"`
		Stars int    `json:"stars"`
	}
	want := []item{{Name: "one", Stars: 3}, {Name: "two"}}

	writeCache(newCache(dir), "repos:octocat:mine", want)

	// A cache made again over the same directory is what the next run has.
	got, at, ok := readCache[[]item](newCache(dir), "repos:octocat:mine")
	if !ok {
		t.Fatal("the answer written was not read back")
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("read %v, want %v", got, want)
	}
	if time.Since(at) > time.Minute {
		t.Fatalf("the answer says it came %v ago", time.Since(at))
	}
}

func TestCacheMissesWhatItNeverKept(t *testing.T) {
	c := newCache(t.TempDir())
	if _, _, ok := readCache[[]string](c, "nothere"); ok {
		t.Fatal("a key never written was read")
	}
}

func TestCacheDropsAnEntryItCannotRead(t *testing.T) {
	c := newCache(t.TempDir())
	writeCache(c, "k", []string{"a"})
	path := c.file("k")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := readCache[[]string](c, "k"); ok {
		t.Fatal("a file that is not an answer was read")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the unreadable file was kept: %v", err)
	}
}

func TestCacheKeepsNothingWithoutADirectory(t *testing.T) {
	c := newCache("")
	writeCache(c, "k", 1)
	if _, _, ok := readCache[int](c, "k"); ok {
		t.Fatal("a cache with no directory read something")
	}
}

func TestSweepCacheDropsOldEntriesOnly(t *testing.T) {
	c := newCache(t.TempDir())
	writeCache(c, "old", 1)
	writeCache(c, "new", 2)

	old := c.file("old")
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}

	sweepCache(c, 24*time.Hour)

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("the entry past its keep was kept")
	}
	if _, _, ok := readCache[int](c, "new"); !ok {
		t.Fatal("the entry within its keep went")
	}
}

func TestCacheNamesEachKeyItsOwnFile(t *testing.T) {
	c := newCache(t.TempDir())
	a, b := c.file("repos:one"), c.file("repos:two")
	if a == b {
		t.Fatal("two keys share a file")
	}
	for _, name := range []string{a, b} {
		if filepath.Dir(name) != c.dir {
			t.Fatalf("%q is not in the cache's directory", name)
		}
	}
}

func TestCacheWritesNothingWhenItsDirectoryCannotBeMade(t *testing.T) {
	// A file where the directory would go is a directory that cannot be
	// made, which is how a read-only or odd file system behaves.
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := newCache(blocked)
	writeCache(c, "k", 1)
	if _, _, ok := readCache[int](c, "k"); ok {
		t.Fatal("an answer was kept where no directory could be made")
	}
	if !c.warned {
		t.Fatal("the failure was not reported")
	}
}
