package web

import (
	"net/http"
	"strings"

	"coursehub/internal/core"
	"coursehub/internal/platform"
)

// aiModels 从设置页填写的 OpenAI 兼容接口拉取模型列表。
// key 未传或仍为掩码时使用已保存密钥；显式传空字符串表示无密钥（仅本机地址可用）。
func (s *Server) aiModels(d map[string]interface{}) (interface{}, int) {
	endpoint := strings.TrimSpace(core.JStr(d, "endpoint"))
	if endpoint == "" {
		endpoint = strings.TrimSpace(s.config.Get("ai_answer", "endpoint"))
	}
	key := s.config.Get("ai_answer", "key")
	if raw, exists := d["key"]; exists {
		submitted := strings.TrimSpace(core.JStr(map[string]interface{}{"key": raw}, "key"))
		if !core.IsSecretMask(submitted) {
			key = submitted
		}
	}
	models, err := platform.FetchAIModels(endpoint, key)
	if err != nil {
		return core.M("ok", false, "error", err.Error(), "message", err.Error(), "models", []string{}), http.StatusBadRequest
	}
	return core.M("ok", true, "models", models, "count", len(models)), 0
}
