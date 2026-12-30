package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
)

const (
	defaultMaxOutputTokens  = 8192
	thinkingMaxOutputTokens = 65536
	maxOutputCap            = 131072
)

// newChatModel 按配置创建 OpenAI 或 Anthropic 对话模型。
func newChatModel(ctx context.Context, cfg storedConfig, apiKey string) (model.ToolCallingChatModel, error) {
	// 1. 校验密钥和模型名，并补齐窗口、思考默认值
	// 2. Anthropic 走 Claude 组件，按思考等级开关 thinking
	// 3. 其余按 OpenAI 协议创建，DeepSeek 额外带上 reasoning_effort
	cfg = fillModelDefaults(cfg)
	apiKey = strings.TrimSpace(apiKey)
	modelName := strings.TrimSpace(cfg.Model)
	if apiKey == "" {
		return nil, fmt.Errorf("请先配置 API Key")
	}
	if modelName == "" {
		return nil, fmt.Errorf("请先配置模型名称")
	}
	maxTokens := outputTokenLimit(cfg)
	if cfg.Provider == "anthropic" {
		conf := &claude.Config{
			APIKey:    apiKey,
			Model:     modelName,
			MaxTokens: maxTokens,
		}
		if strings.TrimSpace(cfg.BaseURL) != "" {
			base := strings.TrimSpace(cfg.BaseURL)
			conf.BaseURL = &base
		}
		applyClaudeThinking(conf, cfg, maxTokens)
		cm, err := claude.NewChatModel(ctx, conf)
		if err != nil {
			return nil, err
		}
		return cm, nil
	}
	conf := &openai.ChatModelConfig{
		APIKey:    apiKey,
		Model:     modelName,
		BaseURL:   strings.TrimSpace(cfg.BaseURL),
		Timeout:   120 * time.Second,
		MaxTokens: &maxTokens,
	}
	applyOpenAIThinking(conf, cfg)
	cm, err := openai.NewChatModel(ctx, conf)
	if err != nil {
		return nil, err
	}
	return cm, nil
}

// applyOpenAIThinking 把思考等级写进 OpenAI 兼容请求。
func applyOpenAIThinking(conf *openai.ChatModelConfig, cfg storedConfig) {
	if conf == nil {
		return
	}
	level := cfg.ThinkingLevel
	if isDeepSeekEndpoint(cfg.Provider, cfg.BaseURL, cfg.Model) {
		extra := map[string]any{}
		if level == "none" {
			extra["thinking"] = map[string]any{"type": "disabled"}
			extra["reasoning_effort"] = "none"
		} else {
			extra["thinking"] = map[string]any{"type": "enabled"}
			extra["reasoning_effort"] = level
		}
		conf.ExtraFields = extra
		return
	}
	switch level {
	case "low":
		conf.ReasoningEffort = openai.ReasoningEffortLevelLow
	case "high", "max":
		conf.ReasoningEffort = openai.ReasoningEffortLevelHigh
	}
}

// applyClaudeThinking 把思考等级写进 Anthropic 兼容请求。
func applyClaudeThinking(conf *claude.Config, cfg storedConfig, maxTokens int) {
	if conf == nil {
		return
	}
	if cfg.ThinkingLevel == "none" {
		conf.ThinkingConfig = &anthropic.ThinkingConfigParamUnion{
			OfDisabled: &anthropic.ThinkingConfigDisabledParam{},
		}
		return
	}
	budget := thinkingBudget(cfg.ThinkingLevel, maxTokens)
	thinking := anthropic.ThinkingConfigParamOfEnabled(int64(budget))
	conf.ThinkingConfig = &thinking
}

func outputTokenLimit(cfg storedConfig) int {
	limit := defaultMaxOutputTokens
	if cfg.ThinkingLevel != "none" {
		limit = thinkingMaxOutputTokens
	}
	if cfg.ContextWindow > 0 && limit > cfg.ContextWindow/2 {
		limit = cfg.ContextWindow / 2
	}
	if limit < 1024 {
		limit = 1024
	}
	if limit > maxOutputCap {
		limit = maxOutputCap
	}
	return limit
}

func thinkingBudget(level string, maxTokens int) int {
	budget := maxTokens / 2
	switch level {
	case "low":
		budget = maxTokens / 4
	case "max":
		budget = maxTokens * 3 / 4
	}
	if budget < 1024 {
		budget = 1024
	}
	if budget >= maxTokens {
		budget = maxTokens - 1
	}
	return budget
}
