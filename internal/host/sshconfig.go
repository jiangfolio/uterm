package host

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"uterm/internal/paths"
	"uterm/internal/store"
)

type sshBlock struct {
	alias        string
	hostName     string
	user         string
	port         int
	identityFile string
}

// parseSSHConfig 解析 ~/.ssh/config 中的 Host 块，忽略通配符主机。
func parseSSHConfig(path string) ([]sshBlock, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var blocks []sshBlock
	var current *sshBlock
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := splitSSHLine(line)
		if !ok {
			continue
		}
		switch strings.ToLower(key) {
		case "host":
			if current != nil && current.alias != "" {
				blocks = append(blocks, *current)
			}
			alias := strings.Fields(value)
			current = &sshBlock{port: 22}
			if len(alias) > 0 && !strings.ContainsAny(alias[0], "*?") {
				current.alias = alias[0]
			}
		case "hostname":
			if current != nil {
				current.hostName = value
			}
		case "user":
			if current != nil {
				current.user = value
			}
		case "port":
			if current != nil {
				if port, err := strconv.Atoi(value); err == nil {
					current.port = port
				}
			}
		case "identityfile":
			if current != nil {
				current.identityFile = expandHome(value)
			}
		}
	}
	if current != nil && current.alias != "" {
		blocks = append(blocks, *current)
	}
	return blocks, scanner.Err()
}

func splitSSHLine(line string) (string, string, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", false
	}
	return fields[0], strings.Join(fields[1:], " "), true
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(paths.HomeDir(), path[2:])
	}
	return path
}

func defaultSSHConfigPath() string {
	return filepath.Join(paths.HomeDir(), ".ssh", "config")
}

func blockToHost(block sshBlock) store.Host {
	address := block.hostName
	if address == "" {
		address = block.alias
	}
	user := block.user
	if user == "" {
		user = os.Getenv("USER")
		if user == "" {
			user = "root"
		}
	}
	auth := "agent"
	if block.identityFile != "" {
		auth = "private_key"
	}
	return store.Host{
		Name:           block.alias,
		Address:        address,
		Port:           block.port,
		Username:       user,
		AuthType:       auth,
		PrivateKeyPath: block.identityFile,
	}
}
