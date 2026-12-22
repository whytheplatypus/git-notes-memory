package main

import (
	"regexp"
	"strings"
)

// Note is one git-notes-memory note: an optional header and a free-text body.
type Note struct {
	Status       string
	VerifiedAt   string
	MigratedFrom string
	Body         string
}

// Entry is a note body, or one learning from it, split into its labels and text.
type Entry struct {
	Category   string
	Confidence string
	Context    string
	Text       string
}

const (
	statusCurrent     = "current"
	statusNeedsReview = "needs-review"
	statusStale       = "stale"
)

var (
	labelLine  = regexp.MustCompile(`^([a-z-]+) \| (confirmed|suspected)$`)
	blankLines = regexp.MustCompile(`\n[ \t]*\n\s*`)
)

// ParseNote reads a raw note. A note without a header is current.
func ParseNote(raw string) Note {
	raw = strings.TrimSpace(raw)
	header, body, found := strings.Cut(raw+"\n", "\n---\n")
	if !found || !strings.HasPrefix(header, "status:") {
		return Note{Status: statusCurrent, Body: raw}
	}
	note := Note{Body: strings.TrimSpace(body)}
	for _, line := range strings.Split(header, "\n") {
		name, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch name {
		case "status":
			note.Status = value
		case "verified-at":
			note.VerifiedAt = value
		case "migrated-from":
			note.MigratedFrom = value
		}
	}
	return note
}

// Entry reads the whole body as a single entry.
func (n Note) Entry() Entry {
	return parseEntry(n.Body)
}

// Entries reads the body as entries separated by blank lines.
func (n Note) Entries() []Entry {
	var entries []Entry
	for _, text := range blankLines.Split(n.Body, -1) {
		if text != "" {
			entries = append(entries, parseEntry(text))
		}
	}
	return entries
}

func parseEntry(text string) Entry {
	entry := Entry{Text: text}
	first, rest, _ := strings.Cut(entry.Text, "\n")
	if labels := labelLine.FindStringSubmatch(first); labels != nil {
		entry.Category, entry.Confidence, entry.Text = labels[1], labels[2], rest
	}
	first, rest, _ = strings.Cut(entry.Text, "\n")
	if context, found := strings.CutPrefix(first, "Context:"); found {
		entry.Context, entry.Text = strings.TrimSpace(context), rest
	}
	return entry
}
