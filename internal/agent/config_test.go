package agent

import (
	"strings"
	"testing"
)

// TestNormalizeSaveFillsModelDefaults 空窗口和思考等级按 DeepSeek 默认补齐。
func TestNormalizeSaveFillsModelDefaults(t *testing.T) {
	got, err := normalizeSave(SaveRequest{
		Provider: "openai",
		BaseURL:  "https://api.deepseek.com",
		Models:   []ModelConfig{{Model: "deepseek-flash"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Models) != 1 {
		t.Fatalf("models = %d", len(got.Models))
	}
	if got.Models[0].ModelName != "deepseek-flash" {
		t.Fatalf("model_name = %q", got.Models[0].ModelName)
	}
	if got.Models[0].ContextWindow != deepseekContextWindow {
		t.Fatalf("context_window = %d", got.Models[0].ContextWindow)
	}
	if got.Models[0].ThinkingLevel != "high" {
		t.Fatalf("thinking_level = %q", got.Models[0].ThinkingLevel)
	}
}

// TestNormalizeSaveRejectsBadThinkingLevel 非法思考等级直接拒绝。
func TestNormalizeSaveRejectsBadThinkingLevel(t *testing.T) {
	_, err := normalizeSave(SaveRequest{
		Models: []ModelConfig{{
			Model:         "gpt-4.1",
			ThinkingLevel: "ultra",
		}},
	})
	if err == nil {
		t.Fatal("want invalid thinking level")
	}
}

// TestParseModelListReadsDeepSeekMeta 列表接口带回显示名、窗口和思考等级。
func TestParseModelListReadsDeepSeekMeta(t *testing.T) {
	got, err := parseModelList([]byte(`{"data":[{"id":"deepseek-flash","name":"DeepSeek-V4.1-Flash","context_window":1048576,"max_output_tokens":393216,"effort":{"supported_levels":["low","high","max"],"default_level":"high"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0].Name != "DeepSeek-V4.1-Flash" || got[0].ContextWindow != 1048576 {
		t.Fatalf("meta = %+v", got[0])
	}
	if got[0].DefaultThinking != "high" || len(got[0].ThinkingLevels) != 3 {
		t.Fatalf("thinking = %+v", got[0])
	}
}

// TestTrimHistoryKeepsNewestWithinWindow 窗口不够时丢掉更早的历史。
func TestTrimHistoryKeepsNewestWithinWindow(t *testing.T) {
	cfg := storedConfig{ContextWindow: 4096, ThinkingLevel: "none"}
	history := []HistoryItem{
		{Role: "user", Content: strings.Repeat("旧", 8000)},
		{Role: "assistant", Content: "旧回复"},
		{Role: "user", Content: "新问题"},
		{Role: "assistant", Content: "新回复"},
	}
	got := trimHistory(cfg, history, "继续", defaultSystemPrompt)
	if len(got) == 0 || got[len(got)-1].Content != "新回复" {
		t.Fatalf("kept = %+v", got)
	}
	if got[0].Content == history[0].Content {
		t.Fatal("did not drop old history")
	}
}

// TestFillModelDefaultsMigratesLegacyModel 旧单模型配置会迁成模型列表。
func TestFillModelDefaultsMigratesLegacyModel(t *testing.T) {
	got := fillModelDefaults(storedConfig{
		Provider:      "openai",
		BaseURL:       "https://api.deepseek.com",
		Model:         "deepseek-flash",
		ModelName:     "DeepSeek-V4.1-Flash",
		ContextWindow: 1048576,
		ThinkingLevel: "high",
	})
	if len(got.Models) != 1 || got.Models[0].Model != "deepseek-flash" {
		t.Fatalf("models = %+v", got.Models)
	}
	if got.CurrentModelID == "" || got.CurrentModelID != got.Models[0].ID {
		t.Fatalf("current = %q", got.CurrentModelID)
	}
}

// TestSelectStoredModelFallsBackUnknownID 未知模型 ID 回落到当前模型。
func TestSelectStoredModelFallsBackUnknownID(t *testing.T) {
	item := fillModelDefaults(storedConfig{
		Models: []ModelConfig{
			{ID: "m1", Model: "deepseek-flash", ModelName: "Flash", ContextWindow: 1048576, ThinkingLevel: "high"},
			{ID: "m2", Model: "deepseek-v4-pro", ModelName: "Pro", ContextWindow: 1048576, ThinkingLevel: "max"},
		},
		CurrentModelID: "m2",
	})
	got, err := selectStoredModel(item, "missing")
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "deepseek-v4-pro" || got.ThinkingLevel != "max" {
		t.Fatalf("selected = %+v", got)
	}
	got, err = selectStoredModel(item, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "deepseek-flash" || got.ThinkingLevel != "high" {
		t.Fatalf("picked = %+v", got)
	}
}
