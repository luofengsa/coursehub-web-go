// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"strings"
	"testing"
)

func TestChapterItemsNestedParentAndChildSeparated(t *testing.T) {
	page := `<ul>
<li><div class="chapter_item" id="cur100" title="1.4 父任务目录" onclick="toOld('c','100')">
  <div class="catalog_task"><div class="catalog_jindu"><span class="catalog_points_yi">0</span></div></div>
  <ul>
    <li><div class="chapter_item" id="cur101" title="1.4.1 子任务：局域网设置">
      <div class="catalog_task"><input type="hidden" value="1" class="knowledgeJobCount">
      <div class="catalog_jindu"><span class="catalog_points_yi">1</span><span class="bntHoverTips">1个待完成任务点<i></i></span></div></div>
    </div></li>
    <li><div class="chapter_item" id="cur102" title="1.4.2 子任务：共享设置">
      <div class="catalog_task"><input type="hidden" value="1" class="knowledgeJobCount">
      <div class="catalog_jindu"><span class="catalog_points_yi">1</span><span class="bntHoverTips">已完成<i></i></span></div></div>
    </div></li>
  </ul>
</div></li>
</ul>`
	items := chapterItems(page)
	if len(items) != 3 {
		t.Fatalf("chapterItems=%d want 3 (parent + 2 children)", len(items))
	}
	if got := reCurID.FindStringSubmatch(items[0])[1]; got != "100" {
		t.Fatalf("parent id=%s", got)
	}
	if got := reCurID.FindStringSubmatch(items[1])[1]; got != "101" {
		t.Fatalf("child1 id=%s", got)
	}
	if got := reCurID.FindStringSubmatch(items[2])[1]; got != "102" {
		t.Fatalf("child2 id=%s", got)
	}
	// 父目录自身 0 任务点应跳过；不能因为包含子节点的待完成/已完成标记而误判。
	if !chapterHasNoTasks(items[0]) {
		t.Fatal("empty parent folder should be treated as no-task")
	}
	if chapterFinished(items[0]) {
		t.Fatal("parent folder must not inherit child finished marker")
	}
	// 子节点各自保留真实状态。
	if chapterHasNoTasks(items[1]) || chapterFinished(items[1]) {
		t.Fatal("pending child should remain pending")
	}
	if chapterHasNoTasks(items[2]) || !chapterFinished(items[2]) {
		t.Fatal("completed child should remain finished")
	}
	if strings.Contains(items[0], "knowledgeJobCount") {
		t.Fatal("parent segment leaked nested child task markers")
	}
}

func TestDecorateCxCardJobsKeepsPerPageDefaults(t *testing.T) {
	info0 := cxJobInfo{KToken: "token-page-0", QnEnc: "qn-0", ReportTI: 60, KnowID: "100"}
	info1 := cxJobInfo{KToken: "token-page-1", QnEnc: "qn-1", ReportTI: 60, KnowID: "100"}
	jobs0 := decorateCxCardJobs([]cxJob{{Type: "video", JobID: "v0"}}, info0, "0", "100")
	jobs1 := decorateCxCardJobs([]cxJob{{Type: "workid", WorkID: "w1"}}, info1, "1", "100")
	if len(jobs0) != 1 || len(jobs1) != 1 {
		t.Fatal("decorate dropped jobs")
	}
	if jobs0[0].CardNum != "0" || jobs0[0].KnowledgeID != "100" || jobs0[0].CardInfo.KToken != "token-page-0" {
		t.Fatalf("page0 job=%+v", jobs0[0])
	}
	if jobs1[0].CardNum != "1" || jobs1[0].KnowledgeID != "100" || jobs1[0].CardInfo.KToken != "token-page-1" {
		t.Fatalf("page1 job=%+v", jobs1[0])
	}
	// 聚合 info 只能作为缺省；processJob 必须优先采用任务点所属页的 defaults。
	merged := append(jobs0, jobs1...)
	var aggregate cxJobInfo
	if len(merged) > 0 && merged[0].CardInfo.KToken == "" {
		t.Fatal("expected per-job info")
	}
	_ = aggregate
	if merged[0].CardInfo.KToken == merged[1].CardInfo.KToken {
		t.Fatal("different card pages must keep independent tokens")
	}
}
