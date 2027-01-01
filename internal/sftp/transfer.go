package sftp

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const (
	hashBufSize     = 256 * 1024
	progressMinWait = 150 * time.Millisecond
	tempSuffix      = ".uterm-part"
)

// sizedReader 让 SFTP 并发写入仍能读到源文件大小，从而走高速路径。
type sizedReader struct {
	r    io.Reader
	size int64
}

func (s sizedReader) Read(p []byte) (int, error) { return s.r.Read(p) }
func (s sizedReader) Size() int64                { return s.size }

// progressMeter 按间隔上报传输进度，避免每个数据包都打事件。
type progressMeter struct {
	written int64
	base    int64
	total   int64
	last    time.Time
	emit    func(written, total int64, phase string, done bool)
}

func (m *progressMeter) add(n int) {
	if m == nil || n <= 0 {
		return
	}
	m.written += int64(n)
	if m.emit == nil {
		return
	}
	if time.Since(m.last) < progressMinWait {
		return
	}
	m.emit(m.base+m.written, m.total, "copy", false)
	m.last = time.Now()
}

type meterReader struct {
	r io.Reader
	m *progressMeter
}

func (r meterReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.m.add(n)
	return n, err
}

type meterWriter struct {
	w io.Writer
	m *progressMeter
}

func (w meterWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	w.m.add(n)
	return n, err
}

type gatedReader struct {
	r   io.Reader
	job *transferJob
}

func (g gatedReader) Read(p []byte) (int, error) {
	if g.job != nil {
		if err := g.job.waitReady(); err != nil {
			return 0, err
		}
	}
	return g.r.Read(p)
}

type gatedWriter struct {
	w   io.Writer
	job *transferJob
}

func (g gatedWriter) Write(p []byte) (int, error) {
	if g.job != nil {
		if err := g.job.waitReady(); err != nil {
			return 0, err
		}
	}
	return g.w.Write(p)
}

/** 给传输流加上暂停和取消检查；没有任务时原样返回。 */
func gateReader(r io.Reader, job *transferJob) io.Reader {
	if job == nil {
		return r
	}
	return gatedReader{r: r, job: job}
}

func gateWriter(w io.Writer, job *transferJob) io.Writer {
	if job == nil {
		return w
	}
	return gatedWriter{w: w, job: job}
}

// remoteHasher 在一条 SSH 会话上计算远端哈希，避免每个文件都重新握手。
type remoteHasher struct {
	mu     sync.Mutex
	client *ssh.Client
	tool   string
}

func (s *Service) newRemoteHasher(item *remoteClient) *remoteHasher {
	if s.manager == nil || item == nil || item.session == "" {
		return &remoteHasher{}
	}
	client, err := s.manager.Client(item.session)
	if err != nil {
		return &remoteHasher{}
	}
	return &remoteHasher{client: client}
}

func (h *remoteHasher) hash(target string, size int64) []byte {
	if h == nil || h.client == nil || target == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	quoted := shellQuote(target)
	timeout := remoteHashTimeout(size)
	if h.tool == "" || h.tool == "sha256sum" {
		if sum := parseSHA256(runSSHOutput(h.client, "sha256sum -b -- "+quoted, timeout)); len(sum) == sha256.Size {
			h.tool = "sha256sum"
			return sum
		}
	}
	if h.tool == "" || h.tool == "shasum" {
		if sum := parseSHA256(runSSHOutput(h.client, "shasum -a 256 -- "+quoted, timeout)); len(sum) == sha256.Size {
			h.tool = "shasum"
			return sum
		}
	}
	return nil
}

// copyPath 上传或下载文件/文件夹，边传边算哈希，校验通过后再替换目标。
func (s *Service) copyPath(src, dst string, upload bool, item *remoteClient, job *transferJob) error {
	// 1. 确认连接，扫描源路径得到文件清单和总大小
	// 2. 目录先创建目标根，再按条目传输
	// 3. 每个文件写临时路径，流式哈希并校验目标
	// 4. 冲突时等待覆盖或跳过；失败不替换原文件
	if item == nil || item.client == nil {
		return fmt.Errorf("SFTP 未连接")
	}
	hasher := s.newRemoteHasher(item)
	var (
		entries []treeEntry
		total   int64
		isDir   bool
		err     error
	)
	if upload {
		entries, total, isDir, err = scanLocalTree(src)
	} else {
		entries, total, isDir, err = scanRemoteTree(item.client, src)
	}
	if err != nil {
		s.emitProgress(src, dst, 0, 0, "copy", true)
		return err
	}
	if job != nil {
		s.updateJobProgress(job, 0, total, "scan")
		s.setJobDir(job, isDir)
	}
	if !isDir {
		if len(entries) == 0 {
			return fmt.Errorf("只能传输普通文件")
		}
		if upload {
			err = s.uploadFile(entries[0].src, cleanRemotePath(dst), item, job, hasher, 0, entries[0].size)
		} else {
			err = s.downloadFile(entries[0].src, dst, item, job, hasher, 0, entries[0].size)
		}
		if err != nil {
			s.emitProgress(src, dst, 0, 0, "copy", true)
		}
		return err
	}

	if upload {
		if err := s.ensureRemoteDir(item, cleanRemotePath(dst)); err != nil {
			return err
		}
	} else if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("无法写入本地临时文件")
	}

	var written int64
	for _, entry := range entries {
		if job != nil {
			if err := job.waitReady(); err != nil {
				return err
			}
		}
		if entry.isDir {
			if upload {
				target, joinErr := joinRemoteUnder(cleanRemotePath(dst), entry.rel)
				if joinErr != nil {
					return joinErr
				}
				if err := item.client.MkdirAll(target); err != nil {
					return fmt.Errorf("无法写入远端临时文件")
				}
			} else {
				target, joinErr := joinLocalUnder(dst, entry.rel)
				if joinErr != nil {
					return joinErr
				}
				if err := os.MkdirAll(target, 0o755); err != nil {
					return fmt.Errorf("无法保存本地文件")
				}
			}
			continue
		}
		var target string
		if upload {
			target, err = joinRemoteUnder(cleanRemotePath(dst), entry.rel)
		} else {
			target, err = joinLocalUnder(dst, entry.rel)
		}
		if err != nil {
			return err
		}
		if upload {
			err = s.uploadFile(entry.src, target, item, job, hasher, written, total)
		} else {
			err = s.downloadFile(entry.src, target, item, job, hasher, written, total)
		}
		if err != nil {
			s.emitProgress(src, dst, written, total, "copy", true)
			return err
		}
		written += entry.size
	}
	if job != nil {
		s.updateJobProgress(job, written, total, "copy")
	}
	s.emitProgress(src, dst, written, total, "copy", true)
	return nil
}

// importPath 把本机拖入的文件或文件夹复制到当前本地目录。
func (s *Service) importPath(src, dst string, job *transferJob) error {
	// 1. 扫描源路径
	// 2. 目录则合并写入目标
	// 3. 每个文件本地复制并校验哈希
	entries, total, isDir, err := scanLocalTree(src)
	if err != nil {
		return err
	}
	if job != nil {
		s.updateJobProgress(job, 0, total, "scan")
		s.setJobDir(job, isDir)
	}
	if !isDir {
		if len(entries) == 0 {
			return fmt.Errorf("只能传输普通文件")
		}
		return s.importFile(entries[0].src, dst, job, 0, entries[0].size)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("无法保存本地文件")
	}
	var written int64
	for _, entry := range entries {
		if job != nil {
			if err := job.waitReady(); err != nil {
				return err
			}
		}
		target, joinErr := joinLocalUnder(dst, entry.rel)
		if joinErr != nil {
			return joinErr
		}
		if entry.isDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("无法保存本地文件")
			}
			continue
		}
		if err := s.importFile(entry.src, target, job, written, total); err != nil {
			return err
		}
		written += entry.size
	}
	if job != nil {
		s.updateJobProgress(job, written, total, "copy")
	}
	return nil
}

func (s *Service) ensureRemoteDir(item *remoteClient, dir string) error {
	info, err := item.client.Stat(dir)
	if err == nil {
		if !remoteIsDir(item.client, dir, info) {
			return fmt.Errorf("目标类型冲突")
		}
		return nil
	}
	if err := item.client.MkdirAll(dir); err != nil {
		return fmt.Errorf("无法写入远端临时文件")
	}
	return nil
}

// uploadFile 把本地文件传到远端临时路径，校验通过后再替换目标。
func (s *Service) uploadFile(localPath, remotePath string, item *remoteClient, job *transferJob, hasher *remoteHasher, base, total int64) error {
	// 1. 确认本地源是普通文件，冲突时询问覆盖或跳过
	// 2. 立刻并发写入远端临时文件，边传边算哈希
	// 3. 优先让远端计算目标哈希，失败再 SFTP 读回校验
	// 4. 通过后按原权限替换目标；失败删除临时文件
	abs, err := filepath.Abs(localPath)
	if err != nil || abs == "" {
		return fmt.Errorf("本地路径无效")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("本地文件不存在")
	}
	if localIsDir(abs, info) || !info.Mode().IsRegular() {
		return fmt.Errorf("只能传输普通文件")
	}
	if total <= 0 {
		total = info.Size()
	}
	skip, err := s.resolveConflict(job, remotePath, true, item, false)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}

	tmp := remoteTempPath(remotePath)
	_ = item.client.Remove(tmp)
	committed := false
	defer func() {
		if !committed {
			_ = item.client.Remove(tmp)
		}
	}()

	src, err := os.Open(abs)
	if err != nil {
		return fmt.Errorf("无法读取本地文件")
	}
	defer src.Close()

	dst, err := item.client.Create(tmp)
	if err != nil {
		return fmt.Errorf("无法写入远端临时文件")
	}

	meter := s.newProgressMeter(abs, remotePath, base, total, job)
	stream := sha256.New()
	reader := sizedReader{
		r:    io.TeeReader(meterReader{r: gateReader(src, job), m: meter}, stream),
		size: info.Size(),
	}
	written, copyErr := dst.ReadFrom(reader)
	if copyErr != nil {
		_ = dst.Truncate(0)
	}
	closeErr := dst.Close()
	if copyErr != nil {
		if job != nil && job.cancelled() {
			return fmt.Errorf("传输已取消")
		}
		return fmt.Errorf("上传失败")
	}
	if closeErr != nil {
		return fmt.Errorf("上传失败")
	}
	if written != info.Size() {
		return fmt.Errorf("上传大小不一致")
	}
	streamSum := stream.Sum(nil)

	s.emitProgress(abs, remotePath, base+written, total, "verify", false)
	if job != nil {
		s.updateJobProgress(job, base+written, total, "verify")
	}
	dstSum, err := s.hashRemotePreferFast(item, hasher, tmp, info.Size())
	if err != nil {
		return fmt.Errorf("无法校验远端文件")
	}
	if !hashEqual(streamSum, dstSum) {
		log.Printf("sftp upload dest hash mismatch src=%s dst=%s src_sha=%s dst_sha=%s", abs, remotePath, shortHash(streamSum), shortHash(dstSum))
		return fmt.Errorf("传输校验失败")
	}
	if err := item.client.Chmod(tmp, info.Mode().Perm()); err != nil {
		log.Printf("sftp upload chmod tmp=%s err=%v", tmp, err)
	}
	if dest, destErr := item.client.Lstat(remotePath); destErr == nil && remoteIsDir(item.client, remotePath, dest) {
		return fmt.Errorf("目标类型冲突")
	}
	if err := replaceRemote(item.client, tmp, remotePath); err != nil {
		return fmt.Errorf("无法替换远端文件")
	}
	committed = true
	s.emitProgress(abs, remotePath, base+written, total, "copy", base+written >= total)
	return nil
}

// downloadFile 把远端文件下到本地临时路径，校验通过后再替换目标。
func (s *Service) downloadFile(remotePath, localPath string, item *remoteClient, job *transferJob, hasher *remoteHasher, base, total int64) error {
	// 1. 确认远端源是普通文件，并立刻开始下载
	// 2. 远端源哈希与传输重叠计算，不挡住开传
	// 3. 并发读取写入本地临时文件，边下边算哈希
	// 4. Sync 后核大小和哈希，通过后再替换目标
	info, err := item.client.Lstat(remotePath)
	if err != nil {
		return fmt.Errorf("远端文件不存在")
	}
	if remoteIsDir(item.client, remotePath, info) || !remoteIsRegular(item.client, remotePath, info) {
		return fmt.Errorf("只能传输普通文件")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		followed, followErr := item.client.Stat(remotePath)
		if followErr != nil {
			return fmt.Errorf("远端文件不存在")
		}
		info = followed
	}
	if total <= 0 {
		total = info.Size()
	}

	abs, err := filepath.Abs(localPath)
	if err != nil || abs == "" {
		return fmt.Errorf("本地路径无效")
	}
	if dest, destErr := os.Lstat(abs); destErr == nil && localIsDir(abs, dest) {
		return fmt.Errorf("目标类型冲突")
	}
	skip, err := s.resolveConflict(job, abs, false, item, true)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}

	srcHash := make(chan []byte, 1)
	go func() {
		srcHash <- hasher.hash(remotePath, info.Size())
	}()

	tmp := localTempPath(abs)
	_ = os.Remove(tmp)
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmp)
		}
	}()

	src, err := item.client.Open(remotePath)
	if err != nil {
		return fmt.Errorf("无法读取远端文件")
	}
	defer src.Close()

	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("无法写入本地临时文件")
	}

	meter := s.newProgressMeter(remotePath, abs, base, total, job)
	stream := sha256.New()
	writer := gateWriter(io.MultiWriter(dst, stream, meterWriter{w: io.Discard, m: meter}), job)
	written, copyErr := src.WriteTo(writer)
	syncErr := dst.Sync()
	closeErr := dst.Close()
	srcSum := <-srcHash
	if copyErr != nil {
		if job != nil && job.cancelled() {
			return fmt.Errorf("传输已取消")
		}
		return fmt.Errorf("下载失败")
	}
	if syncErr != nil || closeErr != nil {
		return fmt.Errorf("无法保存本地文件")
	}
	if written != info.Size() {
		return fmt.Errorf("下载大小不一致")
	}

	s.emitProgress(remotePath, abs, base+written, total, "verify", false)
	if job != nil {
		s.updateJobProgress(job, base+written, total, "verify")
	}
	streamSum := stream.Sum(nil)
	if len(srcSum) == sha256.Size && !hashEqual(srcSum, streamSum) {
		log.Printf("sftp download source hash mismatch src=%s dst=%s src_sha=%s dst_sha=%s", remotePath, abs, shortHash(srcSum), shortHash(streamSum))
		return fmt.Errorf("传输校验失败")
	}
	if len(srcSum) != sha256.Size {
		fallback, _, hashErr := hashRemoteFile(item.client, remotePath)
		if hashErr != nil {
			return fmt.Errorf("无法校验远端文件")
		}
		if !hashEqual(fallback, streamSum) {
			return fmt.Errorf("传输校验失败")
		}
	}
	if err := replaceLocal(tmp, abs); err != nil {
		return fmt.Errorf("无法替换本地文件")
	}
	committed = true
	s.emitProgress(remotePath, abs, base+written, total, "copy", base+written >= total)
	return nil
}

// importFile 本地复制单个文件，校验通过后再替换目标。
func (s *Service) importFile(localPath, destPath string, job *transferJob, base, total int64) error {
	abs, err := filepath.Abs(localPath)
	if err != nil || abs == "" {
		return fmt.Errorf("本地路径无效")
	}
	dst, err := filepath.Abs(destPath)
	if err != nil || dst == "" {
		return fmt.Errorf("本地路径无效")
	}
	if abs == dst {
		return nil
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("本地文件不存在")
	}
	if localIsDir(abs, info) || !info.Mode().IsRegular() {
		return fmt.Errorf("只能传输普通文件")
	}
	if total <= 0 {
		total = info.Size()
	}
	if dest, destErr := os.Lstat(dst); destErr == nil && localIsDir(dst, dest) {
		return fmt.Errorf("目标类型冲突")
	}
	skip, err := s.resolveConflict(job, dst, false, nil, true)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}

	tmp := localTempPath(dst)
	_ = os.Remove(tmp)
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmp)
		}
	}()

	src, err := os.Open(abs)
	if err != nil {
		return fmt.Errorf("无法读取本地文件")
	}
	defer src.Close()
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("无法写入本地临时文件")
	}
	meter := s.newProgressMeter(abs, dst, base, total, job)
	stream := sha256.New()
	writer := gateWriter(io.MultiWriter(out, stream, meterWriter{w: io.Discard, m: meter}), job)
	written, copyErr := io.Copy(writer, src)
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		if job != nil && job.cancelled() {
			return fmt.Errorf("传输已取消")
		}
		return fmt.Errorf("无法保存本地文件")
	}
	if syncErr != nil || closeErr != nil {
		return fmt.Errorf("无法保存本地文件")
	}
	if written != info.Size() {
		return fmt.Errorf("下载大小不一致")
	}
	dstSum, dstSize, err := hashLocalFile(tmp)
	if err != nil {
		return fmt.Errorf("无法校验本地文件")
	}
	if dstSize != written || !hashEqual(stream.Sum(nil), dstSum) {
		return fmt.Errorf("传输校验失败")
	}
	if err := replaceLocal(tmp, dst); err != nil {
		return fmt.Errorf("无法替换本地文件")
	}
	committed = true
	s.emitProgress(abs, dst, base+written, total, "copy", base+written >= total)
	return nil
}

func (s *Service) newProgressMeter(src, dst string, base, total int64, job *transferJob) *progressMeter {
	meter := &progressMeter{base: base, total: total, last: time.Now()}
	meter.emit = func(written, total int64, phase string, done bool) {
		if job != nil {
			s.updateJobProgress(job, written, total, phase)
		}
		s.emitProgress(src, dst, written, total, phase, done)
	}
	if job != nil {
		s.updateJobProgress(job, base, total, "copy")
	}
	s.emitProgress(src, dst, base, total, "copy", false)
	return meter
}

func (s *Service) emitProgress(src, dst string, written, total int64, phase string, done bool) {
	if s.app == nil {
		return
	}
	s.app.Event.Emit("sftp:progress", map[string]any{
		"src":     src,
		"dst":     dst,
		"written": written,
		"total":   total,
		"phase":   phase,
		"done":    done,
	})
}

// hashLocalFile 从本地磁盘计算 SHA-256，不占用网络。
func hashLocalFile(target string) ([]byte, int64, error) {
	file, err := os.Open(target)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	return hashReader(file)
}

// hashRemotePreferFast 优先让远端自己算哈希，避免再把文件拉回来一遍。
func (s *Service) hashRemotePreferFast(item *remoteClient, hasher *remoteHasher, target string, size int64) ([]byte, error) {
	if hasher != nil {
		if sum := hasher.hash(target, size); len(sum) == sha256.Size {
			return sum, nil
		}
	}
	sum, _, err := hashRemoteFile(item.client, target)
	return sum, err
}

func remoteHashTimeout(size int64) time.Duration {
	timeout := 15*time.Second + time.Duration(size/(8<<20))*time.Second
	if timeout > 3*time.Minute {
		return 3 * time.Minute
	}
	return timeout
}

func runSSHOutput(client *ssh.Client, command string, timeout time.Duration) string {
	session, err := client.NewSession()
	if err != nil {
		return ""
	}
	defer session.Close()
	done := make(chan []byte, 1)
	go func() {
		out, _ := session.CombinedOutput(command)
		done <- out
	}()
	select {
	case out := <-done:
		return string(out)
	case <-time.After(timeout):
		_ = session.Close()
		return ""
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func parseSHA256(raw string) []byte {
	for _, field := range strings.Fields(raw) {
		if len(field) != sha256.Size*2 {
			continue
		}
		sum, err := hex.DecodeString(field)
		if err == nil && len(sum) == sha256.Size {
			return sum
		}
	}
	return nil
}

// hashRemoteFile 用并发读计算远端 SHA-256，供命令不可用时兜底。
func hashRemoteFile(client *sftp.Client, target string) ([]byte, int64, error) {
	file, err := client.Open(target)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	sum := sha256.New()
	n, err := file.WriteTo(sum)
	if err != nil {
		return nil, n, err
	}
	return sum.Sum(nil), n, nil
}

func hashReader(r io.Reader) ([]byte, int64, error) {
	sum := sha256.New()
	buf := make([]byte, hashBufSize)
	n, err := io.CopyBuffer(sum, r, buf)
	if err != nil {
		return nil, n, err
	}
	return sum.Sum(nil), n, nil
}

func hashEqual(a, b []byte) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare(a, b) == 1
}

func shortHash(sum []byte) string {
	text := hex.EncodeToString(sum)
	if len(text) > 12 {
		return text[:12]
	}
	return text
}

func localTempPath(dst string) string {
	return filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+tempSuffix)
}

func remoteTempPath(dst string) string {
	return path.Join(path.Dir(dst), "."+path.Base(dst)+tempSuffix)
}

// replaceLocal 先把目标挪到备份，再换上已校验的临时文件，失败时尽量还原。
func replaceLocal(tmp, dst string) error {
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return os.Rename(tmp, dst)
	}
	bak := dst + ".uterm-replace"
	_ = os.Remove(bak)
	if err := os.Rename(dst, bak); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(bak, dst)
		return err
	}
	_ = os.Remove(bak)
	return nil
}

// replaceRemote 优先用 posix-rename 覆盖目标，不支持时再删旧文件后改名。
func replaceRemote(client *sftp.Client, tmp, dst string) error {
	if _, ok := client.HasExtension("posix-rename@openssh.com"); ok {
		if err := client.PosixRename(tmp, dst); err == nil {
			return nil
		}
	}
	if _, err := client.Stat(dst); err == nil {
		if err := client.Remove(dst); err != nil {
			return err
		}
	}
	return client.Rename(tmp, dst)
}
