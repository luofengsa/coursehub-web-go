// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStealthConfig 验证 stealth 参数从配置读取正确。
func TestStealthConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.ini")
	os.WriteFile(cfgPath, []byte("[stealth]\nrest_every=3\nrest_seconds=1-2\nnight_off=true\nnight_from=22\nnight_to=6\nmax_per_day=50\nadaptive=true\n"), 0644)
	st := NewStealth(NewConfig(cfgPath))
	if st.RestEvery != 3 || st.RestMin != 1 || st.RestMax != 2 || !st.NightOff || st.NightFrom != 22 || st.NightTo != 6 || st.MaxPerDay != 50 || !st.Adaptive {
		t.Fatalf("参数解析错误：%+v", st)
	}
}

// TestStealthAllowToday 验证每日上限。
func TestStealthAllowToday(t *testing.T) {
	st := &Stealth{MaxPerDay: 2}
	if !st.AllowToday() || !st.AllowToday() {
		t.Fatal("前两次应允许")
	}
	if st.AllowToday() {
		t.Fatal("第三次应被拒绝")
	}
	// 换日期重置
	st.dayStamp = "2000-01-01"
	if !st.AllowToday() {
		t.Fatal("换日应重置计数")
	}
}
