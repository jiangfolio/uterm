package sftp

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"uterm/internal/ids"
)

const maxTransferJobs = 200

// TransferJob 一条上传或下载任务，供传输中心展示。
type TransferJob struct {
	ID           string `json:"id"`
	ClientID     string `json:"client_id"`
	HostID       string `json:"host_id"`
	HostName     string `json:"host_name"`
	Direction    string `json:"direction"`
	Name         string `json:"name"`
	Src          string `json:"src"`
	Dst          string `json:"dst"`
	Status       string `json:"status"`
	Written      int64  `json:"written"`
	Total        int64  `json:"total"`
	Phase        string `json:"phase"`
	Error        string `json:"error"`
	CreatedAt    int64  `json:"created_at"`
	IsDir        bool   `json:"is_dir"`
	ConflictPath string `json:"conflict_path"`
	BatchID      string `json:"batch_id"`
}

type transferControl struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type transferJob struct {
	TransferJob
	svc            *Service
	ctrl           *transferControl
	done           chan struct{}
	conflictCh     chan string
	conflictPolicy string
}

/** 传输是否已被取消。 */
func (j *transferJob) cancelled() bool {
	return j != nil && j.ctrl != nil && j.ctrl.ctx.Err() != nil
}

/** 暂停时阻塞，取消时返回错误。 */
func (j *transferJob) waitReady() error {
	if j == nil {
		return nil
	}
	for {
		if j.cancelled() {
			return fmt.Errorf("传输已取消")
		}
		jStatus := ""
		if j.svc != nil {
			j.svc.jobMu.Lock()
			jStatus = j.Status
			j.svc.jobMu.Unlock()
		}
		if jStatus != "paused" && jStatus != "waiting" {
			return nil
		}
		time.Sleep(120 * time.Millisecond)
	}
}

// EnqueueUpload 把上传任务加入队列并立即返回。
func (s *Service) EnqueueUpload(clientID, localPath, remotePath string) (TransferJob, error) {
	return s.enqueueTransfer(clientID, localPath, remotePath, "upload", "")
}

// EnqueueDownload 把下载任务加入队列并立即返回。
func (s *Service) EnqueueDownload(clientID, remotePath, localPath string) (TransferJob, error) {
	return s.enqueueTransfer(clientID, remotePath, localPath, "download", "")
}

// EnqueueUploads 把多个本地路径上传到远端目录。
func (s *Service) EnqueueUploads(clientID string, localPaths []string, remoteDir string) ([]TransferJob, error) {
	return s.enqueueBatch(clientID, localPaths, remoteDir, "upload")
}

// EnqueueDownloads 把多个远端路径下载到本地目录。
func (s *Service) EnqueueDownloads(clientID string, remotePaths []string, localDir string) ([]TransferJob, error) {
	return s.enqueueBatch(clientID, remotePaths, localDir, "download")
}

// EnqueueImports 把系统拖入的本地路径复制到当前本地目录。
func (s *Service) EnqueueImports(localPaths []string, localDir string) ([]TransferJob, error) {
	return s.enqueueBatch("", localPaths, localDir, "import")
}

// ResolveTransferConflict 处理同名冲突：overwrite / skip / cancel。
func (s *Service) ResolveTransferConflict(id, action string, applyAll bool) error {
	// 1. 校验任务仍在等待冲突选择
	// 2. 应用到本任务，必要时记下批次策略
	// 3. 唤醒传输循环继续或取消
	job := s.findJob(id)
	if job == nil {
		return fmt.Errorf("传输任务不存在")
	}
	action = strings.TrimSpace(action)
	if action != "overwrite" && action != "skip" && action != "cancel" {
		return fmt.Errorf("传输路径无效")
	}
	s.jobMu.Lock()
	status := job.Status
	batchID := job.BatchID
	s.jobMu.Unlock()
	if status != "conflict" {
		return nil
	}
	if applyAll && (action == "overwrite" || action == "skip") {
		s.jobMu.Lock()
		job.conflictPolicy = action
		if batchID != "" {
			s.batchPolicy[batchID] = action
		}
		s.jobMu.Unlock()
	}
	if action == "cancel" {
		if job.ctrl != nil && job.ctrl.cancel != nil {
			job.ctrl.cancel()
		}
	}
	select {
	case job.conflictCh <- action:
	default:
	}
	return nil
}

// ListTransfers 返回全部传输任务，新的在前。
func (s *Service) ListTransfers() []TransferJob {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	out := make([]TransferJob, 0, len(s.jobs))
	for i := len(s.jobs) - 1; i >= 0; i-- {
		if s.jobs[i] != nil {
			out = append(out, s.jobs[i].TransferJob)
		}
	}
	return out
}

// PauseTransfer 暂停一条进行中或排队中的任务。
func (s *Service) PauseTransfer(id string) error {
	return s.setJobPaused(id, true)
}

// ResumeTransfer 继续一条已暂停的任务。
func (s *Service) ResumeTransfer(id string) error {
	return s.setJobPaused(id, false)
}

// CancelTransfer 取消一条尚未结束的任务。
func (s *Service) CancelTransfer(id string) error {
	job := s.findJob(id)
	if job == nil {
		return fmt.Errorf("传输任务不存在")
	}
	s.jobMu.Lock()
	status := job.Status
	s.jobMu.Unlock()
	if status == "done" || status == "failed" || status == "cancelled" {
		return nil
	}
	if job.ctrl != nil && job.ctrl.cancel != nil {
		job.ctrl.cancel()
	}
	if status == "conflict" {
		select {
		case job.conflictCh <- "cancel":
		default:
		}
	}
	if status == "pending" || status == "paused" || status == "waiting" {
		s.finishJob(job, "cancelled", "传输已取消")
	}
	s.kickQueue()
	return nil
}

// PauseAllTransfers 暂停全部未结束任务，并阻止新任务开始。
func (s *Service) PauseAllTransfers() {
	s.jobMu.Lock()
	s.pausedAll = true
	jobs := append([]*transferJob{}, s.jobs...)
	s.jobMu.Unlock()
	for _, job := range jobs {
		if job == nil {
			continue
		}
		_ = s.setJobPaused(job.ID, true)
	}
	s.emitTransfers()
}

// ResumeAllTransfers 恢复队列，继续未结束任务。
func (s *Service) ResumeAllTransfers() {
	s.jobMu.Lock()
	s.pausedAll = false
	jobs := append([]*transferJob{}, s.jobs...)
	s.jobMu.Unlock()
	for _, job := range jobs {
		if job == nil {
			continue
		}
		_ = s.setJobPaused(job.ID, false)
	}
	s.kickQueue()
}

// CancelAllTransfers 取消全部未结束任务。
func (s *Service) CancelAllTransfers() {
	s.jobMu.Lock()
	ids := make([]string, 0, len(s.jobs))
	for _, job := range s.jobs {
		if job != nil {
			ids = append(ids, job.ID)
		}
	}
	s.jobMu.Unlock()
	for _, id := range ids {
		_ = s.CancelTransfer(id)
	}
}

// RetryTransfer 把失败或已取消的任务按原路径重新入队，并去掉旧记录。
func (s *Service) RetryTransfer(id string) (TransferJob, error) {
	// 1. 只允许失败或已取消的任务重试
	// 2. 按原连接、路径和方向重新入队
	// 3. 入队成功后再删掉旧记录，避免失败时丢失原任务
	job := s.findJob(id)
	if job == nil {
		return TransferJob{}, fmt.Errorf("传输任务不存在")
	}
	s.jobMu.Lock()
	status := job.Status
	clientID := job.ClientID
	src := job.Src
	dst := job.Dst
	direction := job.Direction
	s.jobMu.Unlock()
	if status != "failed" && status != "cancelled" {
		return TransferJob{}, fmt.Errorf("只能重试失败或已取消的任务")
	}
	next, err := s.enqueueTransfer(clientID, src, dst, direction, "")
	if err != nil {
		return TransferJob{}, err
	}
	_ = s.RemoveTransfer(id)
	return next, nil
}

// RemoveTransfer 删除一条已结束记录；未结束任务需先取消。
func (s *Service) RemoveTransfer(id string) error {
	// 1. 找到目标任务
	// 2. 未结束任务拒绝删除，避免传输中途丢记录
	// 3. 从列表移除并通知前端
	job := s.findJob(id)
	if job == nil {
		return fmt.Errorf("传输任务不存在")
	}
	s.jobMu.Lock()
	status := job.Status
	if status != "done" && status != "failed" && status != "cancelled" {
		s.jobMu.Unlock()
		return fmt.Errorf("传输尚未结束")
	}
	kept := make([]*transferJob, 0, len(s.jobs))
	for _, item := range s.jobs {
		if item == nil || item.ID == job.ID {
			continue
		}
		kept = append(kept, item)
	}
	s.jobs = kept
	s.jobMu.Unlock()
	s.emitTransfers()
	return nil
}

// ClearTransferRecords 清掉已结束、失败和已取消的记录。
func (s *Service) ClearTransferRecords() {
	s.jobMu.Lock()
	kept := make([]*transferJob, 0, len(s.jobs))
	for _, job := range s.jobs {
		if job == nil {
			continue
		}
		if job.Status == "done" || job.Status == "failed" || job.Status == "cancelled" {
			continue
		}
		kept = append(kept, job)
	}
	s.jobs = kept
	s.jobMu.Unlock()
	s.emitTransfers()
}

func (s *Service) enqueueBatch(clientID string, sources []string, destDir, direction string) ([]TransferJob, error) {
	if len(sources) == 0 {
		return []TransferJob{}, nil
	}
	destDir = strings.TrimSpace(destDir)
	if destDir == "" {
		return nil, fmt.Errorf("传输路径无效")
	}
	batchID := ids.New()
	out := make([]TransferJob, 0, len(sources))
	for _, src := range sources {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		name := path.Base(src)
		if direction != "download" {
			name = filepath.Base(src)
		}
		dst := path.Join(cleanRemotePath(destDir), name)
		if direction == "download" || direction == "import" {
			dst = filepath.Join(destDir, name)
		}
		job, err := s.enqueueTransfer(clientID, src, dst, direction, batchID)
		if err != nil {
			return out, err
		}
		out = append(out, job)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("传输路径无效")
	}
	return out, nil
}

func (s *Service) enqueueTransfer(clientID, src, dst, direction, batchID string) (TransferJob, error) {
	// 1. 确认连接和路径有效；本地导入不要求 SFTP
	// 2. 登记任务并唤醒队列
	// 3. 返回当前任务快照
	src = strings.TrimSpace(src)
	dst = strings.TrimSpace(dst)
	if src == "" || dst == "" {
		return TransferJob{}, fmt.Errorf("传输路径无效")
	}
	hostID := ""
	hostName := ""
	if direction != "import" {
		item, err := s.remote(clientID)
		if err != nil {
			return TransferJob{}, err
		}
		hostID = item.hostID
		hostName = s.hostName(item.hostID)
	}
	name := path.Base(src)
	if direction != "download" {
		name = filepath.Base(src)
	}
	isDir := false
	if direction == "download" {
		if item, err := s.remote(clientID); err == nil && item.client != nil {
			clean := cleanRemotePath(src)
			if info, statErr := item.client.Lstat(clean); statErr == nil {
				isDir = remoteIsDir(item.client, clean, info)
			}
		}
	} else if info, err := os.Lstat(src); err == nil {
		isDir = localIsDir(src, info)
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &transferJob{
		TransferJob: TransferJob{
			ID:        ids.New(),
			ClientID:  clientID,
			HostID:    hostID,
			HostName:  hostName,
			Direction: direction,
			Name:      name,
			Src:       src,
			Dst:       dst,
			Status:    "pending",
			CreatedAt: time.Now().UnixMilli(),
			IsDir:     isDir,
			BatchID:   batchID,
		},
		svc:        s,
		ctrl:       &transferControl{ctx: ctx, cancel: cancel},
		done:       make(chan struct{}),
		conflictCh: make(chan string, 1),
	}
	s.jobMu.Lock()
	s.jobs = append(s.jobs, job)
	s.trimJobsLocked()
	s.jobMu.Unlock()
	s.emitTransfers()
	s.kickQueue()
	return job.TransferJob, nil
}

func (s *Service) hostName(hostID string) string {
	if s.store == nil || strings.TrimSpace(hostID) == "" {
		return hostID
	}
	host, err := s.store.GetHost(hostID)
	if err != nil || strings.TrimSpace(host.Name) == "" {
		return hostID
	}
	return host.Name
}

func (s *Service) findJob(id string) *transferJob {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	for _, job := range s.jobs {
		if job != nil && job.ID == id {
			return job
		}
	}
	return nil
}

func (s *Service) waitJob(id string) error {
	job := s.findJob(id)
	if job == nil {
		return fmt.Errorf("传输任务不存在")
	}
	<-job.done
	s.jobMu.Lock()
	status := job.Status
	errText := job.Error
	s.jobMu.Unlock()
	if status == "done" {
		return nil
	}
	if errText != "" {
		return fmt.Errorf("%s", errText)
	}
	return fmt.Errorf("传输失败")
}

func (s *Service) setJobPaused(id string, paused bool) error {
	job := s.findJob(id)
	if job == nil {
		return fmt.Errorf("传输任务不存在")
	}
	s.jobMu.Lock()
	switch job.Status {
	case "done", "failed", "cancelled", "conflict":
		s.jobMu.Unlock()
		return nil
	case "running", "pending":
		if paused {
			if job.Status == "running" {
				job.Status = "paused"
			} else {
				job.Status = "waiting"
			}
		}
	case "paused", "waiting":
		if !paused {
			if job.Status == "paused" {
				job.Status = "running"
			} else {
				job.Status = "pending"
			}
		}
	}
	s.jobMu.Unlock()
	s.emitTransfers()
	if !paused {
		s.kickQueue()
	}
	return nil
}

func (s *Service) updateJobProgress(job *transferJob, written, total int64, phase string) {
	if job == nil {
		return
	}
	s.jobMu.Lock()
	job.Written = written
	job.Total = total
	job.Phase = phase
	s.jobMu.Unlock()
	s.emitTransfers()
}

func (s *Service) setJobDir(job *transferJob, isDir bool) {
	if job == nil {
		return
	}
	s.jobMu.Lock()
	job.IsDir = isDir
	s.jobMu.Unlock()
}

func (s *Service) finishJob(job *transferJob, status, errText string) {
	if job == nil {
		return
	}
	s.jobMu.Lock()
	if job.Status == "done" || job.Status == "failed" || job.Status == "cancelled" {
		s.jobMu.Unlock()
		return
	}
	job.Status = status
	job.Error = errText
	job.ConflictPath = ""
	s.jobMu.Unlock()
	select {
	case <-job.done:
	default:
		close(job.done)
	}
	s.emitTransfers()
}

func (s *Service) trimJobsLocked() {
	if len(s.jobs) <= maxTransferJobs {
		return
	}
	kept := make([]*transferJob, 0, maxTransferJobs)
	drop := len(s.jobs) - maxTransferJobs
	for _, job := range s.jobs {
		if drop > 0 && job != nil && (job.Status == "done" || job.Status == "failed" || job.Status == "cancelled") {
			drop--
			continue
		}
		kept = append(kept, job)
	}
	s.jobs = kept
}

func (s *Service) kickQueue() {
	select {
	case s.jobNotify <- struct{}{}:
	default:
	}
}

func (s *Service) loopTransfers() {
	for range s.jobNotify {
		s.runNextTransfer()
	}
}

/** 取出下一条可执行任务并串行传输。 */
func (s *Service) runNextTransfer() {
	// 1. 全局暂停时不启动新任务
	// 2. 找到最早的 pending 任务并标成传输中
	// 3. 结束后按结果落状态，再继续下一条
	for {
		s.jobMu.Lock()
		if s.pausedAll {
			s.jobMu.Unlock()
			return
		}
		var next *transferJob
		running := false
		for _, job := range s.jobs {
			if job == nil {
				continue
			}
			if job.Status == "running" || job.Status == "paused" || job.Status == "conflict" {
				running = true
				break
			}
			if next == nil && job.Status == "pending" {
				next = job
			}
		}
		if running || next == nil {
			s.jobMu.Unlock()
			return
		}
		next.Status = "running"
		s.jobMu.Unlock()
		s.emitTransfers()

		var err error
		if next.Direction == "import" {
			err = s.importPath(next.Src, next.Dst, next)
		} else {
			item, remoteErr := s.remote(next.ClientID)
			if remoteErr != nil {
				s.finishJob(next, "failed", remoteErr.Error())
				continue
			}
			err = s.copyPath(next.Src, next.Dst, next.Direction == "upload", item, next)
		}
		if err != nil {
			if next.cancelled() || err.Error() == "传输已取消" {
				s.finishJob(next, "cancelled", "传输已取消")
			} else {
				s.finishJob(next, "failed", err.Error())
			}
			continue
		}
		s.finishJob(next, "done", "")
	}
}

func (s *Service) emitTransfers() {
	if s.app == nil {
		return
	}
	s.app.Event.Emit("sftp:transfer", s.ListTransfers())
}

// resolveConflict 目标已存在时按策略跳过、覆盖或等待用户选择。
func (s *Service) resolveConflict(job *transferJob, target string, remoteDest bool, item *remoteClient, localDest bool) (bool, error) {
	// 1. 目标不存在则直接传输
	// 2. 类型不一致直接失败
	// 3. 已有覆盖/跳过策略则沿用，否则进入 conflict 等待前端
	exists := false
	isDir := false
	if localDest {
		info, err := os.Lstat(target)
		if err == nil {
			exists = true
			isDir = localIsDir(target, info)
		}
	} else if remoteDest && item != nil && item.client != nil {
		info, err := item.client.Lstat(target)
		if err == nil {
			exists = true
			isDir = remoteIsDir(item.client, target, info)
		}
	}
	if !exists {
		return false, nil
	}
	if isDir {
		return false, fmt.Errorf("目标类型冲突")
	}
	if job == nil {
		return false, nil
	}
	policy := ""
	s.jobMu.Lock()
	policy = job.conflictPolicy
	if policy == "" && job.BatchID != "" {
		policy = s.batchPolicy[job.BatchID]
	}
	s.jobMu.Unlock()
	if policy == "overwrite" {
		return false, nil
	}
	if policy == "skip" {
		return true, nil
	}

	s.jobMu.Lock()
	job.Status = "conflict"
	job.ConflictPath = target
	s.jobMu.Unlock()
	s.emitTransfers()

	var action string
	select {
	case <-job.ctrl.ctx.Done():
		s.restoreRunning(job)
		return false, fmt.Errorf("传输已取消")
	case action = <-job.conflictCh:
	}
	s.restoreRunning(job)
	if job.cancelled() || action == "cancel" {
		return false, fmt.Errorf("传输已取消")
	}
	if action == "skip" {
		return true, nil
	}
	return false, nil
}

func (s *Service) restoreRunning(job *transferJob) {
	if job == nil {
		return
	}
	s.jobMu.Lock()
	if job.Status == "conflict" {
		job.Status = "running"
		job.ConflictPath = ""
	}
	s.jobMu.Unlock()
	s.emitTransfers()
}
