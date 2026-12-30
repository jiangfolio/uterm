package agent

import (
	"errors"
	"fmt"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

func TestExceedMaxStepsRecognizesGraphLimit(t *testing.T) {
	if !exceedMaxSteps(compose.ErrExceedMaxSteps) {
		t.Fatal("want exceed max steps")
	}
	if !exceedMaxSteps(fmt.Errorf("[GraphRunError] exceeds max steps")) {
		t.Fatal("want wrapped exceed max steps")
	}
	if exceedMaxSteps(errors.New("other")) {
		t.Fatal("did not expect other error")
	}
}

// TestFallbackWrapUpJoinsToolResults 总结失败时把已有工具结果拼成普通回复。
func TestFallbackWrapUpJoinsToolResults(t *testing.T) {
	got := fallbackWrapUp(&runTrace{tools: []toolTrace{
		{Name: "run_terminal_command", Result: "login ok"},
		{Name: "get_terminal_context", Result: "connected"},
	}})
	if got != "login ok\n\nconnected" {
		t.Fatalf("fallback = %q", got)
	}
}

func TestMergeToolCallChunksJoinsIndexOnlyDeltas(t *testing.T) {
	idx := 0
	got := mergeToolCallChunks([]schema.ToolCall{
		{Index: &idx, ID: "call_1", Function: schema.FunctionCall{Name: "run_terminal_command"}},
		{Index: &idx, Function: schema.FunctionCall{Arguments: `{"command":"`}},
		{Index: &idx, Function: schema.FunctionCall{Arguments: `ping 127.0.0.1"}`}},
	})
	if len(got) != 1 {
		t.Fatalf("want 1 merged call, got %d", len(got))
	}
	if got[0].ID != "call_1" || got[0].Function.Name != "run_terminal_command" {
		t.Fatalf("merged identity = %+v", got[0])
	}
	if got[0].Function.Arguments != `{"command":"ping 127.0.0.1"}` {
		t.Fatalf("merged arguments = %q", got[0].Function.Arguments)
	}
	if commandFromArguments(got[0].Function.Arguments) != "ping 127.0.0.1" {
		t.Fatalf("command = %q", commandFromArguments(got[0].Function.Arguments))
	}
}
