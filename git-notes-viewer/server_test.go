package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeNotes struct {
	local, staged Notebook
	err           error
}

func (f fakeNotes) Name() string             { return "demo" }
func (f fakeNotes) HasStaged() (bool, error) { return true, nil }
func (f fakeNotes) Read(staged bool) (Notebook, error) {
	if staged {
		return f.staged, f.err
	}
	return f.local, f.err
}

func request(notes NoteReader, method, target string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	NewHandler(notes).ServeHTTP(response, httptest.NewRequest(method, target, nil))
	return response
}

func TestPage(t *testing.T) {
	notes := fakeNotes{
		local: Notebook{
			Architecture: &Note{Status: "current", Body: "<script>alert(1)</script>"},
			Files:        []File{{Path: "a b.go", InTree: true, Current: &Note{Body: "local note"}}},
		},
		staged: Notebook{Learnings: []Entry{{Text: "origin learning"}}},
	}
	local := request(notes, "GET", "/").Body.String()
	for _, want := range []string{"demo", "a b.go", "local note", "&lt;script&gt;alert(1)"} {
		if !strings.Contains(local, want) {
			t.Errorf("local page is missing %q", want)
		}
	}
	if strings.Contains(local, "<script>alert(1)") {
		t.Error("note text was not escaped")
	}
	if staged := request(notes, "GET", "/?source=origin").Body.String(); !strings.Contains(staged, "origin learning") {
		t.Error("origin page is missing its learning")
	}
}

func TestStatusCodes(t *testing.T) {
	tests := []struct {
		notes          fakeNotes
		method, target string
		want           int
	}{
		{fakeNotes{}, "GET", "/", http.StatusOK},
		{fakeNotes{}, "GET", "/static/style.css", http.StatusOK},
		{fakeNotes{}, "GET", "/static/app.js", http.StatusOK},
		{fakeNotes{}, "GET", "/missing", http.StatusNotFound},
		{fakeNotes{}, "POST", "/", http.StatusMethodNotAllowed},
		{fakeNotes{err: errors.New("broken")}, "GET", "/", http.StatusInternalServerError},
	}
	for _, test := range tests {
		if got := request(test.notes, test.method, test.target).Code; got != test.want {
			t.Errorf("%s %s: got %d, want %d", test.method, test.target, got, test.want)
		}
	}
}

func TestProse(t *testing.T) {
	tests := map[string]string{
		"run `a < b` now":  "run <code>a &lt; b</code> now",
		"a stray ` & more": "a stray ` &amp; more",
		"```\nblock\n```":  "<code>\nblock\n</code>",
	}
	for text, want := range tests {
		if got := string(prose(text)); got != want {
			t.Errorf("prose(%q) = %q, want %q", text, got, want)
		}
	}
}
