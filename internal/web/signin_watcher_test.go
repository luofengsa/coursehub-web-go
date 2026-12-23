// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"image"
	_ "image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"coursehub/internal/platform"
)

func testdataPath(name string) string { return filepath.Join("testdata", name) }

func TestDecodeSignQRFfixtureAndRotation(t *testing.T) {
	want := "SIGNIN:activeId=269000001&uid=9988&enc=FIXTUREENC123-suffix&code=CODE7"
	got, err := decodeSignQRFile(testdataPath("sign_qr_sample.png"))
	if err != nil || got != want {
		t.Fatalf("decode fixture got=%q err=%v", got, err)
	}
	f, err := os.Open(testdataPath("sign_qr_sample.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if rotated := decodeSignQRImage(rotate90Image(img)); rotated != want {
		t.Fatalf("decode rotated got=%q", rotated)
	}
}

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", msg)
}

func TestSigninWatcherFolderOverwriteCacheAndQueueAccounts(t *testing.T) {
	oldInterval := signWatchPollInterval
	signWatchPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { signWatchPollInterval = oldInterval })

	srv := newTestServer(t)
	var mu sync.Mutex
	calls := []platform.CxSignRequest{}
	callAccs := []string{}
	var active, peak int32
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		n := atomic.AddInt32(&active, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if n <= old || atomic.CompareAndSwapInt32(&peak, old, n) {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		mu.Lock()
		calls = append(calls, req)
		callAccs = append(callAccs, account)
		mu.Unlock()
		return platform.CxSignResult{
			OK: true, Signed: true, ActivityID: req.ActiveID, CourseID: "course1", CourseName: "测试课程",
			ActivityName: "扫码签到", TypeName: "二维码签到", Message: "success",
		}, nil
	}
	dir := t.TempDir()
	// 启动前已有的截图只做基线，不应触发签到。
	fixture1, err := os.ReadFile(testdataPath("sign_qr_sample.png"))
	if err != nil {
		t.Fatal(err)
	}
	fixture2, err := os.ReadFile(testdataPath("sign_qr_sample2.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "old.png"), fixture1, 0644); err != nil {
		t.Fatal(err)
	}
	if err := srv.signinWatcher.Start(dir, []string{"acc1", "acc2"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.signinWatcher.Stop)
	time.Sleep(120 * time.Millisecond)
	mu.Lock()
	baseCalls := len(calls)
	mu.Unlock()
	if baseCalls != 0 {
		t.Fatalf("baseline image should be ignored, calls=%d", baseCalls)
	}

	// 新截图出现：识别 -> 保存缓存 -> acc1、acc2 依次排队复用同一 enc/code。
	target := filepath.Join(dir, "new-shot.png")
	if err := os.WriteFile(target, fixture1, 0644); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 3*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(calls) >= 2
	}, "first screenshot should sign two accounts")
	mu.Lock()
	if callAccs[0] != "acc1" || callAccs[1] != "acc2" {
		t.Fatalf("queue order=%v", callAccs)
	}
	if calls[0].Enc != "FIXTUREENC123" || calls[0].Code != "CODE7" || calls[1].Enc != "FIXTUREENC123" {
		t.Fatalf("first calls=%#v", calls)
	}
	mu.Unlock()
	if peak != 1 {
		t.Fatalf("accounts should be queued sequentially, peak=%d", peak)
	}

	// 同一路径写入新截图（新二维码）：覆盖同一 activeId 缓存，后续账号使用最新 enc/code。
	time.Sleep(5 * time.Millisecond)
	if err := os.WriteFile(target, fixture2, 0644); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 3*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(calls) >= 4
	}, "overwritten screenshot should requeue accounts with latest code")
	mu.Lock()
	if calls[2].Enc != "FIXTUREENC456" || calls[2].Code != "CODE8" || calls[3].Enc != "FIXTUREENC456" || calls[3].Code != "CODE8" {
		t.Fatalf("new cached QR not used: %#v", calls)
	}
	mu.Unlock()
	items := srv.signQRCache.List(10)
	if len(items) != 1 || items[0].ActiveID != "269000001" || items[0].Enc != "FIXTUREENC456" ||
		items[0].Code != "CODE8" || items[0].Source != "folder" || items[0].UseCount != 4 {
		t.Fatalf("cache after overwrite=%+v", items)
	}
	st := srv.signinWatcher.Status()
	if st["running"] != true || st["lastCacheID"] != "269000001" {
		t.Fatalf("watcher status=%v", st)
	}
}

func TestSigninWatcherExpiredStopsRemainingQueue(t *testing.T) {
	oldInterval := signWatchPollInterval
	signWatchPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { signWatchPollInterval = oldInterval })
	srv := newTestServer(t)
	var calls int32
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		atomic.AddInt32(&calls, 1)
		return platform.CxSignResult{Expired: true, ActivityID: req.ActiveID, Message: "二维码已过期"}, nil
	}
	dir := t.TempDir()
	if err := srv.signinWatcher.Start(dir, []string{"acc1", "acc2"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.signinWatcher.Stop)
	fixture, err := os.ReadFile(testdataPath("sign_qr_sample.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "expired.png"), fixture, 0644); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 3*time.Second, func() bool {
		return len(srv.signQRCache.List(10)) == 0 && atomic.LoadInt32(&calls) == 1
	}, "expired QR should be deleted and only first account submitted")
	time.Sleep(80 * time.Millisecond)
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("remaining accounts should skip expired cache, calls=%d", got)
	}
	st := srv.signinWatcher.Status()
	events, _ := st["events"].([]SignWatchEvent)
	foundExpired := false
	for _, ev := range events {
		if ev.Kind == "error" && strings.Contains(ev.Message, "过期") {
			foundExpired = true
		}
	}
	if !foundExpired {
		t.Fatalf("missing expired event: %#v", events)
	}
}

func TestSigninWatchAPIStartStop(t *testing.T) {
	srv := newTestServer(t)
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		return platform.CxSignResult{OK: true, Signed: true}, nil
	}
	dir := filepath.Join(t.TempDir(), "shots")
	body, _ := json.Marshal(map[string]interface{}{"dir": dir, "accounts": []string{"acc1", "acc2"}})
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/watch/start", strings.NewReader(string(body))))
	var started map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if started["ok"] != true || started["running"] != true || started["dir"] != dir {
		t.Fatalf("start response=%v", started)
	}
	t.Cleanup(srv.signinWatcher.Stop)
	if !srv.config.GetBool("signin", "watch_enabled", false) || srv.config.Get("signin", "watch_accounts") != "acc1,acc2" {
		t.Fatalf("watch config not persisted")
	}
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/watch/stop", strings.NewReader("{}")))
	var stopped map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &stopped); err != nil {
		t.Fatal(err)
	}
	if stopped["ok"] != true || stopped["running"] != false || srv.config.GetBool("signin", "watch_enabled", true) {
		t.Fatalf("stop response/config=%v", stopped)
	}
}
