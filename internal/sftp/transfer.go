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
	m.emit(m.written, m.total, "copy", false)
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

// copyFile 上传或下载单个普通文件，并在传输前后校验 SHA-256。
func (s *Service) copyFile(src, dst string, upload bool, item *remoteClient, job *transferJob) error {
	// 1. 校验源文件存在且不是目录
	// 2. 传输前计算源哈希：本地读磁盘，远端尽量让服务器自己算
	// 3. 用并发读写把内容写到临时文件，同时上报进度
	// 4. 传输后再算目标哈希，不一致则删临时文件并拒绝替换
	// 5. 校验通过后原子替换目标，避免半成品覆盖原文件
	if item == nil || item.client == nil {
		return fmt.Errorf("SFTP 未连接")
	}
	var err error
	if upload {
		err = s.uploadFile(src, cleanRemotePath(dst), item, job)
	} else {
		err = s.downloadFile(cleanRemotePath(src), dst, item, job)
	}
	if err != nil {
		s.emitProgress(src, dst, 0, 0, "copy", true)
	}
	return err
}

// uploadFile 把本地文件传到远端临时路径，校验通过后再替换目标。
func (s *Service) uploadFile(localPath, remotePath string, item *remoteClient, job *transferJob) error {
	// 1. 确认本地源是普通文件，并记下大小与权限
	// 2. 传输前计算本地 SHA-256
	// 3. 并发写入远端临时文件，边传边算哈希
	// 4. 优先让远端计算目标哈希，失败再 SFTP 读回校验
	// 5. 通过后按原权限替换目标
	abs, err := filepath.Abs(localPath)
	if err != nil || abs == "" {
		return fmt.Errorf("本地路径无效")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("本地文件不存在")
	}
	if info.IsDir() {
		return fmt.Errorf("不能传输文件夹")
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("只能传输普通文件")
	}

	srcSum, srcSize, err := hashLocalFile(abs)
	if err != nil {
		return fmt.Errorf("无法计算本地文件哈希")
	}
	if srcSize != info.Size() {
		return fmt.Errorf("本地文件在传输前发生变化")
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

	meter := s.newProgressMeter(abs, remotePath, srcSize, job)
	stream := sha256.New()
	reader := sizedReader{
		r:    io.TeeReader(meterReader{r: gateReader(src, job), m: meter}, stream),
		size: srcSize,
	}
	written, copyErr := dst.ReadFrom(reader)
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
	if written != srcSize {
		return fmt.Errorf("上传大小不一致")
	}
	if !hashEqual(srcSum, stream.Sum(nil)) {
		log.Printf("sftp upload stream hash mismatch src=%s dst=%s", abs, remotePath)
		return fmt.Errorf("传输校验失败")
	}

	s.emitProgress(abs, remotePath, written, srcSize, "verify", false)
	dstSum, err := s.hashRemotePreferFast(item, tmp, srcSize)
	if err != nil {
		return fmt.Errorf("无法校验远端文件")
	}
	if !hashEqual(srcSum, dstSum) {
		log.Printf("sftp upload dest hash mismatch src=%s dst=%s src_sha=%s dst_sha=%s", abs, remotePath, shortHash(srcSum), shortHash(dstSum))
		return fmt.Errorf("传输校验失败")
	}
	if err := item.client.Chmod(tmp, info.Mode().Perm()); err != nil {
		log.Printf("sftp upload chmod tmp=%s err=%v", tmp, err)
	}
	if err := replaceRemote(item.client, tmp, remotePath); err != nil {
		return fmt.Errorf("无法替换远端文件")
	}
	committed = true
	s.emitProgress(abs, remotePath, written, srcSize, "copy", true)
	return nil
}

// downloadFile 把远端文件下到本地临时路径，校验通过后再替换目标。
func (s *Service) downloadFile(remotePath, localPath string, item *remoteClient, job *transferJob) error {
	// 1. 确认远端源是普通文件
	// 2. 能在远端直接算哈希时先取传输前摘要，避免再下载一遍
	// 3. 并发读取远端并写入本地临时文件，边下边算哈希
	// 4. 再读本地临时文件，与传输流和远端摘要比对
	// 5. 通过后替换本地目标
	info, err := item.client.Stat(remotePath)
	if err != nil {
		return fmt.Errorf("远端文件不存在")
	}
	if info.IsDir() {
		return fmt.Errorf("不能传输文件夹")
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("只能传输普通文件")
	}

	srcSum := s.remoteSHA256(item, remotePath, info.Size())

	abs, err := filepath.Abs(localPath)
	if err != nil || abs == "" {
		return fmt.Errorf("本地路径无效")
	}
	if dest, destErr := os.Stat(abs); destErr == nil && dest.IsDir() {
		return fmt.Errorf("不能覆盖本地目录")
	}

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

	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("无法写入本地临时文件")
	}

	meter := s.newProgressMeter(remotePath, abs, info.Size(), job)
	stream := sha256.New()
	writer := io.MultiWriter(dst, stream, meterWriter{w: io.Discard, m: meter})
	written, copyErr := io.Copy(writer, gateReader(src, job))
	syncErr := dst.Sync()
	closeErr := dst.Close()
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

	s.emitProgress(remotePath, abs, written, info.Size(), "verify", false)
	dstSum, dstSize, err := hashLocalFile(tmp)
	if err != nil {
		return fmt.Errorf("无法校验本地文件")
	}
	streamSum := stream.Sum(nil)
	if dstSize != written || !hashEqual(streamSum, dstSum) {
		log.Printf("sftp download hash mismatch src=%s dst=%s stream_sha=%s dst_sha=%s", remotePath, abs, shortHash(streamSum), shortHash(dstSum))
		return fmt.Errorf("传输校验失败")
	}
	if len(srcSum) > 0 && !hashEqual(srcSum, dstSum) {
		log.Printf("sftp download source hash mismatch src=%s dst=%s src_sha=%s dst_sha=%s", remotePath, abs, shortHash(srcSum), shortHash(dstSum))
		return fmt.Errorf("传输校验失败")
	}
	if err := replaceLocal(tmp, abs); err != nil {
		return fmt.Errorf("无法替换本地文件")
	}
	committed = true
	s.emitProgress(remotePath, abs, written, info.Size(), "copy", true)
	return nil
}

func (s *Service) newProgressMeter(src, dst string, total int64, job *transferJob) *progressMeter {
	meter := &progressMeter{total: total, last: time.Now()}
	meter.emit = func(written, total int64, phase string, done bool) {
		if job != nil {
			s.updateJobProgress(job, written, total, phase)
		}
		s.emitProgress(src, dst, written, total, phase, done)
	}
	if job != nil {
		s.updateJobProgress(job, 0, total, "copy")
	}
	s.emitProgress(src, dst, 0, total, "copy", false)
	return meter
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

/** 给传输流加上暂停和取消检查；没有任务时原样返回。 */
func gateReader(r io.Reader, job *transferJob) io.Reader {
	if job == nil {
		return r
	}
	return gatedReader{r: r, job: job}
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
func (s *Service) hashRemotePreferFast(item *remoteClient, target string, size int64) ([]byte, error) {
	// 1. 远端有 sha256sum/shasum 时直接取摘要，不占传输带宽
	// 2. 命令不可用时再用 SFTP 并发读回计算
	if sum := s.remoteSHA256(item, target, size); len(sum) == sha256.Size {
		return sum, nil
	}
	sum, _, err := hashRemoteFile(item.client, target)
	return sum, err
}

// remoteSHA256 在独立 SSH 会话里计算远端文件哈希；失败返回空，由调用方回退。
func (s *Service) remoteSHA256(item *remoteClient, target string, size int64) []byte {
	// 1. 取当前 SFTP 对应的 SSH 连接
	// 2. 按超时执行哈希命令，路径做 shell 引用
	// 3. 解析 64 位十六进制摘要
	if s.manager == nil || item == nil || item.session == "" || target == "" {
		return nil
	}
	client, err := s.manager.Client(item.session)
	if err != nil || client == nil {
		return nil
	}
	quoted := shellQuote(target)
	timeout := remoteHashTimeout(size)
	if sum := parseSHA256(runSSHOutput(client, "sha256sum -b -- "+quoted, timeout)); len(sum) == sha256.Size {
		return sum
	}
	return parseSHA256(runSSHOutput(client, "shasum -a 256 -- "+quoted, timeout))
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

// hashRemoteFile 用并发读计算远端 SHA-256，供上传后校验目标。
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
	// 1. 目标不存在则直接改名
	// 2. 目标存在则先改名为备份，再把临时文件换成目标
	// 3. 替换失败时还原备份，成功后再删备份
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
	// 1. 服务器支持 posix-rename 时直接覆盖
	// 2. 否则先删目标再改名，避免目标已存在导致失败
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
