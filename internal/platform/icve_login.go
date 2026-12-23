// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

// icve_login.go —— 智慧职教官方 SSO 登录（二维码 / 账号密码）。
//
// 协议来自 2026-12 官方 sso.icve.com.cn 前端：
//   - 二维码：GET /prod-api/v2/user/generateQrCode 返回 qrUrl(二维码文本)/sceneId/expireTime
//     GET /prod-api/v2/user/status/{sceneId} 轮询：status 0 等待 / 1 已扫码待确认 / 2 成功(token) / 3 过期
//   - 账号密码：POST /prod-api/v2/user/authenticate {userName} → 返回 status/random
//     POST /prod-api/v2/user/userLogin {userName,password,type:1,webPageSource:1,...}
//     老接口 POST /data/userLoginV2 作为回退。
// 成功后保存返回的 sso token 到 session.json；后续 LoadAuth 再向三域 auth/passLogin 换 access_token。

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
)

const icveSSODefault = "https://sso.icve.com.cn/prod-api"

var (
	icveSSOEndpoint   = icveSSODefault
	icveQRPollEvery   = 2 * time.Second
	icveQRDefaultTTL  = 300 * time.Second
	icveBrowserIDOnce sync.Once
	icveBrowserIDVal  string
)

// icveBrowserIDValue 生成稳定的浏览器指纹头（SSO POST 接口要求 browserId）。
func icveBrowserIDValue() string {
	icveBrowserIDOnce.Do(func() {
		var b [16]byte
		if _, err := rand.Read(b[:]); err == nil {
			icveBrowserIDVal = hex.EncodeToString(b[:])
			return
		}
		sum := md5.Sum([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
		icveBrowserIDVal = hex.EncodeToString(sum[:])
	})
	return icveBrowserIDVal
}

func icveSSOHeaders() map[string]string {
	return map[string]string{
		"Accept":    "application/json, text/plain, */*",
		"Language":  "cn",
		"browserId": icveBrowserIDValue(),
		"Origin":    "https://sso.icve.com.cn",
		"Referer":   "https://sso.icve.com.cn/sso/auth",
	}
}

func icveSSOBase() string {
	if v := strings.TrimSpace(icveSSOEndpoint); v != "" {
		return strings.TrimRight(v, "/")
	}
	return icveSSODefault
}

func icveSSOJSON(h *core.Http, method, path string, body map[string]interface{}) (map[string]interface{}, error) {
	u := icveSSOBase() + "/" + strings.TrimLeft(path, "/")
	var resp core.Resp
	var err error
	if method == "GET" {
		resp, err = h.Get(u, icveSSOHeaders())
	} else {
		resp, err = h.PostJSON(u, core.Dump(body), icveSSOHeaders())
	}
	if err != nil {
		return nil, err
	}
	if resp.Status >= 400 {
		return nil, fmt.Errorf("HTTP %d", resp.Status)
	}
	parsed := core.JObj(core.Parse(resp.Body))
	if len(parsed) == 0 {
		return nil, fmt.Errorf("SSO 返回非 JSON")
	}
	code := core.JNum(parsed, "code", -1)
	if code >= 0 && code != 200 {
		msg := core.JStr(parsed, "msg")
		if msg == "" {
			msg = fmt.Sprintf("code=%d", code)
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return parsed, nil
}

// IcveQRSession 智慧职教扫码登录会话。
type IcveQRSession struct {
	mu       sync.RWMutex
	ID       string
	Slug     string
	StateDir string
	QRText   string
	QR       string // 与 QRSession 兼容的字段：二维码文本（前端用 QR 编码器渲染）
	State    string
	Message  string
	Created  time.Time
	done     chan struct{}
	doneOnce sync.Once
}

func (s *IcveQRSession) Done() <-chan struct{} { return s.done }

func (s *IcveQRSession) finish() {
	if s.done != nil {
		s.doneOnce.Do(func() { close(s.done) })
	}
}

func (s *IcveQRSession) snapshot() IcveQRSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return IcveQRSession{ID: s.ID, Slug: s.Slug, StateDir: s.StateDir, QRText: s.QRText,
		QR: s.QRText, State: s.State, Message: s.Message, Created: s.Created}
}

func (s *IcveQRSession) set(state, msg string) {
	s.mu.Lock()
	terminal := false
	if state != "" {
		s.State = state
		terminal = state == "success" || state == "failed" || state == "expired"
	}
	if msg != "" {
		s.Message = msg
	}
	s.mu.Unlock()
	if terminal {
		s.finish()
	}
}

var icveQRSessions = struct {
	sync.Mutex
	m map[string]*IcveQRSession
}{m: map[string]*IcveQRSession{}}

const maxIcveQRSessions = 16

// StartIcveQR 获取官方二维码并启动后台状态轮询。
func StartIcveQR(slug, stateDir string) (*IcveQRSession, error) {
	if !core.ValidSlug(slug) {
		return nil, fmt.Errorf("无效的档案名：%q", slug)
	}
	if stateDir == "" {
		stateDir = filepath.Join("profiles", slug, "state")
	}
	h := core.NewHttp()
	raw, err := icveSSOJSON(h, "GET", "v2/user/generateQrCode", nil)
	if err != nil {
		return nil, fmt.Errorf("获取智慧职教二维码失败：%w", err)
	}
	data := core.JObj(raw["data"])
	qrText := strings.TrimSpace(core.JStr(data, "qrUrl"))
	sceneID := strings.TrimSpace(core.JStr(data, "sceneId"))
	if qrText == "" || sceneID == "" {
		return nil, fmt.Errorf("智慧职教二维码响应缺少 qrUrl/sceneId")
	}
	ttl := icveQRDefaultTTL
	if exp := core.JNum(data, "expireTime", 0); exp > 0 {
		ttl = time.Duration(exp) * time.Second
	}
	sess := &IcveQRSession{
		ID: "IQ" + randomUUID(), Slug: slug, StateDir: stateDir,
		QRText: qrText, QR: qrText, State: "waiting", Message: "等待扫码",
		Created: time.Now(), done: make(chan struct{}),
	}

	// 清理过期/终态旧会话，并限制活动会话数量。
	cutoff := time.Now().Add(-10 * time.Minute)
	icveQRSessions.Lock()
	for k, old := range icveQRSessions.m {
		snap := old.snapshot()
		if snap.State == "success" || snap.State == "failed" || snap.State == "expired" || snap.Created.Before(cutoff) {
			old.finish()
			delete(icveQRSessions.m, k)
		}
	}
	for len(icveQRSessions.m) >= maxIcveQRSessions {
		var oldestKey string
		var oldest *IcveQRSession
		for k, old := range icveQRSessions.m {
			if oldest == nil || old.Created.Before(oldest.Created) {
				oldestKey, oldest = k, old
			}
		}
		if oldest == nil {
			break
		}
		oldest.finish()
		delete(icveQRSessions.m, oldestKey)
	}
	icveQRSessions.m[sess.ID] = sess
	icveQRSessions.Unlock()

	go runIcveQR(sess, h, sceneID, ttl)
	return &IcveQRSession{ID: sess.ID, Slug: slug, QRText: qrText, QR: qrText, State: "waiting", Message: "等待扫码"}, nil
}

// PollIcveQR 查询扫码状态（返回快照）。
func PollIcveQR(id string) *IcveQRSession {
	icveQRSessions.Lock()
	s := icveQRSessions.m[id]
	icveQRSessions.Unlock()
	if s == nil {
		return nil
	}
	snap := s.snapshot()
	return &snap
}

func runIcveQR(sess *IcveQRSession, h *core.Http, sceneID string, ttl time.Duration) {
	deadline := time.Now().Add(ttl)
	interval := icveQRPollEvery
	if interval <= 0 {
		interval = 2 * time.Second
	}
	scanned := false
	for {
		select {
		case <-sess.Done():
			return
		case <-time.After(interval):
		}
		if time.Now().After(deadline) {
			sess.set("expired", "二维码已过期，请刷新")
			return
		}
		raw, err := icveSSOJSON(h, "GET", "v2/user/status/"+url.PathEscape(sceneID), nil)
		if err != nil {
			continue
		}
		data := core.JObj(raw["data"])
		switch core.JNum(data, "status", 0) {
		case 0:
			// 等待扫码
		case 1:
			if !scanned {
				scanned = true
				sess.set("scanned", "已扫码，请在手机确认")
			}
		case 2:
			token := strings.TrimSpace(core.JStr(data, "token"))
			if token == "" {
				sess.set("failed", "登录成功但未返回 token")
				return
			}
			if err := SaveToken(sess.Slug, token, sess.StateDir); err != nil {
				sess.set("failed", "保存登录态失败："+err.Error())
				return
			}
			sess.set("success", "登录成功")
			return
		case 3:
			sess.set("expired", "二维码已过期，请刷新")
			return
		}
	}
}

// icveSaveLoginToken 保存 token 并回读验证 session.json 可被下一次 LoadAuth 读取。
func icveSaveLoginToken(slug, token, stateDir string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("登录响应未返回 token")
	}
	return SaveToken(slug, token, stateDir)
}

// LoginIcvePassword 智慧职教账号密码登录。
// 优先走 2026-12 官网 `/prod-api/v2/user/userLogin`；若账号被要求滑块验证，尝试旧版
// `/prod-api/data/userLoginV2`（部分账号/环境可直登），否则返回明确的可读提示。
func LoginIcvePassword(slug, user, pass, stateDir string) (bool, string) {
	if !core.ValidSlug(slug) {
		return false, "无效的档案名"
	}
	user, pass = strings.TrimSpace(user), strings.TrimSpace(pass)
	if user == "" || pass == "" {
		return false, "请输入账号和密码"
	}
	if stateDir == "" {
		stateDir = filepath.Join("profiles", slug, "state")
	}
	h := core.NewHttp()

	// 1) 新官方登录前置检查：是否要求滑块验证（status=true → 需验证码；false 时用 random 通过）。
	needCaptcha := false
	random := ""
	preMsg := ""
	var randomCookie map[string]string
	if raw, err := icveSSOJSON(h, "POST", "v2/user/authenticate", map[string]interface{}{"userName": user}); err == nil {
		data := core.JObj(raw["data"])
		needCaptcha = core.JBool(data["status"])
		random = strings.TrimSpace(core.JStr(data, "random"))
		randomCookie = h.Cookies()
	}

	// 2) 新版登录接口（无滑块/可直登时）。
	if !needCaptcha {
		payload := map[string]interface{}{
			"userName": user, "password": pass, "type": 1, "webPageSource": 1,
			"isNationalLogin": false, "wxRandom": "",
		}
		if random != "" {
			payload["random"] = random
		}
		if raw, err := icveSSOJSON(h, "POST", "v2/user/userLogin", payload); err == nil {
			data := core.JObj(raw["data"])
			token := strings.TrimSpace(core.JStr(data, "token"))
			if token == "" {
				token = strings.TrimSpace(core.JStr(data, "access_token"))
			}
			if token != "" {
				if err := icveSaveLoginToken(slug, token, stateDir); err != nil {
					return false, err.Error()
				}
				return true, "登录成功"
			}
			if msg := core.JStr(raw, "msg"); msg != "" {
				preMsg = msg
			} else {
				preMsg = "登录响应未返回 token"
			}
		} else {
			preMsg = err.Error()
		}
	} else {
		preMsg = "该账号触发滑块验证"
	}

	// 3) 旧版 /data/userLoginV2 回退（参考 11273 项目，不带滑块时部分账号可直登）。
	h2 := core.NewHttp()
	for k, v := range randomCookie {
		h2.SetCookie(k, v)
	}
	legacy := map[string]interface{}{"userName": user, "password": pass, "type": 1, "webPageSource": 1}
	if raw, err := icveSSOJSON(h2, "POST", "data/userLoginV2", legacy); err == nil {
		data := core.JObj(raw["data"])
		token := strings.TrimSpace(core.JStr(data, "token"))
		if token == "" {
			token = strings.TrimSpace(core.JStr(data, "access_token"))
		}
		if token != "" {
			if err := icveSaveLoginToken(slug, token, stateDir); err != nil {
				return false, err.Error()
			}
			return true, "登录成功"
		}
		if msg := core.JStr(raw, "msg"); msg != "" {
			preMsg = msg
		}
	} else if preMsg == "" {
		preMsg = err.Error()
	}

	if needCaptcha {
		return false, "当前账号密码登录需要滑块验证，请使用左侧扫码登录（二维码登录不受滑块影响）"
	}
	if preMsg == "" {
		preMsg = "账号或密码错误，或登录被平台限制"
	}
	return false, "登录失败：" + preMsg
}

// icveVerifySavedToken 读回 session.json 的 sso_token，用于测试/诊断。
func icveVerifySavedToken(stateDir string) string {
	b, err := os.ReadFile(filepath.Join(stateDir, "session.json"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(core.JStr(core.JObj(core.Parse(string(b))), "sso_token"))
}
