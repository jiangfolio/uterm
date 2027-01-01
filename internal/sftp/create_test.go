package sftp

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCreateLocal 创建空文件，重名和穿越路径都要拒绝。
func TestCreateLocal(t *testing.T) {
	root := t.TempDir()
	svc := &Service{}
	target := filepath.Join(root, "note.txt")
	if err := svc.CreateLocal(target); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.IsDir() || info.Size() != 0 {
		t.Fatalf("created = dir:%v size:%d", info.IsDir(), info.Size())
	}
	if err := svc.CreateLocal(target); err == nil || err.Error() != "名称已存在" {
		t.Fatalf("duplicate err = %v", err)
	}
	folder := filepath.Join(root, "docs")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateLocal(folder); err == nil || err.Error() != "名称已存在" {
		t.Fatalf("file over folder err = %v", err)
	}
	escape := root + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "escape.txt"
	if err := svc.CreateLocal(escape); err == nil || err.Error() != "文件名无效" {
		t.Fatalf("escape err = %v", err)
	}
	if err := svc.CreateLocal(filepath.Join(root, "bad/name.txt")); err == nil {
		t.Fatal("expected nested name to fail")
	}
}

// TestMkdirLocal 新建文件夹不能与已有文件或文件夹同名。
func TestMkdirLocal(t *testing.T) {
	root := t.TempDir()
	svc := &Service{}
	folder := filepath.Join(root, "docs")
	if err := svc.MkdirLocal(folder); err != nil {
		t.Fatal(err)
	}
	if err := svc.MkdirLocal(folder); err == nil || err.Error() != "名称已存在" {
		t.Fatalf("duplicate folder err = %v", err)
	}
	file := filepath.Join(root, "note.txt")
	if err := svc.CreateLocal(file); err != nil {
		t.Fatal(err)
	}
	if err := svc.MkdirLocal(file); err == nil || err.Error() != "名称已存在" {
		t.Fatalf("folder over file err = %v", err)
	}
}
