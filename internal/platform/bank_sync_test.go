// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBankQueryHitsSyncedCache 验证同步的 chaoxing cache.json（纯题干 key）能被 BankQuery 命中，
// 且不触发联网查询。
func TestBankQueryHitsSyncedCache(t *testing.T) {
	// 从 workspace 的 shared/question-bank.json 读一条真实题目。
	root, _ := os.Getwd()
	cachePath := filepath.Join(root, "..", "..", "shared", "question-bank.json")
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Skipf("无同步缓存 %s", cachePath)
	}
	var m map[string]interface{}
	if json.Unmarshal(raw, &m) != nil || len(m) == 0 {
		t.Fatal("缓存解析失败或为空")
	}
	var title, want string
	// 挑一条带【单选题】前缀、且去前缀后缓存里也存在对应 key 的题目，
	// 保证"双向兼容"断言稳定（map 遍历顺序随机，不能随便挑一条）。
	for k, v := range m {
		if !strings.HasPrefix(k, "【单选题】") {
			continue
		}
		plain := bankNormTitle(k)
		if plain != k {
			if _, ok := m[plain]; ok {
				title, want = k, toString(v)
				break
			}
		}
	}
	if title == "" {
		t.Skip("缓存中没有同时具备带前缀/去前缀两种 key 的题目，跳过双向兼容断言")
	}

	// 联网查询桩：若被调用说明没命中缓存，直接失败。
	orig := bankQueryFunc
	bankQueryFunc = func(title string, qtype int, token string) string {
		t.Errorf("不应联网查询（缓存应命中）：%s", title)
		return ""
	}
	defer func() { bankQueryFunc = orig }()

	// root 指向 workspace，让 questionBank.paths() 找到 shared/question-bank.json。
	got := bankQuery(title, 1, "", "", filepath.Join(root, "..", ".."))
	if got != want {
		t.Fatalf("BankQuery(%q) = %q, want %q", title, got, want)
	}
	// 去掉题型前缀的题干也应命中带前缀的缓存（双向兼容）。
	plain := bankNormTitle(title)
	if plain != title {
		if got2 := bankQuery(plain, 1, "", "", filepath.Join(root, "..", "..")); got2 != want {
			t.Fatalf("去前缀题干未命中缓存：got %q want %q", got2, want)
		}
	}
}

func toString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
