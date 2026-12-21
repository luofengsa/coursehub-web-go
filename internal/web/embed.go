// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed web/*
var frontend embed.FS

// Frontend 返回去掉 web/ 前缀的静态文件系统。
func Frontend() (fs.FS, error) {
	return fs.Sub(frontend, "web")
}

// ServeFrontend 挂载静态资源到 mux。
func ServeFrontend(mux *http.ServeMux) {
	sub, err := Frontend()
	if err != nil {
		return
	}
	files := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 前端是内嵌单页：HTML/JS 禁缓存，避免浏览器拿旧版页面导致验证码页等改动不生效。
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") || strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Cache-Control", "no-store")
		}
		files.ServeHTTP(w, r)
	}))
}
