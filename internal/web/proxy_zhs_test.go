package web

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestZhsProxyRewrite 验证播放页经代理后：
// 1) 绝对资源 URL 被改写为路径式代理
// 2) 注入了 <base href> 指向代理目录
// 3) 验证码组件容器 captchaYidun 保留
// 4) 账号出现在代理路径中（相对资源不丢账号）
func TestZhsProxyRewrite(t *testing.T) {
	if os.Getenv("ZHS_PROXY_LIVE") != "1" {
		t.Skip("设置 ZHS_PROXY_LIVE=1 启用真实智慧树播放页代理测试")
	}
	account := strings.TrimSpace(os.Getenv("ZHS_PROXY_ACCOUNT"))
	if account == "" {
		account = "test-account"
	}
	escapedAccount := url.PathEscape(account)
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	srv := NewServer(root)
	// 不调用 Wire：本测试只验证代理 HTTP 层，避免触碰真实任务队列/登录扫描。
	mux := http.NewServeMux()
	mux.HandleFunc("/proxy/zhs/raw", srv.zhsProxy.HandleRaw)
	mux.HandleFunc("/proxy/zhs/p/", srv.zhsProxy.HandlePath)
	mux.HandleFunc("/proxy/zhs/page", srv.zhsProxy.HandlePage)
	var h http.Handler = mux

	// 通过 page 入口触发 gologin + 302 到 path 式代理页
	req := httptest.NewRequest("GET", "/proxy/zhs/page?account="+url.QueryEscape(account)+"&rac=TEST123", nil)
	req.Host = "localhost:8090"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	loc := rec.Header().Get("Location")
	fmt.Printf("PAGE status=%d location=%q\n", rec.Code, loc)
	if rec.Code != 302 {
		t.Fatalf("期望 302，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(loc, "/proxy/zhs/p/") {
		t.Fatalf("重定向未指向路径式代理: %s", loc)
	}
	if !strings.Contains(loc, escapedAccount) {
		t.Fatalf("重定向路径缺少账号: %s", loc)
	}

	// 直接请求真实播放页经 path 代理
	req2 := httptest.NewRequest("GET", "/proxy/zhs/p/"+escapedAccount+"/studyh5.zhihuishu.com/videoStudy.html", nil)
	req2.Host = "localhost:8090"
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	body := rec2.Body.String()
	fmt.Printf("RAW status=%d bodylen=%d\n", rec2.Code, len(body))
	for _, kw := range []string{"captchaYidun", "/proxy/zhs/p/", "<base href", "Capt"} {
		fmt.Printf("  contains %q = %v\n", kw, strings.Contains(body, kw))
	}
	if rec2.Code != 200 {
		t.Fatalf("代理播放页期望 200，实际 %d", rec2.Code)
	}
	if !strings.Contains(body, "captchaYidun") {
		t.Fatal("代理后丢失验证码容器 captchaYidun")
	}
	if !strings.Contains(body, "/proxy/zhs/p/") {
		t.Fatal("绝对资源未被改写成代理路径")
	}
	if !strings.Contains(body, "<base href") {
		t.Fatal("未注入 <base href>")
	}
	if !strings.Contains(body, "window.top!==window.self") {
		t.Fatal("未注入反 frame-busting 脚本，官方 JS 会把页面跳出 iframe")
	}

	// 抓取一个 JS chunk，确认其可经代理下载（验证码组件依赖这些 chunk 激活）
	idx := strings.Index(body, "/proxy/zhs/p/")
	if idx >= 0 {
		end := idx
		for end < len(body) && body[end] != '"' && body[end] != '\'' {
			end++
		}
		jsPath := body[idx:end]
		req2 := httptest.NewRequest("GET", jsPath, nil)
		req2.Host = "localhost:8090"
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)
		fmt.Printf("JS chunk %s -> status=%d len=%d ctype=%s\n", jsPath, rec2.Code, rec2.Body.Len(), rec2.Header().Get("Content-Type"))
	}

	// 关键：验证码核心 JS 内的绝对域名必须被改写，否则滑块请求会绕过代理触发 CORS。
	capPath := "/proxy/zhs/p/" + escapedAccount + "/captcha.253.com/Captcha.js"
	req3 := httptest.NewRequest("GET", capPath, nil)
	req3.Host = "localhost:8090"
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	cb, _ := io.ReadAll(rec3.Body)
	cs := string(cb)
	fmt.Printf("Captcha.js via proxy: status=%d len=%d absoluteDomain=%v proxyPath=%v\n",
		rec3.Code, len(cb), strings.Contains(cs, `"https://turing.captcha.gtimg.com/1"`), strings.Contains(cs, "/proxy/zhs/p/"))
	if rec3.Code == 200 && strings.Contains(cs, `"https://turing.captcha.gtimg.com/1"`) {
		t.Fatal("Captcha.js 内绝对域名未被改写，验证码请求会绕过代理")
	}
}
