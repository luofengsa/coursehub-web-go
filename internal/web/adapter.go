// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
	"coursehub/internal/platform"
	"coursehub/internal/web/module"
)

// Wire 把平台实现接到 Server 的函数变量上。
func (s *Server) Wire() {
	noAccountErr := fmt.Errorf("还没有账号，请先在「平台登录」页新建账号")
	stateOf := func(account string) string {
		slug := account
		if slug == "" {
			slug = s.profiles.Current()
		}
		if !core.ValidSlug(slug) {
			return ""
		}
		return s.profiles.Profile(slug).StateDir()
	}

	// 答题增强：AI + 手动题库（全局共享）
	ai := platform.NewAiAnswerClient(s.config, func(level, msg string) { s.log(level, "[AI] "+msg) })
	ai.SetBank(s.aiBank) // AI 答过的题写入 AI 题库，下次直接命中
	s.aiClient = ai
	manual := s.manual
	// 防风控控制器按账号隔离：只累计/限制当前账号，不因其他账号的进度触发休息。
	var stealthMu sync.Mutex
	stealthBySlug := map[string]*core.Stealth{}
	stealthFor := func(slug string) *core.Stealth {
		if slug == "" {
			slug = s.profiles.Current()
		}
		stealthMu.Lock()
		defer stealthMu.Unlock()
		st := stealthBySlug[slug]
		if st == nil {
			st = core.NewStealth(s.config)
			stealthBySlug[slug] = st
		}
		return st
	}

	// 结构化事件 → 任务动态（logstore），补上账号/平台维度。
	eventOf := func(slug, plat string) platform.EventSink {
		return func(tag, level, msg string) {
			if s.logStore != nil {
				s.logStore.Add(level, msg, slug, plat, tag)
			}
		}
	}

	// 断网恢复：所有平台请求网络错误时等待恢复再重试
	guard := core.NewNetGuard(func(level, msg string) { s.log(level, msg) }, nil)

	zhsOf := func(slug string) *platform.Zhs {
		z := platform.NewZhs(s.root, stateOf(slug), s.config.Get("question_bank", "token"), func(level, msg string) { s.log(level, msg) })
		z.SetEvent(eventOf(slug, "zhs"))
		z.SetStealth(stealthFor(slug))
		z.SetMistakes(s.mistakeStore)
		z.SetSpeed(s.config.GetFloat("plats", "zhs_speed", 4))
		z.SetAISpeed(s.config.GetFloat("plats", "zhs_ai_speed", 10)) // AI 智课单独倍速（应用设置，不写死）
		z.SetSpeedProvider(func() float64 { return s.config.GetFloat("plats", "zhs_speed", 4) })
		z.SetAISpeedProvider(func() float64 { return s.config.GetFloat("plats", "zhs_ai_speed", 10) })
		z.SetAI(ai)         // 作业答题：题库/手动未命中时用 AI 兜底
		z.SetManual(manual) // 手动题库优先级高于 AI
		return z
	}
	// 刷课专用：绑定逐视频进度到任务，前端实时显示（对齐学习通 vsink）。
	zhsBrush := func(slug string, task *core.Task) *platform.Zhs {
		z := zhsOf(slug)
		if task != nil {
			z.SetVideoSink(func(name string, pct float64, played, dur int) {
				if pct >= 100 {
					task.RemoveVideo(name)
				} else {
					task.SetVideo(core.VideoProgress{Name: name, Pct: pct, Played: played, Duration: dur})
				}
			})
		}
		return z
	}
	icveOf := func(slug string) *platform.Icve {
		ic := platform.NewIcve()
		_ = ic.LoadAuth(slug, stateOf(slug))
		return ic
	}
	cxOf := func(slug string, task *core.Task, previewFn func(map[string]interface{})) *platform.Chaoxing {
		cx := platform.NewChaoxing(stateOf(slug))
		cx.SetJobs(s.config.GetInt("plats", "chaoxing_jobs", 8))
		cx.SetJobsProvider(func() int { return s.config.GetInt("plats", "chaoxing_jobs", 8) })
		cx.SetSpeedProvider(func() float64 { return s.config.GetFloat("plats", "chaoxing_speed", 1) })
		cx.Http().SetGuard(guard)
		cx.SetEvent(eventOf(slug, "chaoxing"))
		cx.SetStealth(stealthFor(slug))
		cx.SetMistakes(s.mistakeStore)
		if task != nil {
			cx.SetStop(task.Cancelled) // 取消任务时刷课循环尽快退出
		}
		var prev func(map[string]interface{})
		var vsink func(string, float64, int, int)
		if task != nil {
			prev = func(p map[string]interface{}) { task.SetPreview(p) }
			vsink = func(name string, pct float64, played, dur int) {
				if pct >= 100 {
					task.RemoveVideo(name)
				} else {
					task.SetVideo(core.VideoProgress{Name: name, Pct: pct, Played: played, Duration: dur})
				}
			}
		}
		if previewFn != nil {
			prev = previewFn // 作业答题逐题进度覆盖
		}
		cx.Configure(ai, manual, prev, platform.NewCxCaptcha(cx.Http(), s.config.Get("captcha", "ocr_url"),
			s.config.GetBool("captcha", "enabled", false), func(level, msg string) { s.log(level, msg) }), vsink)
		return cx
	}
	cxPlain := func(slug string) *platform.Chaoxing { return cxOf(slug, nil, nil) }

	s.CoursesFn = func(plat, account string, deep bool) ([]core.CourseRow, error) {
		slug := account
		if slug == "" {
			slug = s.profiles.Current()
		}
		if slug == "" {
			return nil, noAccountErr
		}
		switch plat {
		case "zhs":
			return zhsOf(slug).Courses(deep)
		case "icve":
			return icveOf(slug).Courses(deep)
		case "chaoxing":
			return cxPlain(slug).Courses(deep)
		}
		return nil, fmt.Errorf("未知平台：%s", plat)
	}

	s.HomeworkFn = func(plat, account string) []core.HomeworkItem {
		slug := account
		if slug == "" {
			slug = s.profiles.Current()
		}
		if slug == "" {
			return nil
		}
		switch plat {
		case "zhs":
			return zhsOf(slug).ScanHomework()
		case "icve":
			return icveOf(slug).ScanHomework()
		case "chaoxing":
			return cxPlain(slug).ScanHomework()
		}
		return nil
	}
	s.TaskPointHomeworkFn = func(account string) []core.HomeworkItem {
		slug := account
		if slug == "" {
			slug = s.profiles.Current()
		}
		if slug == "" {
			return nil
		}
		return cxPlain(slug).ScanTaskPointHomework()
	}

	s.BrushFn = func(plat, account string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		slug := account
		if slug == "" {
			slug = s.profiles.Current()
		}
		if slug == "" {
			return noAccountErr
		}
		switch plat {
		case "zhs":
			return zhsBrush(slug, task).Brush(rows, cb)
		case "icve":
			return icveOf(slug).Brush(rows, cb)
		case "chaoxing":
			return cxOf(slug, task, nil).Brush(rows, cb)
		}
		return fmt.Errorf("未知平台：%s", plat)
	}

	s.DoHomeworkFn = func(account string, keys []string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		slug := account
		if slug == "" {
			slug = s.profiles.Current()
		}
		if slug == "" {
			return noAccountErr
		}
		// 按 key 前缀分组：cxhw:/cx: → 学习通，其它 → 智慧树
		cxItems, zhsItems := []core.HomeworkItem{}, []core.HomeworkItem{}
		cxKeys := map[string]bool{}
		for _, k := range keys {
			if strings.HasPrefix(k, "cxhw:") || strings.HasPrefix(k, "cx:") {
				cxKeys[k] = true
			}
		}
		for _, it := range items {
			if cxKeys[it.Key] {
				cxItems = append(cxItems, it)
			} else if strings.HasPrefix(it.Key, "zhs:") {
				zhsItems = append(zhsItems, it)
			}
		}
		var errs []string
		st := stealthFor(slug)
		if len(cxItems) > 0 {
			cx := cxOf(slug, nil, preview)
			st.PauseIfNight(func(l, m string) { s.log(l, m) })
			// 学习通做题：按刷课同一线程数（chaoxing_jobs）并发抓题/查答案，
			// 全部准备完成后按原课程顺序逐份缓慢提交，模拟真实做题节奏。
			type hwPrepResult struct {
				course *platform.PreparedCourseHomework
				work   *platform.PreparedCxWork
				err    error
			}
			n := len(cxItems)
			prepared := make([]hwPrepResult, n)
			workers := cx.Jobs()
			if workers < 1 {
				workers = 1
			}
			if workers > n {
				workers = n
			}
			idxCh := make(chan int)
			resCh := make(chan int, workers)
			var prepWG sync.WaitGroup
			var previewMu sync.Mutex
			for w := 0; w < workers; w++ {
				prepWG.Add(1)
				go func() {
					defer prepWG.Done()
					workerCx := cxOf(slug, nil, nil)
					if stop != nil {
						workerCx.SetStop(stop)
					}
					for idx := range idxCh {
						hw := cxItems[idx]
						workerPreview := func(p map[string]interface{}) {
							if preview == nil || p == nil {
								return
							}
							cp := make(map[string]interface{}, len(p)+1)
							for k, v := range p {
								cp[k] = v
							}
							cp["phase"] = fmt.Sprintf("并行准备 %d/%d · %v", idx+1, n, p["phase"])
							previewMu.Lock()
							preview(cp)
							previewMu.Unlock()
						}
						if stop != nil && stop() {
							prepared[idx] = hwPrepResult{err: fmt.Errorf("已取消")}
							resCh <- idx
							continue
						}
						res := hwPrepResult{}
						func() {
							defer func() {
								if rec := recover(); rec != nil {
									res.err = fmt.Errorf("准备异常：%v", rec)
								}
							}()
							switch {
							case strings.HasPrefix(hw.Key, "cxhw:") && hw.Extra["url"] != "":
								res.course, res.err = workerCx.PrepareCourseHomework(hw, workerPreview)
							case strings.HasPrefix(hw.Key, "cx:"):
								res.work, res.err = workerCx.PrepareCxWork(hw, workerPreview)
							default:
								res.err = fmt.Errorf("不支持的作业类型")
							}
						}()
						prepared[idx] = res
						resCh <- idx
					}
				}()
			}
			go func() {
				for i := range cxItems {
					idxCh <- i
				}
				close(idxCh)
			}()
			go func() {
				prepWG.Wait()
				close(resCh)
			}()
			fetched := 0
			for idx := range resCh {
				fetched++
				hw := cxItems[idx]
				if prepared[idx].err != nil {
					cb("并行抓题", float64(fetched)*30/float64(n), fmt.Sprintf("已准备 %d/%d 份 · %s 失败：%v", fetched, n, hw.Name, prepared[idx].err))
				} else {
					cb("并行抓题", float64(fetched)*30/float64(n), fmt.Sprintf("已抓取并解答 %d/%d 份 · %s", fetched, n, hw.Name))
				}
			}
			for i, hw := range cxItems {
				if stop != nil && stop() {
					break
				}
				r := prepared[i]
				if r.err != nil {
					errs = append(errs, hw.Name+":"+r.err.Error())
					cb(hw.Name, 30+float64(i+1)*70/float64(n), "作业失败："+r.err.Error())
					continue
				}
				var prepCourse *platform.PreparedCourseHomework
				var prepWork *platform.PreparedCxWork
				qc := 0
				skipped := false
				skipMsg := ""
				if r.course != nil {
					prepCourse = r.course
					skipped = prepCourse.Skipped()
					skipMsg = prepCourse.SkipMessage()
					qc = prepCourse.QuestionCount()
				}
				if r.work != nil {
					prepWork = r.work
					skipped = prepWork.Skipped()
					skipMsg = prepWork.SkipMessage()
					qc = prepWork.QuestionCount()
				}
				pct := 30 + float64(i+1)*70/float64(n)
				if skipped {
					if prepWork != nil && prepWork.IncompleteSkip() {
						errs = append(errs, hw.Name+":"+skipMsg)
						cb(hw.Name, pct, "未完成："+skipMsg)
					} else {
						cb(hw.Name, pct, skipMsg)
					}
					continue
				}
				// 展示已准备好的题目和答案；提交前保留类似真人读题/答题的随机时间。
				if preview != nil {
					if prepCourse != nil {
						if p := prepCourse.PreviewPayload(); p != nil {
							preview(p)
						}
					} else if prepWork != nil {
						if p := prepWork.PreviewPayload(); p != nil {
							preview(p)
						}
					}
				}
				if i > 0 {
					st.AdaptiveSleep()
				}
				if !sleepHomeworkPace(stop, qc) {
					break
				}
				var res string
				var err error
				if prepCourse != nil {
					res, err = cx.SubmitCourseHomework(prepCourse, true, nil)
				} else if prepWork != nil {
					res, err = cx.SubmitCxWork(prepWork)
				} else {
					err = fmt.Errorf("空作业准备结果")
				}
				if err != nil {
					errs = append(errs, hw.Name+":"+err.Error())
					cb(hw.Name, pct, "提交失败："+err.Error())
				} else {
					label := res
					switch res {
					case "submitted":
						label = "提交成功"
					case "saved":
						label = "暂存成功"
					case "skipped":
						label = "跳过"
					}
					cb(hw.Name, pct, label)
				}
				st.RestAfterUnit(func(l, m string) { s.log(l, m) })
			}
		}
		if len(zhsItems) > 0 {
			// 直接用前端传入的完整 items（含 examId/stuExamId），不再 ScanHomework 重查——
			// 多余的扫描会刷新 studentexam 会话，导致后续 doHomework 被判"传入参数异常/弹出滑块验证"。
			z := zhsOf(slug)
			if preview != nil {
				z.SetPreview(preview)
			}
			if err := z.DoHomeworkItems(zhsItems, cb, stop); err != nil {
				errs = append(errs, err.Error())
			}
		}
		if len(errs) > 0 {
			return fmt.Errorf("%s", strings.Join(errs, "; "))
		}
		return nil
	}

	// 重做作业：智慧树先 saveCourseTran 重置，再重新答题；错题反馈会自动辅助 AI。
	s.RedoFn = func(account string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		slug := account
		if slug == "" {
			slug = s.profiles.Current()
		}
		if slug == "" {
			return noAccountErr
		}
		zhsItems := []core.HomeworkItem{}
		for _, it := range items {
			if strings.HasPrefix(it.Key, "zhs:") {
				zhsItems = append(zhsItems, it)
			}
		}
		if len(zhsItems) == 0 {
			return fmt.Errorf("没有可重做的智慧树/知到作业")
		}
		z := zhsOf(slug)
		for _, hw := range zhsItems {
			if stop != nil && stop() {
				break
			}
			if err := z.RedoHomework(hw); err != nil {
				cb(hw.Name, 100, "重做重置失败："+err.Error())
				return err
			}
			// 清掉该作业旧错题，重做后重新记录。
			if s.mistakeStore != nil {
				s.mistakeStore.ClearForHomework(hw.Key)
			}
		}
		if preview != nil {
			z.SetPreview(preview)
		}
		return z.DoHomeworkItems(zhsItems, cb, stop)
	}

	s.VerifyFn = func() []map[string]interface{} {
		out := []map[string]interface{}{}
		for _, p := range s.profiles.List() {
			slug := p[0]
			out = append(out, core.M("slug", slug, "name", p[1],
				"zhs", zhsOf(slug).VerifyLogin(),
				"icve", icveOf(slug).VerifyLogin(),
				"chaoxing", cxPlain(slug).VerifyLogin()))
		}
		return out
	}

	s.LoginStartFn = func(plat, slug string) (string, string, error) {
		if !core.ValidSlug(slug) {
			return "", "", noAccountErr
		}
		if plat == "chaoxing" {
			sess, err := platform.StartCxQR(slug, stateOf(slug))
			if err != nil {
				return "", "", err
			}
			return sess.ID, sess.QR, nil
		}
		if plat == "icve" {
			sess, err := platform.StartIcveQR(slug, stateOf(slug))
			if err != nil {
				return "", "", err
			}
			return sess.ID, sess.QRText, nil
		}
		sess, err := zhsOf(slug).StartQR(slug)
		if err != nil {
			return "", "", err
		}
		return sess.ID, sess.QR, nil
	}

	s.LoginPollFn = func(plat, id string) map[string]interface{} {
		// PollQR 按 id 前缀统一分发（CXQ=学习通，Q=智慧树）
		if sess := platform.PollQR(id); sess != nil {
			m := core.M("id", sess.ID, "slug", sess.Slug, "platform", sess.Platform,
				"qr", sess.QR, "state", sess.State, "message", sess.Message)
			// 学习通双因子：把二次校验跳转地址透给前端（need2fa 状态）。
			if sess.Platform == "chaoxing" {
				if cq := platform.PollCxQR(id); cq != nil && cq.TwoFactorURL != "" {
					m["twoFactorUrl"] = cq.TwoFactorURL
				}
			}
			return m
		}
		return nil
	}

	s.LoginPwdFn = func(plat, slug, user, pass string) (bool, string) {
		if !core.ValidSlug(slug) {
			return false, "请先在「平台登录」页新建账号"
		}
		if plat == "icve" {
			return platform.LoginIcvePassword(slug, user, pass, stateOf(slug))
		}
		return platform.LoginPassword(slug, user, pass, stateOf(slug))
	}
	s.SaveTokenFn = func(slug, token string) error {
		if !core.ValidSlug(slug) {
			return noAccountErr
		}
		return platform.SaveToken(slug, token, stateOf(slug))
	}
	// 学习通课堂签到：活动扫描与二维码模拟扫码提交。
	s.SigninActivitiesFn = func(account, courseID string) ([]platform.CxSigninActivity, []string, error) {
		slug := s.resolveAccount(account)
		if slug == "" {
			return nil, nil, noAccountErr
		}
		return cxPlain(slug).SigninActivities(courseID)
	}
	s.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		slug := s.resolveAccount(account)
		if slug == "" {
			return platform.CxSignResult{}, noAccountErr
		}
		return cxPlain(slug).SubmitQRSign(req)
	}
	s.CxVerifyFn = func(account string) string {
		slug := s.resolveAccount(account)
		if slug == "" {
			return "NONE"
		}
		return cxPlain(slug).VerifyLogin()
	}

	// 计划任务：dispatcher 把规则 payload 投递到任务队列（对齐 Java Scheduler→TaskQueue）。
	s.scheduler = module.NewScheduler(filepath.Join(s.webDataDir, "schedules.json"),
		func(action string, payload map[string]interface{}) {
			name := core.JStr(payload, "name")
			if name == "" {
				name = "计划任务"
			}
			acc := core.JStr(payload, "account")
			plat := core.JStr(payload, "platform")
			courseKey := core.JStr(payload, "courseKey")
			// 计划表单只存 courseKey/courseName，而 runTask 用 keys/items。
			// 这里补齐，避免刷课刷全部、做作业空跑。
			switch action {
			case "brush":
				if len(core.JArr(payload["keys"])) == 0 && courseKey != "" {
					payload["keys"] = []interface{}{courseKey}
				}
			case "doHomework":
				if len(core.JArr(payload["keys"])) == 0 && s.HomeworkFn != nil {
					// 现场扫该账号作业，按所选课程过滤；扫不到匹配则保持空 keys（runTask 会明确报"未找到"而非静默成功）。
					all := s.HomeworkFn(plat, acc)
					matched := []core.HomeworkItem{}
					for _, hw := range all {
						if courseKey == "" || hw.Extra["courseId"] == courseKey || hw.Extra["courseKey"] == courseKey ||
							(core.JStr(payload, "courseName") != "" && strings.Contains(hw.Course, core.JStr(payload, "courseName"))) {
							matched = append(matched, hw)
						}
					}
					keys := make([]interface{}, 0, len(matched))
					items := make([]interface{}, 0, len(matched))
					for _, hw := range matched {
						keys = append(keys, hw.Key)
						items = append(items, core.M("key", hw.Key, "name", hw.Name, "course", hw.Course,
							"state", hw.State, "platform", hw.Platform, "extra", hw.Extra))
					}
					payload["keys"] = keys
					payload["items"] = items
				}
			}
			t := s.queue.Submit(name, action, acc, func(t *core.Task, cb func(string, float64, string)) error {
				return s.runTask(t, action, payload, cb)
			})
			t.SetPayload(payload)
		})
	// 登录态后台扫描（3 分钟）+ 真实态覆盖（对齐 Java LoginStateScanner）。
	s.loginScanner = module.NewLoginScanner(s.root, func() []map[string]interface{} {
		if s.VerifyFn == nil {
			return []map[string]interface{}{}
		}
		return s.VerifyFn()
	})
	// 重启续跑：Wire 完成后注入执行体，把恢复出来的任务重新入队。
	// action 从保存的 payload 里取（提交时 d["action"] 即动作名）。
	if n := s.prepareQueuedTasks(); n > 0 {
		s.log("info", fmt.Sprintf("已清理 %d 个重复排队任务", n))
	}
	if n := s.queue.Resume(func(t *core.Task, payload map[string]interface{}, cb func(string, float64, string)) error {
		action := core.JStr(payload, "action")
		if action == "" {
			action = t.Action
		}
		s.log("info", fmt.Sprintf("续跑任务 %s（%s）", t.ID, action))
		return s.runTask(t, action, payload, cb)
	}); n > 0 {
		s.log("info", fmt.Sprintf("服务重启，已恢复 %d 个未完成任务继续运行", n))
	}
}

// sleepHomeworkPace 模拟真人读题/作答耗时（0.7~1.4 秒基础 + 每题 0.12~0.22 秒，单份上限约 7 秒）。
// 可被任务取消信号随时打断；作业提交严格在主流程中逐份执行。
func sleepHomeworkPace(stop func() bool, questions int) bool {
	if questions < 1 {
		questions = 1
	}
	perQ := time.Duration(120+rand.Intn(100)) * time.Millisecond
	extra := time.Duration(questions) * perQ
	if extra > 6*time.Second {
		extra = 6 * time.Second
	}
	total := time.Duration(700+rand.Intn(700))*time.Millisecond + extra
	deadline := time.Now().Add(total)
	for {
		if stop != nil && stop() {
			return false
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return true
		}
		step := 200 * time.Millisecond
		if rem < step {
			step = rem
		}
		time.Sleep(step)
	}
}
