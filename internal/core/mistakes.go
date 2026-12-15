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

// HomeworkMistake 一道错题记录。
type HomeworkMistake struct {
	Key        string   `json:"key"`        // 作业 key（zhs:cid:examId）
	QuestionID string   `json:"questionId"` // 题目ID
	Title      string   `json:"title"`      // 题干
	MyAnswer   string   `json:"myAnswer"`   // 学生选的答案（选项ID，逗号分隔）
	Options    []string `json:"options"`    // 选项文本
	QType      int      `json:"qtype"`      // 题型
	WrongCount int      `json:"wrongCount"` // 累计做错次数
	Updated    int64    `json:"updated"`
}

// MistakeStore 错题本：按作业 key 分组持久化到 web-data/homework-mistakes.json。
type MistakeStore struct {
	Path string
	mu   sync.RWMutex
}

func NewMistakeStore(root string) *MistakeStore {
	return &MistakeStore{Path: filepath.Join(root, "web-data", "homework-mistakes.json")}
}

func loadMistakes(path string) map[string][]HomeworkMistake {
	out := map[string][]HomeworkMistake{}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}
func saveMistakes(path string, all map[string][]HomeworkMistake) {
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	b, err := json.MarshalIndent(all, "", "  ")
	if err == nil {
		_ = atomicWrite(path, b)
	}
}

// All 返回全部错题（按 key 分组）。
func (m *MistakeStore) All() map[string][]HomeworkMistake {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return loadMistakes(m.Path)
}

// ForHomework 返回某作业的错题。
func (m *MistakeStore) ForHomework(key string) []HomeworkMistake {
	return m.All()[key]
}

// MarkWrong 记录/累加一道错题。
func (m *MistakeStore) MarkWrong(mistake HomeworkMistake) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := loadMistakes(m.Path)
	list := all[mistake.Key]
	found := false
	for i := range list {
		if list[i].QuestionID == mistake.QuestionID {
			list[i].MyAnswer = mistake.MyAnswer
			list[i].Title = mistake.Title
			list[i].Options = mistake.Options
			list[i].QType = mistake.QType
			list[i].WrongCount++
			list[i].Updated = time.Now().UnixMilli()
			found = true
			break
		}
	}
	if !found {
		mistake.WrongCount = 1
		mistake.Updated = time.Now().UnixMilli()
		list = append(list, mistake)
	}
	all[mistake.Key] = list
	saveMistakes(m.Path, all)
}

// ClearForHomework 重做达标后清除某作业错题（也可保留历史，按需调用）。
func (m *MistakeStore) ClearForHomework(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := loadMistakes(m.Path)
	delete(all, key)
	saveMistakes(m.Path, all)
}

// FeedbackFor 生成给 AI 的错题反馈文本（避免再次选同样的错误答案）。
func (m *MistakeStore) FeedbackFor(key string) string {
	list := m.ForHomework(key)
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("以下题目上次做错，请重新作答，避免再选上次错误答案：\n")
	for _, x := range list {
		b.WriteString("- ")
		b.WriteString(x.Title)
		if x.MyAnswer != "" {
			b.WriteString("（上次错误答案：" + x.MyAnswer + "）")
		}
		b.WriteString("\n")
	}
	return b.String()
}
