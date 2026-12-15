// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"coursehub/internal/core"
)

// TestLiveSubmitPendingHomework 扫描未交课程作业，用 AI 真实提交（门控 CX_HW_SUBMIT_ALL=1）。
// CX_HW_LIMIT=N 限制最多提交几道（默认 1）。
func TestLiveSubmitPendingHomework(t *testing.T) {
	if os.Getenv("CX_BRUSH_LIVE") != "1" || os.Getenv("CX_HW_SUBMIT_ALL") != "1" {
		t.Skip("设置 CX_BRUSH_LIVE=1 且 CX_HW_SUBMIT_ALL=1 才会真实提交作业")
	}
	root, _ := os.Getwd()
	slug := os.Getenv("CX_SLUG")
	if slug == "" {
		slug = "default"
	}
	stateDir := filepath.Clean(filepath.Join(root, "..", "..", "profiles", slug, "state"))
	s := NewChaoxing(stateDir)
	cfg := core.NewConfig(filepath.Join(root, "..", "..", "web-data", "config.ini"))
	ai := NewAiAnswerClient(cfg, func(l, m string) { fmt.Printf("[AI] %s %s\n", l, m) })
	s.Configure(ai, nil, nil, nil, nil)
	fmt.Printf("[HW] AI Available=%v\n", ai.Available())

	items := s.ScanHomework()
	limit := 1
	fmt.Sscanf(os.Getenv("CX_HW_LIMIT"), "%d", &limit)
	done := 0
	for _, it := range items {
		if done >= limit {
			break
		}
		if it.Platform != "chaoxing" || !strings.HasPrefix(it.Key, "cxhw:") || it.Extra["url"] == "" {
			continue
		}
		r, err := s.http.Get(it.Extra["url"], nil)
		if err != nil || !r.OK() {
			fmt.Printf("[HW] %s 打开失败\n", it.Name)
			continue
		}
		n := len(parseHwQuestions(r.Body))
		fmt.Printf("[HW] 目标 %s 题量=%d\n", it.Name, n)
		if n == 0 || n > 40 {
			fmt.Println("[HW] 跳过（题量为0或>40）")
			continue
		}
		res, err := s.DoCourseHomework(it, true, func(name string, pct float64, d string) {
			fmt.Printf("[HW] cb %.0f%% %s\n", pct, d)
		})
		fmt.Printf("[HW] 结果 %s err=%v\n", res, err)
		if err == nil && res == "submitted" {
			done++
		}
	}
	fmt.Printf("[HW] 本次提交成功 %d 道\n", done)
}
