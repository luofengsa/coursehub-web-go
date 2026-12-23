// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func withIcveSSO(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	oldBase, oldPoll := icveSSOEndpoint, icveQRPollEvery
	icveSSOEndpoint = srv.URL + "/prod-api"
	icveQRPollEvery = 10 * time.Millisecond
	t.Cleanup(func() {
		icveSSOEndpoint, icveQRPollEvery = oldBase, oldPoll
		srv.Close()
	})
	return srv
}

func TestICVEQRLoginFullChain(t *testing.T) {
	var mu sync.Mutex
	polls := 0
	withIcveSSO(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("browserId") == "" || r.Header.Get("Language") == "" {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "缺少浏览器头"})
			return
		}
		switch r.URL.Path {
		case "/prod-api/v2/user/generateQrCode":
			if r.Method != "GET" {
				icveReply(w, 405, map[string]interface{}{"code": 405})
				return
			}
			icveReply(w, 200, map[string]interface{}{"code": 200, "msg": "ok", "data": map[string]interface{}{
				"qrUrl": "https://sso.icve.com.cn/weChatScanningCode?sc=unit-test", "sceneId": "scene-unit-1",
				"status": 0, "expireTime": 30, "envState": 2,
			}})
		case "/prod-api/v2/user/status/scene-unit-1":
			mu.Lock()
			polls++
			n := polls
			mu.Unlock()
			if n == 1 {
				icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"sceneId": "scene-unit-1", "status": 1}})
				return
			}
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{
				"sceneId": "scene-unit-1", "status": 2, "token": "SSO_QR_UNIT_TOKEN", "userId": "u-1",
			}})
		default:
			icveReply(w, 404, map[string]interface{}{"code": 404})
		}
	})
	stateDir := t.TempDir()
	sess, err := StartIcveQR("acc", stateDir)
	if err != nil {
		t.Fatalf("StartIcveQR: %v", err)
	}
	if sess == nil || !strings.HasPrefix(sess.ID, "IQ") || sess.QRText == "" || sess.QRText != sess.QR {
		t.Fatalf("二维码会话异常：%#v", sess)
	}
	deadline := time.Now().Add(2 * time.Second)
	var last *IcveQRSession
	for time.Now().Before(deadline) {
		last = PollIcveQR(sess.ID)
		if last != nil && last.State == "success" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if last == nil || last.State != "success" {
		t.Fatalf("扫码状态未成功：%#v", last)
	}
	if tok := icveVerifySavedToken(stateDir); tok != "SSO_QR_UNIT_TOKEN" {
		t.Fatalf("扫码成功未保存 sso token：%q", tok)
	}
	if generic := PollQR(sess.ID); generic == nil || generic.Platform != "icve" || generic.State != "success" || generic.QR != sess.QRText {
		t.Fatalf("PollQR 未正确分发智慧职教二维码：%#v", generic)
	}
	mu.Lock()
	defer mu.Unlock()
	if polls < 2 {
		t.Fatalf("应至少轮询到扫码中与成功两种状态，实际 %d", polls)
	}
}

func TestICVEPasswordLoginV2(t *testing.T) {
	var mu sync.Mutex
	loginCalled := 0
	authCalled := 0
	withIcveSSO(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("browserId") == "" || r.Header.Get("Language") == "" {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "缺少浏览器头"})
			return
		}
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/prod-api/v2/user/authenticate":
			mu.Lock()
			authCalled++
			mu.Unlock()
			if fmt.Sprint(body["userName"]) != "student01" {
				icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "账号错误"})
				return
			}
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"status": false, "random": "rnd-123"}})
		case "/prod-api/v2/user/userLogin":
			mu.Lock()
			loginCalled++
			mu.Unlock()
			if fmt.Sprint(body["userName"]) != "student01" || fmt.Sprint(body["password"]) != "pw-123" ||
				fmt.Sprint(body["type"]) != "1" || fmt.Sprint(body["webPageSource"]) != "1" || fmt.Sprint(body["random"]) != "rnd-123" {
				icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "新版登录字段错误"})
				return
			}
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"token": "SSO_PWD_UNIT_TOKEN", "userId": "u-2"}})
		case "/prod-api/data/userLoginV2":
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "不应回退旧接口"})
		default:
			icveReply(w, 404, map[string]interface{}{"code": 404})
		}
	})
	stateDir := t.TempDir()
	ok, msg := LoginIcvePassword("acc", " student01 ", " pw-123 ", stateDir)
	if !ok {
		t.Fatalf("新版账号密码登录失败：%s", msg)
	}
	if tok := icveVerifySavedToken(stateDir); tok != "SSO_PWD_UNIT_TOKEN" {
		t.Fatalf("密码登录未保存 token：%q", tok)
	}
	mu.Lock()
	defer mu.Unlock()
	if authCalled != 1 || loginCalled != 1 {
		t.Fatalf("调用次数不符：auth=%d login=%d", authCalled, loginCalled)
	}
}

func TestICVEPasswordLoginCaptchaAndLegacyFallback(t *testing.T) {
	var mu sync.Mutex
	v2Called := 0
	legacyCalled := 0
	withIcveSSO(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/prod-api/v2/user/authenticate":
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"status": true}})
		case "/prod-api/v2/user/userLogin":
			mu.Lock()
			v2Called++
			mu.Unlock()
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "需要滑块"})
		case "/prod-api/data/userLoginV2":
			mu.Lock()
			legacyCalled++
			mu.Unlock()
			if fmt.Sprint(body["userName"]) != "student02" || fmt.Sprint(body["password"]) != "pw-456" || fmt.Sprint(body["type"]) != "1" {
				icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "旧接口字段错误"})
				return
			}
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"token": "SSO_LEGACY_UNIT_TOKEN"}})
		default:
			icveReply(w, 404, map[string]interface{}{"code": 404})
		}
	})
	stateDir := t.TempDir()
	ok, msg := LoginIcvePassword("acc", "student02", "pw-456", stateDir)
	if !ok {
		t.Fatalf("需要滑块时旧接口回退应成功：%s", msg)
	}
	if tok := icveVerifySavedToken(stateDir); tok != "SSO_LEGACY_UNIT_TOKEN" {
		t.Fatalf("旧接口回退未保存 token：%q", tok)
	}
	mu.Lock()
	defer mu.Unlock()
	if v2Called != 0 || legacyCalled != 1 {
		t.Fatalf("需要滑块时不应调用新版密码接口，v2=%d legacy=%d", v2Called, legacyCalled)
	}
}

func TestICVEPasswordLoginCaptchaOnlyMessage(t *testing.T) {
	withIcveSSO(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prod-api/v2/user/authenticate":
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"status": true}})
		case "/prod-api/data/userLoginV2":
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "验证失败"})
		default:
			icveReply(w, 404, map[string]interface{}{"code": 404})
		}
	})
	ok, msg := LoginIcvePassword("acc", "student03", "wrong", t.TempDir())
	if ok || !strings.Contains(msg, "滑块验证") || !strings.Contains(msg, "扫码登录") {
		t.Fatalf("滑块验证场景应提示改用扫码登录：ok=%v msg=%q", ok, msg)
	}
}
