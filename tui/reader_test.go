package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jntm7/firstbyte/filter"
	"github.com/jntm7/firstbyte/notify"
)

func sampleOptions(opened *[]string, marked *[]string) Options {
	now := time.Now()
	return Options{
		Date: "Mon, Dec 14, 2026",
		Groups: []notify.ArticleGroup{
			{
				Source: "Hacker News",
				Items: []filter.Article{
					{Title: "Go 1.26 Released", Link: "https://go.dev/1.26", Published: now.Add(-1 * time.Hour), Description: "Go release notes.", Source: "Hacker News"},
					{Title: "SQLite Tips", Link: "https://sqlite.org/tips", Published: now.Add(-2 * time.Hour), Description: "Fast queries.", Source: "Hacker News"},
				},
			},
			{
				Source: "Lobsters",
				Items: []filter.Article{
					{Title: "Rust Async Patterns", Link: "https://lobste.rs/rust", Published: now.Add(-3 * time.Hour), Description: "Concurrency guide.", Source: "Lobsters"},
				},
			},
		},
		OpenURL: func(u string) error {
			*opened = append(*opened, u)
			return nil
		},
		OnToggleRead: func(l string, read bool) {
			if read {
				*marked = append(*marked, "+"+l)
			} else {
				*marked = append(*marked, "-"+l)
			}
		},
	}
}

func TestReaderSidebarFocusAndSourceSelection(t *testing.T) {
	var opened, marked []string
	m := newModel(sampleOptions(&opened, &marked))

	if len(m.filtered) != 3 || m.focus != paneArticles {
		t.Fatalf("expected 3 articles focused on articles pane, got len=%d focus=%v", len(m.filtered), m.focus)
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = next.(model)
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.cursor)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(model)
	if m.focus != paneSources {
		t.Fatalf("focus = %v, want paneSources", m.focus)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = next.(model)
	if m.sources[m.activeSource].name != "Hacker News" || len(m.filtered) != 2 || m.cursor != 0 {
		t.Fatalf("unexpected source state: source=%q len=%d cursor=%d", m.sources[m.activeSource].name, len(m.filtered), m.cursor)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.focus != paneArticles {
		t.Fatalf("expected focus to return to paneArticles on enter, got %v", m.focus)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	m = next.(model)
	if m.sources[m.activeSource].name != "Lobsters" || len(m.filtered) != 1 {
		t.Fatalf("unexpected Lobsters state: source=%q len=%d", m.sources[m.activeSource].name, len(m.filtered))
	}
}

func TestReaderSearchOpenAndUnreadCounts(t *testing.T) {
	var opened, marked []string
	m := newModel(sampleOptions(&opened, &marked))

	if got := m.unreadCountFor("Hacker News"); got != 2 {
		t.Fatalf("unread Hacker News = %d, want 2", got)
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = next.(model)
	for _, r := range "sqlite" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)

	if len(m.filtered) != 1 || m.filtered[0].Title != "SQLite Tips" {
		t.Fatalf("expected only SQLite Tips, got %+v", m.filtered)
	}

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	m = next.(model)
	if cmd == nil {
		t.Fatal("expected non-nil open command")
	}
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(model)

	if len(opened) != 1 || opened[0] != "https://sqlite.org/tips" {
		t.Errorf("opened = %v, want [https://sqlite.org/tips]", opened)
	}
	if len(marked) != 1 || marked[0] != "+https://sqlite.org/tips" {
		t.Errorf("marked = %v, want [+https://sqlite.org/tips]", marked)
	}
	if got := m.unreadCountFor("Hacker News"); got != 1 {
		t.Errorf("unread Hacker News after open = %d, want 1", got)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = next.(model)
	if m.read["https://sqlite.org/tips"] {
		t.Errorf("expected article to be marked unread after toggle")
	}
	if got := m.unreadCountFor("Hacker News"); got != 2 {
		t.Errorf("unread Hacker News after unmark = %d, want 2", got)
	}
	if len(marked) != 2 || marked[1] != "-https://sqlite.org/tips" {
		t.Errorf("marked = %v, want second entry -https://sqlite.org/tips", marked)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = next.(model)
	if !m.read["https://sqlite.org/tips"] {
		t.Errorf("expected article to be marked read after second toggle")
	}

	wideView := m.View()
	if !strings.Contains(wideView, "Sources") || !strings.Contains(wideView, "SQLite Tips") || !strings.Contains(wideView, "Marked as read") {
		t.Errorf("unexpected wide view:\n%s", wideView)
	}

	next, _ = m.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
	m = next.(model)
	narrowView := m.View()
	if !strings.Contains(narrowView, "SQLite Tips") {
		t.Errorf("unexpected narrow view:\n%s", narrowView)
	}
}

func TestOpenBrowserRejectsUnsafeSchemes(t *testing.T) {
	badURLs := []string{
		"",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"smb://host/share",
		"http://",
		"/bin/sh",
	}
	for _, u := range badURLs {
		if err := openBrowser(u); err == nil {
			t.Errorf("openBrowser(%q) returned nil, want error", u)
		}
	}
}
