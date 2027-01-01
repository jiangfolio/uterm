package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"uterm/internal/remote"
	"uterm/internal/session"
	"uterm/internal/terminal"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

const composeLabel = "com.docker.compose.project"

// Service Docker 管理后端，走 Engine API，不解析 CLI 表格。
type Service struct {
	pool *connPool
}

// NewService 创建 Docker 服务。
func NewService(manager *session.Manager, term *terminal.Service) *Service {
	return &Service{pool: &connPool{manager: manager, terminal: term}}
}

// ContainerItem 容器列表项。
type ContainerItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Ports   string `json:"ports"`
	Project string `json:"project"`
	CPU     string `json:"cpu"`
	Memory  string `json:"memory"`
}

// ComposeItem Compose 项目。
type ComposeItem struct {
	Name    string `json:"name"`
	Total   int    `json:"total"`
	Running int    `json:"running"`
	Status  string `json:"status"`
}

// ImageItem 镜像列表项。
type ImageItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Created int64  `json:"created"`
	UsedBy  int64  `json:"used_by"`
}

// VolumeItem 卷列表项。
type VolumeItem struct {
	Name   string `json:"name"`
	Driver string `json:"driver"`
	Scope  string `json:"scope"`
	UsedBy string `json:"used_by"`
}

// NetworkItem 网络列表项。
type NetworkItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Driver string `json:"driver"`
	Scope  string `json:"scope"`
	Subnet string `json:"subnet"`
}

func (s *Service) withClient(hostID string, fn func(context.Context, *client.Client) error) error {
	cli, closer, err := s.pool.openClient(hostID)
	if err != nil {
		return err
	}
	defer closer()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return fn(ctx, cli)
}

// ListContainers 列出容器，含已停止项。
func (s *Service) ListContainers(hostID string) ([]ContainerItem, error) {
	out := make([]ContainerItem, 0)
	err := s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		listed, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
		if err != nil {
			return fmt.Errorf("无法列出容器")
		}
		for _, item := range listed.Items {
			row := mapContainer(item)
			if string(item.State) == "running" {
				fillContainerStats(ctx, cli, &row)
			}
			out = append(out, row)
		}
		return nil
	})
	return out, err
}

// StartContainer 启动容器。
func (s *Service) StartContainer(hostID, id string) error {
	return s.containerOp(hostID, id, func(ctx context.Context, cli *client.Client, cid string) error {
		_, err := cli.ContainerStart(ctx, cid, client.ContainerStartOptions{})
		return err
	})
}

// StopContainer 停止容器。
func (s *Service) StopContainer(hostID, id string) error {
	return s.containerOp(hostID, id, func(ctx context.Context, cli *client.Client, cid string) error {
		_, err := cli.ContainerStop(ctx, cid, client.ContainerStopOptions{})
		return err
	})
}

// RestartContainer 重启容器。
func (s *Service) RestartContainer(hostID, id string) error {
	return s.containerOp(hostID, id, func(ctx context.Context, cli *client.Client, cid string) error {
		_, err := cli.ContainerRestart(ctx, cid, client.ContainerRestartOptions{})
		return err
	})
}

// RemoveContainer 删除容器。
func (s *Service) RemoveContainer(hostID, id string) error {
	return s.containerOp(hostID, id, func(ctx context.Context, cli *client.Client, cid string) error {
		_, err := cli.ContainerRemove(ctx, cid, client.ContainerRemoveOptions{Force: true})
		return err
	})
}

func (s *Service) containerOp(hostID, id string, fn func(context.Context, *client.Client, string) error) error {
	id = strings.TrimSpace(id)
	if !remote.ValidID(id) {
		return fmt.Errorf("容器无效")
	}
	return s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		if err := fn(ctx, cli, id); err != nil {
			return fmt.Errorf("容器操作失败")
		}
		return nil
	})
}

// ContainerInspect 返回容器详情 JSON，供详情页查看。
func (s *Service) ContainerInspect(hostID, id string) (string, error) {
	id = strings.TrimSpace(id)
	if !remote.ValidID(id) {
		return "", fmt.Errorf("容器无效")
	}
	var text string
	err := s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		inspect, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return fmt.Errorf("无法读取容器")
		}
		// 优先返回 Engine 原始 JSON，便于详情页对照官方 Inspect
		if len(inspect.Raw) > 0 {
			var pretty bytes.Buffer
			if json.Indent(&pretty, inspect.Raw, "", "  ") == nil {
				text = pretty.String()
			} else {
				text = string(inspect.Raw)
			}
			return nil
		}
		raw, marshalErr := json.MarshalIndent(inspect.Container, "", "  ")
		if marshalErr != nil {
			return fmt.Errorf("无法读取容器")
		}
		text = string(raw)
		return nil
	})
	return text, err
}

// ContainerLogs 读取最近日志。
func (s *Service) ContainerLogs(hostID, id string) (string, error) {
	id = strings.TrimSpace(id)
	if !remote.ValidID(id) {
		return "", fmt.Errorf("容器无效")
	}
	var text string
	err := s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		inspect, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return fmt.Errorf("无法读取容器")
		}
		reader, err := cli.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Timestamps: true, Tail: "200"})
		if err != nil {
			return fmt.Errorf("无法读取日志")
		}
		defer reader.Close()
		var buf bytes.Buffer
		if inspect.Container.Config != nil && inspect.Container.Config.Tty {
			_, _ = io.Copy(&buf, io.LimitReader(reader, 64*1024))
		} else {
			_, _ = stdcopy.StdCopy(&buf, &buf, io.LimitReader(reader, 64*1024))
		}
		text = buf.String()
		return nil
	})
	return text, err
}

// ListCompose 按 compose 项目标签归并容器。
func (s *Service) ListCompose(hostID string) ([]ComposeItem, error) {
	containers, err := s.ListContainers(hostID)
	if err != nil {
		return nil, err
	}
	return groupCompose(containers), nil
}

// StartCompose 启动项目下全部容器。
func (s *Service) StartCompose(hostID, project string) error {
	return s.composeOp(hostID, project, s.StartContainer)
}

// StopCompose 停止项目下全部容器。
func (s *Service) StopCompose(hostID, project string) error {
	return s.composeOp(hostID, project, s.StopContainer)
}

// RestartCompose 重启项目下全部容器。
func (s *Service) RestartCompose(hostID, project string) error {
	return s.composeOp(hostID, project, s.RestartContainer)
}

func (s *Service) composeOp(hostID, project string, fn func(string, string) error) error {
	project = strings.TrimSpace(project)
	if !remote.ValidID(project) {
		return fmt.Errorf("项目无效")
	}
	containers, err := s.ListContainers(hostID)
	if err != nil {
		return err
	}
	matched := 0
	for _, item := range containers {
		if item.Project != project {
			continue
		}
		matched++
		if err := fn(hostID, item.ID); err != nil {
			return err
		}
	}
	if matched == 0 {
		return fmt.Errorf("项目不存在")
	}
	return nil
}

// ListImages 列出镜像。
func (s *Service) ListImages(hostID string) ([]ImageItem, error) {
	out := make([]ImageItem, 0)
	err := s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		listed, err := cli.ImageList(ctx, client.ImageListOptions{All: false})
		if err != nil {
			return fmt.Errorf("无法列出镜像")
		}
		for _, item := range listed.Items {
			out = append(out, mapImage(item))
		}
		return nil
	})
	return out, err
}

// PullImage 拉取镜像。
func (s *Service) PullImage(hostID, name string) error {
	name = strings.TrimSpace(name)
	if !remote.ValidImage(name) {
		return fmt.Errorf("镜像名无效")
	}
	cli, closer, err := s.pool.openClient(hostID)
	if err != nil {
		return err
	}
	defer closer()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	resp, err := cli.ImagePull(ctx, name, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("无法拉取镜像")
	}
	defer resp.Close()
	if err := resp.Wait(ctx); err != nil {
		return fmt.Errorf("拉取镜像失败")
	}
	return nil
}

// RemoveImage 删除镜像。
func (s *Service) RemoveImage(hostID, id string) error {
	id = strings.TrimSpace(id)
	if !remote.ValidID(strings.TrimPrefix(id, "sha256:")) && !remote.ValidImage(id) {
		return fmt.Errorf("镜像无效")
	}
	return s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		_, err := cli.ImageRemove(ctx, id, client.ImageRemoveOptions{Force: true})
		if err != nil {
			return fmt.Errorf("无法删除镜像")
		}
		return nil
	})
}

// ListVolumes 列出卷。
func (s *Service) ListVolumes(hostID string) ([]VolumeItem, error) {
	out := make([]VolumeItem, 0)
	err := s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		listed, err := cli.VolumeList(ctx, client.VolumeListOptions{})
		if err != nil {
			return fmt.Errorf("无法列出卷")
		}
		users := volumeUsers(ctx, cli)
		for _, item := range listed.Items {
			out = append(out, VolumeItem{
				Name:   item.Name,
				Driver: item.Driver,
				Scope:  item.Scope,
				UsedBy: strings.Join(users[item.Name], ", "),
			})
		}
		return nil
	})
	return out, err
}

// RemoveVolume 删除卷。
func (s *Service) RemoveVolume(hostID, name string) error {
	name = strings.TrimSpace(name)
	if !remote.ValidID(name) {
		return fmt.Errorf("卷无效")
	}
	return s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		_, err := cli.VolumeRemove(ctx, name, client.VolumeRemoveOptions{Force: false})
		if err != nil {
			return fmt.Errorf("无法删除卷")
		}
		return nil
	})
}

// ListNetworks 列出网络。
func (s *Service) ListNetworks(hostID string) ([]NetworkItem, error) {
	out := make([]NetworkItem, 0)
	err := s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		listed, err := cli.NetworkList(ctx, client.NetworkListOptions{})
		if err != nil {
			return fmt.Errorf("无法列出网络")
		}
		for _, item := range listed.Items {
			out = append(out, mapNetwork(item))
		}
		return nil
	})
	return out, err
}

// RemoveNetwork 删除网络。
func (s *Service) RemoveNetwork(hostID, id string) error {
	id = strings.TrimSpace(id)
	if !remote.ValidID(id) {
		return fmt.Errorf("网络无效")
	}
	return s.withClient(hostID, func(ctx context.Context, cli *client.Client) error {
		_, err := cli.NetworkRemove(ctx, id, client.NetworkRemoveOptions{})
		if err != nil {
			return fmt.Errorf("无法删除网络")
		}
		return nil
	})
}

func fillContainerStats(ctx context.Context, cli *client.Client, row *ContainerItem) {
	if row == nil {
		return
	}
	result, err := cli.ContainerStats(ctx, row.ID, client.ContainerStatsOptions{Stream: false})
	if err != nil {
		return
	}
	defer result.Body.Close()
	var stats struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemUsage uint64 `json:"system_cpu_usage"`
			OnlineCPUs  uint32 `json:"online_cpus"`
		} `json:"cpu_stats"`
		PreCPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemUsage uint64 `json:"system_cpu_usage"`
		} `json:"precpu_stats"`
		MemoryStats struct {
			Usage uint64 `json:"usage"`
			Limit uint64 `json:"limit"`
		} `json:"memory_stats"`
	}
	if json.NewDecoder(result.Body).Decode(&stats) != nil {
		return
	}
	cpuDelta := float64(stats.CPUStats.CPUUsage.TotalUsage) - float64(stats.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(stats.CPUStats.SystemUsage) - float64(stats.PreCPUStats.SystemUsage)
	cpus := float64(stats.CPUStats.OnlineCPUs)
	if cpus <= 0 {
		cpus = 1
	}
	if cpuDelta > 0 && sysDelta > 0 {
		row.CPU = fmt.Sprintf("%.1f%%", (cpuDelta/sysDelta)*cpus*100)
	}
	if stats.MemoryStats.Limit > 0 {
		row.Memory = fmt.Sprintf("%.1f%%", float64(stats.MemoryStats.Usage)/float64(stats.MemoryStats.Limit)*100)
	}
}

func volumeUsers(ctx context.Context, cli *client.Client) map[string][]string {
	out := map[string][]string{}
	listed, err := cli.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return out
	}
	for _, item := range listed.Items {
		name := containerName(item.Names)
		for _, mount := range item.Mounts {
			if mount.Name == "" {
				continue
			}
			out[mount.Name] = append(out[mount.Name], name)
		}
	}
	return out
}

func groupCompose(containers []ContainerItem) []ComposeItem {
	index := map[string]*ComposeItem{}
	for _, item := range containers {
		if item.Project == "" {
			continue
		}
		cur := index[item.Project]
		if cur == nil {
			cur = &ComposeItem{Name: item.Project}
			index[item.Project] = cur
		}
		cur.Total++
		if item.State == "running" {
			cur.Running++
		}
	}
	out := make([]ComposeItem, 0, len(index))
	for _, item := range index {
		item.Status = fmt.Sprintf("%d/%d", item.Running, item.Total)
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
