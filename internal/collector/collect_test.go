package collector

import (
	"os"
	"testing"
	"time"

	"uterm/internal/version"

	"github.com/moby/moby/api/types/container"
	"github.com/shirou/gopsutil/v4/process"
)

func TestAgentVersionMatchesClient(t *testing.T) {
	if Version() != version.Current {
		t.Fatalf("agent version %q != client %q", Version(), version.Current)
	}
}

func TestOptionsNormalize(t *testing.T) {
	opt := Options{IntervalSec: 1, RetainHours: 0, ProcessTop: 99, ProcessNames: []string{" Nginx ", "nginx", ""}}.Normalize()
	if opt.IntervalSec != 5 || opt.RetainHours != 24 || opt.ProcessTop != 30 {
		t.Fatalf("normalized = %+v", opt)
	}
	if len(opt.ProcessNames) != 1 || opt.ProcessNames[0] != "Nginx" {
		t.Fatalf("names = %+v", opt.ProcessNames)
	}
}

func TestNameAllowedSelectedOnly(t *testing.T) {
	if !nameAllowed("mysql", nil) || !nameAllowed("/acoj-mysql", []string{"acoj-mysql"}) {
		t.Fatal("empty allow list or slash-prefixed container should match")
	}
	if nameAllowed("redis", []string{"mysql"}) {
		t.Fatal("unselected name must be rejected")
	}
}

func TestParseOptionsKeepsDefaults(t *testing.T) {
	opt := ParseOptions([]byte(`{"interval_sec":10}`))
	if opt.IntervalSec != 10 || !opt.CollectDocker || !opt.CollectProcess || opt.ProcessTop != 8 {
		t.Fatalf("parsed = %+v", opt)
	}
	off := ParseOptions([]byte(`{"collect_docker":false,"collect_process":false}`))
	if off.CollectDocker || off.CollectProcess {
		t.Fatalf("explicit false lost: %+v", off)
	}
}

func TestCPUPercent(t *testing.T) {
	prev := containerCPUPrev{
		stats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 100},
			SystemUsage: 1000,
			OnlineCPUs:  2,
		},
	}
	cur := container.StatsResponse{
		CPUStats: container.CPUStats{
			CPUUsage:    container.CPUUsage{TotalUsage: 200},
			SystemUsage: 2000,
			OnlineCPUs:  2,
		},
	}
	got := cpuPercent(prev, cur)
	if got <= 0 {
		t.Fatalf("cpuPercent = %v", got)
	}
}

func TestCPUPercentCgroupV2Fallback(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	prev := containerCPUPrev{
		stats: container.CPUStats{CPUUsage: container.CPUUsage{TotalUsage: 1_000_000_000}},
		read:  start,
	}
	cur := container.StatsResponse{
		Read: start.Add(time.Second),
		CPUStats: container.CPUStats{
			CPUUsage:   container.CPUUsage{TotalUsage: 2_000_000_000},
			OnlineCPUs: 2,
		},
	}
	got := cpuPercent(prev, cur)
	if got < 99 || got > 101 {
		t.Fatalf("cgroup v2 cpuPercent = %v", got)
	}
}

func TestProcessNetBytesCurrent(t *testing.T) {
	pid := int32(os.Getpid())
	proc, err := process.NewProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	ioStat, err := proc.IOCounters()
	if err != nil || ioStat == nil {
		t.Fatalf("io counters: %v", err)
	}
	recv, sent := processNetBytes(pid, ioStat.ReadBytes, ioStat.WriteBytes)
	if recv == 0 && sent == 0 {
		t.Fatalf("current process net bytes empty: recv=%d sent=%d io=%+v", recv, sent, ioStat)
	}
}

func TestLastErrorRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := WriteLastError("无法读取内存指标"); err != nil {
		t.Fatal(err)
	}
	if got := ReadLastError(); got != "无法读取内存指标" {
		t.Fatalf("last error = %q", got)
	}
	if err := WriteLastError(""); err != nil {
		t.Fatal(err)
	}
	if got := ReadLastError(); got != "" {
		t.Fatalf("cleared last error = %q", got)
	}
}

func TestFileInodeChangesAfterReplace(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/metrics.db"
	db, err := OpenDB(path)
	if err != nil {
		t.Fatal(err)
	}
	ino, ok := FileInode(path)
	if !ok || ino == 0 {
		t.Fatal("expected inode for opened db")
	}
	_ = db.Close()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, exists := FileInode(path); exists {
		t.Fatal("removed db should have no inode")
	}
	db, err = OpenDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	next, ok := FileInode(path)
	if !ok || next == 0 || next == ino {
		t.Fatalf("replaced db inode = %d old = %d", next, ino)
	}
}

func TestAgentStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	db, err := OpenDB(dir + "/metrics.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seq, err := db.Insert(Snapshot{CollectedAt: "2027-01-01T00:00:00Z", Host: HostMetrics{CPUPercent: 12}})
	if err != nil {
		t.Fatal(err)
	}
	list, err := db.After(0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Seq != seq || list[0].Payload.Host.CPUPercent != 12 {
		t.Fatalf("unexpected samples: %+v", list)
	}
}
