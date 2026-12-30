package agent

import (
	"context"
	"fmt"
	"os"
	"strings"

	mcpp "github.com/cloudwego/eino-ext/components/tool/mcp"
	"github.com/cloudwego/eino/components/tool"
	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

type mcpBundle struct {
	clients []*client.Client
	tools   []tool.BaseTool
}

func (b *mcpBundle) close() {
	if b == nil {
		return
	}
	for _, cli := range b.clients {
		if cli != nil {
			_ = cli.Close()
		}
	}
}

// loadMCPTools 连接已启用的 MCP 服务并转成 Eino 工具。
func loadMCPTools(ctx context.Context, servers []MCPServer) (*mcpBundle, error) {
	// 1. 跳过未启用项
	// 2. 按 stdio / sse 建立客户端并完成握手
	// 3. 拉取工具列表；任一启用服务失败则整体失败
	bundle := &mcpBundle{clients: []*client.Client{}, tools: []tool.BaseTool{}}
	for _, server := range servers {
		if !server.Enabled {
			continue
		}
		cli, err := openMCPClient(ctx, server)
		if err != nil {
			bundle.close()
			return nil, fmt.Errorf("连接 MCP「%s」失败: %w", server.Name, err)
		}
		bundle.clients = append(bundle.clients, cli)
		got, err := mcpp.GetTools(ctx, &mcpp.Config{Cli: cli})
		if err != nil {
			bundle.close()
			return nil, fmt.Errorf("读取 MCP「%s」工具失败: %w", server.Name, err)
		}
		bundle.tools = append(bundle.tools, got...)
	}
	return bundle, nil
}

func openMCPClient(ctx context.Context, server MCPServer) (*client.Client, error) {
	var (
		cli *client.Client
		err error
	)
	if server.Transport == "sse" {
		cli, err = client.NewSSEMCPClient(server.URL)
	} else {
		cli, err = client.NewStdioMCPClient(server.Command, mcpEnv(server.Env), server.Args...)
	}
	if err != nil {
		return nil, err
	}
	if err := cli.Start(ctx); err != nil {
		_ = cli.Close()
		return nil, err
	}
	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "uterm", Version: "1.0.0"}
	if _, err := cli.Initialize(ctx, initReq); err != nil {
		_ = cli.Close()
		return nil, err
	}
	return cli, nil
}

func mcpEnv(extra map[string]string) []string {
	env := os.Environ()
	if extra == nil {
		return env
	}
	for key, value := range extra {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		env = append(env, key+"="+value)
	}
	return env
}
