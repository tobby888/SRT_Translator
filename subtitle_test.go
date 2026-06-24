package main

import (
	"strings"
	"testing"
)

func TestParseAndRenderSRT(t *testing.T) {
	input := "\uFEFF1\r\n00:00:01,000 --> 00:00:02,500\r\nHello.\r\n\r\n2\r\n00:00:03,000 --> 00:00:04,000\r\nHow are you?\r\n"

	entries, err := ParseSRT(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[1].Text != "How are you?" {
		t.Fatalf("unexpected entries: %#v", entries)
	}

	entries[0].Translation = "你好。"
	entries[1].Translation = "你好吗？"
	output := RenderSRT(entries, false)
	if strings.Contains(output, "Hello.") || !strings.Contains(output, "你好吗？") {
		t.Fatalf("unexpected translated output: %q", output)
	}
}

func TestParseTranslationsAcceptsFencedJSON(t *testing.T) {
	content := "```json\n{\"translations\":[{\"id\":4,\"text\":\"甲\"},{\"id\":5,\"text\":\"乙\"}]}\n```"
	result, err := parseTranslations(content, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	if result[0] != "甲" || result[1] != "乙" {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestParseTranslationsAcceptsTaggedTextWithQuotesAndNewlines(t *testing.T) {
	content := `以下是译文：
<<<SRT_TRANSLATION id=160>>>
他说："That's all."
下一行仍然属于同一条字幕。
<<<END_SRT_TRANSLATION>>>
<<<SRT_TRANSLATION id=161>>>
<i>第二条</i>
<<<END_SRT_TRANSLATION>>>`

	result, err := parseTranslations(content, 160, 2)
	if err != nil {
		t.Fatal(err)
	}
	if result[0] != "他说：\"That's all.\"\n下一行仍然属于同一条字幕。" || result[1] != "<i>第二条</i>" {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestParseTranslationsRejectsMissingTaggedID(t *testing.T) {
	content := `<<<SRT_TRANSLATION id=160>>>
甲
<<<END_SRT_TRANSLATION>>>`
	if _, err := parseTranslations(content, 160, 2); err == nil {
		t.Fatal("expected missing tagged translation error")
	}
}

func TestParseTranslationsRejectsMissingID(t *testing.T) {
	content := `{"translations":[{"id":0,"text":"甲"},{"id":0,"text":"乙"}]}`
	if _, err := parseTranslations(content, 0, 2); err == nil {
		t.Fatal("expected duplicate id error")
	}
}

func TestBuildBatchPromptMakesOneToOneContractExplicit(t *testing.T) {
	entries := []SubtitleEntry{
		{Text: "a partial sentence"},
		{Text: "continued here"},
	}
	prompt := buildBatchPrompt(entries, 40, true)

	required := []string{
		"REQUIRED_COUNT=2",
		"REQUIRED_IDS=40,41",
		"FIRST_ID=40",
		"LAST_ID=41",
		"<<<SOURCE id=40>>>",
		"<<<SOURCE id=41>>>",
		"<<<SRT_TRANSLATION id=40>>>",
		"<<<SRT_TRANSLATION id=41>>>",
		"<<<BATCH_COMPLETE count=2>>>",
		"任何残句都不得与相邻 id 合并",
	}
	for _, text := range required {
		if !strings.Contains(prompt, text) {
			t.Fatalf("prompt missing %q:\n%s", text, prompt)
		}
	}
}
