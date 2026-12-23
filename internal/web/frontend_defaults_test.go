package web

import (
	"io/fs"
	"strings"
	"testing"
)

// 课程/作业页默认筛选与章节进度加载属于前端固定行为，避免后续改版再次丢失。
func TestFrontendCourseDefaults(t *testing.T) {
	front, err := Frontend()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.ReadFile(front, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)
	for _, want := range []string{
		"getFilter('cUndone','1')",
		"getFilter('hUndone','1')",
		"/api/courses?platform=${plat}&deep=1",
		"单账号并发 ${d.concurrency} · 账号间不限",
		"cancelSelectedTasks()",
		"每门课提交为独立任务",
		"keys:[r.key]",
		"captchaAutoResumed",
		"已在其他浏览器/APP完成验证",
		"验证通过 · 已自动续刷",
		"Number(s.progress)||0",
		"transition:width .25s ease",
		"['signin','签到','☑'",
		"二维码签到 / 手动上传提交",
		"submitSigninQR()",
		"scanSignImage(event)",
		"window.jsQR",
		"window.QR.encode",
		"本地扫码缓存",
		"useCachedSignQR",
		"/api/sign/qr/cache",
		"previewSignQR('image')",
		"doIcvePwd()",
		"/api/login/password",
		"icveQrBox",
		"icvePwdBox",
		"icveTab('qr')",
		"paintLoginQr(plat",
		"持续扫码 · 一人扫码，多账号签到",
		"startContinuousScan",
		"stopContinuousScan",
		"/api/sign/queue/status",
		"/api/sign/qr/offer",
		"setSignWatchAccounts",
		"有效学习通账号（可多选）",
		"refreshSigninAccounts",
		"sigValidAccounts",
		"提交给勾选账号排队",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("前端默认行为缺失 %q", want)
		}
	}
}
