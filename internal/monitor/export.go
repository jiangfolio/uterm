package monitor

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"uterm/internal/remote"
)

// ExportRequest CSV 导出范围。
type ExportRequest struct {
	HostIDs []string `json:"host_ids"`
	Minutes int      `json:"minutes"`
}

// csvHeader 导出列，便于测试核对字段。
func csvHeader() []string {
	return []string{
		"host_id", "kind", "name", "remote_seq", "collected_at",
		"cpu_percent", "mem_percent", "mem_used", "mem_total", "load1",
		"disk_used_percent", "disk_read", "disk_write", "net_recv", "net_sent",
	}
}

// WriteCSV 把样本写成 UTF-8 CSV。
func WriteCSV(path string, rows [][]string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	writer := csv.NewWriter(file)
	if err := writer.Write(csvHeader()); err != nil {
		return err
	}
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func sampleCSVRow(itemHost string, kind, name string, seq int64, at string, cpu, mem, load, disk float64, memUsed, memTotal, diskRead, diskWrite, netRecv, netSent uint64) []string {
	return []string{
		itemHost,
		kind,
		name,
		strconv.FormatInt(seq, 10),
		at,
		formatFloat(cpu),
		formatFloat(mem),
		strconv.FormatUint(memUsed, 10),
		strconv.FormatUint(memTotal, 10),
		formatFloat(load),
		formatFloat(disk),
		strconv.FormatUint(diskRead, 10),
		strconv.FormatUint(diskWrite, 10),
		strconv.FormatUint(netRecv, 10),
		strconv.FormatUint(netSent, 10),
	}
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// ExportCSV 弹出保存对话框并导出指定主机样本。
func (s *Service) ExportCSV(req ExportRequest) (string, error) {
	// 1. 校验主机列表，空则导出看板上不应走到这里，直接拒绝
	// 2. 弹出保存对话框选路径
	// 3. 按时间范围写出 UTF-8 CSV
	ids := make([]string, 0, len(req.HostIDs))
	for _, id := range req.HostIDs {
		id = normalizeHost(id)
		if id != localHostID && !remote.ValidHostID(id) {
			return "", fmt.Errorf("主机无效")
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("请选择要导出的主机")
	}
	if s.app == nil {
		return "", fmt.Errorf("无法打开保存对话框")
	}
	path, err := s.app.Dialog.SaveFile().
		SetFilename("uterm-metrics.csv").
		AddFilter("CSV", "*.csv").
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	minutes := req.Minutes
	if minutes <= 0 {
		minutes = 24 * 60
	}
	since := time.Now().Add(-time.Duration(minutes) * time.Minute).Format(time.RFC3339)
	samples, err := s.store.ListMonitorExport(ids, since)
	if err != nil {
		return "", err
	}
	rows := make([][]string, 0, len(samples))
	for _, item := range samples {
		rows = append(rows, sampleCSVRow(
			item.HostID, item.Kind, item.Name, item.RemoteSeq, item.CollectedAt,
			item.CPUPercent, item.MemPercent, item.Load1, item.DiskUsedPercent,
			item.MemUsed, item.MemTotal, item.DiskRead, item.DiskWrite, item.NetRecv, item.NetSent,
		))
	}
	if err := WriteCSV(path, rows); err != nil {
		return "", fmt.Errorf("无法写入 CSV")
	}
	return path, nil
}
