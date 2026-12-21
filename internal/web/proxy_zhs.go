package web

import (
	"encoding/base64"
	"encoding/json"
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

// 智慧树反向代理：把官方播放页（含 253/腾讯防水墙滑块组件）经本项目后端代理，
// 用账号已保存的 cookie 复用登录态，在 Web 页 iframe 内就地完成滑块验证。
// 过验证后官方 JS 把 validate 回传智慧树服务器、服务端按会话解除风控，
// 无需用户另开官方页、无需二次登录。

var zhsProxyAllowedHosts = map[string]bool{
	"studyh5.zhihuishu.com":           true,
	"onlineweb.zhihuishu.com":         true,
	"www.zhihuishu.com":               true,
	"base1.zhihuishu.com":             true,
	"base2.zhihuishu.com":             true,
	"lc.zhihuishu.com":                true,
	"assets.zhihuishu.com":            true,
	"captcha.253.com":                 true,
	"turing.captcha.gtimg.com":        true,
	"global.turing.captcha.gtimg.com": true,
	"ca.turing.captcha.qcloud.com":    true,
	"cloudcache.tencentcs.com":        true,
}

// proxyClient 长连接客户端，跟随重定向关闭（由代理自己控制）。
var proxyClient = &http.Client{
	Timeout:       40 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	Transport:     &http.Transport{MaxIdleConns: 40, MaxIdleConnsPerHost: 10, IdleConnTimeout: 60 * time.Second},
}

// antiFrameBust 注入到代理 HTML 的 <head> 最前面，阻止官方页面 JS 把顶层窗口跳出 iframe。
// 智慧树播放页会在风控/路由切换时执行 top.location.href=... 强制跳转，这里覆盖这些跳转目标，
// 用户始终留在项目页面的内嵌验证码窗口里。
const antiFrameBust = `<script>
(function(){
  function swallow(){ return undefined; }
  try{
    // 屏蔽常见的 frame-busting 赋值；只在本窗口不是顶层时生效（即确实被 iframe 内嵌）。
    if(window.top!==window.self){
      Object.defineProperty(window,'top',{get:function(){return window.self;},configurable:true});
      Object.defineProperty(window,'parent',{get:function(){return window.self;},configurable:true});
      try{ Object.defineProperty(window,'opener',{get:swallow,set:swallow,configurable:true}); }catch(e){}
    }
  }catch(e){}
  // 拦截 <a target=_top/_blank> 与 meta refresh 之外的顶层导航请求。
  document.addEventListener('click',function(e){
    var a=e.target&&e.target.closest?e.target.closest('a'):null;
    if(a){ var t=(a.getAttribute('target')||'').toLowerCase(); if(t==='_top'||t==='_parent'){ a.setAttribute('target','_self'); } }
  },true);
})();
</script>`

// ZhsProxy 代理器，account → cookie 快照，mu 保护 jars。
type ZhsProxy struct {
	server *Server
	mu     sync.Mutex
}

func NewZhsProxy(s *Server) *ZhsProxy { return &ZhsProxy{server: s} }

// loadCookieHeader 从账号 cookies.json 构造 Cookie 头。
func (p *ZhsProxy) loadCookieHeader(slug string) (string, []map[string]interface{}) {
	if !core.ValidSlug(slug) {
		return "", nil
	}
	dir := p.server.profiles.Profile(slug).StateDir()
	b, err := os.ReadFile(filepath.Join(dir, "cookies.json"))
	if err != nil {
		return "", nil
	}
	var arr []map[string]interface{}
	if jsonErr := jsonUnmarshalZhs(b, &arr); jsonErr != nil {
		return "", nil
	}
	parts := make([]string, 0, len(arr))
	for _, m := range arr {
		n := core.JStr(m, "name")
		if n != "" {
			parts = append(parts, n+"="+core.JStr(m, "value"))
		}
	}
	return strings.Join(parts, "; "), arr
}

// saveCookies 把代理过程中服务端新下发的 cookie 合并回账号 cookies.json。
func (p *ZhsProxy) saveCookies(slug string, arr []map[string]interface{}, setCookies []string) {
	if len(setCookies) == 0 || !core.ValidSlug(slug) {
		return
	}
	// 同一账号会有多个并发资源请求，各自携带 Set-Cookie 返回；
	// 串行化读改写并基于磁盘最新内容合并，避免后写覆盖前写造成登录态丢失。
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, latest := p.loadCookieHeader(slug); len(latest) > 0 {
		arr = latest
	}
	idx := map[string]int{}
	for i, m := range arr {
		idx[core.JStr(m, "name")] = i
	}
	for _, sc := range setCookies {
		first := strings.SplitN(sc, ";", 2)[0]
		kv := strings.SplitN(first, "=", 2)
		if len(kv) != 2 {
			continue
		}
		name := strings.TrimSpace(kv[0])
		if name == "" {
			continue
		}
		m := core.M("name", name, "value", kv[1], "domain", "zhihuishu.com", "path", "/")
		if i, ok := idx[name]; ok {
			arr[i] = m
		} else {
			arr = append(arr, m)
			idx[name] = len(arr) - 1
		}
	}
	b, err := jsonMarshalZhs(arr)
	if err != nil {
		return
	}
	dir := p.server.profiles.Profile(slug).StateDir()
	_ = os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, "cookies.json")
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b, 0644) == nil {
		if os.Rename(tmp, path) != nil {
			_ = os.Remove(tmp)
		}
	}
}

// decodeTarget 解析 query u=base64(完整URL)，仅允许白名单域名，防 SSRF。
func decodeTarget(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("缺少目标地址")
	}
	dec, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		dec, err = base64.URLEncoding.DecodeString(raw)
	}
	if err != nil {
		return "", fmt.Errorf("地址解码失败")
	}
	u := string(dec)
	pu, err := url.Parse(u)
	if err != nil || pu.Scheme != "https" || !zhsProxyAllowedHosts[pu.Host] {
		return "", fmt.Errorf("目标域名不在允许列表")
	}
	return u, nil
}

var reURLScheme = regexp.MustCompile(`(?i)(?:https?:)?//[a-zA-Z0-9.-]+`)
var reSrcDoc = regexp.MustCompile(`(?i)(src|href|action)\s*=\s*["']([^"']+)["']`)

// pathProxy 生成路径式代理 URL，account 放在 path 中（而非 query），
// 这样 <base href> 拼接相对资源（./static/...）时不会丢失账号参数。
// 形如 /proxy/zhs/p/xxx/studyh5.zhihuishu.com/videoStudy.html
func pathProxy(full, account string) string {
	pu, err := url.Parse(full)
	if err != nil {
		return full
	}
	return "/proxy/zhs/p/" + url.PathEscape(account) + "/" + pu.Host + pu.Path
}

// rewriteURLs 把 HTML/CSS/JS 里的绝对 URL（https://host/... 或 //host/...）改写成路径式代理。
func rewriteURLs(body, contentType, account string) string {
	if !strings.Contains(strings.ToLower(contentType), "html") &&
		!strings.Contains(strings.ToLower(contentType), "javascript") &&
		!strings.Contains(strings.ToLower(contentType), "css") {
		return body
	}
	// 匹配 https://host/path、http://host/path、//host/path
	re := regexp.MustCompile(`(?i)(?:https?:)?//[a-zA-Z0-9.-]+(?:/[^"')\s]*)?`)
	out := re.ReplaceAllStringFunc(body, func(m string) string {
		full := m
		if strings.HasPrefix(full, "//") {
			full = "https:" + full
		}
		pu, err := url.Parse(full)
		if err != nil || !zhsProxyAllowedHosts[pu.Host] {
			return m
		}
		return pathProxy(full, account)
	})
	return out
}

// HandleRaw 代理任意允许域名资源（供 iframe 子资源加载）。
func (p *ZhsProxy) HandleRaw(w http.ResponseWriter, r *http.Request) {
	target, err := decodeTarget(r.URL.Query().Get("u"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	slug := r.URL.Query().Get("account")
	ck, arr := p.loadCookieHeader(slug)
	req, err := http.NewRequest(r.Method, target, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// 透传关键头（含 Range，视频切片需要）
	for _, h := range []string{"Range", "Accept", "Accept-Language", "Content-Type", "Referer", "Origin", "User-Agent"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", core.UA)
	}
	if ck != "" {
		req.Header.Set("Cookie", ck)
	}
	resp, err := proxyClient.Do(req)
	if err != nil {
		http.Error(w, "代理请求失败："+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// 吸收 Set-Cookie 回写账号 jar，让滑块验证产生的新 cookie 被保存、复用登录态。
	p.saveCookies(slug, arr, resp.Header.Values("Set-Cookie"))

	ct := resp.Header.Get("Content-Type")
	for k, v := range resp.Header {
		switch strings.ToLower(k) {
		case "content-type", "content-length", "transfer-encoding", "content-encoding", "set-cookie",
			"x-frame-options", "content-security-policy", "content-security-policy-report-only", "location":
			continue
		default:
			w.Header().Set(k, v[0])
		}
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Del("X-Frame-Options")
	w.Header().Del("Content-Security-Policy")
	// 相对路径资源也要走代理：注入 <base> 指向代理根。
	// 303/302 重定向改为代理内的 200 跳转脚本，避免浏览器跳出 iframe。
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := resp.Header.Get("Location")
		if loc != "" {
			pu, err := url.Parse(loc)
			if err != nil {
				pu = nil
			}
			abs := loc
			if pu != nil && !pu.IsAbs() {
				base, _ := url.Parse(target)
				abs = base.ResolveReference(pu).String()
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, `<meta http-equiv=refresh content="0;url=/proxy/zhs/raw?u=`+base64.RawURLEncoding.EncodeToString([]byte(abs))+`&account=`+url.QueryEscape(slug)+`">`)
			return
		}
	}
	w.WriteHeader(resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}
	out := rewriteURLs(string(body), ct, slug)
	// 注入 <base href> 指向代理目录，让 ./static/... 等相对资源也经代理加载（带账号 cookie）。
	if strings.Contains(strings.ToLower(ct), "html") {
		pu, e := url.Parse(target)
		if e == nil {
			dirPath := pu.Path
			if i := strings.LastIndex(dirPath, "/"); i >= 0 {
				dirPath = dirPath[:i+1]
			} else {
				dirPath = "/"
			}
			dir := pu.Scheme + "://" + pu.Host + dirPath
			base := pathProxy(dir, slug)
			inject := `<base href="` + base + `">`
			if idx := strings.Index(strings.ToLower(out), "<head>"); idx >= 0 {
				out = out[:idx+6] + antiFrameBust + inject + out[idx+6:]
			}
		}
	}
	io.WriteString(w, out)
}

// HandlePath 路径式代理：/proxy/zhs/p/<host>/<path>?account=<slug>&<query>
// 这样 <base href> 和相对资源可正确解析。
func (p *ZhsProxy) HandlePath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/proxy/zhs/p/")
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 3 {
		http.Error(w, "代理路径格式错误", http.StatusBadRequest)
		return
	}
	slug, err := url.PathUnescape(parts[0])
	if err != nil {
		http.Error(w, "账号解码失败", http.StatusBadRequest)
		return
	}
	host := parts[1]
	path := ""
	if len(parts) == 3 {
		path = "/" + parts[2]
	}
	if !zhsProxyAllowedHosts[host] {
		http.Error(w, "域名不在允许列表: "+host, http.StatusForbidden)
		return
	}
	target := "https://" + host + path
	if enc := r.URL.RawQuery; enc != "" {
		target += "?" + enc
	}
	ck, arr := p.loadCookieHeader(slug)
	req, err := http.NewRequest(r.Method, target, r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	for _, h := range []string{"Range", "Accept", "Accept-Language", "Content-Type", "Referer", "Origin", "User-Agent"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", core.UA)
	}
	if ck != "" {
		req.Header.Set("Cookie", ck)
	}
	resp, err := proxyClient.Do(req)
	if err != nil {
		http.Error(w, "代理请求失败："+err.Error(), 502)
		return
	}
	defer resp.Body.Close()
	p.saveCookies(slug, arr, resp.Header.Values("Set-Cookie"))
	ct := resp.Header.Get("Content-Type")
	for k, v := range resp.Header {
		switch strings.ToLower(k) {
		case "content-type", "content-length", "transfer-encoding", "content-encoding", "set-cookie",
			"x-frame-options", "content-security-policy", "content-security-policy-report-only", "location":
			continue
		default:
			w.Header().Set(k, v[0])
		}
	}
	w.Header().Set("Content-Type", ct)
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := resp.Header.Get("Location")
		if loc != "" {
			pu, _ := url.Parse(loc)
			abs := loc
			if pu != nil && !pu.IsAbs() {
				base, _ := url.Parse(target)
				abs = base.ResolveReference(pu).String()
			}
			redirect := pathProxy(abs, slug)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, `<meta http-equiv=refresh content="0;url=`+redirect+`">`)
			return
		}
	}
	w.WriteHeader(resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}
	out := rewriteURLs(string(body), ct, slug)
	if strings.Contains(strings.ToLower(ct), "html") {
		base := "/proxy/zhs/p/" + url.PathEscape(slug) + "/" + host + "/"
		if idx := strings.Index(strings.ToLower(out), "<head>"); idx >= 0 {
			out = out[:idx+6] + antiFrameBust + `<base href="` + base + `">` + out[idx+6:]
		}
	}
	io.WriteString(w, out)
}

// HandlePage 代理播放页（带完整学习参数），供 iframe 直接加载。
// query: account, rac（recruitAndCourseId）
func (p *ZhsProxy) HandlePage(w http.ResponseWriter, r *http.Request) {
	account := r.URL.Query().Get("account")
	rac := r.URL.Query().Get("rac")
	if !core.ValidSlug(account) || strings.TrimSpace(rac) == "" {
		http.Error(w, "缺少 account 或 rac", http.StatusBadRequest)
		return
	}
	fromurl := "https://studyh5.zhihuishu.com/videoStudy.html#/studyVideo?recruitAndCourseId=" + url.QueryEscape(rac)
	// 先做 gologin，复用账号 cookie 在 study 域种 SESSION，避免 421。
	loginURL := "https://studyservice-api.zhihuishu.com/login/gologin?fromurl=" + url.QueryEscape(fromurl)
	ck, arr := p.loadCookieHeader(account)
	req, _ := http.NewRequest("GET", loginURL, nil)
	if ck != "" {
		req.Header.Set("Cookie", ck)
	}
	req.Header.Set("User-Agent", core.UA)
	if resp, err := proxyClient.Do(req); err == nil {
		p.saveCookies(account, arr, resp.Header.Values("Set-Cookie"))
		resp.Body.Close()
	}
	// 重定向到路径式代理播放页（<base> 与相对资源可正确解析）
	page := "/proxy/zhs/p/" + url.PathEscape(account) + "/studyh5.zhihuishu.com/videoStudy.html"
	http.Redirect(w, r, page+"#/studyVideo?recruitAndCourseId="+rac, http.StatusFound)
}

// json helpers 隔离在此便于单测替换。
func jsonUnmarshalZhs(b []byte, v interface{}) error { return json.Unmarshal(b, v) }
func jsonMarshalZhs(v interface{}) ([]byte, error)   { return json.Marshal(v) }
