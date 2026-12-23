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

func TestSigninQRCacheSharedAcrossAccounts(t *testing.T) {
	srv := newTestServer(t)
	var gotAcc string
	var gotReq platform.CxSignRequest
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		gotAcc, gotReq = account, req
		return platform.CxSignResult{
			OK: true, Signed: true, ActivityID: "269000001", CourseID: "course1",
			CourseName: "测试课程", ActivityName: "扫码签到", TypeName: "二维码签到",
			Name: "其他账号", Message: "success", SubmittedAt: 1700000002000,
		}, nil
	}
	parseBody := `{"content":"SIGNIN:activeId=269000001&enc=IMGENC123-suffix&code=CODE7","source":"image"}`
	w := httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/qr/parse", strings.NewReader(parseBody)))
	var parsed map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	cacheID, _ := parsed["cacheId"].(string)
	if parsed["ok"] != true || cacheID != "269000001" || parsed["enc"] != "IMGENC123" || parsed["code"] != "CODE7" {
		t.Fatalf("bad parse/cache response: %v", parsed)
	}

	// 本地持久化缓存列表
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("GET", "http://127.0.0.1:8090/api/sign/qr/cache?limit=10", nil))
	var listed struct {
		OK    bool `json:"ok"`
		Count int  `json:"count"`
		Items []struct {
			ID     string `json:"id"`
			Raw    string `json:"raw"`
			Enc    string `json:"enc"`
			Code   string `json:"code"`
			Source string `json:"source"`
		} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if !listed.OK || listed.Count != 1 || listed.Items[0].ID != cacheID || listed.Items[0].Source != "image" ||
		listed.Items[0].Enc != "IMGENC123" || listed.Items[0].Code != "CODE7" || !strings.Contains(listed.Items[0].Raw, "SIGNIN:") {
		t.Fatalf("bad cached list: %+v", listed)
	}

	// 另一账号只传 cacheId 即可复用同一扫码内容（无需再上传图片/重新扫码）。
	submitBody := `{"account":"acc2","cacheId":"` + cacheID + `"}`
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/qr", strings.NewReader(submitBody)))
	var signed map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &signed); err != nil {
		t.Fatal(err)
	}
	if gotAcc != "acc2" || gotReq.ActiveID != "269000001" || gotReq.Enc != "IMGENC123" || gotReq.Code != "CODE7" ||
		!strings.Contains(gotReq.Raw, "SIGNIN:") {
		t.Fatalf("cache not applied to other account: acc=%s req=%#v", gotAcc, gotReq)
	}
	if signed["ok"] != true || signed["signed"] != true || signed["cacheId"] != cacheID {
		t.Fatalf("bad submit response: %v", signed)
	}
	if items := srv.signQRCache.List(10); len(items) != 1 || items[0].UseCount != 1 || items[0].CourseID != "course1" {
		t.Fatalf("cache usage/course not updated: %+v", items)
	}

	// 动态码过期：返回 expired 并移除失效缓存。
	srv.SigninQRFn = func(account string, req platform.CxSignRequest) (platform.CxSignResult, error) {
		return platform.CxSignResult{Expired: true, ActivityID: "269000001", Message: "二维码已过期"}, nil
	}
	w = httptest.NewRecorder()
	srv.api(w, httptest.NewRequest("POST", "http://127.0.0.1:8090/api/sign/qr", strings.NewReader(submitBody)))
	var expired map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &expired); err != nil {
		t.Fatal(err)
	}
	if expired["expired"] != true || expired["ok"] != false || expired["cacheId"] != "" {
		t.Fatalf("bad expired response: %v", expired)
	}
	if items := srv.signQRCache.List(10); len(items) != 0 {
		t.Fatalf("expired cache should be removed: %+v", items)
	}
}
