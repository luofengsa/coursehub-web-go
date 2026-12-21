// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiveCheckHomeworkStatus 只读复查某作业提交后的 answer-list 状态。
func TestLiveCheckHomeworkStatus(t *testing.T) {
	if os.Getenv("CX_BRUSH_LIVE") != "1" {
		t.Skip("设置 CX_BRUSH_LIVE=1 启用")
	}
	courseID := os.Getenv("CX_HW_COURSE_ID")
	classID := os.Getenv("CX_HW_CLASS_ID")
	cpi := os.Getenv("CX_HW_CPI")
	workID := os.Getenv("CX_HW_WORK_ID")
	answerID := os.Getenv("CX_HW_ANSWER_ID")
	enc := os.Getenv("CX_HW_ENC")
	if courseID == "" || classID == "" || cpi == "" || workID == "" || answerID == "" || enc == "" {
		t.Skip("设置 CX_HW_COURSE_ID/CX_HW_CLASS_ID/CX_HW_CPI/CX_HW_WORK_ID/CX_HW_ANSWER_ID/CX_HW_ENC 后启用")
	}
	root, _ := os.Getwd()
	slug := os.Getenv("CX_SLUG")
	if slug == "" {
		slug = "default"
	}
	stateDir := filepath.Clean(filepath.Join(root, "..", "..", "profiles", slug, "state"))
	s := NewChaoxing(stateDir)
	r, err := s.http.Get("https://mooc1.chaoxing.com/mooc-ans/mooc2/work/answer-list?courseId="+courseID+
		"&classId="+classID+"&cpi="+cpi+"&workId="+workID+"&answerId="+answerID+"&enc="+enc, nil)
	fmt.Printf("[CHECK] status=%d len=%d err=%v\n", r.Status, len(r.Body), err)
	// 提取分数/提交记录关键词
	for _, kw := range []string{"第1次", "第 1 次", "100.0", "0.0", "td_fraction", "查看", "暂无"} {
		if strings.Contains(r.Body, kw) {
			fmt.Printf("[CHECK] 命中关键词: %s\n", kw)
		}
	}
	// 打印纯文本片段
	text := stripTagsGo(r.Body)
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 500 {
		text = text[:500]
	}
	fmt.Printf("[CHECK] text=%s\n", text)
}
