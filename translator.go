package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const translationBatchSize = 20

var taggedTranslationPattern = regexp.MustCompile(`(?s)<<<SRT_TRANSLATION id=(\d+)>>>\s*\n?(.*?)\n?<<<END_SRT_TRANSLATION>>>`)

type TranslationConfig struct {
	Endpoint       string `json:"endpoint"`
	APIKey         string `json:"apiKey"`
	Model          string `json:"model"`
	SourceLanguage string `json:"sourceLanguage"`
	TargetLanguage string `json:"targetLanguage"`
}

type TranslationRequest struct {
	Config  TranslationConfig `json:"config"`
	Entries []SubtitleEntry   `json:"entries"`
}

type progressCallback func(done, total int)

type Translator struct {
	client *http.Client
	logger *AppLogger
}

func NewTranslator(logger *AppLogger) *Translator {
	return &Translator{
		client: &http.Client{Timeout: 2 * time.Minute},
		logger: logger,
	}
}

func BuildSystemPrompt(config TranslationConfig) string {
	source := strings.TrimSpace(config.SourceLanguage)
	if source == "" {
		source = "自动识别"
	}
	target := strings.TrimSpace(config.TargetLanguage)
	if target == "" {
		target = "简体中文"
	}

	return fmt.Sprintf(`你是一名专业字幕译者。你的任务是对字幕条目执行严格的一对一文本转换，将字幕从%s翻译为%s。

翻译要求：
1. 译文自然、简洁、口语化，符合字幕阅读习惯。
2. 结合相邻字幕理解上下文、人称和语气。
3. 保留原文中的换行、HTML 标签、说话人标记和必要的专有名词。
4. 即使某条字幕只是残句、单词或标点，也必须单独翻译并保留在原 id 中。

格式契约（优先级最高）：
1. 输入中的每个 SOURCE 块必须生成且只能生成一个同 id 的 SRT_TRANSLATION 块。
2. 严禁合并、拆分、重新编号、跳过或补充字幕条目。不要为了让句子更完整而改变条目边界。
3. 必须按照 REQUIRED_IDS 给出的顺序输出，输出块数量必须等于 REQUIRED_COUNT。
4. 不要输出 JSON、Markdown 代码块、解释、前言或后记。
5. 每条译文必须严格使用以下格式：
<<<SRT_TRANSLATION id=0>>>
译文
<<<END_SRT_TRANSLATION>>>
6. 所有译文块之后，必须输出一行批次完成标记：
<<<BATCH_COMPLETE count=1>>>
7. 回复前请在内部核对：实际块数等于 REQUIRED_COUNT；首尾 id 和 REQUIRED_IDS 一致；每个 id 恰好出现一次。只输出核对后的最终结果。`, source, target)
}

func (t *Translator) Translate(ctx context.Context, request TranslationRequest, progress progressCallback) ([]SubtitleEntry, error) {
	if err := validateConfig(request.Config); err != nil {
		t.logger.Errorf("translation_config_invalid error=%q", err)
		return nil, err
	}

	result := append([]SubtitleEntry(nil), request.Entries...)
	total := len(result)
	t.logger.Infof(
		"translation_started total=%d endpoint=%q model=%q source_language=%q target_language=%q",
		total, logSafeEndpoint(request.Config.Endpoint), request.Config.Model,
		request.Config.SourceLanguage, request.Config.TargetLanguage,
	)
	for start := 0; start < total; start += translationBatchSize {
		end := min(start+translationBatchSize, total)
		translations, err := t.translateBatch(ctx, request.Config, result[start:end], start)
		if err != nil {
			t.logger.Errorf("translation_failed batch=%d-%d error=%q", start+1, end, err)
			return nil, fmt.Errorf("翻译第 %d-%d 条字幕失败: %w", start+1, end, err)
		}
		for offset, text := range translations {
			result[start+offset].Translation = text
		}
		if progress != nil {
			progress(end, total)
		}
		t.logger.Infof("translation_batch_completed batch=%d-%d", start+1, end)
	}
	t.logger.Infof("translation_completed total=%d", total)
	return result, nil
}

func validateConfig(config TranslationConfig) error {
	endpoint := strings.TrimSpace(config.Endpoint)
	if endpoint == "" {
		return fmt.Errorf("请填写 API 端点")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("API 端点不是有效的 URL")
	}
	if strings.TrimSpace(config.Model) == "" {
		return fmt.Errorf("请填写模型名称")
	}
	if strings.TrimSpace(config.TargetLanguage) == "" {
		return fmt.Errorf("请填写目标语言")
	}
	return nil
}

func normalizeEndpoint(endpoint string) string {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	return endpoint
}

func (t *Translator) translateBatch(ctx context.Context, config TranslationConfig, entries []SubtitleEntry, baseID int) ([]string, error) {
	userPrompt := buildBatchPrompt(entries, baseID, false)
	var parseErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			userPrompt = buildBatchPrompt(entries, baseID, true)
		}
		t.logger.Infof("model_request_started batch=%d-%d attempt=%d", baseID+1, baseID+len(entries), attempt+1)
		content, err := t.requestCompletion(ctx, config, userPrompt)
		if err != nil {
			t.logger.Errorf(
				"model_request_failed batch=%d-%d attempt=%d error=%q",
				baseID+1, baseID+len(entries), attempt+1, err,
			)
			return nil, err
		}
		translations, err := parseTranslations(content, baseID, len(entries))
		if err == nil {
			t.logger.Infof(
				"model_response_parsed batch=%d-%d attempt=%d response_chars=%d",
				baseID+1, baseID+len(entries), attempt+1, len([]rune(content)),
			)
			return translations, nil
		}
		t.logger.ModelParseFailure(baseID+1, baseID+len(entries), attempt+1, err, content)
		parseErr = err
	}
	return nil, fmt.Errorf("模型连续两次返回了无法识别的译文格式: %w", parseErr)
}

func buildBatchPrompt(entries []SubtitleEntry, baseID int, retry bool) string {
	ids := make([]string, len(entries))
	var source strings.Builder
	var outputSkeleton strings.Builder
	for i, entry := range entries {
		id := baseID + i
		ids[i] = strconv.Itoa(id)
		fmt.Fprintf(&source, "<<<SOURCE id=%d>>>\n%s\n<<<END_SOURCE>>>\n", id, entry.Text)
		fmt.Fprintf(
			&outputSkeleton,
			"<<<SRT_TRANSLATION id=%d>>>\n[仅填写 id=%d 的译文]\n<<<END_SRT_TRANSLATION>>>\n",
			id, id,
		)
	}

	retryNotice := ""
	if retry {
		retryNotice = `这是格式纠错重试。上一次回复遗漏或合并了字幕条目。
请从头重新翻译整个批次，不要沿用上一次的分段结果。任何残句都不得与相邻 id 合并。

`
	}

	return fmt.Sprintf(`%s请严格执行以下批次契约：
REQUIRED_COUNT=%d
REQUIRED_IDS=%s
FIRST_ID=%d
LAST_ID=%d

关键提醒：SOURCE 块是不可改变的原子记录，不是可重新分段的文章。一个 SOURCE 块必须对应一个同 id 的译文块。

待翻译内容：
%s
必须完整填充以下输出骨架。不得删除任何骨架块，不得更改 id：
%s<<<BATCH_COMPLETE count=%d>>>`,
		retryNotice,
		len(entries),
		strings.Join(ids, ","),
		baseID,
		baseID+len(entries)-1,
		source.String(),
		outputSkeleton.String(),
		len(entries),
	)
}

func parseTranslations(content string, baseID, expected int) ([]string, error) {
	if strings.Contains(content, "<<<SRT_TRANSLATION id=") {
		return parseTaggedTranslations(content, baseID, expected)
	}

	// 兼容旧版本提示词产生的 JSON 响应。
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```JSON")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("模型未返回要求的 JSON 对象")
	}

	var parsed struct {
		Translations []struct {
			ID   int    `json:"id"`
			Text string `json:"text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal([]byte(content[start:end+1]), &parsed); err != nil {
		return nil, fmt.Errorf("无法解析模型返回的译文 JSON: %w", err)
	}
	if len(parsed.Translations) != expected {
		return nil, fmt.Errorf("模型返回了 %d 条译文，预期 %d 条", len(parsed.Translations), expected)
	}

	result := make([]string, expected)
	seen := make([]bool, expected)
	for _, item := range parsed.Translations {
		offset := item.ID - baseID
		if offset < 0 || offset >= expected || seen[offset] {
			return nil, fmt.Errorf("模型返回了无效或重复的 id: %d", item.ID)
		}
		result[offset] = strings.TrimSpace(item.Text)
		seen[offset] = true
	}
	for i, ok := range seen {
		if !ok {
			return nil, fmt.Errorf("模型遗漏了 id: %d", baseID+i)
		}
	}
	return result, nil
}

func parseTaggedTranslations(content string, baseID, expected int) ([]string, error) {
	matches := taggedTranslationPattern.FindAllStringSubmatch(content, -1)
	if len(matches) != expected {
		return nil, fmt.Errorf("模型返回了 %d 条带边界的译文，预期 %d 条", len(matches), expected)
	}

	result := make([]string, expected)
	seen := make([]bool, expected)
	for _, match := range matches {
		id, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, fmt.Errorf("模型返回了无效的 id: %s", match[1])
		}
		offset := id - baseID
		if offset < 0 || offset >= expected || seen[offset] {
			return nil, fmt.Errorf("模型返回了无效或重复的 id: %d", id)
		}
		result[offset] = strings.TrimSpace(match[2])
		seen[offset] = true
	}
	for i, ok := range seen {
		if !ok {
			return nil, fmt.Errorf("模型遗漏了 id: %d", baseID+i)
		}
	}
	return result, nil
}

func (t *Translator) requestCompletion(ctx context.Context, config TranslationConfig, userPrompt string) (string, error) {
	payload := map[string]any{
		"model": config.Model,
		"messages": []map[string]string{
			{"role": "system", "content": BuildSystemPrompt(config)},
			{"role": "user", "content": userPrompt},
		},
		"temperature": 0.1,
		"max_tokens":  8192,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, normalizeEndpoint(config.Endpoint), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := strings.TrimSpace(config.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	response, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 API 失败: %w", err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 10<<20))
	if err != nil {
		return "", fmt.Errorf("读取 API 响应失败: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("API 返回 %s: %s", response.Status, compactError(responseBody))
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(responseBody, &completion); err != nil {
		return "", fmt.Errorf("API 响应不是有效 JSON: %w", err)
	}
	if len(completion.Choices) == 0 || strings.TrimSpace(completion.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("API 响应中没有译文")
	}
	return completion.Choices[0].Message.Content, nil
}

func compactError(body []byte) string {
	message := strings.TrimSpace(string(body))
	if len(message) > 500 {
		message = message[:500] + "…"
	}
	return message
}

func logSafeEndpoint(endpoint string) string {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return "<invalid endpoint>"
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}
