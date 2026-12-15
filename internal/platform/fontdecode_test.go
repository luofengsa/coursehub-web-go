// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"os"
	"testing"
)

// TestKangxiRadicalTable 对齐 XueXiTong-Plus/cxsecret_font.py 的部首替换表：
// 两表必须等长，且关键位置（鼻/黄）映射正确（曾因 ⿏⿇⿑ 错位导致解码错误）。
func TestKangxiRadicalTable(t *testing.T) {
	rad, ch := []rune(kxRadicals), []rune(kxChars)
	if len(rad) != len(ch) {
		t.Fatalf("部首/汉字表长度不等：%d vs %d", len(rad), len(ch))
	}
	for i := range rad {
		if rad[i] == '⿐' && ch[i] != '鼻' {
			t.Fatalf("⿐ 位置 %d 映射为 %q, want 鼻", i, ch[i])
		}
		if rad[i] == '⿈' && ch[i] != '黃' {
			t.Fatalf("⿈ 位置 %d 映射为 %q, want 黃", i, ch[i])
		}
	}
	// 解码应把 ⿐ → 鼻（之前错表会漏掉）。
	d := &FontDecoder{available: true, glyphHash: map[string]string{}, hashToChar: map[string]string{}}
	if got := d.Decode("⿐"); got != "鼻" {
		t.Fatalf("Decode(⿐) = %q, want 鼻", got)
	}
}

func TestFontDecodeHash(t *testing.T) {
	raw, err := os.ReadFile("../../web-data/font-sample.html")
	if err != nil {
		t.Skip("no font sample")
	}
	d := NewFontDecoder(string(raw))
	fmt.Println("available:", d.Available(), "glyphs:", len(d.glyphHash), "map:", len(d.hashToChar))
	if h := d.glyphHash["uni6137"]; h != "1e0991cc90e0bd4a0eaa08f0720b95de" {
		t.Errorf("hash mismatch: got %s", h)
	}
	fmt.Println("decode:", d.Decode("懨要是做什么工恴"))
}
