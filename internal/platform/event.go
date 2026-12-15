// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import "coursehub/internal/core"

// Event 结构化任务事件，供 Web 层写入任务动态（logstore）。
// Tag: brush / homework / login；Level: info / ok / warn / err。
type Event struct {
	Level   string
	Message string
}

// EventSink 事件回调（platform → web）。Account/Platform 由 web 层注入时补齐。
type EventSink func(tag, level, message string)

func (s *Zhs) SetEvent(fn EventSink)      { s.event = fn }
func (c *Chaoxing) SetEvent(fn EventSink) { c.event = fn }

func (s *Zhs) SetStealth(st *core.Stealth)                { s.stealth = st }
func (c *Chaoxing) SetStealth(st *core.Stealth)           { c.stealth = st }
func (s *Zhs) SetMistakes(m *core.MistakeStore)           { s.mistakes = m }
func (c *Chaoxing) SetMistakes(m *core.MistakeStore)      { c.mistakes = m }
func (s *Zhs) SetPreview(fn func(map[string]interface{})) { s.preview = fn }

// stealthLog 把 stealth 的休息/暂停提示同时写事件与滚动日志。
func (s *Zhs) stealthLog(level, msg string) {
	s.debug(level, msg)
	s.emit("brush", level, msg)
}
func (c *Chaoxing) stealthLog(level, msg string) {
	c.emit("brush", level, msg)
}

// emit 安全触发事件（未注入 sink 时无操作）。
func (s *Zhs) emit(tag, level, msg string) {
	if s.event != nil {
		s.event(tag, level, msg)
	}
}
func (c *Chaoxing) emit(tag, level, msg string) {
	if c.event != nil {
		c.event(tag, level, msg)
	}
}
