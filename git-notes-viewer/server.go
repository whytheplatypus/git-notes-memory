package main

import (
	"bytes"
	"embed"
	"html/template"
	"log"
	"net/http"
	"strings"
)

//go:embed templates static
var assets embed.FS

var page = template.Must(template.New("index.html").
	Funcs(template.FuncMap{"short": short, "prose": prose}).
	ParseFS(assets, "templates/index.html"))

// NoteReader supplies the notes to show.
type NoteReader interface {
	Name() string
	HasStaged() (bool, error)
	Read(staged bool) (Notebook, error)
}

// view is the data behind the page.
type view struct {
	Name      string
	HasStaged bool
	Staged    bool
	Notebook
}

// NewHandler serves the page and its assets. Notes are read on every request,
// so a reload shows the latest.
func NewHandler(notes NoteReader) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(assets))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		body, err := render(notes, r.FormValue("source") == "origin")
		if err != nil {
			log.Print(err)
			http.Error(w, "Could not read the notes: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		w.Write(body)
	})
	return mux
}

func render(notes NoteReader, staged bool) ([]byte, error) {
	hasStaged, err := notes.HasStaged()
	if err != nil {
		return nil, err
	}
	book, err := notes.Read(staged)
	if err != nil {
		return nil, err
	}
	var body bytes.Buffer
	err = page.Execute(&body, view{notes.Name(), hasStaged, staged, book})
	return body.Bytes(), err
}

// short abbreviates an object name.
func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// prose escapes text and marks up its `code` spans.
func prose(text string) template.HTML {
	var out strings.Builder
	for {
		before, rest, opened := strings.Cut(text, "`")
		code, after, closed := strings.Cut(rest, "`")
		if !opened || !closed {
			out.WriteString(template.HTMLEscapeString(text))
			return template.HTML(out.String())
		}
		out.WriteString(template.HTMLEscapeString(before))
		if code != "" {
			out.WriteString("<code>" + template.HTMLEscapeString(code) + "</code>")
		}
		text = after
	}
}
