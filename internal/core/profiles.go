// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// CourseRow 课程行。
type CourseRow struct {
	Platform string
	Key      string
	Name     string
	Status   string
	Total    int
	Done     int
	Extra    map[string]string
}

func (r *CourseRow) Pct() float64 {
	if r.Total <= 0 {
		return 0
	}
	return float64(r.Done) / float64(r.Total) * 100
}
func (r *CourseRow) Brushable() bool { return r.Total > 0 && r.Done < r.Total }

// HomeworkItem 作业项。
type HomeworkItem struct {
	Platform    string
	Course      string
	Name        string
	State       string
	Key         string
	Category    string // teacher=老师布置的作业，taskpoint=刷课章节任务点作业，other=其他内容
	CourseIndex int
	Extra       map[string]string
}

// Profile 账号档案。
type Profile struct {
	Slug string
	Dir  string
}

func (p Profile) StateDir() string { return filepath.Join(p.Dir, "state") }

// NamePath 账号显示名文件（slug 是目录名不可改，显示名单独存）。
func (p Profile) NamePath() string { return filepath.Join(p.Dir, "name.txt") }

// DisplayName 读取显示名，不存在时回落到 slug。
func (p Profile) DisplayName() string {
	b, err := os.ReadFile(p.NamePath())
	if err != nil {
		return p.Slug
	}
	if s := strings.TrimSpace(string(b)); s != "" {
		return s
	}
	return p.Slug
}

// SetDisplayName 写入显示名（只改名，不动 slug 目录，登录态不丢）。
func (p *Profiles) SetDisplayName(slug, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("名称不能为空")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !ValidSlug(slug) {
		return fmt.Errorf("无效的档案名：%q", slug)
	}
	prof := p.profileLocked(slug)
	if _, err := os.Stat(prof.Dir); err != nil {
		return fmt.Errorf("档案不存在：%q", slug)
	}
	return atomicWrite(prof.NamePath(), []byte(name))
}

// profileLocked 调用方须持锁。
func (p *Profiles) profileLocked(slug string) Profile {
	if !ValidSlug(slug) {
		slug = "default"
	}
	return Profile{slug, filepath.Join(p.ProfilesDir(), slug)}
}

// Profiles 管理 profiles/<slug>/。
// mu 串行化 current.txt 与档案目录的读改写，避免并发 Delete/Switch 交叉覆盖。
type Profiles struct {
	Root string
	mu   sync.RWMutex
}

func NewProfiles(root string) *Profiles {
	p := &Profiles{Root: root}
	// Current() 默认回落 default，确保它的目录存在，避免首次登录/刷课写 state 失败。
	for _, sub := range []string{"state", "logs"} {
		_ = os.MkdirAll(filepath.Join(p.ProfilesDir(), "default", sub), 0755)
	}
	return p
}
func (p *Profiles) ProfilesDir() string { return filepath.Join(p.Root, "profiles") }
func (p *Profiles) CurrentFile() string { return filepath.Join(p.Root, "current.txt") }

func (p *Profiles) Current() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.currentLocked()
}

// currentLocked 调用方须持读锁或写锁。
func (p *Profiles) currentLocked() string {
	b, err := os.ReadFile(p.CurrentFile())
	if err != nil {
		return "default"
	}
	s := strings.TrimSpace(string(b))
	if s == "" || !ValidSlug(s) {
		return "default"
	}
	return s
}

func (p *Profiles) Switch(slug string) error {
	if !ValidSlug(slug) {
		return fmt.Errorf("无效的档案名：%q", slug)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.switchLocked(slug)
}

// switchLocked 调用方须持写锁；原子替换 current.txt。
func (p *Profiles) switchLocked(slug string) error {
	return atomicWrite(p.CurrentFile(), []byte(slug))
}

func (p *Profiles) List() [][]string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.listLocked()
}

// listLocked 调用方须持锁。
func (p *Profiles) listLocked() [][]string {
	entries, err := os.ReadDir(p.ProfilesDir())
	if err != nil {
		return nil
	}
	out := [][]string{}
	cur := p.currentLocked()
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		slug := e.Name()
		name := Profile{slug, filepath.Join(p.ProfilesDir(), slug)}.DisplayName()
		// created 用目录 modtime
		created := "0"
		if st, err := e.Info(); err == nil {
			created = strconv.FormatInt(st.ModTime().UnixMilli(), 10)
		}
		flag := "0"
		if slug == cur {
			flag = "1"
		}
		out = append(out, []string{slug, name, created, flag})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][2] < out[j][2] })
	return out
}

func (p *Profiles) Create(name string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	slug := safeSlug(strings.TrimSpace(name))
	if slug == "" || !ValidSlug(slug) {
		return "", fmt.Errorf("无效的档案名：%q", name)
	}
	dir := filepath.Join(p.ProfilesDir(), slug)
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0755); err != nil {
		return "", err
	}
	// 保存用户输入的显示名（保留原始输入，slug 才是规范化目录名）。
	_ = atomicWrite(filepath.Join(dir, "name.txt"), []byte(strings.TrimSpace(name)))
	return slug, nil
}

func (p *Profiles) Delete(slug string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !ValidSlug(slug) {
		return false
	}
	dir := p.Profile(slug).Dir
	if _, err := os.Stat(dir); err != nil {
		return false
	}
	if err := os.RemoveAll(dir); err != nil {
		return false
	}
	// 删除的是当前账号：切换到剩余第一个档案（无则写空，让 Current() 回落到 default）
	// 全程在写锁内用 Locked 版本，避免重入死锁与并发交叉覆盖 current.txt。
	if slug == p.currentLocked() {
		remain := p.listLocked()
		if len(remain) > 0 {
			_ = p.switchLocked(remain[0][0])
		} else {
			_ = atomicWrite(p.CurrentFile(), []byte(""))
		}
	}
	return true
}

func (p *Profiles) Profile(slug string) Profile {
	return p.profileLocked(slug)
}

// windowsReserved 是 Windows 保留设备名（大小写不敏感），不能作为目录名。
var windowsReserved = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// ValidSlug 判断 slug 是否可作为档案目录名，防止路径遍历与 Windows 保留名坑。
func ValidSlug(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	if filepath.Base(s) != s || filepath.IsAbs(s) {
		return false
	}
	if strings.TrimSpace(s) != s || strings.HasSuffix(s, ".") {
		return false // 首尾空白 / 尾点在 Windows 会被静默规范化
	}
	if windowsReserved[strings.ToLower(s)] {
		return false
	}
	return s == safeSlug(s)
}

func safeSlug(s string) string {
	out := []rune{}
	for _, r := range s {
		if r == '<' || r == '>' || r == ':' || r == '"' || r == '/' || r == '\\' || r == '|' || r == '?' || r == '*' {
			continue
		}
		if r <= 31 || r == 127 {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// LoginStatus 三平台登录态（文件存在即 true，三态校验另做）。
type LoginStatus struct{ Zhs, Icve, Chaoxing bool }

func (p *Profiles) LoginStatus() LoginStatus {
	return p.ProfileLoginStatus(p.Current())
}

// ProfileLoginStatus 读取指定档案的三平台登录态（文件存在即 true）。
func (p *Profiles) ProfileLoginStatus(slug string) LoginStatus {
	dir := p.Profile(slug).StateDir()
	zhs := fileExists(filepath.Join(dir, "cookies.json"))
	icve := fileExists(filepath.Join(dir, "session.json")) || fileExists(filepath.Join(dir, "mooc_token.json"))
	cx := fileExists(filepath.Join(dir, "chaoxing_cookies.txt"))
	return LoginStatus{zhs, icve, cx}
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }
