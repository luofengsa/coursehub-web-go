// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"coursehub/internal/platform"
)

func TestSigninAPIWrapAndQRSubmit(t *testing.T) {
	srv := newTestServer(t)
	var gotAcc, gotCourse string
	srv.SigninActivitiesFn = func(account, courseID string) ([]platform.CxSigninActivity, []string, error) {
		gotAcc, gotCourse = account, courseID
		return []platform.CxSigninActivity{{
			ID: "269000001", Name: "课堂二维码签到", OtherID: 2, TypeName: "二维码签到",
			Status: 1, StartTime: 1700000000000, CourseID: "course1", ClassID: "class1",
			CourseName: "测试课程", Signed: false, AttendText: "未签到",
		}}, []string{"其他课程超时"}, nil
	}
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/sign/activities?account=acc1&courseId=course1", nil))
	if w.Code != 200 {
		t.Fatalf("activities status=%d body=%s", w.Code, w.Body.String())
	}
	var acts map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &acts); err != nil {
		t.Fatal(err)
	}
	if gotAcc != "acc1" || gotCourse != "course1" || acts["ok"] != true || acts["count"].(float64) != 1 {
		t.Fatalf("bad activities response/args: acc=%s course=%s body=%v", gotAcc, gotCourse, acts)
	}
	if ws, _ := acts["warnings"].([]interface{}); len(ws) != 1 {
		t.Fatalf("warnings lost: %v", acts["warnings"])
	}

	var gotReq platform.CxSignRequest
	var gotSignAcc string
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		gotSignAcc, gotReq = account, req
		return platform.CxSignResult{
			OK: true, Signed: true, ActivityID: "269000001", CourseID: "course1", ClassID: "class1",
			CourseName: "测试课程", ActivityName: "课堂二维码签到", TypeName: "二维码签到",
			Name: "张三", Message: "success", Warnings: []string{"提示"}, SubmittedAt: 1700000001000,
		}, nil
	}
	body := `{"account":"acc1","content":"SIGNIN:activeId=269000001&enc=ENC123-suffix","activeId":"","enc":"","courseId":"course1"}`
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/qr", strings.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("qr status=%d body=%s", w.Code, w.Body.String())
	}
	var qr map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &qr); err != nil {
		t.Fatal(err)
	}
	if gotSignAcc != "acc1" || gotReq.Raw == "" || qr["ok"] != true || qr["signed"] != true || qr["name"] != "张三" {
		t.Fatalf("bad qr response/args: acc=%s req=%#v body=%v", gotSignAcc, gotReq, qr)
	}
	if qr["activityId"] != "269000001" || qr["message"] != "success" {
		t.Fatalf("missing qr fields: %v", qr)
	}

	// 解析接口：native 二维码原文解析并给出 canonical。
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/qr/parse",
		strings.NewReader(`{"content":"SIGNIN:activeId=269000001&uid=9&enc=ENC123-suffix"}`)))
	var parsed map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["ok"] != true || parsed["activeId"] != "269000001" || parsed["enc"] != "ENC123" ||
		parsed["canonical"] != "SIGNIN:activeId=269000001&enc=ENC123" {
		t.Fatalf("bad parse response: %v", parsed)
	}
}

func TestSigninStaticAssetsServed(t *testing.T) {
	srv := newTestServer(t)
	h := srv.Handler()
	for path, want := range map[string]string{
		"/qr.js":       "root.QR",
		"/jsqr.min.js": "jsQR",
		"/app.js":      "submitSigninQR",
		"/":            "jsqr.min.js",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8090"+path, nil))
		b, _ := io.ReadAll(w.Result().Body)
		if w.Code != 200 || !strings.Contains(string(b), want) {
			t.Fatalf("%s status=%d missing %q", path, w.Code, want)
		}
	}
}
