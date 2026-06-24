package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBurnSubtitlesUsesTemporarySRT(t *testing.T) {
	tempDir := t.TempDir()
	argsPath := filepath.Join(tempDir, "args.txt")
	subtitlePath := filepath.Join(tempDir, "subtitle.txt")
	ffmpegPath := filepath.Join(tempDir, "ffmpeg")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + argsPath + "\"\ncp subtitles.srt \"" + subtitlePath + "\"\n"
	if err := os.WriteFile(ffmpegPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	content := "1\r\n00:00:01,000 --> 00:00:02,000\r\n你好\r\n"
	if err := burnSubtitles(context.Background(), ffmpegPath, "/input.mp4", "/output.mp4", content); err != nil {
		t.Fatal(err)
	}

	args, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "subtitles=subtitles.srt") {
		t.Fatalf("subtitle filter missing from args: %s", args)
	}
	writtenSubtitle, err := os.ReadFile(subtitlePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(writtenSubtitle) != content {
		t.Fatalf("unexpected temporary subtitle: %q", writtenSubtitle)
	}
}
