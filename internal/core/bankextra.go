package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// ManualBank 手动题库：题干→答案，存 web-data/manual-answers.json。
// mu 串行化 load→改→save，避免并发 Put 丢失更新，也避免读时踩到半写文件。
type ManualBank struct {
	Path string
	mu   sync.RWMutex
}

func NewManualBank(root string) *ManualBank {
	return &ManualBank{Path: filepath.Join(root, "web-data", "manual-answers.json")}
}

var normRe = regexp.MustCompile(`[\s。.，,；;：:?？、]+`)
var tagRe = regexp.MustCompile(`<[^>]+>`)

func normTitle(s string) string {
	return strings.ToLower(normRe.ReplaceAllString(tagRe.ReplaceAllString(s, ""), ""))
}

func (b *ManualBank) load() map[string]string {
	out := map[string]string{}
	if raw, err := os.ReadFile(b.Path); err == nil {
		for k, v := range JObj(Parse(string(raw))) {
			out[normTitle(k)] = fmt.Sprint(v)
		}
	}
	return out
}
func (b *ManualBank) save(m map[string]string) {
	_ = os.MkdirAll(filepath.Dir(b.Path), 0755)
	toAny := map[string]interface{}{}
	for k, v := range m {
		toAny[k] = v
	}
	_ = atomicWrite(b.Path, []byte(Dump(toAny)))
}
func (b *ManualBank) All() map[string]string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.load()
}
func (b *ManualBank) Get(title string) string {
	n := normTitle(title)
	if n == "" {
		return ""
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	m := b.load()
	if v := m[n]; v != "" {
		return v
	}
	for k, v := range m {
		if v != "" && (strings.Contains(n, k) || strings.Contains(k, n)) {
			return v
		}
	}
	return ""
}
func (b *ManualBank) Put(title, answer string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.load()
	if answer == "" {
		delete(m, normTitle(title))
	} else {
		m[normTitle(title)] = answer
	}
	b.save(m)
}

// BankCacheEntry 题库缓存查看条目。
type BankCacheEntry struct {
	QType   string `json:"qtype"`
	Title   string `json:"title"`
	Answer  string `json:"answer"`
	Account string `json:"account"`
	TS      int64  `json:"ts"`
	Source  string `json:"source"`
}

// ScanBankCache 汇总各档案 + 共享缓存。
func ScanBankCache(root string, profiles *Profiles) []BankCacheEntry {
	out := []BankCacheEntry{}
	seen := map[string]bool{}
	add := func(path, acc string) {
		raw, err := os.ReadFile(path)
		if err != nil {
			return
		}
		st, _ := os.Stat(path)
		var ts int64
		if st != nil {
			ts = st.ModTime().UnixMilli()
		}
		for k, v := range JObj(Parse(string(raw))) {
			qtype, title := "", k
			if i := strings.Index(k, "|"); i > 0 {
				qtype, title = k[:i], k[i+1:]
			}
			if seen[qtype+"|"+title] {
				continue
			}
			seen[qtype+"|"+title] = true
			// 只暴露相对 root 的路径，避免把宿主绝对路径泄漏给 Web 前端。
			source := acc
			if rel, e := filepath.Rel(root, path); e == nil && !strings.HasPrefix(rel, "..") {
				source = rel
			}
			out = append(out, BankCacheEntry{qtype, title, fmt.Sprint(v), acc, ts, source})
		}
	}
	for _, p := range profiles.List() {
		add(filepath.Join(profiles.Profile(p[0]).StateDir(), "question-bank.json"), p[0])
	}
	add(filepath.Join(root, "shared", "question-bank.json"), "共享")
	sort.Slice(out, func(i, j int) bool { return out[i].TS > out[j].TS })
	return out
}
