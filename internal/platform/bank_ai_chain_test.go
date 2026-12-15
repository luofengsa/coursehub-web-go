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

// TestLiveBankThenAI 验证真实答题链：题库未命中时自动走 AI 搜题（门控 CX_BANK_AI=1）。
func TestLiveBankThenAI(t *testing.T) {
	if os.Getenv("CX_BANK_AI") != "1" {
		t.Skip("设置 CX_BANK_AI=1 才会真实调用 AI")
	}
	root, _ := os.Getwd()
	cfg := core.NewConfig(filepath.Join(root, "..", "..", "web-data", "config.ini"))
	ai := NewAiAnswerClient(cfg, func(l, m string) { fmt.Printf("[AI-log] %s %s\n", l, m) })
	if !ai.Available() {
		t.Fatal("AI 未启用")
	}
	// 题库缓存里没有的题（军事理论缓存 366 条，这题不在其中）。
	title := "自然语言处理(NLP)在人工智能中属于哪一范畴？"
	qtype := 1

	// 先查题库（应未命中）
	bankAns := BankQuery(title, qtype, "")
	fmt.Printf("[CHAIN] 题库结果=%q\n", bankAns)

	// 未命中则走 AI
	ans := ""
	if bankAns == "" {
		got := ai.Answer([]AiQuestion{{Type: "0", Title: title, Options: []string{"A 感知智能", "B 认知智能", "C 计算智能", "D 专家系统"}}})
		if len(got) > 0 {
			ans = got[0]
		}
	}
	fmt.Printf("[CHAIN] 最终答案=%q\n", ans)
	if ans == "" {
		t.Fatal("题库+AI 都没返回答案")
	}
}
