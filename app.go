package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/browser"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx        context.Context
	translator *Translator
	logger     *AppLogger
}

func NewApp() *App {
	logger := NewAppLogger()
	return &App{
		translator: NewTranslator(logger),
		logger:     logger,
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) OpenSubtitle() (SubtitleDocument, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择 SRT 字幕",
		Filters: []runtime.FileFilter{
			{DisplayName: "SRT 字幕 (*.srt)", Pattern: "*.srt"},
		},
	})
	if err != nil {
		a.logger.Errorf("open_subtitle_dialog_failed error=%q", err)
		return SubtitleDocument{}, err
	}
	if path == "" {
		return SubtitleDocument{}, nil
	}

	content, err := os.ReadFile(path)
	if err != nil {
		a.logger.Errorf("read_subtitle_failed path=%q error=%q", path, err)
		return SubtitleDocument{}, fmt.Errorf("读取字幕失败: %w", err)
	}

	entries, err := ParseSRT(string(content))
	if err != nil {
		a.logger.Errorf("parse_subtitle_failed path=%q error=%q", path, err)
		return SubtitleDocument{}, err
	}
	a.logger.Infof("subtitle_opened path=%q entries=%d", path, len(entries))

	return SubtitleDocument{
		Path:    path,
		Name:    filepath.Base(path),
		Entries: entries,
	}, nil
}

func (a *App) PromptPreview(config TranslationConfig) string {
	return BuildSystemPrompt(config)
}

func (a *App) TranslateSubtitles(request TranslationRequest) ([]SubtitleEntry, error) {
	if len(request.Entries) == 0 {
		return nil, fmt.Errorf("请先选择字幕文件")
	}

	return a.translator.Translate(a.ctx, request, func(done, total int) {
		runtime.EventsEmit(a.ctx, "translation:progress", map[string]int{
			"done":  done,
			"total": total,
		})
	})
}

func (a *App) OpenLogFile() (string, error) {
	path, err := a.logger.Path()
	if err != nil {
		return "", err
	}
	a.logger.Infof("log_file_opened")
	if err := browser.OpenFile(path); err != nil {
		a.logger.Errorf("open_log_file_failed error=%q", err)
		return "", fmt.Errorf("打开日志文件失败: %w", err)
	}
	return path, nil
}

func (a *App) SaveSubtitle(request SaveRequest) (string, error) {
	if len(request.Entries) == 0 {
		return "", fmt.Errorf("没有可保存的字幕")
	}

	base := strings.TrimSuffix(filepath.Base(request.SourcePath), filepath.Ext(request.SourcePath))
	if base == "" || base == "." {
		base = "translated"
	}

	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "保存翻译字幕",
		DefaultFilename: base + ".translated.srt",
		Filters: []runtime.FileFilter{
			{DisplayName: "SRT 字幕 (*.srt)", Pattern: "*.srt"},
		},
	})
	if err != nil {
		a.logger.Errorf("save_subtitle_dialog_failed error=%q", err)
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(path), ".srt") {
		path += ".srt"
	}

	if err := os.WriteFile(path, []byte(RenderSRT(request.Entries, request.Bilingual)), 0o644); err != nil {
		a.logger.Errorf("save_subtitle_failed path=%q error=%q", path, err)
		return "", fmt.Errorf("保存字幕失败: %w", err)
	}
	a.logger.Infof("subtitle_saved path=%q entries=%d bilingual=%t", path, len(request.Entries), request.Bilingual)
	return path, nil
}

func (a *App) BurnSubtitlesIntoVideo(request BurnVideoRequest) (string, error) {
	if len(request.Entries) == 0 {
		return "", fmt.Errorf("没有可压制的字幕")
	}

	inputPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择要压制字幕的 MP4 视频",
		Filters: []runtime.FileFilter{
			{DisplayName: "MP4 视频 (*.mp4)", Pattern: "*.mp4"},
		},
	})
	if err != nil {
		a.logger.Errorf("open_video_dialog_failed error=%q", err)
		return "", err
	}
	if inputPath == "" {
		return "", nil
	}

	base := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	outputPath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "保存压制字幕后的视频",
		DefaultDirectory: filepath.Dir(inputPath),
		DefaultFilename:  base + ".subtitled.mp4",
		Filters: []runtime.FileFilter{
			{DisplayName: "MP4 视频 (*.mp4)", Pattern: "*.mp4"},
		},
	})
	if err != nil {
		a.logger.Errorf("save_video_dialog_failed error=%q", err)
		return "", err
	}
	if outputPath == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(outputPath), ".mp4") {
		outputPath += ".mp4"
	}
	if filepath.Clean(inputPath) == filepath.Clean(outputPath) {
		return "", fmt.Errorf("输出视频不能覆盖原视频，请选择其他文件名")
	}

	ffmpegPath, err := findFFmpeg()
	if err != nil {
		a.logger.Errorf("ffmpeg_not_found error=%q", err)
		return "", err
	}

	a.logger.Infof(
		"video_burn_started input=%q output=%q entries=%d bilingual=%t ffmpeg=%q",
		inputPath, outputPath, len(request.Entries), request.Bilingual, ffmpegPath,
	)
	if err := burnSubtitles(
		a.ctx,
		ffmpegPath,
		inputPath,
		outputPath,
		RenderSRT(request.Entries, request.Bilingual),
	); err != nil {
		_ = os.Remove(outputPath)
		a.logger.Errorf("video_burn_failed input=%q output=%q error=%q", inputPath, outputPath, err)
		return "", err
	}

	a.logger.Infof("video_burn_completed output=%q", outputPath)
	return outputPath, nil
}
