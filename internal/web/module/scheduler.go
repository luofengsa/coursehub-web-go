// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Rule 计划任务规则（对齐 Java Scheduler.java）。
type Rule struct {
	ID      string                 `json:"id"`
	Name    string                 `json:"name"`
	Type    string                 `json:"type"`
	Expr    string                 `json:"expr"`
	Action  string                 `json:"action"`
	Payload map[string]interface{} `json:"payload"`
	Enabled bool                   `json:"enabled"`
}

type scheduleFile struct {
	Items []Rule `json:"items"`
}

// Dispatcher 触发计划任务时调用（由 web 层注入：投递到任务队列）。
type Dispatcher func(action string, payload map[string]interface{})

// Scheduler 计划任务：30s tick + 当前时间匹配 + 按分钟去重（忠实对齐 Java，不计算 nextRun）。
type Scheduler struct {
	mu        sync.RWMutex
	file      string
	rules     []Rule
	lastFired map[string]string
	dispatch  Dispatcher
	stop      chan struct{}
}

func NewScheduler(file string, dispatch Dispatcher) *Scheduler {
	s := &Scheduler{file: file, dispatch: dispatch, lastFired: map[string]string{}, stop: make(chan struct{})}
	s.load()
	go s.loop()
	return s
}

func (s *Scheduler) load() {
	b, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var f scheduleFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	s.rules = f.Items
}

func (s *Scheduler) save() {
	b, err := json.Marshal(scheduleFile{Items: s.rules})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.file), 0755)
	_ = os.WriteFile(s.file, b, 0644)
}

func (s *Scheduler) loop() {
	// 初始延迟 30s，对齐 Java scheduleAtFixedRate(tick,30,30)。
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			func() {
				defer func() { _ = recover() }()
				s.tick()
			}()
		}
	}
}

func (s *Scheduler) Close() { close(s.stop) }

func (s *Scheduler) tick() {
	now := time.Now()
	hhmm := fmt.Sprintf("%02d:%02d", now.Hour(), now.Minute())
	minuteKey := now.Format("2006-01-02") + " " + hhmm
	for _, r := range s.snapshot() {
		if !r.Enabled || !matchRule(r.Type, r.Expr, hhmm, now) {
			continue
		}
		s.mu.Lock()
		if s.lastFired[r.ID] == minuteKey {
			s.mu.Unlock()
			continue
		}
		s.lastFired[r.ID] = minuteKey
		s.mu.Unlock()
		if s.dispatch != nil {
			p := make(map[string]interface{}, len(r.Payload)+1)
			for k, v := range r.Payload {
				p[k] = v
			}
			p["name"] = r.Name
			func() {
				defer func() { _ = recover() }()
				s.dispatch(r.Action, p)
			}()
		}
	}
}

func matchRule(typ, expr, hhmm string, now time.Time) bool {
	switch typ {
	case "daily":
		return expr == hhmm
	case "weekly":
		parts := strings.Split(expr, "@")
		if len(parts) != 2 {
			return false
		}
		wd := now.Weekday().String()
		if len(wd) > 3 {
			wd = wd[:3]
		}
		return strings.EqualFold(parts[0], wd) && parts[1] == hhmm
	case "interval":
		n, err := strconv.Atoi(expr)
		if err != nil {
			return false
		}
		if n < 1 {
			n = 1
		}
		return now.Minute()%n == 0 && now.Second() < 35
	}
	return false
}

func (s *Scheduler) snapshot() []Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Rule(nil), s.rules...)
}

func (s *Scheduler) List() []Rule { return s.snapshot() }

func (s *Scheduler) Create(name, typ, expr, action string, payload map[string]interface{}) Rule {
	if typ == "" {
		typ = "daily"
	}
	if action == "" {
		action = "brush"
	}
	if payload == nil {
		payload = map[string]interface{}{}
	}
	r := Rule{ID: fmt.Sprintf("S%d", time.Now().UnixMilli()), Name: name, Type: typ,
		Expr: expr, Action: action, Payload: payload, Enabled: true}
	s.mu.Lock()
	s.rules = append(s.rules, r)
	s.save()
	s.mu.Unlock()
	return r
}

func (s *Scheduler) Remove(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.rules[:0]
	changed := false
	for _, r := range s.rules {
		if r.ID == id {
			changed = true
			continue
		}
		out = append(out, r)
	}
	s.rules = out
	delete(s.lastFired, id)
	if changed {
		s.save()
	}
	return changed
}

func (s *Scheduler) Toggle(id string, enabled bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rules {
		if s.rules[i].ID == id {
			s.rules[i].Enabled = enabled
			s.save()
			return true
		}
	}
	return false
}
