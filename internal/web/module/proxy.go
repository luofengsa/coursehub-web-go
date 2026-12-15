// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"encoding/json"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Proxy 单个代理节点（对齐 Java ProxyPool.java，字段顺序一致）。
type Proxy struct {
	Address   string `json:"address"`
	Alive     bool   `json:"alive"`
	LatencyMS int    `json:"latency_ms"`
	UseCount  int    `json:"use_count"`
}

type poolFile struct {
	Strategy string  `json:"strategy"`
	Proxies  []Proxy `json:"proxies"`
}

// ProxyPool 代理池：并发安全、JSON 持久化，pick 不即时落盘。
type ProxyPool struct {
	mu       sync.RWMutex
	file     string
	proxies  []Proxy
	strategy string
	rr       uint64
}

func NewProxyPool(file string) *ProxyPool {
	p := &ProxyPool{file: file, strategy: "round-robin"}
	p.load()
	return p
}

func (p *ProxyPool) load() {
	b, err := os.ReadFile(p.file)
	if err != nil {
		return
	}
	var f poolFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	if f.Strategy != "" {
		p.strategy = f.Strategy
	}
	p.proxies = f.Proxies
}

func (p *ProxyPool) save() {
	b, err := json.Marshal(poolFile{Strategy: p.strategy, Proxies: p.proxies})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p.file), 0755)
	_ = os.WriteFile(p.file, b, 0644)
}

// Add 精确去重，存原值（不 trim）；空白拒绝。
func (p *ProxyPool) Add(address string) bool {
	if strings.TrimSpace(address) == "" {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, x := range p.proxies {
		if address == x.Address {
			return false
		}
	}
	p.proxies = append(p.proxies, Proxy{Address: address, LatencyMS: -1})
	p.save()
	return true
}

// ImportBatch 按行 trim 后批量添加。
func (p *ProxyPool) ImportBatch(text string) int {
	added := 0
	for _, line := range strings.Split(text, "\n") {
		if p.Add(strings.TrimSpace(line)) {
			added++
		}
	}
	return added
}

// Remove 删除所有 address 相等项。
func (p *ProxyPool) Remove(address string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.proxies[:0]
	changed := false
	for _, x := range p.proxies {
		if x.Address == address {
			changed = true
			continue
		}
		out = append(out, x)
	}
	p.proxies = out
	if changed {
		p.save()
	}
	return changed
}

func (p *ProxyPool) SetStrategy(s string) {
	if strings.TrimSpace(s) == "" {
		return
	}
	p.mu.Lock()
	p.strategy = s
	p.mu.Unlock()
	p.save()
}

func (p *ProxyPool) Strategy() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.strategy
}

func (p *ProxyPool) List() []Proxy {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Proxy, len(p.proxies))
	copy(out, p.proxies)
	return out
}

func (p *ProxyPool) Stats() map[string]interface{} {
	p.mu.RLock()
	defer p.mu.RUnlock()
	alive := 0
	for _, x := range p.proxies {
		if x.Alive {
			alive++
		}
	}
	return map[string]interface{}{"total": len(p.proxies), "alive": alive, "strategy": p.strategy}
}

// CheckAll 串行 TCP 连通性探测（对齐 Java），末尾统一 save。
func (p *ProxyPool) CheckAll(timeoutMs int) []Proxy {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.proxies {
		addr := p.proxies[i].Address
		t0 := time.Now()
		host, port := addr, "80"
		if h, pt, err := net.SplitHostPort(addr); err == nil {
			host, port = h, pt
		} else if idx := strings.LastIndex(addr, ":"); idx > 0 {
			host, port = addr[:idx], addr[idx+1:]
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), time.Duration(timeoutMs)*time.Millisecond)
		p.proxies[i].Alive = err == nil
		if err == nil {
			p.proxies[i].LatencyMS = int(time.Since(t0).Milliseconds())
			_ = conn.Close()
		} else {
			p.proxies[i].LatencyMS = -1
		}
	}
	p.save()
	return append([]Proxy(nil), p.proxies...)
}

// Pick 按策略选一个可用代理（供刷课内部使用），每取一次 use_count+1，不落盘。
func (p *ProxyPool) Pick() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	alive := make([]*Proxy, 0, len(p.proxies))
	for i := range p.proxies {
		if p.proxies[i].Alive {
			alive = append(alive, &p.proxies[i])
		}
	}
	if len(alive) == 0 {
		return ""
	}
	var chosen *Proxy
	switch p.strategy {
	case "random":
		chosen = alive[rand.Intn(len(alive))]
	case "least-used":
		chosen = alive[0]
		for _, q := range alive {
			if q.UseCount < chosen.UseCount {
				chosen = q
			}
		}
	default: // round-robin
		chosen = alive[p.rr%uint64(len(alive))]
		p.rr++
	}
	chosen.UseCount++
	return chosen.Address
}
