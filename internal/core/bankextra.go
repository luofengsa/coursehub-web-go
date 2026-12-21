// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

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

// NormalizeQuestion 规范化题干用于题库唯一 key（去标点/空白/小写），同一题只存一条。
func NormalizeQuestion(s string) string { return normTitle(s) }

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
	// 关键字匹配：只接受足够长的 key（避免单字/短词乱命中），且取最长的匹配项
	// （最接近完整题干），不用 map 遍历的第一个，降低随机返回错误答案的概率。
	bestK, bestV := "", ""
	for k, v := range m {
		kn := normTitle(k)
		if v == "" || len(kn) < 6 {
			continue
		}
		if strings.Contains(n, kn) || strings.Contains(kn, n) {
			if len(kn) > len(bestK) {
				bestK, bestV = kn, v
			}
		}
	}
	return bestV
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

// AiBank AI 答题缓存：AI 答过的题落盘，下次直接命中，避免重复付费请求。
// 优先级：题库(question-bank) → 手动题库(manual) → AI题库(ai-answers) → AI 实时查询。
// 存 web-data/ai-answers.json，结构与 ManualBank 一致（题干归一化→答案）。
type AiBank struct {
	Path string
	mu   sync.RWMutex
}

func NewAiBank(root string) *AiBank {
	return &AiBank{Path: filepath.Join(root, "web-data", "ai-answers.json")}
}

func (b *AiBank) load() map[string]string {
	out := map[string]string{}
	if raw, err := os.ReadFile(b.Path); err == nil {
		for k, v := range JObj(Parse(string(raw))) {
			out[k] = fmt.Sprint(v) // 保留原始题干作 key，前端可读、不乱码
		}
	}
	return out
}
func (b *AiBank) save(m map[string]string) {
	_ = os.MkdirAll(filepath.Dir(b.Path), 0755)
	toAny := map[string]interface{}{}
	for k, v := range m {
		toAny[k] = v
	}
	_ = atomicWrite(b.Path, []byte(Dump(toAny)))
}

// All 返回 AI 题库全部条目（原始题干→答案），供前端查看。
func (b *AiBank) All() map[string]string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.load()
}

func (b *AiBank) Get(title string) string {
	n := normTitle(title)
	if n == "" {
		return ""
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	m := b.load()
	if v := m[title]; v != "" { // 精确命中原始 key
		return v
	}
	bestK, bestV := "", ""
	for k, v := range m {
		if v == "" {
			continue
		}
		nk := normTitle(k)
		if len(nk) < 6 {
			continue
		}
		if nk == n || strings.Contains(n, nk) || strings.Contains(nk, n) {
			if len(nk) > len(bestK) {
				bestK, bestV = nk, v
			}
		}
	}
	return bestV
}

// Put 写入一条。若已有规范化等价的题（同一题），更新其值而不新增 key，
// 避免同一题因标点/空格差异重复存储。key 保留原始可读题干。
func (b *AiBank) Put(title, answer string) {
	if strings.TrimSpace(answer) == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.load()
	n := normTitle(title)
	for k := range m {
		if normTitle(k) == n {
			m[k] = answer // 更新已有题，保持原始可读 key
			b.save(m)
			return
		}
	}
	m[strings.TrimSpace(title)] = answer
	b.save(m)
}

// Delete 删除一条 AI 题库记录（按 key 或其规范化等价）。
func (b *AiBank) Delete(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.load()
	n := normTitle(key)
	for k := range m {
		if k == key || normTitle(k) == n {
			delete(m, k)
		}
	}
	b.save(m)
}

// Edit 编辑 AI 题库一条：可改 key 与答案。
func (b *AiBank) Edit(oldKey, newKey, answer string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.load()
	found := ""
	n := normTitle(oldKey)
	for k := range m {
		if k == oldKey || normTitle(k) == n {
			found = k
			break
		}
	}
	if found == "" {
		return
	}
	delete(m, found)
	if strings.TrimSpace(answer) != "" {
		k := newKey
		if strings.TrimSpace(k) == "" {
			k = found
		}
		m[strings.TrimSpace(k)] = answer
	}
	b.save(m)
}

// SharedBankPath 共享题库缓存路径（导入默认写这里，所有档案共用）。
func SharedBankPath(root string) string { return filepath.Join(root, "shared", "question-bank.json") }

// AccountBankPath 指定档案的题库缓存路径。
func AccountBankPath(root, slug string) string {
	return filepath.Join(root, "profiles", slug, "state", "question-bank.json")
}

// ExportBank 导出全部题库缓存（各档案 + 共享），合并为一个 map（题型|题干 → 答案）。
// 同一 key 取先遇到的非空答案。
func ExportBank(root string, profiles *Profiles) map[string]string {
	bankFileMu.Lock()
	defer bankFileMu.Unlock()
	merged := map[string]string{}
	paths := []string{SharedBankPath(root)}
	for _, p := range profiles.List() {
		paths = append(paths, AccountBankPath(root, p[0]))
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for k, v := range JObj(Parse(string(raw))) {
			ans := fmt.Sprint(v)
			if ans != "" && merged[k] == "" {
				merged[k] = ans
			}
		}
	}
	return merged
}

// ImportBank 把题库 map 导入目标（"shared"=共享，或某个档案 slug），返回写入条数。
// 与现有缓存合并（新答案覆盖旧答案）。
func ImportBank(root, target string, data map[string]string) (int, error) {
	bankFileMu.Lock()
	defer bankFileMu.Unlock()
	var path string
	if target == "" || target == "shared" || !ValidSlug(target) {
		path = SharedBankPath(root)
	} else {
		path = AccountBankPath(root, target)
	}
	cur := map[string]string{}
	if raw, err := os.ReadFile(path); err == nil {
		for k, v := range JObj(Parse(string(raw))) {
			cur[k] = fmt.Sprint(v)
		}
	}
	n := 0
	for k, v := range data {
		if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			continue
		}
		cur[k] = v
		n++
	}
	if n == 0 {
		return 0, nil
	}
	toAny := map[string]interface{}{}
	for k, v := range cur {
		toAny[k] = v
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return 0, err
	}
	if err := atomicWrite(path, []byte(Dump(toAny))); err != nil {
		return 0, err
	}
	return n, nil
}

// BankEdit 编辑题库中的一条：按 source 文件定位，oldKey→newKey，更新答案。
// source 为相对 root 的路径（ScanBankCache 输出的 source），空则默认共享题库。
func BankEdit(root, source, oldKey, newKey, answer string) error {
	bankFileMu.Lock()
	defer bankFileMu.Unlock()
	path := bankPathFromSource(root, source)
	cur := map[string]string{}
	if raw, err := os.ReadFile(path); err == nil {
		for k, v := range JObj(Parse(string(raw))) {
			cur[k] = fmt.Sprint(v)
		}
	}
	if _, ok := cur[oldKey]; !ok {
		return fmt.Errorf("未找到题目")
	}
	delete(cur, oldKey)
	if strings.TrimSpace(answer) != "" {
		k := newKey
		if strings.TrimSpace(k) == "" {
			k = oldKey
		}
		cur[k] = answer
	}
	return writeBankMap(path, cur)
}

// BankDelete 从题库删除一条。
func BankDelete(root, source, key string) error {
	bankFileMu.Lock()
	defer bankFileMu.Unlock()
	path := bankPathFromSource(root, source)
	cur := map[string]string{}
	if raw, err := os.ReadFile(path); err == nil {
		for k, v := range JObj(Parse(string(raw))) {
			cur[k] = fmt.Sprint(v)
		}
	}
	if _, ok := cur[key]; !ok {
		return fmt.Errorf("未找到题目")
	}
	delete(cur, key)
	return writeBankMap(path, cur)
}

// bankFileMu 串行化题库文件的读-改-写，避免并发编辑丢更新。
var bankFileMu sync.Mutex

// bankPathFromSource 把前端传来的 source 解析为题库文件路径。
// 严格白名单：只接受 shared 或 profiles/<合法slug>/state/question-bank.json，
// 彻底杜绝 UNC(\\server\share)、目录穿越、绝对路径写外部文件。
func bankPathFromSource(root, source string) string {
	if source == "" || source == "shared" || filepath.Clean(source) == filepath.Clean("shared/question-bank.json") {
		return SharedBankPath(root)
	}
	// 同时兼容 Windows 反斜杠与 POSIX 斜杠，避免同一份 source 在不同系统上解析不一致。
	clean := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(source, "\\", "/")))
	parts := strings.Split(clean, "/")
	// 期望形如 profiles/<slug>/state/question-bank.json
	if len(parts) == 4 && parts[0] == "profiles" && parts[2] == "state" && parts[3] == "question-bank.json" && ValidSlug(parts[1]) {
		return filepath.Join(root, "profiles", parts[1], "state", "question-bank.json")
	}
	return SharedBankPath(root) // 非法 source 一律回退共享库，绝不写外部路径
}
func writeBankMap(path string, m map[string]string) error {
	toAny := map[string]interface{}{}
	for k, v := range m {
		toAny[k] = v
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return atomicWrite(path, []byte(Dump(toAny)))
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
