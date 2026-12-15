// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import "testing"

// TestVoteAnswers 验证同一道题多轮 AI 答案的投票逻辑（严格多数才采纳，平局弃答）。
func TestVoteAnswers(t *testing.T) {
	cases := []struct {
		name  string
		votes [][]string
		want  string
	}{
		{"两轮一致", [][]string{{"认知智能"}, {"认知智能"}}, "认知智能"},
		{"三轮取多数", [][]string{{"A"}, {"B"}, {"A"}}, "a"},
		{"多选顺序无关", [][]string{{"B,A"}, {"a, b"}}, "a,b"},
		{"换行分隔等价", [][]string{{"选项一\n选项二"}, {"选项二，选项一"}}, "选项一,选项二"},
		{"空值不参与投票", [][]string{{""}, {"正确"}}, "正确"},
		{"两轮平局弃答", [][]string{{"认知智能"}, {"人工智能"}}, ""},
		{"三轮各不同弃答", [][]string{{"A"}, {"B"}, {"C"}}, ""},
		{"一轮空一轮有值算多数", [][]string{{"首轮原始"}, {""}}, "首轮原始"},
		{"大小写归一", [][]string{{"TRUE"}, {"true"}}, "true"},
	}
	for _, c := range cases {
		got := voteAnswers(c.votes)
		if len(got) == 0 || got[0] != c.want {
			t.Errorf("%s: got %v, want %q", c.name, got, c.want)
		}
	}
	// 多题独立投票：第1题一致采纳，第2题平局弃答。
	got := voteAnswers([][]string{{"A", "X"}, {"A", "Y"}})
	if len(got) != 2 || got[0] != "a" || got[1] != "" {
		t.Errorf("多题投票错误：%v", got)
	}
}
