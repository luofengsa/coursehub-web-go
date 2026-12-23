// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"crypto/aes"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"coursehub/internal/core"
)

const (
	icveTestSSO  = "c5db5613-d5f1-4e8a-9785-4f7635973ec4"
	icveTestJWT  = "eyJhbGciOiJIUzI1NiJ9.eyJ1c2VyX2lkIjoiMTIzNDU2In0.sig"
	icveTestMain = "eyJhbGciOiJIUzI1NiJ9.eyJ1c2VyX2lkIjoiMTIzNDU2In0.zjy-access"
	icveTestAI   = "eyJhbGciOiJIUzI1NiJ9.eyJ1c2VyX2lkIjoiMTIzNDU2In0.ai-access"
	icveTestZYK  = "eyJhbGciOiJIUzI1NiJ9.eyJ1c2VyX2lkIjoiMTIzNDU2In0.zyk-access"
)

type icveMockCell struct {
	pos, total, speed float64
	beats             int
}

type icveMock struct {
	mu            sync.Mutex
	cells         map[string]*icveMockCell
	flushed       int
	spocReads     int
	moocEvents    []string
	failMoocPost  bool
	moocPostTries int
}

func newIcveMock() *icveMock {
	return &icveMock{cells: map[string]*icveMockCell{}, failMoocPost: false}
}

func (m *icveMock) speed(id string) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st := m.cells[id]; st != nil {
		return st.speed
	}
	if id == "S2" {
		return 100
	}
	return 0
}

func (m *icveMock) snapshot(id string) icveMockCell {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st := m.cells[id]; st != nil {
		return *st
	}
	out := icveMockCell{}
	if id == "S2" {
		out.speed = 100
	}
	return out
}

func (m *icveMock) recordBeat(id string, actual, total float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.cells[id]
	if st == nil {
		st = &icveMockCell{}
		m.cells[id] = st
	}
	st.pos, st.total = actual, total
	if total > 0 {
		st.speed = actual * 100 / total
		if st.speed > 100 {
			st.speed = 100
		}
	}
	st.beats++
}

func icveReply(w http.ResponseWriter, status int, obj interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(obj)
}

func icveBearerOK(r *http.Request, token string) bool {
	return r.Header.Get("Authorization") == "Bearer "+token
}

func icveDecodeSPOC(encoded, token string) (map[string]interface{}, error) {
	s := strings.ReplaceAll(encoded, "%25", "%")
	s = strings.ReplaceAll(s, "%2B", "+")
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("bad cipher length")
	}
	sum := md5.Sum([]byte(token))
	key := []byte(hex.EncodeToString(sum[:])[:16])
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(raw))
	for i := 0; i < len(raw); i += aes.BlockSize {
		block.Decrypt(plain[i:i+aes.BlockSize], raw[i:i+aes.BlockSize])
	}
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(plain) {
		return nil, fmt.Errorf("bad padding")
	}
	for _, b := range plain[len(plain)-pad:] {
		if int(b) != pad {
			return nil, fmt.Errorf("bad padding bytes")
		}
	}
	var rec map[string]interface{}
	if err := json.Unmarshal(plain[:len(plain)-pad], &rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (m *icveMock) handle(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/")
	parts := strings.SplitN(trimmed, "/", 2)
	if len(parts) != 2 {
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "not found"})
		return
	}
	domain, path := parts[0], "/"+parts[1]

	// ---- 三个域换票（绝对不能带 Authorization）----
	if path == "/auth/passLogin" {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.URL.Query().Get("token") != icveTestSSO {
			icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"allowLogin": false, "notAllowLoginMsg": "参数异常！"}})
			return
		}
		tok := ""
		switch domain {
		case "zjy2":
			tok = icveTestMain
		case "ai":
			tok = icveTestAI
		case "zyk":
			tok = icveTestZYK
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{"access_token": tok, "expires_in": 1440}})
		return
	}

	switch domain {
	case "zjy2":
		m.handleZjy(w, r, path)
	case "ai":
		m.handleAI(w, r, path)
	case "zyk":
		m.handleZYK(w, r, path)
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "unknown domain"})
	}
}

func (m *icveMock) handleZjy(w http.ResponseWriter, r *http.Request, path string) {
	if !icveBearerOK(r, icveTestMain) {
		icveReply(w, 200, map[string]interface{}{"code": 401, "msg": "令牌不能为空"})
		return
	}
	switch path {
	case "/system/user/getInfo":
		icveReply(w, 200, map[string]interface{}{"code": 200, "user": map[string]interface{}{"userId": "999", "realName": "测试同学"}})
	case "/spoc/courseInfoStudent/myCourseList":
		if r.URL.Query().Get("flag") != "3" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "missing flag"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
			map[string]interface{}{"courseId": "C_SPOC", "courseInfoId": "I_SPOC", "classId": "K_SPOC", "courseName": "[SPOC] 假课-职教云"},
		}})
	case "/spoc/course/mooc/getMyCourseList":
		if r.URL.Query().Get("type") != "1" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "missing type"})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
			map[string]interface{}{"courseId": "C_MOOC", "courseInfoId": "I_MOOC", "classId": "K_MOOC", "courseName": "[MOOC] 假课-学院"},
		}})
	case "/spoc/courseDesign/study/record":
		level, parent := r.URL.Query().Get("level"), r.URL.Query().Get("parentId")
		if r.URL.Query().Get("classId") != "K_SPOC" || r.URL.Query().Get("courseInfoId") != "I_SPOC" || r.URL.Query().Get("courseId") != "C_SPOC" {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "missing spoc course params"})
			return
		}
		if level == "1" && parent == "0" {
			icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
				map[string]interface{}{"id": "CH1", "name": "第一章", "fileType": "文件夹"},
			}})
			return
		}
		if level == "2" && parent == "CH1" {
			icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
				map[string]interface{}{"id": "S1", "name": "视频一", "fileType": "视频", "videoTime": 60, "speed": m.speed("S1")},
				map[string]interface{}{"id": "S2", "name": "视频二", "fileType": "视频", "videoTime": 30, "speed": m.speed("S2")},
				map[string]interface{}{"id": "S3", "name": "章节作业", "fileType": "作业", "speed": 0},
			}})
			return
		}
		icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{}})
	case "/spoc/courseDesign/getStudyCellInfo":
		m.mu.Lock()
		m.spocReads++
		m.mu.Unlock()
		id := r.URL.Query().Get("id")
		st := m.snapshot(id)
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": map[string]interface{}{
			"studentStudyRecord": map[string]interface{}{"studyTime": st.pos, "speed": st.speed},
		}})
	case "/spoc/studyRecord":
		if r.Method != "POST" {
			icveReply(w, 200, map[string]interface{}{"code": 405, "msg": "method"})
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || body["param"] == nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "缺 param"})
			return
		}
		rec, err := icveDecodeSPOC(fmt.Sprint(body["param"]), icveTestMain)
		if err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "解密失败 " + err.Error()})
			return
		}
		if fmt.Sprint(rec["courseInfoId"]) != "I_SPOC" || fmt.Sprint(rec["classId"]) != "K_SPOC" || fmt.Sprint(rec["studentId"]) != "123456" {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "字段错误"})
			return
		}
		actual, _ := rec["actualNum"].(float64)
		total, _ := rec["totalNum"].(float64)
		m.recordBeat(fmt.Sprint(rec["sourceId"]), actual, total)
		icveReply(w, 200, map[string]interface{}{"code": 200, "msg": "ok"})
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "unknown zjy path " + path})
	}
}

func (m *icveMock) handleAI(w http.ResponseWriter, r *http.Request, path string) {
	if !icveBearerOK(r, icveTestMain) || r.Header.Get("X-AI-Token") != "Bearer "+icveTestAI {
		icveReply(w, 200, map[string]interface{}{"code": 401, "msg": "AI 令牌错误"})
		return
	}
	switch path {
	case "/course/courseDesign/getStudentDesignList":
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": []interface{}{
			map[string]interface{}{"id": "M1", "name": "MOOC 视频", "fileType": "视频", "videoTime": 40, "speed": m.speed("M1")},
		}})
	case "/course/courseDesign/getCellList":
		icveReply(w, 200, map[string]interface{}{"code": 200, "data": []interface{}{}})
	case "/course/studyRecord":
		if r.Method != "POST" && r.Method != "PUT" {
			icveReply(w, 200, map[string]interface{}{"code": 405, "msg": "method"})
			return
		}
		m.mu.Lock()
		m.moocEvents = append(m.moocEvents, r.Method+" "+path)
		failPost := m.failMoocPost && r.Method == "POST"
		if r.Method == "POST" {
			m.moocPostTries++
		}
		m.mu.Unlock()
		if failPost {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "forced post failure"})
			return
		}
		var rec map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad json"})
			return
		}
		if fmt.Sprint(rec["courseId"]) != "C_MOOC" || fmt.Sprint(rec["studentId"]) != "123456" || rec["studyDuration"] == nil || rec["classId"] != "K_MOOC" {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "字段错误"})
			return
		}
		actual, _ := rec["actualNum"].(float64)
		total, _ := rec["totalNum"].(float64)
		m.recordBeat(fmt.Sprint(rec["sourceId"]), actual, total)
		icveReply(w, 200, map[string]interface{}{"code": 200})
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "unknown ai path " + path})
	}
}

func (m *icveMock) handleZYK(w http.ResponseWriter, r *http.Request, path string) {
	if !icveBearerOK(r, icveTestZYK) {
		icveReply(w, 200, map[string]interface{}{"code": 401, "msg": "资源库令牌错误"})
		return
	}
	switch path {
	case "/teacher/courseInfoStudent/myCourseList":
		icveReply(w, 200, map[string]interface{}{"code": 200, "rows": []interface{}{
			map[string]interface{}{"courseId": "C_ZYK", "courseInfoId": "I_ZYK", "classId": "", "courseName": "[资源库] 假课"},
		}})
	case "/teacher/courseContent/studyMoudleList":
		icveReply(w, 200, []interface{}{map[string]interface{}{"id": "MOD1", "name": "模块一"}})
	case "/teacher/courseContent/studyList":
		if r.URL.Query().Get("parentId") != "MOD1" || r.URL.Query().Get("level") != "2" || r.URL.Query().Get("courseInfoId") != "I_ZYK" {
			icveReply(w, 200, []interface{}{})
			return
		}
		icveReply(w, 200, []interface{}{
			map[string]interface{}{"id": "Z1", "name": "资源库文档", "fileType": "文档", "parentId": "MOD1", "time": 50, "speed": m.speed("Z1")},
			map[string]interface{}{"id": "Z2", "name": "资源库图片", "fileType": "图片", "parentId": "MOD1", "speed": m.speed("Z2")},
		})
	case "/teacher/studyRecord/":
		if r.Method != "PUT" || !strings.HasSuffix(r.URL.Path, "/") {
			icveReply(w, 500, map[string]interface{}{"code": 500, "msg": "must PUT with trailing slash"})
			return
		}
		var rec map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			icveReply(w, 200, map[string]interface{}{"code": 400, "msg": "bad json"})
			return
		}
		if fmt.Sprint(rec["courseInfoId"]) != "I_ZYK" || fmt.Sprint(rec["studentId"]) != "123456" || rec["params"] == nil {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "字段错误"})
			return
		}
		actual, _ := rec["actualNum"].(float64)
		total, _ := rec["totalNum"].(float64)
		if fmt.Sprint(rec["sourceId"]) == "Z2" && (actual != 1 || total != 1) {
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "图片应计数 1/1"})
			return
		}
		m.recordBeat(fmt.Sprint(rec["sourceId"]), actual, total)
		icveReply(w, 200, map[string]interface{}{"code": 200})
	case "/teacher/studyRecord/flushSpeed":
		m.mu.Lock()
		m.flushed++
		m.mu.Unlock()
		icveReply(w, 200, map[string]interface{}{"code": 200})
	default:
		icveReply(w, 404, map[string]interface{}{"code": 404, "msg": "unknown zyk path " + path})
	}
}

func newIcveTestClient(t *testing.T, mock *icveMock) *Icve {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(mock.handle))
	t.Cleanup(srv.Close)
	ic := NewIcve()
	ic.zjyBase = srv.URL + "/zjy2"
	ic.aiBase = srv.URL + "/ai"
	ic.zykBase = srv.URL + "/zyk"
	ic.beatDelay = 0
	ic.retryDelay = time.Millisecond
	ic.durCache = map[string]float64{}
	return ic
}

// 与参考 Python crypto.eval_param 生成的固定向量逐字节比对（token=test-token）。
func TestICVEEncryptParamMatchesReferenceVector(t *testing.T) {
	if key := string(icveAESKey("test-token")); key != "90567ff86d28e6fa" {
		t.Fatalf("AES key=%q", key)
	}
	rec := map[string]interface{}{
		"actualNum": 5.0, "classId": "K1", "courseInfoId": "I1",
		"id": "00000000-0000-4000-8000-000000000001", "lastNum": 5.0,
		"params": map[string]interface{}{}, "resourceTotalNum": 60.0,
		"sourceId": "S1", "speed": 100.0, "studentId": "10086",
		"studyTime": 60.0, "totalNum": 60.0,
	}
	body, err := icveEncryptParam(rec, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	want := "8tYwiRQ3hknZVC6zWG8QkXRu2OlnCi1H6zSE2mXU23f1MPJxXbGy9UON0%2BRkfi7xnovf6pZjOzEF//4qpj41CEk/aoPrUe4XEcQP1sdNt9JPFndQNKyRvYPPWB4viAKWnGqZAjSyD/2O6KWcrJxA1UsHLYVNULL5ujgijdCrhp4uwKoPGNw4owsBrftAQLgNQ8uSJktznhH7kq3D0bq72CDrpdGh7OZrSpQQ/MOegR4ttQ0xkKfK2yq30UYYwJ3mdkT4OfkP06InfwIt/S2TvWCFRjSNCYx8Shi80Dvok7Bgsa6Ba7MVAab5GJZyYDdh"
	if got := fmt.Sprint(body["param"]); got != want {
		t.Fatalf("encrypted param mismatch\n got=%s\nwant=%s", got, want)
	}
}

func TestICVECleanToken(t *testing.T) {
	cases := map[string]string{
		"  'Bearer \"abc\"' ,; ":                                    "abc",
		"\u200b eyJhbGciOiJIUzI1NiJ9.eyJ1c2VyX2lkIjoiMTIzIn0.sig\n": "eyJhbGciOiJIUzI1NiJ9.eyJ1c2VyX2lkIjoiMTIzIn0.sig",
		`"Bearer ` + icveTestSSO + `"`:                              icveTestSSO,
	}
	for in, want := range cases {
		if got := icveCleanToken(in); got != want {
			t.Errorf("clean(%q)=%q want=%q", in, got, want)
		}
	}
	if icveLooksJWT(icveTestSSO) || !icveLooksJWT(icveTestJWT) {
		t.Fatal("JWT 识别错误")
	}
	if got := icveJWTUserID(icveTestJWT); got != "123456" {
		t.Fatalf("JWT user_id=%q", got)
	}
}

func TestICVEParseMvhd(t *testing.T) {
	v0 := make([]byte, 40)
	copy(v0[8:12], "mvhd")
	v0[12] = 0
	binary.BigEndian.PutUint32(v0[24:28], 1000)
	binary.BigEndian.PutUint32(v0[28:32], 62500)
	if got := icveParseMvhd(v0); got != 62.5 {
		t.Fatalf("v0 duration=%v", got)
	}
	v1 := make([]byte, 52)
	copy(v1[8:12], "mvhd")
	v1[12] = 1
	binary.BigEndian.PutUint32(v1[32:36], 1000)
	binary.BigEndian.PutUint64(v1[36:44], 62500)
	if got := icveParseMvhd(v1); got != 62.5 {
		t.Fatalf("v1 duration=%v", got)
	}
}

func TestICVEFullProtocol(t *testing.T) {
	mock := newIcveMock()
	ic := newIcveTestClient(t, mock)
	stateDir := t.TempDir()

	// 前端粘贴的是 sso 票（UUID）并且带脏引号；SaveToken 应清洗并兼容旧 session 字段。
	if err := SaveToken("acc", "  'Bearer "+icveTestSSO+"' , ", stateDir); err != nil {
		t.Fatal(err)
	}
	raw, err := readFileString(stateDir + "/session.json")
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		t.Fatal(err)
	}
	if saved["sso_token"] != icveTestSSO {
		t.Fatalf("session sso_token 未清洗：%#v", saved)
	}
	if err := ic.LoadAuth("acc", stateDir); err != nil {
		t.Fatalf("LoadAuth: %v", err)
	}
	if ic.stuID != "123456" {
		t.Fatalf("stuID=%q want JWT user_id 123456", ic.stuID)
	}
	if ic.userName != "测试同学" {
		t.Fatalf("userName=%q", ic.userName)
	}
	if got := ic.VerifyLogin(); got != "VALID" {
		t.Fatalf("VerifyLogin=%q", got)
	}

	// 三套后台列课 + deep 展开统计。
	rows, err := ic.Courses(true)
	if err != nil {
		t.Fatalf("Courses: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("courses=%d want 3: %#v", len(rows), rows)
	}
	byKind := map[string]map[string]interface{}{}
	for _, r := range rows {
		kind := r.Extra["kind"]
		byKind[kind] = map[string]interface{}{"key": r.Key, "total": r.Total, "done": r.Done, "status": r.Status, "info": r.Extra["infoId"]}
	}
	if fmt.Sprint(byKind["spoc"]["total"]) != "2" || fmt.Sprint(byKind["spoc"]["done"]) != "1" || byKind["spoc"]["status"] != "待刷 1" {
		t.Fatalf("SPOC 统计错误：%#v", byKind["spoc"])
	}
	if fmt.Sprint(byKind["mooc"]["total"]) != "1" || fmt.Sprint(byKind["mooc"]["done"]) != "0" {
		t.Fatalf("MOOC 统计错误：%#v", byKind["mooc"])
	}
	if fmt.Sprint(byKind["resource"]["total"]) != "2" || fmt.Sprint(byKind["resource"]["done"]) != "0" {
		t.Fatalf("资源库统计错误：%#v", byKind["resource"])
	}
	if ic.aiToken != icveTestAI || ic.zykToken != icveTestZYK {
		t.Fatalf("AI/ZYK 域换票未生效：ai=%v zyk=%v", ic.aiToken != "", ic.zykToken != "")
	}

	// 作业扫描：SPOC 的 S3 作业应识别为未完成，且状态为未完成。
	homeworks := ic.ScanHomework()
	if len(homeworks) != 1 || homeworks[0].Name != "章节作业" || homeworks[0].State != "1" || homeworks[0].Key != "S3" {
		t.Fatalf("ScanHomework=%#v", homeworks)
	}

	// 真刷：S1(12跳)、M1(8跳)、Z1(10跳)、Z2(图片1跳)，S2/S3 跳过。
	var lastPct float64
	err = ic.Brush(rows, func(name string, pct float64, detail string) {
		if pct > lastPct+0.001 || pct < 0 {
			// 这里不做单调递增断言（每个课程进度独立回调，最后完成会回到100），只记录。
		}
		lastPct = pct
	})
	if err != nil {
		t.Fatalf("Brush: %v", err)
	}
	if lastPct != 100 {
		t.Fatalf("最终回调进度=%v want 100", lastPct)
	}
	checks := []struct {
		id    string
		beats int
		speed float64
	}{
		{"S1", 12, 100}, {"S2", 0, 100}, {"S3", 0, 0},
		{"M1", 8, 100}, {"Z1", 10, 100}, {"Z2", 1, 100},
	}
	for _, c := range checks {
		st := mock.snapshot(c.id)
		if st.beats != c.beats || st.speed != c.speed {
			t.Errorf("cell %s beats=%d speed=%v, want beats=%d speed=%v", c.id, st.beats, st.speed, c.beats, c.speed)
		}
	}
	mock.mu.Lock()
	flushed, spocReads := mock.flushed, mock.spocReads
	mock.mu.Unlock()
	if flushed != 1 {
		t.Errorf("资源库 flushSpeed 调用=%d want 1", flushed)
	}
	if spocReads == 0 {
		t.Error("SPOC 刷完后未调用 getStudyCellInfo 回读确认")
	}
	if got := mock.moocEvents; len(got) == 0 || got[0] != "POST /course/studyRecord" {
		t.Errorf("MOOC 首跳未走 POST course/studyRecord：%v", got)
	}

	// 幂等：再次扫描全部已完成，再次 Brush 不再发任何心跳。
	rows2, err := ic.Courses(true)
	if err != nil {
		t.Fatalf("Courses second: %v", err)
	}
	for _, r := range rows2 {
		if r.Total == 0 || r.Done != r.Total {
			t.Errorf("二次扫描应全部已完成：%+v", r)
		}
	}
	if err := ic.Brush(rows2, nil); err != nil {
		t.Fatalf("Brush second: %v", err)
	}
	for _, c := range checks {
		if st := mock.snapshot(c.id); st.beats != c.beats {
			t.Errorf("二次刷课不应重复上报 %s：beats=%d want=%d", c.id, st.beats, c.beats)
		}
	}
	// 已全部完成时，作业仍未完成（不能把作业当成已完成）。
	homeworks2 := ic.ScanHomework()
	if len(homeworks2) != 1 || homeworks2[0].State != "1" {
		t.Errorf("作业状态不应被刷课改动：%#v", homeworks2)
	}
}

// MOOC 首端点返回业务失败时，应自动尝试 PUT 备用端点并缓存成功路径。
func TestICVEMoocEndpointFallback(t *testing.T) {
	mock := newIcveMock()
	mock.failMoocPost = true
	ic := newIcveTestClient(t, mock)
	stateDir := t.TempDir()
	if err := SaveToken("acc", icveTestSSO, stateDir); err != nil {
		t.Fatal(err)
	}
	if err := ic.LoadAuth("acc", stateDir); err != nil {
		t.Fatal(err)
	}
	rows, err := ic.Courses(false)
	if err != nil {
		t.Fatal(err)
	}
	var mooc core.CourseRow
	found := false
	for _, r := range rows {
		if r.Extra["kind"] == icveMooc {
			mooc, found = r, true
		}
	}
	if !found {
		t.Fatalf("未找到 MOOC 课程：%#v", rows)
	}
	if err := ic.Brush([]core.CourseRow{mooc}, nil); err != nil {
		t.Fatalf("Brush fallback: %v", err)
	}
	st := mock.snapshot("M1")
	if st.beats != 8 || st.speed != 100 {
		t.Fatalf("M1 beats=%d speed=%v", st.beats, st.speed)
	}
	if ic.moocAPICache != "ai|PUT|course/studyRecord" {
		t.Fatalf("成功端点未缓存：%q", ic.moocAPICache)
	}
	mock.mu.Lock()
	events := append([]string(nil), mock.moocEvents...)
	mock.mu.Unlock()
	if len(events) < 2 || events[0] != "POST /course/studyRecord" || events[1] != "PUT /course/studyRecord" {
		t.Fatalf("备用端点尝试顺序错误：%v", events)
	}
}

// 直接粘贴已经换好的 JWT 时，不应再调用 auth/passLogin；getInfo 校验后即可使用。
func TestICVEJWTLoginSkipsPassLogin(t *testing.T) {
	passLoginCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/auth/passLogin") {
			passLoginCalls++
			icveReply(w, 200, map[string]interface{}{"code": 500, "msg": "should not call"})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/system/user/getInfo") {
			if r.Header.Get("Authorization") != "Bearer "+icveTestJWT {
				icveReply(w, 200, map[string]interface{}{"code": 401, "msg": "token 未直接使用"})
				return
			}
			icveReply(w, 200, map[string]interface{}{"code": 200, "user": map[string]interface{}{"userId": "999", "realName": "JWT 用户"}})
			return
		}
		icveReply(w, 404, map[string]interface{}{"code": 404})
	}))
	defer srv.Close()
	stateDir := t.TempDir()
	if err := SaveToken("acc", icveTestJWT, stateDir); err != nil {
		t.Fatal(err)
	}
	ic := NewIcve()
	ic.zjyBase = srv.URL
	if err := ic.LoadAuth("acc", stateDir); err != nil {
		t.Fatalf("JWT LoadAuth: %v", err)
	}
	if passLoginCalls != 0 {
		t.Fatalf("JWT 直接登录不应换票，passLogin 调用 %d 次", passLoginCalls)
	}
	if ic.stuID != "123456" || ic.userName != "JWT 用户" {
		t.Fatalf("JWT 登录用户解析错误：stuID=%q userName=%q", ic.stuID, ic.userName)
	}
}

func readFileString(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}
