package agent

import "testing"

func TestParsePlan(t *testing.T) {
	steps := parsePlan("```json\n{\"steps\":[{\"title\":\"查看磁盘\",\"detail\":\"df -h\"},{\"title\":\"找出大目录\",\"detail\":\"du\"}]}\n```", "fallback")
	if len(steps) != 2 || steps[0].Title != "查看磁盘" {
		t.Fatalf("unexpected steps: %#v", steps)
	}
	fallback := parsePlan("not json", "检查端口")
	if len(fallback) != 1 || fallback[0].Title != "not json" {
		t.Fatalf("unexpected fallback: %#v", fallback)
	}
}

func TestFormatPlan(t *testing.T) {
	text := formatPlan([]planStep{{Title: "检查", Detail: "df -h"}, {Title: "汇总", Detail: "汇总"}})
	if text != "1. 检查 — df -h\n2. 汇总" {
		t.Fatalf("got %q", text)
	}
}

func TestStepLooksFailed(t *testing.T) {
	if !stepLooksFailed("命令执行失败: timeout") {
		t.Fatal("failed command should count as failed")
	}
	if stepLooksFailed("磁盘剩余 40%") {
		t.Fatal("normal result should not count as failed")
	}
}
