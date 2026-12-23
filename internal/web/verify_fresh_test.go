// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http/httptest"
	"sync"
	"testing"

	"coursehub/internal/web/module"
)

// TestExplicitVerifyIsFreshAndSyncsAccountOverlay 复现并防止：
// 进入平台页显示有效，但点击验证后因重复验证/30秒旧缓存把有效显示成失效。
func TestExplicitVerifyIsFreshAndSyncsAccountOverlay(t *testing.T) {
	srv := newTestServer(t)
	slug, err := srv.profiles.Create("verify_case")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	calls := 0
	zhs := "VALID"
	srv.VerifyFn = func() []map[string]interface{} {
		mu.Lock()
		defer mu.Unlock()
		calls++
		return []map[string]interface{}{
			{"slug": slug, "name": slug, "zhs": zhs, "icve": "NONE", "chaoxing": "VALID"},
		}
	}
	// 模拟构造时启动扫描已缓存过 VALID 的背景态。
	srv.loginScanner = module.NewLoginScanner(srv.root, srv.VerifyFn)
	t.Cleanup(srv.loginScanner.Close)
	mu.Lock()
	calls = 0
	mu.Unlock()

	// 第一次显式验证：平台真实结果已变为 EXPIRED，应只探测一次，并立即反映到验证返回与账号列表。
	mu.Lock()
	zhs = "EXPIRED"
	mu.Unlock()
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/accounts/verify", nil))
	var out struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Items) != 1 {
		t.Fatalf("verify response: err=%v body=%s", err, w.Body.String())
	}
	mu.Lock()
	gotCalls := calls
	mu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("explicit verify called platform %d times, want exactly 1", gotCalls)
	}
	if got := out.Items[0]["zhs"]; got != "EXPIRED" {
		t.Fatalf("verify response zhs=%v want EXPIRED", got)
	}
	// /api/accounts 叠加缓存必须一致，不能仍显示初始 VALID。
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/accounts", nil))
	var accounts struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &accounts); err != nil || len(accounts.Items) != 1 {
		t.Fatalf("accounts response: err=%v body=%s", err, w.Body.String())
	}
	if got := accounts.Items[0]["zhs"]; got != "EXPIRED" {
		t.Fatalf("accounts overlay zhs=%v want EXPIRED after explicit verify", got)
	}

	// 30 秒内再次显式验证仍必须重新探测（不能拿上一次缓存），且两侧同步为 VALID。
	mu.Lock()
	zhs = "VALID"
	calls = 0
	mu.Unlock()
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/accounts/verify", nil))
	out.Items = nil
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Items) != 1 {
		t.Fatalf("second verify: err=%v body=%s", err, w.Body.String())
	}
	mu.Lock()
	gotCalls = calls
	mu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("second explicit verify called platform %d times, want 1", gotCalls)
	}
	if got := out.Items[0]["zhs"]; got != "VALID" {
		t.Fatalf("second verify response zhs=%v want VALID", got)
	}
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/accounts", nil))
	if err := json.Unmarshal(w.Body.Bytes(), &accounts); err != nil || len(accounts.Items) != 1 {
		t.Fatalf("accounts after restore: err=%v body=%s", err, w.Body.String())
	}
	if got := accounts.Items[0]["zhs"]; got != "VALID" {
		t.Fatalf("accounts overlay zhs=%v want VALID after second verify", got)
	}
}
