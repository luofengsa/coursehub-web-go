// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"coursehub/internal/core"
)

func TestParseCxSignQRFormats(t *testing.T) {
	cases := []struct {
		name, raw, aid, enc, course, source, code string
		wantErr                                   bool
	}{
		{"native", "SIGNIN:activeId=269000001&uid=9988&enc=ENC123-suffix", "269000001", "ENC123", "", "native", "", false},
		{"native with course", "SIGNIN:activeId=269000001&uid=9988&courseId=course9&enc=ENC456-2", "269000001", "ENC456", "course9", "native", "", false},
		{"native upper and c code", "SIGNIN:AID=269000005&UID=9988&C=CODE9&ENC=ENCUA-2", "269000005", "ENCUA", "", "native", "CODE9", false},
		{"static code", "SIGNIN:id=269000006&code=STATIC2", "269000006", "", "", "native", "STATIC2", false},
		{"url", "https://example.test/sign?activeId=269000002&enc=URLENC&courseId=course8", "269000002", "URLENC", "course8", "url", "", false},
		{"kv", "activeId=269000003&enc=KVENV&courseId=course7", "269000003", "KVENV", "course7", "kv", "", false},
		{"bare enc", "BAREENC123456-2", "", "BAREENC123456-2", "", "enc", "", false},
		{"active id", "269000004", "269000004", "", "", "activeId", "", false},
		{"empty", "  ", "", "", "", "", "", true},
		{"bad aid", "SIGNIN:activeId=abc&enc=ENC123-x", "", "", "", "", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseCxSignQR(c.raw)
			if c.wantErr {
				if err == nil {
					t.Fatalf("want error, got %#v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.ActiveID != c.aid || got.Enc != c.enc || got.CourseID != c.course || got.Source != c.source || got.Code != c.code {
				t.Fatalf("got %#v", got)
			}
		})
	}
}

func TestChaoxingSigninActivitiesAndQRSignMock(t *testing.T) {
	stateDir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "chaoxing_cookies.txt"),
		[]byte("_uid=10001; UID=abc; fid=42; vc3=token3; uf=u"), 0644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	seen := map[string]url.Values{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path] = r.URL.Query()
		mu.Unlock()
		switch r.URL.Path {
		case "/v2/apis/active/student/activelist":
			if r.URL.Query().Get("courseId") != "course1" || r.URL.Query().Get("classId") != "class1" {
				http.Error(w, "bad course/class", 400)
				return
			}
			_, _ = w.Write([]byte(`{"result":1,"data":{"activeList":[
				{"id":269000001,"nameOne":"课堂二维码签到","otherId":2,"status":1,"startTime":1700000000000},
				{"id":269000099,"nameOne":"已结束","otherId":2,"status":2,"startTime":1600000000000},
				{"id":269000098,"nameOne":"非签到","otherId":9,"status":1,"startTime":1650000000000}
			]}}`))
		case "/v2/apis/sign/getAttendInfo":
			_, _ = w.Write([]byte(`{"result":1,"data":{"status":0}}`))
		case "/v2/apis/active/getPPTActiveInfo":
			_, _ = w.Write([]byte(`{"result":1,"data":{"otherId":2,"status":1,"name":"张三","locationText":"教学楼A101","locationLatitude":30.25,"locationLongitude":120.5,"attendNum":12}}`))
		case "/newsign/preSign":
			if r.URL.Query().Get("activePrimaryId") != "269000001" || r.URL.Query().Get("courseId") != "course1" || r.URL.Query().Get("uid") != "10001" {
				http.Error(w, "bad preSign", 400)
				return
			}
			_, _ = w.Write([]byte("ok"))
		case "/pptSign/analysis":
			_, _ = w.Write([]byte(`<script>var code='+'DYNCODE123';</script>`))
		case "/pptSign/analysis2":
			if r.URL.Query().Get("code") != "DYNCODE123" {
				http.Error(w, "bad code", 400)
				return
			}
			_, _ = w.Write([]byte(`{"result":1}`))
		case "/newsign/signDetail":
			switch r.URL.Query().Get("msg") {
			case "OLD":
				_, _ = w.Write([]byte(`{"isOver":0,"signCode":"NEWCODE"}`))
			case "OVER":
				_, _ = w.Write([]byte(`{"isOver":1,"signCode":"OVER"}`))
			default:
				_, _ = w.Write([]byte(`{"isOver":0,"signCode":"` + r.URL.Query().Get("msg") + `"}`))
			}
		case "/pptSign/stuSignajax":
			if r.URL.Query().Get("enc") == "EXPIRED" {
				_, _ = w.Write([]byte(`{"result":0,"msg":"二维码已过期"}`))
				return
			}
			_, _ = w.Write([]byte("success"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	oldBase, oldDelay := cxMobileBase, cxSignPreSignDelay
	cxMobileBase, cxSignPreSignDelay = ts.URL, 0
	defer func() { cxMobileBase, cxSignPreSignDelay = oldBase, oldDelay }()

	cx := NewChaoxing(stateDir)
	cx.signCoursesFn = func(bool) ([]core.CourseRow, error) {
		return []core.CourseRow{{Platform: "chaoxing", Key: "course1", Name: "测试课程", Extra: map[string]string{"clazzId": "class1"}}}, nil
	}
	acts, warnings, err := cx.SigninActivities("")
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 || len(acts) != 1 {
		t.Fatalf("acts=%#v warnings=%v", acts, warnings)
	}
	a := acts[0]
	if a.ID != "269000001" || a.OtherID != 2 || a.TypeName != "二维码签到" || a.CourseName != "测试课程" ||
		a.Signed || a.AttendStatus != 0 || a.AttendText != "待签到" {
		t.Fatalf("bad activity: %#v", a)
	}

	res, err := cx.SubmitQRSign(CxSignRequest{Raw: "SIGNIN:activeId=269000001&uid=9988&enc=ENC123-suffix"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !res.Signed || res.ActivityID != "269000001" || res.Name != "张三" {
		t.Fatalf("bad result: %#v", res)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", res.Warnings)
	}
	mu.Lock()
	sub := seen["/pptSign/stuSignajax"]
	analysis2 := seen["/pptSign/analysis2"]
	pre := seen["/newsign/preSign"]
	mu.Unlock()
	if sub.Get("enc") != "ENC123" || sub.Get("name") != "张三" || sub.Get("uid") != "10001" ||
		sub.Get("fid") != "42" || sub.Get("appType") != "15" || sub.Get("latitude") != "-1" ||
		sub.Get("courseId") != "course1" || sub.Get("validate") != "" {
		t.Fatalf("bad submit query: %v", sub)
	}
	var loc map[string]interface{}
	if err := json.Unmarshal([]byte(sub.Get("location")), &loc); err != nil {
		t.Fatalf("bad location JSON %q: %v", sub.Get("location"), err)
	}
	if loc["address"] != "教学楼A101" || loc["latitude"] != 30.25 || loc["longitude"] != 120.5 {
		t.Fatalf("bad location: %#v", loc)
	}
	if analysis2.Get("code") != "DYNCODE123" || pre.Get("appType") != "15" {
		t.Fatalf("bad presign: pre=%v analysis2=%v", pre, analysis2)
	}

	// 只提供 enc 时自动匹配唯一进行中的二维码活动。
	res2, err := cx.SubmitQRSign(CxSignRequest{Enc: "ENC456"})
	if err != nil {
		t.Fatal(err)
	}
	if !res2.OK || res2.ActivityID != "269000001" {
		t.Fatalf("auto-match failed: %#v", res2)
	}
	// 平台明确拒绝：不误报成功，保留平台消息。
	bad, err := cx.SubmitQRSign(CxSignRequest{Raw: "SIGNIN:activeId=269000001&enc=EXPIRED-2"})
	if err != nil {
		t.Fatal(err)
	}
	if bad.OK || bad.Signed || !strings.Contains(bad.Message, "二维码已过期") {
		t.Fatalf("failure should not be reported signed: %#v", bad)
	}
	// 动态二维码 code 过期：signDetail 返回新 signCode，直接拦截且不提交。
	mu.Lock()
	delete(seen, "/pptSign/stuSignajax")
	mu.Unlock()
	expired, err := cx.SubmitQRSign(CxSignRequest{Raw: "SIGNIN:aid=269000001&code=OLD&enc=ENC123-2"})
	if err != nil {
		t.Fatal(err)
	}
	if !expired.Expired || expired.OK || !strings.Contains(expired.Message, "二维码已过期") {
		t.Fatalf("expired result=%#v", expired)
	}
	mu.Lock()
	_, submitted := seen["/pptSign/stuSignajax"]
	mu.Unlock()
	if submitted {
		t.Fatal("expired QR code must not be submitted")
	}
	// 静态 code 二维码（无 enc）应正常提交 code 参数。
	staticRes, err := cx.SubmitQRSign(CxSignRequest{Raw: "SIGNIN:id=269000001&code=STATIC2"})
	if err != nil || !staticRes.OK {
		t.Fatalf("static code result=%#v err=%v", staticRes, err)
	}
	mu.Lock()
	staticSub := seen["/pptSign/stuSignajax"]
	mu.Unlock()
	if staticSub.Get("code") != "STATIC2" || staticSub.Get("enc") != "" {
		t.Fatalf("static code submit query=%v", staticSub)
	}
	// 非二维码活动拒绝提交。
	otherReq := CxSignRequest{ActiveID: "269000099", Enc: "X12345"}
	if _, err := cx.SubmitQRSign(otherReq); err == nil {
		t.Fatal("ended/non-QR activity should fail")
	}
}

func TestCxAttendStatusMeta(t *testing.T) {
	cases := []struct {
		status int
		signed bool
		text   string
	}{
		{0, false, "待签到"}, {1, true, "已签到"}, {2, true, "教师代签"},
		{4, false, "请假"}, {5, false, "缺勤"}, {7, false, "病假"},
		{8, false, "事假"}, {9, true, "迟到"}, {11, false, "已过期"}, {12, false, "公假"},
	}
	for _, c := range cases {
		signed, text := CxAttendStatusMeta(c.status)
		if signed != c.signed || text != c.text {
			t.Fatalf("status=%d got signed=%v text=%q", c.status, signed, text)
		}
	}
}
