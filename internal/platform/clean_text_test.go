// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import "testing"

// TestCleanQuestionText 验证题干 HTML 标签/全角标签/实体残留被彻底清理。
func TestCleanQuestionText(t *testing.T) {
	cases := []struct{ in, want string }{
		{`<p>题干文字</p>`, "题干文字"},
		{`题干前后</p>`, "题干前后"},
		{`&lt;p&gt;题干&lt;/p&gt;`, "题干"},
		{`＜p＞题干＜/p＞`, "题干"},
		{`&amp;lt;p&amp;gt;嵌套题干`, "嵌套题干"},
		{`  <p>题干&nbsp;文字</p>  `, "题干 文字"},
		{`普通题干`, "普通题干"},
	}
	for _, c := range cases {
		if got := cleanQuestionText(c.in); got != c.want {
			t.Errorf("cleanQuestionText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
