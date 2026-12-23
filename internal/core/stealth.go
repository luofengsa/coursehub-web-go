// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Stealth 防风控控制器：休息/夜间暂停/自适应限速/每日上限。
// 参数来自 config.ini 的 [stealth] 段，作用于刷课与作业提交，避免高频触发平台验证码。
type Stealth struct {
	cfg                *Config // 配置源：设置页保存后，运行中任务的限速/休息/夜间策略立即生效
	RestEvery          int     // 每处理 N 个单元休息一次，0=不休息
	RestMin, RestMax   int     // 休息秒数区间
	NightOff           bool    // 夜间暂停
	NightFrom, NightTo int     // 夜间小时区间 [from,to)
	MaxPerDay          int     // 每日操作数上限，0=不限
	Adaptive           bool    // 自适应：单元间加随机小延迟

	mu       sync.Mutex
	counts   int    // 本会话已处理单元数（用于休息计数）
	dayCount int    // 今日已处理数
	dayStamp string // 日期标记 YYYY-MM-DD
}

// NewStealth 从配置构造。
func NewStealth(cfg *Config) *Stealth {
	st := &Stealth{
		cfg:       cfg,
		RestEvery: cfg.GetInt("stealth", "rest_every", 0),
		NightOff:  cfg.GetBool("stealth", "night_off", false),
		NightFrom: cfg.GetInt("stealth", "night_from", 0),
		NightTo:   cfg.GetInt("stealth", "night_to", 6),
		MaxPerDay: cfg.GetInt("stealth", "max_per_day", 0),
		Adaptive:  cfg.GetBool("stealth", "adaptive", false),
	}
	// 解析休息秒数区间 "15-30"
	sp := strings.SplitN(cfg.Get("stealth", "rest_seconds"), "-", 2)
	if len(sp) == 2 {
		a, _ := strconv.Atoi(strings.TrimSpace(sp[0]))
		b, _ := strconv.Atoi(strings.TrimSpace(sp[1]))
		st.RestMin, st.RestMax = a, b
	}
	if st.RestMax < st.RestMin {
		st.RestMax = st.RestMin
	}
	return st
}

// refresh 热读取设置页配置；只更新策略字段，保留会话内计数。
func (s *Stealth) refresh() {
	if s == nil || s.cfg == nil {
		return
	}
	cfg := s.cfg
	st := Stealth{
		RestEvery: cfg.GetInt("stealth", "rest_every", 0),
		NightOff:  cfg.GetBool("stealth", "night_off", false),
		NightFrom: cfg.GetInt("stealth", "night_from", 0),
		NightTo:   cfg.GetInt("stealth", "night_to", 6),
		MaxPerDay: cfg.GetInt("stealth", "max_per_day", 0),
		Adaptive:  cfg.GetBool("stealth", "adaptive", false),
	}
	sp := strings.SplitN(cfg.Get("stealth", "rest_seconds"), "-", 2)
	if len(sp) == 2 {
		a, _ := strconv.Atoi(strings.TrimSpace(sp[0]))
		b, _ := strconv.Atoi(strings.TrimSpace(sp[1]))
		st.RestMin, st.RestMax = a, b
	} else {
		st.RestMin, st.RestMax = 0, 0
	}
	if st.RestMax < st.RestMin {
		st.RestMax = st.RestMin
	}
	s.mu.Lock()
	s.RestEvery, s.RestMin, s.RestMax = st.RestEvery, st.RestMin, st.RestMax
	s.NightOff, s.NightFrom, s.NightTo = st.NightOff, st.NightFrom, st.NightTo
	s.MaxPerDay, s.Adaptive = st.MaxPerDay, st.Adaptive
	s.mu.Unlock()
}

// PauseIfNight 夜间时段则等待到结束，返回是否发生了暂停。
func (s *Stealth) PauseIfNight(log func(string, string)) bool {
	if s == nil {
		return false
	}
	s.refresh()
	s.mu.Lock()
	nightOff, from, to := s.NightOff, s.NightFrom, s.NightTo
	s.mu.Unlock()
	if !nightOff {
		return false
	}
	h := time.Now().Hour()
	var inNight bool
	if from <= to {
		inNight = h >= from && h < to
	} else {
		inNight = h >= from || h < to
	}
	if !inNight {
		return false
	}
	// 计算到夜间结束的等待时长（最多等到次日 from，避免无限睡）
	now := time.Now()
	end := time.Date(now.Year(), now.Month(), now.Day(), to, 0, 0, 0, now.Location())
	if !end.After(now) {
		end = end.Add(24 * time.Hour)
	}
	d := end.Sub(now)
	if log != nil {
		log("warn", "夜间暂停中，等待至 "+end.Format("15:04"))
	}
	time.Sleep(d)
	return true
}

// RestAfterUnit 每处理 RestEvery 个单元休息一次（随机秒数），返回是否休息。
func (s *Stealth) RestAfterUnit(log func(string, string)) bool {
	if s == nil {
		return false
	}
	s.refresh()
	s.mu.Lock()
	restEvery, restMin, restMax := s.RestEvery, s.RestMin, s.RestMax
	if restEvery <= 0 {
		s.mu.Unlock()
		return false
	}
	s.counts++
	need := s.counts%restEvery == 0
	s.mu.Unlock()
	if !need {
		return false
	}
	sec := restMin
	if restMax > restMin {
		sec += rand.Intn(restMax - restMin + 1)
	}
	if sec <= 0 {
		return false
	}
	if log != nil {
		log("dim", "防风控休息 "+strconv.Itoa(sec)+" 秒…")
	}
	time.Sleep(time.Duration(sec) * time.Second)
	return true
}

// AdaptiveSleep 自适应模式：单元间加 0.5-1.5 秒随机延迟，降低请求节奏。
func (s *Stealth) AdaptiveSleep() {
	if s == nil {
		return
	}
	s.refresh()
	s.mu.Lock()
	adaptive := s.Adaptive
	s.mu.Unlock()
	if !adaptive {
		return
	}
	d := 500 + rand.Intn(1000)
	time.Sleep(time.Duration(d) * time.Millisecond)
}

// AllowToday 每日上限检查：返回是否还能继续处理一个单元。
func (s *Stealth) AllowToday() bool {
	if s == nil {
		return true
	}
	s.refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.MaxPerDay <= 0 {
		return true
	}
	today := time.Now().Format("2006-01-02")
	if s.dayStamp != today {
		s.dayStamp, s.dayCount = today, 0
	}
	if s.dayCount >= s.MaxPerDay {
		return false
	}
	s.dayCount++
	return true
}
