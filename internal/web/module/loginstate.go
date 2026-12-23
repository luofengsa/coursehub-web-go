// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
)

// verifyAll 的通用签名，由 web 层注入（复用其 s.VerifyFn）。
type VerifyAll func() []map[string]interface{}

// LoginScanner 每 3 分钟后台扫描登录态，供 /api/accounts 叠加真实态、nickname 读取。
type LoginScanner struct {
	mu     sync.RWMutex
	cache  map[string]map[string]interface{}
	verify VerifyAll
	root   string
	stop   chan struct{}
}

func NewLoginScanner(root string, verify VerifyAll) *LoginScanner {
	s := &LoginScanner{root: root, verify: verify, cache: map[string]map[string]interface{}{}, stop: make(chan struct{})}
	s.refresh()
	go s.loop()
	return s
}

func (s *LoginScanner) loop() {
	t := time.NewTicker(3 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			func() {
				defer func() { _ = recover() }()
				s.refresh()
			}()
		}
	}
}

func (s *LoginScanner) Close() { close(s.stop) }

func (s *LoginScanner) refresh() {
	if s.verify == nil {
		return
	}
	rows := s.verify()
	s.Update(rows)
}

// Update 用已探测到的一批三态结果更新叠加缓存，不重新发起平台请求。
// 显式验证接口与后台扫描共用它，保证 /api/accounts 与验证结果来自同一份快照。
func (s *LoginScanner) Update(rows []map[string]interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		s.cache = map[string]map[string]interface{}{}
	}
	for _, row := range rows {
		slug := str(row, "slug")
		if slug == "" {
			continue
		}
		s.cache[slug] = map[string]interface{}{
			"zhs": str(row, "zhs"), "icve": str(row, "icve"), "chaoxing": str(row, "chaoxing"),
		}
	}
}

// Refresh 手动触发（/api/accounts/verify 前调用）。
func (s *LoginScanner) Refresh() { s.refresh() }

// Invalidate 清空叠加缓存（不立即对外探测）。登录态刚变化时用它：
// 下一次 /api/accounts 会直接落到文件态，下一次 verify 会重新探测真实三态。
func (s *LoginScanner) Invalidate() {
	s.mu.Lock()
	s.cache = map[string]map[string]interface{}{}
	s.mu.Unlock()
}

// Overlay 用真实态覆盖账号列表的三平台字段。
func (s *LoginScanner) Overlay(accounts []map[string]interface{}) []map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]map[string]interface{}, len(accounts))
	for i, a := range accounts {
		cp := make(map[string]interface{}, len(a))
		for k, v := range a {
			cp[k] = v
		}
		if st, ok := s.cache[str(a, "slug")]; ok {
			for _, p := range []string{"zhs", "icve", "chaoxing"} {
				if v := str(st, p); v != "" {
					cp[p] = v
				}
			}
		}
		out[i] = cp
	}
	return out
}

// Nickname 读取 profiles/<slug>/state/chaoxing_nickname.txt。
func (s *LoginScanner) Nickname(slug string) string {
	if slug == "" {
		return ""
	}
	if slug == "." || slug == ".." || filepath.Base(slug) != slug {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(s.root, "profiles", slug, "state", "chaoxing_nickname.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ZhsNickname 从智慧树登录态 cookies.json 的 CASLOGC cookie 解析真实姓名。
// CASLOGC 是 URL 编码的 JSON，realName 字段即账号显示名（无需额外网络请求）。
func (s *LoginScanner) ZhsNickname(slug string) string {
	if slug == "" {
		return ""
	}
	if slug == "." || slug == ".." || filepath.Base(slug) != slug {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(s.root, "profiles", slug, "state", "cookies.json"))
	if err != nil {
		return ""
	}
	var rows []map[string]interface{}
	if json.Unmarshal(b, &rows) != nil {
		return ""
	}
	for _, row := range rows {
		if core.JStr(row, "name") != "CASLOGC" {
			continue
		}
		v := core.JStr(row, "value")
		decoded, err := url.QueryUnescape(v)
		if err != nil {
			decoded = v
		}
		return core.JStr(core.JObj(core.Parse(decoded)), "realName")
	}
	return ""
}

func str(m map[string]interface{}, k string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}
