// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Task 异步任务。
type Task struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Account   string                 `json:"account"`
	Lane      string                 `json:"lane,omitempty"` // 调度通道：账号+平台，不同平台互不阻塞
	Action    string                 `json:"type"`
	Status    string                 `json:"status"` // queued/running/done/failed/cancelled
	Progress  int                    `json:"progress"`
	Message   string                 `json:"message"`
	Created   int64                  `json:"created"`
	Payload   map[string]interface{} `json:"payload,omitempty"`   // 提交参数，供重启后续跑重建执行闭包
	Resumable bool                   `json:"resumable,omitempty"` // 重启恢复出来、等待 web 层 Resume 重新入队
	// 实时进度：多路视频 + 答题预览（JSON 对象）
	Videos      []VideoProgress        `json:"videos"`
	WorkPreview map[string]interface{} `json:"workPreview"`
	Logs        []TaskLogEntry         `json:"logs,omitempty"` // 任务详细日志：运行中与结束后都保留，随任务持久化
	done        chan struct{}          // Cancel 关闭；任务函数据此尽快退出
	fn          TaskFunc
	q           *TaskQueue // 所属队列，供取消时登记回收
	mu          sync.RWMutex
}

// TaskLogEntry 任务详细日志条目。Progress 为该条日志产生时的任务进度。
type TaskLogEntry struct {
	Time     int64  `json:"time"`
	Level    string `json:"level"` // info/ok/warn/err
	Message  string `json:"message"`
	Progress int    `json:"progress"`
}

const maxTaskLogs = 5000

var (
	taskLogErrKeywords  = [...]string{"失败", "异常", "拒绝", "错误", "error", "failed"}
	taskLogWarnKeywords = [...]string{"未完成", "验证码", "取消", "中断", "跳过", "无答案", "等待恢复"}
	taskLogOKKeywords   = [...]string{"✓", "成功", "完成", "已填", "已抓取", "已准备", "已批改"}
)

func taskLogLevel(msg string) string {
	low := strings.ToLower(msg)
	for _, kw := range taskLogErrKeywords {
		if strings.Contains(low, kw) {
			return "err"
		}
	}
	for _, kw := range taskLogWarnKeywords {
		if strings.Contains(low, kw) {
			return "warn"
		}
	}
	for _, kw := range taskLogOKKeywords {
		if strings.Contains(low, kw) {
			return "ok"
		}
	}
	return "info"
}

// addLogLocked 调用方须持有 t.mu 写锁。相同消息/进度在短时间内去重，避免进度回调刷屏。
func (t *Task) addLogLocked(level, msg string, progress int) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	if progress < 0 {
		progress = t.Progress
	}
	now := time.Now().UnixMilli()
	if n := len(t.Logs); n > 0 {
		last := t.Logs[n-1]
		if last.Level == level && last.Message == msg && last.Progress == progress && now-last.Time < 2000 {
			return
		}
	}
	// 达到上限后批量丢弃最旧的 20%，避免每追加一条都整体搬迁 5000 条日志。
	if n := len(t.Logs); n >= maxTaskLogs {
		drop := maxTaskLogs / 5
		copy(t.Logs, t.Logs[drop:])
		t.Logs = t.Logs[:n-drop]
	}
	t.Logs = append(t.Logs, TaskLogEntry{Time: now, Level: level, Message: msg, Progress: progress})
}

// AddLog 追加一条任务详细日志并唤醒持久化。运行中的日志也会落盘，完成后不清空。
func (t *Task) AddLog(level, msg string, progress int) {
	t.mu.Lock()
	t.addLogLocked(level, msg, progress)
	t.mu.Unlock()
	t.notify()
}

// LogsSnapshot 返回任务详细日志副本。
func (t *Task) LogsSnapshot() []TaskLogEntry {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]TaskLogEntry, len(t.Logs))
	copy(out, t.Logs)
	return out
}

// VideoProgress 单路视频进度。
type VideoProgress struct {
	Name     string  `json:"name"`
	Pct      float64 `json:"pct"`
	Played   int     `json:"played"`
	Duration int     `json:"duration"`
	TS       int64   `json:"ts"`
}

// SetVideo 更新/新增一路视频进度。
func (t *Task) SetVideo(v VideoProgress) {
	t.mu.Lock()
	v.TS = time.Now().UnixMilli()
	changed := true
	for i := range t.Videos {
		if t.Videos[i].Name == v.Name {
			t.Videos[i] = v
			changed = false
			break
		}
	}
	if changed {
		t.Videos = append(t.Videos, v)
	}
	t.mu.Unlock()
	// 高频视频进度：仅当非终态才标脏；终态快照已写，后续更新无需再落盘。
	if t.status() != "done" && t.status() != "failed" && t.status() != "cancelled" {
		t.notify()
	}
}

func (t *Task) RemoveVideo(name string) {
	t.mu.Lock()
	out := t.Videos[:0]
	for _, v := range t.Videos {
		if v.Name != name {
			out = append(out, v)
		}
	}
	t.Videos = out
	t.mu.Unlock()
	if t.status() != "done" && t.status() != "failed" && t.status() != "cancelled" {
		t.notify()
	}
}

func (t *Task) SetPreview(p map[string]interface{}) {
	cp := make(map[string]interface{}, len(p))
	for k, v := range p {
		cp[k] = v
	}
	t.mu.Lock()
	t.WorkPreview = cp
	t.mu.Unlock()
	if t.status() != "done" && t.status() != "failed" && t.status() != "cancelled" {
		t.notify()
	}
}

// SetPayload 保存任务提交参数（深拷贝），用于重启后续跑重建执行体。
func (t *Task) SetPayload(p map[string]interface{}) {
	cp := make(map[string]interface{}, len(p))
	for k, v := range p {
		cp[k] = v
	}
	t.mu.Lock()
	t.Payload = cp
	t.mu.Unlock()
	t.notify()
}

// ToMap 返回列表/接口用快照（不含完整日志，带 logCount）。
func (t *Task) ToMap() map[string]interface{} { return t.toMap(false) }

// ToMapWithLogs 返回持久化用快照，包含完整详细日志副本。
func (t *Task) ToMapWithLogs() map[string]interface{} { return t.toMap(true) }

// toMap 返回快照：Videos/WorkPreview/Logs 必须深拷贝，否则调用方 json.Marshal 遍历时
// 会与另一个 goroutine 的 SetVideo/SetPreview/AddLog 写入并发，触发 fatal map/slice 竞态。
func (t *Task) toMap(includeLogs bool) map[string]interface{} {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.toMapLocked(includeLogs)
}

func (t *Task) toMapLocked(includeLogs bool) map[string]interface{} {
	videos := make([]VideoProgress, len(t.Videos))
	copy(videos, t.Videos)
	var preview map[string]interface{}
	if t.WorkPreview != nil {
		preview = make(map[string]interface{}, len(t.WorkPreview))
		for k, v := range t.WorkPreview {
			preview[k] = v
		}
	} else {
		preview = map[string]interface{}{}
	}
	m := M("id", t.ID, "name", t.Name, "account", t.Account, "lane", t.Lane, "type", t.Action,
		"status", t.Status, "progress", t.Progress, "message", t.Message, "created", t.Created,
		"videos", videos, "workPreview", preview,
		"payload", t.Payload, "resumable", t.Resumable, "logCount", len(t.Logs))
	if includeLogs {
		logs := make([]TaskLogEntry, len(t.Logs))
		copy(logs, t.Logs)
		m["logs"] = logs
	}
	return m
}

// snapshotWithLogs 在同一把读锁下返回任务摘要与日志副本，供详情接口原子读取。
func (t *Task) snapshotWithLogs() (map[string]interface{}, []TaskLogEntry) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	logs := make([]TaskLogEntry, len(t.Logs))
	copy(logs, t.Logs)
	m := t.toMapLocked(false)
	m["logs"] = logs
	return m, logs
}

func (t *Task) set(status string, progress int, msg string) {
	t.mu.Lock()
	if isTerminal(t.Status) {
		t.mu.Unlock()
		return
	}
	t.Status = status
	if progress >= 0 {
		// 回调进度钳制到 [0,100]；负值沿用为“不更新进度”的哨兵。
		if progress > 100 {
			progress = 100
		}
		t.Progress = progress
	}
	if msg != "" {
		t.Message = msg
	}
	lvl := taskLogLevel(msg)
	if status == "failed" {
		lvl = "err"
	} else if status == "cancelled" {
		lvl = "warn"
	} else if status == "done" {
		lvl = "ok"
	}
	t.addLogLocked(lvl, msg, t.Progress)
	t.mu.Unlock()
	t.notify()
}

// start 开始执行：清掉上一次重启/排队时留下的提示信息，避免新任务一启动还显示旧文案。
func (t *Task) start() {
	t.mu.Lock()
	if isTerminal(t.Status) {
		t.mu.Unlock()
		return
	}
	t.Status = "running"
	t.Progress = 0
	t.Message = ""
	t.addLogLocked("info", "开始执行任务", 0)
	t.mu.Unlock()
	t.notify()
}

// notify 把变化信号交给所属队列（无队列的裸 Task 无需持久化）。
func (t *Task) notify() {
	if t.q != nil {
		select {
		case t.q.dirtySignal <- struct{}{}:
		default:
		}
	}
}

func isTerminal(status string) bool {
	switch status {
	case "done", "failed", "cancelled":
		return true
	}
	return false
}

// Cancelled 供任务函数查询：Cancel 后返回 true，应尽快停止。
func (t *Task) Cancelled() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

func (t *Task) cancel() bool {
	t.mu.Lock()
	if t.Status != "queued" && t.Status != "running" {
		t.mu.Unlock()
		return false
	}
	t.Status = "cancelled"
	t.Message = "已取消"
	t.addLogLocked("warn", "用户取消任务", t.Progress)
	t.mu.Unlock()
	close(t.done)
	t.notify()
	// 取消即终态：登记回收，避免排队/执行中被取消的任务永久驻留。
	if t.q != nil {
		t.q.evict(t.ID)
	}
	return true
}

// status 带锁读取当前状态。
func (t *Task) status() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.Status
}

// accountQueue 单个账号的任务队列：同一账号最多同时执行 concurrency 个任务，
// 不同账号各自独立，不共享全局 worker 槽位。
type accountQueue struct {
	running int
	pending []*Task
}

// TaskQueue 按账号隔离的任务队列：只限制单账号并发，账号之间互不阻塞。
type TaskQueue struct {
	concurrency int
	tasks       sync.Map
	seq         atomic.Int64
	mu          sync.Mutex
	accounts    map[string]*accountQueue
	// platformLimits 按 lane 的平台后缀覆盖单账号并发上限（如 chaoxing 可同时跑多门课）。
	// 具体任务内部的线程/信号量仍共享单账号总并发，避免并发数叠加。
	platformLimits map[string]int

	terminal    []string // 已结束任务的 id，FIFO 淘汰（上限 500）
	terminalSet map[string]bool
	terminalMu  sync.Mutex

	persistPath string        // 持久化文件（为空则不落盘）
	flushTicker *time.Ticker  // 节流定时器（1 秒一次批量写）
	stopFlush   chan struct{} // 关闭信号
	flushDone   chan struct{} // flushLoop 退出信号（Close 等待它，避免写盘与测试清理竞态）
	dirtySignal chan struct{} // 变更信号（非阻塞投递，合并高频更新）
	resumeFn    ResumeFunc    // 重启后重建任务执行体（由 web 层注入）
	flushMu     sync.Mutex    // 串行化写盘，避免多个 flush 竞争同一 tmp 文件互相覆盖
	closeOnce   sync.Once     // 保证并发 Close 只关闭一次 stopFlush
}

const (
	maxTerminalTasks = 500
	maxQueuedTasks   = 1024
)

func NewTaskQueue(n int) *TaskQueue {
	return NewTaskQueueWithPersist(n, "")
}

// Resume 由 web 层在 Wire 完成后调用：注入重建执行体函数，并把重启恢复出来的
// resumable 任务重新入队续跑。重复调用只会执行一次（resumeFn 幂等设置）。
// 返回重新入队的任务数。
func (q *TaskQueue) Resume(fn ResumeFunc) int {
	if fn == nil {
		return 0
	}
	q.resumeFn = fn
	// tasks 是 sync.Map，Range 顺序随机；恢复入队前按创建时间+序号排序，保持同通道 FIFO。
	type resumeEntry struct {
		t       *Task
		created int64
		seq     int64
	}
	entries := []resumeEntry{}
	q.tasks.Range(func(k, v interface{}) bool {
		t := v.(*Task)
		t.mu.Lock()
		ok := t.Resumable && t.Status == "queued"
		created := t.Created
		id := t.ID
		t.mu.Unlock()
		if ok {
			entries = append(entries, resumeEntry{t: t, created: created, seq: taskIDSeq(id)})
		}
		return true
	})
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].created != entries[j].created {
			return entries[i].created < entries[j].created
		}
		if entries[i].seq != entries[j].seq {
			return entries[i].seq < entries[j].seq
		}
		return entries[i].t.ID < entries[j].t.ID
	})
	n := 0
	for _, entry := range entries {
		t := entry.t
		t.mu.Lock()
		if !t.Resumable || t.Status != "queued" {
			t.mu.Unlock()
			continue
		}
		// 重建取消信号（load 时非终态任务的 done 未关闭，这里换一个新通道）。
		t.done = make(chan struct{})
		t.Resumable = false
		payload := t.Payload
		fnLocal := fn
		// 用保存的 payload 重建执行闭包。
		t.fn = func(tt *Task, cb func(string, float64, string)) error {
			return fnLocal(tt, payload, cb)
		}
		t.mu.Unlock()
		if q.enqueue(t) {
			n++
		} else {
			// 队列满：标记为 failed，避免永久 queued。
			t.set("failed", -1, "任务队列已满，续跑失败")
		}
	}
	if n > 0 {
		select {
		case q.dirtySignal <- struct{}{}:
		default:
		}
	}
	return n
}

// NewTaskQueueWithPersist 创建队列并可选启用磁盘持久化。
// persistPath 由 Server 传入（root/web-data/tasks.json）；为空时纯内存。
// n 为“单账号”同时执行任务数，不再是全局 worker 数。
func NewTaskQueueWithPersist(n int, persistPath string) *TaskQueue {
	if n < 1 {
		n = 1
	}
	q := &TaskQueue{concurrency: n, accounts: map[string]*accountQueue{}, platformLimits: map[string]int{}, terminalSet: map[string]bool{}, persistPath: persistPath}
	if persistPath != "" {
		q.flushTicker = time.NewTicker(time.Second)
		q.stopFlush = make(chan struct{})
		q.flushDone = make(chan struct{})
		q.dirtySignal = make(chan struct{}, 1)
		q.load()
		go q.flushLoop()
	}
	return q
}

// load 从磁盘恢复历史快照：终态任务原样回填；未终态（进程重启后 goroutine 已消失）
// 标记为 queued + resumable，等待 web 层注入 Resume 后重新入队续跑（见 Resume）。
func (q *TaskQueue) load() {
	b, err := os.ReadFile(q.persistPath)
	if err != nil {
		return
	}
	var arr []map[string]interface{}
	if json.Unmarshal(b, &arr) != nil {
		return
	}
	restoredIDs := map[string]bool{}
	for _, m := range arr {
		j, err := json.Marshal(m)
		if err != nil {
			continue
		}
		var t Task
		if json.Unmarshal(j, &t) != nil || t.ID == "" {
			continue
		}
		t.done = make(chan struct{})
		t.q = q
		if !isTerminal(t.Status) {
			// 未终态任务：保留为 queued 等待续跑。若没有 payload 则无法重建，标 failed。
			if len(t.Payload) > 0 {
				t.Status = "queued"
				t.Message = "服务重启，等待恢复执行"
				t.Resumable = true
				t.Logs = append(t.Logs, TaskLogEntry{Time: time.Now().UnixMilli(), Level: "warn", Message: t.Message, Progress: t.Progress})
			} else {
				t.Status = "failed"
				t.Message = "服务重启，任务被中断（无恢复参数）"
				t.Logs = append(t.Logs, TaskLogEntry{Time: time.Now().UnixMilli(), Level: "err", Message: t.Message, Progress: t.Progress})
				close(t.done)
			}
		} else {
			close(t.done)
		}
		if len(t.Logs) == 0 {
			t.Logs = append(t.Logs, TaskLogEntry{Time: t.Created, Level: "info", Message: "历史任务记录：此任务创建于详细日志功能上线前，仅保留任务摘要", Progress: t.Progress})
		}
		q.tasks.Store(t.ID, &t)
		restoredIDs[t.ID] = true
		q.evict(t.ID)
	}
	// 避免重启后新任务 id 与恢复的末段序号撞号：
	// ID 形如 T<毫秒>-<seq>，seq 应取历史 ID 里的最大序号+1，而不是数组长度——
	// 终态任务只保留最近 500 条，len(arr) 远小于历史实际 seq，同毫秒提交会生成重复 ID 覆盖旧任务。
	maxSeq := int64(len(arr))
	for id := range restoredIDs {
		if i := strings.LastIndex(id, "-"); i > 0 {
			if n, err := strconv.ParseInt(id[i+1:], 10, 64); err == nil && n > maxSeq {
				maxSeq = n
			}
		}
	}
	if q.seq.Load() < maxSeq {
		q.seq.Store(maxSeq)
	}
}

func (q *TaskQueue) flushLoop() {
	if q.flushTicker == nil {
		return
	}
	defer q.flushTicker.Stop()
	defer close(q.flushDone)
	for {
		select {
		case <-q.flushTicker.C:
			select {
			case <-q.dirtySignal: // 本轮有变更，合并写一次
				q.flush()
			default:
			}
		case <-q.dirtySignal:
			// 首个变更立即写盘，后续 1 秒内高频变化由 ticker 合并。
			q.flush()
			q.drainSignals()
		case <-q.stopFlush:
			q.drainSignals()
			q.flush()
			return
		}
	}
}

// drainSignals 清掉合并期间堆积的信号，避免一个 tick 触发多次写盘。
func (q *TaskQueue) drainSignals() {
	for {
		select {
		case <-q.dirtySignal:
		default:
			return
		}
	}
}

// Close 停止持久化循环并做最后一次写盘（优雅退出用；测试不会调用）。
func (q *TaskQueue) Close() {
	if q.stopFlush == nil {
		return
	}
	q.closeOnce.Do(func() { close(q.stopFlush) })
	if q.flushDone != nil {
		<-q.flushDone
	}
	q.flush()
}

// taskIDSeq 解析任务 ID 末段序号（T<毫秒>-<序号>），解析失败返回 0。
func taskIDSeq(id string) int64 {
	if i := strings.LastIndex(id, "-"); i > 0 {
		if n, err := strconv.ParseInt(id[i+1:], 10, 64); err == nil {
			return n
		}
	}
	return 0
}

// flush 基于 Task 快照写盘，避免 json.Marshal 与 SetVideo/SetPreview 并发 map/slice 竞态。
func (q *TaskQueue) flush() {
	if q.persistPath == "" {
		return
	}
	q.flushMu.Lock()
	defer q.flushMu.Unlock()
	snap := q.snapshotForPersist()
	b, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	if dir := filepath.Dir(q.persistPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	tmp := q.persistPath + ".tmp"
	if os.WriteFile(tmp, b, 0644) != nil {
		return
	}
	_ = os.Rename(tmp, q.persistPath)
}

// snapshotForPersist 写全部任务的快照：终态按 FIFO 在前（最多 maxTerminalTasks），
// 非终态（running/queued）也落盘，重启时统一转成 failed/interrupted，避免卡死。
func (q *TaskQueue) snapshotForPersist() []map[string]interface{} {
	q.terminalMu.Lock()
	ids := append([]string(nil), q.terminal...)
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		seen[id] = true
	}
	q.terminalMu.Unlock()
	out := make([]map[string]interface{}, 0, len(ids))
	for _, id := range ids {
		if v, ok := q.tasks.Load(id); ok {
			out = append(out, v.(*Task).ToMapWithLogs())
		}
	}
	// 正在排队/执行的任务也写入，重启后 load 会把它们标成失败终态。
	q.tasks.Range(func(k, v interface{}) bool {
		id := k.(string)
		if seen[id] {
			return true
		}
		out = append(out, v.(*Task).ToMapWithLogs())
		return true
	})
	return out
}

type TaskFunc func(t *Task, cb func(name string, pct float64, detail string)) error

// ResumeFunc 重启后用保存的 payload 重建任务执行体。
type ResumeFunc func(t *Task, payload map[string]interface{}, cb func(name string, pct float64, detail string)) error

// enqueue 把任务挂到所属账号的 FIFO 队列；同一账号满并发时保持 queued，其他账号不受影响。
func (q *TaskQueue) enqueue(t *Task) bool {
	lane := t.Lane
	if lane == "" {
		lane = t.Account
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	aq := q.accounts[lane]
	if aq == nil {
		aq = &accountQueue{}
		q.accounts[lane] = aq
	}
	if len(aq.pending) >= maxQueuedTasks {
		return false
	}
	aq.pending = append(aq.pending, t)
	q.dispatchLocked(lane, aq)
	return true
}

// dispatchLocked 在账号并发额度内启动排队任务。调用方必须持有 q.mu。
func (q *TaskQueue) dispatchLocked(account string, aq *accountQueue) {
	limit := q.concurrency
	if n := q.laneLimitLocked(account); n > 0 {
		limit = n
	}
	for aq.running < limit && len(aq.pending) > 0 {
		t := aq.pending[0]
		aq.pending = aq.pending[1:]
		if t.Cancelled() {
			continue
		}
		aq.running++
		go q.runAccountTask(account, t)
	}
}

func (q *TaskQueue) laneLimitLocked(lane string) int {
	if len(q.platformLimits) == 0 {
		return 0
	}
	if i := strings.LastIndex(lane, "|"); i >= 0 && i+1 < len(lane) {
		return q.platformLimits[lane[i+1:]]
	}
	return 0
}

// SetPlatformConcurrency 设置指定平台（lane 的 "账号|平台" 后缀）单账号任务并发数。
// 队列基础 concurrency 保持不变，其他平台仍按原默认值串行。
func (q *TaskQueue) SetPlatformConcurrency(platform string, n int) {
	platform = strings.TrimSpace(platform)
	if platform == "" {
		return
	}
	if n < 1 {
		n = 1
	}
	q.mu.Lock()
	if q.platformLimits == nil {
		q.platformLimits = map[string]int{}
	}
	q.platformLimits[platform] = n
	// 新上限可能让已有排队任务立即启动；逐 lane 重新派发。
	for lane, aq := range q.accounts {
		if strings.HasSuffix(lane, "|"+platform) {
			q.dispatchLocked(lane, aq)
		}
	}
	q.mu.Unlock()
}

func (q *TaskQueue) PlatformConcurrency() map[string]int {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make(map[string]int, len(q.platformLimits))
	for k, v := range q.platformLimits {
		out[k] = v
	}
	return out
}

// runAccountTask 执行一个已获得账号额度的任务，结束后释放该账号额度并继续调度。
func (q *TaskQueue) runAccountTask(account string, t *Task) {
	// 每个任务无论取消、异常、完成都必须登记回收并释放账号额度；evict 幂等。
	defer func() {
		q.mu.Lock()
		if aq := q.accounts[account]; aq != nil {
			if aq.running > 0 {
				aq.running--
			}
			q.dispatchLocked(account, aq)
			if aq.running == 0 && len(aq.pending) == 0 {
				delete(q.accounts, account)
			}
		}
		q.mu.Unlock()
	}()
	defer func() {
		// 已取消并立即被单条删除的任务不在映射中，不再把它的 ID 重新登记成 ghost 终态。
		if _, ok := q.tasks.Load(t.ID); ok {
			q.evict(t.ID)
		}
	}()

	// 排队期间被取消则不再执行任务体。
	if t.Cancelled() {
		return
	}
	t.start()
	if t.Cancelled() {
		return
	}
	cb := func(n string, pct float64, d string) { t.set("running", int(pct), n+" "+d) }
	func() {
		// 任务体 panic 不能带崩进程，也不能让任务永远停在 running：转 failed。
		defer func() {
			if r := recover(); r != nil {
				if t.Cancelled() || t.status() == "cancelled" {
					return
				}
				t.set("failed", -1, fmt.Sprintf("任务异常：%v", r))
			}
		}()
		err := t.fn(t, cb)
		// 取消信号可能在任务体执行期间到达：终态不得覆盖 cancelled。
		if t.Cancelled() || t.status() == "cancelled" {
			return
		}
		if err != nil {
			t.set("failed", -1, err.Error())
		} else {
			t.set("done", 100, "")
			t.AddLog("ok", "任务执行完成", 100)
		}
	}()
}

func (q *TaskQueue) Submit(name, action, account string, fn TaskFunc) *Task {
	return q.SubmitInLane(name, action, account, account, fn)
}

// SubmitInLane 提交到指定调度通道（如 账号+平台）。同一通道内最多 concurrency 个并发，
// 不同通道（不同账号或同一账号的不同平台）互不阻塞。lane 为空时退回 account。
func (q *TaskQueue) SubmitInLane(name, action, account, lane string, fn TaskFunc) *Task {
	return q.SubmitInLaneWithPayload(name, action, account, lane, nil, fn)
}

// SubmitInLaneWithPayload 与 SubmitInLane 相同，但在入队启动前写入 payload 副本。
// 避免任务启动极快时读到空 payload（例如验证码记录/重启续跑依赖原任务参数）。
func (q *TaskQueue) SubmitInLaneWithPayload(name, action, account, lane string, payload map[string]interface{}, fn TaskFunc) *Task {
	if lane == "" {
		lane = account
	}
	var payloadCopy map[string]interface{}
	if len(payload) > 0 {
		payloadCopy = make(map[string]interface{}, len(payload))
		for k, v := range payload {
			payloadCopy[k] = v
		}
	}
	id := fmt.Sprintf("T%d-%d", time.Now().UnixMilli(), q.seq.Add(1))
	now := time.Now().UnixMilli()
	t := &Task{ID: id, Name: name, Account: account, Lane: lane, Action: action, Status: "queued", Created: now, done: make(chan struct{}), fn: fn, q: q,
		Payload: payloadCopy,
		Logs:    []TaskLogEntry{{Time: now, Level: "info", Message: "任务已提交，等待执行", Progress: 0}}}
	q.tasks.Store(id, t)
	if !q.enqueue(t) {
		// 单账号排队达到上限：直接以失败终态返回，避免无界堆积。
		t.set("failed", -1, "任务队列已满")
		q.evict(id)
	}
	select {
	case q.dirtySignal <- struct{}{}:
	default:
	}
	return t
}

// SetLane 为尚未入队的恢复任务设置调度通道（重启恢复时按 payload 的平台信息补齐）。
func (q *TaskQueue) SetLane(id, lane string) bool {
	v, ok := q.tasks.Load(id)
	if !ok {
		return false
	}
	t := v.(*Task)
	t.mu.Lock()
	t.Lane = lane
	t.mu.Unlock()
	return true
}

// evict 把已结束任务登记入 FIFO 列表，超过上限时删除最旧的。
func (q *TaskQueue) evict(id string) {
	q.terminalMu.Lock()
	defer q.terminalMu.Unlock()
	if q.terminalSet[id] {
		return
	}
	q.terminalSet[id] = true
	q.terminal = append(q.terminal, id)
	if len(q.terminal) > maxTerminalTasks {
		old := q.terminal[0]
		q.terminal = q.terminal[1:]
		delete(q.terminalSet, old)
		q.tasks.Delete(old)
	}
	select {
	case q.dirtySignal <- struct{}{}:
	default:
	}
}

func (q *TaskQueue) Get(id string) map[string]interface{} {
	if v, ok := q.tasks.Load(id); ok {
		return v.(*Task).ToMap()
	}
	return nil
}

// Logs 返回指定任务的详细日志副本；第二个返回值表示任务是否存在。
func (q *TaskQueue) Logs(id string) ([]TaskLogEntry, bool) {
	if v, ok := q.tasks.Load(id); ok {
		return v.(*Task).LogsSnapshot(), true
	}
	return nil, false
}

// GetWithLogs 在同一任务快照中返回摘要与完整详细日志，避免两次查表之间被删除导致状态错位。
func (q *TaskQueue) GetWithLogs(id string) (map[string]interface{}, []TaskLogEntry, bool) {
	if v, ok := q.tasks.Load(id); ok {
		task, logs := v.(*Task).snapshotWithLogs()
		return task, logs, true
	}
	return nil, nil, false
}

// Delete 删除单个任务记录及其详细日志。运行中/排队中的任务需要先取消，避免留下无主 goroutine。
// 已结束任务删除后同步从 tasks.json 移除。
func (q *TaskQueue) Delete(id string) (bool, string) {
	v, ok := q.tasks.Load(id)
	if !ok {
		return false, "任务不存在"
	}
	t := v.(*Task)
	if st := t.status(); !isTerminal(st) {
		return false, "运行中或排队中的任务请先取消，再删除记录"
	}
	q.tasks.Delete(id)
	q.terminalMu.Lock()
	out := q.terminal[:0]
	for _, tid := range q.terminal {
		if tid != id {
			out = append(out, tid)
		}
	}
	q.terminal = out
	delete(q.terminalSet, id)
	q.terminalMu.Unlock()
	select {
	case q.dirtySignal <- struct{}{}:
	default:
	}
	return true, ""
}

func (q *TaskQueue) List(status string) []map[string]interface{} {
	out := []map[string]interface{}{}
	q.tasks.Range(func(k, v interface{}) bool {
		t := v.(*Task)
		if status == "" || t.status() == status {
			out = append(out, t.ToMap())
		}
		return true
	})
	return out
}

func (q *TaskQueue) Cancel(id string) bool {
	if v, ok := q.tasks.Load(id); ok {
		return v.(*Task).cancel()
	}
	return false
}

// ClearFinished 清除所有已结束（done/failed/cancelled）的任务，返回清除数量。
// 运行中和排队中的任务不受影响。
func (q *TaskQueue) ClearFinished() int {
	n := 0
	q.tasks.Range(func(k, v interface{}) bool {
		st := v.(*Task).status()
		if st == "done" || st == "failed" || st == "cancelled" {
			q.tasks.Delete(k)
			n++
		}
		return true
	})
	q.terminalMu.Lock()
	q.terminal = q.terminal[:0]
	q.terminalSet = map[string]bool{}
	q.terminalMu.Unlock()
	if n > 0 {
		select {
		case q.dirtySignal <- struct{}{}:
		default:
		}
	}
	return n
}

func (q *TaskQueue) Stats() map[string]interface{} {
	c := map[string]int{"running": 0, "done": 0, "failed": 0, "queued": 0, "cancelled": 0, "total": 0}
	q.tasks.Range(func(k, v interface{}) bool {
		c[v.(*Task).status()]++
		c["total"]++
		return true
	})
	return map[string]interface{}{"running": c["running"], "done": c["done"], "failed": c["failed"],
		"queued": c["queued"], "cancelled": c["cancelled"], "total": c["total"]}
}

// Concurrency 返回单账号最大并行任务数（不是全进程并发上限）。
func (q *TaskQueue) Concurrency() int { return q.concurrency }
