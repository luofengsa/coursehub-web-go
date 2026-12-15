// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

// NetGuard 断网恢复：连接层错误时等待学习通服务恢复再重试（移植自 net.py）。
type NetGuard struct {
	log    func(string, string)
	cancel func() bool
	mu     sync.Mutex
}

func NewNetGuard(log func(string, string), cancel func() bool) *NetGuard {
	return &NetGuard{log: log, cancel: cancel}
}

func (n *NetGuard) Online() bool {
	for _, hp := range [][2]string{{"mooc1.chaoxing.com", "443"}, {"passport2.chaoxing.com", "443"}} {
		c, err := net.DialTimeout("tcp", hp[0]+":"+hp[1], 3*time.Second)
		if err == nil {
			_ = c.Close()
			return true
		}
	}
	return false
}

// 网络恢复等待的整体兜底：避免断网时无限挂起。
const waitNetworkCap = 10 * time.Minute

// WaitForNetwork 阻塞至网络恢复；返回等待秒数，取消/超时返回 -1。
// 修复：mu 只保护 log/cancel 字段快照，等待循环不再持锁——否则一个账号断网
// 会独占 mu 数分钟，其余所有任务的 HTTP 重试全部串行阻塞（全局卡死）。
func (n *NetGuard) WaitForNetwork() float64 {
	n.mu.Lock()
	logFn, cancelFn := n.log, n.cancel
	n.mu.Unlock()

	if n.Online() {
		return 0
	}
	if logFn != nil {
		logFn("warn", "网络连接中断，等待网络恢复后继续…")
	}
	start, lastNote := time.Now(), time.Now()
	interval := 3.0
	for {
		if cancelFn != nil && cancelFn() {
			return -1
		}
		if time.Since(start) >= waitNetworkCap {
			if logFn != nil {
				logFn("warn", "等待网络恢复超时（约 10 分钟），放弃本次重试")
			}
			return -1 // 与取消同语义：让 Retry 立即返回，不无限挂起。
		}
		time.Sleep(time.Duration(interval * float64(time.Second)))
		if cancelFn != nil && cancelFn() {
			return -1
		}
		if n.Online() {
			w := time.Since(start).Seconds()
			if logFn != nil {
				logFn("ok", fmt.Sprintf("网络已恢复（中断约 %.0f 秒），继续任务", w))
			}
			return w
		}
		if time.Since(lastNote) >= 300*time.Second && logFn != nil {
			logFn("warn", fmt.Sprintf("仍在等待网络恢复（已等待约 %.0f 分钟）", time.Since(start).Minutes()))
			lastNote = time.Now()
		}
		interval = minF(30, interval*1.6)
	}
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// Retry 网络错误等待恢复后重试，其它错误立即返回。
func (n *NetGuard) Retry(what string, attempts int, fn func() error) error {
	for i := 1; i <= attempts; i++ {
		err := fn()
		if err == nil {
			return nil
		}
		if i >= attempts || !IsNetworkError(err) {
			return err
		}
		if n.log != nil {
			n.log("warn", fmt.Sprintf("%s时网络出错（%s），等网络恢复后重试（第 %d 次）", what, err.Error(), i))
		}
		if n.WaitForNetwork() < 0 {
			return fmt.Errorf("任务已取消")
		}
		time.Sleep(time.Duration(minI(10, 2*i)) * time.Second)
	}
	return nil
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// IsNetworkError 优先按错误类型判定，避免业务错误 body 里含"超时/连接"字样被误判为网络故障。
func IsNetworkError(err error) bool {
	if err == nil {
		return false
	}
	var opErr *net.OpError
	var urlErr *url.Error
	if errors.As(err, &opErr) || errors.As(err, &urlErr) || errors.Is(err, net.ErrClosed) {
		return true
	}
	// 兜底：net/http 部分超时是字符串错误（如 context deadline exceeded），保留窄关键字。
	s := strings.ToLower(err.Error())
	for _, k := range []string{"connection refused", "connection reset", "no such host",
		"i/o timeout", "network is unreachable", "context deadline exceeded"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}
