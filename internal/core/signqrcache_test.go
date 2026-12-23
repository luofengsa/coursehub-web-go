// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import "testing"

func TestSignQRCachePersistsAndBindsActiveID(t *testing.T) {
	root := t.TempDir()
	c := NewSignQRCache(root)
	ph, err := c.Put(CachedSignQR{Enc: "ENC123", Code: "C1", Raw: "SIGNIN:enc=ENC123&code=C1", Source: "image"})
	if err != nil {
		t.Fatal(err)
	}
	if ph.ID != "enc:ENC123" {
		t.Fatalf("placeholder id=%q", ph.ID)
	}
	bound, err := c.Put(CachedSignQR{ActiveID: "269000001", Enc: "ENC123", Code: "C1", CourseID: "course1", Raw: "SIGNIN:activeId=269000001&enc=ENC123&code=C1"})
	if err != nil {
		t.Fatal(err)
	}
	if bound.ID != "269000001" || bound.CreatedAt != ph.CreatedAt {
		t.Fatalf("bound=%+v ph=%+v", bound, ph)
	}
	// 同 activeId 更新动态 code/enc，不新增记录。
	updated, err := c.Put(CachedSignQR{ActiveID: "269000001", Enc: "ENC456", Code: "C2", Raw: "SIGNIN:activeId=269000001&enc=ENC456&code=C2"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Enc != "ENC456" || updated.CourseID != "course1" {
		t.Fatalf("updated=%+v", updated)
	}
	c.MarkUsed(updated.ID)
	// 新存储实例从磁盘重新读取。
	c2 := NewSignQRCache(root)
	items := c2.List(10)
	if len(items) != 1 || items[0].ID != "269000001" || items[0].Enc != "ENC456" || items[0].UseCount != 1 {
		t.Fatalf("reloaded=%+v", items)
	}
	if !c2.Delete("269000001") || len(c2.List(10)) != 0 {
		t.Fatal("delete failed")
	}
	if _, err := c2.Put(CachedSignQR{}); err == nil {
		t.Fatal("empty item should fail")
	}
}
