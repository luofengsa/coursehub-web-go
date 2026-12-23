// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
)

// 由 chaoxing.go 物理拆分而来（同包，行为不变）。

// ---------- 账密登录 ----------

// pkcs7 填充（AES 块 16 字节，等价 Java PKCS5Padding）。
func pkcs7Pad(raw []byte) []byte {
	pad := aes.BlockSize - len(raw)%aes.BlockSize
	return append(append([]byte{}, raw...), bytes.Repeat([]byte{byte(pad)}, pad)...)
}

// aesEncrypt 学习通 AES-128-CBC key=iv，输出 Base64。
func aesEncrypt(plain string) (string, error) {
	block, err := aes.NewCipher([]byte(aesKey))
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad([]byte(plain))
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, []byte(aesKey)).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out), nil
}

// LoginPassword 账密登录并保存 cookie。
func LoginPassword(slug, user, pass, stateDir string) (bool, string) {
	if strings.TrimSpace(user) == "" || strings.TrimSpace(pass) == "" {
		return false, "账号或密码为空"
	}
	uname, err := aesEncrypt(strings.TrimSpace(user))
	if err != nil {
		return false, "AES 加密失败：" + err.Error()
	}
	pwd, err := aesEncrypt(strings.TrimSpace(pass))
	if err != nil {
		return false, "AES 加密失败：" + err.Error()
	}
	body := "fid=-1&uname=" + url.QueryEscape(uname) + "&password=" + url.QueryEscape(pwd) +
		"&refer=https%3A%2F%2Fi.chaoxing.com&t=true&forbidotherlogin=0" +
		"&validate=&doubleFactorLogin=0&independentId=0"
	h := core.NewHttp()
	// 登录也需带官方浏览器指纹头（sec-ch-*），与刷课 client 一致，避免风控。
	for k, v := range cxBrowserHeaders {
		h.SetDefaultHeader(k, v)
	}
	r, err := h.PostForm(passHost+"/fanyalogin", body, map[string]string{
		"Referer": passHost + "/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com",
	})
	if err != nil {
		return false, err.Error()
	}
	o := core.JObj(core.Parse(r.Body))
	// 双因子：status=true 但会话未完成，不能当成功保存（协议总档 §1.6）。
	tf2 := core.JStr(o, "twoFactorLoginPCUrl")
	if core.JBool(o["containTwoFactorLogin"]) || tf2 != "" {
		return false, "需要双因子二次校验，请在浏览器完成：" + tf2
	}
	if !core.JBool(o["status"]) {
		return false, core.JStr(o, "msg2")
	}
	if err := saveCookiesFor(slug, stateDir, h); err != nil {
		return true, "登录成功（cookie 保存失败：" + err.Error() + "）"
	}
	fetchAndSaveCxNickname(slug, stateDir, h)
	return true, "登录成功"
}

// ---------- 二维码登录 ----------

// CxQRSession 学习通二维码登录会话（避免与智慧树 QRSession 冲突）。
type CxQRSession struct {
	mu           sync.RWMutex
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	StateDir     string `json:"-"`
	Platform     string `json:"platform"`
	QR           string `json:"qr"` // base64 PNG
	State        string `json:"state"`
	Message      string `json:"message"`
	TwoFactorURL string `json:"twoFactorUrl"` // 双因子二次校验跳转地址（need2fa 时透给前端）
	Created      time.Time
	done         chan struct{}
	doneOnce     sync.Once
}

func (q *CxQRSession) Done() <-chan struct{} { return q.done }

func (q *CxQRSession) finish() {
	if q.done != nil {
		q.doneOnce.Do(func() { close(q.done) })
	}
}

// maxCxQRSessions 限制学习通二维码轮询会话数量，避免反复启动登录堆积 goroutine。
const maxCxQRSessions = 32

func (q *CxQRSession) set(state, message, qr string) {
	q.mu.Lock()
	terminal := false
	if state != "" {
		q.State = state
		terminal = state == "success" || state == "failed" || state == "expired"
	}
	if message != "" {
		q.Message = message
	}
	if qr != "" {
		q.QR = qr
	}
	q.mu.Unlock()
	if terminal {
		q.finish()
	}
}

func (q *CxQRSession) snapshot() CxQRSession {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return CxQRSession{ID: q.ID, Slug: q.Slug, StateDir: q.StateDir, Platform: q.Platform,
		QR: q.QR, State: q.State, Message: q.Message, TwoFactorURL: q.TwoFactorURL}
}

// set2FA 记录双因子跳转地址，不改终态（登录尚未完成，仍需手机二次校验）。
func (q *CxQRSession) set2FA(url string) {
	q.mu.Lock()
	q.TwoFactorURL = url
	q.mu.Unlock()
}

var cxQRSessions sync.Map // map[string]*CxQRSession
var cxQRSessionsMu sync.Mutex

// StartCxQR 发起学习通二维码登录，等待二维码就绪后返回会话。
func StartCxQR(slug, stateDir string) (*CxQRSession, error) {
	id := "CXQ" + randomUUID()
	s := &CxQRSession{ID: id, Slug: slug, StateDir: stateDir, Platform: "chaoxing", State: "waiting", Created: time.Now(), done: make(chan struct{})}
	// 清理超过 10 分钟或已到终态的旧会话，并通知后台轮询退出。
	cutoff := time.Now().Add(-10 * time.Minute)
	var stale []interface{}
	cxQRSessions.Range(func(key, val interface{}) bool {
		old, ok := val.(*CxQRSession)
		if !ok {
			return true
		}
		old.mu.RLock()
		terminal := old.State == "success" || old.State == "failed" || old.State == "expired"
		old.mu.RUnlock()
		if terminal || old.Created.Before(cutoff) {
			old.finish()
			stale = append(stale, key)
		}
		return true
	})
	for _, key := range stale {
		cxQRSessions.Delete(key)
	}
	// 达上限时淘汰最早创建的会话，避免长期运行堆积 goroutine。
	cxQRSessionsMu.Lock()
	defer cxQRSessionsMu.Unlock()
	for {
		var count int
		var oldestKey interface{}
		var oldest *CxQRSession
		cxQRSessions.Range(func(key, val interface{}) bool {
			count++
			old, ok := val.(*CxQRSession)
			if ok && (oldest == nil || old.Created.Before(oldest.Created)) {
				oldestKey, oldest = key, old
			}
			return true
		})
		if count < maxCxQRSessions || oldest == nil {
			break
		}
		oldest.finish()
		cxQRSessions.Delete(oldestKey)
	}
	cxQRSessions.Store(id, s)
	go runCXQR(s)
	for i := 0; i < 80; i++ {
		snap := s.snapshot()
		if snap.QR != "" || snap.State != "waiting" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	snap := s.snapshot()
	return &snap, nil
}

// PollCxQR 按 id 查询学习通二维码登录状态。
func PollCxQR(id string) *CxQRSession {
	v, ok := cxQRSessions.Load(id)
	if !ok {
		return nil
	}
	s, ok := v.(*CxQRSession)
	if !ok {
		return nil
	}
	snap := s.snapshot()
	return &snap
}

// StartQR 发起学习通二维码登录（web 适配层调用），等待二维码就绪。
func StartQR(slug, stateDir string) (*CxQRSession, error) { return StartCxQR(slug, stateDir) }

// PollQR 统一分发：CXQ 前缀为学习通，其余为智慧树，统一返回 *QRSession。
func PollQR(id string) *QRSession {
	if len(id) >= 3 && id[:3] == "CXQ" {
		if c := PollCxQR(id); c != nil {
			return &QRSession{ID: c.ID, Slug: c.Slug, Platform: c.Platform,
				QR: c.QR, State: c.State, Message: c.Message}
		}
		return nil
	}
	if len(id) >= 2 && id[:2] == "IQ" {
		if c := PollIcveQR(id); c != nil {
			return &QRSession{ID: c.ID, Slug: c.Slug, Platform: "icve",
				QR: c.QRText, State: c.State, Message: c.Message}
		}
		return nil
	}
	return pollZhsQR(id)
}

// extractInput 兼容 value/id 两种顺序、双/单引号、属性换行等写法。
// 线上页面样例：<input type="hidden" value="fd3265c4..." id="uuid"/>
var (
	reInputValueBeforeID = map[string]*regexp.Regexp{}
	reInputIDBeforeValue = map[string]*regexp.Regexp{}
)

func inputFieldRe(field string, valueFirst bool) *regexp.Regexp {
	if re := inputFieldReCache(field, valueFirst); re != nil {
		return re
	}
	q := regexp.QuoteMeta(field)
	var re *regexp.Regexp
	if valueFirst {
		re = regexp.MustCompile(`(?is)<input\b[^>]*\bvalue\s*=\s*["']([^"']+)["'][^>]*\bid\s*=\s*["']` + q + `["']`)
	} else {
		re = regexp.MustCompile(`(?is)<input\b[^>]*\bid\s*=\s*["']` + q + `["'][^>]*\bvalue\s*=\s*["']([^"']+)["']`)
	}
	if valueFirst {
		reInputValueBeforeID[field] = re
	} else {
		reInputIDBeforeValue[field] = re
	}
	return re
}

func inputFieldReCache(field string, valueFirst bool) *regexp.Regexp {
	if valueFirst {
		return reInputValueBeforeID[field]
	}
	return reInputIDBeforeValue[field]
}

func extractInput(page, field string) string {
	if m := inputFieldRe(field, true).FindStringSubmatch(page); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	if m := inputFieldRe(field, false).FindStringSubmatch(page); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// extractTokenFromScript 兜底：从 var enc = "xxx"; var uuid = "xxx"; 提取令牌。
func extractTokenFromScript(page, field string) string {
	re := regexp.MustCompile(`(?m)\b(?:var\s+)?` + regexp.QuoteMeta(field) + `\s*=\s*["']([0-9a-zA-Z_-]{16,})["']`)
	if m := re.FindStringSubmatch(page); len(m) >= 2 {
		return m[1]
	}
	return ""
}

func parseLoginTokens(page string) (uuid, enc string) {
	uuid = extractInput(page, "uuid")
	enc = extractInput(page, "enc")
	if uuid == "" {
		uuid = extractTokenFromScript(page, "uuid")
	}
	if enc == "" {
		enc = extractTokenFromScript(page, "enc")
	}
	return
}

// fetchBytes 带登录 cookie 下载二维码原图（二进制）。
func fetchBytes(u, cookie string) ([]byte, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const maxQRBytes = 8 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxQRBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxQRBytes {
		return nil, fmt.Errorf("二维码响应超过 %d 字节上限", maxQRBytes)
	}
	return b, nil
}

func fetchQR(h *core.Http, s *CxQRSession, uuid string) error {
	u := passHost + "/createqr?uuid=" + url.QueryEscape(uuid) + "&fid=-1"
	b, err := fetchBytes(u, h.CookieHeader())
	if err != nil {
		return err
	}
	path := qrPath(s.Slug, s.StateDir)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err == nil {
		_ = os.WriteFile(path, b, 0644)
	}
	s.set("", "", base64.StdEncoding.EncodeToString(b))
	return nil
}

// runCXQR 登录页取 uuid+enc → 二维码 → 轮询 getauthstatus/v2。
func runCXQR(s *CxQRSession) {
	// 会话在进入后台前就已被清理时直接退出。
	select {
	case <-s.Done():
		return
	default:
	}
	h := core.NewHttp()
	slug := s.snapshot().Slug
	stateDir := s.snapshot().StateDir
	defer func() {
		if r := recover(); r != nil {
			s.set("failed", fmt.Sprint(r), "")
		}
	}()
	// newPage 对齐官方 location.reload()：重新拉登录页取一对新的 uuid/enc 并重画二维码。
	// type=6（客户端取消）/ type=7（出错）官方都是刷新登录页重取，而不是终止（协议总档 §1.5）。
	// 直接把取到的令牌写回外层 uuid/enc，保证「画的码」与「轮询的令牌」始终同一对。
	uuid, encVal := "", ""
	newPage := func() bool {
		page, err := h.Get(passHost+"/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com", nil)
		if err != nil {
			return false
		}
		u, e := parseLoginTokens(page.Body)
		if u == "" || e == "" {
			return false
		}
		if err := fetchQR(h, s, u); err != nil {
			return false
		}
		uuid, encVal = u, e
		return true
	}
	newPageWithState := func(state, msg string) bool {
		if !newPage() {
			return false
		}
		s.set(state, msg, "")
		return true
	}

	if !newPage() {
		s.set("failed", "无法获取登录令牌或二维码", "")
		return
	}

	// refreshQR 调官方 /refreshQRCode 取新 uuid/enc 并重画二维码（type=2/7 用）。
	refreshQR := func() bool {
		rr, err := h.PostForm(passHost+"/refreshQRCode", "", nil)
		if err == nil {
			ro := core.JObj(core.Parse(rr.Body))
			nu, ne := core.JStr(ro, "uuid"), core.JStr(ro, "enc")
			if nu != "" {
				uuid, encVal = nu, ne
			}
		}
		if uuid == "" || encVal == "" {
			return newPage()
		}
		return fetchQR(h, s, uuid) == nil
	}

	for i := 0; i < 50; {
		// 会话被清理/终态时及时退出，不再继续轮询。
		select {
		case <-s.Done():
			return
		case <-time.After(3 * time.Second):
		}
		i++ // 每次轮询计数（刷新二维码时归零）
		form := "enc=" + url.QueryEscape(encVal) + "&uuid=" + url.QueryEscape(uuid) +
			"&doubleFactorLogin=0&forbidotherlogin=0"
		r, err := h.PostForm(passHost+"/getauthstatus/v2", form,
			map[string]string{"Referer": passHost + "/login"})
		if err != nil {
			continue
		}
		// getauthstatus/v2 返回两种情况：{status:true,...} 或 {status:false,data:{type:...}}
		root := core.JObj(core.Parse(r.Body))
		d := core.JObj(root["data"])
		if core.JBool(root["status"]) || core.JBool(d["status"]) {
			// 双因子：官方跳 twoFactorLoginPCUrl，此时会话尚未完成，不能当成功保存。
			tf2 := core.JStr(root, "twoFactorLoginPCUrl")
			if tf2 == "" {
				tf2 = core.JStr(d, "twoFactorLoginPCUrl")
			}
			if core.JBool(root["containTwoFactorLogin"]) || core.JBool(d["containTwoFactorLogin"]) || tf2 != "" {
				s.set2FA(tf2)
				s.set("need2fa", "需要双因子二次校验", "")
				return // 等前端引导用户走双因子页，不落 cookie
			}
			// 官方成功后会跳 data.url 完成票据兑换/落地，先访问一次再存 cookie。
			dataURL := core.JStr(root, "url")
			if dataURL == "" {
				dataURL = core.JStr(d, "url")
			}
			if dataURL != "" {
				if strings.HasPrefix(dataURL, "/") {
					dataURL = passHost + dataURL
				}
				if strings.HasPrefix(dataURL, "http") {
					_, _ = h.Get(dataURL, nil) // 忽略跳转页内容，只为让服务端种完整会话 cookie
				}
			}
			if err := saveCookiesFor(slug, stateDir, h); err != nil {
				s.set("failed", "cookie 保存失败："+err.Error(), "")
				return
			}
			fetchAndSaveCxNickname(slug, stateDir, h)
			s.set("success", "登录成功", "")
			return
		}
		typ := core.JNum(d, "type", 0)
		if typ == 0 {
			typ = core.JNum(root, "type", 0)
		}
		switch typ {
		case 4:
			nick := core.JStr(d, "nickname")
			if nick == "" {
				nick = core.JStr(root, "nickname")
			}
			msg := "已扫码，请在手机确认"
			if nick != "" {
				msg = "已扫码：" + nick + "，请在手机确认"
			}
			s.set("scanned", msg, "")
		case 6:
			// 官方 location.reload() 重取 uuid/enc，不是「已取消/过期」终止。
			if !newPageWithState("waiting", "已取消，二维码已刷新，请重新扫码") {
				s.set("failed", "刷新二维码失败", "")
				return
			}
		case 7:
			// 官方：提示 mes 后调 refreshQRCode 取新码（不是重拉 login 页）。
			msg := core.JStr(d, "mes")
			if msg == "" {
				msg = core.JStr(root, "mes")
			}
			if msg == "" {
				msg = "扫码出错，正在刷新二维码"
			}
			if !refreshQR() {
				s.set("failed", "刷新二维码失败", "")
				return
			}
			i = 0 // 官方刷新后重置轮询计数
			s.set("waiting", msg, "")
		case 2:
			// 官方：停表+c=0+refreshQRCode。
			if !refreshQR() {
				s.set("expired", "二维码失效", "")
				return
			}
			i = 0
			s.set("waiting", "已刷新二维码", "")
		}
	}
	s.set("expired", "二维码超时", "")
}
