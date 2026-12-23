// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// CachedSignQR 本地保存的签到二维码扫码结果，供同账号或切换后的其他账号复用。
type CachedSignQR struct {
	ID         string `json:"id"`
	ActiveID   string `json:"activeId"`
	Enc        string `json:"enc,omitempty"`
	Code       string `json:"code,omitempty"`
	CourseID   string `json:"courseId,omitempty"`
	Raw        string `json:"raw"`
	Canonical  string `json:"canonical,omitempty"`
	Source     string `json:"source,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	LastUsedAt int64  `json:"lastUsedAt,omitempty"`
	UseCount   int    `json:"useCount"`
}

// SignQRCache 本机签到二维码缓存，持久化到 web-data/sign-qr-cache.json。
type SignQRCache struct {
	mu   sync.Mutex
	path string
	max  int
}

func NewSignQRCache(root string) *SignQRCache {
	return &SignQRCache{path: filepath.Join(root, "web-data", "sign-qr-cache.json"), max: 100}
}

func (c *SignQRCache) loadLocked() []CachedSignQR {
	out := []CachedSignQR{}
	if raw, err := os.ReadFile(c.path); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (c *SignQRCache) saveLocked(items []CachedSignQR) {
	_ = os.MkdirAll(filepath.Dir(c.path), 0755)
	if b, err := json.MarshalIndent(items, "", "  "); err == nil {
		_ = atomicWrite(c.path, b)
	}
}

func signQRCacheID(item CachedSignQR) string {
	if item.ActiveID != "" {
		return item.ActiveID
	}
	if item.Enc != "" {
		return "enc:" + item.Enc
	}
	return "code:" + item.Code
}

// List 返回本地缓存（最近更新在前）。
func (c *SignQRCache) List(limit int) []CachedSignQR {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.loadLocked()
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].UpdatedAt != items[j].UpdatedAt {
			return items[i].UpdatedAt > items[j].UpdatedAt
		}
		return items[i].ID < items[j].ID
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

// Get 按缓存 ID 取一条。
func (c *SignQRCache) Get(id string) (CachedSignQR, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, it := range c.loadLocked() {
		if it.ID == id {
			return it, true
		}
	}
	return CachedSignQR{}, false
}

// Put 保存/更新扫码结果：同一 activeId 覆盖旧记录；同一 enc 从占位记录绑定到 activeId。
func (c *SignQRCache) Put(item CachedSignQR) (CachedSignQR, error) {
	item.ActiveID = strings.TrimSpace(item.ActiveID)
	item.Enc = strings.TrimSpace(item.Enc)
	item.Code = strings.TrimSpace(item.Code)
	item.CourseID = strings.TrimSpace(item.CourseID)
	item.Raw = strings.TrimSpace(item.Raw)
	if item.ActiveID == "" && item.Enc == "" && item.Code == "" {
		return CachedSignQR{}, fmt.Errorf("二维码缓存缺少 activeId/enc/code")
	}
	now := time.Now().UnixMilli()
	item.ID = signQRCacheID(item)
	if item.CreatedAt == 0 {
		item.CreatedAt = now
	}
	item.UpdatedAt = now

	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.loadLocked()
	out := make([]CachedSignQR, 0, len(items)+1)
	matched := false
	for _, old := range items {
		same := old.ID == item.ID ||
			(item.ActiveID != "" && old.ActiveID == item.ActiveID) ||
			(item.Enc != "" && old.Enc == item.Enc && old.Code == item.Code)
		if !same {
			out = append(out, old)
			continue
		}
		if matched {
			continue // 删除重复项
		}
		matched = true
		item.CreatedAt = old.CreatedAt
		if item.ActiveID == "" && old.ActiveID != "" {
			item.ActiveID = old.ActiveID
			item.ID = old.ID
		}
		if item.CourseID == "" {
			item.CourseID = old.CourseID
		}
		if item.Raw == "" {
			item.Raw = old.Raw
		}
		if item.Canonical == "" {
			item.Canonical = old.Canonical
		}
		if item.Source == "" {
			item.Source = old.Source
		}
		if item.UseCount < old.UseCount {
			item.UseCount = old.UseCount
		}
		if item.LastUsedAt < old.LastUsedAt {
			item.LastUsedAt = old.LastUsedAt
		}
		out = append(out, item)
	}
	if !matched {
		out = append(out, item)
	}
	if c.max > 0 && len(out) > c.max {
		sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
		out = out[:c.max]
	}
	c.saveLocked(out)
	return item, nil
}

// MarkUsed 记录缓存被某个账号用于模拟扫码提交。
func (c *SignQRCache) MarkUsed(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.loadLocked()
	now := time.Now().UnixMilli()
	for i := range items {
		if items[i].ID == id {
			items[i].UseCount++
			items[i].LastUsedAt = now
			c.saveLocked(items)
			return
		}
	}
}

// Delete 删除一条缓存。
func (c *SignQRCache) Delete(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.loadLocked()
	out := make([]CachedSignQR, 0, len(items))
	found := false
	for _, it := range items {
		if it.ID == id {
			found = true
			continue
		}
		out = append(out, it)
	}
	if found {
		c.saveLocked(out)
	}
	return found
}

// Clear 清空本地二维码缓存。
func (c *SignQRCache) Clear() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.loadLocked()
	c.saveLocked([]CachedSignQR{})
	return len(items)
}
