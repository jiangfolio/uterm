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

func TestParseSHA256AndQuote(t *testing.T) {
	sum := parseSHA256("2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae  file")
	if len(sum) != 32 {
		t.Fatalf("sum len = %d", len(sum))
	}
	if got := shellQuote("a'b"); got != `'a'"'"'b'` {
		t.Fatalf("quote = %s", got)
	}
}
