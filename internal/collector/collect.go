package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// containerCPUPrev 记下上一次容器 CPU 采样，供下一轮算占用率。
type containerCPUPrev struct {
	stats container.CPUStats
	read  time.Time
}

// Collector 在本机采集主机、进程和 Docker 指标。
type Collector struct {
	mu        sync.Mutex
	prevCPU   map[string]containerCPUPrev
	docker    *client.Client
	dockerErr error
}

// New 创建采集器。Docker 不可用时仍采集主机指标。
func New() *Collector {
	item := &Collector{prevCPU: map[string]containerCPUPrev{}}
	cli, err := client.New(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		item.dockerErr = err
		return item
	}
	item.docker = cli
	return item
}

// Close 释放 Docker 客户端。
func (c *Collector) Close() {
	if c != nil && c.docker != nil {
		_ = c.docker.Close()
	}
}

// Snapshot 按当前配置采集一次完整指标。
func (c *Collector) Snapshot() (Snapshot, error) {
	return c.SnapshotWith(LoadOptions())
}

// SnapshotWith 按指定选项采集主机、进程和 Docker 指标。
func (c *Collector) SnapshotWith(opt Options) (Snapshot, error) {
	// 1. 采集主机 CPU、内存、负载、磁盘和网卡
	// 2. 按开关和名单采集进程
	// 3. Docker 开启且可用时补容器 stats，失败只记错误
	opt = opt.Normalize()
	out := Snapshot{
		CollectedAt: time.Now().Format(time.RFC3339),
		Disks:       []DiskMetrics{},
		Nets:        []NetMetrics{},
		Processes:   []ProcessMetrics{},
		Containers:  []ContainerMetrics{},
	}
	if err := fillHost(&out); err != nil {
		return Snapshot{}, err
	}
	if opt.CollectProcess {
		out.Processes = collectProcesses(opt)
	}
	if opt.CollectDocker {
		c.fillDocker(&out, opt)
	}
	return out, nil
}

func fillHost(out *Snapshot) error {
	percents, err := cpu.Percent(200*time.Millisecond, false)
	if err == nil && len(percents) > 0 {
		out.Host.CPUPercent = percents[0]
	}
	vm, err := mem.VirtualMemory()
	if err != nil {
		return fmt.Errorf("无法读取内存指标")
	}
	out.Host.MemPercent = vm.UsedPercent
	out.Host.MemUsed = vm.Used
	out.Host.MemTotal = vm.Total
	if avg, loadErr := load.Avg(); loadErr == nil && avg != nil {
		out.Host.Load1 = avg.Load1
		out.Host.Load5 = avg.Load5
		out.Host.Load15 = avg.Load15
	}
	parts, _ := disk.Partitions(false)
	ioMap, _ := disk.IOCounters()
	seenDev := map[string]struct{}{}
	for _, part := range parts {
		if skipMount(part.Mountpoint, part.Fstype) {
			continue
		}
		usage, usageErr := disk.Usage(part.Mountpoint)
		if usageErr != nil || usage == nil {
			continue
		}
		item := DiskMetrics{
			Mount:       part.Mountpoint,
			FSType:      part.Fstype,
			Total:       usage.Total,
			Used:        usage.Used,
			Available:   usage.Free,
			UsedPercent: usage.UsedPercent,
		}
		if ioStat, ok := ioMap[part.Device]; ok {
			item.ReadBytes = ioStat.ReadBytes
			item.WriteBytes = ioStat.WriteBytes
		} else if ioStat, ok := ioMap[strings.TrimPrefix(part.Device, "/dev/")]; ok {
			item.ReadBytes = ioStat.ReadBytes
			item.WriteBytes = ioStat.WriteBytes
		}
		// 同一块盘可能挂多个目录，主机 IO 只按设备累加一次，避免速率被放大
		if _, ok := seenDev[part.Device]; !ok {
			seenDev[part.Device] = struct{}{}
			out.Host.DiskRead += item.ReadBytes
			out.Host.DiskWrite += item.WriteBytes
		}
		out.Disks = append(out.Disks, item)
	}
	nics, _ := net.IOCounters(true)
	for _, nic := range nics {
		if nic.Name == "lo" {
			continue
		}
		out.Nets = append(out.Nets, NetMetrics{Name: nic.Name, BytesRecv: nic.BytesRecv, BytesSent: nic.BytesSent})
		out.Host.NetRecv += nic.BytesRecv
		out.Host.NetSent += nic.BytesSent
	}
	return nil
}

func skipMount(mount, fsType string) bool {
	switch fsType {
	case "tmpfs", "devtmpfs", "overlay", "squashfs", "proc", "sysfs", "cgroup", "cgroup2", "devpts", "autofs":
		return true
	}
	return strings.HasPrefix(mount, "/snap") || strings.HasPrefix(mount, "/boot/efi")
}

func collectProcesses(opt Options) []ProcessMetrics {
	// 1. 枚举进程并按名单过滤
	// 2. 采集 CPU、内存、负载、磁盘和网络
	// 3. 按占用排序后截取前列
	list, err := process.Processes()
	if err != nil {
		return []ProcessMetrics{}
	}
	out := make([]ProcessMetrics, 0, 32)
	for _, proc := range list {
		if proc == nil {
			continue
		}
		name, _ := proc.Name()
		if !nameAllowed(name, opt.ProcessNames) {
			continue
		}
		cpuPct, _ := proc.CPUPercent()
		memPct, _ := proc.MemoryPercent()
		var rss uint64
		if info, infoErr := proc.MemoryInfo(); infoErr == nil && info != nil {
			rss = info.RSS
		}
		item := ProcessMetrics{
			PID:        proc.Pid,
			Name:       name,
			CPUPercent: cpuPct,
			MemPercent: float64(memPct),
			RSS:        rss,
			Load:       cpuPct / 100,
		}
		fillProcessIO(proc, &item)
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPUPercent == out[j].CPUPercent {
			return out[i].MemPercent > out[j].MemPercent
		}
		return out[i].CPUPercent > out[j].CPUPercent
	})
	// 已勾选进程时只保留名单内对象，不再按占用截取前列
	if len(opt.ProcessNames) > 0 {
		return out
	}
	limit := opt.ProcessTop
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func fillProcessIO(proc *process.Process, item *ProcessMetrics) {
	// 1. 磁盘读写取进程 IO 计数
	// 2. 网络用 rchar/wchar 减去磁盘字节，近似套接字流量
	if proc == nil || item == nil {
		return
	}
	ioStat, err := proc.IOCounters()
	if err != nil || ioStat == nil {
		return
	}
	item.DiskRead = ioStat.ReadBytes
	item.DiskWrite = ioStat.WriteBytes
	item.NetRecv, item.NetSent = processNetBytes(proc.Pid, ioStat.ReadBytes, ioStat.WriteBytes)
}

func processNetBytes(pid int32, diskRead, diskWrite uint64) (uint64, uint64) {
	// 1. 读 /proc/pid/io 的累计读写字符
	// 2. 减去磁盘字节，剩余视为网络等非磁盘流量
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(int(pid)) + "/io")
	if err != nil {
		return 0, 0
	}
	var rchar, wchar uint64
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(fields[1], 10, 64)
		switch strings.TrimSuffix(fields[0], ":") {
		case "rchar":
			rchar = n
		case "wchar":
			wchar = n
		}
	}
	var recv, sent uint64
	if rchar > diskRead {
		recv = rchar - diskRead
	}
	if wchar > diskWrite {
		sent = wchar - diskWrite
	}
	return recv, sent
}

func (c *Collector) fillDocker(out *Snapshot, opt Options) {
	// 1. Docker 不可用时只记错误，不影响主机指标
	// 2. 列出运行中容器并按名单过滤
	// 3. 并发读取 CPU、内存、负载、网络和磁盘 IO，避免拖过采集间隔
	if c.docker == nil {
		out.DockerError = "Docker 不可用"
		if c.dockerErr != nil {
			out.DockerError = c.dockerErr.Error()
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	listed, err := c.docker.ContainerList(ctx, client.ContainerListOptions{All: false})
	if err != nil {
		out.DockerError = "无法连接 Docker"
		return
	}
	out.DockerOK = true
	type job struct {
		id   string
		name string
	}
	jobs := make([]job, 0, len(listed.Items))
	alive := map[string]struct{}{}
	for _, item := range listed.Items {
		name := containerName(item.Names)
		if !nameAllowed(name, opt.ContainerNames) {
			continue
		}
		jobs = append(jobs, job{id: item.ID, name: name})
		alive[item.ID] = struct{}{}
	}
	metrics := make([]ContainerMetrics, len(jobs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, item := range jobs {
		wg.Add(1)
		go func(i int, item job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			metrics[i] = c.collectContainer(ctx, item.id, item.name)
		}(i, item)
	}
	wg.Wait()
	out.Containers = append(out.Containers, metrics...)
	c.mu.Lock()
	for id := range c.prevCPU {
		if _, ok := alive[id]; !ok {
			delete(c.prevCPU, id)
		}
	}
	c.mu.Unlock()
}

func (c *Collector) collectContainer(ctx context.Context, id, name string) ContainerMetrics {
	// 1. 首次见到的容器让 Docker 带上一次采样，避免首屏 CPU 一直为 0
	// 2. 后续用本轮 one-shot 和上一轮缓存做差
	// 3. 内存、网络、磁盘 IO 直接取累计值
	metric := ContainerMetrics{ID: id, Name: name}
	c.mu.Lock()
	_, seen := c.prevCPU[id]
	c.mu.Unlock()
	statsCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	stats, statsErr := readContainerStats(statsCtx, c.docker, id, !seen)
	if statsErr != nil {
		return metric
	}
	c.mu.Lock()
	prev := c.prevCPU[id]
	if prev.read.IsZero() && stats.PreCPUStats.CPUUsage.TotalUsage > 0 {
		prev = containerCPUPrev{stats: stats.PreCPUStats, read: stats.PreRead}
	}
	metric.CPUPercent = cpuPercent(prev, stats)
	c.prevCPU[id] = containerCPUPrev{stats: stats.CPUStats, read: stats.Read}
	c.mu.Unlock()
	metric.Load = metric.CPUPercent / 100
	metric.MemUsed = stats.MemoryStats.Usage
	metric.MemLimit = stats.MemoryStats.Limit
	for _, nic := range stats.Networks {
		metric.NetRx += nic.RxBytes
		metric.NetTx += nic.TxBytes
	}
	for _, bio := range stats.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(bio.Op) {
		case "read":
			metric.BlockRead += bio.Value
		case "write":
			metric.BlockWrite += bio.Value
		}
	}
	return metric
}

func readContainerStats(ctx context.Context, cli *client.Client, id string, includePrevious bool) (container.StatsResponse, error) {
	result, err := cli.ContainerStats(ctx, id, client.ContainerStatsOptions{Stream: false, IncludePreviousSample: includePrevious})
	if err != nil {
		return container.StatsResponse{}, err
	}
	defer result.Body.Close()
	var stats container.StatsResponse
	if err := json.NewDecoder(result.Body).Decode(&stats); err != nil {
		return container.StatsResponse{}, err
	}
	return stats, nil
}

func cpuPercent(prev containerCPUPrev, cur container.StatsResponse) float64 {
	// 1. 用累计 CPU 时间差
	// 2. 有 system_cpu_usage 时按 Docker 公式换算
	// 3. cgroup v2 没有系统占用时，改用采样间隔
	cpuDelta := float64(cur.CPUStats.CPUUsage.TotalUsage) - float64(prev.stats.CPUUsage.TotalUsage)
	if cpuDelta <= 0 {
		return 0
	}
	sysDelta := float64(cur.CPUStats.SystemUsage) - float64(prev.stats.SystemUsage)
	cpus := float64(cur.CPUStats.OnlineCPUs)
	if cpus <= 0 {
		cpus = float64(len(cur.CPUStats.CPUUsage.PercpuUsage))
	}
	if cpus <= 0 {
		cpus = 1
	}
	if sysDelta > 0 {
		return (cpuDelta / sysDelta) * cpus * 100
	}
	if prev.read.IsZero() || cur.Read.IsZero() {
		return 0
	}
	dt := cur.Read.Sub(prev.read)
	if dt <= 0 {
		return 0
	}
	return (cpuDelta / float64(dt.Nanoseconds())) * 100
}

func containerName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "/")
}

// NamedTarget 配置页可勾选的进程或容器。
type NamedTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TargetList 当前主机可监控的进程名和容器名。
type TargetList struct {
	Processes  []NamedTarget `json:"processes"`
	Containers []NamedTarget `json:"containers"`
}

// ListTargets 列出可勾选对象，不受当前筛选名单影响。
func ListTargets() TargetList {
	// 1. 枚举进程名并去重，供配置页搜索勾选
	// 2. Docker 可用时列出运行中容器
	out := TargetList{Processes: []NamedTarget{}, Containers: []NamedTarget{}}
	seen := map[string]struct{}{}
	list, err := process.Processes()
	if err == nil {
		names := make([]string, 0, 64)
		for _, proc := range list {
			if proc == nil {
				continue
			}
			name, nameErr := proc.Name()
			name = strings.TrimSpace(name)
			if nameErr != nil || name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			out.Processes = append(out.Processes, NamedTarget{ID: name, Name: name})
		}
	}
	cli, err := client.New(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return out
	}
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	listed, err := cli.ContainerList(ctx, client.ContainerListOptions{All: false})
	if err != nil {
		return out
	}
	for _, item := range listed.Items {
		name := containerName(item.Names)
		if name == "" {
			continue
		}
		out.Containers = append(out.Containers, NamedTarget{ID: name, Name: name})
	}
	return out
}
