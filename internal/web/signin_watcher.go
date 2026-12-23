// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package web

// 学习通签到截图监听：
//   监听指定文件夹（默认系统截图文件夹）中新出现/修改的图片，服务端本地解码二维码；
//   识别到 SIGNIN 签到码后覆盖本地 enc/code 缓存，并让选中的其他账号按队列顺序复用。

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"coursehub/internal/core"
	"coursehub/internal/platform"
)

// 测试可调小轮询间隔；稳定两拍后才处理，避免读取正在写入的截图。
var signWatchPollInterval = 600 * time.Millisecond

const signWatchStableTicks = 2

type signWatchFileStamp struct {
	size    int64
	modNano int64
}

type signWatchPending struct {
	stamp signWatchFileStamp
	count int
}

type signWatchJob struct {
	Account string
	CacheID string
	File    string
	Enc     string
	Code    string
}

// SignWatchEvent 一条监听/自动签到事件。
type SignWatchEvent struct {
	Time         int64  `json:"time"`
	Kind         string `json:"kind"` // found / success / error / skip
	File         string `json:"file,omitempty"`
	ActiveID     string `json:"activeId,omitempty"`
	Account      string `json:"account,omitempty"`
	CacheID      string `json:"cacheId,omitempty"`
	OK           bool   `json:"ok"`
	Skipped      bool   `json:"skipped,omitempty"`
	Message      string `json:"message"`
	CourseName   string `json:"courseName,omitempty"`
	ActivityName string `json:"activityName,omitempty"`
}

// SigninWatcher 签到截图监听与自动复用队列。
type SigninWatcher struct {
	srv *Server

	mu             sync.Mutex
	running        bool
	stopping       bool
	dir            string
	accounts       []string
	stopCh         chan struct{}
	doneCh         chan struct{}
	wakeCh         chan struct{}
	seen           map[string]signWatchFileStamp
	pending        map[string]signWatchPending
	queue          []signWatchJob
	queued         map[string]bool
	events         []SignWatchEvent
	currentAccount string
	lastFile       string
	lastCacheID    string
	lastQRAt       int64
	lastError      string
}

func NewSigninWatcher(s *Server) *SigninWatcher {
	return &SigninWatcher{
		srv: s, wakeCh: make(chan struct{}, 1),
		seen: map[string]signWatchFileStamp{}, pending: map[string]signWatchPending{},
		queued: map[string]bool{},
	}
}

// DefaultDir 默认优先使用系统截图目录；找不到时回落到数据根下的 qr-inbox。
func (w *SigninWatcher) DefaultDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, c := range []string{
			filepath.Join(home, "Pictures", "Screenshots"),
			filepath.Join(home, "OneDrive", "Pictures", "Screenshots"),
			filepath.Join(home, "OneDrive", "图片", "屏幕截图"),
			filepath.Join(home, "图片", "屏幕截图"),
		} {
			if fi, err := os.Stat(c); err == nil && fi.IsDir() {
				return c
			}
		}
	}
	return filepath.Join(w.srv.root, "web-data", "qr-inbox")
}

// defaultAccounts 默认选中所有已保存学习通 Cookie 的档案。
func (w *SigninWatcher) defaultAccounts() []string {
	out := []string{}
	for _, p := range w.srv.profiles.List() {
		slug := p[0]
		if _, err := os.Stat(filepath.Join(w.srv.profiles.Profile(slug).StateDir(), "chaoxing_cookies.txt")); err == nil {
			out = append(out, slug)
		}
	}
	return out
}

func normalizeWatchAccounts(accs []string) []string {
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

func splitSignWatchAccounts(raw string) []string {
	return normalizeWatchAccounts(strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\t' || r == ' ' }))
}

func snapshotSignWatchDir(dir string) map[string]signWatchFileStamp {
	out := map[string]signWatchFileStamp{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, ent := range entries {
		if ent.IsDir() || !isSignWatchImage(ent.Name()) {
			continue
		}
		if fi, err := ent.Info(); err == nil {
			p := filepath.Join(dir, ent.Name())
			out[p] = signWatchFileStamp{size: fi.Size(), modNano: fi.ModTime().UnixNano()}
		}
	}
	return out
}

func isSignWatchImage(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

// Start 启动监听：已有图片只记基线不处理；之后新增/修改的图片才会自动识别。
func (w *SigninWatcher) Start(dir string, accounts []string) error {
	w.Stop()
	if strings.TrimSpace(dir) == "" {
		dir = w.DefaultDir()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("监听目录无效：%v", err)
	}
	if fi, err := os.Stat(abs); err == nil {
		if !fi.IsDir() {
			return fmt.Errorf("监听路径不是文件夹：%s", abs)
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(abs, 0755); err != nil {
			return fmt.Errorf("创建监听目录失败：%v", err)
		}
	} else {
		return fmt.Errorf("读取监听目录失败：%v", err)
	}
	accs := normalizeWatchAccounts(accounts)
	if len(accs) == 0 {
		accs = normalizeWatchAccounts(w.defaultAccounts())
	}
	if len(accs) == 0 {
		return fmt.Errorf("请至少选择一个学习通账号用于自动签到")
	}

	w.mu.Lock()
	w.running = true
	w.stopping = false
	w.dir = abs
	w.accounts = accs
	w.stopCh = make(chan struct{})
	w.doneCh = make(chan struct{})
	w.wakeCh = make(chan struct{}, 1)
	w.seen = snapshotSignWatchDir(abs)
	w.pending = map[string]signWatchPending{}
	w.queue = nil
	w.queued = map[string]bool{}
	w.events = nil
	w.currentAccount = ""
	w.lastFile = ""
	w.lastCacheID = ""
	w.lastQRAt = 0
	w.lastError = ""
	stopCh, doneCh := w.stopCh, w.doneCh
	w.mu.Unlock()

	go func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); w.pollLoop(stopCh) }()
		go func() { defer wg.Done(); w.workerLoop(stopCh) }()
		wg.Wait()
		close(doneCh)
	}()
	return nil
}

// Stop 停止监听并等待轮询/队列 worker 退出。
func (w *SigninWatcher) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	if !w.stopping {
		w.stopping = true
		close(w.stopCh)
	}
	done := w.doneCh
	w.mu.Unlock()
	<-done
	w.mu.Lock()
	w.running = false
	w.stopping = false
	w.currentAccount = ""
	w.mu.Unlock()
}

func (w *SigninWatcher) Dir() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dir
}

func (w *SigninWatcher) Accounts() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.accounts...)
}

func (w *SigninWatcher) pollLoop(stopCh <-chan struct{}) {
	t := time.NewTicker(signWatchPollInterval)
	defer t.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-t.C:
			w.pollOnce()
		}
	}
}

func (w *SigninWatcher) pollOnce() {
	w.mu.Lock()
	dir := w.dir
	seen := map[string]signWatchFileStamp{}
	for k, v := range w.seen {
		seen[k] = v
	}
	pending := map[string]signWatchPending{}
	for k, v := range w.pending {
		pending[k] = v
	}
	w.mu.Unlock()

	entries, err := os.ReadDir(dir)
	if err != nil {
		w.mu.Lock()
		w.lastError = "读取监听目录失败：" + err.Error()
		w.mu.Unlock()
		return
	}
	ready := []string{}
	for _, ent := range entries {
		if ent.IsDir() || !isSignWatchImage(ent.Name()) {
			continue
		}
		p := filepath.Join(dir, ent.Name())
		fi, err := ent.Info()
		if err != nil {
			continue
		}
		st := signWatchFileStamp{size: fi.Size(), modNano: fi.ModTime().UnixNano()}
		if old, ok := seen[p]; ok && old == st {
			delete(pending, p)
			continue
		}
		oldP := pending[p]
		if oldP.stamp == st {
			oldP.count++
			pending[p] = oldP
		} else {
			pending[p] = signWatchPending{stamp: st, count: 1}
		}
		if pending[p].count >= signWatchStableTicks {
			seen[p] = st
			delete(pending, p)
			ready = append(ready, p)
		}
	}
	w.mu.Lock()
	w.seen = seen
	w.pending = pending
	w.mu.Unlock()
	for _, p := range ready {
		select {
		case <-w.stopCh:
			return
		default:
		}
		w.processImage(p)
	}
}

func (w *SigninWatcher) workerLoop(stopCh <-chan struct{}) {
	for {
		select {
		case <-stopCh:
			return
		case <-w.wakeCh:
			for {
				select {
				case <-stopCh:
					return
				default:
				}
				job, ok := w.popJob()
				if !ok {
					break
				}
				w.processJob(job)
			}
		}
	}
}

func (w *SigninWatcher) popJob() (signWatchJob, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.queue) == 0 {
		return signWatchJob{}, false
	}
	job := w.queue[0]
	w.queue = w.queue[1:]
	return job, true
}

func (w *SigninWatcher) wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}

func (w *SigninWatcher) enqueue(account, cacheID, file, enc, code string) {
	key := account + "|" + cacheID
	w.mu.Lock()
	if !w.running || w.queued[key] {
		w.mu.Unlock()
		return
	}
	w.queued[key] = true
	w.queue = append(w.queue, signWatchJob{Account: account, CacheID: cacheID, File: file, Enc: enc, Code: code})
	w.mu.Unlock()
	w.wake()
}

func (w *SigninWatcher) addEvent(ev SignWatchEvent) {
	if ev.Time == 0 {
		ev.Time = time.Now().UnixMilli()
	}
	w.mu.Lock()
	if ev.File != "" {
		w.lastFile = filepath.Base(ev.File)
	}
	w.events = append(w.events, ev)
	if len(w.events) > 60 {
		w.events = w.events[len(w.events)-60:]
	}
	w.mu.Unlock()
}

func (w *SigninWatcher) processImage(path string) {
	text, err := decodeSignQRFile(path)
	if err != nil || text == "" {
		w.addEvent(SignWatchEvent{Kind: "skip", File: path, Skipped: true, Message: "截图中未识别到二维码"})
		return
	}
	parsed, err := platform.ParseCxSignQR(text)
	if err != nil {
		w.addEvent(SignWatchEvent{Kind: "skip", File: path, Skipped: true, Message: "不是学习通签到二维码：" + err.Error()})
		return
	}
	if parsed.Enc == "" && parsed.Code == "" {
		w.addEvent(SignWatchEvent{Kind: "skip", File: path, Skipped: true, Message: "二维码缺少 enc/code，无法用于签到"})
		return
	}
	item, err := w.srv.signQRCache.Put(core.CachedSignQR{
		ActiveID: parsed.ActiveID, Enc: parsed.Enc, Code: parsed.Code, CourseID: parsed.CourseID,
		Raw: parsed.Raw, Canonical: parsed.Canonical, Source: "folder",
	})
	if err != nil {
		w.addEvent(SignWatchEvent{Kind: "error", File: path, Message: "保存二维码缓存失败：" + err.Error()})
		return
	}
	w.mu.Lock()
	w.lastCacheID = item.ID
	w.lastQRAt = time.Now().UnixMilli()
	w.lastError = ""
	accounts := append([]string(nil), w.accounts...)
	w.mu.Unlock()
	w.addEvent(SignWatchEvent{Kind: "found", File: path, ActiveID: item.ActiveID, CacheID: item.ID, OK: true,
		Message: fmt.Sprintf("发现新二维码，已更新本地缓存 · 准备为 %d 个账号排队复用", len(accounts))})
	w.srv.log("info", "签到截图监听：识别到新二维码，已覆盖缓存并排队 "+strconvItoa(len(accounts))+" 个账号")
	for _, acc := range accounts {
		w.enqueue(acc, item.ID, path, item.Enc, item.Code)
	}
}

func strconvItoa(n int) string { return fmt.Sprintf("%d", n) }

func (w *SigninWatcher) processJob(job signWatchJob) {
	key := job.Account + "|" + job.CacheID
	defer func() {
		w.mu.Lock()
		delete(w.queued, key)
		w.currentAccount = ""
		w.mu.Unlock()
	}()
	w.mu.Lock()
	w.currentAccount = job.Account
	w.mu.Unlock()

	item, ok := w.srv.signQRCache.Get(job.CacheID)
	if !ok && job.Enc != "" {
		// placeholder enc:xxx 在首次提交被绑定为 activeId 后，旧的排队任务按 enc/code 找回最新缓存。
		for _, it := range w.srv.signQRCache.List(100) {
			if it.Enc == job.Enc && it.Code == job.Code {
				item, ok = it, true
				break
			}
		}
	}
	if !ok {
		w.addEvent(SignWatchEvent{Kind: "skip", File: job.File, Account: job.Account, CacheID: job.CacheID,
			Skipped: true, Message: "缓存已过期或被移除，跳过"})
		return
	}
	if w.srv.SigninQRFn == nil {
		w.addEvent(SignWatchEvent{Kind: "error", File: job.File, Account: job.Account, Message: "签到功能未接入"})
		return
	}
	res, err := w.srv.SigninQRFn(job.Account, platform.CxSignRequest{
		Raw: item.Raw, ActiveID: item.ActiveID, Enc: item.Enc, Code: item.Code, CourseID: item.CourseID,
	})
	if err != nil {
		w.addEvent(SignWatchEvent{Kind: "error", File: job.File, Account: job.Account, CacheID: item.ID,
			ActiveID: item.ActiveID, Message: "签到失败：" + err.Error()})
		w.srv.logStore.Add("err", "截图监听自动签到失败："+err.Error(), job.Account, "chaoxing", "signin")
		return
	}
	if res.Expired {
		w.srv.signQRCache.Delete(item.ID)
		w.mu.Lock()
		if w.lastCacheID == item.ID {
			w.lastCacheID = ""
		}
		w.mu.Unlock()
		w.addEvent(SignWatchEvent{Kind: "error", File: job.File, Account: job.Account, CacheID: item.ID,
			ActiveID: item.ActiveID, Message: "二维码已过期，已移除失效缓存并跳过后续账号"})
		w.srv.logStore.Add("warn", "截图监听：二维码已过期", job.Account, "chaoxing", "signin")
		return
	}
	if res.OK {
		usedID := item.ID
		if res.ActivityID != "" && res.ActivityID != item.ID {
			if bound, e := w.srv.signQRCache.Put(core.CachedSignQR{
				ActiveID: res.ActivityID, Enc: item.Enc, Code: item.Code, CourseID: res.CourseID,
				Raw: item.Raw, Canonical: item.Canonical, Source: item.Source,
			}); e == nil {
				usedID = bound.ID
			}
		}
		w.srv.signQRCache.MarkUsed(usedID)
		w.mu.Lock()
		if w.lastCacheID == item.ID {
			w.lastCacheID = usedID
		}
		w.mu.Unlock()
		msg := res.Message
		if res.AlreadySigned {
			msg = "已签到，无需重复提交"
		} else if msg == "" || strings.EqualFold(msg, "success") {
			msg = "签到成功"
		}
		w.addEvent(SignWatchEvent{Kind: "success", File: job.File, Account: job.Account, CacheID: usedID,
			ActiveID: item.ActiveID, OK: true, Message: msg, CourseName: res.CourseName, ActivityName: res.ActivityName})
		w.srv.logStore.Add("ok", "截图监听自动签到成功："+firstNonEmpty(res.CourseName, item.ActiveID), job.Account, "chaoxing", "signin")
		return
	}
	w.addEvent(SignWatchEvent{Kind: "error", File: job.File, Account: job.Account, CacheID: item.ID,
		ActiveID: item.ActiveID, Message: "签到未成功：" + firstNonEmpty(res.Message, "平台未返回成功")})
	w.srv.logStore.Add("warn", "截图监听自动签到未成功："+res.Message, job.Account, "chaoxing", "signin")
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// Status 返回供前端轮询的监听状态。
func (w *SigninWatcher) Status() map[string]interface{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	events := make([]SignWatchEvent, 0, len(w.events))
	for i := len(w.events) - 1; i >= 0; i-- {
		events = append(events, w.events[i])
	}
	accounts := append([]string(nil), w.accounts...)
	if len(accounts) == 0 {
		accounts = normalizeWatchAccounts(w.defaultAccounts())
	}
	dir := w.dir
	if dir == "" {
		dir = w.DefaultDir()
	}
	return core.M("ok", true, "running", w.running, "dir", dir, "defaultDir", w.DefaultDir(),
		"accounts", accounts, "defaultAccounts", normalizeWatchAccounts(w.defaultAccounts()),
		"queueCount", len(w.queue), "currentAccount", w.currentAccount,
		"lastFile", w.lastFile, "lastCacheID", w.lastCacheID, "lastQRAt", w.lastQRAt,
		"lastError", w.lastError, "events", events)
}

// decodeSignQRFile 纯 Go 解码二维码图片（支持 PNG/JPEG/GIF）。
func decodeSignQRFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	return decodeSignQRImage(img), nil
}

func decodeSignQRImage(img image.Image) string {
	try := func(im image.Image) string {
		if im == nil {
			return ""
		}
		bmp, err := gozxing.NewBinaryBitmapFromImage(im)
		if err != nil {
			return ""
		}
		res, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
		if err != nil || res == nil {
			return ""
		}
		return strings.TrimSpace(res.GetText())
	}
	if text := try(img); text != "" {
		return text
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxInt(w, h) > 2400 {
		for _, limit := range []int{2000, 1200} {
			if maxInt(w, h) > limit {
				if text := try(scaleNearestImage(img, limit)); text != "" {
					return text
				}
			}
		}
	}
	cur := img
	for i := 0; i < 3; i++ {
		cur = rotate90Image(cur)
		if text := try(cur); text != "" {
			return text
		}
	}
	return ""
}

func rotate90Image(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(h-1-y, x, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func scaleNearestImage(src image.Image, maxSide int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || maxSide <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	scale := float64(maxSide) / float64(maxInt(sw, sh))
	if scale > 1 {
		scale = 1
	}
	dw := maxInt(1, int(float64(sw)*scale+0.5))
	dh := maxInt(1, int(float64(sh)*scale+0.5))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}
