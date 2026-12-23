// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

// 学习通签到多账号复用队列：
//   前端持续摄像头扫码 / 图片识别 / 手动提交时，将二维码保存到项目本地缓存
//   web-data/sign-qr-cache.json，再把勾选的账号按顺序加入队列依次模拟扫码。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
	"coursehub/internal/platform"
)

type signQueueJob struct {
	Account string
	CacheID string
	Label   string
	Enc     string
	Code    string
}

// SignQueueEvent 队列执行事件（页面展示）。
type SignQueueEvent struct {
	Time         int64  `json:"time"`
	Kind         string `json:"kind"` // found / success / error / skip
	Label        string `json:"label,omitempty"`
	ActiveID     string `json:"activeId,omitempty"`
	Account      string `json:"account,omitempty"`
	CacheID      string `json:"cacheId,omitempty"`
	OK           bool   `json:"ok"`
	Skipped      bool   `json:"skipped,omitempty"`
	Message      string `json:"message"`
	CourseName   string `json:"courseName,omitempty"`
	ActivityName string `json:"activityName,omitempty"`
}

// SigninQueue 常驻的账号串行队列，供持续扫码 / 其他账号复用扫码结果。
type SigninQueue struct {
	srv *Server

	mu             sync.Mutex
	wakeCh         chan struct{}
	queue          []signQueueJob
	queued         map[string]bool
	events         []SignQueueEvent
	currentAccount string
	lastCacheID    string
	lastQRAt       int64
}

func NewSigninQueue(s *Server) *SigninQueue {
	q := &SigninQueue{srv: s, wakeCh: make(chan struct{}, 1), queued: map[string]bool{}}
	go q.loop()
	return q
}

func normalizeQueueAccounts(accs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, a := range accs {
		a = strings.TrimSpace(a)
		if a == "" || !core.ValidSlug(a) || seen[a] {
			continue
		}
		seen[a] = true
		out = append(out, a)
	}
	return out
}

func (q *SigninQueue) defaultAccounts() []string {
	logged := []string{}
	all := []string{}
	for _, p := range q.srv.profiles.List() {
		if strings.TrimSpace(p[0]) != "" {
			all = append(all, p[0])
			if _, err := os.Stat(filepath.Join(q.srv.profiles.Profile(p[0]).StateDir(), "chaoxing_cookies.txt")); err == nil {
				logged = append(logged, p[0])
			}
		}
	}
	if len(logged) > 0 {
		return normalizeQueueAccounts(logged)
	}
	return normalizeQueueAccounts(all)
}

func (q *SigninQueue) wake() {
	select {
	case q.wakeCh <- struct{}{}:
	default:
	}
}

func (q *SigninQueue) loop() {
	for {
		<-q.wakeCh
		for {
			job, ok := q.popJob()
			if !ok {
				break
			}
			q.processJob(job)
		}
	}
}

func (q *SigninQueue) popJob() (signQueueJob, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.queue) == 0 {
		return signQueueJob{}, false
	}
	job := q.queue[0]
	q.queue = q.queue[1:]
	return job, true
}

func (q *SigninQueue) enqueue(account, cacheID, label, enc, code string) {
	key := account + "|" + cacheID
	q.mu.Lock()
	if q.queued[key] {
		q.mu.Unlock()
		return
	}
	q.queued[key] = true
	q.queue = append(q.queue, signQueueJob{Account: account, CacheID: cacheID, Label: label, Enc: enc, Code: code})
	q.mu.Unlock()
	q.wake()
}

func (q *SigninQueue) addEvent(ev SignQueueEvent) {
	if ev.Time == 0 {
		ev.Time = time.Now().UnixMilli()
	}
	q.mu.Lock()
	q.events = append(q.events, ev)
	if len(q.events) > 80 {
		q.events = q.events[len(q.events)-80:]
	}
	q.mu.Unlock()
}

// RegisterQR 保存/覆盖本地缓存并把指定账号依次排队。label 为触发来源（camera/image/manual）。
func (q *SigninQueue) RegisterQR(item core.CachedSignQR, accounts []string, label string) int {
	accs := normalizeQueueAccounts(accounts)
	if len(accs) == 0 {
		accs = normalizeQueueAccounts(q.defaultAccounts())
	}
	if len(accs) == 0 {
		return 0
	}
	if label == "" {
		label = "camera"
	}
	q.mu.Lock()
	q.lastCacheID = item.ID
	q.lastQRAt = time.Now().UnixMilli()
	q.mu.Unlock()
	q.addEvent(SignQueueEvent{Kind: "found", Label: label, ActiveID: item.ActiveID, CacheID: item.ID, OK: true,
		Message: fmt.Sprintf("二维码已更新本地缓存 · 准备为 %d 个账号排队复用", len(accs))})
	q.srv.log("info", fmt.Sprintf("签到队列：新二维码已覆盖缓存，%d 个账号开始排队（%s）", len(accs), label))
	for _, acc := range accs {
		q.enqueue(acc, item.ID, label, item.Enc, item.Code)
	}
	return len(accs)
}

func (q *SigninQueue) processJob(job signQueueJob) {
	key := job.Account + "|" + job.CacheID
	defer func() {
		q.mu.Lock()
		delete(q.queued, key)
		q.currentAccount = ""
		q.mu.Unlock()
	}()
	q.mu.Lock()
	q.currentAccount = job.Account
	q.mu.Unlock()

	item, ok := q.srv.signQRCache.Get(job.CacheID)
	if !ok && job.Enc != "" {
		for _, it := range q.srv.signQRCache.List(100) {
			if it.Enc == job.Enc && it.Code == job.Code {
				item, ok = it, true
				break
			}
		}
	}
	if !ok {
		q.addEvent(SignQueueEvent{Kind: "skip", Label: job.Label, Account: job.Account, CacheID: job.CacheID,
			Skipped: true, Message: "缓存已过期或被移除，跳过"})
		return
	}
	if q.srv.SigninQRFn == nil {
		q.addEvent(SignQueueEvent{Kind: "error", Label: job.Label, Account: job.Account, Message: "签到功能未接入"})
		return
	}
	res, err := q.srv.SigninQRFn(job.Account, platform.CxSignRequest{
		Raw: item.Raw, ActiveID: item.ActiveID, Enc: item.Enc, Code: item.Code, CourseID: item.CourseID,
	})
	if err != nil {
		q.addEvent(SignQueueEvent{Kind: "error", Label: job.Label, Account: job.Account, CacheID: item.ID,
			ActiveID: item.ActiveID, Message: "签到失败：" + err.Error()})
		q.srv.logStore.Add("err", "扫码队列自动签到失败："+err.Error(), job.Account, "chaoxing", "signin")
		return
	}
	if res.Expired {
		q.srv.signQRCache.Delete(item.ID)
		q.mu.Lock()
		if q.lastCacheID == item.ID {
			q.lastCacheID = ""
		}
		q.mu.Unlock()
		q.addEvent(SignQueueEvent{Kind: "error", Label: job.Label, Account: job.Account, CacheID: item.ID,
			ActiveID: item.ActiveID, Message: "二维码已过期，已移除失效缓存并跳过后续账号"})
		q.srv.logStore.Add("warn", "扫码队列：二维码已过期", job.Account, "chaoxing", "signin")
		return
	}
	if res.OK {
		usedID := item.ID
		if res.ActivityID != "" && res.ActivityID != item.ID {
			if bound, e := q.srv.signQRCache.Put(core.CachedSignQR{
				ActiveID: res.ActivityID, Enc: item.Enc, Code: item.Code, CourseID: res.CourseID,
				Raw: item.Raw, Canonical: item.Canonical, Source: item.Source,
			}); e == nil {
				usedID = bound.ID
			}
		}
		q.srv.signQRCache.MarkUsed(usedID)
		q.mu.Lock()
		if q.lastCacheID == item.ID {
			q.lastCacheID = usedID
		}
		q.mu.Unlock()
		msg := res.Message
		if res.AlreadySigned {
			msg = "已签到，无需重复提交"
		} else if msg == "" || strings.EqualFold(msg, "success") {
			msg = "签到成功"
		}
		q.addEvent(SignQueueEvent{Kind: "success", Label: job.Label, Account: job.Account, CacheID: usedID,
			ActiveID: item.ActiveID, OK: true, Message: msg, CourseName: res.CourseName, ActivityName: res.ActivityName})
		q.srv.logStore.Add("ok", "扫码队列自动签到成功："+firstNonEmpty(res.CourseName, item.ActiveID), job.Account, "chaoxing", "signin")
		return
	}
	q.addEvent(SignQueueEvent{Kind: "error", Label: job.Label, Account: job.Account, CacheID: item.ID,
		ActiveID: item.ActiveID, Message: "签到未成功：" + firstNonEmpty(res.Message, "平台未返回成功")})
	q.srv.logStore.Add("warn", "扫码队列自动签到未成功："+res.Message, job.Account, "chaoxing", "signin")
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// Status 返回队列状态与最近事件（事件最新在前）。
func (q *SigninQueue) Status() map[string]interface{} {
	q.mu.Lock()
	defer q.mu.Unlock()
	events := make([]SignQueueEvent, 0, len(q.events))
	for i := len(q.events) - 1; i >= 0; i-- {
		events = append(events, q.events[i])
	}
	return core.M("ok", true, "queueCount", len(q.queue), "currentAccount", q.currentAccount,
		"lastCacheID", q.lastCacheID, "lastQRAt", q.lastQRAt, "events", events,
		"defaultAccounts", normalizeQueueAccounts(q.defaultAccounts()))
}
