package main

import "sort"

// Notebook is every note in a repository, arranged for reading.
type Notebook struct {
	Architecture *Note
	Learnings    []Entry
	Files        []File
}

// File is a path and its notes. Path is empty for notes whose file can't be
// found in the working tree or in history.
type File struct {
	Path    string
	InTree  bool
	Current *Note
	Older   []Note
}

// Status is the status of the current version's note, or stale if only older
// versions have one.
func (f File) Status() string {
	if f.Current == nil {
		return statusStale
	}
	return f.Current.Status
}

// version is one content of a file.
type version struct {
	blob, path string
}

// groupByFile assigns each noted blob to its path. Both lists run from newest
// to oldest; live holds the versions that are checked out or staged.
func groupByFile(notes map[string]Note, live, history []version) []File {
	files := map[string]*File{}
	fileAt := func(path string) *File {
		if files[path] == nil {
			files[path] = &File{Path: path}
		}
		return files[path]
	}

	placed := map[string]bool{}
	inTree := map[string]bool{}
	for _, v := range live {
		isNewest := !inTree[v.path]
		inTree[v.path] = true
		note, noted := notes[v.blob]
		if !noted {
			continue
		}
		placed[v.blob] = true
		if isNewest {
			fileAt(v.path).Current = &note
		} else {
			fileAt(v.path).addOlder(note)
		}
	}
	for _, v := range history {
		if note, noted := notes[v.blob]; noted && !placed[v.blob] {
			placed[v.blob] = true
			fileAt(v.path).addOlder(note)
		}
	}
	// Edits that were never committed leave copies of their file's note on
	// blobs with no path. Only text that has no file is worth showing there.
	shown := map[string]bool{}
	for blob := range placed {
		shown[notes[blob].Body] = true
	}
	for _, blob := range sortedKeys(notes) {
		if !placed[blob] && !shown[notes[blob].Body] {
			fileAt("").addOlder(notes[blob])
		}
	}

	return sortedFiles(files, inTree)
}

// addOlder records a note from an earlier version, unless its text is already
// shown: migrating a note copies the same text to every version. The recorded
// status described that version, so the note is now stale.
func (f *File) addOlder(note Note) {
	note.Status = statusStale
	if f.Current != nil && f.Current.Body == note.Body {
		return
	}
	for _, older := range f.Older {
		if older.Body == note.Body {
			return
		}
	}
	f.Older = append(f.Older, note)
}

// sortedFiles orders files by path, with the unknown path last.
func sortedFiles(files map[string]*File, inTree map[string]bool) []File {
	sorted := make([]File, 0, len(files))
	for path, file := range files {
		file.InTree = inTree[path]
		sorted = append(sorted, *file)
	}
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i].Path, sorted[j].Path
		return b == "" || (a != "" && a < b)
	})
	return sorted
}

func sortedKeys(notes map[string]Note) []string {
	keys := make([]string, 0, len(notes))
	for key := range notes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
