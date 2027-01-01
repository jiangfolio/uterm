package sftp

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

// TestHashLocalFile 本地哈希应与标准 SHA-256 一致。
func TestHashLocalFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "payload.bin")
	raw := []byte("uterm-sftp-hash")
	if err := os.WriteFile(target, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sum, n, err := hashLocalFile(target)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(raw)
	if n != int64(len(raw)) {
		t.Fatalf("size = %d", n)
	}
	if !hashEqual(sum, want[:]) {
		t.Fatalf("hash mismatch")
	}
}

// TestTempAndReplaceLocal 校验通过前写临时文件，替换后目标内容正确。
func TestTempAndReplaceLocal(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "dest.txt")
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp := localTempPath(dst)
	if filepath.Base(tmp) != ".dest.txt.uterm-part" {
		t.Fatalf("temp = %s", tmp)
	}
	if err := os.WriteFile(tmp, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := replaceLocal(tmp, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("dest = %s", got)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("temp should be renamed away")
	}
}

func TestRemoteTempPath(t *testing.T) {
	if got := remoteTempPath("/home/a/file.txt"); got != "/home/a/.file.txt.uterm-part" {
		t.Fatalf("temp = %s", got)
	}
}

func TestSafeRelAndJoin(t *testing.T) {
	if safeRel("../etc/passwd") || safeRel("/abs") || !safeRel("a/b") {
		t.Fatal("safeRel rejected or accepted the wrong path")
	}
	root := t.TempDir()
	got, err := joinLocalUnder(root, "a/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "b.txt" {
		t.Fatalf("join = %s", got)
	}
	if _, err := joinLocalUnder(root, "../outside"); err == nil {
		t.Fatal("expected escape path to fail")
	}
	remote, err := joinRemoteUnder("/home/a", "dir/file")
	if err != nil || remote != "/home/a/dir/file" {
		t.Fatalf("remote = %s err=%v", remote, err)
	}
}

func TestScanLocalTree(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, total, isDir, err := scanLocalTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if !isDir || total != 2 {
		t.Fatalf("dir=%v total=%d", isDir, total)
	}
	var files, dirs int
	for _, entry := range entries {
		if entry.isDir {
			dirs++
			continue
		}
		files++
	}
	if files != 1 || dirs < 2 {
		t.Fatalf("files=%d dirs=%d entries=%d", files, dirs, len(entries))
	}
}

func TestImportFolder(t *testing.T) {
	srcRoot := t.TempDir()
	dstRoot := t.TempDir()
	src := filepath.Join(srcRoot, "pack")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService(nil, nil, nil)
	jobs, err := svc.EnqueueImports([]string{src}, dstRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d", len(jobs))
	}
	if err := svc.waitJob(jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dstRoot, "pack", "sub", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("content = %s", got)
	}
}

func TestScanLocalTreeFollowsDirSymlink(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}
	entries, total, isDir, err := scanLocalTree(link)
	if err != nil {
		t.Fatal(err)
	}
	if !isDir || total != 2 {
		t.Fatalf("dir=%v total=%d", isDir, total)
	}
	var files int
	for _, entry := range entries {
		if !entry.isDir {
			files++
		}
	}
	if files != 1 {
		t.Fatalf("files=%d entries=%d", files, len(entries))
	}
}

func TestImportKeepsFileAndFolderKinds(t *testing.T) {
	srcRoot := t.TempDir()
	dstRoot := t.TempDir()
	fileSrc := filepath.Join(srcRoot, "note.txt")
	if err := os.WriteFile(fileSrc, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirSrc := filepath.Join(srcRoot, "pack")
	if err := os.Mkdir(dirSrc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirSrc, "a.txt"), []byte("dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService(nil, nil, nil)
	jobs, err := svc.EnqueueImports([]string{fileSrc, dirSrc}, dstRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("jobs = %d", len(jobs))
	}
	for _, job := range jobs {
		if err := svc.waitJob(job.ID); err != nil {
			t.Fatal(err)
		}
	}
	fileInfo, err := os.Stat(filepath.Join(dstRoot, "note.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if fileInfo.IsDir() {
		t.Fatal("file was written as directory")
	}
	dirInfo, err := os.Stat(filepath.Join(dstRoot, "pack"))
	if err != nil {
		t.Fatal(err)
	}
	if !dirInfo.IsDir() {
		t.Fatal("folder was written as file")
	}
	got, err := os.ReadFile(filepath.Join(dstRoot, "pack", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "dir" {
		t.Fatalf("content = %s", got)
	}
}

func TestParseSHA256AndQuote(t *testing.T) {
	sum := parseSHA256("2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae  file")
	if len(sum) != 32 {
		t.Fatalf("sum len = %d", len(sum))
	}
	if got := shellQuote("a'b"); got != `'a'"'"'b'` {
		t.Fatalf("quote = %s", got)
	}
}
