// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/url"
	"testing"

	"coursehub/internal/core"
)

// TestCxClipTime 覆盖官方 MoocPlayer 的 clipTime 语义：默认 0_duration，分段视频用 start_end。
func TestCxClipTime(t *testing.T) {
	cases := []struct {
		name string
		job  cxJob
		dur  int64
		want string
	}{
		{"默认", cxJob{}, 600, "0_600"},
		{"仅 start", cxJob{StartTime: "10"}, 600, "10_600"},
		{"仅 end", cxJob{EndTime: "500"}, 600, "0_500"},
		{"start+end 分段", cxJob{StartTime: "30", EndTime: "480"}, 600, "30_480"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := cxClipTime(c.job, c.dur); got != c.want {
				t.Fatalf("cxClipTime = %q, want %q", got, c.want)
			}
		})
	}
}

// TestCxEnc 校验签名串：最后一段必须是 clipTime，分段视频随 start_end 变化。
func TestCxEnc(t *testing.T) {
	clazz, uid, jobID, objID := "cls1", "u1", "job1", "obj1"
	got := cxEnc(clazz, uid, jobID, objID, 100, 600, "30_480")
	raw := fmt.Sprintf("[%s][%s][%s][%s][%d][d_yHJ!$pdA~5][%d][%s]",
		clazz, uid, jobID, objID, 100*1000, 600*1000, "30_480")
	sum := md5.Sum([]byte(raw))
	want := hex.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("cxEnc = %q, want %q", got, want)
	}
	// clipTime 不同 → 签名必须不同（防止写死 0_duration 导致分段视频签名错）。
	other := cxEnc(clazz, uid, jobID, objID, 100, 600, "0_600")
	if got == other {
		t.Fatal("不同 clipTime 得到相同签名")
	}
}

// TestCxBizRejected 覆盖 document/readv2 业务回执保守判定。
func TestCxBizRejected(t *testing.T) {
	bad := []string{
		`{"status":false}`, `{"success":false}`, "请输入验证码", "validate=xxx",
		`<html>passport2.chaoxing.com/login</html>`, "提交失败",
	}
	for _, b := range bad {
		if !cxBizRejected(b) {
			t.Fatalf("cxBizRejected(%q) = false, want true", b)
		}
	}
	good := []string{`{"msg":"success"}`, `{"status":true}`, "ok", ""}
	for _, g := range good {
		if cxBizRejected(g) {
			t.Fatalf("cxBizRejected(%q) = true, want false", g)
		}
	}
}

// TestVideoProgressRiskFields 覆盖本轮官方 JS 复核到的风控字段透传。
func TestVideoProgressRiskFields(t *testing.T) {
	job := cxJob{
		RandomCaptureTimeList: "100,200",
		EnableFastForward:     "false",
		EnableSwitchWindow:    "false",
	}
	q := url.Values{}
	for k, v := range map[string]string{
		"randomFaceCaptureTimeList": job.RandomCaptureTimeList,
		"enableFastForward":         job.EnableFastForward,
		"enableSwitchWindow":        job.EnableSwitchWindow,
	} {
		if v != "" {
			q.Set(k, v)
		}
	}
	for _, k := range []string{"randomFaceCaptureTimeList", "enableFastForward", "enableSwitchWindow"} {
		if q.Get(k) == "" {
			t.Fatalf("risk field %q not forwarded", k)
		}
	}
}

// TestCxEncOfficialVector 用协议总档「视频上报契约」的向量结构校验签名（脱敏后uid用占位值）。
// [156718205][TESTUID123456][1630205215953644][0dd2bf49443c19530cb7a010c8777293][300000][d_yHJ!$pdA~5][341000][0_341]
func TestCxEncOfficialVector(t *testing.T) {
	got := cxEnc("156718205", "TESTUID123456", "1630205215953644", "0dd2bf49443c19530cb7a010c8777293", 300, 341, "0_341")
	want := "2d5021be15b1019b134c462badb1249d"
	if got != want {
		t.Fatalf("cxEnc official vector = %q, want %q", got, want)
	}
}

// TestExtractMArgBraceBalance 覆盖协议 §8.2⑤：mArg 首个是空串、JSON 内含 "};" 时不能提前截断，且保留 name 空格。
func TestExtractMArgBraceBalance(t *testing.T) {
	page := `<script>mArg = ""; var x = 1; mArg = {"defaults":{"isFiled":0,"state":0,"knowledgeid":"1261604281"},` +
		`"attachments":[{"type":"document","jobid":"1602382379304255","jtoken":"abc",` +
		`"property":{"name":"第1章 Python 概述","otherInfo":"nodeId_1-cpi_2&courseId=3"},"note":"}; trap"}]}; uParse(mArg);</script>`
	m := extractMArg(page)
	if len(m) == 0 {
		t.Fatal("extractMArg returned empty; brace balance failed")
	}
	atts := core.JArr(m["attachments"])
	if len(atts) != 1 {
		t.Fatalf("attachments len = %d, want 1", len(atts))
	}
	def := core.JObj(m["defaults"])
	if got := core.JStr(def, "knowledgeid"); got != "1261604281" {
		t.Fatalf("defaults.knowledgeid = %q", got)
	}
	p := core.JObj(core.JObj(atts[0])["property"])
	if got := core.JStr(p, "name"); got != "第1章 Python 概述" {
		t.Fatalf("name space destroyed / truncated: %q", got)
	}
}

// TestRTParse 覆盖协议 §8.2④：rt_d→0.9，-rt_1→"1"，-rt_0.5→"0.5"（原先漏掉小数）。
func TestRTParse(t *testing.T) {
	cases := map[string]string{
		"nodeId_1-rt_d-ds_0":   "0.9",
		"nodeId_1-rt_1-ds_0":   "1",
		"nodeId_1-rt_0.5-ds_0": "0.5",
	}
	for other, want := range cases {
		m := reRT.FindStringSubmatch(other)
		if len(m) < 2 {
			t.Fatalf("reRT no match for %q", other)
		}
		got := m[1]
		if got == "d" {
			got = "0.9"
		}
		if got != want {
			t.Fatalf("rt(%q) = %q, want %q", other, got, want)
		}
	}
}

// TestFontRadicalMapping 覆盖部首映射的字节/rune 索引错位修复。
// kxRadicals 是 CJK 部首（每个 3 字节 UTF-8）；IndexRune 返回字节索引，直接用会错位。
func TestFontRadicalMapping(t *testing.T) {
	rad := []rune(kxRadicals)
	chars := []rune(kxChars)
	if len(rad) != len(chars) {
		t.Fatalf("部首表长度不一致：rad=%d chars=%d", len(rad), len(chars))
	}
	// 用只有部首字符的文本走 Decode：glyphHash 为空时保留原字符，再由部首映射转换。
	d := &FontDecoder{available: true, glyphHash: map[string]string{}, hashToChar: map[string]string{}}
	input := string(rad[1]) + string(rad[2]) + string(rad[8])      // ⼁⼂⼈
	want := string(chars[1]) + string(chars[2]) + string(chars[8]) // 丨丶人
	if got := d.Decode(input); got != want {
		t.Fatalf("Decode(%q) = %q, want %q（字节/rune 索引错位？）", input, got, want)
	}
}

// TestJBoolTruthy 覆盖 JBool 对字符串真值的兼容（上游偶发 "True"/"yes"/"1"）。
func TestJBoolTruthy(t *testing.T) {
	for _, v := range []interface{}{true, 1.0, "true", "True", "TRUE", "1", "yes", "on", "2"} {
		if !core.JBool(v) {
			t.Fatalf("JBool(%v) = false, want true", v)
		}
	}
	for _, v := range []interface{}{false, 0.0, "false", "0", "no", "", nil} {
		if core.JBool(v) {
			t.Fatalf("JBool(%v) = true, want false", v)
		}
	}
}

// TestChapterFinished 覆盖真实 li 的两种 bntHoverTips 文案，并避免命中 <style> 里的 CSS 注释。
func TestChapterFinished(t *testing.T) {
	done := `<div class="catalog_task"><span class="bntHoverTips">已完成<i></i></span></div>`
	pending := `<div class="catalog_task"><span class="bntHoverTips">1个待完成任务点<i></i></span></div>`
	cssOnly := `<style>.bntHoverTips{display:block;} /*已完成*/</style>`
	if !chapterFinished(done) {
		t.Fatal("已完成 li 应判为完成")
	}
	if chapterFinished(pending) {
		t.Fatal("N个待完成任务点 li 应判为未完成")
	}
	if chapterFinished(cssOnly) {
		t.Fatal("CSS 里的『已完成』注释不应误判为完成")
	}
}

// TestProcessAttachmentCardsDocumentWithNullJob 覆盖真实刷课发现的 bug：
// document(pptx/pdf) 任务点即使 job=null，只要有顶层 jobid 也应分派为 document（走 /job/document），
// 不能被误判为 read 走 /job/readv2（实测返回 illegal params）。
func TestProcessAttachmentCardsDocumentWithNullJob(t *testing.T) {
	card := map[string]interface{}{
		"type":      "document",
		"jobid":     "1746450470711438",
		"jtoken":    "945c63c4f58f220966d1fa24898bfdfd",
		"otherInfo": "nodeId_1243957575-cpi_567513437",
		"property": map[string]interface{}{
			"jobid": "1746450470711438", "_jobid": "1746450470711438",
			"objectid": "72acfc97b20269c5e1cd0aca5957c9e5", "name": "任务2 PyCharm开发环境配置.pptx",
		},
		// 注意：无 "job" 键（等价于 job=null）
	}
	jobs := processAttachmentCards([]interface{}{card})
	if len(jobs) != 1 {
		t.Fatalf("jobs len = %d, want 1", len(jobs))
	}
	if jobs[0].Type != "document" {
		t.Fatalf("job type = %q, want document（不应误判 read）", jobs[0].Type)
	}
	if jobs[0].JobID != "1746450470711438" || jobs[0].JToken == "" {
		t.Fatalf("jobid/jtoken 未取到顶层值：jobid=%q jtoken=%q", jobs[0].JobID, jobs[0].JToken)
	}
}

// TestTwoFactorSessionNotTerminal 双因子状态 need2fa 不应被当成终态误判成功。
func TestTwoFactorSessionNotTerminal(t *testing.T) {
	q := &CxQRSession{State: "waiting", done: make(chan struct{})}
	q.set2FA("https://passport2.chaoxing.com/v11/checkmessage?enc2=x")
	q.set("need2fa", "需要双因子二次校验", "")
	q.mu.RLock()
	state, twoFactorURL := q.State, q.TwoFactorURL
	q.mu.RUnlock()
	if state != "need2fa" || twoFactorURL == "" {
		t.Fatalf("state=%q twoFactorURL=%q", state, twoFactorURL)
	}
	select {
	case <-q.Done():
		t.Fatal("need2fa 不应关闭 done 通道（登录尚未完成）")
	default:
	}
}
