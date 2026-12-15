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

// TestLiveScanCxHomework 真实账号扫描学习通课程作业，验证 DoCourseHomework 的入参形态。
// CX_BRUSH_LIVE=1 启用；只做只读扫描，不做答。
func TestLiveScanCxHomework(t *testing.T) {
	if os.Getenv("CX_BRUSH_LIVE") != "1" {
		t.Skip("设置 CX_BRUSH_LIVE=1 启用")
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
	items := s.ScanHomework()
	fmt.Printf("[HW] 扫描到 %d 项作业\n", len(items))
	cxCount := 0
	for _, it := range items {
		if it.Platform != "chaoxing" {
			continue
		}
		cxCount++
		if strings.HasPrefix(it.Key, "cxhw:") || strings.Contains(it.Name, "vlan") {
			fmt.Printf("[HW] key=%s name=%s state=%s course=%s\n", it.Key, it.Name, it.State, it.Course)
		}
	}
	fmt.Printf("[HW] 学习通作业数=%d\n", cxCount)
}
