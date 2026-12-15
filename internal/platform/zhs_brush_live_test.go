// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"coursehub/internal/core"
)

// TestLiveBrushZhs 真实智慧树知到刷课诊断（门控 CX_ZHS_BRUSH=1）。
// 加载 profiles/<slug>/state/cookies.json，列课程并刷第一门有未完成视频的课。
func TestLiveBrushZhs(t *testing.T) {
	if os.Getenv("CX_ZHS_BRUSH") != "1" {
		t.Skip("设置 CX_ZHS_BRUSH=1 启用")
	}
	root, _ := os.Getwd()
	slug := os.Getenv("CX_ZHS_SLUG")
	if slug == "" {
		slug = "admin"
	}
	stateDir := filepath.Clean(filepath.Join(root, "..", "..", "profiles", slug, "state"))
	if _, err := os.Stat(filepath.Join(stateDir, "cookies.json")); err != nil {
		t.Fatalf("缺少 cookies.json: %s", stateDir)
	}
	s := NewZhs(filepath.Clean(filepath.Join(root, "..", "..")), stateDir, "", func(l, m string) {
		fmt.Printf("[ZHS-%s] %s\n", l, m)
	})
	rows, err := s.Courses(false)
	if err != nil {
		t.Fatalf("课程列表失败: %v", err)
	}
	fmt.Printf("[ZHS] 课程数=%d\n", len(rows))
	for i, r := range rows {
		if i < 20 {
			fmt.Printf("[ZHS] #%d %s plat=%s kind=%s rac=%s cid=%s extra=%v\n", i+1, r.Name, r.Platform, r.Extra["kind"], r.Extra["rac"], r.Extra["courseId"], r.Extra)
		}
	}
	limit := 1
	fmt.Sscanf(os.Getenv("CX_ZHS_LIMIT"), "%d", &limit)
	if limit <= 0 || len(rows) == 0 {
		return
	}
	// 选第一门知到课（非 polymas）
	var target *core.CourseRow
	idx := 0
	if s2 := os.Getenv("CX_ZHS_COURSE_IDX"); s2 != "" {
		fmt.Sscanf(s2, "%d", &idx)
	}
	n := 0
	for i := range rows {
		if rows[i].Extra["kind"] != "polymas" && rows[i].Extra["rac"] != "" {
			if n == idx {
				target = &rows[i]
				break
			}
			n++
		}
	}
	if target == nil {
		target = &rows[0]
	}
	fmt.Printf("[ZHS] 目标: %s kind=%s\n", target.Name, target.Extra["kind"])
	err = s.Brush([]core.CourseRow{*target}, func(n string, pct float64, d string) {
		fmt.Printf("[ZHS-BRUSH] %s %.1f%% %s\n", n, pct, d)
	})
	fmt.Printf("[ZHS] 刷课结果 err=%v\n", err)
}
