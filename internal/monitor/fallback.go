package monitor

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"time"

	"uterm/internal/collector"

	"golang.org/x/crypto/ssh"
)

// snapshotProc 在尚未安装 Agent 时，经 SSH 读取 /proc 作为主机指标回退。
func snapshotProc(client *ssh.Client) (collector.Snapshot, error) {
	// 1. 连续读两次 /proc/stat 估算 CPU
	// 2. 读取内存和负载
	// 3. 组装与 Agent 相同的快照结构，Docker 分区留空
	first, err := runRemote(client, "cat /proc/stat /proc/meminfo /proc/loadavg", 10*time.Second)
	if err != nil {
		return collector.Snapshot{}, fmt.Errorf("无法读取远端主机指标")
	}
	time.Sleep(200 * time.Millisecond)
	second, err := runRemote(client, "head -n 1 /proc/stat", 10*time.Second)
	if err != nil {
		return collector.Snapshot{}, fmt.Errorf("无法读取远端主机指标")
	}
	snap := collector.Snapshot{
		CollectedAt: time.Now().Format(time.RFC3339),
		Disks:       []collector.DiskMetrics{},
		Nets:        []collector.NetMetrics{},
		Processes:   []collector.ProcessMetrics{},
		Containers:  []collector.ContainerMetrics{},
		DockerError: "未安装采集 Agent，Docker 指标稍后由面板单独拉取",
	}
	idle1, total1 := parseCPU(firstLine(first, "cpu "))
	idle2, total2 := parseCPU(strings.TrimSpace(second))
	if total2 > total1 {
		snap.Host.CPUPercent = (1 - float64(idle2-idle1)/float64(total2-total1)) * 100
	}
	memTotal, memAvail := parseMem(first)
	snap.Host.MemTotal = memTotal
	if memTotal >= memAvail {
		snap.Host.MemUsed = memTotal - memAvail
	}
	if memTotal > 0 {
		snap.Host.MemPercent = float64(snap.Host.MemUsed) / float64(memTotal) * 100
	}
	snap.Host.Load1, snap.Host.Load5, snap.Host.Load15 = parseLoad(first)
	return snap, nil
}

func firstLine(text, prefix string) string {
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func parseCPU(line string) (idle, total uint64) {
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	for i := 1; i < len(fields); i++ {
		n, _ := strconv.ParseUint(fields[i], 10, 64)
		total += n
		if i == 4 {
			idle = n
		}
	}
	return idle, total
}

func parseMem(text string) (total, avail uint64) {
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			total = n * 1024
		case "MemAvailable:":
			avail = n * 1024
		}
	}
	return total, avail
}

func parseLoad(text string) (float64, float64, float64) {
	scanner := bufio.NewScanner(strings.NewReader(text))
	var last string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			last = line
		}
	}
	fields := strings.Fields(last)
	if len(fields) < 3 {
		return 0, 0, 0
	}
	a, _ := strconv.ParseFloat(fields[0], 64)
	b, _ := strconv.ParseFloat(fields[1], 64)
	c, _ := strconv.ParseFloat(fields[2], 64)
	return a, b, c
}
