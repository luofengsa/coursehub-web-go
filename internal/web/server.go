// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"coursehub/internal/core"
	"coursehub/internal/platform"
	"coursehub/internal/web/module"
)

// maxBody 请求体上限（multipart 等不涉及，这里只收 JSON）。
const maxBody = 1 << 20

// appVersion 当前应用版本；发布新版本时与 Git tag 保持一致。
const appVersion = "1.7.2"

// Server Web 服务。
type Server struct {
	root         string
	profiles     *core.Profiles
	queue        *core.TaskQueue
	config       *core.Config
	manual       *core.ManualBank
	aiBank       *core.AiBank       // AI 答题缓存（AI 答过的题落盘）
	mistakeStore *core.MistakeStore // 错题本
	logs         []map[string]interface{}
	mu           sync.RWMutex
	nextID       atomic.Uint64

	// 智慧树同账号刷课互斥令牌：runTask 层强制串行，覆盖新提交/重启续跑/计划任务所有入口。
	// 协议实测同账号并发(-j2)会持续 -10 并在 4 分钟内触发 -12 验证码。
	zhsBrushLocksMu sync.Mutex
	zhsBrushLocks   map[string]*sync.Mutex

	// verify 并发闸 + 短缓存：避免重复点击/外部触发造成对外请求风暴与平台风控。
	verifyMu   sync.Mutex
	verifyAt   time.Time
	verifyLast []map[string]interface{}

	// Java 版对齐模块：代理池 / 计划任务 / 全量日志 / 缓存 / 登录态扫描。
	webDataDir     string
	proxyPool      *module.ProxyPool
	scheduler      *module.Scheduler
	logStore       *module.LogStore
	cacheStore     *module.CacheStore
	captchaStore   *core.CaptchaStore // 待人工处理的验证码（确认后继续原任务）
	signQRCache    *core.SignQRCache  // 本地扫码结果缓存（二维码 enc/code，可供其他账号复用）
	signinQueue    *SigninQueue       // 持续扫码 / 多账号复用串行队列（只用项目本地缓存）
	loginScanner   *module.LoginScanner
	aiClient       *platform.AiAnswerClient // 全局 AI 客户端（设置页保存后热刷新）
	zhsProxy       *ZhsProxy                // 智慧树播放页/验证码反向代理（iframe 内嵌）
	captchaBrowser *CaptchaBrowserMgr       // 验证码浏览器中枢（只显示验证码弹窗，用户点选后回放）

	// 平台函数（由 main 注入，避免包循环依赖）
	CoursesFn           func(platform, account string, deep bool) ([]core.CourseRow, error)
	HomeworkFn          func(platform, account string) []core.HomeworkItem
	TaskPointHomeworkFn func(account string) []core.HomeworkItem // 学习通刷课章节任务点作业（课程界面）
	BrushFn             func(platform, account string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error
	DoHomeworkFn        func(account string, keys []string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error
	RedoFn              func(account string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error // 重做作业（先重置再答）
	VerifyFn            func() []map[string]interface{}
	LoginStartFn        func(platform, slug string) (id, qr string, err error)
	LoginPollFn         func(platform, id string) map[string]interface{}
	LoginPwdFn          func(platform, slug, user, pass string) (bool, string)
	SaveTokenFn         func(slug, token string) error
	// 学习通签到：活动扫描与二维码签到（Wire 注入平台实现）。
	SigninActivitiesFn func(account, courseID string) ([]platform.CxSigninActivity, []string, error)
	SigninQRFn         func(account string, req platform.CxSignRequest) (platform.CxSignResult, error)
	CxVerifyFn         func(account string) string // 单账号学习通登录态实时探测（VALID/EXPIRED/NONE）
}

func NewServer(root string) *Server {
	dataDir := filepath.Join(root, "web-data")
	s := &Server{
		root: root, profiles: core.NewProfiles(root),
		queue:  core.NewTaskQueueWithPersist(1, filepath.Join(dataDir, "tasks.json")),
		config: core.GlobalConfig(root), manual: core.NewManualBank(root), aiBank: core.NewAiBank(root),
		mistakeStore: core.NewMistakeStore(root),
		logs:         []map[string]interface{}{}, webDataDir: dataDir,
		zhsBrushLocks: map[string]*sync.Mutex{},
	}
	s.proxyPool = module.NewProxyPool(filepath.Join(dataDir, "proxies.json"))
	s.logStore = module.NewLogStore(filepath.Join(dataDir, "full-log.jsonl"))
	s.cacheStore = module.NewCacheStore(filepath.Join(root, "profiles"))
	s.captchaStore = core.NewCaptchaStore(root)
	s.signQRCache = core.NewSignQRCache(root)
	s.signinQueue = NewSigninQueue(s)
	s.zhsProxy = NewZhsProxy(s)
	s.captchaBrowser = NewCaptchaBrowserMgr(s)
	// 学习通同一账号允许多门课程任务并行调度；实际任务点请求仍由平台层单账号共享信号量限流。
	cxTaskLimit := s.config.GetInt("plats", "chaoxing_jobs", 8)
	if cxTaskLimit < 1 {
		cxTaskLimit = 1
	}
	if cxTaskLimit > 8 {
		cxTaskLimit = 8
	}
	s.queue.SetPlatformConcurrency("chaoxing", cxTaskLimit)
	// scheduler 的 dispatcher 在 Wire 里注入（依赖 runTask），s.logStore 先就绪。
	return s
}

func (s *Server) log(level, msg string) {
	s.mu.Lock()
	id := s.nextID.Add(1)
	s.logs = append(s.logs, core.M("id", id, "level", level, "message", msg, "time", time.Now().UnixMilli()))
	if len(s.logs) > 500 {
		s.logs = s.logs[len(s.logs)-500:]
	}
	s.mu.Unlock()
	fmt.Printf("[%s] %s\n", level, msg)
}

// ConfigStr / ConfigBool 暴露配置读取给 main（决定监听地址等启动参数）。
func (s *Server) ConfigStr(section, key, def string) string {
	if v := s.config.Get(section, key); v != "" {
		return v
	}
	return def
}
func (s *Server) ConfigBool(section, key string, def bool) bool {
	return s.config.GetBool(section, key, def)
}

// Handler 返回主 mux（API + 前端），外层包 CSRF 防护中间件。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", s.api)
	// 智慧树反向代理：iframe 加载官方播放页与滑块组件。
	if s.zhsProxy != nil {
		mux.HandleFunc("/proxy/zhs/raw", s.zhsProxy.HandleRaw)
		mux.HandleFunc("/proxy/zhs/p/", s.zhsProxy.HandlePath)
		mux.HandleFunc("/proxy/zhs/page", s.zhsProxy.HandlePage)
	}
	ServeFrontend(mux)
	return csrfGuard(mux, s.config.GetBool("server", "lan_mode", false))
}

// loopbackHost 只允许本机回环地址访问，防止 DNS rebinding。
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// csrfGuard 基于 Origin/Sec-Fetch-Site/Content-Type 的 CSRF 防护（无需 token）。
// 允许不带 Origin 的本地非浏览器客户端；Origin 存在时必须与 Host 完全一致。
// lanMode=true（内网开放）时放宽 Host/Origin 的 loopback 限制，允许局域网设备访问。
func csrfGuard(next http.Handler, lanMode bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// iframe 内加载智慧树代理页：导航/subresource 的 Sec-Fetch-Site 可能是 same-site，
		// 不适用 API 的 CSRF 规则；目标域名已在代理层做白名单，直接放行。
		if strings.HasPrefix(r.URL.Path, "/proxy/") {
			next.ServeHTTP(w, r)
			return
		}
		if !lanMode && !loopbackHost(r.Host) {
			http.Error(w, "Forbidden host", 403)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			// 仅接受 http 源；Origin 的 Host 必须与请求 Host 完全一致
			// （lanMode 下同样严格，防止同端口的外部页面发起跨站请求）。
			u, err := url.Parse(origin)
			if err != nil || u.Scheme != "http" ||
				(!lanMode && !loopbackHost(u.Host)) || !strings.EqualFold(u.Host, r.Host) {
				http.Error(w, "Forbidden origin", 403)
				return
			}
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
			// 与服务端一致：只接受同源或直接地址栏导航，不接受 same-site（同站跨源）。
			switch site {
			case "same-origin", "none":
			default:
				http.Error(w, "Forbidden fetch site", 403)
				return
			}
		}
		// 状态变更型 GET（验证登录态会写缓存）不能由 <img>/<script> 等子资源触发。
		if r.Method == http.MethodGet && r.URL.Path == "/api/accounts/verify" {
			if dest := r.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "document" && dest != "empty" {
				http.Error(w, "Forbidden fetch dest", 403)
				return
			}
		}
		if r.Method == "POST" && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/json") {
			http.Error(w, "Content-Type must be application/json", 415)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	path := r.URL.Path
	q := r.URL.Query()
	var out interface{}
	var status int

	if r.Method == "GET" {
		switch path {
		case "/api/health":
			out = core.M("ok", true, "service", "CourseHub Web", "version", appVersion)
		case "/api/update/check":
			out = s.checkUpdate()
		case "/api/changelog":
			out = core.M("ok", true, "current", appVersion, "items", changelogEntries)
		case "/api/config":
			items := []interface{}{}
			for _, f := range s.config.Fields() {
				items = append(items, f)
			}
			out = core.M("items", items)
		case "/api/homework/mistakes":
			out = core.M("ok", true, "mistakes", s.mistakeStore.All())
		case "/api/manual-answers":
			out = core.M("ok", true, "answers", s.manual.All(), "file", s.manual.Path)
		case "/api/ai-answers":
			out = core.M("ok", true, "answers", s.aiBank.All(), "file", s.aiBank.Path)
		case "/api/bank-cache":
			items := core.ScanBankCache(s.root, s.profiles)
			out = core.M("ok", true, "count", len(items), "items", items)
		case "/api/captchas":
			items := s.captchaStore.List()
			pending := 0
			for _, it := range items {
				if !it.Resolved {
					pending++
				}
			}
			out = core.M("ok", true, "count", len(items), "pending", pending, "items", items)
		case "/api/captcha/browser/state":
			sess := s.captchaBrowser.State(q.Get("id"))
			if sess == nil {
				out = core.M("ok", false, "message", "没有进行中的验证码浏览器会话")
			} else {
				out = core.M("ok", true, "session", sess)
			}
		case "/api/bank/export":
			bank := core.ExportBank(s.root, s.profiles)
			out = core.M("ok", true, "count", len(bank), "bank", bank)
		case "/api/status":
			acc := q.Get("account")
			st := s.profiles.LoginStatus()
			if acc != "" {
				st = s.profiles.ProfileLoginStatus(acc)
			}
			out = core.M("logged_in", core.M("zhs", st.Zhs, "icve", st.Icve, "chaoxing", st.Chaoxing),
				"account", acc)
		case "/api/accounts":
			accounts := s.accountList()
			if s.loginScanner != nil {
				accounts = s.loginScanner.Overlay(accounts)
			}
			out = core.M("items", accounts)
		case "/api/accounts/verify":
			// 显式点击验证必须绕开 30 秒缓存重新探测一次；结果同时写入
			// Server.verifyLast 与 LoginScanner 叠加缓存，确保验证返回与账号列表一致。
			items := s.verifyAccountsFresh()
			if s.loginScanner != nil {
				s.loginScanner.Update(items)
			}
			// 指定账号时只回该账号的结果，避免刷新某个账号却把别的账号状态一起改写。
			if acc := q.Get("account"); acc != "" {
				filtered := []map[string]interface{}{}
				for _, it := range items {
					if core.JStr(it, "slug") == acc {
						filtered = append(filtered, it)
					}
				}
				items = filtered
			}
			out = core.M("items", items)
		case "/api/courses":
			plat, acc, deep := q.Get("platform"), q.Get("account"), q.Get("deep") == "1"
			slug := s.resolveAccount(acc)
			if q.Get("cached") == "1" {
				// 只读缓存，不重新扫描；空 account 聚合所有档案缓存。
				var rows []map[string]interface{}
				if acc == "" {
					rows = s.allAccountsCache("courses_cache.json")
				} else {
					rows = s.cacheStore.Read(slug, "courses_cache.json")
				}
				outMaps := []map[string]interface{}{}
				for _, m := range rows {
					if plat == "" || plat == "all" || core.JStr(m, "platform") == plat {
						outMaps = append(outMaps, m)
					}
				}
				out = core.M("platform", plat, "count", len(outMaps), "courses", outMaps, "cached", true)
				break
			}
			plats := []string{"zhs", "icve", "chaoxing"}
			if plat != "" && plat != "all" {
				plats = []string{plat}
			}
			if acc == "" {
				// 全部账号：逐账号扫描 → 各自写缓存 → 聚合结果并打账号标签。
				courses := s.scanCoursesAllAccounts(plats, deep)
				out = core.M("platform", plat, "count", len(courses), "courses", courses, "cached", false)
				break
			}
			rows := s.scanCoursesForAccount(plats, acc, deep)
			courses := s.courseMaps(rows)
			if s.cacheStore != nil {
				s.cacheStore.Write(slug, "courses_cache.json", courses)
			}
			out = core.M("platform", plat, "count", len(courses), "courses", courses, "cached", false)
		case "/api/homework":
			plat, acc := q.Get("platform"), q.Get("account")
			undone := q.Get("only_undone") == "1"
			slug := s.resolveAccount(acc)
			if q.Get("cached") == "1" {
				var rows []map[string]interface{}
				if acc == "" {
					rows = s.allAccountsCache("homework_cache.json")
				} else {
					rows = s.cacheStore.Read(slug, "homework_cache.json")
				}
				outMaps := []map[string]interface{}{}
				for _, m := range rows {
					if plat != "" && plat != "all" && core.JStr(m, "platform") != plat {
						continue
					}
					// 学习通刷课任务点作业归课程界面；兼容旧版缓存里的 cx: 条目，作业页一律不显示。
					if inferredHomeworkCategory(core.JStr(m, "platform"), core.JStr(m, "key"), core.JStr(m, "category")) == "taskpoint" {
						continue
					}
					if undone && containsAny(core.JStr(m, "state"), "已完成", "已提交") {
						continue
					}
					m["category"] = inferredHomeworkCategory(core.JStr(m, "platform"), core.JStr(m, "key"), core.JStr(m, "category"))
					outMaps = append(outMaps, m)
				}
				out = core.M("count", len(outMaps), "items", outMaps, "cached", true)
				break
			}
			plats := []string{"zhs", "icve", "chaoxing"}
			if plat != "" && plat != "all" {
				plats = []string{plat}
			}
			if acc == "" {
				items := s.scanHomeworkAllAccounts(plats, undone)
				out = core.M("count", len(items), "items", items, "cached", false)
				break
			}
			outMaps := s.scanHomeworkForAccount(plats, acc, undone)
			if s.cacheStore != nil {
				s.cacheStore.Write(slug, "homework_cache.json", outMaps)
			}
			out = core.M("count", len(outMaps), "items", outMaps, "cached", false)
		case "/api/course/taskpoints":
			acc := q.Get("account")
			cached := q.Get("cached") == "1"
			items := []map[string]interface{}{}
			if acc == "" {
				for _, p := range s.profiles.List() {
					slug, name := p[0], p[1]
					var rows []map[string]interface{}
					if cached {
						rows = s.cacheStore.Read(slug, "taskpoints_cache.json")
						if !s.cacheStore.Has(slug, "taskpoints_cache.json") {
							rows = s.scanTaskPointsForAccount(slug)
							s.cacheStore.Write(slug, "taskpoints_cache.json", rows)
						}
					} else {
						rows = s.scanTaskPointsForAccount(slug)
						if s.cacheStore != nil {
							s.cacheStore.Write(slug, "taskpoints_cache.json", rows)
						}
					}
					for _, m := range rows {
						cp := make(map[string]interface{}, len(m)+2)
						for k, v := range m {
							cp[k] = v
						}
						cp["account"], cp["accountName"] = slug, name
						items = append(items, cp)
					}
				}
			} else {
				slug := s.resolveAccount(acc)
				if cached {
					items = s.cacheStore.Read(slug, "taskpoints_cache.json")
					if !s.cacheStore.Has(slug, "taskpoints_cache.json") {
						items = s.scanTaskPointsForAccount(slug)
						s.cacheStore.Write(slug, "taskpoints_cache.json", items)
					}
				} else {
					items = s.scanTaskPointsForAccount(slug)
					if s.cacheStore != nil {
						s.cacheStore.Write(slug, "taskpoints_cache.json", items)
					}
				}
			}
			if items == nil {
				items = []map[string]interface{}{}
			}
			out = core.M("ok", true, "count", len(items), "items", items, "cached", cached)
		case "/api/sign/activities":
			acc := s.resolveAccount(q.Get("account"))
			if s.SigninActivitiesFn == nil {
				out = core.M("ok", false, "message", "签到功能未接入")
				break
			}
			items, warnings, err := s.SigninActivitiesFn(acc, q.Get("courseId"))
			if err != nil {
				out = core.M("ok", false, "message", err.Error(), "account", acc)
			} else {
				out = core.M("ok", true, "account", acc, "items", items, "count", len(items), "warnings", warnings)
			}
		case "/api/sign/qr/cache":
			items := s.signQRCache.List(clampLimit(q.Get("limit"), 50))
			out = core.M("ok", true, "items", items, "count", len(items))
		case "/api/sign/queue/status":
			out = s.signinQueue.Status()
		case "/api/tasks":
			out = core.M("items", s.queue.List(q.Get("status")), "stats", s.queue.Stats(),
				"concurrency", s.queue.Concurrency(), "concurrency_scope", "per_account",
				"platform_concurrency", s.queue.PlatformConcurrency())
		case "/api/tasks/get":
			if taskMap := s.queue.Get(q.Get("id")); taskMap != nil {
				out = taskMap
			} else {
				out = core.M("error", "not found")
			}
		case "/api/tasks/logs":
			id := q.Get("id")
			task, logs, ok := s.queue.GetWithLogs(id)
			if !ok {
				out = core.M("ok", false, "error", "任务不存在或已删除")
			} else {
				out = core.M("ok", true, "id", id, "task", task, "logs", logs)
			}
		case "/api/logs":
			out = s.logsAfter(q.Get("after"))
		case "/api/login/poll":
			if s.LoginPollFn != nil {
				out = s.LoginPollFn(q.Get("platform"), q.Get("id"))
			}
			if out == nil {
				out = core.M("error", "not found")
			} else if m, ok := out.(map[string]interface{}); ok && core.JStr(m, "state") == "success" {
				// 扫码刚成功：立刻作废旧的三态缓存，前端下一次刷新即可看到 VALID。
				s.InvalidateVerify()
			}
		case "/api/proxies":
			out = core.M("items", s.proxyPool.List(), "stats", s.proxyPool.Stats())
		case "/api/schedules":
			out = core.M("items", s.scheduler.List())
		case "/api/logs/activity":
			out = core.M("items", s.logStore.Activity(q.Get("account"), q.Get("tag"), q.Get("platform"), clampLimit(q.Get("limit"), 500)))
		case "/api/logs/activity/tags":
			out = core.M("ok", true, "tags", s.logStore.Tags())
		case "/api/logs/full":
			items, e := s.logStore.Full(q.Get("account"), clampLimit(q.Get("limit"), 1000))
			if e != nil {
				out = core.M("error", e.Error())
			} else {
				out = core.M("ok", true, "items", items)
			}
		case "/api/login/nickname":
			slug := q.Get("slug")
			if slug == "" {
				slug = s.profiles.Current()
			}
			out = core.M("ok", true, "slug", slug,
				"nickname", s.loginScanner.Nickname(slug), // 学习通（兼容旧字段）
				"zhs_nickname", s.loginScanner.ZhsNickname(slug)) // 智慧树
		default:
			out = core.M("error", "not found", "path", path)
		}
	} else if r.Method == "POST" {
		// 多读一字节以识别超限，避免静默截断导致 JSON 解析歧义。
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil {
			http.Error(w, "读取请求失败", 400)
			return
		}
		if len(body) > maxBody {
			http.Error(w, "请求体过大", 413)
			return
		}
		parsed, err := core.ParseErr(string(body))
		if err != nil {
			http.Error(w, "请求体不是合法 JSON", 400)
			return
		}
		d := core.JObj(parsed)
		switch path {
		case "/api/ai/models":
			out, status = s.aiModels(d)
		case "/api/bank/edit":
			err := core.BankEdit(s.root, core.JStr(d, "source"), core.JStr(d, "oldKey"), core.JStr(d, "newKey"), core.JStr(d, "answer"))
			if err != nil {
				out = core.M("ok", false, "message", err.Error())
				status = http.StatusBadRequest
			} else {
				out = core.M("ok", true)
			}
		case "/api/ai-bank/edit":
			s.aiBank.Edit(core.JStr(d, "oldKey"), core.JStr(d, "newKey"), core.JStr(d, "answer"))
			out = core.M("ok", true)
		case "/api/ai-bank/delete":
			s.aiBank.Delete(core.JStr(d, "key"))
			out = core.M("ok", true)
		case "/api/bank/delete":
			err := core.BankDelete(s.root, core.JStr(d, "source"), core.JStr(d, "key"))
			if err != nil {
				out = core.M("ok", false, "message", err.Error())
				status = http.StatusBadRequest
			} else {
				out = core.M("ok", true)
			}
		case "/api/bank/import":
			// JSON body: {target:"shared|slug", bank:{"题型|题干":"答案"}}
			target := core.JStr(d, "target")
			bankIn := map[string]string{}
			for k, v := range core.JObj(d["bank"]) {
				bankIn[k] = str(v)
			}
			n, err := core.ImportBank(s.root, target, bankIn)
			if err != nil {
				out = core.M("ok", false, "message", err.Error())
				status = http.StatusBadRequest
			} else {
				s.log("info", fmt.Sprintf("导入题库 %d 条到 %s", n, target))
				out = core.M("ok", true, "count", n, "target", target)
			}
		case "/api/config/save":
			items := core.JArr(d["items"])
			if len(items) == 0 {
				items = []interface{}{d}
			}
			n, err := s.config.SaveFields(items)
			if err == nil {
				s.applyRuntimeConfig()
			}
			out = core.M("ok", err == nil, "count", n)
			if err != nil {
				status = http.StatusBadRequest
			}
		case "/api/manual-answers/save":
			title, answer := core.JStr(d, "title"), core.JStr(d, "answer")
			if title == "" {
				out = core.M("ok", false, "message", "题干不能为空")
				status = http.StatusBadRequest
			} else {
				s.manual.Put(title, answer)
				out = core.M("ok", true, "answers", s.manual.All())
			}
		case "/api/accounts/create":
			slug, err := s.profiles.Create(core.JStr(d, "name"))
			if err != nil {
				// 具体 OS / 路径细节仅写日志，客户端只收到可读提示。
				s.log("warn", "创建档案失败："+err.Error())
				out = core.M("error", "无法创建档案，请检查名称或重试")
				status = http.StatusBadRequest
			} else {
				out = core.M("ok", true, "slug", slug)
			}
		case "/api/accounts/switch":
			ok := s.profiles.Switch(core.JStr(d, "slug")) == nil
			if ok {
				s.InvalidateVerify()
			}
			out = core.M("ok", ok)
		case "/api/accounts/rename":
			slug, name := core.JStr(d, "slug"), core.JStr(d, "name")
			if err := s.profiles.SetDisplayName(slug, name); err != nil {
				out = core.M("ok", false, "error", err.Error())
				status = http.StatusBadRequest
			} else {
				s.log("info", fmt.Sprintf("账号 %s 重命名为 %s", slug, name))
				out = core.M("ok", true, "slug", slug, "name", name)
			}
		case "/api/accounts/delete":
			ok := s.profiles.Delete(core.JStr(d, "slug"))
			if ok {
				s.InvalidateVerify()
			}
			out = core.M("ok", ok)
		case "/api/tasks/submit":
			tid, err := s.submitTask(core.JStr(d, "name"), d)
			if err != nil {
				out = core.M("error", err.Error())
				status = http.StatusBadRequest
			} else {
				out = core.M("ok", true, "task_id", tid)
			}
		case "/api/sign/qr/parse":
			req := platform.CxSignRequest{Raw: core.JStr(d, "content"), ActiveID: core.JStr(d, "activeId"),
				Enc: core.JStr(d, "enc"), Code: core.JStr(d, "code"), CourseID: core.JStr(d, "courseId")}
			parsed, err := platform.ResolveCxQRContent(req)
			if err != nil {
				out = core.M("ok", false, "message", err.Error())
			} else {
				source := core.JStrDef(d, "source", "parse")
				saved, _ := s.signQRCache.Put(core.CachedSignQR{
					ActiveID: parsed.ActiveID, Enc: parsed.Enc, Code: parsed.Code, CourseID: parsed.CourseID,
					Raw: parsed.Raw, Canonical: parsed.Canonical, Source: source,
				})
				out = core.M("ok", true, "content", parsed.Raw, "canonical", parsed.Canonical,
					"source", parsed.Source, "activeId", parsed.ActiveID, "enc", parsed.Enc,
					"code", parsed.Code, "courseId", parsed.CourseID, "cacheId", saved.ID)
			}
		case "/api/sign/qr/cache/delete":
			out = core.M("ok", s.signQRCache.Delete(core.JStr(d, "id")))
		case "/api/sign/qr/cache/clear":
			n := s.signQRCache.Clear()
			s.log("info", fmt.Sprintf("已清空本地扫码缓存 %d 条", n))
			out = core.M("ok", true, "count", n)
		case "/api/sign/qr/offer":
			source := core.JStrDef(d, "source", "camera")
			cacheID := core.JStr(d, "cacheId")
			var item core.CachedSignQR
			if cacheID != "" {
				it, ok := s.signQRCache.Get(cacheID)
				if !ok {
					out = core.M("ok", false, "message", "本地二维码缓存不存在或已删除")
					break
				}
				item = it
				if source == "camera" {
					source = "cache"
				}
			} else {
				req := platform.CxSignRequest{Raw: core.JStr(d, "content"), ActiveID: core.JStr(d, "activeId"),
					Enc: core.JStr(d, "enc"), Code: core.JStr(d, "code"), CourseID: core.JStr(d, "courseId")}
				parsed, err := platform.ResolveCxQRContent(req)
				if err != nil {
					out = core.M("ok", false, "message", err.Error())
					break
				}
				if parsed.Enc == "" && parsed.Code == "" {
					out = core.M("ok", false, "message", "二维码缺少 enc/code，无法用于签到")
					break
				}
				item, err = s.signQRCache.Put(core.CachedSignQR{
					ActiveID: parsed.ActiveID, Enc: parsed.Enc, Code: parsed.Code, CourseID: parsed.CourseID,
					Raw: parsed.Raw, Canonical: parsed.Canonical, Source: source,
				})
				if err != nil {
					out = core.M("ok", false, "message", "保存本地缓存失败："+err.Error())
					break
				}
			}
			accounts := []string{}
			for _, raw := range core.JArr(d["accounts"]) {
				if v := strings.TrimSpace(str(raw)); v != "" {
					accounts = append(accounts, v)
				}
			}
			validAccounts, invalidAccounts := s.filterValidChaoxingAccounts(accounts)
			if len(validAccounts) == 0 {
				out = core.M("ok", false, "message", "所选账号没有有效的学习通登录态，请先在平台登录页重新登录", "invalidAccounts", invalidAccounts)
				break
			}
			queued := s.signinQueue.RegisterQR(item, validAccounts, source)
			if queued == 0 {
				out = core.M("ok", false, "message", "请先勾选至少一个用于自动签到的账号")
				break
			}
			out = core.M("ok", true, "cacheId", item.ID, "activeId", item.ActiveID, "enc", item.Enc,
				"code", item.Code, "queued", queued, "accounts", validAccounts, "invalidAccounts", invalidAccounts,
				"message", "二维码已写入本地缓存并开始排队")
		case "/api/sign/qr":
			acc := s.resolveAccount(core.JStr(d, "account"))
			if s.SigninQRFn == nil {
				out = core.M("ok", false, "message", "签到功能未接入", "account", acc)
				break
			}
			req := platform.CxSignRequest{Raw: core.JStr(d, "content"), ActiveID: core.JStr(d, "activeId"),
				Enc: core.JStr(d, "enc"), Code: core.JStr(d, "code"), CourseID: core.JStr(d, "courseId")}
			cacheID := core.JStr(d, "cacheId")
			if cacheID != "" {
				it, ok := s.signQRCache.Get(cacheID)
				if !ok {
					out = core.M("ok", false, "signed", false, "account", acc, "message", "本地二维码缓存不存在或已删除")
					break
				}
				if req.Raw == "" {
					req.Raw = it.Raw
				}
				if req.ActiveID == "" {
					req.ActiveID = it.ActiveID
				}
				if req.Enc == "" {
					req.Enc = it.Enc
				}
				if req.Code == "" {
					req.Code = it.Code
				}
				if req.CourseID == "" {
					req.CourseID = it.CourseID
				}
				s.signQRCache.MarkUsed(cacheID)
			}
			source := core.JStrDef(d, "source", "submit")
			// 先按二维码内容落本地缓存，即使当前账号已签/平台拒绝，其他账号仍可复用同一扫码内容。
			if parsed, perr := platform.ResolveCxQRContent(req); perr == nil {
				if saved, e := s.signQRCache.Put(core.CachedSignQR{
					ActiveID: parsed.ActiveID, Enc: parsed.Enc, Code: parsed.Code, CourseID: parsed.CourseID,
					Raw: parsed.Raw, Canonical: parsed.Canonical, Source: source,
				}); e == nil {
					cacheID = saved.ID
				}
			}
			res, err := s.SigninQRFn(acc, req)
			if err != nil {
				s.log("warn", "学习通二维码签到失败："+err.Error())
				out = core.M("ok", false, "signed", false, "account", acc, "message", err.Error(), "cacheId", cacheID)
			} else {
				if res.OK {
					s.log("info", "学习通二维码签到成功："+acc+" 活动 "+res.ActivityID)
				} else {
					s.log("warn", "学习通二维码签到未成功："+res.Message)
				}
				if parsed, perr := platform.ResolveCxQRContent(req); perr == nil && res.ActivityID != "" {
					if saved, e := s.signQRCache.Put(core.CachedSignQR{
						ActiveID: res.ActivityID, Enc: parsed.Enc, Code: parsed.Code, CourseID: res.CourseID,
						Raw: parsed.Raw, Canonical: parsed.Canonical, Source: source,
					}); e == nil {
						cacheID = saved.ID
					}
				}
				if res.Expired && cacheID != "" {
					s.signQRCache.Delete(cacheID)
					cacheID = ""
				}
				outMap := core.M("ok", res.OK, "signed", res.Signed, "alreadySigned", res.AlreadySigned,
					"expired", res.Expired, "cacheId", cacheID,
					"account", acc, "activityId", res.ActivityID, "courseId", res.CourseID, "classId", res.ClassID,
					"courseName", res.CourseName, "activityName", res.ActivityName, "typeName", res.TypeName,
					"name", res.Name, "message", res.Message, "submittedAt", res.SubmittedAt)
				if len(res.Warnings) > 0 {
					outMap["warnings"] = res.Warnings
				}
				out = outMap
			}
		case "/api/captcha/confirm":
			// 手动确认入口：用于在项目外（官方网页/APP/其他浏览器）完成验证码后的续跑；
			// 本项目内嵌验证码浏览器通过后会自动调用 confirmCaptcha，无需用户再点。
			id := core.JStr(d, "id")
			tid, err := s.confirmCaptcha(id)
			if err != nil {
				out = core.M("ok", false, "message", err.Error())
			} else {
				s.captchaBrowser.Close(id)
				out = core.M("ok", true, "task_id", tid)
			}
		case "/api/captcha/clear-resolved":
			n := s.captchaStore.ClearResolved()
			out = core.M("ok", true, "count", n)
		case "/api/captcha/browser/start":
			// 启动验证码浏览器会话：注入账号 cookie → 打开知到刷课页 → 等验证码弹窗 → 回传弹窗截图。
			id := core.JStr(d, "id")
			sess, err := s.captchaBrowser.Start(id)
			if err != nil {
				out = core.M("ok", false, "message", err.Error(), "session", sess)
			} else {
				out = core.M("ok", true, "session", sess)
			}
		case "/api/captcha/browser/click":
			// 用户在弹窗截图上点选字母：把截图坐标换算成页面坐标并回放到浏览器。
			id := core.JStr(d, "id")
			x, y := core.JFloat(d, "x", -1), core.JFloat(d, "y", -1)
			if x < 0 || y < 0 {
				out = core.M("ok", false, "message", "点击坐标无效")
				break
			}
			sess, err := s.captchaBrowser.Click(id, x, y)
			if err != nil {
				out = core.M("ok", false, "message", err.Error(), "session", sess)
			} else {
				out = core.M("ok", true, "session", sess)
			}
		case "/api/captcha/browser/close":
			s.captchaBrowser.Close(core.JStr(d, "id"))
			out = core.M("ok", true)
		case "/api/tasks/cancel":
			out = core.M("ok", s.queue.Cancel(core.JStr(d, "id")))
		case "/api/tasks/clear":
			n := s.queue.ClearFinished()
			out = core.M("ok", true, "count", n)
		case "/api/tasks/delete":
			id := core.JStr(d, "id")
			ok, msg := s.queue.Delete(id)
			m := core.M("ok", ok, "id", id)
			if !ok {
				m["error"], m["message"] = msg, msg
			}
			out = m
		case "/api/logs/clear":
			// scope=activity 只清任务动态；scope=logs 或空 只清运行日志。
			// 两者分开，避免清一个连带丢另一个的数据。
			scope := core.JStr(d, "scope")
			if scope == "activity" {
				s.logStore.ClearAll()
			} else {
				s.mu.Lock()
				s.logs = []map[string]interface{}{}
				s.mu.Unlock()
			}
			out = core.M("ok", true)
		case "/api/login/password":
			if s.LoginPwdFn != nil {
				ok, msg := s.LoginPwdFn(core.JStrDef(d, "platform", "chaoxing"),
					core.JStr(d, "slug"), core.JStr(d, "username"), core.JStr(d, "password"))
				if ok {
					s.InvalidateVerify()
				}
				out = core.M("ok", ok, "message", msg)
			} else {
				out = core.M("ok", false, "message", "未实现")
			}
		case "/api/login/icve/token":
			if s.SaveTokenFn != nil {
				ok := s.SaveTokenFn(core.JStr(d, "slug"), core.JStr(d, "token")) == nil
				if ok {
					s.InvalidateVerify()
				}
				out = core.M("ok", ok)
			} else {
				out = core.M("ok", false)
			}
		case "/api/qrlogin/start":
			plat, slug := core.JStrDef(d, "platform", "zhs"), core.JStr(d, "slug")
			if slug == "" {
				slug = s.profiles.Current()
			}
			if !core.ValidSlug(slug) {
				out = core.M("error", "还没有账号，请先在「平台登录」页新建账号")
				status = http.StatusBadRequest
				break
			}
			if s.LoginStartFn != nil {
				id, qr, err := s.LoginStartFn(plat, slug)
				if err != nil {
					s.log("warn", "二维码登录启动失败："+err.Error())
					out = core.M("error", "启动登录失败，请稍后重试")
					status = http.StatusBadGateway
				} else {
					out = core.M("id", id, "slug", slug, "qr", qr, "platform", plat)
				}
			} else {
				out = core.M("error", "未实现")
			}
		case "/api/proxies/add":
			out = core.M("ok", s.proxyPool.Add(core.JStr(d, "address")))
		case "/api/proxies/remove":
			out = core.M("ok", s.proxyPool.Remove(core.JStr(d, "address")))
		case "/api/proxies/import":
			out = core.M("ok", true, "added", s.proxyPool.ImportBatch(core.JStr(d, "text")))
		case "/api/proxies/check":
			out = core.M("items", s.proxyPool.CheckAll(core.JNum(d, "timeout_ms", 2000)))
		case "/api/proxies/strategy":
			s.proxyPool.SetStrategy(core.JStr(d, "strategy"))
			out = core.M("ok", true, "strategy", s.proxyPool.Strategy())
		case "/api/schedules/create":
			out = s.scheduler.Create(core.JStr(d, "name"), core.JStr(d, "type"), core.JStr(d, "expr"),
				core.JStr(d, "action"), core.JObj(d["payload"]))
		case "/api/schedules/remove":
			out = core.M("ok", s.scheduler.Remove(core.JStr(d, "id")))
		case "/api/schedules/toggle":
			on := false
			if v, ok := d["enabled"].(bool); ok {
				on = v
			}
			out = core.M("ok", s.scheduler.Toggle(core.JStr(d, "id"), on))
		case "/api/qrlogin/import":
			out = s.importCookies(d)
			if m, ok := out.(map[string]interface{}); ok && m["ok"] == true {
				s.InvalidateVerify()
			}
		case "/api/qrlogin/clear":
			out = s.clearLogin(d)
			if m, ok := out.(map[string]interface{}); ok && m["ok"] == true {
				s.InvalidateVerify()
			}
		default:
			out = core.M("error", "not found", "path", path)
		}
	} else {
		http.Error(w, "Method not allowed", 405)
		return
	}

	// status == 0 表示处理器未显式指定：带 "error" 的响应仍按未知路由/资源兜底 404，
	// health 正常 200；显式指定的 400/502 等状态原样保留。
	if status == 0 {
		if m, ok := out.(map[string]interface{}); ok {
			if _, bad := m["error"]; bad && !pathIsHealth(path) {
				status = http.StatusNotFound
			}
		}
	}
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(out)
}

// applyRuntimeConfig 设置保存后的运行时热更新：不改写正在执行的任务，也不需要重启。
func (s *Server) applyRuntimeConfig() {
	jobs := s.config.GetInt("plats", "chaoxing_jobs", 8)
	if jobs < 1 {
		jobs = 1
	}
	if jobs > 8 {
		jobs = 8
	}
	s.queue.SetPlatformConcurrency("chaoxing", jobs)
	if s.aiClient != nil {
		// 单次 AI 请求可能较长：异步等待该请求释放读锁后切换，避免拖住设置保存响应；
		// 切换完成后所有运行中任务的下一次 AI 调用立即使用新配置。
		go s.aiClient.RefreshFromConfig()
	}
	s.log("info", "设置已热更新：运行中任务立即采用新线程/倍速/限速/AI配置")
}

// logsAfter 只返回 id 大于 after 的日志，并以 next 返回本批最大 id（游标）。
func (s *Server) logsAfter(after string) map[string]interface{} {
	var cursor uint64
	if after != "" {
		cursor, _ = strconv.ParseUint(after, 10, 64)
	}
	next := cursor
	s.mu.RLock()
	out := []map[string]interface{}{}
	for _, l := range s.logs {
		id := logID(l)
		if id > cursor {
			cp := make(map[string]interface{}, len(l))
			for k, v := range l {
				cp[k] = v
			}
			out = append(out, cp)
		}
		if id > next {
			next = id
		}
	}
	s.mu.RUnlock()
	return core.M("logs", out, "next", next)
}

func logID(l map[string]interface{}) uint64 {
	switch v := l["id"].(type) {
	case uint64:
		return v
	case float64:
		if v > 0 {
			return uint64(v)
		}
	}
	return 0
}

// verifyAccounts 带并发闸 + 30 秒缓存的登录态验证。
// 验证会对外发 N×3 个请求，重复点击或被外部 GET 触发会风暴并触发平台风控。
func (s *Server) verifyAccounts() []map[string]interface{} {
	s.verifyMu.Lock()
	defer s.verifyMu.Unlock()
	// 串行化 + 30 秒缓存：并发请求排队后在锁内命中缓存，不会叠加对外请求。
	if time.Since(s.verifyAt) < 30*time.Second && s.verifyLast != nil {
		return s.verifyLast
	}
	return s.collectVerifyLocked()
}

// verifyAccountsFresh 强制重新探测一次（显式验证按钮使用），忽略 30 秒缓存。
func (s *Server) verifyAccountsFresh() []map[string]interface{} {
	s.verifyMu.Lock()
	defer s.verifyMu.Unlock()
	return s.collectVerifyLocked()
}

func (s *Server) collectVerifyLocked() []map[string]interface{} {
	items := []map[string]interface{}{}
	if s.VerifyFn != nil {
		items = s.VerifyFn()
	}
	s.verifyLast = items
	s.verifyAt = time.Now()
	return items
}

// filterValidChaoxingAccounts 只保留学习通登录态 VALID 的账号。
// 扫码自动签到前逐个实时探测所选账号，避免过期登录态拖到预签/提交阶段才失败。
func (s *Server) filterValidChaoxingAccounts(accounts []string) (valid, invalid []string) {
	accs := normalizeQueueAccounts(accounts)
	if len(accs) == 0 {
		accs = normalizeQueueAccounts(s.signinQueue.defaultAccounts())
	}
	if len(accs) == 0 {
		return nil, nil
	}
	ok := make([]bool, len(accs))
	if s.CxVerifyFn != nil {
		var wg sync.WaitGroup
		for i, acc := range accs {
			wg.Add(1)
			go func(i int, slug string) {
				defer wg.Done()
				ok[i] = s.CxVerifyFn(slug) == "VALID"
			}(i, acc)
		}
		wg.Wait()
	} else if s.VerifyFn != nil {
		status := map[string]string{}
		for _, it := range s.verifyAccounts() {
			status[core.JStr(it, "slug")] = core.JStr(it, "chaoxing")
		}
		for i, acc := range accs {
			ok[i] = status[acc] == "VALID"
		}
	} else {
		// 单元测试/未注入探测函数：保留显式勾选的账号，由提交阶段返回平台真实回执。
		for i := range accs {
			ok[i] = true
		}
	}
	for i, acc := range accs {
		if ok[i] {
			valid = append(valid, acc)
		} else {
			invalid = append(invalid, acc)
		}
	}
	return valid, invalid
}

// InvalidateVerify 登录态发生变化（扫码/密码/token/导入/删除/切换）后主动作废旧缓存，
// 让下一次 /api/accounts、/api/accounts/verify 立即重新探测，不再展示登录前的陈旧状态。
func (s *Server) InvalidateVerify() {
	s.verifyMu.Lock()
	s.verifyLast = nil
	s.verifyAt = time.Time{}
	s.verifyMu.Unlock()
	if s.loginScanner != nil {
		s.loginScanner.Invalidate()
	}
}

// updateRepo 更新检查的 GitHub 仓库（构建时可用 -ldflags "-X coursehub/internal/web.updateRepo=..." 覆盖）。
var updateRepo = "luofengsa/coursehub-web-go"

func (s *Server) checkUpdate() map[string]interface{} {
	const cur = appVersion
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return core.M("ok", false, "message", err.Error(), "current", cur)
	}
	req.Header.Set("User-Agent", "CourseHub-UpdateCheck")
	resp, err := client.Do(req)
	if err != nil {
		return core.M("ok", false, "message", "无法连接更新服务器，请检查网络后重试", "current", cur)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return core.M("ok", false, "message", "当前未配置发布源或暂无公开版本", "current", cur)
	}
	if resp.StatusCode != 200 {
		return core.M("ok", false, "message", fmt.Sprintf("更新服务返回 HTTP %d", resp.StatusCode), "current", cur)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 限制 1MB，避免异常响应打爆内存
	o := core.JObj(core.Parse(string(raw)))
	tag := strings.TrimPrefix(core.JStr(o, "tag_name"), "v")
	return core.M("ok", true, "current", cur, "latest", tag,
		"hasUpdate", tag != "" && tag != cur, "name", core.JStr(o, "name"), "url", core.JStr(o, "html_url"))
}

func pathIsHealth(p string) bool { return p == "/api/health" }

// validateHomeworkSelection 校验作业选择：支持智慧树（zhs:）、学习通课程作业（cxhw:）。
// 学习通章节检测（cx:）也在本地作业队列作答（由 AnswerChapterWork 处理）。
func validateHomeworkSelection(d map[string]interface{}) error {
	keys := core.JArr(d["keys"])
	if len(keys) == 0 {
		return fmt.Errorf("请先选择作业")
	}
	platform := core.JStr(d, "platform")
	if platform != "" && platform != "zhs" && platform != "chaoxing" {
		return fmt.Errorf("不支持的平台：%q", platform)
	}
	for _, item := range keys {
		key, _ := item.(string)
		// 显式指定平台时，key 前缀必须与之一致。
		if platform == "chaoxing" && !strings.HasPrefix(key, "cxhw:") {
			return fmt.Errorf("学习通老师布置作业 key 必须以 cxhw: 开头（章节任务点作业请在课程界面作答）：%q", key)
		}
		if platform == "zhs" && !strings.HasPrefix(key, "zhs:") {
			return fmt.Errorf("平台与作业 key 不匹配：%q", key)
		}
		switch {
		case strings.HasPrefix(key, "zhs:"):
			parts := strings.Split(key, ":")
			if len(parts) != 3 || strings.TrimSpace(parts[1]) == "" || strings.TrimSpace(parts[2]) == "" {
				return fmt.Errorf("智慧树/知到作业 key 格式错误：%q", key)
			}
		case strings.HasPrefix(key, "cxhw:"):
			// cxhw:=老师布置的课程作业；章节任务点作业 cx: 走 doTaskPointHomework。
			if strings.TrimSpace(key) == "" {
				return fmt.Errorf("学习通作业 key 格式错误：%q", key)
			}
		default:
			return fmt.Errorf("不支持的作业 key（仅智慧树/知到、学习通课程作业）：%q", key)
		}
	}
	return nil
}

// validateTaskPointHomeworkSelection 校验学习通刷课章节任务点作业（课程界面的 cx: 项）。
func validateTaskPointHomeworkSelection(d map[string]interface{}) error {
	keys := core.JArr(d["keys"])
	if len(keys) == 0 {
		return fmt.Errorf("请先选择任务点作业")
	}
	if platform := core.JStr(d, "platform"); platform != "" && platform != "chaoxing" {
		return fmt.Errorf("任务点作业仅支持学习通：%q", platform)
	}
	for _, raw := range keys {
		key, _ := raw.(string)
		parts := strings.Split(key, ":")
		if !strings.HasPrefix(key, "cx:") || len(parts) < 3 || strings.TrimSpace(parts[1]) == "" {
			return fmt.Errorf("任务点作业 key 格式错误：%q", key)
		}
	}
	return nil
}

func (s *Server) runTask(t *core.Task, action string, d map[string]interface{}, cb func(string, float64, string)) error {
	cancelled := func() bool { return t != nil && t.Cancelled() }
	plat, acc := core.JStr(d, "platform"), core.JStr(d, "account")
	if (action == "brush" || action == "doTaskPointHomework") && s.cacheStore != nil && s.TaskPointHomeworkFn != nil {
		// 刷课/任务点答题结束后刷新课程界面的任务点作业缓存，计数立即同步（不重复计入章节进度）。
		defer func() {
			slug := s.resolveAccount(acc)
			maps := s.scanTaskPointsForAccount(slug)
			s.cacheStore.Write(slug, "taskpoints_cache.json", maps)
		}()
	}
	switch action {
	case "brush":
		if s.BrushFn == nil {
			return fmt.Errorf("刷课未实现")
		}
		// 智慧树刷课在执行层强制同账号串行：重启续跑/计划任务都走这里，
		// 不再绕过 submit 层的并发检查。非智慧树平台不限制。
		if plat == "zhs" {
			slug := s.resolveAccount(acc)
			lk := s.zhsBrushLock(slug)
			lk.Lock()
			defer lk.Unlock()
			if cancelled() {
				return nil // 等待锁期间被取消
			}
		}
		keys := []string{}
		for _, k := range core.JArr(d["keys"]) {
			keys = append(keys, str(k))
		}
		rows, err := s.CoursesFn(plat, acc, false)
		if err != nil {
			if s.captchaStore != nil && core.IsCaptchaError(err.Error()) {
				s.captchaStore.AddRac(acc, plat, "brush", t.Name, err.Error(), "", t.Payload)
			}
			return err
		}
		picked := []core.CourseRow{}
		for _, r := range rows {
			if len(keys) == 0 || contains(keys, r.Key) {
				picked = append(picked, r)
			}
		}
		cb("刷课", 0, fmt.Sprintf("%d 门课", len(picked)))
		total := float64(maxInt(1, len(picked)))
		// 课程级并发：读取平台配置的线程数（chaoxing_jobs/zhs_jobs/icve_jobs）。
		jobs := s.brushJobs(plat)
		s.log("info", fmt.Sprintf("刷课 %s：%d 门课，%d 线程并发", plat, len(picked), jobs))
		var wg sync.WaitGroup
		var mu sync.Mutex
		var schedMu sync.Mutex
		activeCourses := 0
		failed := []string{}
		progress := make([]float64, len(picked)) // 每门课独立进度，避免并发回调串位
		for i, r := range picked {
			if cancelled() {
				break
			}
			wg.Add(1)
			go func(idx int, row core.CourseRow) {
				defer wg.Done()
				if cancelled() {
					return
				}
				// 课程并发槽动态读取设置：运行中修改线程数后，新课程最多等待 80ms 即按新上限启停。
				if !s.acquireBrushSlot(&schedMu, &activeCourses, plat, cancelled) {
					return
				}
				defer s.releaseBrushSlot(&schedMu, &activeCourses)
				err := s.BrushFn(plat, acc, []core.CourseRow{row}, func(n string, pct float64, det string) {
					mu.Lock()
					progress[idx] = pct
					var sum float64
					for _, v := range progress {
						sum += v
					}
					mu.Unlock()
					cb(n, sum/total, det)
				}, t)
				if err != nil {
					mu.Lock()
					failed = append(failed, row.Name+"："+err.Error())
					mu.Unlock()
					s.log("err", row.Name+" 刷课失败："+err.Error())
					// 验证码/风控失败 → 单独记录到验证码清单（带原任务 payload，供确认后继续）。
					if s.captchaStore != nil && core.IsCaptchaError(err.Error()) {
						s.captchaStore.AddRac(acc, plat, "brush", t.Name, row.Name+"："+err.Error(), row.Extra["rac"], t.Payload)
						cb(row.Name, 100, "遇到验证码，已放入「验证码」页，处理后点确认继续")
					} else {
						cb(row.Name, 100, "刷课失败："+err.Error())
					}
				}
			}(i, r)
		}
		wg.Wait()
		if cancelled() {
			return fmt.Errorf("已取消")
		}
		if len(failed) > 0 {
			return fmt.Errorf("%d 门课刷课失败：%s", len(failed), strings.Join(failed, "、"))
		}
		return nil
	case "doHomework", "redoHomework", "doTaskPointHomework":
		keys := []string{}
		for _, k := range core.JArr(d["keys"]) {
			keys = append(keys, str(k))
		}
		// 没有指定任何作业就不静默成功（计划任务曾因此空跑显示"完成"）。
		if len(keys) == 0 && len(core.JArr(d["items"])) == 0 {
			return fmt.Errorf("没有可做的作业：请在计划任务中选择具体课程/作业，或该账号当前没有待做作业")
		}
		items := []core.HomeworkItem{}
		for _, raw := range core.JArr(d["items"]) {
			m := core.JObj(raw)
			k := core.JStr(m, "key")
			if k == "" {
				continue
			}
			extra := map[string]string{}
			for ek, ev := range core.JObj(m["extra"]) {
				extra[ek] = fmt.Sprint(ev)
			}
			items = append(items, core.HomeworkItem{Platform: core.JStr(m, "platform"), Course: core.JStr(m, "course"),
				Name: core.JStr(m, "name"), State: core.JStr(m, "state"), Key: k, Extra: extra})
		}
		if action == "redoHomework" {
			if s.RedoFn == nil {
				return fmt.Errorf("作业重做未实现")
			}
			herr := s.RedoFn(acc, items, cb, func(p map[string]interface{}) { t.SetPreview(p) }, func() bool { return cancelled() })
			if herr != nil && s.captchaStore != nil && core.IsCaptchaError(herr.Error()) {
				s.captchaStore.Add(acc, plat, action, t.Name, herr.Error(), t.Payload)
			}
			return herr
		}
		if s.DoHomeworkFn == nil {
			return fmt.Errorf("作业未实现")
		}
		herr := s.DoHomeworkFn(acc, keys, items, cb, func(p map[string]interface{}) { t.SetPreview(p) }, func() bool { return cancelled() })
		if herr != nil && s.captchaStore != nil && core.IsCaptchaError(herr.Error()) {
			s.captchaStore.Add(acc, plat, action, t.Name, herr.Error(), t.Payload)
		}
		return herr
	}
	return fmt.Errorf("未知动作：%s", action)
}

// confirmCaptcha 用保存的原任务 payload 重新提交续跑；提交失败时保持待处理，允许修正后重试。
// 返回新的（或复用的）任务 ID；调用方负责关闭对应验证码浏览器会话（如有）。
func (s *Server) confirmCaptcha(id string) (string, error) {
	item, ok := s.captchaStore.Get(id)
	if !ok {
		return "", fmt.Errorf("验证码记录不存在")
	}
	if item.Resolved {
		return "", fmt.Errorf("验证码记录已处理")
	}
	payload := item.Payload
	if payload == nil {
		return "", fmt.Errorf("该验证码没有可续跑的任务参数")
	}
	// 先原子认领再提交；提交失败则恢复未处理，避免记录被提前消耗后无法重试。
	if _, ok := s.captchaStore.Resolve(id); !ok {
		return "", fmt.Errorf("验证码记录已处理")
	}
	tid, err := s.submitTask(item.TaskName, payload)
	if err != nil {
		s.captchaStore.Unresolve(id)
		return "", err
	}
	s.log("info", "验证码已确认，任务 "+tid+" 继续运行")
	return tid, nil
}

// submitTask 统一的任务提交入口（校验 + 智慧树互斥 + 入队 + 保存 payload）。
// 新提交与"验证码确认后继续任务"共用，保证续跑走完全相同的校验路径。
func (s *Server) submitTask(name string, payload map[string]interface{}) (string, error) {
	action := core.JStr(payload, "action")
	if action == "doHomework" {
		if err := validateHomeworkSelection(payload); err != nil {
			return "", err
		}
	}
	if action == "doTaskPointHomework" {
		if err := validateTaskPointHomeworkSelection(payload); err != nil {
			return "", err
		}
	}
	// 账号为空时按当前档案入队，确保队列按同一账号串行；不同账号互不占槽位。
	acc := s.resolveAccount(core.JStr(payload, "account"))
	if acc == "" {
		return "", fmt.Errorf("还没有账号，请先在「平台登录」页新建账号")
	}
	payload["account"] = acc
	if name == "" {
		name = core.JStr(payload, "name")
	}
	platform := strings.TrimSpace(core.JStr(payload, "platform"))
	keys := payloadKeys(payload)
	// 重复点击/并发提交：同一账号同一平台已有覆盖相同课程的任务时直接复用，避免堆积重复 queued。
	if existing := s.findDuplicateTask(acc, action, platform, keys); existing != "" {
		s.log("info", "跳过重复任务：已在运行/排队 "+existing)
		return existing, nil
	}
	lane := taskLaneKey(acc, platform)
	t := s.queue.SubmitInLaneWithPayload(name, action, acc, lane, payload, func(t *core.Task, cb func(string, float64, string)) error {
		return s.runTask(t, action, payload, cb)
	})
	t.AddLog("info", taskSubmitSummary(name, payload, acc), 0)
	return t.ID, nil
}

var taskSubmitActionLabels = map[string]string{
	"brush": "刷课", "doHomework": "作业", "redoHomework": "重做作业", "doTaskPointHomework": "任务点作业",
}

func taskSubmitSummary(name string, payload map[string]interface{}, acc string) string {
	action := core.JStr(payload, "action")
	label := taskSubmitActionLabels[action]
	if label == "" {
		label = action
	}
	parts := []string{fmt.Sprintf("提交%s：%s", label, name), "账号 " + acc}
	if plat := core.JStr(payload, "platform"); plat != "" {
		parts = append(parts, "平台 "+plat)
	}
	if items := core.JArr(payload["items"]); len(items) > 0 {
		names := []string{}
		for _, raw := range items {
			if n := strings.TrimSpace(core.JStr(core.JObj(raw), "name")); n != "" {
				names = append(names, n)
			}
		}
		if len(names) > 0 {
			if len(names) > 12 {
				total := len(names)
				names = append(names[:12], fmt.Sprintf("等共 %d 项", total))
			}
			parts = append(parts, "目标："+strings.Join(names, "、"))
		}
	} else if keys := payloadKeys(payload); len(keys) > 0 {
		parts = append(parts, "目标："+strings.Join(keys, "、"))
	}
	return strings.Join(parts, "；")
}

// taskLaneKey 调度通道：同账号不同平台互不阻塞，同账号同平台保持串行。
func taskLaneKey(account, platform string) string {
	return account + "|" + platform
}

func payloadKeys(payload map[string]interface{}) []string {
	out := []string{}
	for _, raw := range core.JArr(payload["keys"]) {
		if k := strings.TrimSpace(fmt.Sprint(raw)); k != "" && k != "<nil>" {
			out = append(out, k)
		}
	}
	return out
}

func keysOverlap(a, b []string) bool {
	// 空 keys 表示"该平台全部课程"，与任何任务都重叠。
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	set := make(map[string]bool, len(a))
	for _, k := range a {
		set[k] = true
	}
	for _, k := range b {
		if set[k] {
			return true
		}
	}
	return false
}

// findDuplicateTask 查找同一账号+平台+动作下覆盖相同课程键的活跃任务。
func (s *Server) findDuplicateTask(acc, action, platform string, keys []string) string {
	for _, t := range s.queue.List("") {
		st := core.JStr(t, "status")
		if st != "queued" && st != "running" {
			continue
		}
		if core.JStr(t, "type") != action || core.JStr(t, "account") != acc {
			continue
		}
		pv, _ := t["payload"].(map[string]interface{})
		if strings.TrimSpace(core.JStr(pv, "platform")) != platform {
			continue
		}
		if keysOverlap(payloadKeys(pv), keys) {
			return core.JStr(t, "id")
		}
	}
	return ""
}

// prepareQueuedTasks 在重启恢复前整理非终态任务：
// 1) 旧任务的调度通道按 payload 平台补齐（同账号不同平台并行）；
// 2) 同一账号+平台覆盖相同课程键的重复 queued 任务自动取消，只保留最早的一条。
func (s *Server) prepareQueuedTasks() int {
	items := s.queue.List("")
	sort.Slice(items, func(i, j int) bool {
		ci, cj := core.JNum(core.JObj(items[i]), "created", 0), core.JNum(core.JObj(items[j]), "created", 0)
		if ci != cj {
			return ci < cj
		}
		return core.JStr(items[i], "id") < core.JStr(items[j], "id")
	})
	type activeInfo struct {
		action, account, platform string
		keys                      []string
	}
	kept := []activeInfo{}
	canceled := 0
	for _, t := range items {
		st := core.JStr(t, "status")
		if st != "queued" && st != "running" {
			continue
		}
		pv, _ := t["payload"].(map[string]interface{})
		action, acc := core.JStr(t, "type"), core.JStr(t, "account")
		platform := strings.TrimSpace(core.JStr(pv, "platform"))
		keys := payloadKeys(pv)
		dup := false
		for _, k := range kept {
			if k.action == action && k.account == acc && k.platform == platform && keysOverlap(k.keys, keys) {
				dup = true
				break
			}
		}
		if dup {
			if s.queue.Cancel(core.JStr(t, "id")) {
				canceled++
				s.log("info", "清理重复排队任务："+core.JStr(t, "id")+" "+core.JStr(t, "name"))
			}
			continue
		}
		if st == "queued" {
			s.queue.SetLane(core.JStr(t, "id"), taskLaneKey(acc, platform))
		}
		kept = append(kept, activeInfo{action, acc, platform, keys})
	}
	return canceled
}

// zhsBrushLock 返回某账号的智慧树刷课互斥锁（进程内令牌）。
// 在 runTask 执行层强制串行，覆盖新提交、重启续跑、计划任务全部入口，
// 避免重启续跑绕过 submit 层的 zhsBrushBusy 检查导致同账号并发触发风控。
func (s *Server) zhsBrushLock(slug string) *sync.Mutex {
	s.zhsBrushLocksMu.Lock()
	defer s.zhsBrushLocksMu.Unlock()
	if s.zhsBrushLocks == nil {
		s.zhsBrushLocks = map[string]*sync.Mutex{}
	}
	lk := s.zhsBrushLocks[slug]
	if lk == nil {
		lk = &sync.Mutex{}
		s.zhsBrushLocks[slug] = lk
	}
	return lk
}

func (s *Server) accountList() []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, p := range s.profiles.List() {
		slug := p[0]
		st := s.profiles.ProfileLoginStatus(slug)
		out = append(out, core.M("slug", slug, "name", p[1], "created", p[2], "current", p[3] == "1",
			"zhs", st.Zhs, "icve", st.Icve, "chaoxing", st.Chaoxing))
	}
	return out
}

func (s *Server) courseMaps(rows []core.CourseRow) []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, r := range rows {
		name := r.Name
		out = append(out, core.M("platform", r.Platform, "key", r.Key, "name", name,
			"total", r.Total, "done", r.Done, "pct", r.Pct(), "status", r.Status,
			"brushable", r.Brushable(), "platform_name", platName(r.Platform)))
	}
	return out
}

// scanCoursesForAccount 单账号扫描（保留原有行为）。
func (s *Server) scanCoursesForAccount(plats []string, acc string, deep bool) []core.CourseRow {
	rows := []core.CourseRow{}
	if s.CoursesFn == nil {
		return rows
	}
	for _, p := range plats {
		rs, err := s.CoursesFn(p, acc, deep)
		if err != nil {
			s.log("warn", p+" 课程读取失败："+err.Error())
			// 课程列表/深度统计也可能被平台验证码（-12）拦截：写入验证码清单，侧栏「验证码」页可见。
			if s.captchaStore != nil && core.IsCaptchaError(err.Error()) {
				s.captchaStore.AddRac(acc, p, "course", "", p+" 课程读取被验证码拦截："+err.Error(), "", nil)
			}
			continue
		}
		rows = append(rows, rs...)
	}
	return rows
}

// scanCoursesAllAccounts 全部账号扫描：每个 slug 独立调用扫描函数并写自己的缓存，
// 聚合结果每行补 account/accountName（与 allAccountsCache 一致），供前端分组展示与按账号提交。
func (s *Server) scanCoursesAllAccounts(plats []string, deep bool) []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, p := range s.profiles.List() {
		slug, name := p[0], p[1]
		rows := s.scanCoursesForAccount(plats, slug, deep)
		maps := s.courseMaps(rows)
		if s.cacheStore != nil {
			s.cacheStore.Write(slug, "courses_cache.json", maps)
		}
		for _, m := range maps {
			cp := make(map[string]interface{}, len(m)+2)
			for k, v := range m {
				cp[k] = v
			}
			cp["account"], cp["accountName"] = slug, name
			out = append(out, cp)
		}
	}
	return out
}

// inferredHomeworkCategory 统一作业分类：学习通章节任务点 cx: 归课程界面的“刷课任务点作业”，
// cxhw:/智慧树归老师布置作业，智慧职教混在课件树中的测验/考试/讨论归“其他内容”。
func inferredHomeworkCategory(platform, key, category string) string {
	if category != "" {
		return category
	}
	if platform == "chaoxing" {
		if strings.HasPrefix(key, "cx:") {
			return "taskpoint"
		}
		if strings.HasPrefix(key, "cxhw:") {
			return "teacher"
		}
	}
	if platform == "icve" {
		return "other"
	}
	return "teacher"
}

// scanHomeworkForAccount 单账号老师布置作业/其他内容扫描；学习通章节任务点作业由 scanTaskPointsForAccount 单独提供。
func (s *Server) scanHomeworkForAccount(plats []string, acc string, undone bool) []map[string]interface{} {
	items := []core.HomeworkItem{}
	if s.HomeworkFn != nil {
		for _, p := range plats {
			items = append(items, s.HomeworkFn(p, acc)...)
		}
	}
	out := []map[string]interface{}{}
	for _, h := range items {
		cat := inferredHomeworkCategory(h.Platform, h.Key, h.Category)
		if cat == "taskpoint" {
			continue // 刷课任务点作业只在课程界面展示与作答
		}
		if undone && containsAny(h.State, "已完成", "已提交") {
			continue
		}
		out = append(out, core.M("platform", h.Platform, "course", h.Course, "name", h.Name,
			"state", h.State, "key", h.Key, "courseIndex", h.CourseIndex,
			"category", cat, "platform_name", platName(h.Platform), "extra", h.Extra))
	}
	return out
}

// scanTaskPointsForAccount 扫描学习通账号的刷课章节任务点作业（cx:），供课程界面独立展示/自动答题。
func (s *Server) scanTaskPointsForAccount(acc string) []map[string]interface{} {
	out := []map[string]interface{}{}
	if s.TaskPointHomeworkFn == nil {
		return out
	}
	slug := s.resolveAccount(acc)
	items := s.TaskPointHomeworkFn(slug)
	for _, h := range items {
		if inferredHomeworkCategory(h.Platform, h.Key, h.Category) != "taskpoint" {
			continue
		}
		courseKey := h.Extra["courseId"]
		if courseKey == "" {
			parts := strings.Split(h.Key, ":")
			if len(parts) > 1 {
				courseKey = parts[1]
			}
		}
		out = append(out, core.M("platform", "chaoxing", "platform_name", platName("chaoxing"),
			"course", h.Course, "courseKey", courseKey, "name", h.Name, "state", h.State,
			"key", h.Key, "category", "taskpoint", "courseIndex", h.CourseIndex, "extra", h.Extra))
	}
	return out
}

// scanHomeworkAllAccounts 全部账号作业扫描：逐账号扫描 → 写各自缓存 → 聚合结果打账号标签。
func (s *Server) scanHomeworkAllAccounts(plats []string, undone bool) []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, p := range s.profiles.List() {
		slug, name := p[0], p[1]
		maps := s.scanHomeworkForAccount(plats, slug, undone)
		if s.cacheStore != nil {
			s.cacheStore.Write(slug, "homework_cache.json", maps)
		}
		for _, m := range maps {
			cp := make(map[string]interface{}, len(m)+2)
			for k, v := range m {
				cp[k] = v
			}
			cp["account"], cp["accountName"] = slug, name
			out = append(out, cp)
		}
	}
	return out
}

// importCookies 导入 cookie（对齐 Java WebServer.importCookies）。
func (s *Server) importCookies(d map[string]interface{}) map[string]interface{} {
	slug := core.JStr(d, "slug")
	if slug == "" {
		slug = s.profiles.Current()
	}
	plat := core.JStrDef(d, "platform", "zhs")
	text := strings.TrimSpace(core.JStr(d, "text"))
	dir := s.profiles.Profile(slug).StateDir()
	if !core.ValidSlug(slug) {
		return core.M("ok", false, "message", "非法档案名")
	}
	_ = os.MkdirAll(dir, 0755)
	// 学习通：整串 k=v;k=v 直接写 txt。
	if plat == "chaoxing" && !strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "{") {
		if err := os.WriteFile(filepath.Join(dir, "chaoxing_cookies.txt"), []byte(text), 0644); err != nil {
			return core.M("ok", false, "message", "写入失败")
		}
		s.logStore.Add("ok", slug+"：导入学习通 cookie", slug, plat, "login")
		return core.M("ok", true, "count", len(strings.Split(text, ";")))
	}
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "cookie:") && len(text) >= 7 {
		text = strings.TrimSpace(text[7:])
	}
	arr := []map[string]interface{}{}
	if strings.HasPrefix(text, "[") {
		var raw []map[string]interface{}
		if json.Unmarshal([]byte(text), &raw) == nil {
			for _, o := range raw {
				n := core.JStr(o, "name")
				if n != "" {
					arr = append(arr, core.M("name", n, "value", core.JStr(o, "value"),
						"domain", core.JStrDef(o, "domain", "zhihuishu.com"), "path", core.JStrDef(o, "path", "/")))
				}
			}
		}
	} else if strings.HasPrefix(text, "{") {
		var o map[string]interface{}
		if json.Unmarshal([]byte(text), &o) == nil {
			for k, v := range o {
				arr = append(arr, core.M("name", k, "value", fmt.Sprint(v), "domain", "zhihuishu.com", "path", "/"))
			}
		}
	} else {
		for _, part := range strings.Split(strings.ReplaceAll(text, "\n", ";"), ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.TrimSpace(kv[0]) != "" {
				arr = append(arr, core.M("name", strings.TrimSpace(kv[0]), "value", strings.TrimSpace(kv[1]),
					"domain", "zhihuishu.com", "path", "/"))
			}
		}
	}
	if len(arr) == 0 {
		return core.M("ok", false, "message", "没解析出 cookie")
	}
	b, err := json.Marshal(arr)
	if err != nil {
		return core.M("ok", false, "message", "导入失败")
	}
	_ = os.WriteFile(filepath.Join(dir, "cookies.json"), b, 0644)
	s.logStore.Add("ok", slug+"：导入 "+strconv.Itoa(len(arr))+" 条 cookie", slug, plat, "login")
	return core.M("ok", true, "count", len(arr))
}

// clearLogin 清除指定平台登录态文件（对齐 Java WebServer.clearLogin）。
func (s *Server) clearLogin(d map[string]interface{}) map[string]interface{} {
	slug := core.JStr(d, "slug")
	if slug == "" {
		slug = s.profiles.Current()
	}
	plat := core.JStrDef(d, "platform", "zhs")
	if !core.ValidSlug(slug) {
		return core.M("ok", false, "message", "非法档案名")
	}
	var file string
	switch plat {
	case "zhs":
		file = "cookies.json"
	case "icve":
		file = "session.json"
	case "chaoxing":
		file = "chaoxing_cookies.txt"
	default:
		return core.M("ok", false, "message", "未知平台")
	}
	p := filepath.Join(s.profiles.Profile(slug).StateDir(), file)
	err := os.Remove(p)
	return core.M("ok", true, "deleted", err == nil)
}

// brushJobs 按平台读取刷课线程数配置（设置页的值真正生效），钳制到 [1,32]。
func (s *Server) brushJobs(plat string) int {
	key := "chaoxing_jobs"
	switch plat {
	case "zhs":
		key = "zhs_jobs"
	case "icve":
		key = "icve_jobs"
	}
	n := s.config.GetInt("plats", key, 4)
	if n < 1 {
		n = 1
	}
	if n > 32 {
		n = 32
	}
	return n
}

func (s *Server) acquireBrushSlot(mu *sync.Mutex, active *int, plat string, cancelled func() bool) bool {
	for {
		if cancelled != nil && cancelled() {
			return false
		}
		limit := s.brushJobs(plat)
		mu.Lock()
		if *active < limit {
			*active++
			mu.Unlock()
			return true
		}
		mu.Unlock()
		time.Sleep(80 * time.Millisecond)
	}
}

func (s *Server) releaseBrushSlot(mu *sync.Mutex, active *int) {
	mu.Lock()
	if *active > 0 {
		*active--
	}
	mu.Unlock()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// resolveAccount 空 account 回落到当前档案（对齐 Java resolveSlug）。
func (s *Server) resolveAccount(acc string) string {
	if acc != "" {
		return acc
	}
	return s.profiles.Current()
}

// allAccountsCache 空账号时聚合所有档案的缓存文件，每行补 account/accountName（对齐 Java）。
func (s *Server) allAccountsCache(file string) []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, p := range s.profiles.List() {
		slug, name := p[0], p[1]
		for _, row := range s.cacheStore.Read(slug, file) {
			cp := make(map[string]interface{}, len(row)+2)
			for k, v := range row {
				cp[k] = v
			}
			cp["account"] = slug
			cp["accountName"] = name
			out = append(out, cp)
		}
	}
	return out
}

func clampLimit(raw string, def int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		n = def
	}
	if n > 5000 {
		n = 5000
	}
	return n
}

func platName(p string) string {
	switch p {
	case "zhs":
		return "智慧树/知到"
	case "icve":
		return "智慧职教"
	case "chaoxing":
		return "学习通"
	}
	return p
}
func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if x != "" && containsStr(s, x) {
			return true
		}
	}
	return false
}
func containsStr(s, sub string) bool {
	return len(sub) > 0 && len(s) >= len(sub) && (s == sub || len(sub) <= len(s) && indexOf(s, sub) >= 0)
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
func str(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// Serve 在已绑定的 listener 上运行服务（调用方先确认端口可用再开浏览器）。
func (s *Server) Serve(listener net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		// 账号验证会串行探测所有档案的三个平台（每个 HTTP 调用可达 30s），
		// 账号数动态，固定 WriteTimeout 可能在响应写入前就断开连接。
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}
	return srv.Serve(listener)
}

// Start 绑定本机回环地址并启动服务。
func (s *Server) Start(port string) error {
	listener, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return err
	}
	return s.Serve(listener)
}
