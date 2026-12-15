// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// LogEntry 结构化日志（对齐 Java LogStore.java，6 字段固定顺序）。
type LogEntry struct {
	Level    string `json:"level"`
	Message  string `json:"message"`
	Account  string `json:"account"`
	Platform string `json:"platform"`
	Tag      string `json:"tag"`
	Time     int64  `json:"time"`
}

// LogStore 最近 N 条内存日志 + 全量 JSONL 落盘（跨重启保留）。
type LogStore struct {
	mu     sync.Mutex
	path   string
	recent []*LogEntry
	max    int
}

func NewLogStore(path string) *LogStore { return NewLogStoreN(path, 500) }

func NewLogStoreN(path string, max int) *LogStore {
	if max < 1 {
		max = 500
	}
	return &LogStore{path: path, max: max, recent: []*LogEntry{}}
}

// Add 写内存 + 追加落盘。
func (l *LogStore) Add(level, message, account, platform, tag string) {
	e := &LogEntry{Level: level, Message: message, Account: account, Platform: platform, Tag: tag, Time: nowMillis()}
	l.mu.Lock()
	l.recent = append(l.recent, e)
	if len(l.recent) > l.max {
		l.recent = l.recent[len(l.recent)-l.max:]
	}
	l.mu.Unlock()
	// 追加写文件（独立锁通过同一 mu 的简单串行化：marshal 后在锁外写）
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	_ = os.MkdirAll(filepath.Dir(l.path), 0755)
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err == nil {
		_, _ = f.Write(append(b, '\n'))
		_ = f.Close()
	}
	l.mu.Unlock()
}

// Recent 返回内存最近日志的快照（旧→新）。
func (l *LogStore) Recent() []*LogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*LogEntry, len(l.recent))
	copy(out, l.recent)
	return out
}

// ClearRecent 只清内存，不删磁盘（对齐 Java）。
func (l *LogStore) ClearRecent() {
	l.mu.Lock()
	l.recent = []*LogEntry{}
	l.mu.Unlock()
}

// ClearAll 清空任务动态：内存 + 落盘文件（full-log.jsonl）。
func (l *LogStore) ClearAll() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.recent = []*LogEntry{}
	_ = os.WriteFile(l.path, []byte{}, 0644)
}

// readAll 从文件倒序读取，按过滤条件取 limit 条（最新在前）。
func (l *LogStore) readAll(account, tag, platform string, limit int) []*LogEntry {
	if limit < 1 {
		limit = 500
	}
	f, err := os.Open(l.path)
	if err != nil {
		return []*LogEntry{}
	}
	defer f.Close()
	out := []*LogEntry{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	lines := []string{}
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var e LogEntry
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if account != "" && e.Account != account {
			continue
		}
		if tag != "" && e.Tag != tag {
			continue
		}
		if platform != "" && e.Platform != platform {
			continue
		}
		out = append(out, &e)
	}
	return out
}

// Full 全量日志（最新在前），读失败返回 error。
func (l *LogStore) Full(account string, limit int) ([]*LogEntry, error) {
	if _, err := os.Stat(l.path); err != nil {
		return []*LogEntry{}, nil
	}
	return l.readAll(account, "", "", limit), nil
}

// Activity 结构化动态（最新在前），失败静默空。
func (l *LogStore) Activity(account, tag, platform string, limit int) []*LogEntry {
	return l.readAll(account, tag, platform, limit)
}

// Tags 全文件正序扫描取非空 tag（保序去重）。
func (l *LogStore) Tags() []string {
	f, err := os.Open(l.path)
	if err != nil {
		return []string{}
	}
	defer f.Close()
	out := []string{}
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e LogEntry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if e.Tag != "" && !seen[e.Tag] {
			seen[e.Tag] = true
			out = append(out, e.Tag)
		}
	}
	return out
}
