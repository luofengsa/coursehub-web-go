// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

import "testing"

// TestZhsBrushLock 验证同账号返回同一把互斥锁、不同账号不同锁，
// 保证重启续跑的多个同账号智慧树刷课任务在执行层串行。
func TestZhsBrushLock(t *testing.T) {
	s := &Server{}
	l1 := s.zhsBrushLock("default")
	l2 := s.zhsBrushLock("default")
	l3 := s.zhsBrushLock("other")
	if l1 != l2 {
		t.Fatal("同账号应返回同一把锁")
	}
	if l1 == l3 {
		t.Fatal("不同账号应返回不同的锁")
	}
	// 同一把锁：第一个 Lock 成功，第二次 TryLock 应失败（证明互斥生效）。
	l1.Lock()
	if l1.TryLock() {
		l1.Unlock()
		t.Fatal("同账号锁未互斥")
	}
	l1.Unlock()
}
