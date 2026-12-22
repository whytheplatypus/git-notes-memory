package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	architectureRef = "architecture"
	learningsRef    = "learnings"
	fileNotesRef    = "file-notes"

	// stagedPrefix is where the plugin keeps origin's notes until they are merged.
	stagedPrefix = "origin/"
)

// Repo reads notes from a git work tree. It never writes to it.
type Repo struct {
	top string
}

// OpenRepo finds the work tree that contains dir.
func OpenRepo(dir string) (Repo, error) {
	top, err := Repo{dir}.git("", "rev-parse", "--show-toplevel")
	if err != nil {
		return Repo{}, err
	}
	repo := Repo{strings.TrimSuffix(top, "\n")}
	if _, err := repo.git("", "rev-parse", "-q", "--verify", "HEAD"); err != nil {
		return Repo{}, errors.New("the repository has no commits yet")
	}
	return repo, nil
}

// Name is the name of the work tree's directory.
func (r Repo) Name() string {
	return filepath.Base(r.top)
}

// HasStaged reports whether any notes fetched from origin are staged.
func (r Repo) HasStaged() (bool, error) {
	refs, err := r.git("", "for-each-ref", "--count=1", "refs/notes/"+stagedPrefix)
	return refs != "", err
}

// Read collects the local notes, or the ones staged from origin.
func (r Repo) Read(staged bool) (Notebook, error) {
	prefix := ""
	if staged {
		prefix = stagedPrefix
	}
	root, err := r.rootCommit()
	if err != nil {
		return Notebook{}, err
	}
	architecture, err := r.notes(prefix + architectureRef)
	if err != nil {
		return Notebook{}, err
	}
	learnings, err := r.notes(prefix + learningsRef)
	if err != nil {
		return Notebook{}, err
	}
	files, err := r.files(prefix + fileNotesRef)
	if err != nil {
		return Notebook{}, err
	}

	book := Notebook{Learnings: learnings[root].Entries(), Files: files}
	if note, found := architecture[root]; found {
		book.Architecture = &note
	}
	return book, nil
}

// rootCommit is the oldest root by commit date, as in the plugin's lib.sh.
func (r Repo) rootCommit() (string, error) {
	out, err := r.git("", "log", "--max-parents=0", "--format=%ct %H", "HEAD")
	if err != nil {
		return "", err
	}
	root, oldest := "", int64(0)
	for _, line := range lines(out) {
		date, commit, _ := strings.Cut(line, " ")
		seconds, err := strconv.ParseInt(date, 10, 64)
		if err != nil {
			return "", fmt.Errorf("commit date of %s: %w", commit, err)
		}
		if root == "" || seconds < oldest {
			root, oldest = commit, seconds
		}
	}
	return root, nil
}

func (r Repo) files(ref string) ([]File, error) {
	notes, err := r.notes(ref)
	if err != nil || len(notes) == 0 {
		return nil, err
	}
	modified, err := r.modifiedFiles()
	if err != nil {
		return nil, err
	}
	index, err := r.indexFiles()
	if err != nil {
		return nil, err
	}
	history, err := r.history()
	if err != nil {
		return nil, err
	}
	return groupByFile(notes, append(modified, index...), history), nil
}

// notes maps each annotated object to its note.
func (r Repo) notes(ref string) (map[string]Note, error) {
	list, err := r.git("", "notes", "--ref="+ref, "list")
	if err != nil {
		return nil, err
	}
	var request strings.Builder
	var objects []string
	for _, line := range lines(list) {
		blob, object, _ := strings.Cut(line, " ")
		objects = append(objects, object)
		fmt.Fprintln(&request, blob)
	}
	if len(objects) == 0 {
		return nil, nil
	}
	contents, err := r.git(request.String(), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}

	notes := make(map[string]Note, len(objects))
	for _, object := range objects {
		var raw string
		if raw, contents, err = nextObject(contents); err != nil {
			return nil, fmt.Errorf("note on %s: %w", object, err)
		}
		notes[object] = ParseNote(raw)
	}
	return notes, nil
}

// nextObject splits the first object off `git cat-file --batch` output, where
// each one is "<sha> <type> <size>\n<content>\n".
func nextObject(batch string) (content, rest string, err error) {
	header, rest, _ := strings.Cut(batch, "\n")
	fields := strings.Fields(header)
	if len(fields) != 3 {
		return "", "", fmt.Errorf("unexpected cat-file header %q", header)
	}
	size, err := strconv.Atoi(fields[2])
	if err != nil || size >= len(rest) {
		return "", "", fmt.Errorf("unexpected cat-file header %q", header)
	}
	return rest[:size], rest[size+1:], nil
}

// modifiedFiles lists the working-tree content of files that differ from the index.
func (r Repo) modifiedFiles() ([]version, error) {
	out, err := r.git("", "ls-files", "-z", "--modified")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, path := range strings.Split(out, "\x00") {
		info, err := os.Lstat(filepath.Join(r.top, path))
		if err == nil && info.Mode().IsRegular() {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	hashes, err := r.git(strings.Join(paths, "\n")+"\n", "hash-object", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	var versions []version
	for i, blob := range lines(hashes) {
		versions = append(versions, version{blob, paths[i]})
	}
	return versions, nil
}

// indexFiles lists the staged content of every tracked file.
func (r Repo) indexFiles() ([]version, error) {
	out, err := r.git("", "ls-files", "-z", "--stage")
	if err != nil {
		return nil, err
	}
	var versions []version
	for _, entry := range strings.Split(out, "\x00") {
		// Each entry is "<mode> <blob> <stage>\t<path>".
		info, path, found := strings.Cut(entry, "\t")
		if found {
			versions = append(versions, version{strings.Fields(info)[1], path})
		}
	}
	return versions, nil
}

// history lists every file version in the commits, newest first.
func (r Repo) history() ([]version, error) {
	out, err := r.git("", "rev-list", "--objects", "HEAD", "--branches", "--tags", "--remotes")
	if err != nil {
		return nil, err
	}
	var versions []version
	for _, line := range lines(out) {
		if object, path, _ := strings.Cut(line, " "); path != "" {
			versions = append(versions, version{object, path})
		}
	}
	return versions, nil
}

func (r Repo) git(stdin string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.top
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func lines(out string) []string {
	if out == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}
