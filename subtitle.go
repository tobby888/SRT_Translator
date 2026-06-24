package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type SubtitleEntry struct {
	Index       int    `json:"index"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Text        string `json:"text"`
	Translation string `json:"translation"`
}

type SubtitleDocument struct {
	Path    string          `json:"path"`
	Name    string          `json:"name"`
	Entries []SubtitleEntry `json:"entries"`
}

type SaveRequest struct {
	SourcePath string          `json:"sourcePath"`
	Entries    []SubtitleEntry `json:"entries"`
	Bilingual  bool            `json:"bilingual"`
}

type BurnVideoRequest struct {
	Entries   []SubtitleEntry `json:"entries"`
	Bilingual bool            `json:"bilingual"`
}

var blockSeparator = regexp.MustCompile(`\n[ \t]*\n+`)

func ParseSRT(content string) ([]SubtitleEntry, error) {
	content = strings.TrimPrefix(content, "\uFEFF")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, fmt.Errorf("字幕文件为空")
	}

	blocks := blockSeparator.Split(content, -1)
	entries := make([]SubtitleEntry, 0, len(blocks))
	for blockNumber, block := range blocks {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if len(lines) < 3 {
			return nil, fmt.Errorf("第 %d 个字幕块格式不完整", blockNumber+1)
		}

		index, err := strconv.Atoi(strings.TrimSpace(lines[0]))
		if err != nil {
			return nil, fmt.Errorf("第 %d 个字幕块的序号无效", blockNumber+1)
		}

		times := strings.SplitN(lines[1], "-->", 2)
		if len(times) != 2 {
			return nil, fmt.Errorf("字幕 %d 的时间轴无效", index)
		}

		entries = append(entries, SubtitleEntry{
			Index: index,
			Start: strings.TrimSpace(times[0]),
			End:   strings.TrimSpace(times[1]),
			Text:  strings.TrimSpace(strings.Join(lines[2:], "\n")),
		})
	}
	return entries, nil
}

func RenderSRT(entries []SubtitleEntry, bilingual bool) string {
	var builder strings.Builder
	for i, entry := range entries {
		if i > 0 {
			builder.WriteString("\r\n")
		}
		fmt.Fprintf(&builder, "%d\r\n%s --> %s\r\n", entry.Index, entry.Start, entry.End)
		if bilingual {
			builder.WriteString(entry.Text)
			if entry.Text != "" && entry.Translation != "" {
				builder.WriteString("\r\n")
			}
		}
		builder.WriteString(entry.Translation)
		builder.WriteString("\r\n")
	}
	return builder.String()
}
