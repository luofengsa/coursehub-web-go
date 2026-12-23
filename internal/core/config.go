// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ConfigField 配置项定义：section/key/label/type/platform/locked。
type ConfigField struct {
	Section  string `json:"section"`
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Platform string `json:"platform"`
	Value    string `json:"value"`
	Locked   bool   `json:"locked,omitempty"`
	Secret   bool   `json:"secret,omitempty"` // 密钥字段：Value 返回掩码，保存时忽略未改动的掩码
}

// secretMask 密钥字段对外展示的掩码（用户未改动时原样提交，后端据此跳过写盘）。
const secretMask = "••••••••"

// IsSecretMask 判断提交值是否仍是密钥掩码（未改动）。
func IsSecretMask(v string) bool { return v == secretMask }

// secretKeys 需要隐藏明文的配置项（section.key）。
var secretKeys = map[string]bool{
	"question_bank.token": true,
	"ai_answer.key":       true,
}

// ConfigFields 全局配置项（对齐 Java Web 的 CONFIG_FIELDS + 新增 AI/验证码）。
var ConfigFields = [][]string{
	// 智慧树
	{"plats", "zhs_jobs", "并发数", "int", "zhs"},
	{"plats", "zhs_speed", "视频倍速", "double", "zhs"},
	{"plats", "zhs_ai_speed", "AI智课倍速", "double", "zhs"},
	{"ai", "learn_optional", "学习可选任务", "bool", "zhs"},
	{"ai", "video_threshold", "AI视频阈值", "int", "zhs"},
	// 智慧职教
	{"plats", "icve_jobs", "并发数", "int", "icve"},
	{"plats", "icve_speed", "视频倍速", "double", "icve"},
	// 学习通
	{"plats", "chaoxing_jobs", "线程数", "int", "chaoxing"},
	{"plats", "chaoxing_speed", "视频倍速", "double", "chaoxing"},
	// 通用（限速/行为）
	{"stealth", "adaptive", "自适应限速", "bool", "global"},
	{"stealth", "rest_every", "每N章休息", "int", "global"},
	{"stealth", "rest_seconds", "休息秒数区间", "str", "global"},
	{"stealth", "night_off", "夜间暂停", "bool", "global"},
	{"stealth", "night_from", "夜间起始(时)", "int", "global"},
	{"stealth", "night_to", "夜间结束(时)", "int", "global"},
	{"stealth", "max_per_day", "每日上限(0不限)", "int", "global"},
	{"stealth", "device_tag", "设备标识", "str", "global"},
	// 作业
	{"homework", "enable", "启用作业", "bool", "homework"},
	{"homework", "threshold", "作业阈值", "int", "homework"},
	{"homework", "max_submit", "最大提交数", "int", "homework"},
	{"homework", "require_all", "要求全部", "bool", "homework"},
	// 题库
	{"question_bank", "enabled", "启用题库", "bool", "bank"},
	{"question_bank", "token", "题库TOKEN", "str", "bank"},
	{"question_bank", "url", "题库URL", "str", "bank"},
	// AI 答题
	{"ai_answer", "enabled", "启用AI答题", "bool", "bank"},
	{"ai_answer", "endpoint", "AI接口地址", "str", "bank"},
	{"ai_answer", "key", "AI密钥", "str", "bank"},
	{"ai_answer", "model", "AI模型", "str", "bank"},
	{"ai_answer", "backup_providers", "备用服务商JSON", "str", "bank"},
	{"ai_answer", "batch", "批量题数(1=逐题)", "int", "bank"},
	{"ai_answer", "min_interval", "请求最小间隔(秒)", "int", "bank"},
	{"ai_answer", "image_mode", "题目图片模式", "str", "bank"},
	{"ai_answer", "query_delay", "单题补问延迟(秒)", "int", "bank"},
	{"ai_answer", "verify_rounds", "AI交叉验证轮数", "int", "bank"},
	// 输出
	{"output", "verbose", "详细日志", "bool", "global"},
	{"output", "color", "彩色输出", "bool", "global"},
	{"server", "lan_mode", "内网开放(重启生效)", "bool", "global"},
	{"server", "port", "服务端口(重启生效)", "int", "global"},
	// Go 独有：验证码自动通关
	{"captcha", "enabled", "验证码自动通关", "bool", "bank"},
	{"captcha", "ocr_url", "OCR服务地址", "str", "bank"},
}

var lockedKeys = map[string]bool{"chaoxing_speed": true, "icve_speed": true}
var defaults = map[string]string{
	"plats.zhs_jobs": "1", "plats.zhs_speed": "4", "ai.learn_optional": "true", "ai.video_threshold": "90",
	"plats.zhs_ai_speed": "10",
	"plats.icve_jobs":    "3", "plats.icve_speed": "1.0",
	"plats.chaoxing_jobs": "8", "plats.chaoxing_speed": "1.0",
	"stealth.adaptive": "true", "stealth.rest_every": "6", "stealth.rest_seconds": "15-30",
	"stealth.night_off": "false", "stealth.night_from": "0", "stealth.night_to": "6",
	"stealth.max_per_day": "0", "stealth.device_tag": "Chrome/131-Win64-PC01",
	"homework.enable": "false", "homework.threshold": "100", "homework.max_submit": "2", "homework.require_all": "true",
	"question_bank.enabled": "true", "question_bank.token": "", "question_bank.url": "https://tk.enncy.cn/query",
	"ai_answer.enabled": "false", "ai_answer.endpoint": "", "ai_answer.key": "", "ai_answer.model": "",
	"ai_answer.backup_providers": "", "ai_answer.batch": "5", "ai_answer.min_interval": "3",
	"ai_answer.image_mode": "", "ai_answer.query_delay": "0", "ai_answer.verify_rounds": "2",
	"output.verbose": "false", "output.color": "true",
	"server.lan_mode": "false", "server.port": "8090",
	"captcha.enabled": "false", "captcha.ocr_url": "http://127.0.0.1:8899",
}

// Config INI 配置（逐行替换，保留注释）。
// mu 串行化读改写：Web 并发保存/读取时避免丢失更新与读到半写内容。
type Config struct {
	Path string
	mu   sync.RWMutex
}

func NewConfig(path string) *Config { return &Config{Path: path} }

func (c *Config) sectionKey(section, key string) string { return section + "." + key }

// Get 读一个值，找不到用 defaults。
func (c *Config) Get(section, key string) string {
	def := defaults[c.sectionKey(section, key)]
	c.mu.RLock()
	b, err := os.ReadFile(c.Path)
	c.mu.RUnlock()
	if err != nil {
		return def
	}
	sec := ""
	for _, line := range strings.Split(string(b), "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			sec = strings.TrimSpace(l[1 : len(l)-1])
			continue
		}
		if sec == section && strings.Contains(l, "=") {
			parts := strings.SplitN(l, "=", 2)
			if strings.TrimSpace(parts[0]) == key {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return def
}
func (c *Config) GetInt(section, key string, def int) int {
	v := c.Get(section, key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
func (c *Config) GetFloat(section, key string, def float64) float64 {
	v := c.Get(section, key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}
func (c *Config) GetBool(section, key string, def bool) bool {
	v := c.Get(section, key)
	if v == "" {
		return def
	}
	return strings.EqualFold(v, "true") || v == "1"
}

// Set 逐行替换写入（不破坏注释/其它项）。
func (c *Config) Set(section, key, val string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setLocked(section, key, val)
}

// setLocked 在已持写锁的前提下，对内存中的行做一次替换并原子落盘。
func (c *Config) setLocked(section, key, val string) error {
	_ = os.MkdirAll(filepath.Dir(c.Path), 0755)
	lines := []string{}
	if b, err := os.ReadFile(c.Path); err == nil {
		lines = strings.Split(string(b), "\n")
	}
	out := applySet(lines, section, key, val)
	return atomicWrite(c.Path, []byte(strings.Join(out, "\n")))
}

// applySet 纯函数：把 section.key=val 应用到行数组（找到即替换，未找到追加）。
func applySet(lines []string, section, key, val string) []string {
	sec, found := "", false
	out := make([]string, 0, len(lines)+4)
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			if sec == section && !found {
				out = append(out, key+" = "+val)
				found = true
			}
			sec = strings.TrimSpace(l[1 : len(l)-1])
			out = append(out, line)
			continue
		}
		if sec == section && strings.Contains(l, "=") && strings.TrimSpace(strings.SplitN(l, "=", 2)[0]) == key {
			if !found {
				out = append(out, key+" = "+val)
				found = true
			}
			continue
		}
		out = append(out, line)
	}
	if !found {
		// section 可能已存在（末尾段、key 缺失）：此时只补 key，不重复追加 section 头，
		// 否则每次保存都会多一个同名 section，旧值成死配置且文件无限膨胀。
		hasSection := false
		for _, l := range out {
			if strings.TrimSpace(l) == "["+section+"]" {
				hasSection = true
				break
			}
		}
		if !hasSection {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			out = append(out, "["+section+"]")
		}
		out = append(out, key+" = "+val)
	}
	return out
}

// atomicWrite 写临时文件后 rename，避免读者看到半写内容、崩溃时留下截断文件。
func atomicWrite(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Fields 所有字段带当前值（供 API）。
func (c *Config) Fields() []ConfigField {
	out := []ConfigField{}
	for _, f := range ConfigFields {
		val := c.Get(f[0], f[1])
		secret := secretKeys[f[0]+"."+f[1]]
		if secret && val != "" {
			val = secretMask // 有值：只回掩码，不泄露明文；空值仍回空（表示未设置）
		}
		out = append(out, ConfigField{Section: f[0], Key: f[1], Label: f[2], Type: f[3],
			Platform: f[4], Value: val, Locked: lockedKeys[f[1]], Secret: secret})
	}
	return out
}

// SaveFields 批量保存（跳过 locked）：一次读改写 + 一次落盘，避免逐字段写盘与并发覆盖。
func (c *Config) SaveFields(items []interface{}) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(c.Path), 0755)
	lines := []string{}
	if b, err := os.ReadFile(c.Path); err == nil {
		lines = strings.Split(string(b), "\n")
	}
	n := 0
	for _, raw := range items {
		m := JObj(raw)
		sec, key := JStr(m, "section"), JStr(m, "key")
		if sec == "" || key == "" || lockedKeys[key] {
			continue
		}
		val := JStr(m, "value")
		// 密钥字段：用户未改动（提交的是掩码）则跳过，避免把真实密钥覆盖成掩码。
		if secretKeys[sec+"."+key] && val == secretMask {
			continue
		}
		lines = applySet(lines, sec, key, val)
		n++
	}
	if n == 0 {
		return 0, nil
	}
	return n, atomicWrite(c.Path, []byte(strings.Join(lines, "\n")))
}

// GlobalConfig 数据根的 config.ini。
func GlobalConfig(root string) *Config {
	return NewConfig(filepath.Join(root, "web-data", "config.ini"))
}
