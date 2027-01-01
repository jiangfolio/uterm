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

const sftpModeType = 0xF000

// treeEntry 扫描得到的目录项，rel 相对传输根路径。
type treeEntry struct {
	rel   string
	src   string
	size  int64
	isDir bool
	mode  os.FileMode
}

// localIsDir 判断本地路径是否为目录；符号链接跟随到目标后再判断。
func localIsDir(target string, info os.FileInfo) bool {
	if info == nil {
		return false
	}
	if info.IsDir() {
		return true
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return false
	}
	followed, err := os.Stat(target)
	return err == nil && followed.IsDir()
}

// remoteTypeBitsMissing 判断远端属性是否缺少文件类型位。
func remoteTypeBitsMissing(info os.FileInfo) bool {
	if info == nil {
		return false
	}
	stat, ok := info.Sys().(*sftp.FileStat)
	if !ok || stat == nil {
		return false
	}
	return stat.Mode&sftpModeType == 0
}

// remoteIsDir 判断远端路径是否为目录。
func remoteIsDir(client *sftp.Client, target string, info os.FileInfo) bool {
	// 1. 目录直接成立
	// 2. 符号链接跟随到目标后再判断
	// 3. 类型位缺失时，能列出子项则按目录处理，避免把目录当成文件
	if client == nil || info == nil || strings.TrimSpace(target) == "" {
		return false
	}
	followed := info
	checkPath := target
	if info.Mode()&os.ModeSymlink != 0 {
		st, err := client.Stat(target)
		if err != nil {
			return false
		}
		followed = st
	}
	if followed.IsDir() {
		return true
	}
	if !remoteTypeBitsMissing(followed) {
		return false
	}
	_, err := client.ReadDir(checkPath)
	return err == nil
}

// remoteIsRegular 判断远端路径是否为普通文件。
func remoteIsRegular(client *sftp.Client, target string, info os.FileInfo) bool {
	if client == nil || info == nil {
		return false
	}
	if remoteIsDir(client, target, info) {
		return false
	}
	followed := info
	if info.Mode()&os.ModeSymlink != 0 {
		st, err := client.Stat(target)
		if err != nil {
			return false
		}
		followed = st
	}
	if remoteTypeBitsMissing(followed) {
		return true
	}
	return followed.Mode().IsRegular()
}

// scanLocalTree 扫描本地文件或目录。根路径若是目录符号链接则跟随，内部目录链接仍跳过。
func scanLocalTree(root string) ([]treeEntry, int64, bool, error) {
	// 1. 规范化并读取根本身，符号链接跟随到真实目标
	// 2. 普通文件直接作为单条记录
	// 3. 目录则 WalkDir，跳过内部目录链接和非常规项，累计文件大小
	abs, err := filepath.Abs(root)
	if err != nil || abs == "" {
		return nil, 0, false, fmt.Errorf("本地路径无效")
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, 0, false, fmt.Errorf("本地文件不存在")
	}
	walkRoot := abs
	if info.Mode()&os.ModeSymlink != 0 {
		followed, followErr := os.Stat(abs)
		if followErr != nil {
			return nil, 0, false, fmt.Errorf("本地文件不存在")
		}
		info = followed
		if followed.IsDir() {
			real, evalErr := filepath.EvalSymlinks(abs)
			if evalErr != nil || real == "" {
				return nil, 0, false, fmt.Errorf("本地文件不存在")
			}
			walkRoot = real
		}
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
	err = filepath.WalkDir(walkRoot, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(walkRoot, current)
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

// scanRemoteTree 扫描远端文件或目录。根路径若是目录符号链接则跟随，内部目录链接仍跳过。
func scanRemoteTree(client *sftp.Client, root string) ([]treeEntry, int64, bool, error) {
	// 1. 规范化远端根路径并判断真实类型
	// 2. 普通文件直接返回
	// 3. 目录递归 ReadDir，跳过内部目录链接和非常规文件
	if client == nil {
		return nil, 0, false, fmt.Errorf("SFTP 未连接")
	}
	clean := cleanRemotePath(root)
	info, err := client.Lstat(clean)
	if err != nil {
		return nil, 0, false, fmt.Errorf("远端文件不存在")
	}
	if remoteIsDir(client, clean, info) {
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
				if followErr != nil {
					return nil
				}
				// 根路径允许跟随目录链接；内部目录链接跳过，避免循环
				if rel != "" && (remoteIsDir(client, current, followed) || !remoteIsRegular(client, current, followed)) {
					return nil
				}
				if rel != "" {
					info = followed
				}
			}
			if remoteIsDir(client, current, info) {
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
			if !remoteIsRegular(client, current, info) {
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
	if !remoteIsRegular(client, clean, info) {
		return nil, 0, false, fmt.Errorf("只能传输普通文件")
	}
	size := info.Size()
	if info.Mode()&os.ModeSymlink != 0 {
		followed, followErr := client.Stat(clean)
		if followErr != nil {
			return nil, 0, false, fmt.Errorf("远端文件不存在")
		}
		size = followed.Size()
		info = followed
	}
	return []treeEntry{{
		rel:  "",
		src:  clean,
		size: size,
		mode: info.Mode(),
	}}, size, false, nil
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
