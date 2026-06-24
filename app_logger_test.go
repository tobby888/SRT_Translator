package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerRecordsFullFailedModelResponse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	logger := newAppLogger(path, maxLogSize)
	response := "说明文字\n<<<SRT_TRANSLATION id=220>>>\n他说：\"hello\"\n第二行\n<<<END_SRT_TRANSLATION>>>"

	logger.ModelParseFailure(221, 240, 2, os.ErrInvalid, response)

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	logText := string(content)
	if !strings.Contains(logText, response) ||
		!strings.Contains(logText, "MODEL RESPONSE BEGIN batch=221-240 attempt=2") ||
		!strings.Contains(logText, `parse_error="invalid argument"`) {
		t.Fatalf("log does not contain complete parse failure:\n%s", logText)
	}
}

func TestLogSafeEndpointRemovesCredentialsAndQuery(t *testing.T) {
	got := logSafeEndpoint("https://user:secret@example.com/v1?api_key=hidden#fragment")
	if got != "https://example.com/v1" {
		t.Fatalf("unexpected safe endpoint: %q", got)
	}
}
