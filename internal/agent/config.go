package agent

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"uterm/internal/crypto"
	"uterm/internal/ids"
	"uterm/internal/store"
)

const (
	configKey             = "agent_config"
	maxModelLen           = 128
	maxURLLen             = 512
	minContextWindow      = 1024
	maxContextWindow      = 10000000
	defaultContextWindow  = 128000
	deepseekContextWindow = 1048576
	maxMCPServers         = 16
	maxMCPNameLen         = 64
	maxMCPCommandLen      = 512
	maxMCPArgs            = 32
	maxMCPEnv             = 32
	maxModels             = 32
	maxCommandRules       = 200
	maxCommandRuleLen     = 200
	defaultSystemPrompt   = `You are UTerm's terminal assistant. Help the user operate the current SSH or local terminal.
Call get_terminal_context once at the start of a task, then reuse that result.
Always use run_terminal_command for shell commands; the user must confirm before a command runs.
Keep investigating until you can answer; when evidence is enough, stop calling tools and summarize.
Explain results clearly. If there is no active terminal, say so instead of inventing output.`
)

// MCPServer 一条 MCP 服务配置。
type MCPServer struct {
	Name      string            `json:"name"`
	Enabled   bool              `json:"enabled"`
	Transport string            `json:"transport"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
	URL       string            `json:"url"`
}

// ModelConfig 一条可选用的模型配置。
type ModelConfig struct {
	ID            string `json:"id"`
	ModelName     string `json:"model_name"`
	Model         string `json:"model"`
	ContextWindow int    `json:"context_window"`
	ThinkingLevel string `json:"thinking_level"`
}

// Config 对外返回的 Agent 配置，不含 API Key 明文。系统提示词内置，不对外暴露。
type Config struct {
	Provider        string        `json:"provider"`
	BaseURL         string        `json:"base_url"`
	Models          []ModelConfig `json:"models"`
	CurrentModelID  string        `json:"current_model_id"`
	HasAPIKey       bool          `json:"has_api_key"`
	MCPServers      []MCPServer   `json:"mcp_servers"`
	DangerCommands  []string      `json:"danger_commands"`
	ExtremeCommands []string      `json:"extreme_commands"`
}

// SaveRequest 保存 Agent 配置的入参；api_key 为空表示保留原密钥。
type SaveRequest struct {
	Provider        string        `json:"provider"`
	BaseURL         string        `json:"base_url"`
	APIKey          string        `json:"api_key"`
	Models          []ModelConfig `json:"models"`
	CurrentModelID  string        `json:"current_model_id"`
	MCPServers      []MCPServer   `json:"mcp_servers"`
	DangerCommands  []string      `json:"danger_commands"`
	ExtremeCommands []string      `json:"extreme_commands"`
}

type storedConfig struct {
	Provider        string        `json:"provider"`
	BaseURL         string        `json:"base_url"`
	APIKeyCipher    string        `json:"api_key_cipher"`
	Models          []ModelConfig `json:"models"`
	CurrentModelID  string        `json:"current_model_id"`
	Model           string        `json:"model,omitempty"`
	ModelName       string        `json:"model_name,omitempty"`
	ContextWindow   int           `json:"context_window,omitempty"`
	ThinkingLevel   string        `json:"thinking_level,omitempty"`
	SystemPrompt    string        `json:"system_prompt,omitempty"`
	MCPServers      []MCPServer   `json:"mcp_servers"`
	DangerCommands  []string      `json:"danger_commands"`
	ExtremeCommands []string      `json:"extreme_commands"`
}

func defaultStored() storedConfig {
	return storedConfig{
		Provider:        "openai",
		Models:          []ModelConfig{},
		MCPServers:      []MCPServer{},
		DangerCommands:  defaultDangerCommands(),
		ExtremeCommands: defaultExtremeCommands(),
	}
}

func toPublic(item storedConfig) Config {
	item = fillModelDefaults(item)
	servers := item.MCPServers
	if servers == nil {
		servers = []MCPServer{}
	}
	models := item.Models
	if models == nil {
		models = []ModelConfig{}
	}
	provider := item.Provider
	if provider != "anthropic" {
		provider = "openai"
	}
	return Config{
		Provider:        provider,
		BaseURL:         item.BaseURL,
		Models:          models,
		CurrentModelID:  item.CurrentModelID,
		HasAPIKey:       item.APIKeyCipher != "",
		MCPServers:      servers,
		DangerCommands:  filledCommandRules(item.DangerCommands, defaultDangerCommands()),
		ExtremeCommands: filledCommandRules(item.ExtremeCommands, defaultExtremeCommands()),
	}
}

// loadStored 读取落盘配置，缺省用默认值。
func loadStored(st *store.Store) (storedConfig, error) {
	item := defaultStored()
	if st == nil {
		return item, fmt.Errorf("存储未就绪")
	}
	raw, err := st.GetSetting(configKey)
	if err != nil {
		return item, err
	}
	if raw == "" {
		return item, nil
	}
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		return defaultStored(), nil
	}
	if item.Provider != "anthropic" {
		item.Provider = "openai"
	}
	if item.MCPServers == nil {
		item.MCPServers = []MCPServer{}
	}
	if item.Models == nil {
		item.Models = []ModelConfig{}
	}
	if item.DangerCommands == nil {
		item.DangerCommands = defaultDangerCommands()
	}
	if item.ExtremeCommands == nil {
		item.ExtremeCommands = defaultExtremeCommands()
	}
	return fillModelDefaults(item), nil
}

func saveStored(st *store.Store, item storedConfig) error {
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	return st.SetSetting(configKey, string(raw))
}

func decryptAPIKey(vault *crypto.Vault, cipherText string) (string, error) {
	if vault == nil {
		return "", fmt.Errorf("加密组件未就绪")
	}
	return vault.Decrypt(cipherText)
}

// normalizeEndpoint 只校验协议和地址，供拉模型列表使用。
func normalizeEndpoint(req SaveRequest) (SaveRequest, error) {
	return normalizeProviderFields(req)
}

// normalizeSave 校验并整理保存入参。
func normalizeSave(req SaveRequest) (SaveRequest, error) {
	// 1. 校正协议、地址和模型列表
	// 2. 校验 MCP 列表数量与每条传输方式
	// 3. 空切片保持可序列化
	normalized, err := normalizeProviderFields(req)
	if err != nil {
		return req, err
	}
	req = normalized
	models, currentID, err := normalizeModels(req)
	if err != nil {
		return req, err
	}
	req.Models = models
	req.CurrentModelID = currentID
	if len(req.MCPServers) > maxMCPServers {
		return req, fmt.Errorf("MCP 服务数量超出上限")
	}
	servers := make([]MCPServer, 0, len(req.MCPServers))
	for _, item := range req.MCPServers {
		normalized, err := normalizeMCP(item)
		if err != nil {
			return req, err
		}
		servers = append(servers, normalized)
	}
	req.MCPServers = servers
	danger, err := normalizeCommandRules(req.DangerCommands, defaultDangerCommands())
	if err != nil {
		return req, err
	}
	extreme, err := normalizeCommandRules(req.ExtremeCommands, defaultExtremeCommands())
	if err != nil {
		return req, err
	}
	req.DangerCommands = danger
	req.ExtremeCommands = extreme
	return req, nil
}

// normalizeProviderFields 校正协议、地址和密钥。
func normalizeProviderFields(req SaveRequest) (SaveRequest, error) {
	req.Provider = strings.TrimSpace(req.Provider)
	if req.Provider != "anthropic" {
		req.Provider = "openai"
	}
	req.BaseURL = strings.TrimSpace(req.BaseURL)
	req.APIKey = strings.TrimSpace(req.APIKey)
	req.CurrentModelID = strings.TrimSpace(req.CurrentModelID)
	if utf8.RuneCountInString(req.BaseURL) > maxURLLen {
		return req, fmt.Errorf("接口地址过长")
	}
	if req.BaseURL != "" {
		parsed, err := url.Parse(req.BaseURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return req, fmt.Errorf("接口地址无效")
		}
	}
	return req, nil
}

// normalizeModels 整理模型列表，丢掉空行并校正当前模型。
func normalizeModels(req SaveRequest) ([]ModelConfig, string, error) {
	// 1. 丢掉空行，校验窗口、思考等级和请求模型去重
	// 2. 缺少 ID 时用请求模型名补齐
	// 3. 当前模型 ID 无效时回落到第一条
	source := req.Models
	if len(source) > maxModels {
		return nil, "", fmt.Errorf("模型数量超出上限")
	}
	out := make([]ModelConfig, 0, len(source))
	seenModel := map[string]struct{}{}
	seenID := map[string]struct{}{}
	for _, item := range source {
		normalized, err := normalizeModelConfig(req.Provider, req.BaseURL, item)
		if err != nil {
			return nil, "", err
		}
		if normalized.Model == "" {
			continue
		}
		key := strings.ToLower(normalized.Model)
		if _, ok := seenModel[key]; ok {
			return nil, "", fmt.Errorf("请求模型重复")
		}
		seenModel[key] = struct{}{}
		if normalized.ID == "" {
			normalized.ID = normalized.Model
		}
		if _, ok := seenID[normalized.ID]; ok {
			normalized.ID = ids.New()
		}
		seenID[normalized.ID] = struct{}{}
		out = append(out, normalized)
	}
	currentID := strings.TrimSpace(req.CurrentModelID)
	if findModel(out, currentID) == nil && len(out) > 0 {
		currentID = out[0].ID
	}
	if len(out) == 0 {
		currentID = ""
	}
	return out, currentID, nil
}

func normalizeModelConfig(provider, baseURL string, item ModelConfig) (ModelConfig, error) {
	item.ID = strings.TrimSpace(item.ID)
	item.Model = strings.TrimSpace(item.Model)
	item.ModelName = strings.TrimSpace(item.ModelName)
	item.ThinkingLevel = strings.ToLower(strings.TrimSpace(item.ThinkingLevel))
	if utf8.RuneCountInString(item.Model) > maxModelLen {
		return item, fmt.Errorf("模型名称过长")
	}
	if utf8.RuneCountInString(item.ModelName) > maxModelLen {
		return item, fmt.Errorf("模型显示名过长")
	}
	if item.Model == "" {
		return item, nil
	}
	if item.ModelName == "" {
		item.ModelName = item.Model
	}
	if item.ContextWindow < 0 || item.ContextWindow > maxContextWindow {
		return item, fmt.Errorf("上下文窗口无效")
	}
	if item.ContextWindow > 0 && item.ContextWindow < minContextWindow {
		return item, fmt.Errorf("上下文窗口过小")
	}
	if item.ContextWindow == 0 {
		item.ContextWindow = defaultContextWindowFor(item.Model)
	}
	if item.ThinkingLevel == "" {
		item.ThinkingLevel = defaultThinkingLevel(provider, baseURL, item.Model)
	}
	if !validThinkingLevel(item.ThinkingLevel) {
		return item, fmt.Errorf("思考等级无效")
	}
	return item, nil
}

// fillModelDefaults 迁移旧单模型配置，并补齐每条模型的默认参数。
func fillModelDefaults(item storedConfig) storedConfig {
	// 1. 旧配置没有 models 时，把原来的单模型收成一条
	// 2. 给每条模型补显示名、窗口和思考等级
	// 3. 当前模型无效时回落到第一条，并同步运行时字段
	if len(item.Models) == 0 && strings.TrimSpace(item.Model) != "" {
		item.Models = []ModelConfig{{
			ID:            strings.TrimSpace(item.Model),
			Model:         item.Model,
			ModelName:     item.ModelName,
			ContextWindow: item.ContextWindow,
			ThinkingLevel: item.ThinkingLevel,
		}}
	}
	models := make([]ModelConfig, 0, len(item.Models))
	for _, model := range item.Models {
		normalized, err := normalizeModelConfig(item.Provider, item.BaseURL, model)
		if err != nil || normalized.Model == "" {
			continue
		}
		if normalized.ID == "" {
			normalized.ID = normalized.Model
		}
		models = append(models, normalized)
	}
	item.Models = models
	if findModel(item.Models, item.CurrentModelID) == nil && len(item.Models) > 0 {
		item.CurrentModelID = item.Models[0].ID
	}
	if len(item.Models) == 0 {
		item.CurrentModelID = ""
	}
	return applyCurrentModel(item)
}

// selectStoredModel 按对话指定的模型 ID 取出运行参数，未知 ID 回落到当前模型。
func selectStoredModel(item storedConfig, modelID string) (storedConfig, error) {
	item = fillModelDefaults(item)
	modelID = strings.TrimSpace(modelID)
	if modelID != "" {
		if hit := findModel(item.Models, modelID); hit != nil {
			item.CurrentModelID = hit.ID
		}
	}
	item = applyCurrentModel(item)
	if strings.TrimSpace(item.Model) == "" {
		return item, fmt.Errorf("请先在设置中配置模型和 API Key")
	}
	return item, nil
}

func applyCurrentModel(item storedConfig) storedConfig {
	hit := findModel(item.Models, item.CurrentModelID)
	if hit == nil {
		item.Model = ""
		item.ModelName = ""
		item.ContextWindow = 0
		item.ThinkingLevel = ""
		return item
	}
	item.Model = hit.Model
	item.ModelName = hit.ModelName
	item.ContextWindow = hit.ContextWindow
	item.ThinkingLevel = hit.ThinkingLevel
	return item
}

func findModel(models []ModelConfig, id string) *ModelConfig {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	for i := range models {
		if models[i].ID == id {
			return &models[i]
		}
	}
	return nil
}

func defaultContextWindowFor(model string) int {
	if isDeepSeekModel(model) {
		return deepseekContextWindow
	}
	return defaultContextWindow
}

func defaultThinkingLevel(provider, baseURL, model string) string {
	if isDeepSeekEndpoint(provider, baseURL, model) {
		return "high"
	}
	return "none"
}

func validThinkingLevel(level string) bool {
	switch level {
	case "none", "low", "high", "max":
		return true
	default:
		return false
	}
}

func isDeepSeekModel(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(lower, "deepseek")
}

func isDeepSeekEndpoint(provider, baseURL, model string) bool {
	if strings.Contains(strings.ToLower(baseURL), "deepseek.com") {
		return true
	}
	return isDeepSeekModel(model)
}

func normalizeMCP(item MCPServer) (MCPServer, error) {
	item.Name = strings.TrimSpace(item.Name)
	item.Transport = strings.TrimSpace(item.Transport)
	item.Command = strings.TrimSpace(item.Command)
	item.URL = strings.TrimSpace(item.URL)
	if item.Name == "" {
		return item, fmt.Errorf("MCP 名称不能为空")
	}
	if utf8.RuneCountInString(item.Name) > maxMCPNameLen {
		return item, fmt.Errorf("MCP 名称过长")
	}
	if item.Transport != "sse" {
		item.Transport = "stdio"
	}
	if item.Transport == "stdio" {
		if item.Enabled && item.Command == "" {
			return item, fmt.Errorf("MCP 命令不能为空")
		}
		if utf8.RuneCountInString(item.Command) > maxMCPCommandLen {
			return item, fmt.Errorf("MCP 命令过长")
		}
		if strings.ContainsAny(item.Command, "\n\r") {
			return item, fmt.Errorf("MCP 命令无效")
		}
	} else {
		if item.Enabled && item.URL == "" {
			return item, fmt.Errorf("MCP 地址不能为空")
		}
		if item.URL != "" {
			parsed, err := url.Parse(item.URL)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				return item, fmt.Errorf("MCP 地址无效")
			}
		}
	}
	args := make([]string, 0, len(item.Args))
	for _, arg := range item.Args {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		args = append(args, arg)
		if len(args) > maxMCPArgs {
			return item, fmt.Errorf("MCP 参数过多")
		}
	}
	item.Args = args
	env := map[string]string{}
	if item.Env != nil {
		if len(item.Env) > maxMCPEnv {
			return item, fmt.Errorf("MCP 环境变量过多")
		}
		for key, value := range item.Env {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			env[key] = value
		}
	}
	item.Env = env
	return item, nil
}
