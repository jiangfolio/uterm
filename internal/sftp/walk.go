package sftp

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"
)

// treeEntry 扫描得到的目录项，rel 相对传输根路径。
type treeEntry struct {
	rel   string
	src   string
	size  int64
	isDir bool
	mode  os.FileMode
}

// scanLocalTree 扫描本地文件或目录，不跟随目录符号链接。
func scanLocalTree(root string) ([]treeEntry, int64, bool, error) {
	// 1. 规范化并读取根本身，符号链接文件跟随到普通文件
	// 2. 普通文件直接作为单条记录
	// 3. 目录则 WalkDir，跳过非常规项，累计文件大小
	abs, err := filepath.Abs(root)
	if err != nil || abs == "" {
		return nil, 0, false, fmt.Errorf("本地路径无效")
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, 0, false, fmt.Errorf("本地文件不存在")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		followed, followErr := os.Stat(abs)
		if followErr != nil {
			return nil, 0, false, fmt.Errorf("本地文件不存在")
		}
		if followed.IsDir() {
			return nil, 0, false, fmt.Errorf("只能传输普通文件")
		}
		info = followed
	}
	if info.Mode().IsRegular() {
		return []treeEntry{{
			rel:   "",
			src:   abs,
			size:  info.Size(),
			isDir: false,
			mode:  info.Mode(),
		}}, info.Size(), false, nil
	}
	if !info.IsDir() {
		return nil, 0, false, fmt.Errorf("只能传输普通文件")
	}

	out := make([]treeEntry, 0, 16)
	var total int64
	err = filepath.WalkDir(abs, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(abs, current)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			rel = ""
		}
		if rel != "" && !safeRel(rel) {
			return fmt.Errorf("传输路径无效")
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			followed, followErr := os.Stat(current)
			if followErr != nil || followed.IsDir() || !followed.Mode().IsRegular() {
				return nil
			}
			info = followed
		}
		if info.IsDir() {
			out = append(out, treeEntry{rel: rel, src: current, isDir: true, mode: info.Mode()})
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, treeEntry{
			rel:  rel,
			src:  current,
			size: info.Size(),
			mode: info.Mode(),
		})
		total += info.Size()
		return nil
	})
	if err != nil {
		return nil, 0, false, fmt.Errorf("无法读取本地目录")
	}
	return out, total, true, nil
}

// scanRemoteTree 扫描远端文件或目录，不跟随目录符号链接。
func scanRemoteTree(client *sftp.Client, root string) ([]treeEntry, int64, bool, error) {
	// 1. 规范化远端根路径并 Lstat
	// 2. 普通文件直接返回
	// 3. 目录递归 ReadDir，跳过目录链接和非常规文件
	if client == nil {
		return nil, 0, false, fmt.Errorf("SFTP 未连接")
	}
	clean := cleanRemotePath(root)
	info, err := client.Lstat(clean)
	if err != nil {
		return nil, 0, false, fmt.Errorf("远端文件不存在")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		followed, followErr := client.Stat(clean)
		if followErr != nil {
			return nil, 0, false, fmt.Errorf("远端文件不存在")
		}
		if followed.IsDir() {
			return nil, 0, false, fmt.Errorf("只能传输普通文件")
		}
		info = followed
	}
	if info.Mode().IsRegular() {
		return []treeEntry{{
			rel:  "",
			src:  clean,
			size: info.Size(),
			mode: info.Mode(),
		}}, info.Size(), false, nil
	}
	if !info.IsDir() {
		return nil, 0, false, fmt.Errorf("只能传输普通文件")
	}

	out := make([]treeEntry, 0, 16)
	var total int64
	var walk func(current, rel string) error
	walk = func(current, rel string) error {
		if rel != "" && !safeRel(rel) {
			return fmt.Errorf("传输路径无效")
		}
		info, statErr := client.Lstat(current)
		if statErr != nil {
			return statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			followed, followErr := client.Stat(current)
			if followErr != nil || followed.IsDir() || !followed.Mode().IsRegular() {
				return nil
			}
			info = followed
		}
		if info.IsDir() {
			out = append(out, treeEntry{rel: rel, src: current, isDir: true, mode: info.Mode()})
			entries, readErr := client.ReadDir(current)
			if readErr != nil {
				return readErr
			}
			for _, child := range entries {
				name := child.Name()
				if name == "." || name == ".." {
					continue
				}
				childRel := name
				if rel != "" {
					childRel = rel + "/" + name
				}
				if err := walk(path.Join(current, name), childRel); err != nil {
					return err
				}
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, treeEntry{
			rel:  rel,
			src:  current,
			size: info.Size(),
			mode: info.Mode(),
		})
		total += info.Size()
		return nil
	}
	if err := walk(clean, ""); err != nil {
		return nil, 0, false, fmt.Errorf("无法读取远端目录")
	}
	return out, total, true, nil
}

// safeRel 拒绝绝对路径和跳出根目录的相对路径。
func safeRel(rel string) bool {
	text := strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	if text == "" || text == "." {
		return true
	}
	if path.IsAbs(text) || strings.HasPrefix(text, "/") {
		return false
	}
	clean := path.Clean(text)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return false
	}
	return true
}

// joinLocalUnder 把相对路径拼到本地根下，并确认没有逃逸。
func joinLocalUnder(root, rel string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil || abs == "" {
		return "", fmt.Errorf("本地路径无效")
	}
	if rel == "" {
		return abs, nil
	}
	if !safeRel(rel) {
		return "", fmt.Errorf("传输路径无效")
	}
	target := filepath.Join(abs, filepath.FromSlash(rel))
	back, err := filepath.Rel(abs, target)
	if err != nil || !safeRel(back) {
		return "", fmt.Errorf("传输路径无效")
	}
	return target, nil
}

// joinRemoteUnder 把相对路径拼到远端根下，并确认没有逃逸。
func joinRemoteUnder(root, rel string) (string, error) {
	clean := cleanRemotePath(root)
	if rel == "" {
		return clean, nil
	}
	if !safeRel(rel) {
		return "", fmt.Errorf("传输路径无效")
	}
	target := path.Join(clean, path.Clean("/"+strings.ReplaceAll(rel, "\\", "/")))
	if target != clean && !strings.HasPrefix(target, strings.TrimRight(clean, "/")+"/") {
		if clean != "/" {
			return "", fmt.Errorf("传输路径无效")
		}
	}
	return target, nil
}
