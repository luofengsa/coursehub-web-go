package web

import (
	"errors"
	"testing"

	"coursehub/internal/core"
)

// TestBrushCaptchaRecorded 刷课被验证码拦截（code=-12）时，必须写入一条待处理验证码记录，
// 带账号、平台、rac 与原任务 payload（供后续确认续跑）。
func TestBrushCaptchaRecorded(t *testing.T) {
	root := t.TempDir()
	s := NewServer(root)
	t.Cleanup(func() { s.queue.Close() })
	s.CoursesFn = func(platform, account string, deep bool) ([]core.CourseRow, error) {
		return []core.CourseRow{{
			Platform: "zhs", Key: "k1", Name: "[知到] 测试课",
			Extra: map[string]string{"rac": "RAC123", "kind": "zhidao"},
		}}, nil
	}
	s.BrushFn = func(platform, account string, rows []core.CourseRow, cb func(string, float64, string), task *core.Task) error {
		return errors.New("触发平台风控（code=-12：需要弹出滑块验证）——请在智慧树/知到网页端/APP 完成滑块验证后再重试")
	}
	task := &core.Task{ID: "T-test", Name: "刷课测试", Account: "acc1", Action: "brush"}
	d := map[string]interface{}{
		"action": "brush", "platform": "zhs", "account": "acc1", "name": "刷课测试",
		"keys": []interface{}{"k1"},
	}
	task.SetPayload(d)
	err := s.runTask(task, "brush", d, func(string, float64, string) {})
	if err == nil {
		t.Fatal("runTask 应返回刷课失败")
	}

	items := s.captchaStore.List()
	pending := 0
	var got core.CaptchaItem
	for _, it := range items {
		if !it.Resolved {
			pending++
			got = it
		}
	}
	if pending != 1 {
		t.Fatalf("刷课被 -12 拦截应写入 1 条待处理验证码，实际 pending=%d items=%+v", pending, items)
	}
	if got.Account != "acc1" || got.Platform != "zhs" || got.Rac != "RAC123" {
		t.Fatalf("记录字段不对：%+v", got)
	}
	if got.Payload == nil {
		t.Fatal("记录应带原任务 payload（供确认续跑）")
	}
	if !core.IsCaptchaError(got.Message) {
		t.Fatalf("message 不应被 IsCaptchaError 拒绝：%q", got.Message)
	}
}

// TestCourseScanCaptchaRecorded 课程扫描（非刷课任务）被 -12 拦截时也会写入验证码清单。
func TestCourseScanCaptchaRecorded(t *testing.T) {
	root := t.TempDir()
	s := NewServer(root)
	t.Cleanup(func() { s.queue.Close() })
	s.CoursesFn = func(platform, account string, deep bool) ([]core.CourseRow, error) {
		return nil, errors.New("需要验证码（-12）")
	}
	_ = s.scanCoursesForAccount([]string{"zhs"}, "acc1", false)
	items := s.captchaStore.List()
	found := false
	for _, it := range items {
		if !it.Resolved && it.Account == "acc1" && it.Action == "course" {
			found = true
		}
	}
	if !found {
		t.Fatalf("课程扫描被 -12 拦截应写入验证码清单，实际 %+v", items)
	}
}
