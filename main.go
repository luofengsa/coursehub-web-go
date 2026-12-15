// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"coursehub/internal/web"
)

// dataRoot 决定数据根（profiles/、web-data/、current.txt 都落在这里）。
// 优先级：COURSEHUB_DATA 环境变量 > exe 所在目录；但 go run . 会把 exe 放到
// 系统临时 go-build 目录，此时回退到工作目录，避免登录态写进临时目录后"下次全丢"。
func dataRoot() string {
	if dir := strings.TrimSpace(os.Getenv("COURSEHUB_DATA")); dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			return abs
		}
		return dir
	}
	exe, err := os.Executable()
	if err != nil {
		if wd, e := os.Getwd(); e == nil {
			return wd
		}
		return "."
	}
	exeDir := filepath.Dir(exe)
	// go run 的临时产物路径形如 <TMP>/go-build123/b001/exe/coursehub.exe。
	tmp := filepath.Clean(os.TempDir())
	if rel, e := filepath.Rel(tmp, exeDir); e == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		if wd, e := os.Getwd(); e == nil {
			return wd
		}
	}
	return exeDir
}

func main() {
	// 数据根：便携版 = exe 所在目录；go run 开发态 = 工作目录。
	root := dataRoot()

	srv := web.NewServer(root)
	srv.Wire()

	port := srv.ConfigStr("server", "port", "8090")
	lanMode := srv.ConfigBool("server", "lan_mode", false)
	bindHost := "127.0.0.1"
	if lanMode {
		bindHost = "0.0.0.0" // 内网开放：监听所有网卡，允许局域网设备访问
	}
	// 先绑定端口，成功后再开浏览器，避免打开一个连不上的页面。
	listener, err := net.Listen("tcp", net.JoinHostPort(bindHost, port))
	if err != nil {
		fmt.Println("启动失败：", err)
		return
	}
	fmt.Println("============================================")
	fmt.Println("  CourseHub Web · 刷课中枢（Go 单文件版）")
	fmt.Println("============================================")
	fmt.Println("  服务地址：http://" + bindHost + ":" + port)
	if lanMode {
		fmt.Println("  ⚠ 内网开放已开启，局域网设备可访问（请确认网络可信）")
	}
	fmt.Println("  关闭本窗口即停止服务")
	fmt.Println()

	go openBrowser("http://localhost:" + port)

	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		fmt.Println("服务异常退出：", err)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if cmd != nil {
		go func() { _ = cmd.Run() }()
	}
}
