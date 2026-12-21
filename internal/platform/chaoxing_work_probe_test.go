// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"coursehub/internal/core"
)

// TestLiveProbeChapterWork 真实抓取章节检测 api/work 响应，确认取题形态（只读）。
func TestLiveProbeChapterWork(t *testing.T) {
	if os.Getenv("CX_BRUSH_LIVE") != "1" {
		t.Skip("设置 CX_BRUSH_LIVE=1 启用")
	}
	root, _ := os.Getwd()
	slug := os.Getenv("CX_SLUG")
	if slug == "" {
		slug = "default"
	}
	stateDir := filepath.Clean(filepath.Join(root, "..", "..", "profiles", slug, "state"))
	s := NewChaoxing(stateDir)
	if st := s.VerifyLogin(); st != "VALID" {
		t.Fatalf("登录态=%s", st)
	}
	// 目标课程由环境变量提供，避免在仓库中保留真实课程 ID。
	courseID, clazzID, cpi := os.Getenv("CX_WORK_COURSE_ID"), os.Getenv("CX_WORK_CLASS_ID"), os.Getenv("CX_WORK_CPI")
	if courseID == "" || clazzID == "" || cpi == "" {
		t.Skip("设置 CX_WORK_COURSE_ID/CX_WORK_CLASS_ID/CX_WORK_CPI 后启用")
	}
	points, err := s.cxPoints(courseID, clazzID, cpi)
	if err != nil || len(points) == 0 {
		t.Fatalf("cxPoints 失败: %v", err)
	}
	fmt.Printf("[WORK] 章节数=%d\n", len(points))
	found := 0
	for _, p := range points {
		// 抓 cards 拿 card 顶层 enc（api/work 需要）
		cardEnc := ""
		cr, _ := s.http.Get(cardsPageURL(clazzID, courseID, p.ID, cpi, "0"), nil)
		if cr.OK() {
			mArg := extractMArg(cr.Body)
			for _, o := range core.JArr(mArg["attachments"]) {
				m := core.JObj(o)
				if strings.ToLower(core.JStr(m, "type")) == "workid" && core.JStr(m, "jobid") != "" {
					cardEnc = core.JStr(m, "enc")
				}
			}
		}
		jobs, ji := s.getJobs(courseID, clazzID, cpi, p.ID)
		for _, j := range jobs {
			if j.Type != "workid" || j.WorkID == "" {
				continue
			}
			fmt.Printf("[WORK] 找到章节检测: 章节=%s job.JobID=%s WorkID=%s cardEnc=%s ji.KnowID=%s ji.KToken=%s\n",
				p.Title, j.JobID, j.WorkID, cardEnc, ji.KnowID, ji.KToken)
			wid := strings.TrimPrefix(j.WorkID, "work-")
			if wid == j.WorkID {
				wid = strings.TrimPrefix(j.JobID, "work-")
			}
			u := "https://mooc1.chaoxing.com/mooc-ans/api/work?api=1&workId=" + urlQ(wid) +
				"&jobid=" + urlQ(j.JobID) + "&originJobId=" + urlQ(j.JobID) +
				"&needRedirect=true&skipHeader=true&knowledgeid=" + urlQ(ji.KnowID) +
				"&ktoken=" + urlQ(ji.KToken) + "&cpi=" + urlQ(cpi) + "&ut=s&clazzId=" + urlQ(clazzID) +
				"&type=&enc=" + urlQ(cardEnc) + "&mooc2=1&courseid=" + urlQ(courseID)
			r, e := s.http.Get(u, map[string]string{"Referer": "https://mooc1.chaoxing.com/"})
			fmt.Printf("[WORK] api/work status=%d len=%d err=%v\n", r.Status, len(r.Body), e)
			// 变体：mooc2-ans host + 章节页 Referer
			if os.Getenv("CX_WORK_HOST_VARIANTS") == "1" {
				for _, v := range []struct{ host, ref string }{
					{"https://mooc2-ans.chaoxing.com", "https://mooc2-ans.chaoxing.com/"},
					{"https://mooc1.chaoxing.com", "https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId=" + ji.KnowID + "&courseId=" + courseID + "&clazzid=" + clazzID + "&cpi=" + cpi},
				} {
					vu := u
					if strings.HasPrefix(u, "https://mooc1.chaoxing.com") {
						vu = v.host + strings.TrimPrefix(u, "https://mooc1.chaoxing.com")
					}
					vr, ve := s.http.Get(vu, map[string]string{"Referer": v.ref})
					fmt.Printf("[WORK] variant host=%s status=%d len=%d singleQuesId=%v err=%v\n", v.host, vr.Status, len(vr.Body), strings.Contains(vr.Body, "singleQuesId"), ve)
				}
			}
			fmt.Printf("[WORK] has singleQuesId=%v has Zy_TItle=%v has TiMu=%v has form=%v has 教师未创建=%v\n",
				strings.Contains(r.Body, "singleQuesId"), strings.Contains(r.Body, "Zy_TItle"),
				strings.Contains(r.Body, "TiMu"), strings.Contains(r.Body, "<form"), strings.Contains(r.Body, "教师未创建"))
			if os.Getenv("CX_WORK_DUMP") == "1" {
				os.WriteFile(filepath.Join(root, fmt.Sprintf("chapter_work_dump_%d.html", found)), []byte(r.Body), 0644)
			}
			// 同时探测 work/getWork（Go 简化版用的 JSON 入口）
			gu := "https://mooc1.chaoxing.com/mooc-ans/work/getWork?workId=" + urlQ(wid) +
				"&courseId=" + courseID + "&clazzId=" + clazzID + "&knowledgeId=" + ji.KnowID
			gr, ge := s.http.Get(gu, nil)
			fmt.Printf("[WORK] getWork status=%d len=%d err=%v hasQuestions=%v body=%s\n",
				gr.Status, len(gr.Body), ge, strings.Contains(gr.Body, "questions"), gr.Body[:min(150, len(gr.Body))])
			// 打印 workid 附件完整字段，看有无 token/enc 可构造提交
			if cr.OK() {
				mArg := extractMArg(cr.Body)
				for _, o := range core.JArr(mArg["attachments"]) {
					m := core.JObj(o)
					if strings.ToLower(core.JStr(m, "type")) == "workid" {
						jb, _ := json.Marshal(m)
						fmt.Printf("[WORK] workid card JSON: %s\n", string(jb))
						fmt.Printf("[WORK] workid isPassed=%v job=%v\n", m["isPassed"], m["job"])
					}
				}
			}
			// 探测：直接空答案提交 addStudentWorkNew（看服务端是否接受"跳过式完成"）
			if os.Getenv("CX_WORK_PROBE_SUBMIT") == "1" {
				form := "workId=" + urlQ(wid) + "&jobid=" + urlQ(j.JobID) + "&originJobId=" + urlQ(j.JobID) +
					"&courseId=" + courseID + "&clazzId=" + clazzID + "&cpi=" + cpi +
					"&knowledgeid=" + urlQ(ji.KnowID) + "&ktoken=" + urlQ(ji.KToken) +
					"&enc=" + urlQ(cardEnc) + "&answerwqbid=&pyFlag="
				sr, se := s.http.PostForm("https://mooc1.chaoxing.com/mooc-ans/work/addStudentWorkNew", form,
					map[string]string{"X-Requested-With": "XMLHttpRequest", "Origin": "https://mooc1.chaoxing.com", "Referer": "https://mooc1.chaoxing.com/"})
				fmt.Printf("[WORK] empty-submit status=%d body=%s err=%v\n", sr.Status, sr.Body[:min(200, len(sr.Body))], se)
			}
			found++
			if found >= 3 {
				break
			}
		}
		if found >= 3 {
			break
		}
	}
	fmt.Printf("[WORK] 找到检测数=%d\n", found)
}

func urlQ(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "&", "%26"), "=", "%3D") }
