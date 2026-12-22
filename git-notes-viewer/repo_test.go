package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scratch is a temporary git repository.
type scratch struct {
	*testing.T
	Repo
}

func newScratch(t *testing.T) scratch {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "test")
		t.Setenv("GIT_"+role+"_EMAIL", "test@example.com")
	}
	s := scratch{t, Repo{t.TempDir()}}
	s.run("init", "-q")
	return s
}

func (s scratch) run(args ...string) string {
	s.Helper()
	out, err := s.git("", args...)
	if err != nil {
		s.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func (s scratch) write(path, content string) {
	s.Helper()
	full := filepath.Join(s.top, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		s.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		s.Fatal(err)
	}
}

func (s scratch) commit(message string) {
	s.Helper()
	s.run("add", "-A")
	s.run("commit", "-qm", message)
}

func (s scratch) noteFile(path, text string) {
	s.Helper()
	s.run("notes", "--ref=file-notes", "add", "-m", text, s.run("hash-object", "-w", path))
}

func (s scratch) read(staged bool) Notebook {
	s.Helper()
	book, err := s.Read(staged)
	if err != nil {
		s.Fatal(err)
	}
	return book
}

func TestOpenRepo(t *testing.T) {
	s := newScratch(t)
	if _, err := OpenRepo(s.top); err == nil {
		t.Error("opened a repository with no commits")
	}
	s.write("sub/a", "a")
	s.commit("init")
	repo, err := OpenRepo(filepath.Join(s.top, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Base(s.top); repo.Name() != want {
		t.Errorf("opened %q from a subdirectory, want %q", repo.Name(), want)
	}
}

func TestReadEmpty(t *testing.T) {
	s := newScratch(t)
	s.write("a", "a")
	s.commit("init")
	book := s.read(false)
	if book.Architecture != nil || book.Learnings != nil || book.Files != nil {
		t.Errorf("got %+v, want an empty notebook", book)
	}
}

func TestReadRootNotes(t *testing.T) {
	s := newScratch(t)
	s.write("a", "a")
	s.commit("init")
	s.run("notes", "--ref=architecture", "add", "-m", "layers")
	s.run("notes", "--ref=learnings", "add", "-m", "one\n\ntwo")
	s.run("notes", "--ref=origin/architecture", "add", "-m", "staged layers")
	s.write("a", "b")
	s.commit("second")

	book := s.read(false)
	if book.Architecture == nil || book.Architecture.Body != "layers" {
		t.Errorf("architecture: got %+v", book.Architecture)
	}
	if len(book.Learnings) != 2 {
		t.Errorf("learnings: got %+v, want 2", book.Learnings)
	}
	staged := s.read(true)
	if staged.Architecture == nil || staged.Architecture.Body != "staged layers" {
		t.Errorf("staged architecture: got %+v", staged.Architecture)
	}
	if found, err := s.HasStaged(); err != nil || !found {
		t.Errorf("HasStaged: got %v, %v", found, err)
	}
}

func TestReadFileNotes(t *testing.T) {
	s := newScratch(t)
	s.write("committed file", "1")
	s.write("modified", "2")
	s.write("outdated", "3")
	s.write("removed", "4")
	s.write("untracked", "5")
	s.noteFile("committed file", "committed note")
	s.noteFile("modified", "old note")
	s.noteFile("outdated", "outdated note")
	s.noteFile("removed", "removed note")
	s.noteFile("untracked", "lost note")
	os.Remove(filepath.Join(s.top, "untracked"))
	s.commit("init")

	s.write("modified", "2, changed")
	s.write("outdated", "3, changed")
	s.noteFile("modified", "status: needs-review\n---\nnew note")
	os.Remove(filepath.Join(s.top, "removed"))
	s.run("add", "outdated", "removed")
	s.run("commit", "-qm", "second")

	want := []struct {
		path, status string
		inTree       bool
		current      string
		older        []string
	}{
		{"committed file", "current", true, "committed note", nil},
		{"modified", "needs-review", true, "new note", []string{"old note"}},
		{"outdated", "stale", true, "", []string{"outdated note"}},
		{"removed", "stale", false, "", []string{"removed note"}},
		{"", "stale", false, "", []string{"lost note"}},
	}
	files := s.read(false).Files
	if len(files) != len(want) {
		t.Fatalf("got %d files, want %d: %+v", len(files), len(want), files)
	}
	for i, w := range want {
		f := files[i]
		if f.Path != w.path || f.Status() != w.status || f.InTree != w.inTree {
			t.Errorf("file %d: got %q %s inTree=%v, want %+v", i, f.Path, f.Status(), f.InTree, w)
		}
		if f.Current != nil && f.Current.Body != w.current {
			t.Errorf("%s: got current note %q, want %q", w.path, f.Current.Body, w.current)
		}
		if len(f.Older) != len(w.older) {
			t.Errorf("%s: got older notes %+v, want %q", w.path, f.Older, w.older)
			continue
		}
		for j, body := range w.older {
			if got := f.Older[j]; got.Body != body || got.Status != "stale" {
				t.Errorf("%s: got older note %+v, want stale %q", w.path, got, body)
			}
		}
	}
}

func TestOlderNotesAreNotRepeated(t *testing.T) {
	s := newScratch(t)
	for _, content := range []string{"1", "2", "3"} {
		s.write("a", content)
		s.noteFile("a", "same text")
		s.commit(content)
	}
	s.write("a", "never committed")
	s.noteFile("a", "same text")
	s.write("a", "3")
	files := s.read(false).Files
	if len(files) != 1 || files[0].Current == nil || files[0].Older != nil {
		t.Errorf("got %+v, want one file with only a current note", files)
	}
}
