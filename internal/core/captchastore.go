// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CaptchaItem 一条待人工处理的验证码事件，携带原任务信息以便"确认已过后继续任务"。
type CaptchaItem struct {
	ID         string                 `json:"id"`
	Account    string                 `json:"account"`
	Platform   string                 `json:"platform"`
	Action     string                 `json:"action"` // brush / doHomework 等
	TaskName   string                 `json:"taskName"`
	Message    string                 `json:"message"` // 触发原因
	URL        string                 `json:"url"`     // 官方验证入口
	Rac        string                 `json:"rac"`     // 知到课程 recruitAndCourseId（内嵌播放页用）
	Payload    map[string]interface{} `json:"payload"` // 原任务提交参数，用于重跑
	Time       int64                  `json:"time"`
	Resolved   bool                   `json:"resolved"`
	ResolvedAt int64                  `json:"resolvedAt"`
}

// CaptchaStore 待处理验证码清单，持久化到 web-data/captchas.json。
type CaptchaStore struct {
	mu   sync.RWMutex
	path string
}

func NewCaptchaStore(root string) *CaptchaStore {
	return &CaptchaStore{path: filepath.Join(root, "web-data", "captchas.json")}
}

func (c *CaptchaStore) load() []CaptchaItem {
	out := []CaptchaItem{}
	if raw, err := os.ReadFile(c.path); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}
func (c *CaptchaStore) save(items []CaptchaItem) {
	_ = os.MkdirAll(filepath.Dir(c.path), 0755)
	if b, err := json.MarshalIndent(items, "", "  "); err == nil {
		_ = atomicWrite(c.path, b)
	}
}

// IsCaptchaError 判断一条错误是否验证码/风控触发。
func IsCaptchaError(msg string) bool {
	m := strings.ToLower(msg)
	for _, kw := range []string{"滑块", "验证码", "风控", "code=-12", "-12", "captcha", "需要验证", "验证未通过", "unconfirmed"} {
		if strings.Contains(m, kw) {
			return true
		}
	}
	return false
}

// Add 记录一条验证码事件（同账号+平台+动作+未处理 去重，保留最新 payload）。
func (c *CaptchaStore) Add(account, platform, action, taskName, message string, payload map[string]interface{}) {
	c.AddRac(account, platform, action, taskName, message, "", payload)
}

// AddRac 同 Add，额外携带知到课程 rac（用于验证码页内嵌官方播放页）。
func (c *CaptchaStore) AddRac(account, platform, action, taskName, message, rac string, payload map[string]interface{}) {
	if !IsCaptchaError(message) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.load()
	for i := range items {
		if items[i].Account == account && items[i].Platform == platform && items[i].Action == action && !items[i].Resolved {
			items[i].Message = message
			items[i].Payload = payload
			items[i].TaskName = taskName
			if rac != "" {
				items[i].Rac = rac
			}
			items[i].Time = time.Now().UnixMilli()
			c.save(items)
			return
		}
	}
	items = append(items, CaptchaItem{
		ID:      time.Now().Format("20060102150405.000") + "-" + account,
		Account: account, Platform: platform, Action: action, TaskName: taskName,
		Message: message, URL: OfficialVerifyURL(platform), Rac: rac, Payload: payload, Time: time.Now().UnixMilli(),
	})
	c.save(items)
}

// OfficialVerifyURL 官方验证入口（账号由已保存 cookie 决定，不拼自定义参数）。
func OfficialVerifyURL(platform string) string {
	switch platform {
	case "zhs":
		return "https://onlineweb.zhihuishu.com/onlinestuh5"
	case "chaoxing":
		return "https://mooc1.chaoxing.com/mooc-ans/mooc2/mycourse/studentstudy"
	default:
		return "https://www.zhihuishu.com/"
	}
}

// List 返回全部（未处理排前）。
func (c *CaptchaStore) List() []CaptchaItem {
	c.mu.RLock()
	defer c.mu.RUnlock()
	items := c.load()
	out := make([]CaptchaItem, 0, len(items))
	for _, it := range items {
		if !it.Resolved {
			out = append(out, it)
		}
	}
	for _, it := range items {
		if it.Resolved {
			out = append(out, it)
		}
	}
	return out
}

// Get 按 ID 取一条。
func (c *CaptchaStore) Get(id string) (CaptchaItem, bool) {
	for _, it := range c.load() {
		if it.ID == id {
			return it, true
		}
	}
	return CaptchaItem{}, false
}

// Resolve 标记已处理；返回该条（含 payload）供重跑。
func (c *CaptchaStore) Resolve(id string) (CaptchaItem, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.load()
	for i := range items {
		if items[i].ID == id && !items[i].Resolved {
			items[i].Resolved = true
			items[i].ResolvedAt = time.Now().UnixMilli()
			c.save(items)
			return items[i], true
		}
	}
	return CaptchaItem{}, false
}

// Unresolve 在确认后重新入队失败时恢复待处理状态，避免记录被提前消耗。
func (c *CaptchaStore) Unresolve(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.load()
	for i := range items {
		if items[i].ID == id && items[i].Resolved {
			items[i].Resolved = false
			items[i].ResolvedAt = 0
			c.save(items)
			return true
		}
	}
	return false
}

// ClearResolved 清除已处理项。
func (c *CaptchaStore) ClearResolved() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.load()
	out := []CaptchaItem{}
	n := 0
	for _, it := range items {
		if it.Resolved {
			n++
		} else {
			out = append(out, it)
		}
	}
	c.save(out)
	return n
}
