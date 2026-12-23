// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

func nowMillis() int64 { return time.Now().UnixMilli() }

// CacheStore 按档案 state 目录读写 JSON 数组缓存（无 TTL，文件存在即有效）。
// fileName 为相对 state 目录的文件名（courses_cache.json / homework_cache.json）。
type CacheStore struct {
	profilesDir string
	mu          sync.Mutex
}

func NewCacheStore(profilesDir string) *CacheStore { return &CacheStore{profilesDir: profilesDir} }

// cachePath 定位 profiles/<slug>/state/<file>；slug 必须合法，防目录穿越。
func (c *CacheStore) cachePath(slug, file string) string {
	if slug == "" || slug == "." || slug == ".." || filepath.Base(slug) != slug {
		return ""
	}
	return filepath.Join(c.profilesDir, slug, "state", file)
}

func (c *CacheStore) Read(slug, file string) []map[string]interface{} {
	p := c.cachePath(slug, file)
	if p == "" {
		return []map[string]interface{}{}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return []map[string]interface{}{}
	}
	var arr []json.RawMessage
	if json.Unmarshal(b, &arr) != nil {
		return []map[string]interface{}{}
	}
	out := make([]map[string]interface{}, 0, len(arr))
	for _, raw := range arr {
		var m map[string]interface{}
		if json.Unmarshal(raw, &m) == nil {
			out = append(out, m)
		}
	}
	return out
}

// Has 判断某档案缓存文件是否已经生成过（用于首次升级新增缓存类型时回落实时扫描）。
func (c *CacheStore) Has(slug, file string) bool {
	p := c.cachePath(slug, file)
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func (c *CacheStore) Write(slug, file string, rows []map[string]interface{}) {
	p := c.cachePath(slug, file)
	if p == "" {
		return
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return
	}
	c.mu.Lock()
	_ = writeAtomic(p, b)
	c.mu.Unlock()
}
