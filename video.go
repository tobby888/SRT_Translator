package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func burnSubtitles(ctx context.Context, ffmpegPath, inputPath, outputPath, subtitleContent string) error {
	tempDir, err := os.MkdirTemp("", "srt-translator-*")
	if err != nil {
		return fmt.Errorf("创建临时字幕目录失败: %w", err)
	}
	defer os.RemoveAll(tempDir)

	const subtitleFilename = "subtitles.srt"
	if err := os.WriteFile(filepath.Join(tempDir, subtitleFilename), []byte(subtitleContent), 0o600); err != nil {
		return fmt.Errorf("写入临时字幕失败: %w", err)
	}

	var stderr bytes.Buffer
	command := exec.CommandContext(
		ctx,
		ffmpegPath,
		"-hide_banner",
		"-y",
		"-i", inputPath,
		"-vf", "subtitles="+subtitleFilename,
		"-c:v", "libx264",
		"-preset", "medium",
		"-crf", "18",
		"-c:a", "copy",
		"-movflags", "+faststart",
		outputPath,
	)
	command.Dir = tempDir
	command.Stderr = &stderr

	if err := command.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if len(message) > 1200 {
			message = message[len(message)-1200:]
		}
		if message != "" {
			return fmt.Errorf("FFmpeg 压制失败: %w\n%s", err, message)
		}
		return fmt.Errorf("FFmpeg 压制失败: %w", err)
	}
	return nil
}

func findFFmpeg() (string, error) {
	if path, err := exec.LookPath("ffmpeg"); err == nil {
		return path, nil
	}

	var candidates []string
	if runtime.GOOS == "darwin" {
		candidates = []string{"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("未找到 FFmpeg，请先安装 FFmpeg 并重新启动应用")
}
