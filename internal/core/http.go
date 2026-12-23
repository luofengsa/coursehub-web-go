// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// maxRespBody 上游响应体上限，超过视为异常，避免无限读取打爆内存。
const maxRespBody = 8 << 20

const UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Resp HTTP 响应。
type Resp struct {
	Status  int
	Body    string
	Headers http.Header
}

func (r Resp) OK() bool { return r.Status >= 200 && r.Status < 300 }

// Http 轻量客户端：内置 cookie jar（无域隔离，全量 cookie 发所有请求，对齐 Java）。
// mu 保护 cookies/headers/guard：Web 并发刷课场景下同一 Http 会被多 goroutine 读写，
// Go map 并发读写会 fatal crash（不可 recover），故所有访问经锁，Cookies() 返回副本。
type Http struct {
	client  *http.Client
	noRed   *http.Client
	mu      sync.RWMutex
	cookies map[string]string
	guard   *NetGuard         // 断网恢复（可选）
	headers map[string]string // 默认请求头（浏览器指纹等），每次请求都带
}

// SetGuard 设置断网恢复器；所有请求在网络错误时等待恢复后重试。
func (h *Http) SetGuard(g *NetGuard) {
	h.mu.Lock()
	h.guard = g
	h.mu.Unlock()
}

// guardOf 带锁读取 guard。
func (h *Http) guardOf() *NetGuard {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.guard
}

func NewHttp() *Http {
	tr := &http.Transport{MaxIdleConns: 20, IdleConnTimeout: 30 * time.Second}
	return &Http{
		client: &http.Client{Transport: tr, Timeout: 30 * time.Second},
		noRed: &http.Client{Transport: tr, Timeout: 30 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }},
		cookies: map[string]string{},
		headers: map[string]string{},
	}
}

func (h *Http) SetCookie(k, v string) {
	h.mu.Lock()
	h.cookies[k] = v
	h.mu.Unlock()
}

func (h *Http) Cookie(k string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.cookies[k]
}

// Cookies 返回 cookie 快照（不是内部 map 引用），避免调用方遍历时并发写。
func (h *Http) Cookies() map[string]string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]string, len(h.cookies))
	for k, v := range h.cookies {
		out[k] = v
	}
	return out
}

// SetDefaultHeader 设置每次请求都携带的默认头（如 Chrome 的 sec-ch-ua 指纹）。
// extra 参数优先级更高，可按需覆盖。
func (h *Http) SetDefaultHeader(k, v string) {
	h.mu.Lock()
	if h.headers == nil {
		h.headers = map[string]string{}
	}
	h.headers[k] = v
	h.mu.Unlock()
}

// headersSnapshot 带锁构造 header 快照。
func (h *Http) headersSnapshot() map[string]string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]string, len(h.headers))
	for k, v := range h.headers {
		out[k] = v
	}
	return out
}

func (h *Http) CookieHeader() string {
	h.mu.RLock()
	parts := make([]string, 0, len(h.cookies))
	for k, v := range h.cookies {
		parts = append(parts, k+"="+v)
	}
	h.mu.RUnlock()
	return strings.Join(parts, "; ")
}

// LoadCookies 从 cookies.json 数组字符串加载。
func (h *Http) LoadCookies(jsonStr string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, o := range JArr(Parse(jsonStr)) {
		m := JObj(o)
		n, v := JStr(m, "name"), JStr(m, "value")
		if n != "" {
			h.cookies[n] = v
		}
	}
}

func (h *Http) absorb(resp *http.Response) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, sc := range resp.Header.Values("Set-Cookie") {
		first := strings.SplitN(sc, ";", 2)[0]
		if i := strings.Index(first, "="); i > 0 {
			h.cookies[strings.TrimSpace(first[:i])] = strings.TrimSpace(first[i+1:])
		}
	}
}

func (h *Http) do(client *http.Client, method, u, body, ctype string, extra map[string]string) (Resp, error) {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, u, r)
	if err != nil {
		return Resp{}, err
	}
	req.Header.Set("User-Agent", UA)
	for k, v := range h.headersSnapshot() {
		req.Header.Set(k, v)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if ck := h.CookieHeader(); ck != "" {
		req.Header.Set("Cookie", ck)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	var resp *http.Response
	if g := h.guardOf(); g != nil && body == "" {
		err = g.Retry("HTTP请求", 5, func() error {
			var e error
			resp, e = client.Do(req)
			return e
		})
	} else {
		resp, err = client.Do(req)
	}
	if err != nil {
		return Resp{}, err
	}
	defer resp.Body.Close()
	h.absorb(resp)
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBody+1))
	if err != nil {
		return Resp{}, err
	}
	if len(b) > maxRespBody {
		return Resp{}, fmt.Errorf("响应体超过 %d 字节上限", maxRespBody)
	}
	return Resp{resp.StatusCode, string(b), resp.Header}, nil
}

func (h *Http) Get(u string, extra map[string]string) (Resp, error) {
	return h.do(h.client, "GET", u, "", "", extra)
}
func (h *Http) GetNoRedirect(u string) (Resp, error) {
	return h.do(h.noRed, "GET", u, "", "", nil)
}
func (h *Http) PostForm(u, body string, extra map[string]string) (Resp, error) {
	return h.do(h.client, "POST", u, body, "application/x-www-form-urlencoded;charset=UTF-8", extra)
}
func (h *Http) PostJSON(u, body string, extra map[string]string) (Resp, error) {
	return h.do(h.client, "POST", u, body, "application/json;charset=UTF-8", extra)
}
func (h *Http) PostRaw(u, body, contentType string, extra map[string]string) (Resp, error) {
	return h.do(h.client, "POST", u, body, contentType, extra)
}
func (h *Http) PutJSON(u, body string, extra map[string]string) (Resp, error) {
	return h.do(h.client, "PUT", u, body, "application/json;charset=UTF-8", extra)
}
func (h *Http) PutRaw(u, body, contentType string, extra map[string]string) (Resp, error) {
	return h.do(h.client, "PUT", u, body, contentType, extra)
}

func (h *Http) Location(r Resp) string { return r.Headers.Get("Location") }

// GetFollowCookies 手动跟随重定向，每步吸收 cookie（CAS 换票链）。
func (h *Http) GetFollowCookies(u string, max int) (Resp, error) {
	cur := u
	for i := 0; i < max; i++ {
		resp, err := h.GetNoRedirect(cur)
		if err != nil {
			return resp, err
		}
		if resp.Status >= 300 && resp.Status < 400 {
			loc := h.Location(resp)
			if loc != "" {
				if strings.HasPrefix(loc, "http") {
					cur = loc
				} else {
					base, _ := url.Parse(cur)
					ref, _ := url.Parse(loc)
					cur = base.ResolveReference(ref).String()
				}
				continue
			}
		}
		return resp, nil
	}
	return Resp{0, "重定向次数过多", nil}, nil
}
