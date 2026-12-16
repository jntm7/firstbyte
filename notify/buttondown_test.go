package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jntm7/firstbyte/filter"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSendButtondown(t *testing.T) {
	sample := DigestData{
		Date: "Mon, Dec 14, 2026",
		Articles: []ArticleGroup{
			{
				Source: "Hacker News",
				Items: []filter.Article{
					{Title: "Go 1.26", Link: "https://go.dev/1.26", Published: time.Now()},
				},
			},
		},
	}

	t.Run("sends expected headers and payload", func(t *testing.T) {
		var gotAuth, gotLiveHeader string
		var gotPayload buttondownEmailRequest

		client := &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				gotAuth = r.Header.Get("Authorization")
				gotLiveHeader = r.Header.Get("X-Buttondown-Live-Dangerously")
				if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				return &http.Response{
					StatusCode: http.StatusCreated,
					Body:       io.NopCloser(strings.NewReader(`{"id":"123"}`)),
				}, nil
			}),
		}

		if err := sendButtondownWithClient(client, "https://api.buttondown.com/v1/emails", "secret-key", sample, "", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotAuth != "Token secret-key" {
			t.Errorf("Authorization = %q, want %q", gotAuth, "Token secret-key")
		}
		if gotLiveHeader != "true" {
			t.Errorf("X-Buttondown-Live-Dangerously = %q, want %q", gotLiveHeader, "true")
		}
		if gotPayload.Status != "about_to_send" {
			t.Errorf("Status = %q, want about_to_send", gotPayload.Status)
		}
		if !strings.HasPrefix(gotPayload.Body, "<!-- buttondown-editor-mode: fancy -->\n") {
			t.Errorf("body missing fancy editor mode header")
		}
		if !strings.Contains(gotPayload.Body, "Go 1.26") {
			t.Errorf("body missing article title")
		}
	})

	t.Run("honors explicit draft status", func(t *testing.T) {
		var gotStatus, gotLiveHeader string
		client := &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				var p buttondownEmailRequest
				_ = json.NewDecoder(r.Body).Decode(&p)
				gotStatus = p.Status
				gotLiveHeader = r.Header.Get("X-Buttondown-Live-Dangerously")
				return &http.Response{
					StatusCode: http.StatusCreated,
					Body:       io.NopCloser(strings.NewReader(`{}`)),
				}, nil
			}),
		}

		if err := sendButtondownWithClient(client, "https://api.buttondown.com/v1/emails", "secret-key", sample, "", "draft"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotStatus != "draft" {
			t.Errorf("Status = %q, want draft", gotStatus)
		}
		if gotLiveHeader != "" {
			t.Errorf("X-Buttondown-Live-Dangerously = %q for draft, want empty", gotLiveHeader)
		}
	})

	t.Run("returns error on non-2xx status", func(t *testing.T) {
		client := &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusUnauthorized,
					Body:       io.NopCloser(strings.NewReader(`{"detail":"Invalid token"}`)),
				}, nil
			}),
		}

		err := sendButtondownWithClient(client, "https://api.buttondown.com/v1/emails", "bad", sample, "", "")
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Errorf("expected 401 error, got %v", err)
		}
	})
}
