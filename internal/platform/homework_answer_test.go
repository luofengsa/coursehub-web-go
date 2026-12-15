// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"testing"
)

// TestHomeworkAnswerJSON 验证多选/填空/含引号答案都序列化为合法 JSON 字符串，
// 防止再次出现 "answer":482686805,482686813 这种非法 JSON。
func TestHomeworkAnswerJSON(t *testing.T) {
	cases := []string{"482686805,482686813", "正确", `带"引号"的答案`, "A,B,C"}
	for _, in := range cases {
		got := homeworkAnswerJSON(in)
		var s string
		if err := json.Unmarshal([]byte(got), &s); err != nil {
			t.Fatalf("homeworkAnswerJSON(%q) = %s 不是合法 JSON 字符串: %v", in, got, err)
		}
		if s != in {
			t.Fatalf("往返不一致：%q -> %s -> %q", in, got, s)
		}
	}
}
