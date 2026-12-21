package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
)

// CaptchaBrowserMgr 验证码浏览器中枢：用 agent-browser 驱动真实 Chrome 会话，
// 打开知到刷课页并把弹出的验证码弹窗截图给项目 Web 页；
// 用户点选后把点击坐标回放到浏览器，直至验证通过。
// 不用 iframe 内嵌整页（会被官方 JS 跳走），项目页面只显示验证码弹窗本身。
type CaptchaBrowserMgr struct {
	server   *Server
	mu       sync.Mutex
	sessions map[string]*capBrowserSession
	seq      int

	// runStartFn 测试可注入替身（默认 nil 使用 runStart），避免单元测试依赖本机安装 agent-browser。
	runStartFn func(*capBrowserSession) error
}

type capBrowserSession struct {
	id      string
	account string
	rac     string
	ns      string
	name    string

	mu          sync.Mutex
	state       string // starting | captcha | passed | error | closed
	message     string
	stage       string // 当前阶段文案，供前端实时显示进度
	progress    int    // 启动进度 0-100，前端用进度条显示
	taskID      string // 验证通过后自动续跑生成的任务 ID
	autoResumed bool
	prompt      string
	shot        []byte
	shotW       int
	shotH       int
	rectX       float64
	rectY       float64
	rectW       float64
	rectH       float64
	updated     int64
}

func NewCaptchaBrowserMgr(s *Server) *CaptchaBrowserMgr {
	return &CaptchaBrowserMgr{server: s, sessions: map[string]*capBrowserSession{}}
}

func (s *capBrowserSession) snapshot() map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := map[string]interface{}{
		"id": s.id, "state": s.state, "message": s.message, "prompt": s.prompt,
		"updatedAt": s.updated, "stage": s.stage, "progress": s.progress,
		"taskId": s.taskID, "autoResumed": s.autoResumed,
	}
	if len(s.shot) > 0 && s.state == "captcha" {
		m["image"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(s.shot)
		m["imageW"] = s.shotW
		m["imageH"] = s.shotH
	}
	return m
}

// findAgentBrowserBin 定位 agent-browser 可执行文件（npm 全局安装的 win32 x64 二进制）。
func findAgentBrowserBin() string {
	if p := strings.TrimSpace(os.Getenv("COURSEHUB_AGENT_BROWSER")); p != "" {
		return p
	}
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		p := filepath.Join(appdata, "npm", "node_modules", "agent-browser", "bin", "agent-browser-win32-x64.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("agent-browser-win32-x64.exe"); err == nil {
		return p
	}
	if p, err := exec.LookPath("agent-browser"); err == nil {
		return p
	}
	return "agent-browser"
}

// abRunner 绑定一个 agent-browser 命名空间/会话，简化命令调用。
type abRunner struct{ ns, sess string }

func (r abRunner) run(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := append([]string{"--namespace", r.ns, "--session", r.sess}, args...)
	cmd := exec.CommandContext(ctx, findAgentBrowserBin(), full...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	res := strings.TrimSpace(out.String())
	if err != nil {
		head := ""
		if len(args) > 0 {
			head = args[0]
		}
		msg := res
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return res, fmt.Errorf("agent-browser %s 失败：%v：%s", head, err, msg)
	}
	return res, nil
}

// evalJSON 执行 JS，返回其 JSON 字符串结果并解析到 v。
func (r abRunner) evalJSON(js string, v interface{}) error {
	out, err := r.run(30*time.Second, "eval", js)
	if err != nil {
		return err
	}
	// stderr 警告可能混进输出：取最后一个非空行作为 JSON 结果。
	lines := strings.Split(strings.TrimSpace(out), "\n")
	cand := strings.TrimSpace(lines[len(lines)-1])
	var s string
	if json.Unmarshal([]byte(cand), &s) == nil {
		return json.Unmarshal([]byte(s), v)
	}
	return json.Unmarshal([]byte(cand), v)
}

type capDomState struct {
	Has       bool    `json:"has"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	W         float64 `json:"w"`
	H         float64 `json:"h"`
	Tip       string  `json:"tip"`
	ModalText string  `json:"modalText"`
}

const jsCapDomState = `(()=>{const m=document.querySelector('.yidun_modal__body');
if(!m) return JSON.stringify({has:false});
const r=m.getBoundingClientRect();
const tip=document.querySelector('.yidun_tips__text');
return JSON.stringify({has:r.width>0&&r.height>0,x:r.x,y:r.y,w:r.width,h:r.height,tip:tip?tip.innerText:'',modalText:(m.innerText||'').slice(0,300)})})()`

func readAccountCookieList(srv *Server, account string) ([]map[string]interface{}, error) {
	if !core.ValidSlug(account) {
		return nil, fmt.Errorf("非法账号名")
	}
	dir := srv.profiles.Profile(account).StateDir()
	raw, err := os.ReadFile(filepath.Join(dir, "cookies.json"))
	if err != nil {
		return nil, fmt.Errorf("读取账号 cookies.json 失败：%v", err)
	}
	var arr []map[string]interface{}
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, fmt.Errorf("解析账号 cookies.json 失败：%v", err)
	}
	return arr, nil
}

// Start 启动（或复用）某条待处理验证码的浏览器会话：注入账号 cookie → 打开知到刷课页 → 等验证码弹窗 → 截图。
func (m *CaptchaBrowserMgr) Start(itemID string) (map[string]interface{}, error) {
	item, ok := m.server.captchaStore.Get(itemID)
	if !ok {
		return nil, fmt.Errorf("验证码记录不存在")
	}
	if item.Platform != "zhs" || strings.TrimSpace(item.Rac) == "" {
		return nil, fmt.Errorf("仅支持智慧树/知到视频的验证码（缺 rac）")
	}
	if item.Resolved {
		return nil, fmt.Errorf("该验证码已处理")
	}

	m.mu.Lock()
	if sess, ok := m.sessions[itemID]; ok {
		sess.mu.Lock()
		st := sess.state
		sess.mu.Unlock()
		if st == "captcha" || st == "passed" || st == "starting" {
			m.mu.Unlock()
			return sess.snapshot(), nil
		}
	}
	m.seq++
	name := fmt.Sprintf("chcap%d", m.seq)
	sess := &capBrowserSession{
		id: itemID, account: item.Account, rac: item.Rac,
		ns: "chcap", name: name, state: "starting", stage: "正在启动浏览器…", progress: 5, updated: time.Now().UnixMilli(),
	}
	m.sessions[itemID] = sess
	m.mu.Unlock()

	// 异步启动：立即返回 starting，前端马上显示进度而不是一直卡在「加载中」；
	// 真实打开浏览器/注入 cookie/等弹窗在后台执行，前端通过 /state 轮询结果。
	go func() {
		run := m.runStart
		if m.runStartFn != nil {
			run = m.runStartFn
		}
		if err := run(sess); err != nil {
			sess.mu.Lock()
			sess.state = "error"
			sess.message = err.Error()
			sess.updated = time.Now().UnixMilli()
			sess.mu.Unlock()
		}
	}()
	return sess.snapshot(), nil
}

func (m *CaptchaBrowserMgr) runStart(sess *capBrowserSession) error {
	r := abRunner{ns: sess.ns, sess: sess.name}
	setStage := func(s string, p int) {
		sess.mu.Lock()
		sess.stage = s
		sess.progress = p
		sess.updated = time.Now().UnixMilli()
		sess.mu.Unlock()
	}
	// 先清掉同名旧会话（可能上次失败留下）。
	_, _ = r.run(10*time.Second, "close")

	setStage("正在读取登录态…", 15)
	cookies, err := readAccountCookieList(m.server, sess.account)
	if err != nil {
		return err
	}
	// 一次性批量导入全部 cookie（原来逐条 set 每条都启动一个 agent-browser 进程，几十条要几十秒）。
	// 先打开目标域让 cookie 有归属上下文，再用 --curl 头一次注入，最后打开刷课页。
	setStage("正在打开智慧树页面…", 25)
	if _, err := r.run(20*time.Second, "open", "https://studyvideoh5.zhihuishu.com/"); err != nil {
		return fmt.Errorf("打开智慧树域失败：%v", err)
	}
	setStage("正在一次性注入登录态…", 40)
	if err := m.injectCookies(r, cookies); err != nil {
		return err
	}
	setStage("正在载入课程页…", 55)
	url := "https://studyvideoh5.zhihuishu.com/stuStudy?recruitAndCourseId=" + urlQueryEscape(sess.rac)
	if _, err := r.run(30*time.Second, "open", url); err != nil {
		return fmt.Errorf("打开智慧树/知到刷课页失败：%v", err)
	}
	// 注入 cookie 后页面跳到了登录页说明登录态无效，需要重新扫码，明确报错而不是空等 30 秒。
	var pg0 struct {
		Href string `json:"href"`
	}
	if err := r.evalJSON(`(()=>JSON.stringify({href:location.href}))()`, &pg0); err == nil &&
		strings.Contains(pg0.Href, "login.zhihuishu.com") {
		return fmt.Errorf("该账号登录态已失效，请先在「平台登录」页重新扫码登录智慧树/知到")
	}
	// 首屏有时不弹验证码：多轮「轮询弹窗 → 没有就 reload 再等」，抓到弹窗即返回。
	for round := 0; round < 3; round++ {
		setStage(fmt.Sprintf("正在等待验证码弹窗（第 %d/3 次）…", round+1), 65+round*10)
		if round > 0 {
			_, _ = r.run(30*time.Second, "reload")
		}
		roundEnd := time.Now().Add(8 * time.Second)
		if round > 0 {
			roundEnd = time.Now().Add(10 * time.Second)
		}
		for time.Now().Before(roundEnd) {
			time.Sleep(700 * time.Millisecond)
			var st capDomState
			if err := r.evalJSON(jsCapDomState, &st); err == nil && st.Has {
				sess.mu.Lock()
				sess.prompt = st.Tip
				sess.stage = "已捕获验证码，正在截取…"
				sess.progress = 92
				sess.rectX, sess.rectY, sess.rectW, sess.rectH = st.X, st.Y, st.W, st.H
				sess.mu.Unlock()
				if err := m.captureShot(sess, r); err != nil {
					return err
				}
				sess.mu.Lock()
				sess.state = "captcha"
				sess.progress = 100
				sess.updated = time.Now().UnixMilli()
				sess.mu.Unlock()
				m.syncCookiesFromBrowser(sess, r)
				return nil
			}
		}
		// 每轮 reload 后也检查是否被踢回登录页，避免无意义空等。
		var pg1 struct {
			Href string `json:"href"`
		}
		if err := r.evalJSON(`(()=>JSON.stringify({href:location.href}))()`, &pg1); err == nil &&
			strings.Contains(pg1.Href, "login.zhihuishu.com") {
			return fmt.Errorf("该账号登录态已失效，请先在「平台登录」页重新扫码登录智慧树/知到")
		}
	}

	// 3 轮都没弹验证码：若页面正常加载（不是登录页），说明该账号当前可能无需验证（风控已解除），
	// 按“已通过”处理并同步 cookie，让用户可直接点「确认已过并继续任务」重试刷课。
	var pg struct {
		OK    bool   `json:"ok"`
		Title string `json:"title"`
		Href  string `json:"href"`
	}
	jsPage := `(()=>{const t=document.title||'';return JSON.stringify({ok:t.indexOf('课程学习')>=0||location.host.indexOf('studyvideoh5')>=0,title:t,href:location.href})})()`
	if err := r.evalJSON(jsPage, &pg); err == nil && pg.OK && !strings.Contains(pg.Href, "login") {
		m.syncCookiesFromBrowser(sess, r)
		sess.mu.Lock()
		sess.state = "passed"
		sess.progress = 100
		sess.message = "页面未弹出验证码，正在自动继续任务"
		sess.updated = time.Now().UnixMilli()
		sess.mu.Unlock()
		m.autoResume(sess)
		return nil
	}
	return fmt.Errorf("未等到验证码弹窗（页面可能未正常加载或需重新登录）")
}

// injectCookies 用 agent-browser 的 `cookies set --curl` 一次导入全部 Cookie。
// 输入是 Netscape/Cookie 头格式 "name=value; name2=value2"，域统一为智慧树主域。
func (m *CaptchaBrowserMgr) injectCookies(r abRunner, cookies []map[string]interface{}) error {
	if len(cookies) == 0 {
		return fmt.Errorf("账号没有可注入的 cookie")
	}
	pairs := make([]string, 0, len(cookies))
	for _, c := range cookies {
		name := core.JStr(c, "name")
		value := core.JStr(c, "value")
		// curl cookie 头用 "; " 分隔，值里含分号/换行会破坏解析；这类 Cookie 极少，跳过即可。
		if name == "" || strings.ContainsAny(value, ";\r\n") {
			continue
		}
		pairs = append(pairs, name+"="+value)
	}
	if len(pairs) == 0 {
		return fmt.Errorf("账号 cookie 为空")
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("chcap-cookies-%d.txt", time.Now().UnixNano()))
	if err := os.WriteFile(path, []byte(strings.Join(pairs, "; ")+"\n"), 0600); err != nil {
		return fmt.Errorf("写 cookie 临时文件失败：%v", err)
	}
	defer os.Remove(path)
	if _, err := r.run(30*time.Second, "cookies", "set", "--curl", path,
		"--domain", ".zhihuishu.com", "--path", "/"); err != nil {
		return fmt.Errorf("批量注入 cookie 失败：%v", err)
	}
	return nil
}

func (m *CaptchaBrowserMgr) captureShot(sess *capBrowserSession, r abRunner) error {
	path := filepath.Join(os.TempDir(), fmt.Sprintf("chcap_%s_%d.png", sess.name, time.Now().UnixNano()))
	if _, err := r.run(20*time.Second, "screenshot", ".yidun_modal__body", path); err != nil {
		return fmt.Errorf("截取验证码弹窗失败：%v", err)
	}
	b, err := os.ReadFile(path)
	_ = os.Remove(path)
	if err != nil {
		return fmt.Errorf("读取验证码截图失败：%v", err)
	}
	sess.mu.Lock()
	sess.shot = b
	// 用 PNG 实际像素尺寸做坐标基准（不依赖 devicePixelRatio）。
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		sess.shotW, sess.shotH = cfg.Width, cfg.Height
	} else if sess.rectW > 0 && sess.rectH > 0 {
		sess.shotW, sess.shotH = int(sess.rectW+0.5), int(sess.rectH+0.5)
	}
	sess.updated = time.Now().UnixMilli()
	sess.mu.Unlock()
	return nil
}

// Click 把用户在弹窗截图上的点击坐标（截图像素空间）换算成页面坐标并回放到浏览器。
// 返回点击后的最新会话状态。
func (m *CaptchaBrowserMgr) Click(itemID string, x, y float64) (map[string]interface{}, error) {
	m.mu.Lock()
	sess := m.sessions[itemID]
	m.mu.Unlock()
	if sess == nil {
		return nil, fmt.Errorf("没有进行中的验证码会话，请先点「启动验证码」")
	}
	sess.mu.Lock()
	if sess.state != "captcha" {
		st := sess.state
		sess.mu.Unlock()
		return nil, fmt.Errorf("当前状态不可点击：%s", st)
	}
	rectX, rectY, rectW, rectH := sess.rectX, sess.rectY, sess.rectW, sess.rectH
	imgW, imgH := sess.shotW, sess.shotH
	sess.mu.Unlock()
	if imgW <= 0 {
		imgW = int(rectW + 0.5)
	}
	if imgH <= 0 {
		imgH = int(rectH + 0.5)
	}
	if imgW <= 0 || imgH <= 0 {
		return nil, fmt.Errorf("验证码弹窗尺寸异常")
	}
	px := rectX + x*rectW/float64(imgW)
	py := rectY + y*rectH/float64(imgH)
	r := abRunner{ns: sess.ns, sess: sess.name}
	if _, err := r.run(15*time.Second, "mouse", "move", fmt.Sprintf("%.1f", px), fmt.Sprintf("%.1f", py)); err != nil {
		return nil, err
	}
	if _, err := r.run(15*time.Second, "mouse", "down"); err != nil {
		return nil, err
	}
	time.Sleep(80 * time.Millisecond)
	if _, err := r.run(15*time.Second, "mouse", "up"); err != nil {
		return nil, err
	}

	// 等验证码反应：通过则弹窗消失/显示成功；否则刷新新题。
	var st capDomState
	passed := false
	for i := 0; i < 8; i++ {
		time.Sleep(350 * time.Millisecond)
		if err := r.evalJSON(jsCapDomState, &st); err != nil {
			continue
		}
		if !st.Has || strings.Contains(st.ModalText, "成功") {
			passed = true
			break
		}
		// 如果题目变了（新图/新提示），也结束等待，直接更新截图。
		sess.mu.Lock()
		changed := st.Tip != "" && st.Tip != sess.prompt
		sess.mu.Unlock()
		if changed {
			break
		}
	}
	if passed || !st.Has {
		// 通过后浏览器可能拿到服务端新下发的 cookie：回写账号 cookies.json，
		// 否则 Go 端刷课仍用旧 cookie，会再次 -12（“还是会有验证码”）。
		m.syncCookiesFromBrowser(sess, r)
		sess.mu.Lock()
		sess.state = "passed"
		sess.progress = 100
		sess.message = "验证通过"
		sess.updated = time.Now().UnixMilli()
		sess.shot = nil
		sess.mu.Unlock()
		m.autoResume(sess)
		return sess.snapshot(), nil
	}
	sess.mu.Lock()
	sess.prompt = st.Tip
	sess.rectX, sess.rectY, sess.rectW, sess.rectH = st.X, st.Y, st.W, st.H
	sess.mu.Unlock()
	if err := m.captureShot(sess, r); err != nil {
		return sess.snapshot(), err
	}
	return sess.snapshot(), nil
}

// State 返回会话当前状态（未启动返回 nil）。
func (m *CaptchaBrowserMgr) State(itemID string) map[string]interface{} {
	m.mu.Lock()
	sess := m.sessions[itemID]
	m.mu.Unlock()
	if sess == nil {
		return nil
	}
	return sess.snapshot()
}

// syncCookiesFromBrowser 把浏览器会话里智慧树域名的 cookie 快照回写到账号 cookies.json。
// 验证码通过后服务端可能更新会话/风控 cookie，Go 端刷课需要读新的 cookie 才能不再 -12。
func (m *CaptchaBrowserMgr) syncCookiesFromBrowser(sess *capBrowserSession, r abRunner) {
	out, err := r.run(20*time.Second, "cookies", "get", "--json")
	if err != nil {
		return
	}
	i, j := strings.Index(out, "{"), strings.LastIndex(out, "}")
	if i < 0 || j <= i {
		return
	}
	var parsed struct {
		Success bool `json:"success"`
		Data    struct {
			Cookies []map[string]interface{} `json:"cookies"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(out[i:j+1]), &parsed) != nil || len(parsed.Data.Cookies) == 0 {
		return
	}
	arr := make([]map[string]interface{}, 0, len(parsed.Data.Cookies))
	for _, c := range parsed.Data.Cookies {
		name := core.JStr(c, "name")
		if name == "" || !strings.Contains(core.JStr(c, "domain"), "zhihuishu.com") {
			continue
		}
		arr = append(arr, map[string]interface{}{
			"name": name, "value": core.JStr(c, "value"),
			"domain": "zhihuishu.com", "path": "/",
		})
	}
	if len(arr) == 0 {
		return
	}
	b, err := json.Marshal(arr)
	if err != nil {
		return
	}
	dir := m.server.profiles.Profile(sess.account).StateDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "cookies.json"), b, 0644)
}

// autoResume 在本项目验证码浏览器内验证通过后，自动确认记录并续跑原任务。
// 只有验证码是在项目外（官方网页/APP/其他浏览器）完成时，才需要前端手动点确认。
func (m *CaptchaBrowserMgr) autoResume(sess *capBrowserSession) {
	tid, err := m.server.confirmCaptcha(sess.id)
	sess.mu.Lock()
	if err != nil {
		sess.message = "验证通过，但自动续跑失败：" + err.Error()
	} else {
		sess.taskID = tid
		sess.autoResumed = true
		sess.progress = 100
		sess.message = "验证通过，已自动继续任务 " + tid
	}
	sess.updated = time.Now().UnixMilli()
	sess.mu.Unlock()
	// 自动续跑成功后关闭验证码浏览器会话，释放资源；状态保留 passed 供前端显示结果。
	if err == nil {
		m.mu.Lock()
		_, exists := m.sessions[sess.id]
		m.mu.Unlock()
		if exists {
			go m.Close(sess.id)
		}
	}
}

// Close 关闭并清理某条验证码的浏览器会话。
func (m *CaptchaBrowserMgr) Close(itemID string) {
	m.mu.Lock()
	sess := m.sessions[itemID]
	if sess == nil {
		m.mu.Unlock()
		return
	}
	sess.mu.Lock()
	passed := sess.state == "passed"
	sess.mu.Unlock()
	if !passed {
		delete(m.sessions, itemID)
	}
	m.mu.Unlock()
	r := abRunner{ns: sess.ns, sess: sess.name}
	_, _ = r.run(10*time.Second, "close")
	sess.mu.Lock()
	if sess.state != "passed" {
		sess.state = "closed"
	}
	sess.shot = nil
	sess.updated = time.Now().UnixMilli()
	sess.mu.Unlock()
	// passed 状态短期保留，供前端轮询到“已自动续刷”的结果；60 秒后再清理会话映射。
	if passed {
		time.AfterFunc(60*time.Second, func() {
			m.mu.Lock()
			if m.sessions[itemID] == sess {
				delete(m.sessions, itemID)
			}
			m.mu.Unlock()
		})
	}
}

// urlQueryEscape 只转义必要字符（rac 本身是字母数字串，安全）。
func urlQueryEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
