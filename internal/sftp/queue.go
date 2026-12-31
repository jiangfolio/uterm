package sftp

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"uterm/internal/ids"
)

const maxTransferJobs = 200

// TransferJob 一条上传或下载任务，供传输中心展示。
type TransferJob struct {
	ID        string `json:"id"`
	ClientID  string `json:"client_id"`
	HostID    string `json:"host_id"`
	HostName  string `json:"host_name"`
	Direction string `json:"direction"`
	Name      string `json:"name"`
	Src       string `json:"src"`
	Dst       string `json:"dst"`
	Status    string `json:"status"`
	Written   int64  `json:"written"`
	Total     int64  `json:"total"`
	Phase     string `json:"phase"`
	Error     string `json:"error"`
	CreatedAt int64  `json:"created_at"`
}

type transferControl struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type transferJob struct {
	TransferJob
	svc  *Service
	ctrl *transferControl
	done chan struct{}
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
		// 状态由队列锁保护，这里只读当前快照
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
	return s.enqueueTransfer(clientID, localPath, remotePath, "upload")
}

// EnqueueDownload 把下载任务加入队列并立即返回。
func (s *Service) EnqueueDownload(clientID, remotePath, localPath string) (TransferJob, error) {
	return s.enqueueTransfer(clientID, remotePath, localPath, "download")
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

func (s *Service) enqueueTransfer(clientID, src, dst, direction string) (TransferJob, error) {
	// 1. 确认连接和路径有效
	// 2. 登记任务并唤醒队列
	// 3. 返回当前任务快照
	item, err := s.remote(clientID)
	if err != nil {
		return TransferJob{}, err
	}
	src = strings.TrimSpace(src)
	dst = strings.TrimSpace(dst)
	if src == "" || dst == "" {
		return TransferJob{}, fmt.Errorf("传输路径无效")
	}
	name := path.Base(src)
	if direction == "upload" {
		name = filepath.Base(src)
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &transferJob{
		TransferJob: TransferJob{
			ID:        ids.New(),
			ClientID:  clientID,
			HostID:    item.hostID,
			HostName:  s.hostName(item.hostID),
			Direction: direction,
			Name:      name,
			Src:       src,
			Dst:       dst,
			Status:    "pending",
			CreatedAt: time.Now().UnixMilli(),
		},
		svc:  s,
		ctrl: &transferControl{ctx: ctx, cancel: cancel},
		done: make(chan struct{}),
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
	case "done", "failed", "cancelled":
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
			if job.Status == "running" || job.Status == "paused" {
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

		item, err := s.remote(next.ClientID)
		if err != nil {
			s.finishJob(next, "failed", err.Error())
			continue
		}
		err = s.copyFile(next.Src, next.Dst, next.Direction == "upload", item, next)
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
