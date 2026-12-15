// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"time"

	"coursehub/internal/core"
)

// CxCaptcha 学习通验证码自动通关（移植自 captcha.py）。
// GET /processVerifyPng.ac → 本地 OCR 服务 → GET /html/processVerify.ac?ucode= → 302 成功。
type CxCaptcha struct {
	http    *core.Http
	ocrURL  string
	enabled bool
	log     func(string, string)
	client  *http.Client
}

func NewCxCaptcha(h *core.Http, ocrURL string, enabled bool, log func(string, string)) *CxCaptcha {
	return &CxCaptcha{http: h, ocrURL: strings.TrimRight(ocrURL, "/"), enabled: enabled, log: log,
		client: &http.Client{Timeout: 15 * time.Second}}
}

func (c *CxCaptcha) Available() bool { return c != nil && c.enabled && c.ocrURL != "" }

func (c *CxCaptcha) TryPass() bool {
	if !c.Available() {
		return false
	}
	// 1. 取验证码图片（二进制）
	u := "https://mooc1.chaoxing.com/processVerifyPng.ac?t=" + fmt.Sprint(rand.Intn(2147483647))
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Cookie", c.http.CookieHeader())
	req.Header.Set("User-Agent", core.UA)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")
	resp, err := c.client.Do(req)
	if err != nil {
		return false
	}
	img, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode != 200 || len(img) == 0 {
		return false
	}
	for _, sc := range resp.Header.Values("Set-Cookie") {
		kv := strings.SplitN(sc, ";", 2)[0]
		if i := strings.Index(kv, "="); i > 0 {
			c.http.SetCookie(strings.TrimSpace(kv[:i]), strings.TrimSpace(kv[i+1:]))
		}
	}
	// 2. OCR
	token := c.recognize(img)
	if token == "" {
		return false
	}
	// 3. 提交（不跟随重定向，302=成功）
	cli := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sub, _ := http.NewRequest("GET", "https://mooc1.chaoxing.com/html/processVerify.ac?ucode="+url.QueryEscape(token)+"&app=0", nil)
	sub.Header.Set("Cookie", c.http.CookieHeader())
	sub.Header.Set("User-Agent", core.UA)
	r2, err := cli.Do(sub)
	if err != nil {
		return false
	}
	defer r2.Body.Close()
	ok := r2.StatusCode == 302
	if c.log != nil {
		c.log(statusLevel(ok), fmt.Sprintf("验证码%s（识别=%s）", statusWord(ok), token))
	}
	return ok
}

func (c *CxCaptcha) recognize(img []byte) string {
	req, err := http.NewRequest("POST", c.ocrURL+"/ocr", bytes.NewReader(img))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	r, err := c.client.Do(req)
	if err != nil {
		return ""
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	var o struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &o) != nil {
		return ""
	}
	return o.Text
}

func statusLevel(ok bool) string {
	if ok {
		return "ok"
	}
	return "dim"
}
func statusWord(ok bool) string {
	if ok {
		return "通关成功"
	}
	return "未通过"
}
