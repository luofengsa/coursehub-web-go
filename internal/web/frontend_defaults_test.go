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
		"学习通同账号可并行 ${cxTasks} 门课",
		"cancelSelectedTasks()",
		"const TASK_TABS=[",
		"setTaskTab(tab)",
		"taskCount-${x.key}",
		"task-grid",
		"taskCardHTML(t)",
		"taskCardSignature(t)",
		"taskCancelSel",
		"updateTaskSelectionUI()",
		"taskStatusInfo(t.status)",
		"TASK_LOADING",
		"任务提交或状态变化后会自动显示在这里",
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
		"fetchAIModels()",
		"/api/ai/models",
		"aiModelFetchBtn",
		"aiModelList",
		"clearAIModelChoices()",
		"已自动填入「${picked}」",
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
		"刷课任务点作业（题库 / AI 自动答题）",
		"queueSelectedTaskpoints",
		"doTaskPointHomework",
		"老师布置 + 其他内容",
		"运行中任务已实时生效",
		"queueMetricValues",
		"运行中 ${running} · 排队中 ${queued}",
		"initCustomSelects",
		"cselect-wrap",
		"cselect-menu",
		"clearPageAccountOverrides",
		"return selectedAccount||''",
		"const activeSlug=selectedAccount||''",
		"showTaskLogs",
		"deleteTaskRecord",
		"task-log-list",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("前端默认行为缺失 %q", want)
		}
	}
}

func TestTaskQueueCardsAndTabsStyles(t *testing.T) {
	front, err := Frontend()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := fs.ReadFile(front, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	for _, want := range []string{
		".task-head{",
		".task-tabs{",
		".task-tab.active{",
		".task-tab-count{",
		".task-grid{",
		"repeat(auto-fill,minmax(340px,1fr))",
		".task-card.s-running::before",
		".task-card.s-queued::before",
		".task-card.s-done::before",
		".task-card.s-failed::before",
		".task-card.s-cancelled::before",
		".task-bar>i{",
		".task-empty{",
		".task-log-modal{",
		".task-log-line{",
		"@media(max-width:640px)",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("任务队列卡片样式缺失 %q", want)
		}
	}
}

func TestFrontendFaviconIsLinkedAndEmbedded(t *testing.T) {
	front, err := Frontend()
	if err != nil {
		t.Fatal(err)
	}
	index, err := fs.ReadFile(front, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(index)
	if !strings.Contains(html, `rel="icon"`) || !strings.Contains(html, `/favicon.svg`) {
		t.Fatal("index.html 缺少 favicon link")
	}
	icon, err := fs.ReadFile(front, "favicon.svg")
	if err != nil {
		t.Fatalf("favicon.svg 未被 go:embed 嵌入: %v", err)
	}
	svg := string(icon)
	if !strings.Contains(svg, "<svg") || !strings.Contains(svg, "linearGradient") || !strings.Contains(svg, "</svg>") {
		t.Fatal("favicon.svg 内容不完整")
	}
}

func TestMobileUIResponsiveStyles(t *testing.T) {
	front, err := Frontend()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := fs.ReadFile(front, "index.html")
	html := string(raw)
	for _, want := range []string{
		"viewport-fit=cover",
		`name="theme-color"`,
		`class="eyebrow"`,
		"CourseHub UI Refresh",
		"--surface-2:",
		".eyebrow{",
		"@media(max-width:1180px)",
		"@media(max-width:920px)",
		"@media(max-width:700px)",
		"@media(max-width:380px)",
		"bottom:calc(88px + var(--safe-bottom))",
		".sidebar{",
		"backdrop-filter:blur(22px)",
		".hwTable,",
		".proxyTable",
		"#loginModal>div,#infoModal>div{",
		"#cfgList .row>label{",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("手机端/全量 UI 样式缺失 %q", want)
		}
	}
	rawJS, _ := fs.ReadFile(front, "app.js")
	js := string(rawJS)
	for _, want := range []string{
		"applyThemeChrome(t)",
		"platform-card-head",
		"account-picker-row",
		`class="hwTable"`,
		`class="proxyTable"`,
		"schedule-row",
		"activity-toolbar",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("手机端/全量 UI 交互标记缺失 %q", want)
		}
	}
}
