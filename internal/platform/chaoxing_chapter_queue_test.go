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

// TestLiveSubmitChapterWorkViaQueue 通过作业队列路径（AnswerChapterWork）真实答一道章节检测。
// 门控：CX_BRUSH_LIVE=1 且 CX_CHAPTER_WORK=1。从当前账号扫描一个未完成的 cx: 作业来答。
func TestLiveSubmitChapterWorkViaQueue(t *testing.T) {
	if os.Getenv("CX_BRUSH_LIVE") != "1" || os.Getenv("CX_CHAPTER_WORK") != "1" {
		t.Skip("设置 CX_BRUSH_LIVE=1 且 CX_CHAPTER_WORK=1 才会真实提交章节检测")
	}
	root, _ := os.Getwd()
	slug := os.Getenv("CX_SLUG")
	if slug == "" {
		slug = "default"
	}
	stateDir := filepath.Clean(filepath.Join(root, "..", "..", "profiles", slug, "state"))
	s := NewChaoxing(stateDir)
	// 注入真实 AI（从 web-data/config.ini），验证配 AI 后的答题链。
	cfg := core.NewConfig(filepath.Join(root, "..", "..", "web-data", "config.ini"))
	ai := NewAiAnswerClient(cfg, func(l, m string) { fmt.Printf("[AI-log] %s %s\n", l, m) })
	s.Configure(ai, nil, nil, nil, nil)
	fmt.Printf("[QUEUE] AI Available=%v\n", ai.Available())
	if st := s.VerifyLogin(); st != "VALID" {
		t.Fatalf("登录态=%s", st)
	}
	items := s.ScanTaskPointHomework()
	var target *core.HomeworkItem
	for _, it := range items {
		if len(it.Key) > 3 && it.Key[:3] == "cx:" && it.Extra["workId"] != "" && it.Extra["enc"] != "" {
			c := it
			target = &c
			break
		}
	}
	if target == nil {
		t.Skip("没有带齐参数的未完成章节检测作业")
	}
	fmt.Printf("[QUEUE] 目标: %s extra=%v\n", target.Key, target.Extra)
	cb := func(n string, pct float64, d string) { fmt.Printf("[QUEUE] cb %.0f%% %s\n", pct, d) }
	res, err := s.AnswerChapterWork(*target, cb)
	fmt.Printf("[QUEUE] 结果=%s err=%v\n", res, err)
	if err != nil || res != "submitted" {
		t.Fatalf("作业队列答章节检测失败: %s %v", res, err)
	}
}
