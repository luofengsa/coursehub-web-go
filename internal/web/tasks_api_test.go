package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTasksAPIPerAccountConcurrency(t *testing.T) {
	srv := NewServer(t.TempDir())
	r := httptest.NewRequest("GET", "http://127.0.0.1:8090/api/tasks", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var out struct {
		Concurrency int    `json:"concurrency"`
		Scope       string `json:"concurrency_scope"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Concurrency != 1 || out.Scope != "per_account" {
		t.Fatalf("并发配置应只限制单账号：concurrency=%d scope=%q", out.Concurrency, out.Scope)
	}
	srv.queue.Close()
}
