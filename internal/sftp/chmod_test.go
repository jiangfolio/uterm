package sftp

import (
	"os"
	"path/filepath"
	"testing"
)

// TestUnixFileMode 拒绝越界权限，并保留特殊位。
func TestUnixFileMode(t *testing.T) {
	if _, err := unixFileMode(-1); err == nil {
		t.Fatal("expected invalid mode")
	}
	if _, err := unixFileMode(0o10000); err == nil {
		t.Fatal("expected invalid mode")
	}
	mode, err := unixFileMode(0o4755)
	if err != nil {
		t.Fatal(err)
	}
	if mode.Perm() != 0o755 || mode&os.ModeSetuid == 0 {
		t.Fatalf("mode = %v", mode)
	}
	if unixModeBits(mode) != 0o4755 {
		t.Fatalf("bits = %o", unixModeBits(mode))
	}
}

// TestChmodLocalRecursive 目录递归改权限时跳过内部符号链接。
func TestChmodLocalRecursive(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "dir")
	nested := filepath.Join(dir, "nested.txt")
	link := filepath.Join(dir, "link")
	outside := filepath.Join(root, "outside.txt")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("o"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	svc := &Service{}
	if err := svc.ChmodLocal([]string{dir}, 0o700, true); err != nil {
		t.Fatal(err)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("dir perm = %o", dirInfo.Mode().Perm())
	}
	nestedInfo, err := os.Stat(nested)
	if err != nil {
		t.Fatal(err)
	}
	if nestedInfo.Mode().Perm() != 0o700 {
		t.Fatalf("nested perm = %o", nestedInfo.Mode().Perm())
	}
	outsideInfo, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	if outsideInfo.Mode().Perm() != 0o644 {
		t.Fatalf("symlink target perm changed: %o", outsideInfo.Mode().Perm())
	}
}

// TestSudoChmodCommand 路径必须被单引号包裹，避免拼进 shell。
func TestSudoChmodCommand(t *testing.T) {
	cmd := sudoChmodCommand([]string{"/tmp/a b", "/tmp/c'd"}, 0o644, false, true)
	if cmd != "sudo -n chmod 0644 -- '/tmp/a b' '/tmp/c'\"'\"'d'" {
		t.Fatalf("cmd = %s", cmd)
	}
}

func TestUniqueNonEmpty(t *testing.T) {
	got := uniqueNonEmpty([]string{" a ", "", "a", "b", "a"})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got = %#v", got)
	}
}
