package main

import (
	"reflect"
	"testing"
)

func TestParseNote(t *testing.T) {
	tests := map[string]struct {
		raw  string
		want Note
	}{
		"with header": {
			"status: needs-review\nverified-at: abc\nmigrated-from: def\n---\nfirst\n---\nsecond\n",
			Note{"needs-review", "abc", "def", "first\n---\nsecond"},
		},
		"without header": {"just text\n", Note{Status: "current", Body: "just text"}},
		"rule in plain text": {
			"text\n---\nmore",
			Note{Status: "current", Body: "text\n---\nmore"},
		},
		"empty body": {"status: current\n---\n", Note{Status: "current"}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := ParseNote(test.raw); got != test.want {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestEntries(t *testing.T) {
	note := Note{Body: "gotcha | confirmed\nContext: a.go\nMind the gap.\n\n\nplain | text"}
	want := []Entry{
		{"gotcha", "confirmed", "a.go", "Mind the gap."},
		{Text: "plain | text"},
	}
	if got := note.Entries(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := (Note{}).Entries(); got != nil {
		t.Errorf("empty note: got %+v, want none", got)
	}
}
