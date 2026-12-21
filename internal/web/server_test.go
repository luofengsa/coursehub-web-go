// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"coursehub/internal/core"
)

// newTestServer 创建使用临时目录的测试 Server，并注册任务队列清理，
// 避免 flushLoop 在 TempDir 清理后仍写 tasks.json 造成目录非空失败。
func newTestServer(t *testing.T) *Server {
	t.Helper()
	srv := NewServer(t.TempDir())
	t.Cleanup(func() { srv.queue.Close() })
	return srv
}

func TestCSRFGuard(t *testing.T) {
	handler := csrfGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), false)
	cases := []struct {
		name       string
		method     string
		path       string
		host       string
		origin     string
		fetchSite  string
		fetchDest  string
		contentTyp string
		want       int
	}{
		{"get no origin", "GET", "/api/health", "127.0.0.1:8090", "", "", "", "", http.StatusOK},
		{"post local json", "POST", "/api/health", "127.0.0.1:8090", "http://127.0.0.1:8090", "same-origin", "", "application/json", http.StatusOK},
		{"post localhost origin", "POST", "/api/health", "localhost:8090", "http://localhost:8090", "", "", "application/json", http.StatusOK},
		{"origin other port", "POST", "/api/health", "127.0.0.1:8090", "http://127.0.0.1:9999", "", "", "application/json", http.StatusForbidden},
		{"origin null", "POST", "/api/health", "127.0.0.1:8090", "null", "", "", "application/json", http.StatusForbidden},
		{"origin remote", "POST", "/api/health", "127.0.0.1:8090", "http://evil.example", "", "", "application/json", http.StatusForbidden},
		{"cross-site fetch", "POST", "/api/health", "127.0.0.1:8090", "", "cross-site", "", "application/json", http.StatusForbidden},
		{"same-site fetch rejected", "POST", "/api/health", "127.0.0.1:8090", "", "same-site", "", "application/json", http.StatusForbidden},
		{"verify GET document allowed", "GET", "/api/accounts/verify", "127.0.0.1:8090", "", "", "document", "", http.StatusOK},
		{"verify GET empty allowed", "GET", "/api/accounts/verify", "127.0.0.1:8090", "", "", "empty", "", http.StatusOK},
		{"verify GET image rejected", "GET", "/api/accounts/verify", "127.0.0.1:8090", "", "", "image", "", http.StatusForbidden},
		{"verify GET script rejected", "GET", "/api/accounts/verify", "127.0.0.1:8090", "", "", "script", "", http.StatusForbidden},
		{"health GET image allowed", "GET", "/api/health", "127.0.0.1:8090", "", "", "image", "", http.StatusOK},
		{"post form", "POST", "/api/health", "127.0.0.1:8090", "", "", "", "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"remote host", "GET", "/api/health", "evil.example:8090", "", "", "", "", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "http://"+c.host+c.path, strings.NewReader("{}"))
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			if c.fetchSite != "" {
				r.Header.Set("Sec-Fetch-Site", c.fetchSite)
			}
			if c.fetchDest != "" {
				r.Header.Set("Sec-Fetch-Dest", c.fetchDest)
			}
			if c.contentTyp != "" {
				r.Header.Set("Content-Type", c.contentTyp)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("期望 %d，实际 %d", c.want, w.Code)
			}
		})
	}
}

// TestDoHomeworkCancellationHook runTask 把任务的取消状态作为 stop 钩子传给 DoHomeworkFn，
// 且 keys/cb 等请求参数按原样透传。
func TestDoHomeworkCancellationHook(t *testing.T) {
	srv := newTestServer(t)
	type invocation struct {
		keys []string
		stop func() bool
	}
	calls := make(chan invocation, 1)
	srv.DoHomeworkFn = func(account string, keys []string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		calls <- invocation{keys, stop}
		return nil
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:8090/api/tasks/submit",
		strings.NewReader(`{"action":"doHomework","name":"hw","account":"default","keys":["zhs:1:11","zhs:2:22"]}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("submit status = %d, body = %s", w.Code, w.Body.String())
	}
	select {
	case got := <-calls:
		if len(got.keys) != 2 || got.keys[0] != "zhs:1:11" || got.keys[1] != "zhs:2:22" {
			t.Fatalf("keys changed: %#v", got.keys)
		}
		if got.stop == nil || got.stop() {
			t.Fatal("fresh task should have a stop hook returning false")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DoHomeworkFn was not called")
	}
}

func TestHomeworkQueueRejectsUnsupportedSelection(t *testing.T) {
	cases := map[string]string{
		"icve":                    `"keys":["course-resource"]`,
		"unknown-prefix":          `"keys":["xxx:1:2"]`,
		"explicit-other-platform": `"platform":"icve","keys":["zhs:1:11"]`,
		"platform-mismatch":       `"platform":"zhs","keys":["cxhw:1:2"]`,
		"empty":                   `"keys":[]`,
		"malformed":               `"keys":["zhs:1:"]`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			srv := newTestServer(t)
			r := httptest.NewRequest("POST", "http://127.0.0.1/api/tasks/submit",
				strings.NewReader(`{"action":"doHomework",`+input+`}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, r)
			if w.Code != http.StatusBadRequest || len(srv.queue.List("")) != 0 {
				t.Fatalf("want 400 and empty queue, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

// TestHomeworkQueueAcceptsChaoxingCourseWork 学习通课程作业（cxhw:）应能入本地答题队列。
func TestHomeworkQueueAcceptsChaoxingCourseWork(t *testing.T) {
	srv := newTestServer(t)
	type invocation struct {
		keys []string
		plat string
	}
	calls := make(chan invocation, 1)
	srv.DoHomeworkFn = func(account string, keys []string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		calls <- invocation{keys, items[0].Extra["courseId"]}
		return nil
	}
	body := `{"action":"doHomework","name":"hw","account":"default",` +
		`"keys":["cxhw:100000001:200000001"],` +
		`"items":[{"key":"cxhw:100000001:200000001","name":"测试课程作业","platform":"chaoxing",` +
		`"extra":{"url":"https://mooc1.chaoxing.com/mooc-ans/mooc2/work/task?workId=200000001",` +
		`"courseId":"100000001","clazzId":"300000001","cpi":"400000001","enc":"test"}}]}`
	r := httptest.NewRequest("POST", "http://127.0.0.1:8090/api/tasks/submit", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("submit status = %d, body = %s", w.Code, w.Body.String())
	}
	select {
	case got := <-calls:
		if len(got.keys) != 1 || got.keys[0] != "cxhw:100000001:200000001" || got.plat != "100000001" {
			t.Fatalf("keys/extra 透传错误：%#v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DoHomeworkFn was not called")
	}
}

// TestExplicitErrorStatuses 坏输入/上游错误返回明确状态（400/502），而非被通用 error 映射强制 404；
// 未知路由仍 404。
func TestExplicitErrorStatuses(t *testing.T) {
	srv := newTestServer(t)

	// 无效档案名创建 -> 400，且不泄漏原始错误细节。
	r := httptest.NewRequest("POST", "http://127.0.0.1:8090/api/accounts/create", strings.NewReader(`{"name":".."}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("accounts/create bad name = %d, want 400; body = %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "无效的档案名") || strings.Contains(w.Body.String(), "..") {
		t.Fatalf("raw create error leaked: %s", w.Body.String())
	}

	// QR 登录上游失败 -> 502，不泄漏网络细节。
	srv.LoginStartFn = func(plat, slug string) (string, string, error) {
		return "", "", fmt.Errorf("Dial tcp 10.0.0.5:443: connection refused")
	}
	r = httptest.NewRequest("POST", "http://127.0.0.1:8090/api/qrlogin/start", strings.NewReader(`{"platform":"zhs","slug":"default"}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusBadGateway {
		t.Fatalf("qrlogin upstream = %d, want 502; body = %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "10.0.0.5") || strings.Contains(w.Body.String(), "Dial tcp") {
		t.Fatalf("upstream error leaked: %s", w.Body.String())
	}

	// 未知路由仍 404，health 仍 200。
	r = httptest.NewRequest("GET", "http://127.0.0.1:8090/api/missing", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown route = %d, want 404", w.Code)
	}
	r = httptest.NewRequest("GET", "http://127.0.0.1:8090/api/health", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("health = %d, want 200", w.Code)
	}
}

// TestVerifyAccountFilter verify?account= 只回指定档案，供前端按账号刷新登录态。
func TestVerifyAccountFilter(t *testing.T) {
	srv := newTestServer(t)
	srv.VerifyFn = func() []map[string]interface{} {
		return []map[string]interface{}{
			core.M("slug", "a", "zhs", "VALID"),
			core.M("slug", "b", "zhs", "EXPIRED"),
		}
	}
	r := httptest.NewRequest("GET", "http://127.0.0.1:8090/api/accounts/verify?account=b", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var out struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 1 || out.Items[0]["slug"] != "b" || out.Items[0]["zhs"] != "EXPIRED" {
		t.Fatalf("filtered verify = %#v", out.Items)
	}
}

// TestLogsCursor logs 带单调递增 id，after 游标只返回新日志，next 为本批最大 id。
func TestLogsCursor(t *testing.T) {
	srv := newTestServer(t)
	srv.log("info", "one")
	first := srv.logsAfter("")
	logs, _ := first["logs"].([]map[string]interface{})
	if len(logs) != 1 || logs[0]["id"] == nil || first["next"] == uint64(0) {
		t.Fatalf("first logs = %#v", first)
	}
	srv.log("info", "two")
	second := srv.logsAfter(strconv.FormatUint(first["next"].(uint64), 10))
	logs2, _ := second["logs"].([]map[string]interface{})
	if len(logs2) != 1 || logs2[0]["message"] != "two" {
		t.Fatalf("incremental logs = %#v, want 1 new entry", second)
	}
	if second["next"].(uint64) <= first["next"].(uint64) {
		t.Fatalf("next cursor should advance: %v -> %v", first["next"], second["next"])
	}
}

// TestInvalidateVerify 登录态变化后 InvalidateVerify 必须让 30 秒缓存立即失效，
// 下一次 verify 重新调用 VerifyFn —— 保证扫码/密码登录后页面能看到最新三态。
func TestInvalidateVerify(t *testing.T) {
	srv := newTestServer(t)
	calls := 0
	srv.VerifyFn = func() []map[string]interface{} {
		calls++
		state := "EXPIRED"
		if calls >= 2 {
			state = "VALID"
		}
		return []map[string]interface{}{core.M("slug", "default", "zhs", state)}
	}
	first := srv.verifyAccounts()
	if got := core.JStr(first[0], "zhs"); got != "EXPIRED" || calls != 1 {
		t.Fatalf("first verify = %s calls=%d", got, calls)
	}
	// 缓存有效期内重复调用不触发新探测。
	if got := core.JStr(srv.verifyAccounts()[0], "zhs"); got != "EXPIRED" || calls != 1 {
		t.Fatalf("cached verify = %s calls=%d", got, calls)
	}
	srv.InvalidateVerify()
	after := srv.verifyAccounts()
	if got := core.JStr(after[0], "zhs"); got != "VALID" || calls != 2 {
		t.Fatalf("after invalidate = %s calls=%d, want VALID/2", got, calls)
	}
}

// TestScanAllAccounts 空 account 扫描必须遍历所有档案、逐账号写缓存，并给每行打账号标签。
func TestScanAllAccounts(t *testing.T) {
	root := t.TempDir()
	srv := NewServer(root)
	t.Cleanup(func() { srv.queue.Close() })
	slugs := []string{"accA", "accB"}
	for _, slug := range slugs {
		if _, err := srv.profiles.Create(slug); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	srv.CoursesFn = func(plat, account string, deep bool) ([]core.CourseRow, error) {
		seen[account] = true
		return []core.CourseRow{{Platform: plat, Key: plat + ":" + account, Name: "课-" + account, Total: 10, Done: 1}}, nil
	}
	srv.HomeworkFn = func(plat, account string) []core.HomeworkItem {
		return []core.HomeworkItem{{Platform: plat, Key: plat + ":hw:" + account, Name: "作业-" + account, State: "未完成"}}
	}

	r := httptest.NewRequest("GET", "http://127.0.0.1:8090/api/courses", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("courses status = %d, body = %s", w.Code, w.Body.String())
	}
	var courses struct {
		Courses []map[string]interface{} `json:"courses"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &courses); err != nil {
		t.Fatal(err)
	}
	if !seen["accA"] || !seen["accB"] {
		t.Fatalf("CoursesFn 未覆盖所有账号：%#v", seen)
	}
	// NewProfiles 会自动创建 default，加上 accA/accB 共 3 个档案 × 3 平台。
	if len(courses.Courses) != 9 {
		t.Fatalf("courses count = %d, want 9", len(courses.Courses))
	}
	for _, row := range courses.Courses {
		if core.JStr(row, "account") == "" || core.JStr(row, "accountName") == "" {
			t.Fatalf("course row 缺账号标签：%#v", row)
		}
	}
	// 扫描时应已写入各账号自己的缓存，cached=1 也能看到所有账号的数据。
	r = httptest.NewRequest("GET", "http://127.0.0.1:8090/api/courses?cached=1", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	var cached struct {
		Courses []map[string]interface{} `json:"courses"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &cached); err != nil {
		t.Fatal(err)
	}
	if len(cached.Courses) != 9 {
		t.Fatalf("cached courses = %d, want 9", len(cached.Courses))
	}

	r = httptest.NewRequest("GET", "http://127.0.0.1:8090/api/homework", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	var hw struct {
		Items []map[string]interface{} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &hw); err != nil {
		t.Fatal(err)
	}
	if len(hw.Items) != 9 {
		t.Fatalf("homework count = %d, want 9", len(hw.Items))
	}
	for _, row := range hw.Items {
		if core.JStr(row, "account") == "" {
			t.Fatalf("homework row 缺账号标签：%#v", row)
		}
	}
}
