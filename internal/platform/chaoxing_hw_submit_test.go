// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"coursehub/internal/core"
)

// TestLiveSubmitOneHomework 真实提交一道学习通课程作业（写操作！）。
// 启用：CX_BRUSH_LIVE=1 且 CX_HW_SUBMIT=1；作业 URL 由 CX_HW_URL 指定。
func TestLiveSubmitOneHomework(t *testing.T) {
	if os.Getenv("CX_BRUSH_LIVE") != "1" || (os.Getenv("CX_HW_SUBMIT") != "1" && os.Getenv("CX_HW_PROBE") != "1") {
		t.Skip("设置 CX_BRUSH_LIVE=1 且 CX_HW_SUBMIT=1（提交）或 CX_HW_PROBE=1（仅探测）")
	}
	hwURL := os.Getenv("CX_HW_URL")
	if hwURL == "" {
		t.Fatal("请用 CX_HW_URL 指定作业答题页 URL")
	}
	root, _ := os.Getwd()
	slug := os.Getenv("CX_SLUG")
	if slug == "" {
		slug = "default"
	}
	stateDir := filepath.Clean(filepath.Join(root, "..", "..", "profiles", slug, "state"))
	s := NewChaoxing(stateDir)
	if st := s.VerifyLogin(); st != "VALID" {
		t.Fatalf("登录态=%s", st)
	}
	r, err := s.http.Get(hwURL, nil)
	if err != nil || !r.OK() {
		t.Fatalf("拉题失败 HTTP %d err=%v", r.Status, err)
	}
	qs := parseHwQuestions(r.Body)
	fmt.Printf("[SUBMIT] 题目数=%d\n", len(qs))
	if os.Getenv("CX_HW_PROBE") == "1" {
		return // 只探测题量，不提交
	}

	pu, _ := url.Parse(hwURL)
	pv := pu.Query()
	hw := core.HomeworkItem{
		Platform: "chaoxing",
		Key:      "cxhw:" + pv.Get("courseId") + ":" + pv.Get("workId"),
		Name:     "真实作业提交测试",
		Extra: map[string]string{
			"url": hwURL, "courseId": pv.Get("courseId"), "clazzId": pv.Get("classId"),
			"cpi": pv.Get("cpi"), "workId": pv.Get("workId"), "answerId": pv.Get("answerId"), "enc": pv.Get("enc"),
		},
	}
	cb := func(n string, pct float64, d string) { fmt.Printf("[SUBMIT] cb %s %.0f%% %s\n", n, pct, d) }
	res, err := s.DoCourseHomework(hw, true, cb)
	fmt.Printf("[SUBMIT] 结果=%s err=%v\n", res, err)
	vr, _ := s.http.Get("https://mooc1.chaoxing.com/mooc-ans/work/validate?courseId="+pv.Get("courseId")+
		"&classId="+pv.Get("classId")+"&cpi="+pv.Get("cpi"), nil)
	fmt.Printf("[SUBMIT] validate=%s\n", vr.Body)
	// 复查提交记录
	al, _ := s.http.Get("https://mooc1.chaoxing.com/mooc-ans/mooc2/work/answer-list?courseId="+pv.Get("courseId")+
		"&classId="+pv.Get("classId")+"&cpi="+pv.Get("cpi")+"&workId="+pv.Get("workId")+
		"&answerId="+pv.Get("answerId")+"&enc="+pv.Get("enc"), nil)
	fmt.Printf("[SUBMIT] answer-list(200=%v): %s\n", al.OK(), al.Body[:min(len(al.Body), 600)])
}
