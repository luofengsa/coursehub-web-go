// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestLiveAICourseList 真机验证 AI 课程列表能拿到 courseId + classId。门控 CX_AI_COURSE=1。
func TestLiveAICourseList(t *testing.T) {
	if os.Getenv("CX_AI_COURSE") != "1" {
		t.Skip("CX_AI_COURSE=1 真机验证")
	}
	root, _ := os.Getwd()
	base := filepath.Clean(filepath.Join(root, "..", ".."))
	slug := os.Getenv("CX_SLUG")
	if slug == "" {
		slug = "default"
	}
	state := filepath.Join(base, "profiles", slug, "state")
	s := NewZhs(base, state, "", func(l, m string) {})
	rows, err := s.listAi()
	if err != nil {
		t.Fatalf("listAi 失败：%v", err)
	}
	fmt.Printf("[AIC] %s 共 %d 门 AI 课程\n", slug, len(rows))
	for _, r := range rows {
		fmt.Printf("[AIC] key=%s name=%s courseId=%s classId=%s\n", r.Key, r.Name, r.Extra["courseId"], r.Extra["classId"])
	}
}
