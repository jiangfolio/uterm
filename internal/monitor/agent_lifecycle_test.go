package monitor

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"uterm/internal/collector"
)

func TestAgentLifecycleOnlyStopsOnCommand(t *testing.T) {
	bin := filepath.Join("agents", "uterm-agent-linux-amd64")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("agent binary missing")
	}
	home := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "HOME="+home)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s %v", args, out, err)
		}
		return string(out)
	}
	run("start", "--interval", "2")
	time.Sleep(300 * time.Millisecond)
	var status collector.Status
	if err := json.Unmarshal([]byte(run("status")), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Running {
		t.Fatal("agent should keep running until stop command")
	}
	time.Sleep(2200 * time.Millisecond)
	if err := json.Unmarshal([]byte(run("status")), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Running || status.LastSeq < 1 {
		t.Fatalf("agent should continue collecting, status=%+v", status)
	}
	run("stop")
	if err := json.Unmarshal([]byte(run("status")), &status); err != nil {
		t.Fatal(err)
	}
	if status.Running {
		t.Fatal("agent should stop only after stop command")
	}
}
