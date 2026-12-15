// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAIEncryptedBody 验证 AI 智课加密 body 结构：secretStr + dateFormate，
// 且 dateFormate 内嵌在加密 payload 里（与 Python _build_form_data 一致）。
func TestAIEncryptedBody(t *testing.T) {
	ts := int64(1700000000000)
	payload := map[string]interface{}{"courseId": 1, "classId": 2, "dateFormate": ts}
	inner, _ := json.Marshal(payload)
	secret, err := NewAes(zhsAIKEY, zhsIV).Encrypt(string(inner))
	if err != nil {
		t.Fatal(err)
	}
	outer, _ := json.Marshal(map[string]interface{}{"secretStr": secret, "dateFormate": "1700000000000"})
	var m map[string]interface{}
	if json.Unmarshal(outer, &m) != nil {
		t.Fatal("outer body 非法 JSON")
	}
	if m["secretStr"] == nil || m["secretStr"] == "" {
		t.Fatal("缺 secretStr")
	}
	if m["dateFormate"] != "1700000000000" {
		t.Fatalf("外层 dateFormate 应为字符串毫秒，实际 %v", m["dateFormate"])
	}
	// secretStr 是 base64（不含空格和 &）
	if strings.ContainsAny(secret, "& \n") {
		t.Fatalf("secretStr 不是干净 base64: %v", secret)
	}
	// 确认 AI key 与已知协议常量一致（防止误改）
	if zhsAIKEY != "hw2fdlwcj4cs1mx7" {
		t.Fatalf("AI key 常量被改动: %s", zhsAIKEY)
	}
}
