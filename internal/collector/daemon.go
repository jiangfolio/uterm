package collector

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const agentVersion = "0.1.7"

// Version 返回采集 Agent 版本。
func Version() string {
	return agentVersion
}

// StartDaemon 以后台进程启动采集循环。已在运行则直接返回。
func StartDaemon(intervalSec int) error {
	// 1. 已在运行则保持现状
	// 2. 派生新会话，避免随 SSH 断开退出
	// 3. 等待 pid 文件出现
	if intervalSec < 2 {
		intervalSec = 5
	}
	if intervalSec > 60 {
		intervalSec = 60
	}
	if running, _ := IsRunning(); running {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "run", "--interval", strconv.Itoa(intervalSec))
	cmd.Env = append(os.Environ(), "UTERM_AGENT_FOREGROUND=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法启动采集 Agent")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if running, _ := IsRunning(); running {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("采集 Agent 启动超时")
}

// RunLoop 前台持续采集，直到收到停止信号或 stop 命令删掉 pid。
func RunLoop(intervalSec int) error {
	// 1. 写入 pid 并打开样本库
	// 2. 按间隔采集、落盘、清理过期样本
	// 3. 发现 pid 文件被删则退出
	if intervalSec < 2 {
		intervalSec = 5
	}
	pidPath, err := PIDPath()
	if err != nil {
		return err
	}
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	defer os.Remove(pidPath)
	dbPath, err := AgentDBPath()
	if err != nil {
		return err
	}
	db, err := OpenDB(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	col := New()
	defer col.Close()
	opt := LoadOptions()
	if opt.IntervalSec >= 2 {
		intervalSec = opt.IntervalSec
	}
	ticker := time.NewTicker(time.Duration(intervalSec) * time.Second)
	defer ticker.Stop()
	take := func() {
		opt = LoadOptions()
		if opt.IntervalSec >= 2 && opt.IntervalSec != intervalSec {
			intervalSec = opt.IntervalSec
			ticker.Reset(time.Duration(intervalSec) * time.Second)
		}
		snap, snapErr := col.SnapshotWith(opt)
		if snapErr != nil {
			return
		}
		_, _ = db.Insert(snap)
		_ = db.PruneHours(opt.RetainHours)
	}
	take()
	for {
		select {
		case <-ticker.C:
			if _, err := os.Stat(pidPath); err != nil {
				return nil
			}
			raw, _ := os.ReadFile(pidPath)
			if strings.TrimSpace(string(raw)) != strconv.Itoa(os.Getpid()) {
				return nil
			}
			take()
		}
	}
}

// StopDaemon 按 pid 文件停止采集进程。
func StopDaemon() error {
	pidPath, err := PIDPath()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		_ = os.Remove(pidPath)
		return nil
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	_ = os.Remove(pidPath)
	if pid <= 0 {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return nil
	}
	_ = proc.Signal(syscall.SIGTERM)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := proc.Signal(syscall.Signal(0)); err != nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = proc.Kill()
	return nil
}

// IsRunning 判断 pid 文件对应进程是否仍存活。
func IsRunning() (bool, int) {
	pidPath, err := PIDPath()
	if err != nil {
		return false, 0
	}
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		return false, 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	if pid <= 0 {
		return false, 0
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false, 0
	}
	if err := proc.Signal(syscall.Signal(0)); err != nil {
		return false, 0
	}
	return true, pid
}

// CurrentStatus 返回版本、运行状态和最新序号。
func CurrentStatus() Status {
	running, pid := IsRunning()
	status := Status{Version: Version(), Running: running, PID: pid}
	dbPath, err := AgentDBPath()
	if err != nil {
		return status
	}
	db, err := OpenDB(dbPath)
	if err != nil {
		status.LastError = err.Error()
		return status
	}
	defer db.Close()
	status.LastSeq = db.LastSeq()
	return status
}

// PullJSON 拉取指定序号之后的样本 JSON。
func PullJSON(after int64) ([]byte, error) {
	dbPath, err := AgentDBPath()
	if err != nil {
		return nil, err
	}
	db, err := OpenDB(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	list, err := db.After(after, 200)
	if err != nil {
		return nil, err
	}
	return json.Marshal(list)
}

// PurgeData 删除远端样本库。
func PurgeData() error {
	dbPath, err := AgentDBPath()
	if err != nil {
		return err
	}
	_ = os.Remove(dbPath)
	return nil
}
