package sftp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRetryAndRemoveTransfer(t *testing.T) {
	svc := NewService(nil, nil, nil)
	svc.jobMu.Lock()
	svc.jobs = append(svc.jobs, &transferJob{
		TransferJob: TransferJob{
			ID:        "job-failed",
			Direction: "import",
			Name:      "a.txt",
			Src:       "/tmp/a.txt",
			Dst:       "/tmp/b.txt",
			Status:    "failed",
			Error:     "失败",
			CreatedAt: time.Now().UnixMilli(),
		},
		done:       make(chan struct{}),
		conflictCh: make(chan string, 1),
	})
	svc.jobMu.Unlock()

	if err := svc.RemoveTransfer("missing"); err == nil {
		t.Fatal("不存在的任务应拒绝删除")
	}

	next, err := svc.RetryTransfer("job-failed")
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == "" || next.ID == "job-failed" {
		t.Fatalf("RetryTransfer = %#v", next)
	}
	if next.Src != "/tmp/a.txt" || next.Dst != "/tmp/b.txt" || next.Direction != "import" {
		t.Fatalf("RetryTransfer path = %#v", next)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		list := svc.ListTransfers()
		if len(list) == 1 && list[0].ID == next.ID && (list[0].Status == "done" || list[0].Status == "failed" || list[0].Status == "cancelled") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	list := svc.ListTransfers()
	if len(list) != 1 || list[0].ID != next.ID {
		t.Fatalf("ListTransfers = %#v", list)
	}
	if err := svc.RemoveTransfer(next.ID); err != nil {
		t.Fatal(err)
	}
	if len(svc.ListTransfers()) != 0 {
		t.Fatal("删除后记录应为空")
	}
}

func TestRemoveLiveTransferRejected(t *testing.T) {
	svc := NewService(nil, nil, nil)
	svc.jobMu.Lock()
	svc.jobs = append(svc.jobs, &transferJob{
		TransferJob: TransferJob{ID: "job-running", Status: "running", Direction: "import", Src: "/tmp/a", Dst: "/tmp/b"},
		done:        make(chan struct{}),
		conflictCh:  make(chan string, 1),
	})
	svc.jobMu.Unlock()
	if err := svc.RemoveTransfer("job-running"); err == nil {
		t.Fatal("进行中的任务不应直接删除")
	}
	if _, err := svc.RetryTransfer("job-running"); err == nil {
		t.Fatal("进行中的任务不应重试")
	}
}

func TestImportConflictWaitsForChoice(t *testing.T) {
	srcRoot := t.TempDir()
	dstRoot := t.TempDir()
	src := filepath.Join(srcRoot, "note.txt")
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dstRoot, "note.txt")
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService(nil, nil, nil)
	jobs, err := svc.EnqueueImports([]string{src}, dstRoot)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	status := ""
	for time.Now().Before(deadline) {
		list := svc.ListTransfers()
		if len(list) == 1 {
			status = list[0].Status
			if status == "conflict" || status == "done" || status == "failed" {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status != "conflict" {
		t.Fatalf("同名目标应等待用户选择，当前状态 %s", status)
	}
	if err := svc.ResolveTransferConflict(jobs[0].ID, "skip", false); err != nil {
		t.Fatal(err)
	}
	if err := svc.waitJob(jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old" {
		t.Fatalf("跳过后应保留原文件，得到 %s", got)
	}
}
