// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCurrentInvalidSlugFallsBackToDefault(t *testing.T) {
	root := t.TempDir()
	p := NewProfiles(root)
	if err := os.WriteFile(filepath.Join(root, "current.txt"), []byte("../evil"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := p.Current(); got != "default" {
		t.Fatalf("current.txt 非法 slug 应回落 default，实际 %q", got)
	}
}
