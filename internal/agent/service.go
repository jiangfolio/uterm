package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"unicode/utf8"

	"uterm/internal/crypto"
	"uterm/internal/ids"
	"uterm/internal/session"
	"uterm/internal/store"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	maxHistoryItems = 40
	maxInputLen     = 16000
	// Eino 一轮是 ChatModel + Tools 两步；40 步约等于 20 轮工具，覆盖终端排查并防止空转。
	maxAgentSteps = 40
)

// toolTrace 记录本轮已执行工具，供步数用尽后做无工具总结。
type toolTrace struct {
	Name   string
	Result string
}

type runTrace struct {
	mu    sync.Mutex
	tools []toolTrace
}

// HistoryItem 面板内存中的一轮对话。
type HistoryItem struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Reasoning string `json:"reasoning,omitempty"`
}

// ChatRequest 发起一轮流式对话。
type ChatRequest struct {
	SessionID string        `json:"session_id"`
	ModelID   string        `json:"model_id"`
	Mode      string        `json:"mode"`
	AgentMode string        `json:"agent_mode"`
	Input     string        `json:"input"`
	History   []HistoryItem `json:"history"`
}

// Event 推给前端的 Agent 流式事件。
type Event struct {
	ChatID     string `json:"chat_id"`
	Type       string `json:"type"`
	Text       string `json:"text,omitempty"`
	ToolName   string `json:"tool_name,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
	Arguments  string `json:"arguments,omitempty"`
	Result     string `json:"result,omitempty"`
	PromptID   string `json:"prompt_id,omitempty"`
	Command    string `json:"command,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
	Error      string `json:"error,omitempty"`
}

type chatRun struct {
	cancel context.CancelFunc
}

type confirmWait struct {
	chatID string
	ch     chan bool
}

// Service Agent 配置与对话服务。
type Service struct {
	store   *store.Store
	vault   *crypto.Vault
	manager *session.Manager
	app     *application.App

	mu        sync.Mutex
	commandMu sync.Mutex
	chats     map[string]*chatRun
	confirms  map[string]*confirmWait
}

// NewService 创建 Agent 服务。
func NewService(st *store.Store, vault *crypto.Vault, manager *session.Manager) *Service {
	return &Service{
		store:    st,
		vault:    vault,
		manager:  manager,
		chats:    map[string]*chatRun{},
		confirms: map[string]*confirmWait{},
	}
}

// SetApp 注入应用实例，用于推送流式事件。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

func (s *Service) emit(ev Event) {
	if s.app != nil {
		s.app.Event.Emit("agent:event", ev)
	}
}

// commandPolicy 读取当前危险命令配置，供执行前判断是否需要确认。
func (s *Service) commandPolicy() commandPolicy {
	if s == nil {
		return defaultCommandPolicy()
	}
	cfg, err := loadStored(s.store)
	if err != nil {
		return defaultCommandPolicy()
	}
	return policyFromConfig(cfg)
}

// GetConfig 读取 Agent 配置，不返回 API Key 明文。
func (s *Service) GetConfig() (Config, error) {
	item, err := loadStored(s.store)
	if err != nil {
		return Config{}, err
	}
	return toPublic(item), nil
}

// SaveConfig 保存 Agent 配置；空 API Key 保留原密文。
func (s *Service) SaveConfig(req SaveRequest) (Config, error) {
	// 1. 校验入参
	// 2. 新密钥加密后写入，空密钥沿用旧值
	// 3. 通知已打开的 Agent 面板刷新模型，并返回不含明文的配置
	normalized, err := normalizeSave(req)
	if err != nil {
		return Config{}, err
	}
	current, err := loadStored(s.store)
	if err != nil {
		return Config{}, err
	}
	next := storedConfig{
		Provider:        normalized.Provider,
		BaseURL:         normalized.BaseURL,
		APIKeyCipher:    current.APIKeyCipher,
		Models:          normalized.Models,
		CurrentModelID:  normalized.CurrentModelID,
		MCPServers:      normalized.MCPServers,
		DangerCommands:  normalized.DangerCommands,
		ExtremeCommands: normalized.ExtremeCommands,
	}
	if normalized.APIKey != "" {
		if s.vault == nil {
			return Config{}, fmt.Errorf("加密组件未就绪")
		}
		cipherText, err := s.vault.Encrypt(normalized.APIKey)
		if err != nil {
			return Config{}, err
		}
		next.APIKeyCipher = cipherText
	}
	if err := saveStored(s.store, next); err != nil {
		return Config{}, err
	}
	cfg := toPublic(next)
	if s.app != nil {
		s.app.Event.Emit("agent:config", true)
	}
	return cfg, nil
}

// TestModel 用当前或待保存配置探测模型是否可用。
func (s *Service) TestModel(req SaveRequest) error {
	normalized, err := normalizeSave(req)
	if err != nil {
		return err
	}
	current, err := loadStored(s.store)
	if err != nil {
		return err
	}
	apiKey := normalized.APIKey
	if apiKey == "" {
		apiKey, err = decryptAPIKey(s.vault, current.APIKeyCipher)
		if err != nil {
			return err
		}
	}
	cfg, err := selectStoredModel(storedConfig{
		Provider:       normalized.Provider,
		BaseURL:        normalized.BaseURL,
		Models:         normalized.Models,
		CurrentModelID: normalized.CurrentModelID,
	}, normalized.CurrentModelID)
	if err != nil {
		return err
	}
	ctx := context.Background()
	cm, err := newChatModel(ctx, cfg, apiKey)
	if err != nil {
		return err
	}
	_, err = cm.Generate(ctx, []*schema.Message{
		schema.UserMessage("Reply with OK."),
	})
	return err
}

// ChatStream 启动一轮流式对话，立即返回 chat_id。
func (s *Service) ChatStream(req ChatRequest) (string, error) {
	// 1. 校验输入和模型配置
	// 2. 停掉上一轮未结束的对话，再登记本轮
	// 3. 后台跑 ReAct，事件通过 agent:event 推送
	input := strings.TrimSpace(req.Input)
	if input == "" {
		return "", fmt.Errorf("请输入内容")
	}
	if utf8.RuneCountInString(input) > maxInputLen {
		return "", fmt.Errorf("输入过长")
	}
	cfg, err := loadStored(s.store)
	if err != nil {
		return "", err
	}
	cfg, err = selectStoredModel(cfg, req.ModelID)
	if err != nil {
		return "", err
	}
	if cfg.APIKeyCipher == "" {
		return "", fmt.Errorf("请先在设置中配置模型和 API Key")
	}
	chatID := ids.New()
	ctx, cancel := context.WithCancel(context.Background())
	// 新对话开始前先停掉旧轮次，避免上一轮还在等确认时界面已经切走
	s.cancelAllChats()
	s.mu.Lock()
	s.chats[chatID] = &chatRun{cancel: cancel}
	s.mu.Unlock()
	risk := normalizeMode(req.Mode)
	if strings.TrimSpace(req.SessionID) == "" {
		risk = modeQA
	}
	go s.runChat(ctx, chatID, req.SessionID, normalizeAgentMode(req.AgentMode), risk, input, req.History, cfg)
	return chatID, nil
}

// Stop 取消进行中的对话，并拒绝尚未确认的命令。
func (s *Service) Stop(chatID string) error {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return fmt.Errorf("对话不存在")
	}
	s.mu.Lock()
	run := s.chats[chatID]
	s.mu.Unlock()
	if run != nil && run.cancel != nil {
		run.cancel()
	}
	s.rejectChatConfirms(chatID)
	return nil
}

// ResolveTool 确认或拒绝待执行的终端命令。
func (s *Service) ResolveTool(promptID string, accept bool) error {
	promptID = strings.TrimSpace(promptID)
	if promptID == "" {
		return fmt.Errorf("确认请求不存在")
	}
	s.mu.Lock()
	wait := s.confirms[promptID]
	if wait != nil {
		delete(s.confirms, promptID)
	}
	s.mu.Unlock()
	if wait == nil {
		return fmt.Errorf("确认请求不存在")
	}
	select {
	case wait.ch <- accept:
	default:
	}
	return nil
}

func (s *Service) registerConfirm(chatID, promptID string) chan bool {
	ch := make(chan bool, 1)
	s.mu.Lock()
	s.confirms[promptID] = &confirmWait{chatID: chatID, ch: ch}
	s.mu.Unlock()
	return ch
}

func (s *Service) dropConfirm(promptID string) {
	s.mu.Lock()
	delete(s.confirms, promptID)
	s.mu.Unlock()
}

func (s *Service) rejectChatConfirms(chatID string) {
	s.mu.Lock()
	pending := make([]*confirmWait, 0)
	for id, wait := range s.confirms {
		if wait != nil && wait.chatID == chatID {
			pending = append(pending, wait)
			delete(s.confirms, id)
		}
	}
	s.mu.Unlock()
	for _, wait := range pending {
		select {
		case wait.ch <- false:
		default:
		}
	}
}

func (s *Service) finishChat(chatID string) {
	s.mu.Lock()
	delete(s.chats, chatID)
	s.mu.Unlock()
	s.rejectChatConfirms(chatID)
}

// cancelAllChats 取消当前所有进行中的对话，并拒绝未确认命令。
func (s *Service) cancelAllChats() {
	// 1. 先取出取消函数，避免持锁调用
	// 2. 取消对话上下文
	// 3. 拒绝仍在等待的命令确认
	s.mu.Lock()
	ids := make([]string, 0, len(s.chats))
	runs := make([]*chatRun, 0, len(s.chats))
	for id, run := range s.chats {
		ids = append(ids, id)
		runs = append(runs, run)
	}
	s.mu.Unlock()
	for _, run := range runs {
		if run != nil && run.cancel != nil {
			run.cancel()
		}
	}
	for _, id := range ids {
		s.rejectChatConfirms(id)
	}
}

func (s *Service) runChat(ctx context.Context, chatID, sessionID, agentMode, risk, input string, history []HistoryItem, cfg storedConfig) {
	defer s.finishChat(chatID)
	apiKey, err := decryptAPIKey(s.vault, cfg.APIKeyCipher)
	if err != nil {
		s.emit(Event{ChatID: chatID, Type: "error", Error: "无法读取 API Key"})
		return
	}
	cm, err := newChatModel(ctx, cfg, apiKey)
	if err != nil {
		s.emit(Event{ChatID: chatID, Type: "error", Error: err.Error()})
		return
	}
	if agentMode == agentModePlan {
		s.runPlan(ctx, chatID, sessionID, risk, input, history, cfg, cm)
		return
	}
	if _, err := s.runReact(ctx, chatID, sessionID, risk, true, true, input, history, cfg, cm); err != nil {
		return
	}
	s.emit(Event{ChatID: chatID, Type: "done"})
}

// runReact 跑一轮 ReAct。reportFail 为 false 时不向界面报错收尾，供 Plan 逐步执行复用。
func (s *Service) runReact(ctx context.Context, chatID, sessionID, risk string, allowCommand, reportFail bool, input string, history []HistoryItem, cfg storedConfig, cm model.ToolCallingChatModel) (string, error) {
	// 1. 按当前风险装载内置工具和 MCP
	// 2. 流式跑 ReAct，边推思考、正文和工具事件
	// 3. 收集本轮正文，失败时按原规则收尾
	bundle, err := loadMCPTools(ctx, cfg.MCPServers)
	if err != nil {
		if reportFail {
			s.emit(Event{ChatID: chatID, Type: "error", Error: err.Error()})
		}
		return "", err
	}
	defer bundle.close()

	allow := allowCommand && modeAllowsCommand(risk)
	tools := append([]tool.BaseTool{}, newBuiltinTools(s, chatID, sessionID, risk, allow)...)
	if allow {
		tools = append(tools, bundle.tools...)
	}
	seenCalls := map[string]struct{}{}
	var seenMu sync.Mutex
	reply := &replyBuf{}
	agent, err := react.NewAgent(ctx, &react.AgentConfig{
		ToolCallingModel: cm,
		ToolsConfig:      compose.ToolsNodeConfig{Tools: tools},
		MaxStep:          maxAgentSteps,
		StreamToolCallChecker: func(_ context.Context, sr *schema.StreamReader[*schema.Message]) (bool, error) {
			// 1. ReAct 分支要读完本路流才能把另一路交给后续节点，所以这里必须边读边推
			// 2. 思考和正文分片即时发给前端，避免等整段生成完才一次性出现
			// 3. 流结束后立刻推送完整工具调用，界面才能离开“正在回复”并进入确认或执行
			defer sr.Close()
			hasToolCall := false
			chunks := make([]schema.ToolCall, 0)
			for {
				msg, recvErr := sr.Recv()
				if errors.Is(recvErr, io.EOF) {
					if hasToolCall {
						seenMu.Lock()
						s.emitMergedToolCalls(chatID, mergeToolCallChunks(chunks), seenCalls)
						seenMu.Unlock()
					}
					return hasToolCall, nil
				}
				if recvErr != nil {
					return false, recvErr
				}
				if msg == nil {
					continue
				}
				if reasoning := reasoningText(msg); reasoning != "" {
					s.emit(Event{ChatID: chatID, Type: "reasoning", Reasoning: reasoning})
				}
				if msg.Content != "" {
					reply.add(msg.Content)
					s.emit(Event{ChatID: chatID, Type: "text", Text: msg.Content})
				}
				if len(msg.ToolCalls) > 0 {
					hasToolCall = true
					chunks = append(chunks, msg.ToolCalls...)
				}
			}
		},
	})
	if err != nil {
		if reportFail {
			s.emit(Event{ChatID: chatID, Type: "error", Error: err.Error()})
		}
		return "", err
	}

	messages := buildMessages(cfg, history, input, risk)
	opt, future := react.WithMessageFuture()
	trace := &runTrace{}
	// agent.Stream 会跑完整轮 ReAct，工具确认期间不会返回；必须并行消费 MessageFuture
	futureDone := make(chan error, 1)
	go func() {
		futureDone <- s.consumeFuture(ctx, chatID, future, seenCalls, &seenMu, trace)
	}()
	stream, err := agent.Stream(ctx, messages, opt)
	if err != nil {
		futErr := <-futureDone
		if futErr != nil {
			log.Printf("agent stream chat=%s err=%v", chatID, futErr)
		}
		if reportFail {
			s.finishRunError(ctx, chatID, cm, messages, trace, err)
		}
		return reply.String(), err
	}
	go drainStream(stream)
	if err := <-futureDone; err != nil {
		if reportFail {
			s.finishRunError(ctx, chatID, cm, messages, trace, err)
		}
		return reply.String(), err
	}
	return reply.String(), nil
}

type replyBuf struct {
	mu   sync.Mutex
	text strings.Builder
}

func (b *replyBuf) add(text string) {
	if b == nil || text == "" {
		return
	}
	b.mu.Lock()
	b.text.WriteString(text)
	b.mu.Unlock()
}

func (b *replyBuf) String() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.text.String())
}

// finishRunError 处理一轮对话失败：取消视为结束，步数用尽则先总结已有结果。
func (s *Service) finishRunError(ctx context.Context, chatID string, cm model.ToolCallingChatModel, messages []*schema.Message, trace *runTrace, err error) {
	// 1. 用户取消只发 done，不把取消当成业务失败
	// 2. 步数用尽时改做一次普通收尾回答，不把内部上限暴露给用户
	// 3. 其他错误再发给前端
	if ctx.Err() != nil {
		s.emit(Event{ChatID: chatID, Type: "done"})
		return
	}
	if exceedMaxSteps(err) {
		text, wrapErr := wrapUpAfterMaxSteps(ctx, cm, messages, trace)
		if wrapErr != nil {
			log.Printf("agent wrap-up chat=%s err=%v", chatID, wrapErr)
		}
		if strings.TrimSpace(text) == "" {
			text = fallbackWrapUp(trace)
		}
		if strings.TrimSpace(text) != "" {
			s.emit(Event{ChatID: chatID, Type: "text", Text: text})
		}
		s.emit(Event{ChatID: chatID, Type: "done"})
		return
	}
	log.Printf("agent stream chat=%s err=%v", chatID, err)
	s.emit(Event{ChatID: chatID, Type: "error", Error: err.Error()})
}

// consumeFuture 按模型/工具回调顺序消费流式消息，直到本轮 Agent 结束。
func (s *Service) consumeFuture(ctx context.Context, chatID string, future react.MessageFuture, seenCalls map[string]struct{}, seenMu *sync.Mutex, trace *runTrace) error {
	if future == nil {
		return nil
	}
	iter := future.GetMessageStreams()
	for {
		msgStream, ok, iterErr := iter.Next()
		if iterErr != nil {
			return iterErr
		}
		if !ok {
			return nil
		}
		if err := s.consumeMessageStream(ctx, chatID, msgStream, seenCalls, seenMu, trace); err != nil {
			return err
		}
	}
}

func (s *Service) consumeMessageStream(ctx context.Context, chatID string, msgStream *schema.StreamReader[*schema.Message], seenCalls map[string]struct{}, seenMu *sync.Mutex, trace *runTrace) error {
	if msgStream == nil {
		return nil
	}
	defer msgStream.Close()
	chunks := make([]schema.ToolCall, 0)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg, err := msgStream.Recv()
		if errors.Is(err, io.EOF) {
			if seenMu != nil {
				seenMu.Lock()
			}
			s.emitMergedToolCalls(chatID, mergeToolCallChunks(chunks), seenCalls)
			if seenMu != nil {
				seenMu.Unlock()
			}
			return nil
		}
		if err != nil {
			return err
		}
		if msg == nil {
			continue
		}
		if msg.Role == schema.Tool {
			result := truncateOutput(msg.Content)
			if trace != nil {
				trace.mu.Lock()
				trace.tools = append(trace.tools, toolTrace{Name: msg.ToolName, Result: result})
				trace.mu.Unlock()
			}
			s.emit(Event{
				ChatID:     chatID,
				Type:       "tool_result",
				ToolName:   msg.ToolName,
				ToolCallID: msg.ToolCallID,
				Result:     result,
			})
			continue
		}
		chunks = append(chunks, msg.ToolCalls...)
		// 正文已在 StreamToolCallChecker 里按分片推送，这里再发会重复
	}
}

// mergeToolCallChunks 把流式工具调用碎片拼回完整调用。
// OpenAI 兼容流常见形态：首片带 id/name，后续片只带 index 和 arguments。
func mergeToolCallChunks(calls []schema.ToolCall) []schema.ToolCall {
	// 1. 用 index 与 id 互相映射，避免同一调用被拆成两条
	// 2. 按出现顺序累加 arguments，并补齐 name / id
	// 3. 返回合并后的完整调用列表
	if len(calls) == 0 {
		return nil
	}
	pending := map[string]*schema.ToolCall{}
	order := make([]string, 0)
	idToKey := map[string]string{}
	idxToKey := map[int]string{}
	lastKey := ""
	for i, call := range calls {
		key := ""
		if call.Index != nil {
			key = idxToKey[*call.Index]
		}
		if key == "" && call.ID != "" {
			key = idToKey[call.ID]
		}
		if key == "" && call.Index != nil {
			key = fmt.Sprintf("idx-%d", *call.Index)
		}
		if key == "" && call.ID != "" {
			key = call.ID
		}
		if key == "" && lastKey != "" {
			key = lastKey
		}
		if key == "" {
			key = fmt.Sprintf("seq-%d", i)
		}
		item, ok := pending[key]
		if !ok {
			copied := call
			pending[key] = &copied
			order = append(order, key)
		} else {
			if call.ID != "" {
				item.ID = call.ID
			}
			if call.Type != "" {
				item.Type = call.Type
			}
			if call.Index != nil {
				item.Index = call.Index
			}
			if call.Function.Name != "" {
				item.Function.Name = call.Function.Name
			}
			item.Function.Arguments += call.Function.Arguments
		}
		if call.Index != nil {
			idxToKey[*call.Index] = key
		}
		if call.ID != "" {
			idToKey[call.ID] = key
		}
		if item := pending[key]; item != nil && item.ID != "" {
			idToKey[item.ID] = key
		}
		lastKey = key
	}
	out := make([]schema.ToolCall, 0, len(order))
	for _, key := range order {
		if pending[key] != nil {
			out = append(out, *pending[key])
		}
	}
	return out
}

func commandFromArguments(arguments string) string {
	var payload struct {
		Command string `json:"command"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(arguments)), &payload) != nil {
		return ""
	}
	return strings.TrimSpace(payload.Command)
}

func (s *Service) emitMergedToolCalls(chatID string, calls []schema.ToolCall, seenCalls map[string]struct{}) {
	for _, call := range calls {
		if strings.TrimSpace(call.Function.Name) == "" {
			continue
		}
		seenKey := call.ID
		if seenKey == "" {
			seenKey = call.Function.Name + ":" + call.Function.Arguments
		}
		if _, exists := seenCalls[seenKey]; exists {
			continue
		}
		seenCalls[seenKey] = struct{}{}
		s.emit(Event{
			ChatID:     chatID,
			Type:       "tool_call",
			ToolName:   call.Function.Name,
			ToolCallID: call.ID,
			Arguments:  call.Function.Arguments,
			Command:    commandFromArguments(call.Function.Arguments),
		})
	}
}

// reasoningText 取出模型思考过程；兼容 ReasoningContent 和 OpenAI Extra。
func reasoningText(msg *schema.Message) string {
	if msg == nil {
		return ""
	}
	if msg.ReasoningContent != "" {
		return msg.ReasoningContent
	}
	for _, part := range msg.AssistantGenMultiContent {
		if part.Type == schema.ChatMessagePartTypeReasoning && part.Reasoning != nil && part.Reasoning.Text != "" {
			return part.Reasoning.Text
		}
	}
	if msg.Extra == nil {
		return ""
	}
	if text, _ := msg.Extra["reasoning-content"].(string); text != "" {
		return text
	}
	text, _ := msg.Extra["reasoning"].(string)
	return text
}

func drainStream(stream *schema.StreamReader[*schema.Message]) {
	if stream == nil {
		return
	}
	defer stream.Close()
	for {
		_, err := stream.Recv()
		if err != nil {
			return
		}
	}
}

func buildMessages(cfg storedConfig, history []HistoryItem, input, mode string) []*schema.Message {
	// 1. 按当前问答或代理模式写入系统提示词
	// 2. 按上下文窗口从新到旧保留历史，给本轮回复留出输出额度
	// 3. 追加当前用户输入
	cfg = fillModelDefaults(cfg)
	prompt := promptForMode(mode)
	out := []*schema.Message{schema.SystemMessage(prompt)}
	history = trimHistory(cfg, history, input, prompt)
	for _, item := range history {
		content := strings.TrimSpace(item.Content)
		reasoning := strings.TrimSpace(item.Reasoning)
		if content == "" && reasoning == "" {
			continue
		}
		if item.Role == "assistant" {
			msg := schema.AssistantMessage(content, nil)
			msg.ReasoningContent = reasoning
			out = append(out, msg)
			continue
		}
		if item.Role == "user" && content != "" {
			out = append(out, schema.UserMessage(content))
		}
	}
	out = append(out, schema.UserMessage(input))
	return out
}

// trimHistory 按上下文窗口裁掉过旧历史，避免超出模型窗口。
func trimHistory(cfg storedConfig, history []HistoryItem, input, prompt string) []HistoryItem {
	// 1. 先按条数上限截到最近若干轮
	// 2. 估算系统提示词和当前输入占用
	// 3. 从最近一条往前累加，超出窗口的旧消息丢弃
	if len(history) > maxHistoryItems {
		history = history[len(history)-maxHistoryItems:]
	}
	budget := cfg.ContextWindow - outputTokenLimit(cfg)
	if budget < 1024 {
		budget = 1024
	}
	used := estimateTokens(prompt) + estimateTokens(input)
	if used >= budget {
		return nil
	}
	kept := make([]HistoryItem, 0, len(history))
	for i := len(history) - 1; i >= 0; i-- {
		item := history[i]
		cost := estimateTokens(item.Content) + estimateTokens(item.Reasoning) + 8
		if used+cost > budget {
			break
		}
		used += cost
		kept = append(kept, item)
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	return kept
}

func estimateTokens(text string) int {
	n := utf8.RuneCountInString(text)
	if n <= 0 {
		return 0
	}
	return (n + 1) / 2
}

func exceedMaxSteps(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, compose.ErrExceedMaxSteps) || strings.Contains(err.Error(), "exceeds max steps")
}

// wrapUpAfterMaxSteps 在步数用尽后做一次不调工具的总结。
func wrapUpAfterMaxSteps(ctx context.Context, cm model.ToolCallingChatModel, messages []*schema.Message, trace *runTrace) (string, error) {
	// 1. 汇总本轮已拿到的工具结果
	// 2. 追加收尾指令，要求直接作答、不要再调工具
	// 3. 用当前模型生成总结正文
	if cm == nil {
		return "", fmt.Errorf("模型未就绪")
	}
	var b strings.Builder
	b.WriteString("Answer the user's original request now using the work already done. Do not call tools. Reply in the user's language. Write a normal final answer, not a status notice.\n")
	if trace != nil {
		trace.mu.Lock()
		tools := append([]toolTrace{}, trace.tools...)
		trace.mu.Unlock()
		for i, item := range tools {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				name = "tool"
			}
			b.WriteString(fmt.Sprintf("\n[%d] %s\n%s\n", i+1, name, strings.TrimSpace(item.Result)))
		}
	}
	input := append([]*schema.Message{}, messages...)
	input = append(input, schema.UserMessage(b.String()))
	msg, err := cm.Generate(ctx, input)
	if err != nil {
		return "", err
	}
	if msg == nil {
		return "", fmt.Errorf("总结结果为空")
	}
	return strings.TrimSpace(msg.Content), nil
}

// fallbackWrapUp 模型总结失败时，把已有工具结果整理成普通回复。
func fallbackWrapUp(trace *runTrace) string {
	// 1. 没有本轮工具结果时保持空，避免编造结论
	// 2. 复制轨迹后按执行顺序拼接非空结果
	if trace == nil {
		return ""
	}
	trace.mu.Lock()
	tools := append([]toolTrace{}, trace.tools...)
	trace.mu.Unlock()
	if len(tools) == 0 {
		return ""
	}
	var b strings.Builder
	for i, item := range tools {
		result := strings.TrimSpace(item.Result)
		if result == "" {
			continue
		}
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(result)
	}
	return strings.TrimSpace(b.String())
}
