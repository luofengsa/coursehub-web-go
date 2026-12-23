// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFreshServerStartsWithoutDefaultAccountAndUserCreatesFirst(t *testing.T) {
	root := t.TempDir()
	srv := NewServer(root)
	t.Cleanup(func() { srv.queue.Close() })
	if _, err := os.Stat(filepath.Join(root, "profiles", "default")); !os.IsNotExist(err) {
		t.Fatalf("fresh data root must not create profiles/default: %v", err)
	}
	// 没有账号时列表为空。
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/accounts", nil))
	var list struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Items) != 0 {
		t.Fatalf("fresh accounts should be empty: err=%v items=%v", err, list.Items)
	}
	// 没账号时不能启动登录或提交任务，也不会偷偷创建 default。
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/qrlogin/start", strings.NewReader(`{"platform":"zhs","slug":""}`)))
	if w.Code != 400 {
		t.Fatalf("login without account should be 400: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/tasks/submit", strings.NewReader(`{"action":"brush","platform":"chaoxing","account":"","keys":["c1"]}`)))
	if w.Code != 400 {
		t.Fatalf("task submit without account should be 400: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "profiles", "default")); !os.IsNotExist(err) {
		t.Fatalf("rejected operations must not create default profile: %v", err)
	}
	// 用户手动创建首个账号后自动成为当前账号，且仍不存在 default。
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/accounts/create", strings.NewReader(`{"name":"我的学习号"}`)))
	var created struct {
		OK   bool   `json:"ok"`
		Slug string `json:"slug"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || !created.OK || created.Slug == "" {
		t.Fatalf("create first account failed: %d %s", w.Code, w.Body.String())
	}
	if srv.profiles.Current() != created.Slug {
		t.Fatalf("first created account should be current: %q != %q", srv.profiles.Current(), created.Slug)
	}
	if _, err := os.Stat(filepath.Join(root, "profiles", "default")); !os.IsNotExist(err) {
		t.Fatalf("creating user account must not create default: %v", err)
	}
}
