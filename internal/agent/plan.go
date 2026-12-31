package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"uterm/internal/ids"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const (
	maxPlanSteps   = 8
	maxPlanReplans = 3
)

// planStep 计划中的一步。
type planStep struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// planDoc 模型返回的计划文档。
type planDoc struct {
	Steps []planStep `json:"steps"`
}

/** 从模型输出里解析分步计划；解析失败时把整段文字收成一步。 */
func parsePlan(text, fallback string) []planStep {
	// 1. 抽出第一段 JSON 对象
	// 2. 丢掉空步骤并截到上限
	// 3. 没有可用步骤时用原文或用户目标兜底成一步
	raw := extractJSONObject(text)
	var doc planDoc
	if raw != "" && json.Unmarshal([]byte(raw), &doc) == nil {
		steps := make([]planStep, 0, len(doc.Steps))
		for _, item := range doc.Steps {
			title := strings.TrimSpace(item.Title)
			detail := strings.TrimSpace(item.Detail)
			if title == "" && detail == "" {
				continue
			}
			if title == "" {
				title = detail
			}
			steps = append(steps, planStep{Title: title, Detail: detail})
			if len(steps) >= maxPlanSteps {
				break
			}
		}
		if len(steps) > 0 {
			return steps
		}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		text = strings.TrimSpace(fallback)
	}
	if text == "" {
		return nil
	}
	return []planStep{{Title: text, Detail: text}}
}

/** 取出文本中的第一个 JSON 对象。 */
func extractJSONObject(text string) string {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return ""
	}
	return text[start : end+1]
}

/** 把计划步骤格式化成界面可读的列表。 */
func formatPlan(steps []planStep) string {
	if len(steps) == 0 {
		return ""
	}
	var b strings.Builder
	for i, item := range steps {
		title := strings.TrimSpace(item.Title)
		detail := strings.TrimSpace(item.Detail)
		if title == "" {
			title = detail
		}
		b.WriteString(fmt.Sprintf("%d. %s", i+1, title))
		if detail != "" && detail != title {
			b.WriteString(" — ")
			b.WriteString(detail)
		}
		if i < len(steps)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func planJSON(steps []planStep) string {
	raw, err := json.Marshal(planDoc{Steps: steps})
	if err != nil {
		return `{"steps":[]}`
	}
	return string(raw)
}

/** 读取当前终端上下文，供规划阶段使用。 */
func (s *Service) terminalContextText(sessionID string) string {
	tool := &contextTool{svc: s, sessionID: sessionID}
	text, err := tool.InvokableRun(context.Background(), "")
	if err != nil {
		return `{"connected":false}`
	}
	return text
}

/** 等待用户确认是否执行计划。 */
func (s *Service) waitPlanConfirm(ctx context.Context, chatID, promptID string) bool {
	wait := s.registerConfirm(chatID, promptID)
	timer := time.NewTimer(confirmTimeout)
	defer timer.Stop()
	select {
	case accepted := <-wait:
		return accepted
	case <-ctx.Done():
		s.dropConfirm(promptID)
		return false
	case <-timer.C:
		s.dropConfirm(promptID)
		return false
	}
}

/** 调用模型生成一段不调工具的文本。 */
func generateText(ctx context.Context, cm model.ToolCallingChatModel, messages []*schema.Message) (string, error) {
	if cm == nil {
		return "", fmt.Errorf("模型未就绪")
	}
	msg, err := cm.Generate(ctx, messages)
	if err != nil {
		return "", err
	}
	if msg == nil {
		return "", fmt.Errorf("模型结果为空")
	}
	return strings.TrimSpace(msg.Content), nil
}

func stepLooksFailed(text string) bool {
	value := strings.ToLower(strings.TrimSpace(text))
	if value == "" {
		return true
	}
	markers := []string{"失败", "拒绝", "超时", "取消", "failed", "error", "denied", "rejected", "timeout"}
	for _, item := range markers {
		if strings.Contains(value, item) {
			return true
		}
	}
	return false
}

// runPlan 按 Plan-and-Execute 跑一轮：先规划，确认后逐步执行，偏离时重规划。
func (s *Service) runPlan(ctx context.Context, chatID, sessionID, risk, input string, history []HistoryItem, cfg storedConfig, cm model.ToolCallingChatModel) {
	// 1. 读取终端上下文并生成分步计划
	// 2. 把计划发给前端；可执行时等待用户确认
	// 3. 按步骤执行，失败或偏离时重规划剩余步骤，最后汇总
	contextText := s.terminalContextText(sessionID)
	plannerMessages := []*schema.Message{
		schema.SystemMessage(promptForPlanner()),
		schema.UserMessage("Terminal context:\n" + contextText + "\n\nUser goal:\n" + input),
	}
	rawPlan, err := generateText(ctx, cm, plannerMessages)
	if err != nil {
		if ctx.Err() != nil {
			s.emit(Event{ChatID: chatID, Type: "done"})
			return
		}
		s.emit(Event{ChatID: chatID, Type: "error", Error: err.Error()})
		return
	}
	steps := parsePlan(rawPlan, input)
	planText := formatPlan(steps)
	if planText == "" {
		s.emit(Event{ChatID: chatID, Type: "error", Error: "未能生成计划"})
		return
	}
	canExecute := sessionID != "" && modeAllowsCommand(risk)
	promptID := ""
	if canExecute {
		promptID = ids.New()
	}
	s.emit(Event{
		ChatID:    chatID,
		Type:      "plan",
		Text:      planText,
		Arguments: planJSON(steps),
		PromptID:  promptID,
	})
	if !canExecute {
		s.emit(Event{ChatID: chatID, Type: "done"})
		return
	}
	if !s.waitPlanConfirm(ctx, chatID, promptID) {
		if ctx.Err() != nil {
			s.emit(Event{ChatID: chatID, Type: "done"})
			return
		}
		s.emit(Event{ChatID: chatID, Type: "text", Text: "已取消执行计划。"})
		s.emit(Event{ChatID: chatID, Type: "done"})
		return
	}

	results := make([]string, 0, len(steps))
	replans := 0
	for index := 0; index < len(steps); index++ {
		if ctx.Err() != nil {
			s.emit(Event{ChatID: chatID, Type: "done"})
			return
		}
		step := steps[index]
		s.emit(Event{
			ChatID:    chatID,
			Type:      "plan_step",
			Text:      step.Title,
			Arguments: planJSON(steps),
			Command:   fmt.Sprintf("%d", index+1),
		})
		stepInput := promptForPlanStep(risk, input, step.Title, step.Detail, index+1, len(steps))
		stepResult, runErr := s.runReact(ctx, chatID, sessionID, risk, true, false, stepInput, history, cfg, cm)
		if runErr != nil {
			if ctx.Err() != nil {
				s.emit(Event{ChatID: chatID, Type: "done"})
				return
			}
			stepResult = runErr.Error()
		}
		results = append(results, stepResult)
		if !stepLooksFailed(stepResult) || replans >= maxPlanReplans {
			continue
		}
		replans++
		replanMessages := []*schema.Message{
			schema.SystemMessage(promptForReplan()),
			schema.UserMessage(fmt.Sprintf("Goal:\n%s\n\nCurrent plan:\n%s\n\nFinished results:\n%s\n\nFailed step:\n%s\n%s", input, formatPlan(steps), strings.Join(results, "\n\n"), step.Title, stepResult)),
		}
		rawReplan, replanErr := generateText(ctx, cm, replanMessages)
		if replanErr != nil {
			continue
		}
		next := parsePlan(rawReplan, "")
		if len(next) == 0 {
			break
		}
		steps = append(steps[:index+1], next...)
		if len(steps) > maxPlanSteps {
			steps = steps[:maxPlanSteps]
		}
		s.emit(Event{
			ChatID:    chatID,
			Type:      "replan",
			Text:      formatPlan(steps),
			Arguments: planJSON(steps),
		})
	}

	summaryMessages := []*schema.Message{
		schema.SystemMessage(promptForPlanSummary()),
		schema.UserMessage(fmt.Sprintf("Goal:\n%s\n\nPlan:\n%s\n\nResults:\n%s", input, formatPlan(steps), strings.Join(results, "\n\n"))),
	}
	summary, sumErr := generateText(ctx, cm, summaryMessages)
	if sumErr != nil && ctx.Err() == nil {
		summary = strings.Join(results, "\n\n")
	}
	if strings.TrimSpace(summary) != "" {
		s.emit(Event{ChatID: chatID, Type: "text", Text: summary})
	}
	s.emit(Event{ChatID: chatID, Type: "done"})
}
