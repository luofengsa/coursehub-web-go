// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNoDefaultProfileCreatedAndInvalidCurrentFallsBackToExisting(t *testing.T) {
	root := t.TempDir()
	p := NewProfiles(root)
	if got := p.Current(); got != "" {
		t.Fatalf("空数据根不应自动创建或选中 default，实际 %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "profiles", "default")); !os.IsNotExist(err) {
		t.Fatalf("初始化不应创建 profiles/default: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "current.txt"), []byte("../evil"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := p.Current(); got != "" {
		t.Fatalf("无档案时非法 current.txt 应回落空，实际 %q", got)
	}
	slug, err := p.Create("我的学习号")
	if err != nil || slug == "" {
		t.Fatalf("创建首个账号失败 slug=%q err=%v", slug, err)
	}
	if got := p.Current(); got != slug {
		t.Fatalf("首个账号应自动设为当前：current=%q want %q", got, slug)
	}
	if _, err := os.Stat(filepath.Join(root, "profiles", "default")); !os.IsNotExist(err) {
		t.Fatalf("创建账号不应产生 profiles/default: %v", err)
	}
}
