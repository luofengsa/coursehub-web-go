// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"coursehub/internal/core"
)

// TestLiveBrushChaoxing 真实账号刷课集成测试（默认跳过，不影响常规 go test）。
// 环境变量门控：
//
//	CX_BRUSH_LIVE=1       启用本测试
//	CX_BRUSH_SCAN=1       扫描每门课的章节/未完成数，不刷课
//	CX_SCAN_N=N           扫描前 N 门课（默认全部）
//	CX_BRUSH_COURSE=N     要测试的课程序号（1 基），默认 1
//	CX_BRUSH_DRYRUN=1     只展开第一个未完成章节的任务点，不发完成请求
//	CX_BRUSH_LIMIT=N      最多刷 N 个未完成章节，0=只探测不刷（默认 0）
//
// cookie 来源：profiles/default/state/chaoxing_cookies.txt（从已登录档案复制而来）。
// 本测试直接调用 Go 平台层，不依赖 web 端口，不干扰正在运行的旧 Java 服务。
func TestLiveBrushChaoxing(t *testing.T) {
	if os.Getenv("CX_BRUSH_LIVE") != "1" {
		t.Skip("设置 CX_BRUSH_LIVE=1 启用真实刷课测试")
	}
	root, _ := os.Getwd()
	slug := os.Getenv("CX_SLUG")
	if slug == "" {
		slug = "default"
	}
	stateDir := filepath.Clean(filepath.Join(root, "..", "..", "profiles", slug, "state"))
	if _, err := os.Stat(filepath.Join(stateDir, "chaoxing_cookies.txt")); err != nil {
		t.Fatalf("缺少登录 cookie：%s", stateDir)
	}

	s := NewChaoxing(stateDir)
	if state := s.VerifyLogin(); state != "VALID" {
		t.Fatalf("登录态无效：%s", state)
	}
	fmt.Println("[LIVE] 登录态 = VALID")

	courses, err := s.Courses(false)
	if err != nil {
		t.Fatalf("Courses 失败：%v", err)
	}
	fmt.Printf("[LIVE] 课程数 = %d\n", len(courses))
	if len(courses) == 0 {
		t.Fatal("课程列表为空")
	}

	if os.Getenv("CX_BRUSH_SCAN") == "1" {
		scanCourses(s, courses)
		return
	}

	ci := 1
	fmt.Sscanf(os.Getenv("CX_BRUSH_COURSE"), "%d", &ci)
	if ci < 1 || ci > len(courses) {
		ci = 1
	}
	probeAndBrush(s, courses[ci-1], ci)
}

// scanCourses 扫描每门课的章节总数/未完成数，用于挑选刷课目标。
func scanCourses(s *Chaoxing, courses []core.CourseRow) {
	scanN := len(courses)
	var want int
	fmt.Sscanf(os.Getenv("CX_SCAN_N"), "%d", &want)
	if want > 0 && want < scanN {
		scanN = want
	}
	for i := 0; i < scanN; i++ {
		cc := courses[i]
		ii := s.findInfo(cc.Key, cc.Extra)
		if ii == nil {
			fmt.Printf("[SCAN] #%d %s findInfo=nil\n", i+1, cc.Name)
			continue
		}
		pts, pe := s.cxPoints(ii.CourseID, ii.ClazzID, ii.CPI)
		pending := 0
		for _, p := range pts {
			if !p.Finished {
				pending++
			}
		}
		fmt.Printf("[SCAN] #%d %s 章节=%d 未完成=%d err=%v\n", i+1, cc.Name, len(pts), pending, pe)
	}
}

// probeAndBrush 对单门课做协议探测，并按 CX_BRUSH_LIMIT 受控刷课。
func probeAndBrush(s *Chaoxing, c core.CourseRow, ci int) {
	fmt.Printf("[LIVE] 目标课程 #%d %s key=%s extra=%v\n", ci, c.Name, c.Key, c.Extra)
	total, done, e := s.decodeVideoProgress(c.Key, c.Extra["clazzId"], c.Extra["cpi"])
	fmt.Printf("[LIVE] 完成统计：%d/%d err=%v\n", done, total, e)

	info := s.findInfo(c.Key, c.Extra)
	if info == nil {
		return
	}
	points, e := s.cxPoints(info.CourseID, info.ClazzID, info.CPI)
	if e != nil {
		return
	}
	pending := []cxPoint{}
	for _, p := range points {
		if !p.Finished {
			pending = append(pending, p)
		}
	}
	fmt.Printf("[LIVE] 章节总数=%d 未完成=%d\n", len(points), len(pending))
	for i, p := range pending {
		if i < 10 {
			fmt.Printf("[LIVE]   待刷 #%d %s (id=%s)\n", i+1, p.Title, p.ID)
		}
	}
	if len(pending) == 0 {
		return
	}

	if os.Getenv("CX_BRUSH_DRYRUN") == "1" {
		p := pending[0]
		jobs, ji := s.getJobs(info.CourseID, info.ClazzID, info.CPI, p.ID)
		fmt.Printf("[DRY] 章节 %s 任务点=%d knowID=%s archived=%v notOpen=%v\n", p.Title, len(jobs), ji.KnowID, ji.Archived, ji.NotOpen)
		for i, j := range jobs {
			fmt.Printf("[DRY]   job#%d type=%s jobid=%s workid=%s workenc=%s rt=%s\n", i+1, j.Type, j.JobID, j.WorkID, j.WorkEnc, j.RT)
		}
		return
	}
	if os.Getenv("CX_BRUSH_DIAG") == "1" {
		p := pending[0]
		jobs, ji := s.getJobs(info.CourseID, info.ClazzID, info.CPI, p.ID)
		ci := courseInfo{CourseID: info.CourseID, ClazzID: info.ClazzID, CPI: info.CPI}
		for i, j := range jobs {
			res := s.processJob(j, ci, ji, p.ID, 1.0)
			fmt.Printf("[DIAG] job#%d type=%s workid=%s -> %v\n", i+1, j.Type, j.WorkID, res)
		}
		return
	}

	limit := 0
	fmt.Sscanf(os.Getenv("CX_BRUSH_LIMIT"), "%d", &limit)
	if limit <= 0 {
		fmt.Println("[LIVE] CX_BRUSH_LIMIT<=0，跳过实际刷课（仅协议探测）")
		return
	}
	if limit > len(pending) {
		limit = len(pending)
	}
	for i := 0; i < limit; i++ {
		p := pending[i]
		fmt.Printf("[LIVE] 刷章节 %s (id=%s)\n", p.Title, p.ID)
		res := s.processChapter(*info, p, 1.0)
		fmt.Printf("[LIVE] 结果 = %v (0成功/1失败/2未开放)\n", res)
	}
	fmt.Printf("[LIVE] 实际刷课章节数 = %d\n", limit)
}
