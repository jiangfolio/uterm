package collector

// Snapshot 一次完整采集结果，供 Agent 落盘和客户端展示。
type Snapshot struct {
	CollectedAt string             `json:"collected_at"`
	Host        HostMetrics        `json:"host"`
	Disks       []DiskMetrics      `json:"disks"`
	Nets        []NetMetrics       `json:"nets"`
	Processes   []ProcessMetrics   `json:"processes"`
	Containers  []ContainerMetrics `json:"containers"`
	DockerOK    bool               `json:"docker_ok"`
	DockerError string             `json:"docker_error"`
}

// HostMetrics 主机 CPU、内存和负载。
type HostMetrics struct {
	CPUPercent float64 `json:"cpu_percent"`
	MemPercent float64 `json:"mem_percent"`
	MemUsed    uint64  `json:"mem_used"`
	MemTotal   uint64  `json:"mem_total"`
	Load1      float64 `json:"load1"`
	Load5      float64 `json:"load5"`
	Load15     float64 `json:"load15"`
	DiskRead   uint64  `json:"disk_read"`
	DiskWrite  uint64  `json:"disk_write"`
	NetRecv    uint64  `json:"net_recv"`
	NetSent    uint64  `json:"net_sent"`
}

// DiskMetrics 单个挂载点容量。
type DiskMetrics struct {
	Mount       string  `json:"mount"`
	FSType      string  `json:"fs_type"`
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Available   uint64  `json:"available"`
	UsedPercent float64 `json:"used_percent"`
	ReadBytes   uint64  `json:"read_bytes"`
	WriteBytes  uint64  `json:"write_bytes"`
}

// NetMetrics 单块网卡累计流量。
type NetMetrics struct {
	Name      string `json:"name"`
	BytesRecv uint64 `json:"bytes_recv"`
	BytesSent uint64 `json:"bytes_sent"`
}

// ProcessMetrics 前列进程资源。
type ProcessMetrics struct {
	PID        int32   `json:"pid"`
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	MemPercent float64 `json:"mem_percent"`
	RSS        uint64  `json:"rss"`
	Load       float64 `json:"load"`
	DiskRead   uint64  `json:"disk_read"`
	DiskWrite  uint64  `json:"disk_write"`
	NetRecv    uint64  `json:"net_recv"`
	NetSent    uint64  `json:"net_sent"`
}

// ContainerMetrics 单个容器资源。
type ContainerMetrics struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	MemUsed    uint64  `json:"mem_used"`
	MemLimit   uint64  `json:"mem_limit"`
	Load       float64 `json:"load"`
	NetRx      uint64  `json:"net_rx"`
	NetTx      uint64  `json:"net_tx"`
	BlockRead  uint64  `json:"block_read"`
	BlockWrite uint64  `json:"block_write"`
}

// Sample Agent 落盘后的一条带序号样本。
type Sample struct {
	Seq         int64    `json:"seq"`
	CollectedAt string   `json:"collected_at"`
	Payload     Snapshot `json:"payload"`
}

// Status Agent 运行状态。
type Status struct {
	Version   string `json:"version"`
	Running   bool   `json:"running"`
	PID       int    `json:"pid"`
	LastSeq   int64  `json:"last_seq"`
	LastError string `json:"last_error"`
}
