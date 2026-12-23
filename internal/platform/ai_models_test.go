// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestFetchAIModelsOpenAICompatible(t *testing.T) {
	type seen struct {
		path, auth, accept string
	}
	got := make(chan seen, 8)
	var body = `{"object":"list","data":[{"id":"qwen-plus","object":"model"},{"id":"gpt-4o-mini"},{"id":"qwen-plus"}]}`
	var status = http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- seen{r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept")}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	models, err := FetchAIModels(srv.URL+"/v1", "sk-unit-test")
	if err != nil {
		t.Fatalf("FetchAIModels: %v", err)
	}
	want := []string{"gpt-4o-mini", "qwen-plus"}
	if !reflect.DeepEqual(models, want) {
		t.Fatalf("models=%v want=%v", models, want)
	}
	s := <-got
	if s.path != "/v1/models" || s.auth != "Bearer sk-unit-test" || s.accept != "application/json" {
		t.Fatalf("request path=%q auth=%q accept=%q", s.path, s.auth, s.accept)
	}

	// 误填完整 chat/completions 或已填 /models 都规范到 /v1/models。
	for _, ep := range []string{srv.URL + "/v1/chat/completions", srv.URL + "/v1/models/"} {
		models, err = FetchAIModels(ep, "sk-unit-test")
		if err != nil || !reflect.DeepEqual(models, want) {
			t.Fatalf("endpoint %q models=%v err=%v", ep, models, err)
		}
		s = <-got
		if s.path != "/v1/models" {
			t.Fatalf("endpoint %q 请求路径=%q", ep, s.path)
		}
	}
}

func TestFetchAIModelsVariantsAndLocalNoKey(t *testing.T) {
	bodies := []string{
		`["m-b","m-a","m-b"]`,
		`{"models":[{"name":"llama3"},{"model":"qwen2"}]}`,
		`{"data":{"models":["z-model","a-model"]}}`,
	}
	auths := []string{}
	i := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auths = append(auths, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(bodies[i]))
		i++
	}))
	defer srv.Close()
	wants := [][]string{{"m-a", "m-b"}, {"llama3", "qwen2"}, {"a-model", "z-model"}}
	for n := range bodies {
		models, err := FetchAIModels(srv.URL+"/v1", "")
		if err != nil {
			t.Fatalf("variant %d: %v", n, err)
		}
		if !reflect.DeepEqual(models, wants[n]) {
			t.Fatalf("variant %d models=%v want=%v", n, models, wants[n])
		}
	}
	for _, a := range auths {
		if a != "" {
			t.Fatalf("本机地址无 key 不应发送 Authorization：%q", a)
		}
	}
}

func TestFetchAIModelsErrors(t *testing.T) {
	if _, err := FetchAIModels("ftp://example.test/v1", "k"); err == nil || !strings.Contains(err.Error(), "http://") {
		t.Fatalf("非法 scheme 错误异常：%v", err)
	}
	if _, err := FetchAIModels("https://remote.example.test/v1", ""); err == nil || !strings.Contains(err.Error(), "API Key") {
		t.Fatalf("远程无 key 应报错：%v", err)
	}
	if _, err := FetchAIModels("", "k"); err == nil || !strings.Contains(err.Error(), "AI 接口地址") {
		t.Fatalf("空地址应报错：%v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("case") {
		case "401":
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"invalid key sk-secret-should-not-leak"}`))
		case "html":
			_, _ = w.Write([]byte(`<html>not json</html>`))
		case "empty":
			_, _ = w.Write([]byte(`{"data":[]}`))
		}
	}))
	defer srv.Close()
	if _, err := FetchAIModels(srv.URL+"/v1?case=401", "sk-secret-should-not-leak"); err == nil ||
		!strings.Contains(err.Error(), "API Key 无效") || strings.Contains(err.Error(), "sk-secret") {
		t.Fatalf("401 错误应可读且不回显密钥：%v", err)
	}
	if _, err := FetchAIModels(srv.URL+"/v1?case=html", "k"); err == nil || !strings.Contains(err.Error(), "不是 JSON") {
		t.Fatalf("非 JSON 错误异常：%v", err)
	}
	if _, err := FetchAIModels(srv.URL+"/v1?case=empty", "k"); err == nil || !strings.Contains(err.Error(), "没有可用模型") {
		t.Fatalf("空模型错误异常：%v", err)
	}
}

func TestAIModelsURLAndModelForms(t *testing.T) {
	for in, want := range map[string]string{
		"http://127.0.0.1:1234/v1":                    "http://127.0.0.1:1234/v1/models",
		"https://api.example.com/v1/":                 "https://api.example.com/v1/models",
		"https://api.example.com/v1/chat/completions": "https://api.example.com/v1/models",
		"https://api.example.com/v1/models":           "https://api.example.com/v1/models",
	} {
		got, err := aiModelsURL(in)
		if err != nil || got != want {
			t.Errorf("aiModelsURL(%q)=%q,%v want %q", in, got, err, want)
		}
	}
	set := map[string]bool{}
	raw := map[string]interface{}{"data": []interface{}{
		map[string]interface{}{"id": "model-a"},
		map[string]interface{}{"name": "model-b"},
		"model-c",
		map[string]interface{}{"id": 42}, // 非字符串忽略
	}}
	b, _ := json.Marshal(raw)
	var parsed interface{}
	_ = json.Unmarshal(b, &parsed)
	for _, e := range extractModelList(parsed) {
		collectModelEntries(e, set)
	}
	if len(set) != 3 || !set["model-a"] || !set["model-b"] || !set["model-c"] {
		t.Fatalf("模型条目解析异常：%v", set)
	}
}
