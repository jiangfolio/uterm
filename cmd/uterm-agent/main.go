package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"uterm/internal/collector"
)

// 采集 Agent：由客户端经 SSH 调用，不监听端口。
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: uterm-agent version|start|stop|status|pull|snapshot|targets|purge")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		fmt.Println(collector.Version())
	case "start":
		interval := 5
		if len(os.Args) >= 4 && os.Args[2] == "--interval" {
			if n, err := strconv.Atoi(os.Args[3]); err == nil {
				interval = n
			}
		}
		if err := collector.StartDaemon(interval); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
	case "run":
		interval := 5
		if len(os.Args) >= 4 && os.Args[2] == "--interval" {
			if n, err := strconv.Atoi(os.Args[3]); err == nil {
				interval = n
			}
		}
		if err := collector.RunLoop(interval); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
	case "stop":
		if err := collector.StopDaemon(); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
	case "status":
		raw, _ := json.Marshal(collector.CurrentStatus())
		fmt.Println(string(raw))
	case "pull":
		after := int64(0)
		if len(os.Args) >= 4 && os.Args[2] == "--after" {
			after, _ = strconv.ParseInt(os.Args[3], 10, 64)
		}
		raw, err := collector.PullJSON(after)
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		fmt.Println(string(raw))
	case "snapshot":
		col := collector.New()
		defer col.Close()
		snap, err := col.Snapshot()
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		raw, _ := json.Marshal(snap)
		fmt.Println(string(raw))
	case "targets":
		raw, _ := json.Marshal(collector.ListTargets())
		fmt.Println(string(raw))
	case "purge":
		if err := collector.PurgeData(); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		os.Exit(2)
	}
}
