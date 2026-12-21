// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCSRFGuardLANModeOriginMustMatchHost(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := csrfGuard(ok, true)
	cases := []struct {
		name, host, origin string
		want               int
	}{
		{"same LAN origin", "10.205.5.29:18090", "http://10.205.5.29:18090", http.StatusOK},
		{"same loopback origin", "127.0.0.1:8090", "http://127.0.0.1:8090", http.StatusOK},
		{"external host same port", "10.205.5.29:18090", "http://evil.example:18090", http.StatusForbidden},
		{"other LAN host same port", "10.205.5.29:18090", "http://10.205.5.28:18090", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://"+c.host+"/api/tasks/submit", strings.NewReader("{}"))
			r.Header.Set("Origin", c.origin)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("status=%d want=%d body=%s", w.Code, c.want, w.Body.String())
			}
		})
	}
}

func TestTasksGetMissingReturnsNotFound(t *testing.T) {
	srv := newTestServer(t)
	r := httptest.NewRequest("GET", "http://127.0.0.1:8090/api/tasks/get?id=not-exist", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status=%d want=404 body=%s", w.Code, w.Body.String())
	}
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是 JSON：%v body=%s", err, w.Body.String())
	}
	if out["error"] == nil {
		t.Fatalf("缺失任务应返回 error 字段，实际 %#v", out)
	}
}

func TestClearLoginInvalidSlugDoesNotTouchDefault(t *testing.T) {
	srv := newTestServer(t)
	dir := srv.profiles.Profile("default").StateDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	cookiePath := filepath.Join(dir, "cookies.json")
	if err := os.WriteFile(cookiePath, []byte(`[{"name":"k","value":"v"}]`), 0644); err != nil {
		t.Fatal(err)
	}
	res := srv.clearLogin(map[string]interface{}{"slug": "../evil", "platform": "zhs"})
	if ok, _ := res["ok"].(bool); ok {
		t.Fatalf("非法 slug 应被拒绝，实际 %#v", res)
	}
	if _, err := os.Stat(cookiePath); err != nil {
		t.Fatalf("非法 slug 不应删除 default 登录态：%v", err)
	}
}
