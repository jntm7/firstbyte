package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jntm7/firstbyte/filter"
	"github.com/jntm7/firstbyte/notify"
)

func TestParseFormat(t *testing.T) {
	tests := []struct {
		input   string
		want    Format
		wantErr bool
	}{
		{"", FormatText, false},
		{"text", FormatText, false},
		{"TEXT", FormatText, false},
		{"json", FormatJSON, false},
		{"md", FormatMarkdown, false},
		{"markdown", FormatMarkdown, false},
		{"xml", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseFormat(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseFormat(%q) err=%v, wantErr=%v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseFormat(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		ts   time.Time
		want string
	}{
		{"zero", time.Time{}, "unknown"},
		{"future", now.Add(5 * time.Minute), "just now"},
		{"seconds", now.Add(-30 * time.Second), "just now"},
		{"minutes", now.Add(-15 * time.Minute), "15m ago"},
		{"hours", now.Add(-3 * time.Hour), "3h ago"},
		{"days", now.Add(-48 * time.Hour), "2d ago"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RelativeTime(tt.ts, now); got != tt.want {
				t.Errorf("RelativeTime() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderFormats(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	sample := notify.DigestData{
		Date: "Mon, Dec 14, 2026",
		Articles: []notify.ArticleGroup{
			{
				Source: "Hacker News",
				Items: []filter.Article{
					{
						Title:       "Go 1.26 Released",
						Link:        "https://go.dev/blog/go1.26",
						Published:   now.Add(-2 * time.Hour),
						Description: "Highlights from the latest Go release.",
						Source:      "Hacker News",
					},
				},
			},
		},
	}

	t.Run("plain text has no ANSI escapes", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(&buf, sample, Options{Format: FormatText, Color: false, Now: now}); err != nil {
			t.Fatalf("Render text error: %v", err)
		}
		out := buf.String()
		if strings.Contains(out, "\x1b[") {
			t.Errorf("expected no ANSI codes in plain mode, got %q", out)
		}
		for _, want := range []string{"FirstByte — Mon, Dec 14, 2026", "(1 articles)", "Hacker News", "Go 1.26 Released", "(2h ago)", "https://go.dev/blog/go1.26"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in output:\n%s", want, out)
			}
		}
	})

	t.Run("colored text includes ANSI escapes", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(&buf, sample, Options{Format: FormatText, Color: true, Now: now}); err != nil {
			t.Fatalf("Render color text error: %v", err)
		}
		if !strings.Contains(buf.String(), "\x1b[") {
			t.Errorf("expected ANSI codes in color mode")
		}
	})

	t.Run("markdown", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(&buf, sample, Options{Format: FormatMarkdown, Now: now}); err != nil {
			t.Fatalf("Render markdown error: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "## Hacker News") || !strings.Contains(out, "[Go 1.26 Released](https://go.dev/blog/go1.26)") {
			t.Errorf("unexpected markdown:\n%s", out)
		}
	})

	t.Run("json", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(&buf, sample, Options{Format: FormatJSON, Now: now}); err != nil {
			t.Fatalf("Render json error: %v", err)
		}
		var parsed jsonDigest
		if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
		}
		if parsed.Total != 1 || len(parsed.Groups) != 1 || parsed.Groups[0].Items[0].Title != "Go 1.26 Released" {
			t.Errorf("unexpected parsed json: %+v", parsed)
		}
	})

	t.Run("empty digest", func(t *testing.T) {
		var buf bytes.Buffer
		empty := notify.DigestData{Date: "Mon, Dec 14, 2026"}
		if err := Render(&buf, empty, Options{Format: FormatText, Color: false, Now: now}); err != nil {
			t.Fatalf("Render empty error: %v", err)
		}
		if !strings.Contains(buf.String(), "No new articles.") {
			t.Errorf("expected empty message, got:\n%s", buf.String())
		}
	})
}
