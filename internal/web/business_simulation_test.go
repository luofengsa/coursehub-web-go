// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"coursehub/internal/core"
	"coursehub/internal/web/module"
)

// 本文件是纯合成业务演练：全部使用临时数据根、占位账号、占位课程/作业和 fake 平台函数，
// 不读取现有 profiles/web-data，不访问外网，也不调用任何真实账号或真实平台接口。

func bsimRequest(t *testing.T, srv *Server, method, path string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	var r *http.Request
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = httptest.NewRequest(method, "http://127.0.0.1:8090"+path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://127.0.0.1:8090")
	} else {
		r = httptest.NewRequest(method, "http://127.0.0.1:8090"+path, nil)
	}
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	out := map[string]interface{}{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func bsimWaitTask(t *testing.T, srv *Server, id string) map[string]interface{} {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m := srv.queue.Get(id)
		if m != nil {
			switch m["status"] {
			case "done", "failed", "cancelled":
				return m
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("合成任务 %s 未在超时内进入终态：%#v", id, srv.queue.Get(id))
	return nil
}

func bsimTaskLogs(t *testing.T, srv *Server, id string) []map[string]interface{} {
	t.Helper()
	code, out := bsimRequest(t, srv, "GET", "/api/tasks/logs?id="+id, nil)
	if code != 200 {
		t.Fatalf("logs status=%d body=%v", code, out)
	}
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("logs not ok: %v", out)
	}
	rows := []map[string]interface{}{}
	for _, raw := range core.JArr(out["logs"]) {
		rows = append(rows, core.JObj(raw))
	}
	return rows
}

func bsimLogText(logs []map[string]interface{}) string {
	var sb strings.Builder
	for _, l := range logs {
		sb.WriteString(core.JStr(l, "message"))
		sb.WriteByte('\n')
	}
	return sb.String()
}

func bsimSubmit(t *testing.T, srv *Server, payload map[string]interface{}) string {
	t.Helper()
	code, out := bsimRequest(t, srv, "POST", "/api/tasks/submit", payload)
	if code != 200 || out["ok"] != true {
		t.Fatalf("合成任务提交失败 code=%d body=%v payload=%v", code, out, payload)
	}
	id := core.JStr(out, "task_id")
	if id == "" {
		t.Fatalf("合成任务缺少 task_id：%v", out)
	}
	return id
}

// TestBusinessSimulationFlows 覆盖：无默认账号→创建账号→课程缓存/扫描→作业分类→刷课/作业/任务点→
// 详细日志→验证码记录与确认续跑→运行中日志→重复任务去重→取消→单条删除。
func TestBusinessSimulationFlows(t *testing.T) {
	srv := newTestServer(t)
	var captchaFail atomic.Bool
	captchaFail.Store(true)
	blockStarted := make(chan struct{})

	srv.CoursesFn = func(plat, acc string, deep bool) ([]core.CourseRow, error) {
		if plat == "zhs" {
			return []core.CourseRow{
				{Platform: "zhs", Key: "sim-ok", Name: "合成课程·正常", Status: "待刷视频 2", Total: 2, Done: 0, Extra: map[string]string{"rac": "SIM-RAC"}},
				{Platform: "zhs", Key: "sim-captcha", Name: "合成课程·验证码", Status: "待刷视频 1", Total: 1, Done: 0, Extra: map[string]string{"rac": "SIM-RAC"}},
				{Platform: "zhs", Key: "sim-block", Name: "合成课程·阻塞", Status: "待刷视频 1", Total: 1, Done: 0},
				{Platform: "zhs", Key: "sim-fail", Name: "合成课程·失败", Status: "待刷视频 1", Total: 1, Done: 0},
			}, nil
		}
		return []core.CourseRow{{Platform: plat, Key: "sim-" + plat + "-" + acc, Name: "合成课程-" + plat + "-" + acc,
			Status: "视频已完成", Total: 1, Done: 1}}, nil
	}
	srv.HomeworkFn = func(plat, acc string) []core.HomeworkItem {
		switch plat {
		case "chaoxing":
			return []core.HomeworkItem{
				{Platform: "chaoxing", Course: "合成课程A", Name: "合成老师作业", State: "未完成", Key: "cxhw:sim:1", Category: "teacher", Extra: map[string]string{"courseId": "sim"}},
				{Platform: "chaoxing", Course: "合成课程A", Name: "合成任务点误混入", State: "待完成", Key: "cx:sim:chapter:误混入", Category: "taskpoint"},
			}
		case "zhs":
			return []core.HomeworkItem{{Platform: "zhs", Course: "合成知到课程", Name: "合成知到作业", State: "未完成", Key: "zhs:100:200", Category: "teacher"}}
		default:
			return []core.HomeworkItem{{Platform: "icve", Course: "合成职教课程", Name: "合成职教课件", State: "未完成", Key: "icve-sim-1", Category: "other"}}
		}
	}
	srv.TaskPointHomeworkFn = func(account string) []core.HomeworkItem {
		return []core.HomeworkItem{{Platform: "chaoxing", Course: "合成课程A", Name: "合成章节测验", State: "待完成",
			Key: "cx:sim:chapter:章节测验", Category: "taskpoint", Extra: map[string]string{"courseId": "sim"}}}
	}
	srv.BrushFn = func(plat, acc string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		row := rows[0]
		switch row.Key {
		case "sim-captcha":
			if captchaFail.Load() {
				return fmt.Errorf("触发平台风控（code=-12：需要弹出滑块验证）")
			}
			cb(row.Name, 100, "合成刷课结束 1/1 章节")
			return nil
		case "sim-block":
			cb(row.Name, 30, "第一章进行中")
			select {
			case <-blockStarted:
			default:
				close(blockStarted)
			}
			for !task.Cancelled() {
				time.Sleep(5 * time.Millisecond)
			}
			return nil
		case "sim-fail":
			cb(row.Name, 50, "第二章未完成")
			return fmt.Errorf("合成平台拒绝")
		default:
			cb(row.Name, 50, "第一章 ✓")
			cb("完成", 100, "合成刷课结束 1/1 章节")
			return nil
		}
	}
	srv.DoHomeworkFn = func(account string, keys []string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		for i, it := range items {
			cb(it.Name, 50, "答题中")
			cb(it.Name, float64(50+i*50/len(items)), "提交成功 ✓")
		}
		if preview != nil {
			preview(core.M("title", "合成答题预览", "total", len(items), "done", len(items), "phase", "已答完，等待提交"))
		}
		return nil
	}
	srv.RedoFn = func(account string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		for _, it := range items {
			cb(it.Name, 100, "重做完成 ✓")
		}
		return nil
	}

	// 1) 全新数据根无默认账号；账号由用户创建。
	code, out := bsimRequest(t, srv, "GET", "/api/accounts", nil)
	if code != 200 || len(core.JArr(out["items"])) != 0 {
		t.Fatalf("初始账号列表应为空：code=%d out=%v", code, out)
	}
	for _, name := range []string{"sim_a", "sim_b"} {
		code, out = bsimRequest(t, srv, "POST", "/api/accounts/create", map[string]interface{}{"name": name})
		if code != 200 || out["ok"] != true || core.JStr(out, "slug") != name {
			t.Fatalf("创建合成账号 %s 失败：%d %v", name, code, out)
		}
	}
	code, out = bsimRequest(t, srv, "POST", "/api/accounts/switch", map[string]interface{}{"slug": "sim_b"})
	if code != 200 || out["ok"] != true {
		t.Fatalf("切换合成账号失败：%v", out)
	}

	// 2) 课程扫描/缓存与全账号聚合。
	code, out = bsimRequest(t, srv, "GET", "/api/courses?platform=zhs&account=sim_a&deep=1", nil)
	if code != 200 || len(core.JArr(out["courses"])) != 4 {
		t.Fatalf("课程扫描结果不符：code=%d out=%v", code, out)
	}
	if !srv.cacheStore.Has("sim_a", "courses_cache.json") {
		t.Fatal("课程扫描未写合成缓存")
	}
	code, out = bsimRequest(t, srv, "GET", "/api/courses?platform=zhs&account=sim_a&cached=1", nil)
	if code != 200 || len(core.JArr(out["courses"])) != 4 || out["cached"] != true {
		t.Fatalf("课程缓存读取不符：code=%d out=%v", code, out)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/courses?platform=all", nil)
	if code != 200 || len(core.JArr(out["courses"])) != 12 {
		t.Fatalf("全账号课程聚合应为 12（2账号×(4+1+1)）：code=%d count=%d", code, len(core.JArr(out["courses"])))
	}

	// 3) 任务点独立接口/缓存 + 作业分类拆分。
	code, out = bsimRequest(t, srv, "GET", "/api/course/taskpoints?account=sim_a", nil)
	if code != 200 || len(core.JArr(out["items"])) != 1 {
		t.Fatalf("任务点扫描不符：code=%d out=%v", code, out)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/course/taskpoints?account=sim_a&cached=1", nil)
	if code != 200 || len(core.JArr(out["items"])) != 1 {
		t.Fatalf("任务点缓存不符：code=%d out=%v", code, out)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/homework?platform=chaoxing&account=sim_a", nil)
	hw := core.JArr(out["items"])
	if code != 200 || len(hw) != 1 || core.JStr(core.JObj(hw[0]), "key") != "cxhw:sim:1" {
		t.Fatalf("作业页应只含老师作业并过滤任务点：code=%d items=%v", code, hw)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/homework?platform=icve&account=sim_a", nil)
	if code != 200 || len(core.JArr(out["items"])) != 1 || core.JStr(core.JObj(core.JArr(out["items"])[0]), "category") != "other" {
		t.Fatalf("其他内容作业分类不符：%v", out)
	}

	// 4) 刷课成功：任务、进度、详细日志、logCount 全链路。
	okID := bsimSubmit(t, srv, map[string]interface{}{"action": "brush", "name": "演练正常刷课", "platform": "zhs", "account": "sim_a", "keys": []string{"sim-ok"}})
	doneTask := bsimWaitTask(t, srv, okID)
	if doneTask["status"] != "done" || doneTask["progress"] != 100 {
		t.Fatalf("正常刷课结果不符：%v", doneTask)
	}
	okLogs := bsimTaskLogs(t, srv, okID)
	okText := bsimLogText(okLogs)
	for _, want := range []string{"提交刷课", "演练正常刷课", "开始执行任务", "合成课程·正常", "第一章 ✓", "合成刷课结束", "任务执行完成"} {
		if !strings.Contains(okText, want) {
			t.Fatalf("成功刷课详细日志缺少 %q：\n%s", want, okText)
		}
	}
	code, out = bsimRequest(t, srv, "GET", "/api/tasks", nil)
	if code != 200 || len(core.JArr(out["items"])) != 1 {
		t.Fatalf("任务列表不符：%v", out)
	}
	if _, hasLogs := core.JObj(core.JArr(out["items"])[0])["logs"]; hasLogs || core.JNum(core.JObj(core.JArr(out["items"])[0]), "logCount", 0) < 5 {
		t.Fatalf("列表应只带 logCount、不带完整 logs：%v", core.JArr(out["items"])[0])
	}

	// 5) 刷课失败：日志保留失败原因与未完成步骤，任务态 failed。
	failID := bsimSubmit(t, srv, map[string]interface{}{"action": "brush", "name": "演练失败刷课", "platform": "zhs", "account": "sim_a", "keys": []string{"sim-fail"}})
	failTask := bsimWaitTask(t, srv, failID)
	if failTask["status"] != "failed" {
		t.Fatalf("失败任务结果不符：%v", failTask)
	}
	failLogs := bsimTaskLogs(t, srv, failID)
	failText := bsimLogText(failLogs)
	for _, want := range []string{"第二章未完成", "合成平台拒绝"} {
		if !strings.Contains(failText, want) {
			t.Fatalf("失败任务详细日志缺少 %q：\n%s", want, failText)
		}
	}
	if last := failLogs[len(failLogs)-1]; core.JStr(last, "level") != "err" {
		t.Fatalf("失败终态日志级别应为 err：%v", last)
	}

	// 6) 老师作业 + 任务点作业提交链路。
	hwID := bsimSubmit(t, srv, map[string]interface{}{
		"action": "doHomework", "name": "演练老师作业", "platform": "chaoxing", "account": "sim_a",
		"keys":  []interface{}{"cxhw:sim:1"},
		"items": []interface{}{core.M("key", "cxhw:sim:1", "name", "合成老师作业", "course", "合成课程A", "state", "未完成", "platform", "chaoxing")},
	})
	hwTask := bsimWaitTask(t, srv, hwID)
	if hwTask["status"] != "done" {
		t.Fatalf("老师作业任务失败：%v", hwTask)
	}
	if txt := bsimLogText(bsimTaskLogs(t, srv, hwID)); !strings.Contains(txt, "提交成功 ✓") || !strings.Contains(txt, "合成老师作业") {
		t.Fatalf("老师作业日志缺少提交详情：\n%s", txt)
	}
	tpID := bsimSubmit(t, srv, map[string]interface{}{
		"action": "doTaskPointHomework", "name": "演练任务点作业", "platform": "chaoxing", "account": "sim_a",
		"keys":  []interface{}{"cx:sim:chapter:章节测验"},
		"items": []interface{}{core.M("key", "cx:sim:chapter:章节测验", "name", "合成章节测验", "course", "合成课程A", "state", "待完成", "platform", "chaoxing", "extra", core.M("courseId", "sim"))},
	})
	tpTask := bsimWaitTask(t, srv, tpID)
	if tpTask["status"] != "done" {
		t.Fatalf("任务点作业任务失败：%v", tpTask)
	}
	if txt := bsimLogText(bsimTaskLogs(t, srv, tpID)); !strings.Contains(txt, "提交成功 ✓") || !strings.Contains(txt, "合成章节测验") {
		t.Fatalf("任务点作业日志缺少提交详情：\n%s", txt)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/course/taskpoints?account=sim_a&cached=1", nil)
	if code != 200 || len(core.JArr(out["items"])) != 1 {
		t.Fatalf("任务点答题后缓存刷新链路异常：%v", out)
	}

	// 7) 验证码链路：刷课失败记录 -> 人工确认 -> 自动重提原 payload -> 成功 -> 记录 resolved。
	capID := bsimSubmit(t, srv, map[string]interface{}{"action": "brush", "name": "演练验证码刷课", "platform": "zhs", "account": "sim_a", "keys": []string{"sim-captcha"}})
	capTask := bsimWaitTask(t, srv, capID)
	if capTask["status"] != "failed" {
		t.Fatalf("验证码拦截任务应为 failed：%v", capTask)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/captchas", nil)
	pending := core.JArr(out["items"])
	if code != 200 || core.JNum(out, "pending", 0) != 1 || len(pending) != 1 {
		t.Fatalf("验证码待处理记录不符：code=%d out=%v", code, out)
	}
	capItem := core.JObj(pending[0])
	if core.JStr(capItem, "account") != "sim_a" || core.JStr(capItem, "rac") != "SIM-RAC" || core.JStr(capItem, "platform") != "zhs" {
		t.Fatalf("验证码记录字段不符：%v", capItem)
	}
	captchaFail.Store(false)
	code, out = bsimRequest(t, srv, "POST", "/api/captcha/confirm", map[string]interface{}{"id": core.JStr(capItem, "id")})
	if code != 200 || out["ok"] != true || core.JStr(out, "task_id") == "" {
		t.Fatalf("确认验证码后应重新入队：code=%d out=%v", code, out)
	}
	resumed := bsimWaitTask(t, srv, core.JStr(out, "task_id"))
	if resumed["status"] != "done" {
		t.Fatalf("验证码确认后的续跑任务应成功：%v", resumed)
	}
	if txt := bsimLogText(bsimTaskLogs(t, srv, core.JStr(out, "task_id"))); !strings.Contains(txt, "合成刷课结束") {
		t.Fatalf("续跑任务日志缺少成功记录：\n%s", txt)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/captchas", nil)
	if core.JNum(out, "pending", 0) != 0 || len(core.JArr(out["items"])) != 1 || core.JBool(core.JObj(core.JArr(out["items"])[0])["resolved"]) != true {
		t.Fatalf("验证码记录应 resolved 且 pending=0：%v", out)
	}

	// 8) 运行中重复提交去重、取消、运行日志保留、单条删除。
	blockPayload := map[string]interface{}{"action": "brush", "name": "演练阻塞刷课", "platform": "zhs", "account": "sim_a", "keys": []string{"sim-block"}}
	blockID := bsimSubmit(t, srv, blockPayload)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if m := srv.queue.Get(blockID); m != nil && m["status"] == "running" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case <-blockStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("阻塞刷课未开始回调进度")
	}
	if m := srv.queue.Get(blockID); m == nil || m["status"] != "running" {
		t.Fatalf("阻塞任务未进入 running：%v", m)
	}
	if dupID := bsimSubmit(t, srv, blockPayload); dupID != blockID {
		t.Fatalf("相同任务应复用 ID：got=%s want=%s", dupID, blockID)
	}
	// 运行中可读详细日志，且带进度。
	runLogs := bsimTaskLogs(t, srv, blockID)
	if !strings.Contains(bsimLogText(runLogs), "第一章进行中") {
		t.Fatalf("运行中日志缺少进度详情：%v", runLogs)
	}
	code, out = bsimRequest(t, srv, "POST", "/api/tasks/cancel", map[string]interface{}{"id": blockID})
	if code != 200 || out["ok"] != true {
		t.Fatalf("取消任务失败：%v", out)
	}
	cancelled := bsimWaitTask(t, srv, blockID)
	if cancelled["status"] != "cancelled" {
		t.Fatalf("取消后状态应为 cancelled：%v", cancelled)
	}
	if txt := bsimLogText(bsimTaskLogs(t, srv, blockID)); !strings.Contains(txt, "用户取消任务") {
		t.Fatalf("取消日志缺失：\n%s", txt)
	}
	// 单条删除只删除目标任务及日志。
	before := len(core.JArr(func() []interface{} {
		_, o := bsimRequest(t, srv, "GET", "/api/tasks", nil)
		return core.JArr(o["items"])
	}()))
	code, out = bsimRequest(t, srv, "POST", "/api/tasks/delete", map[string]interface{}{"id": blockID})
	if code != 200 || out["ok"] != true {
		t.Fatalf("单条删除失败：%v", out)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/tasks/logs?id="+blockID, nil)
	if code == 200 && out["ok"] == true {
		t.Fatalf("删除后日志仍可读取：%v", out)
	}
	_, out = bsimRequest(t, srv, "GET", "/api/tasks", nil)
	if after := len(core.JArr(out["items"])); after != before-1 {
		t.Fatalf("单条删除影响数量不符 before=%d after=%d", before, after)
	}
}

// TestBusinessSimulationOperations 覆盖：验证状态同步、手动题库、代理配置、计划任务 CRUD、
// 日志与配置/更新日志/健康检查等非执行类业务链路，同样全部为合成数据。
func TestBusinessSimulationOperations(t *testing.T) {
	srv := newTestServer(t)
	// 计划任务需要 Wire 才有的 scheduler，这里用 no-op 分发器构造隔离实例。
	srv.scheduler = module.NewScheduler(filepath.Join(srv.webDataDir, "schedules.json"), func(string, map[string]interface{}) {})
	t.Cleanup(srv.scheduler.Close)

	code, out := bsimRequest(t, srv, "GET", "/api/health", nil)
	if code != 200 || out["ok"] != true || core.JStr(out, "version") == "" {
		t.Fatalf("health 失败：%d %v", code, out)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/changelog", nil)
	if code != 200 || len(core.JArr(out["items"])) == 0 {
		t.Fatalf("changelog 失败：%d %v", code, out)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/config", nil)
	if code != 200 || len(core.JArr(out["items"])) == 0 {
		t.Fatalf("config 读取失败：%d %v", code, out)
	}
	code, out = bsimRequest(t, srv, "POST", "/api/config/save", map[string]interface{}{
		"items": []interface{}{core.M("section", "plats", "key", "chaoxing_jobs", "value", "3")},
	})
	if code != 200 || out["ok"] != true || srv.queue.PlatformConcurrency()["chaoxing"] != 3 {
		t.Fatalf("配置热更新失败：%v", out)
	}

	// 账号验证三态与叠加缓存一致（合成 VerifyFn，无真实探测）。
	_, created := bsimRequest(t, srv, "POST", "/api/accounts/create", map[string]interface{}{"name": "ops_acc"})
	if created["ok"] != true {
		t.Fatalf("创建合成账号失败：%v", created)
	}
	var zhsState atomic.Value
	zhsState.Store("VALID")
	srv.VerifyFn = func() []map[string]interface{} {
		return []map[string]interface{}{{"slug": "ops_acc", "name": "ops_acc", "zhs": zhsState.Load().(string), "icve": "NONE", "chaoxing": "VALID"}}
	}
	srv.loginScanner = module.NewLoginScanner(srv.root, srv.VerifyFn)
	t.Cleanup(srv.loginScanner.Close)
	code, out = bsimRequest(t, srv, "GET", "/api/accounts", nil)
	if code != 200 || core.JStr(core.JObj(core.JArr(out["items"])[0]), "zhs") != "VALID" {
		t.Fatalf("验证初始覆盖缓存失败：%v", out)
	}
	zhsState.Store("EXPIRED")
	code, out = bsimRequest(t, srv, "GET", "/api/accounts/verify", nil)
	if code != 200 || core.JStr(core.JObj(core.JArr(out["items"])[0]), "zhs") != "EXPIRED" {
		t.Fatalf("显式验证应强制探测新状态：%v", out)
	}
	_, out = bsimRequest(t, srv, "GET", "/api/accounts", nil)
	if core.JStr(core.JObj(core.JArr(out["items"])[0]), "zhs") != "EXPIRED" {
		t.Fatalf("验证后账号列表叠加缓存未同步：%v", out)
	}
	code, out = bsimRequest(t, srv, "GET", "/api/status?account=ops_acc", nil)
	if code != 200 || out["logged_in"] == nil {
		t.Fatalf("status 接口异常：%d %v", code, out)
	}

	// 手动题库保存/读取联动。
	code, out = bsimRequest(t, srv, "POST", "/api/manual-answers/save", map[string]interface{}{"title": "合成题目一加一等于几", "answer": "2"})
	if code != 200 || out["ok"] != true {
		t.Fatalf("手动题库保存失败：%v", out)
	}
	_, out = bsimRequest(t, srv, "GET", "/api/manual-answers", nil)
	if got := core.JStr(core.JObj(out["answers"]), "合成题目一加一等于几"); got != "2" {
		t.Fatalf("手动题库读取不符：%v", out)
	}

	// 代理池只做本地 CRUD/策略，不触发真实健康检查。
	code, out = bsimRequest(t, srv, "POST", "/api/proxies/add", map[string]interface{}{"address": "198.51.100.10:8080"})
	if code != 200 || out["ok"] != true {
		t.Fatalf("代理添加失败：%v", out)
	}
	code, out = bsimRequest(t, srv, "POST", "/api/proxies/import", map[string]interface{}{"text": "198.51.100.11:3128\n198.51.100.12:80"})
	if code != 200 || out["ok"] != true || core.JNum(out, "added", 0) != 2 {
		t.Fatalf("代理导入失败：%v", out)
	}
	code, out = bsimRequest(t, srv, "POST", "/api/proxies/strategy", map[string]interface{}{"strategy": "least-used"})
	if code != 200 || out["ok"] != true || core.JStr(out, "strategy") != "least-used" {
		t.Fatalf("代理策略切换失败：%v", out)
	}
	_, out = bsimRequest(t, srv, "GET", "/api/proxies", nil)
	if len(core.JArr(out["items"])) != 3 || core.JNum(core.JObj(out["stats"]), "total", 0) != 3 {
		t.Fatalf("代理池列表统计不符：%v", out)
	}

	// 计划任务创建/列表/切换/删除（不等待调度，不执行真实任务）。
	code, out = bsimRequest(t, srv, "POST", "/api/schedules/create", map[string]interface{}{
		"name": "合成计划", "type": "daily", "expr": "23:59", "action": "brush",
		"payload": map[string]interface{}{"platform": "zhs", "account": "ops_acc", "keys": []string{"sim-ok"}},
	})
	if code != 200 || core.JStr(out, "id") == "" {
		t.Fatalf("计划任务创建失败：%d %v", code, out)
	}
	ruleID := core.JStr(out, "id")
	_, out = bsimRequest(t, srv, "GET", "/api/schedules", nil)
	if len(core.JArr(out["items"])) != 1 {
		t.Fatalf("计划任务列表不符：%v", out)
	}
	code, out = bsimRequest(t, srv, "POST", "/api/schedules/toggle", map[string]interface{}{"id": ruleID, "enabled": false})
	if code != 200 || out["ok"] != true {
		t.Fatalf("计划任务切换失败：%v", out)
	}
	code, out = bsimRequest(t, srv, "POST", "/api/schedules/remove", map[string]interface{}{"id": ruleID})
	if code != 200 || out["ok"] != true {
		t.Fatalf("计划任务删除失败：%v", out)
	}
	_, out = bsimRequest(t, srv, "GET", "/api/schedules", nil)
	if len(core.JArr(out["items"])) != 0 {
		t.Fatalf("计划任务删除后仍存在：%v", out)
	}

	// 日志与任务动态清空范围互相隔离。
	srv.logStore.Add("ok", "合成业务动态", "ops_acc", "zhs", "homework")
	code, out = bsimRequest(t, srv, "POST", "/api/logs/clear", map[string]interface{}{"scope": "activity"})
	if code != 200 || out["ok"] != true {
		t.Fatalf("清空任务动态失败：%v", out)
	}
	_, out = bsimRequest(t, srv, "GET", "/api/logs/activity", nil)
	if len(core.JArr(out["items"])) != 0 {
		t.Fatalf("任务动态清空失败：%v", out)
	}
}

// TestBusinessSimulationCaptchaRetryAndRedoRecorded 验证：确认续跑失败不会消耗验证码记录；
// 重做作业路径遇到验证码也会进入验证码清单，而不是静默丢失。
func TestBusinessSimulationCaptchaRetryAndRedoRecorded(t *testing.T) {
	srv := newTestServer(t)
	srv.captchaStore.AddRac("ghost_acc", "zhs", "brush", "合成失败续跑",
		"触发平台风控（code=-12：需要弹出滑块验证）", "RAC-SIM", map[string]interface{}{
			"action": "brush", "platform": "zhs", "name": "合成失败续跑",
		})
	items := srv.captchaStore.List()
	if len(items) != 1 {
		t.Fatalf("synthetic captcha setup failed: %v", items)
	}
	id := items[0].ID
	// 临时数据根没有账号，payload 也没带 account，submitTask 会失败；记录必须保持待处理。
	if _, err := srv.confirmCaptcha(id); err == nil {
		t.Fatal("没有账号时确认续跑应失败")
	}
	if got, ok := srv.captchaStore.Get(id); !ok || got.Resolved {
		t.Fatalf("确认续跑失败后验证码记录不应被标记已处理：%+v ok=%v", got, ok)
	}

	if _, err := srv.profiles.Create("sim_redo"); err != nil {
		t.Fatal(err)
	}
	// 修正环境后同一条记录可再次确认并成功续跑。
	srv.CoursesFn = func(plat, acc string, deep bool) ([]core.CourseRow, error) {
		return []core.CourseRow{{Platform: "zhs", Key: "sim-retry", Name: "合成重试课程", Status: "待刷视频 1", Total: 1}}, nil
	}
	srv.BrushFn = func(plat, acc string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		cb(rows[0].Name, 100, "重试成功 ✓")
		return nil
	}
	retryID, err := srv.confirmCaptcha(id)
	if err != nil || retryID == "" {
		t.Fatalf("恢复待处理状态后再次确认应成功：id=%q err=%v", retryID, err)
	}
	if got, ok := srv.captchaStore.Get(id); !ok || !got.Resolved {
		t.Fatalf("成功续跑后验证码记录应为已处理：%+v ok=%v", got, ok)
	}
	if retryTask := bsimWaitTask(t, srv, retryID); retryTask["status"] != "done" {
		t.Fatalf("验证码重试续跑任务应成功：%v", retryTask)
	}

	srv.RedoFn = func(account string, items []core.HomeworkItem, cb func(string, float64, string), preview func(map[string]interface{}), stop func() bool) error {
		cb("合成重做作业", 50, "重置中")
		return fmt.Errorf("触发平台风控（code=-12：需要弹出滑块验证）")
	}
	redoID := bsimSubmit(t, srv, map[string]interface{}{
		"action": "redoHomework", "name": "演练重做作业", "platform": "zhs", "account": "sim_redo",
		"keys":  []interface{}{"zhs:100:200"},
		"items": []interface{}{core.M("key", "zhs:100:200", "name", "合成重做作业", "course", "合成知到课程", "platform", "zhs")},
	})
	redoTask := bsimWaitTask(t, srv, redoID)
	if redoTask["status"] != "failed" {
		t.Fatalf("重做遇验证码任务应失败：%v", redoTask)
	}
	found := false
	for _, it := range srv.captchaStore.List() {
		if it.Account == "sim_redo" && it.Action == "redoHomework" && !it.Resolved && it.Payload != nil {
			found = true
		}
	}
	if !found {
		t.Fatalf("redoHomework 验证码未记录或缺少 payload：%+v", srv.captchaStore.List())
	}
}

// TestBusinessSimulationBrushCourseListCaptchaRecorded 验证刷课在课程列表阶段就被 -12 拦截时，
// 同样会写入验证码清单并保留原任务 payload，而不是只让任务失败却不给恢复入口。
func TestBusinessSimulationBrushCourseListCaptchaRecorded(t *testing.T) {
	srv := newTestServer(t)
	if _, err := srv.profiles.Create("sim_scan_cap"); err != nil {
		t.Fatal(err)
	}
	srv.CoursesFn = func(plat, acc string, deep bool) ([]core.CourseRow, error) {
		return nil, fmt.Errorf("需要验证码（-12）")
	}
	srv.BrushFn = func(plat, acc string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		t.Fatal("课程读取被验证码拦截后不应继续调用 BrushFn")
		return nil
	}
	id := bsimSubmit(t, srv, map[string]interface{}{
		"action": "brush", "name": "合成课程读取验证码", "platform": "zhs", "account": "sim_scan_cap", "keys": []string{"sim-scan"},
	})
	task := bsimWaitTask(t, srv, id)
	if task["status"] != "failed" {
		t.Fatalf("课程读取验证码应使任务失败：%v", task)
	}
	logs := bsimTaskLogs(t, srv, id)
	if !strings.Contains(bsimLogText(logs), "需要验证码（-12）") {
		t.Fatalf("任务详细日志缺少验证码错误：%v", logs)
	}
	found := false
	for _, it := range srv.captchaStore.List() {
		if it.Account == "sim_scan_cap" && it.Platform == "zhs" && it.Action == "brush" && !it.Resolved && it.Payload != nil {
			found = true
		}
	}
	if !found {
		t.Fatalf("刷课课程读取验证码应进入清单且带 payload：%+v", srv.captchaStore.List())
	}
}
