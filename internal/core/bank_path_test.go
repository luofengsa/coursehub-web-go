// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"path/filepath"
	"testing"
)

// TestBankPathWhitelist 验证题库 source 路径白名单：非法 UNC/穿越/绝对路径一律回退共享库。
func TestBankPathWhitelist(t *testing.T) {
	root := `D:\data\root`
	shared := SharedBankPath(root)

	cases := []struct {
		source string
		want   string
	}{
		{"", shared},
		{"shared", shared},
		{"shared/question-bank.json", shared},
		{`profiles\default\state\question-bank.json`, filepath.Join(root, "profiles", "default", "state", "question-bank.json")},
		{`..\..\..\Windows\System32\evil`, shared}, // 目录穿越
		{`\\server\share\evil.json`, shared},        // UNC
		{`D:\outside\evil.json`, shared},            // 绝对路径
		{`profiles\..\..\evil`, shared},             // 规范化后穿越
		{`profiles\ bad\state\question-bank.json`, shared}, // 首尾空格非法 slug
	}
	for _, c := range cases {
		got := bankPathFromSource(root, c.source)
		if got != c.want {
			t.Errorf("source=%q got=%q want=%q", c.source, got, c.want)
		}
	}
}
