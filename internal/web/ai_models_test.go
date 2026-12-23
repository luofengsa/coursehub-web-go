// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func postAIModels(t *testing.T, srv *Server, body string) (int, map[string]interface{}) {
	t.Helper()
	r := httptest.NewRequest("POST", "http://127.0.0.1:8090/api/ai/models", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestAPIAIModelsUsesSavedAndOverrideCredentials(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"model-z"},{"id":"model-a"},{"id":"model-z"}]}`))
	}))
	defer upstream.Close()
	srv := newTestServer(t)
	if err := srv.config.Set("ai_answer", "endpoint", upstream.URL+"/v1"); err != nil {
		t.Fatal(err)
	}
	if err := srv.config.Set("ai_answer", "key", "saved-secret-key"); err != nil {
		t.Fatal(err)
	}

	// 1) 页面未修改密钥时提交掩码：后端使用已保存 endpoint/key。
	code, out := postAIModels(t, srv, `{"endpoint":"`+upstream.URL+`/v1","key":"••••••••"}`)
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("saved credentials status=%d body=%v", code, out)
	}
	if out["count"] != float64(2) {
		t.Fatalf("count=%v want 2", out["count"])
	}
	ms, _ := out["models"].([]interface{})
	if len(ms) != 2 || ms[0] != "model-a" || ms[1] != "model-z" {
		t.Fatalf("models=%v", out["models"])
	}

	// 2) 未保存的新 endpoint + 新 key 直接生效。
	code, out = postAIModels(t, srv, `{"endpoint":"`+upstream.URL+`/v2","key":"new-key"}`)
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("override status=%d body=%v", code, out)
	}
	// 3) 显式空 key 表示无鉴权（本机接口），不能被已保存密钥覆盖。
	code, out = postAIModels(t, srv, `{"endpoint":"`+upstream.URL+`/v3","key":""}`)
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("no key status=%d body=%v", code, out)
	}
	mu.Lock()
	defer mu.Unlock()
	if seen["/v1/models"] != "Bearer saved-secret-key" {
		t.Fatalf("/v1 models auth=%q", seen["/v1/models"])
	}
	if seen["/v2/models"] != "Bearer new-key" {
		t.Fatalf("/v2 models auth=%q", seen["/v2/models"])
	}
	if seen["/v3/models"] != "" {
		t.Fatalf("/v3 explicit empty key auth=%q", seen["/v3/models"])
	}
}

func TestAPIAIModelsErrors(t *testing.T) {
	srv := newTestServer(t)
	r := httptest.NewRequest("POST", "http://127.0.0.1:8090/api/ai/models", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "AI 接口地址") {
		t.Fatalf("missing endpoint code=%d body=%s", w.Code, w.Body.String())
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"secret test-key"}`))
	}))
	defer upstream.Close()
	code, out := postAIModels(t, srv, `{"endpoint":"`+upstream.URL+`/v1","key":"test-key"}`)
	if code != http.StatusBadRequest || out["ok"] != false {
		t.Fatalf("unauthorized status=%d body=%v", code, out)
	}
	msg, _ := out["error"].(string)
	if !strings.Contains(msg, "API Key 无效") || strings.Contains(msg, "test-key") {
		t.Fatalf("错误提示异常或泄露密钥：%q", msg)
	}
}
