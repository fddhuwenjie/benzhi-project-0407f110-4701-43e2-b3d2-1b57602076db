package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

const defaultAddr = "127.0.0.1:19081"

type config struct {
	addr      string
	dataDir   string
	selfcheck bool
}

func parseConfig(args []string) (config, error) {
	fs := flag.NewFlagSet("mural-witness", flag.ContinueOnError)
	addr := fs.String("addr", "", "监听地址")
	data := fs.String("data", "./data", "数据目录")
	selfcheck := fs.Bool("selfcheck", false, "执行有界 HTTP 全流程自检")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if fs.NArg() != 0 {
		return config{}, errors.New("不接受位置参数")
	}
	resolved := *addr
	if resolved == "" {
		if port := os.Getenv("PORT"); port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1024 || n > 65535 {
				return config{}, errors.New("PORT 必须是 1024 到 65535 的纯端口号")
			}
			resolved = net.JoinHostPort("127.0.0.1", port)
		} else {
			resolved = defaultAddr
		}
	}
	if err := validateAddr(resolved); err != nil {
		return config{}, err
	}
	if strings.TrimSpace(*data) == "" {
		return config{}, errors.New("数据目录不能为空")
	}
	return config{addr: resolved, dataDir: *data, selfcheck: *selfcheck}, nil
}
func validateAddr(addr string) error {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("-addr 无效: %w", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1024 || port > 65535 {
		return errors.New("监听端口必须在 1024 到 65535 之间")
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("监听地址必须是回环地址，不允许默认对外暴露")
	}
	for _, blocked := range []int{3000, 8080} {
		if port == blocked {
			return errors.New("拒绝使用常见低位开发端口")
		}
	}
	return nil
}
