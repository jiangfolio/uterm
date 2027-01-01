package monitor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"uterm/internal/collector"
	"uterm/internal/version"
)

func TestAgentVersionMatchesClient(t *testing.T) {
	if AgentVersion != version.Current || AgentVersion != collector.Version() {
		t.Fatalf("agent %q collector %q client %q", AgentVersion, collector.Version(), version.Current)
	}
}

func TestCSVHeaderAndWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.csv")
	row := sampleCSVRow("local", "host", "", 3, "2027-01-01T00:00:00Z", 1.5, 2.5, 0.1, 40, 10, 20, 1, 2, 3, 4)
	if err := WriteCSV(path, [][]string{row}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, col := range csvHeader() {
		if !strings.Contains(text, col) {
			t.Fatalf("missing column %s in %s", col, text)
		}
	}
}

func TestAgentFileName(t *testing.T) {
	name, err := agentFileName("x86_64")
	if err != nil || name != "uterm-agent-linux-amd64" {
		t.Fatalf("amd64 name = %s %v", name, err)
	}
	name, err = agentFileName("aarch64")
	if err != nil || name != "uterm-agent-linux-arm64" {
		t.Fatalf("arm64 name = %s %v", name, err)
	}
}

func TestFlattenSample(t *testing.T) {
	rows := flattenSample("local", collector.Sample{
		Seq:         7,
		CollectedAt: "2027-01-01T00:00:00Z",
		Payload: collector.Snapshot{
			Host:       collector.HostMetrics{CPUPercent: 9},
			Containers: []collector.ContainerMetrics{{Name: "web", CPUPercent: 3, Load: 0.03, NetRx: 10, NetTx: 20}},
			Processes:  []collector.ProcessMetrics{{PID: 1, Name: "init", CPUPercent: 1, Load: 0.01, NetRecv: 4, NetSent: 5}},
		},
	})
	if len(rows) != 3 || rows[0].Kind != "host" || rows[1].Kind != "container" || rows[2].Kind != "process" {
		t.Fatalf("flatten rows = %+v", rows)
	}
	if rows[1].Load1 != 0.03 || rows[1].NetRecv != 10 || rows[1].NetSent != 20 {
		t.Fatalf("container telemetry = %+v", rows[1])
	}
	if rows[2].Load1 != 0.01 || rows[2].NetRecv != 4 || rows[2].NetSent != 5 {
		t.Fatalf("process telemetry = %+v", rows[2])
	}
}

func TestFilterCollectedSelectedOnly(t *testing.T) {
	rows := flattenSample("local", collector.Sample{
		Seq:         8,
		CollectedAt: "2027-01-01T00:00:00Z",
		Payload: collector.Snapshot{
			Host: collector.HostMetrics{CPUPercent: 9},
			Containers: []collector.ContainerMetrics{
				{Name: "mysql", CPUPercent: 3},
				{Name: "redis", CPUPercent: 2},
			},
			Processes: []collector.ProcessMetrics{
				{PID: 11, Name: "mysqld", CPUPercent: 4},
				{PID: 12, Name: "nginx", CPUPercent: 1},
			},
		},
	})
	got := filterCollected(rows, collector.Options{
		CollectDocker:  true,
		CollectProcess: true,
		ContainerNames: []string{"mysql"},
		ProcessNames:   []string{"mysqld"},
	})
	if len(got) != 3 || got[1].Name != "mysql" || got[2].Name != "11:mysqld" {
		t.Fatalf("filtered rows = %+v", got)
	}
}

func TestManualInstallCommands(t *testing.T) {
	text := manualInstallCommands()
	for _, want := range []string{`$HOME/.uterm/bin/uterm-agent`, "start --interval 5", "status"} {
		if !strings.Contains(text, want) {
			t.Fatalf("commands missing %q in %s", want, text)
		}
	}
}

func TestValidRemoteHome(t *testing.T) {
	if home, ok := validRemoteHome(" /root \n"); !ok || home != "/root" {
		t.Fatalf("home = %q ok=%v", home, ok)
	}
	if _, ok := validRemoteHome(""); ok {
		t.Fatal("empty home must be rejected")
	}
	if _, ok := validRemoteHome("root"); ok {
		t.Fatal("relative home must be rejected")
	}
	if _, ok := validRemoteHome("/root/../etc"); ok {
		t.Fatal("home with .. must be rejected")
	}
}
