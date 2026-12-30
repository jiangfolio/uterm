package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	modelListTimeout = 20 * time.Second
	maxModelListBody = 1 << 20
	maxModelItems    = 1000
)

// ModelInfo 可供选择的模型，含列表接口能给出的窗口和思考等级。
type ModelInfo struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	ContextWindow   int      `json:"context_window"`
	MaxOutputTokens int      `json:"max_output_tokens"`
	ThinkingLevels  []string `json:"thinking_levels"`
	DefaultThinking string   `json:"default_thinking"`
}

type modelListResponse struct {
	Data []modelListItem `json:"data"`
}

type modelListItem struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	DisplayName     string `json:"display_name"`
	ContextWindow   int    `json:"context_window"`
	MaxOutputTokens int    `json:"max_output_tokens"`
	Effort          *struct {
		SupportedLevels []string `json:"supported_levels"`
		DefaultLevel    string   `json:"default_level"`
	} `json:"effort"`
}

// ListModels 按当前协议和地址拉取可用模型列表。
func (s *Service) ListModels(req SaveRequest) ([]ModelInfo, error) {
	// 1. 校验协议和地址，空密钥沿用已保存值
	// 2. 按 OpenAI / Anthropic 兼容路径请求模型列表
	// 3. 解析并返回去重后的模型，失败给出明确错误
	normalized, err := normalizeEndpoint(req)
	if err != nil {
		return nil, err
	}
	current, err := loadStored(s.store)
	if err != nil {
		return nil, err
	}
	apiKey := normalized.APIKey
	if apiKey == "" {
		apiKey, err = decryptAPIKey(s.vault, current.APIKeyCipher)
		if err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("请先填写 API Key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), modelListTimeout)
	defer cancel()
	urls := modelListURLs(normalized.Provider, normalized.BaseURL)
	var lastErr error
	for _, item := range urls {
		models, reqErr := fetchModelList(ctx, normalized.Provider, item, apiKey)
		if reqErr != nil {
			lastErr = reqErr
			continue
		}
		if len(models) == 0 {
			lastErr = fmt.Errorf("未返回可用模型")
			continue
		}
		return models, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("获取模型列表失败")
	}
	return nil, lastErr
}

func modelListURLs(provider, base string) []string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if provider == "anthropic" {
		if base == "" {
			return []string{"https://api.anthropic.com/v1/models?limit=1000"}
		}
		if strings.HasSuffix(base, "/v1") {
			return []string{base + "/models?limit=1000"}
		}
		return []string{base + "/v1/models?limit=1000", base + "/models?limit=1000"}
	}
	if base == "" {
		return []string{"https://api.openai.com/v1/models"}
	}
	if strings.HasSuffix(base, "/v1") {
		return []string{base + "/models"}
	}
	return []string{base + "/models", base + "/v1/models"}
}

func fetchModelList(ctx context.Context, provider, rawURL, apiKey string) ([]ModelInfo, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("模型列表地址无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if provider == "anthropic" {
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	client := &http.Client{Timeout: modelListTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求模型列表失败")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxModelListBody+1))
	if err != nil {
		return nil, fmt.Errorf("读取模型列表失败")
	}
	if len(body) > maxModelListBody {
		return nil, fmt.Errorf("模型列表响应过大")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("获取模型列表失败（%d）", resp.StatusCode)
	}
	return parseModelList(body)
}

// parseModelList 解析模型列表，尽量带上显示名、窗口和思考等级。
func parseModelList(body []byte) ([]ModelInfo, error) {
	// 1. 解开列表 JSON
	// 2. 去重并跳过嵌入类模型
	// 3. 缺省字段用已知模型默认值补齐
	var payload modelListResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("模型列表格式无效")
	}
	out := make([]ModelInfo, 0, len(payload.Data))
	seen := map[string]struct{}{}
	for _, item := range payload.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" || skipModelID(id) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		info := ModelInfo{
			ID:              id,
			Name:            strings.TrimSpace(item.DisplayName),
			ContextWindow:   item.ContextWindow,
			MaxOutputTokens: item.MaxOutputTokens,
		}
		if info.Name == "" {
			info.Name = strings.TrimSpace(item.Name)
		}
		if info.Name == "" {
			info.Name = id
		}
		if info.ContextWindow <= 0 {
			info.ContextWindow = defaultContextWindowFor(id)
		}
		if item.Effort != nil {
			info.ThinkingLevels = normalizeThinkingLevels(item.Effort.SupportedLevels)
			info.DefaultThinking = strings.ToLower(strings.TrimSpace(item.Effort.DefaultLevel))
			if !validThinkingLevel(info.DefaultThinking) || info.DefaultThinking == "none" {
				info.DefaultThinking = ""
			}
		}
		if len(info.ThinkingLevels) == 0 && isDeepSeekModel(id) {
			info.ThinkingLevels = []string{"low", "high", "max"}
			info.DefaultThinking = "high"
		}
		out = append(out, info)
		if len(out) >= maxModelItems {
			break
		}
	}
	return out, nil
}

func normalizeThinkingLevels(levels []string) []string {
	out := make([]string, 0, len(levels))
	seen := map[string]struct{}{}
	for _, level := range levels {
		level = strings.ToLower(strings.TrimSpace(level))
		if !validThinkingLevel(level) || level == "none" {
			continue
		}
		if _, ok := seen[level]; ok {
			continue
		}
		seen[level] = struct{}{}
		out = append(out, level)
	}
	return out
}

func skipModelID(id string) bool {
	lower := strings.ToLower(id)
	for _, token := range []string{"embedding", "whisper", "tts-", "dall-e", "moderation"} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}
