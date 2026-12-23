// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"coursehub/internal/core"
	"coursehub/internal/platform"
)

func waitQueueIdle(t *testing.T, srv *Server, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st := srv.signinQueue.Status()
		if st["queueCount"].(int) == 0 && st["currentAccount"] == "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("sign queue did not become idle")
}

func TestSigninQueueRegisterQROverwriteAndSequential(t *testing.T) {
	srv := newTestServer(t)
	var mu sync.Mutex
	calls := []platform.CxSignRequest{}
	accs := []string{}
	var active, peak int32
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		n := atomic.AddInt32(&active, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if n <= old || atomic.CompareAndSwapInt32(&peak, old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		mu.Lock()
		calls = append(calls, req)
		accs = append(accs, account)
		mu.Unlock()
		return platform.CxSignResult{OK: true, Signed: true, ActivityID: req.ActiveID, CourseID: "course1", CourseName: "测试课程", Message: "success"}, nil
	}
	item1, _ := srv.signQRCache.Put(core.CachedSignQR{ActiveID: "269000001", Enc: "ENC1", Code: "C1", Raw: "SIGNIN:activeId=269000001&enc=ENC1&code=C1", Source: "camera"})
	if n := srv.signinQueue.RegisterQR(item1, []string{"acc1", "acc2"}, "camera"); n != 2 {
		t.Fatalf("queued=%d want 2", n)
	}
	waitQueueIdle(t, srv, 2*time.Second)
	mu.Lock()
	if len(calls) != 2 || accs[0] != "acc1" || accs[1] != "acc2" || calls[0].Enc != "ENC1" || calls[1].Enc != "ENC1" {
		t.Fatalf("first calls=%#v accs=%v", calls, accs)
	}
	mu.Unlock()
	if peak != 1 {
		t.Fatalf("queue must be sequential, peak=%d", peak)
	}

	// 新二维码覆盖同一 activeId 缓存；再次排队使用最新 enc/code。
	item2, _ := srv.signQRCache.Put(core.CachedSignQR{ActiveID: "269000001", Enc: "ENC2", Code: "C2", Raw: "SIGNIN:activeId=269000001&enc=ENC2&code=C2", Source: "camera"})
	if n := srv.signinQueue.RegisterQR(item2, []string{"acc1", "acc2"}, "camera"); n != 2 {
		t.Fatalf("second queued=%d", n)
	}
	waitQueueIdle(t, srv, 2*time.Second)
	mu.Lock()
	if len(calls) != 4 || calls[2].Enc != "ENC2" || calls[2].Code != "C2" || calls[3].Enc != "ENC2" || calls[3].Code != "C2" {
		t.Fatalf("second calls=%#v", calls)
	}
	mu.Unlock()
	items := srv.signQRCache.List(10)
	if len(items) != 1 || items[0].Enc != "ENC2" || items[0].UseCount != 4 {
		t.Fatalf("cache after reuse=%+v", items)
	}
}

func TestSigninQueueExpiredSkipsRemainingAccounts(t *testing.T) {
	srv := newTestServer(t)
	var calls int32
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		atomic.AddInt32(&calls, 1)
		return platform.CxSignResult{Expired: true, ActivityID: req.ActiveID, Message: "二维码已过期"}, nil
	}
	item, _ := srv.signQRCache.Put(core.CachedSignQR{ActiveID: "269000001", Enc: "ENCX", Code: "CX", Raw: "SIGNIN:activeId=269000001&enc=ENCX&code=CX"})
	srv.signinQueue.RegisterQR(item, []string{"acc1", "acc2", "acc3"}, "camera")
	waitQueueIdle(t, srv, 2*time.Second)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expired should stop remaining queue, calls=%d", got)
	}
	if e := srv.signQRCache.List(10); len(e) != 0 {
		t.Fatalf("expired cache not removed: %+v", e)
	}
	events, _ := srv.signinQueue.Status()["events"].([]SignQueueEvent)
	found := false
	for _, ev := range events {
		if ev.Kind == "error" && strings.Contains(ev.Message, "过期") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing expired event: %#v", events)
	}
}

func TestSigninOfferAPIAndQueueStatus(t *testing.T) {
	srv := newTestServer(t)
	var mu sync.Mutex
	seen := []platform.CxSignRequest{}
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		mu.Lock()
		seen = append(seen, req)
		mu.Unlock()
		return platform.CxSignResult{OK: true, Signed: true, ActivityID: req.ActiveID, CourseID: "course1", CourseName: "测试课程", Message: "success"}, nil
	}
	body := `{"content":"SIGNIN:activeId=269000001&enc=APIENC123-suffix&code=CODE7","accounts":["acc1","acc2"],"source":"camera"}`
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/qr/offer", strings.NewReader(body)))
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["queued"].(float64) != 2 || out["activeId"] != "269000001" || out["enc"] != "APIENC123" || out["code"] != "CODE7" {
		t.Fatalf("offer response=%v", out)
	}
	waitQueueIdle(t, srv, 2*time.Second)
	mu.Lock()
	if len(seen) != 2 || seen[0].Enc != "APIENC123" || seen[1].Code != "CODE7" {
		t.Fatalf("seen=%#v", seen)
	}
	mu.Unlock()
	items := srv.signQRCache.List(10)
	if len(items) != 1 || items[0].Source != "camera" || items[0].UseCount != 2 {
		t.Fatalf("cache=%+v", items)
	}
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/sign/queue/status", nil))
	var st map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	evs, _ := st["events"].([]interface{})
	if st["ok"] != true || len(evs) < 3 {
		t.Fatalf("queue status=%v", st)
	}
}

func TestSigninOfferCacheIDAndValidLoginFilter(t *testing.T) {
	srv := newTestServer(t)
	// 只有 acc1、acc3 学习通登录态有效；acc2 已过期必须被隐藏/拒绝。
	srv.CxVerifyFn = func(account string) string {
		if account == "acc2" {
			return "EXPIRED"
		}
		return "VALID"
	}
	var mu sync.Mutex
	gotAccs := []string{}
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		mu.Lock()
		gotAccs = append(gotAccs, account)
		mu.Unlock()
		return platform.CxSignResult{OK: true, Signed: true, ActivityID: req.ActiveID, CourseID: "course1", Message: "success"}, nil
	}
	item, _ := srv.signQRCache.Put(core.CachedSignQR{ActiveID: "269000001", Enc: "ENC9", Code: "C9", Raw: "SIGNIN:activeId=269000001&enc=ENC9&code=C9", Source: "camera"})
	body := `{"cacheId":"` + item.ID + `","accounts":["acc1","acc2","acc3"],"source":"cache"}`
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/qr/offer", strings.NewReader(body)))
	var out map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["queued"].(float64) != 2 {
		t.Fatalf("offer response=%v", out)
	}
	accsOut, _ := out["accounts"].([]interface{})
	invalidOut, _ := out["invalidAccounts"].([]interface{})
	if len(accsOut) != 2 || accsOut[0] != "acc1" || accsOut[1] != "acc3" || len(invalidOut) != 1 || invalidOut[0] != "acc2" {
		t.Fatalf("valid/invalid filter=%v", out)
	}
	waitQueueIdle(t, srv, 2*time.Second)
	mu.Lock()
	defer mu.Unlock()
	if len(gotAccs) != 2 || gotAccs[0] != "acc1" || gotAccs[1] != "acc3" {
		t.Fatalf("expired account must not be queued: %v", gotAccs)
	}
}
