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

// TestLiveAiAnswer 用真实 key 验证 AI 答题可用（门控 CX_AI_TEST=1）。
func TestLiveAiAnswer(t *testing.T) {
	if os.Getenv("CX_AI_TEST") != "1" {
		t.Skip("设置 CX_AI_TEST=1 才会真实调用 AI API")
	}
	root, _ := os.Getwd()
	cfgPath := filepath.Join(root, "..", "..", "web-data", "config.ini")
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("缺少 config.ini: %s", cfgPath)
	}
	cfg := core.NewConfig(cfgPath)
	ai := NewAiAnswerClient(cfg, func(l, m string) { fmt.Printf("[AI-log] %s %s\n", l, m) })
	fmt.Printf("[AI] Available=%v providers=%d endpoint=%q model=%q\n",
		ai.Available(), len(ai.providers), cfg.Get("ai_answer", "endpoint"), cfg.Get("ai_answer", "model"))
	if !ai.Available() {
		t.Fatal("AI 未启用或配置读取失败")
	}
	// 用一道真实章节检测题（SWOT 判断题，已字体解码）验证 AI 能返回答案。
	q := AiQuestion{Type: "3", Title: "判断题：SWOT中，S代表Strength（优势），W代表Weakness（劣势），O代表Open（开放），T代表Threat（威胁）。是否正确？", Options: []string{"对", "错"}}
	ans := ai.Answer([]AiQuestion{q})
	fmt.Printf("[AI] 答案=%q\n", ans)
	if len(ans) == 0 || ans[0] == "" {
		t.Fatal("AI 返回空答案")
	}
}
