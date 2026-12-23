// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"html"
	"net/url"
	"regexp"
	"strings"

	"coursehub/internal/core"
)

// 由 chaoxing.go 物理拆分而来（同包，行为不变）。

// ---------- 作业扫描 ----------

// ScanHomework 扫描老师布置的课程作业（课程「作业」标签页）。
func (s *Chaoxing) ScanHomework() []core.HomeworkItem {
	s.reloadCookies()
	rows, err := s.Courses(false)
	if err != nil {
		return []core.HomeworkItem{}
	}
	return s.scanCourseHomework(rows)
}

// ScanTaskPointHomework 扫描课程章节内未完成的 workid 任务点作业（章节测验/章节检测）。
// 这类内容属于刷课任务点，展示在课程界面，不属于老师布置作业。
func (s *Chaoxing) ScanTaskPointHomework() []core.HomeworkItem {
	out := []core.HomeworkItem{}
	s.reloadCookies()
	rows, err := s.Courses(false)
	if err != nil {
		return out
	}
	for ci, row := range rows {
		info := s.findInfo(row.Key, row.Extra)
		if info == nil {
			continue
		}
		r, err := s.http.Get(studentCourseURL(info.CourseID, info.ClazzID, info.CPI), nil)
		if err != nil {
			continue
		}
		for _, li := range chapterItems(r.Body) {
			if !reCurID.MatchString(li) || !strings.Contains(li, "knowledgeJobCount") {
				continue
			}
			if chapterFinished(li) || chapterHasNoTasks(li) {
				continue
			}
			knowID := checkboxValue(li)
			if knowID == "" {
				continue
			}
			title := pointTitle(li, knowID)
			// 任务点可能分散在同一章节的多个 cards 分页里，逐页扫描直到无 mArg。
			for _, num := range []string{"0", "1", "2", "3", "4", "5", "6"} {
				cr, err := s.http.Get(cardsPageURL(info.ClazzID, info.CourseID, knowID, info.CPI, num), nil)
				if err != nil || len(extractMArg(cr.Body)) == 0 {
					break
				}
				for _, hw := range pendingWorkItems(cr.Body) {
					out = append(out, core.HomeworkItem{
						Platform: "chaoxing", Course: row.Name, Name: title + " · " + hw.Title,
						State: "待完成", Key: "cx:" + info.CourseID + ":" + knowID + ":" + hw.Title,
						Category:    "taskpoint",
						CourseIndex: ci + 1,
						Extra: map[string]string{
							"courseId": info.CourseID, "clazzId": info.ClazzID, "cpi": info.CPI,
							"knowledgeid": knowID, "workId": hw.WorkID, "jobid": hw.JobID, "enc": hw.Enc,
							"ktoken": hw.KToken,
						},
					})
				}
			}
		}
	}
	return out
}

// scanCourseHomework 扫描课程作业标签页（XueXiTong-Plus api/homework.py）。
func (s *Chaoxing) scanCourseHomework(rows []core.CourseRow) []core.HomeworkItem {
	out := []core.HomeworkItem{}
	for ci, row := range rows {
		info := s.findInfo(row.Key, row.Extra)
		if info == nil {
			continue
		}
		// 协议 35 号 E1：stucoursemiddle 会 302 到 mooc2-ans/mycourse/stu，workEnc 在最终落点页。
		// core.Http.Get 的自动跟随在跨域名时拿到的是 38985B 中间页（不含 workEnc），必须手动跟随。
		cp, err := s.http.GetFollowCookies("https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid="+url.QueryEscape(info.CourseID)+
			"&clazzid="+url.QueryEscape(info.ClazzID)+"&ismooc2=1&v=2", 6)
		if err != nil || cp.Status != 200 || !strings.Contains(cp.Body, "workEnc") {
			continue
		}
		workEnc, realCpi := "", info.CPI
		// 隐藏域格式：id="workEnc" name="workEnc" value="<32hex>"
		if m := regexp.MustCompile(`(?s)(?:id|name)="workEnc"[^>]{0,120}?value="([0-9a-f]{32})"`).FindStringSubmatch(cp.Body); len(m) >= 2 {
			workEnc = m[1]
		}
		if workEnc == "" {
			if i := strings.Index(cp.Body, "workEnc"); i >= 0 {
				seg := cp.Body[i:]
				if j := strings.Index(seg, "value=\""); j >= 0 && j < 200 {
					seg = seg[j+7:]
					if k := strings.Index(seg, "\""); k > 0 {
						workEnc = seg[:k]
					}
				}
			}
		}
		if cpiIdx := strings.Index(cp.Body, "name=\"cpi\""); cpiIdx >= 0 {
			seg := cp.Body[cpiIdx:]
			if j := strings.Index(seg, "value=\""); j >= 0 && j < 200 {
				seg = seg[j+7:]
				if k := strings.Index(seg, "\""); k > 0 {
					realCpi = seg[:k]
				}
			}
		}
		if workEnc == "" {
			continue
		}
		lr, err := s.http.Get("https://mooc1.chaoxing.com/mooc-ans/mooc2/work/list?courseId="+url.QueryEscape(info.CourseID)+
			"&classId="+url.QueryEscape(info.ClazzID)+"&cpi="+url.QueryEscape(realCpi)+"&ut=s&enc="+url.QueryEscape(workEnc), nil)
		if err != nil || !lr.OK() {
			continue
		}
		// 正则解析 <li data="...work/task...">…overHidden2…status…</li>
		liRe := regexp.MustCompile(`(?s)<li[^>]*data="([^"]*/work/task[^"]*)"[^>]*>(.*?)</li>`)
		for _, m := range liRe.FindAllStringSubmatch(lr.Body, -1) {
			data, inner := m[1], m[2]
			title := ""
			if tm := regexp.MustCompile(`(?s)class="[^"]*overHidden2[^"]*"[^>]*>(.*?)</`).FindStringSubmatch(inner); len(tm) > 1 {
				title = stripTagsGo(tm[1])
			}
			state := ""
			if sm := regexp.MustCompile(`(?s)class="[^"]*status[^"]*"[^>]*>(.*?)</`).FindStringSubmatch(inner); len(sm) > 1 {
				state = stripTagsGo(sm[1])
			}
			// 对齐 XueXiTong-Plus api/homework.py 的 DONE_MARKS / CLOSED_MARKS：
			// 这些状态都不是待做作业，避免把待批阅/互评/已关闭项目误列入作业队列。
			if title == "" || containsAnyStr(state, "已完成", "待批阅", "已批阅", "已交", "已提交", "互评",
				"已截止", "已过期", "已结束", "已关闭", "截止") {
				continue
			}
			q, _ := url.Parse(data)
			pv := q.Query()
			workID, answerID, enc := pv.Get("workId"), pv.Get("answerId"), pv.Get("enc")
			if workID == "" {
				continue
			}
			extra := map[string]string{"workId": workID, "answerId": answerID, "enc": enc,
				"url": data, "courseId": info.CourseID, "clazzId": info.ClazzID, "cpi": realCpi}
			out = append(out, core.HomeworkItem{Platform: "chaoxing", Course: row.Name, Name: title,
				State: state, Key: "cxhw:" + info.CourseID + ":" + workID, Category: "teacher", CourseIndex: ci + 1, Extra: extra})
		}
	}
	return out
}

func stripTagsGo(s string) string {
	s = regexp.MustCompile(`(?s)<[^>]+>`).ReplaceAllString(s, "")
	return strings.TrimSpace(html.UnescapeString(s))
}

// containsAnyStr 判断字符串是否包含任一子串。
func containsAnyStr(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// 作业标签页扫描结束
