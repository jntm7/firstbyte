package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const buttondownEmailsURL = "https://api.buttondown.com/v1/emails"

type buttondownEmailRequest struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Status  string `json:"status"`
}

// SendButtondown renders the HTML digest and publishes it through the Buttondown API.
// Status defaults to "about_to_send" when empty (pass "draft" to save without sending).
func SendButtondown(apiKey string, data DigestData, templateDir string, status string) error {
	client := &http.Client{Timeout: 30 * time.Second}
	return sendButtondownWithClient(client, buttondownEmailsURL, apiKey, data, templateDir, status)
}

func sendButtondownWithClient(client *http.Client, endpoint, apiKey string, data DigestData, templateDir, status string) error {
	if strings.TrimSpace(apiKey) == "" {
		return fmt.Errorf("buttondown: API key is required")
	}

	html, err := RenderEmail(data, templateDir)
	if err != nil {
		return err
	}

	status = strings.TrimSpace(status)
	if status == "" {
		status = "about_to_send"
	}

	payload := buttondownEmailRequest{
		Subject: "FirstByte · " + data.Date,
		Body:    "<!-- buttondown-editor-mode: fancy -->\n" + string(html),
		Status:  status,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal buttondown request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("build buttondown request: %w", err)
	}
	req.Header.Set("Authorization", "Token "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	if status == "about_to_send" {
		req.Header.Set("X-Buttondown-Live-Dangerously", "true")
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("buttondown request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("buttondown returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
