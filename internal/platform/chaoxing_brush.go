// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"coursehub/internal/core"
)

// 由 chaoxing.go 物理拆分而来（同包，行为不变）。

// ---------- 刷课 ----------

func (s *Chaoxing) cxPoints(courseID, clazzID, cpi string) ([]cxPoint, error) {
	r, err := s.http.Get(studentCourseURL(courseID, clazzID, cpi), nil)
	if err != nil {
		return nil, err
	}
	out := []cxPoint{}
	for _, li := range chapterItems(r.Body) {
		m := reCurID.FindStringSubmatch(li)
		if len(m) < 2 {
			continue
		}
		id := m[1]
		finished := chapterFinished(li) || chapterHasNoTasks(li)
		out = append(out, cxPoint{ID: id, Title: pointTitle(li, id), Finished: finished})
	}
	return out, nil
}

// jobInfo 对齐 chaoxing _extract_job_info：从 cards_data.defaults 提取。
type cxJobInfo struct {
	KToken   string
	MtEnc    string
	ReportTI int64 // reportTimeInterval
	DefEnc   string
	CardID   string
	CPI      string
	QnEnc    string
	KnowID   string
	NotOpen  bool
	Archived bool // defaults.isFiled==1 || state==1：前端不发上报，后端同理（协议 §8.3）
}

// extractJobInfo 从 mArg defaults 拿 ktoken/mtEnc/defenc/qnenc 等（章节检测提交用）。
func extractJobInfo(cardsData map[string]interface{}) cxJobInfo {
	ji := cxJobInfo{ReportTI: 60}
	def := core.JObj(cardsData["defaults"])
	if len(def) == 0 {
		return ji
	}
	ji.KToken = core.JStr(def, "ktoken")
	ji.MtEnc = core.JStr(def, "mtEnc")
	if v := core.JNum(def, "reportTimeInterval", 60); v > 0 {
		ji.ReportTI = int64(v)
	}
	ji.DefEnc = core.JStr(def, "defenc")
	ji.CardID = core.JStr(def, "cardid")
	ji.CPI = core.JStr(def, "cpi")
	ji.QnEnc = core.JStr(def, "qnenc")
	ji.KnowID = core.JStr(def, "knowledgeid")
	return ji
}

// jstrAny 从 card/property 两级取字符串字段（对齐 chaoxing 的 card.get / property.get 双查）。
func jstrAny(card, prop map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v := core.JStr(card, k); v != "" {
			return v
		}
	}
	if len(prop) > 0 {
		for _, k := range keys {
			if v := core.JStr(prop, k); v != "" {
				return v
			}
		}
	}
	return ""
}

// processReadTask 对齐 _process_read_task：job 为 None 时的阅读任务。
func processReadTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	knowID := jstrAny(card, prop, "knowledgeid")
	jtok := jstrAny(card, prop, "jtoken")
	if jobID == "" || jtok == "" {
		return nil
	}
	return &cxJob{Type: "read", JobID: jobID, JToken: jtok, OtherInfo: knowID,
		Name: jstrAny(card, prop, "name", "title")}
}

// processWorkTask 对齐 _process_work_task：章节检测。
func processWorkTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	workID := jstrAny(card, prop, "workid")
	if jobID == "" && workID == "" {
		return nil
	}
	return &cxJob{Type: "workid", JobID: jobID, WorkID: workID,
		ObjectID: jstrAny(card, prop, "objectId", "objectid"),
		JToken:   jstrAny(card, prop, "jtoken"),
		WorkEnc:  core.JStr(card, "enc"), // 章节检测 api/work 取题需要 card 顶层 enc
		Name:     jstrAny(card, prop, "title", "name")}
}

// processDocumentTask 对齐 _process_document_task。
func processDocumentTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	if jobID == "" {
		return nil
	}
	return &cxJob{Type: "document", JobID: jobID,
		ObjectID:  jstrAny(card, prop, "objectId", "objectid"),
		OtherInfo: core.JStr(card, "otherInfo"),
		JToken:    jstrAny(card, prop, "jtoken"),
		Name:      jstrAny(card, prop, "name", "title"),
		KnowIDref: jstrAny(card, prop, "knowledgeid")}
}

// processLiveTask 直播任务点（saveTimePc 观看时长上报）。
func processLiveTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	if jobID == "" {
		jobID = core.JStr(prop, "_jobid")
	}
	if jobID == "" {
		return nil // 无 jobid 就不下发无效请求（processJob 会用空 id 拼 URL）
	}
	return &cxJob{Type: "live", JobID: jobID,
		Name: jstrAny(card, prop, "title", "name"), Property: prop,
		ObjectID: jstrAny(card, prop, "objectId", "objectid")}
}

// processVideoTask 对齐 _process_video_task。
func processVideoTask(card map[string]interface{}) *cxJob {
	prop := core.JObj(card["property"])
	jobID := jstrAny(card, prop, "jobid")
	objID := jstrAny(card, prop, "objectId", "objectid")
	if jobID == "" || objID == "" {
		return nil
	}
	play, _ := strconv.ParseInt(core.JStr(card, "playTime"), 10, 64)
	return &cxJob{Type: "video", JobID: jobID, ObjectID: objID,
		Name:                  jstrAny(card, prop, "name"),
		OtherInfo:             core.JStr(card, "otherInfo"),
		MID:                   core.JStr(card, "mid"),
		AID:                   core.JStr(card, "aid"),
		PlayTime:              play,
		RT:                    jstrAny(card, prop, "rt"),
		AttDur:                jstrAny(card, prop, "attDuration"),
		AttDurEnc:             jstrAny(card, prop, "attDurationEnc"),
		FaceEnc:               jstrAny(card, prop, "videoFaceCaptureEnc"),
		StartTime:             jstrAny(card, prop, "startTime"),
		EndTime:               jstrAny(card, prop, "endTime"),
		RandomCaptureTime:     jstrAny(card, prop, "randomCaptureTime"),
		RandomCaptureTimeList: jstrAny(card, prop, "randomFaceCaptureTimeList"),
		FirstPlayFace:         jstrAny(card, prop, "firstPlayFace"),
		IsShowFaceCollect:     jstrAny(card, prop, "isShowFaceCollection"),
		SilentFaceCollect:     jstrAny(card, prop, "silentFaceCollect"),
		SupportHeartbeat:      jstrAny(card, prop, "supportHeartbeat"),
		EnableFastForward:     jstrAny(card, prop, "enableFastForward"),
		EnableSwitchWindow:    jstrAny(card, prop, "enableSwitchWindow"),
		VideoEnc:              jstrAny(card, prop, "videoEnc")}
}

// processAttachmentCards 对齐 _process_attachment_cards：按 type 分派、otherInfo 按 & split。
// 修复（真实刷课实测）：原逻辑「job==null 无条件走 read」会把 document(pptx/pdf) 任务点
// 误判为 read → 走 /job/readv2 返回 illegal params。实测 attachment type=document 且 job=null
// 但有顶层 jobid+jtoken，前端 isJob()==true，应走 /job/document。故改为按 type 优先分派，
// 仅当 type 缺失且顶层 jobid 为空时才回退 read（协议「文档任务点协议」§2.2/§5.4）。
func processAttachmentCards(cards []interface{}) []cxJob {
	out := []cxJob{}
	for _, o := range cards {
		card := core.JObj(o)
		if core.JBool(card["isPassed"]) {
			continue
		}
		// otherInfo 取 & 前第一段（chaoxing: Fixing other info... split('&')[0]）
		if oi := core.JStr(card, "otherInfo"); strings.Contains(oi, "&") {
			card["otherInfo"] = strings.SplitN(oi, "&", 2)[0]
		}
		typ := strings.ToLower(core.JStr(card, "type"))
		var job *cxJob
		switch typ {
		case "video":
			job = processVideoTask(card)
		case "live":
			job = processLiveTask(card)
		case "document":
			job = processDocumentTask(card)
		case "workid":
			job = processWorkTask(card)
		case "read":
			job = processReadTask(card)
		default:
			// type 缺失/null：仅当无顶层 jobid 时按 read 兜底（对齐 chaoxing 的 job==None→read）。
			if strings.TrimSpace(core.JStr(card, "jobid")) == "" {
				job = processReadTask(card)
			}
		}
		if job != nil {
			out = append(out, *job)
		}
	}
	return out
}

// decodeCourseCard 对齐 decode_course_card：返回任务列表 + job_info（含 notOpen）。
func (s *Chaoxing) decodeCourseCard(page string) ([]cxJob, cxJobInfo) {
	if strings.Contains(page, "章节未开放") {
		return []cxJob{}, cxJobInfo{NotOpen: true}
	}
	// 不再 ReplaceAll(page," ","")：会破坏 attachments.name 与 otherInfo 原样串（协议 §8.2⑤）。
	// 用锚定 "mArg = {" + 花括号配平，避免 JSON 内含 "};" 时非贪婪正则提前截断。
	loc := reMAArgAssign.FindStringIndex(page)
	if loc == nil {
		return []cxJob{}, cxJobInfo{}
	}
	open := strings.IndexByte(page[loc[0]:loc[1]], '{')
	if open < 0 {
		return []cxJob{}, cxJobInfo{}
	}
	seg := balanceJSONObject(page, loc[0]+open)
	if seg == "" {
		return []cxJob{}, cxJobInfo{}
	}
	cardsData := core.JObj(core.Parse(seg))
	if len(cardsData) == 0 {
		return []cxJob{}, cxJobInfo{}
	}
	info := extractJobInfo(cardsData)
	// defaults 归档/结课短路：前端 isFiled==1 || state==1 直接 return 不发上报（协议 §8.3）。
	if def := core.JObj(cardsData["defaults"]); len(def) > 0 {
		if int(core.JNum(def, "isFiled", 0)) == 1 || int(core.JNum(def, "state", 0)) == 1 {
			info.Archived = true
		}
	}
	jobs := processAttachmentCards(core.JArr(cardsData["attachments"]))
	return jobs, info
}

// getJobs 展开章节 cards（num=0..6）里的未完成任务点；同时回收 job_info（以最后一次为准）。
func (s *Chaoxing) getJobs(courseID, clazzID, cpi, pointID string) ([]cxJob, cxJobInfo) {
	out := []cxJob{}
	var lastInfo cxJobInfo
	info := cxJobInfo{ReportTI: 60}
	hasInfo, anyMArg, sawNotOpen, sawArchived := false, false, false, false
	for _, num := range []string{"0", "1", "2", "3", "4", "5", "6"} {
		r, err := s.http.Get(cardsPageURL(clazzID, courseID, pointID, cpi, num), nil)
		if err != nil || r.Status != 200 {
			continue
		}
		mArg := extractMArg(r.Body)
		if len(mArg) == 0 {
			// 卡片页按 num 分页，某页没有 mArg 即分页结束；先前已拿到的任务点保留。
			if anyMArg {
				break
			}
			continue
		}
		anyMArg = true
		jobs, ji := s.decodeCourseCard(r.Body)
		if ji.NotOpen {
			sawNotOpen = true
		}
		if ji.Archived {
			sawArchived = true
		}
		if ji.KToken != "" || ji.QnEnc != "" {
			lastInfo, hasInfo = ji, true
		}
		out = append(out, decorateCxCardJobs(jobs, ji, num, pointID)...)
	}
	if hasInfo {
		info = lastInfo
	}
	info.NotOpen = sawNotOpen && !hasInfo
	info.Archived = sawArchived || (hasInfo && lastInfo.Archived)
	return out, info
}

// decorateCxCardJobs 给某一 cards 分页解析出的任务点补卡片序号、knowledgeid 和该页 defaults。
// 同一章节的任务点可能分布在 num=0、1…多个 cards 页，每页 ktoken/qnenc 独立；
// 任务点必须携带所属页的 defaults，后续提交/作答才不会被前页或后页 token 串用。
func decorateCxCardJobs(jobs []cxJob, ji cxJobInfo, num, pointID string) []cxJob {
	for j := range jobs {
		if jobs[j].CardNum == "" {
			jobs[j].CardNum = num
		}
		if jobs[j].KnowledgeID == "" {
			jobs[j].KnowledgeID = pointID
		}
		jobs[j].CardInfo = ji
	}
	return jobs
}

// confirmEnd 到结尾后确认完成（对齐 XueXiTong-Plus/_confirm_end）：
// 3/6/12s 各只读查一次卡片，再补报一次结尾，等 5s 再查一次。
// 绝不连续多次上报 isdrag=4 —— 那是触发验证码的主因。
func (s *Chaoxing) confirmEnd(job cxJob, course courseInfo, dtoken string, duration int64,
	mediaType string, h map[string]string) bool {
	for _, wait := range []int{3, 6, 12} {
		if s.cancelled() {
			return false
		}
		time.Sleep(time.Duration(wait) * time.Second)
		if s.cardPassed(course, job) {
			return true
		}
	}
	// 最后补报一次结尾（>=21s 后），而非反复上报。
	passed, _ := s.videoProgressLog(job, course, dtoken, duration, duration, mediaType, h, 4)
	if !passed {
		time.Sleep(5 * time.Second)
		return s.cardPassed(course, job)
	}
	return true
}

// cardPassed 只读查任务点卡片是否显示已完成（对齐 XueXiTong-Plus/_card_state）。
// 结尾确认时优先用它，避免重复上报 isdrag=4 触发验证码。
func (s *Chaoxing) cardPassed(course courseInfo, job cxJob) bool {
	if job.CardNum == "" || job.KnowledgeID == "" {
		return false
	}
	r, err := s.http.Get(cardsPageURL(course.ClazzID, course.CourseID, job.KnowledgeID, course.CPI, job.CardNum), nil)
	if err != nil || !r.OK() {
		return false
	}
	mArg := extractMArg(r.Body)
	for _, o := range core.JArr(mArg["attachments"]) {
		m := core.JObj(o)
		if core.JStr(m, "jobid") == job.JobID || core.JStr(m, "objectid") == job.ObjectID {
			return core.JBool(m["isPassed"])
		}
	}
	return false
}

// cxClipTime 对齐官方 MoocPlayer：clipTime = (startTime||'0') + '_' + (endTime||duration)。
// 分段/考点剪辑视频配置了 startTime/endTime 时不能再写死 0_duration，否则 enc 签名不一致（协议总档 §3.2）。
func cxClipTime(job cxJob, durationSec int64) string {
	start := job.StartTime
	if start == "" {
		start = "0"
	}
	end := job.EndTime
	if end == "" {
		end = strconv.FormatInt(durationSec, 10)
	}
	return start + "_" + end
}

// cxEnc 学习通视频签名（get_enc）。最后一签是 clipTime（默认 0_duration），随 startTime/endTime 变化。
func cxEnc(clazzID, userid, jobID, objectID string, playingSec, durationSec int64, clipTime string) string {
	if clipTime == "" {
		clipTime = "0_" + strconv.FormatInt(durationSec, 10)
	}
	raw := fmt.Sprintf("[%s][%s][%s][%s][%d][d_yHJ!$pdA~5][%d][%s]",
		clazzID, userid, jobID, objectID, playingSec*1000, durationSec*1000, clipTime)
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// getUID 对齐 chaoxing get_uid：_uid → UID，都没有则空。
func (s *Chaoxing) getUID() string {
	if v := s.http.Cookie("_uid"); v != "" {
		return v
	}
	return s.http.Cookie("UID")
}

// getFID 对齐 chaoxing get_fid：cookie fid，缺省 1024。
func (s *Chaoxing) getFID() string {
	if v := s.http.Cookie("fid"); v != "" {
		return v
	}
	return "1024"
}

// cxRateLimiter 对齐 XXT/chaoxing RateLimiter：base=max(last_call+interval-now,0)+random(min,max)，保证最小间隔。
type cxRateLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	lastCall time.Time
}

func newCxRateLimiter(intervalMS int) cxRateLimiter {
	return cxRateLimiter{interval: time.Duration(intervalMS) * time.Millisecond}
}

func (r *cxRateLimiter) limit(minMS, maxMS int) {
	r.mu.Lock()
	now := time.Now()
	base := r.lastCall.Add(r.interval).Sub(now)
	if base < 0 {
		base = 0
	}
	d := base
	if maxMS > minMS {
		d += time.Duration(minMS+rand.Intn(maxMS-minMS+1)) * time.Millisecond
	} else if minMS > 0 {
		d += time.Duration(minMS) * time.Millisecond
	}
	r.lastCall = now.Add(d)
	r.mu.Unlock()
	if d > 0 {
		time.Sleep(d)
	}
}

// videoProgressLog 对齐 chaoxing video_progress_log：
// GET https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}
// params: clazzId, playingTime, duration, clipTime=0_{duration}, objectId, otherInfo,
//
//	courseId, jobid, userid, isdrag(首次探测=4/循环=3), view=pc, enc, dtype={Video|Audio}, rt, _t
//
// 附加：videoFaceCaptureEnc/attDuration/attDurationEnc + 本轮复核的风控字段（有值才带）。
func (s *Chaoxing) videoProgressLog(job cxJob, course courseInfo, dtoken string,
	duration, playingTime int64, mediaType string, headers map[string]string, isdrag int) (bool, int) {
	s.videoLimiter.limit(0, 2000)
	// clipTime 对齐官方 MoocPlayer(startTime/endTime)，enc 用同一 clipTime 动态签。
	clipTime := cxClipTime(job, duration)
	enc := cxEnc(course.ClazzID, s.getUID(), job.JobID, job.ObjectID, playingTime, duration, clipTime)
	q := url.Values{}
	q.Set("clazzId", course.ClazzID)
	q.Set("playingTime", strconv.FormatInt(playingTime, 10))
	q.Set("duration", strconv.FormatInt(duration, 10))
	q.Set("clipTime", clipTime)
	q.Set("objectId", job.ObjectID)
	q.Set("otherInfo", job.OtherInfo)
	q.Set("courseId", course.CourseID)
	q.Set("jobid", job.JobID)
	q.Set("userid", s.getUID())
	q.Set("isdrag", strconv.Itoa(isdrag))
	q.Set("view", "pc")
	q.Set("enc", enc)
	q.Set("dtype", mediaType)
	if job.FaceEnc != "" {
		q.Set("videoFaceCaptureEnc", job.FaceEnc)
	}
	if job.AttDur != "" {
		q.Set("attDuration", job.AttDur)
	}
	if job.AttDurEnc != "" {
		q.Set("attDurationEnc", job.AttDurEnc)
	}
	// 风控新增字段：人脸抓拍/静默抓拍/心跳（协议总档 §3.4，有值才带，避免引入无谓参数）。
	for k, v := range map[string]string{
		"randomCaptureTime":         job.RandomCaptureTime,
		"randomFaceCaptureTimeList": job.RandomCaptureTimeList,
		"firstPlayFace":             job.FirstPlayFace,
		"isShowFaceCollection":      job.IsShowFaceCollect,
		"silentFaceCollect":         job.SilentFaceCollect,
		"supportHeartbeat":          job.SupportHeartbeat,
		"enableFastForward":         job.EnableFastForward,
		"enableSwitchWindow":        job.EnableSwitchWindow,
	} {
		if v != "" {
			q.Set(k, v)
		}
	}

	doReq := func(rtVal string) (core.Resp, error) {
		qq := cloneValues(q)
		qq.Set("rt", rtVal)
		qq.Set("_t", strconv.FormatInt(time.Now().UnixMilli(), 10))
		u := "https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/" + course.CPI + "/" + dtoken + "?" + qq.Encode()
		resp, err := s.http.Get(u, headers)
		if err == nil && (resp.Status == 403 || strings.Contains(resp.Body, "验证码") || strings.Contains(resp.Body, "validate")) {
			// 验证码自动通关（对齐 chaoxing perform_request 的 CxCaptcha）
			if s.captcha != nil && s.captcha.Available() {
				for ci := 0; ci < 3; ci++ {
					if s.captcha.TryPass() {
						break
					}
				}
			}
			// 对齐 chaoxing perform_request：检测验证码后带原参数重试一次。
			s.videoLimiter.limit(500, 2000)
			qq.Set("_t", strconv.FormatInt(time.Now().UnixMilli(), 10))
			u = "https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/" + course.CPI + "/" + dtoken + "?" + qq.Encode()
			resp2, err2 := s.http.Get(u, headers)
			if err2 == nil {
				resp = resp2
			} else {
				err = err2
			}
		}
		return resp, err
	}

	var resp core.Resp
	var err error
	// rt 取值顺序：job.RT（页面下发 mArg.rt 优先）→ otherInfo 抠 -rt_X → 缺省轮询 [0.9, 1]。
	// 协议 §8.2④ / §7 差异修正：-rt_d→0.9，其余（-rt_1/-rt_0.5 等）取字面值，不再写死为 "1"。
	rtVal := strings.TrimSpace(job.RT)
	if rtVal == "" {
		if m := reRT.FindStringSubmatch(job.OtherInfo); len(m) >= 2 {
			if m[1] == "d" {
				rtVal = "0.9"
			} else {
				rtVal = m[1]
			}
		}
	}
	if rtVal != "" {
		resp, err = doReq(rtVal)
	} else {
		lastStatus := 0
		for _, tryRT := range []string{"0.9", "1"} {
			resp, err = doReq(tryRT)
			if err != nil {
				continue
			}
			lastStatus = resp.Status
			if resp.Status == 200 {
				passed := core.JBool(core.JObj(core.Parse(resp.Body))["isPassed"])
				if passed {
					return true, 200
				}
				// 200 但未通过：该 rt 不匹配，继续尝试下一个候选（原实现在此提前 return 漏掉 "1"）。
				continue
			}
			if resp.Status != 403 {
				break
			}
		}
		return false, lastStatus
	}
	if err != nil {
		return false, 0
	}
	if resp.Status == 200 {
		return core.JBool(core.JObj(core.Parse(resp.Body))["isPassed"]), 200
	}
	return false, resp.Status
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for k, vals := range v {
		for _, x := range vals {
			out.Add(k, x)
		}
	}
	return out
}

// refreshAfterForbidden 对齐 _recover_after_forbidden：更新 cookie 后重新拉 status 拿新 dtoken。
// 源码：SessionManager.update_cookies() → _refresh_video_status()；失败时 relogin_if_needed() 后再拉一次。
func (s *Chaoxing) refreshAfterForbidden(job cxJob, headers map[string]string, mediaType string) (string, int64, int64, bool) {
	s.reloadCookies() // 对齐 SessionManager.update_cookies()
	fetch := func() (string, int64, int64, bool) {
		u := "https://mooc1.chaoxing.com/ananas/status/" + job.ObjectID + "?k=" + s.getFID() + "&flag=normal&ro=0"
		r, err := s.http.Get(u, headers)
		if err != nil || r.Status != 200 {
			return "", 0, 0, false
		}
		o := core.JObj(core.Parse(r.Body))
		if core.JStr(o, "status") != "success" {
			return "", 0, 0, false
		}
		dur := int64(core.JNum(o, "duration", 0))
		pt := int64(core.JNum(o, "playTime", -1)) // status 返回 playTime 时用它
		return core.JStr(o, "dtoken"), dur, pt, true
	}
	if d, dur, pt, ok := fetch(); ok {
		return d, dur, pt, true
	}
	// 源码 relogin_if_needed：cookie 失效则重登录（Go 端无法自动重登，仅重载后重试一次）。
	s.reloadCookies()
	if d, dur, pt, ok := fetch(); ok {
		return d, dur, pt, true
	}
	// 协议 §1.8 / KB：ananas/status 宽松仍返回数据，但 multimedia/log 稳定 403 = 登录态过期。
	// 强校验字段 vc3/uf/p_auth_token 缺任一，明确提示重新登录，而不是让用户困惑进度不动。
	missing := []string{}
	for _, k := range []string{"vc3", "uf", "p_auth_token"} {
		if s.http.Cookie(k) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		log.Printf("[chaoxing] 学习通登录态已失效（缺少强校验 cookie: %s），请用账号密码重新登录", strings.Join(missing, ","))
	}
	return "", 0, 0, false
}

// studyVideo 对齐 chaoxing study_video：先瞬时探测，再次数递增模拟观看，403 刷新重试，Video 失败回退 Audio。
func (s *Chaoxing) studyVideo(job cxJob, course courseInfo, speed float64, mediaType string) StudyResult {
	h := cxVideoHeaders
	if mediaType == "Audio" {
		h = cxAudioHeaders
	}
	u := "https://mooc1.chaoxing.com/ananas/status/" + job.ObjectID + "?k=" + s.getFID() + "&flag=normal&ro=0"
	st, err := s.http.Get(u, h)
	if err != nil {
		return resError
	}
	so := core.JObj(core.Parse(st.Body))
	if core.JStr(so, "status") != "success" {
		return resError
	}
	dtoken := core.JStr(so, "dtoken")
	duration := int64(core.JNum(so, "duration", 0))
	playTime := job.PlayTime / 1000
	if dtoken == "" || duration <= 0 {
		return resError
	}
	if speed <= 0 {
		speed = 1
	}
	var lastLogTime int64                 // 源码 last_log_time = 0
	waitTime := int64(30 + rand.Intn(61)) // random.uniform(30, 90)
	lastIter := time.Now()
	forbiddenRetry := 0
	const maxForbiddenRetry = 2

	// XXT _study_video 1282-1316：开头按平台记录的 play_time 上报（isdrag=3），不伪造瞬间完成。
	passed, state := s.videoProgressLog(job, course, dtoken, duration, playTime, mediaType, h, 3)
	if passed {
		return resSuccess
	}
	if state != 200 && state != 403 {
		return resError
	}
	// 平台记录已到结尾但未确认：先只读查卡片，不行再报一次 isdrag=4（XXT 1294-1302）。
	if playTime >= duration-5 {
		passed = s.cardPassed(course, job)
		if !passed {
			passed, _ = s.videoProgressLog(job, course, dtoken, duration, duration, mediaType, h, 4)
		}
		if passed {
			return resSuccess
		}
		// 已到结尾仍不确认：反复报"看完了"不会被接受，从头重看并补报 0 进度（XXT 1303-1313）。
		playTime = 0
		passed, _ = s.videoProgressLog(job, course, dtoken, duration, 0, mediaType, h, 3)
		lastIter = time.Now()
		if passed {
			return resSuccess
		}
	}
	lastLogTime = playTime

	for !passed {
		if s.cancelled() {
			return resForbidden // 任务已取消，尽快退出长视频循环
		}
		if playTime-lastLogTime >= waitTime || playTime == duration {
			atEnd := playTime >= duration
			drag := 0 // XXT 1332：播放中 isdrag=0
			if atEnd {
				drag = 4
			}
			passed, state = s.videoProgressLog(job, course, dtoken, duration, playTime, mediaType, h, drag)
			if state == 403 {
				if forbiddenRetry >= maxForbiddenRetry {
					return resForbidden
				}
				forbiddenRetry++
				time.Sleep(time.Duration(2+rand.Intn(3)) * time.Second) // random.uniform(2, 4)
				// 源码 939：_recover_after_forbidden → 刷新元数据，失败即 ERROR。
				nd, ndur, npt, ok := s.refreshAfterForbidden(job, h, mediaType)
				if !ok || nd == "" || ndur <= 0 {
					return resError
				}
				dtoken, duration = nd, ndur
				if npt > 0 {
					playTime = npt
				}
				continue
			}
			if !passed && state != 200 {
				return resError
			}
			if !passed && atEnd {
				// 参考语义：到结尾未确认=待确认（SUCCESS，补漏时再看），不判失败、不连续上报 isdrag=4。
				if s.confirmEnd(job, course, dtoken, duration, mediaType, h) {
					passed = true
					break
				}
				return resSuccess // 任务待确认：整章继续，末尾补漏会再看
			}
			waitTime = int64(30 + rand.Intn(61))
			lastLogTime = playTime
		}
		if passed {
			break
		}
		// 源码 966-968：dt 为浮点，play_time 可累加小数，min(duration, play_time+dt)。
		if s.speedFn != nil {
			if v := s.currentSpeed(); v > 0 {
				speed = v
			}
		}
		now := time.Now()
		dt := now.Sub(lastIter).Seconds() * speed
		lastIter = now
		playTime += int64(dt)
		if playTime > duration {
			playTime = duration
		}
		if s.videoSink != nil && duration > 0 {
			pct := float64(playTime) * 100 / float64(duration)
			if pct > 100 {
				pct = 100
			}
			s.videoSink(job.Name, pct, int(playTime), int(duration))
		}
		time.Sleep(cxThreshold)
	}
	if s.videoSink != nil {
		s.videoSink(job.Name, 100, int(duration), int(duration))
	}
	return resSuccess
}

// processJob 对齐 chaoxing process_job：video→Audio 回退，document/workid/read 分派。
func (s *Chaoxing) processJob(job cxJob, course courseInfo, ji cxJobInfo, pointID string, speed float64) StudyResult {
	if job.CardInfo.ReportTI > 0 {
		archived := ji.Archived
		ji = job.CardInfo
		ji.Archived = archived || ji.Archived
	}
	switch job.Type {
	case "live":
		prop := job.Property
		uid := s.http.Cookie("_uid")
		if uid == "" {
			uid = s.http.Cookie("UID")
		}
		li := LiveInfo{Name: job.Name,
			StreamName: core.JStr(prop, "streamName"), Vdoid: core.JStr(prop, "vdoid"),
			LiveID: core.JStr(prop, "liveId"), JobID: job.JobID,
			KnowledgeID: ji.KnowID}
		ok := NewLiveService(s.http, func(level, msg string) {}).Watch(li, course, uid, nil)
		if ok {
			return resSuccess
		}
		return resError
	case "video":
		r := s.studyVideo(job, course, speed, "Video")
		if r == resError || r == resForbidden {
			// 对齐 chaoxing：当前任务非视频任务，尝试音频解码
			r = s.studyVideo(job, course, speed, "Audio")
		}
		return r
	case "document":
		return s.studyDocument(job, course, ji, pointID)
	case "workid":
		return s.studyWork(job, course, ji)
	case "read":
		return s.studyRead(job, course, ji, pointID)
	default:
		return resError
	}
}

// cxBizRejected 保守判定业务失败回执：只识别明确失败信号，避免误杀未知的成功格式。
// 对齐盘点报告 §3 缺口 1：不能把 HTTP 200 直接当业务成功。
func cxBizRejected(body string) bool {
	if isLoginPage(body) {
		return true
	}
	low := strings.ToLower(body)
	for _, kw := range []string{
		"验证码", "validate", "\"status\":false", "\"success\":false",
		"\"result\":false", "保存失败", "提交失败", "任务点未完成",
	} {
		if strings.Contains(low, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

// cxJobComplete 文档/阅读任务点的通用完成上报（GET，无签名）。
// 协议「文档任务点协议」：端点是 /mooc-ans/job/{document|readv2}，必带
// jobid(顶层) + jtoken(顶层) + knowledgeid + courseid + clazzid 五项且互相绑定；
// checkMicroTopic=true / microTopicId / courseEngineInfo=false 为前端固定附带；
// 判成功只看 JSON 的 status 布尔，不按字节数或 msg 文案（未完成态文案未知）。
func (s *Chaoxing) cxJobComplete(kind string, job cxJob, course courseInfo, ji cxJobInfo, pointID string) StudyResult {
	// 顶层 jobid 为空 = 前端不上报（协议：isJob() 恒 false），跳过属正常，返回成功。
	if strings.TrimSpace(job.JobID) == "" {
		return resSuccess
	}
	// jobid 有但 jtoken 缺 = 数据异常，上报必然 illegal params，明确报错而非静默当完成。
	if strings.TrimSpace(job.JToken) == "" {
		return resError
	}
	know := ji.KnowID // 优先用 defaults.knowledgeid，协议 §8.3 比从 otherInfo 抠更稳
	if know == "" {
		know = pointID
		if kind == "document" {
			if m := reNodeID.FindStringSubmatch(job.OtherInfo); len(m) >= 2 {
				know = m[1]
			}
			if job.KnowIDref != "" {
				know = job.KnowIDref
			}
		} else if job.OtherInfo != "" {
			know = job.OtherInfo
		}
	}
	q := url.Values{}
	q.Set("jobid", job.JobID)
	q.Set("knowledgeid", know)
	q.Set("jtoken", job.JToken)
	q.Set("courseid", course.CourseID)
	q.Set("clazzid", course.ClazzID)
	q.Set("checkMicroTopic", "true")
	q.Set("microTopicId", "")
	q.Set("courseEngineInfo", "false")
	u := "https://mooc1.chaoxing.com/mooc-ans/job/" + kind + "?" + q.Encode()
	// 协议：Referer 可省，但携带同章 studentstudy 更稳妥；document 用 pdf 模块来源。
	referer := "https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId=" + url.QueryEscape(know) +
		"&courseId=" + url.QueryEscape(course.CourseID) + "&clazzid=" + url.QueryEscape(course.ClazzID) +
		"&cpi=" + url.QueryEscape(course.CPI) + "&mooc2=1"
	if kind == "document" {
		referer = "https://mooc1.chaoxing.com/ananas/modules/pdf/index.html?v=2025-0424-1038"
	}
	r, err := s.http.Get(u, map[string]string{"Referer": referer})
	if err != nil || r.Status != 200 || cxBizRejected(r.Body) {
		return resError
	}
	// 只看 status 布尔（已完成/刚完成都为 true；illegal params 为 false）。
	o := core.JObj(core.Parse(r.Body))
	if core.JBool(o["status"]) || core.JStr(o, "status") == "true" {
		return resSuccess
	}
	return resError
}

// studyDocument 对齐 chaoxing study_document：/mooc-ans/job/document。
func (s *Chaoxing) studyDocument(job cxJob, course courseInfo, ji cxJobInfo, pointID string) StudyResult {
	return s.cxJobComplete("document", job, course, ji, pointID)
}

// studyRead 对齐 chaoxing study_read：/mooc-ans/job/readv2（read 类型与 document 同构）。
func (s *Chaoxing) studyRead(job cxJob, course courseInfo, ji cxJobInfo, pointID string) StudyResult {
	return s.cxJobComplete("readv2", job, course, ji, pointID)
}

// studyWork 对齐 chaoxing study_work：章节检测任务（workid）。
// 走完整答题链（api/work 取题 + addStudentWorkNew 提交）；失败即报错，不用空页面假装完成。
func (s *Chaoxing) studyWork(job cxJob, course courseInfo, ji cxJobInfo) StudyResult {
	if job.WorkID == "" && job.JobID == "" {
		return resSuccess // 无 workid 不是检测任务
	}
	if s.submitCxWorkByBank(job, course, ji) {
		return resSuccess
	}
	// 不再用 studentstudyAjax 空页面假装成功：实测它并不让章节检测变完成，
	// 只是掩盖真实失败（提交失败/取题被封）。明确返回错误让上层重试/报告。
	return resError
}

// cxQuestion 章节检测题目（对齐 xuexitongplus/decode.decode_questions_info）。
type cxQuestion struct {
	ID, Code, Title string
	Opts            []string
}

// parseCxQuestions 解析 api/work 答题页：返回表单字段、题目列表、是否无需作答。
// 对齐 xuexitongplus/decode.py:513-612（div.singleQuesId + TiMu[data] + Zy_TItle + ul li + 字体解码）。
func (s *Chaoxing) studyEmptypage(course courseInfo, chapterID, title string) StudyResult {
	q := url.Values{}
	q.Set("courseId", course.CourseID)
	q.Set("clazzid", course.ClazzID)
	q.Set("chapterId", chapterID)
	q.Set("cpi", course.CPI)
	q.Set("verificationcode", "")
	q.Set("mooc2", "1")
	q.Set("microTopicId", "0")
	q.Set("editorPreview", "0")
	u := "https://mooc1.chaoxing.com/mooc-ans/mycourse/studentstudyAjax?" + q.Encode()
	r, err := s.http.Get(u, nil)
	if err != nil || r.Status != 200 {
		return resError
	}
	return resSuccess
}

// processChapter 对齐 chaoxing process_chapter：单章节处理（独立并发池，供单测/旧调用）。
func (s *Chaoxing) processChapter(course courseInfo, p cxPoint, speed float64) StudyResult {
	return s.processChapterWithSem(course, p, speed, make(chan struct{}, s.chapterJobs()))
}

// processChapterWithSem 使用跨章节共享的任务点信号量 sem，保证一个账号的并发上限
// 真正等于 chapterJobs，同时允许多个待刷章节一起填满线程槽位（避免每个章节只剩
// 1~2 个视频时长期只用 1~2 个线程）。
func (s *Chaoxing) processChapterWithSem(course courseInfo, p cxPoint, speed float64, sem chan struct{}) StudyResult {
	if sem == nil {
		sem = make(chan struct{}, s.chapterJobs())
	}
	if s.cancelled() {
		return resForbidden
	}
	s.jobLimiter.limit(0, 200) // random_time=True, random_min=0, random_max=0.2
	jobs, ji := s.getJobs(course.CourseID, course.ClazzID, course.CPI, p.ID)
	if s.cancelled() {
		return resForbidden
	}
	if ji.NotOpen {
		return resForbidden
	}
	// defaults.isFiled==1 || state==1：前端不发上报，后端直接判完成，避免无谓请求。
	if ji.Archived {
		return resSuccess
	}
	if len(jobs) == 0 {
		return resSuccess
	}
	results := make([]StudyResult, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, job cxJob) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = s.processJob(job, course, ji, p.ID, speed)
		}(i, j)
	}
	wg.Wait()
	for _, r := range results {
		if r == resError || r == resForbidden {
			return resError
		}
	}
	return resSuccess
}

type cxChapterResult struct {
	Index    int
	Point    cxPoint
	Result   StudyResult
	Attempts int
}

// runCxChapterPool 用最多 workers 个章节 worker 并发调度待刷章节。
// 每个 worker 负责一个章节的读取/重试/汇总；章节内部任务点共享传入的 job 信号量，
// 因而多个章节可以同时填充同一个账号的 chapterJobs 线程槽位。
func runCxChapterPool(pending []cxPoint, workers, maxTries int, process func(p cxPoint) StudyResult) []cxChapterResult {
	if len(pending) == 0 {
		return nil
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(pending) {
		workers = len(pending)
	}
	if maxTries < 1 {
		maxTries = 1
	}
	jobCh := make(chan int)
	outCh := make(chan cxChapterResult, len(pending))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobCh {
				p := pending[idx]
				res := cxChapterResult{Index: idx, Point: p, Result: resError}
				for res.Attempts < maxTries {
					res.Attempts++
					res.Result = process(p)
					if res.Result == resSuccess || res.Result == resForbidden {
						break
					}
				}
				outCh <- res
			}
		}()
	}
	go func() {
		for i := range pending {
			jobCh <- i
		}
		close(jobCh)
		wg.Wait()
		close(outCh)
	}()
	out := make([]cxChapterResult, 0, len(pending))
	for r := range outCh {
		out = append(out, r)
	}
	return out
}

// cxFlatJob 扁平化后的单个任务点：不再按章节组建独立等待屏障，整个课程统一调度。
type cxFlatJob struct {
	ChapterIdx int
	Chapter    cxPoint
	Job        cxJob
	Info       cxJobInfo
}

type cxFlatJobResult struct {
	Job      cxFlatJob
	Result   StudyResult
	Attempts int
}

const (
	cxPrepJobs = iota
	cxPrepDone
	cxPrepFailed
)

type cxPrepChapter struct {
	Index  int
	Point  cxPoint
	Jobs   []cxJob
	Info   cxJobInfo
	Status int
}

// prepareCxChapters 并发读取各待刷章节的任务点清单，汇总后统一调度。
func (s *Chaoxing) prepareCxChapters(course courseInfo, pending []cxPoint, workers int) []cxPrepChapter {
	out := make([]cxPrepChapter, len(pending))
	if len(pending) == 0 {
		return out
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(pending) {
		workers = len(pending)
	}
	idxCh := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range idxCh {
				p := pending[idx]
				res := cxPrepChapter{Index: idx, Point: p, Status: cxPrepFailed}
				if s.cancelled() {
					out[idx] = res
					continue
				}
				// 任务点清单预取也走账号级共享动态限流器，多课程并行时全账号网络并发受当前 chapterJobs 限制。
				limiter := s.accountJobLimiter()
				var jobs []cxJob
				var ji cxJobInfo
				if limiter.acquire(s.cancelled) {
					jobs, ji = s.getJobs(course.CourseID, course.ClazzID, course.CPI, p.ID)
					limiter.release()
				}
				if s.cancelled() {
					out[idx] = res
					continue
				}
				res.Jobs, res.Info = jobs, ji
				switch {
				case ji.NotOpen:
					res.Status = cxPrepFailed
				case ji.Archived:
					res.Status = cxPrepDone
				case len(jobs) == 0:
					// 章节列表仍标记未完成但 cards 未返回可执行任务点：不能当成已完成虚报 100%。
					res.Status = cxPrepFailed
				default:
					res.Status = cxPrepJobs
				}
				out[idx] = res
			}
		}()
	}
	go func() {
		for i := range pending {
			idxCh <- i
		}
		close(idxCh)
	}()
	wg.Wait()
	return out
}

func cxJobPoolPriority(typ string) int {
	if typ == "workid" {
		return 1 // 章节检测/作业可能走 AI 较慢，放到视频/文档等任务点之后，避免堵住所有线程
	}
	return 0
}

func buildCxFlatJobs(preps []cxPrepChapter) []cxFlatJob {
	jobs := []cxFlatJob{}
	for _, cp := range preps {
		if cp.Status != cxPrepJobs {
			continue
		}
		for _, j := range cp.Jobs {
			jobs = append(jobs, cxFlatJob{ChapterIdx: cp.Index, Chapter: cp.Point, Job: j, Info: cp.Info})
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool {
		return cxJobPoolPriority(jobs[i].Job.Type) < cxJobPoolPriority(jobs[j].Job.Type)
	})
	return jobs
}

// runCxFlatJobPool 全课程共享一个任务点队列；慢任务不会占住章节槽位，
// 每完成一个任务点就立即回调进度。
func runCxFlatJobPool(jobs []cxFlatJob, workers, maxTries int, process func(cxFlatJob) StudyResult, onDone func(cxFlatJobResult)) []cxFlatJobResult {
	if len(jobs) == 0 {
		return nil
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}
	if maxTries < 1 {
		maxTries = 1
	}
	workCh := make(chan int)
	outCh := make(chan cxFlatJobResult, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range workCh {
				fj := jobs[idx]
				res := cxFlatJobResult{Job: fj, Result: resError}
				for res.Attempts < maxTries {
					res.Attempts++
					res.Result = process(fj)
					if res.Result == resSuccess || res.Result == resForbidden {
						break
					}
				}
				outCh <- res
			}
		}()
	}
	go func() {
		for i := range jobs {
			workCh <- i
		}
		close(workCh)
		wg.Wait()
		close(outCh)
	}()
	out := make([]cxFlatJobResult, 0, len(jobs))
	for r := range outCh {
		out = append(out, r)
		if onDone != nil {
			onDone(r)
		}
	}
	return out
}

// processCxFlatJob 获取本账号共享任务点信号量后执行单个任务点。
// 同一账号多门课程任务共享 chapterJobs 总量，避免并发叠加导致平台风控。
func (s *Chaoxing) processCxFlatJob(fj cxFlatJob, course courseInfo, speed float64) StudyResult {
	limiter := s.accountJobLimiter()
	if !limiter.acquire(s.cancelled) {
		return resForbidden
	}
	defer limiter.release()
	s.jobLimiter.limit(0, 200)
	if s.speedFn != nil {
		speed = s.currentSpeed()
	}
	return s.processJob(fj.Job, course, fj.Info, fj.Chapter.ID, speed)
}

// Brush 刷课：遍历课程 → 未完成章节 → 任务点，对齐 chaoxing worker_thread 重试队列。
func (s *Chaoxing) Brush(rows []core.CourseRow, cb func(name string, pct float64, detail string)) error {
	s.reloadCookies()
	donePoints, totalPoints := 0, 0
	failures := []error{}
	const maxTries = 3
	speed := s.currentSpeed()
	for _, row := range rows {
		info := s.findInfo(row.Key, row.Extra)
		if info == nil {
			cb(row.Name, 100, "跳过：找不到课程信息")
			continue
		}
		points, err := s.cxPoints(info.CourseID, info.ClazzID, info.CPI)
		if err != nil {
			cb(row.Name, 100, "章节读取失败："+err.Error())
			failures = append(failures, fmt.Errorf("%s 章节读取：%w", row.Name, err))
			continue
		}
		pending := []cxPoint{}
		for _, p := range points {
			if !p.Finished {
				pending = append(pending, p)
			}
		}
		cb(row.Name, 0, fmt.Sprintf("待刷 %d 章节", len(pending)))
		if len(pending) == 0 {
			cb(row.Name, 100, "没有待刷章节")
			continue
		}
		totalPoints += len(pending)
		infoCopy := *info
		// 同一课程所有待刷章节的任务点摊平到一个全局队列：视频/文档/阅读先于可能耗时的
		// 章节检测（workid）执行，慢任务不会占住章节 worker 导致其他章节视频不启动。
		preps := s.prepareCxChapters(infoCopy, pending, s.chapterJobs())
		flatJobs := buildCxFlatJobs(preps)
		totalJobs := len(flatJobs)
		failedChapters := map[int]bool{}
		doneJobs := 0
		if totalJobs > 0 {
			runCxFlatJobPool(flatJobs, s.chapterJobs(), maxTries, func(fj cxFlatJob) StudyResult {
				return s.processCxFlatJob(fj, infoCopy, speed)
			}, func(r cxFlatJobResult) {
				doneJobs++
				ok := r.Result == resSuccess
				if !ok {
					failedChapters[r.Job.ChapterIdx] = true
				}
				detail := r.Job.Chapter.Title
				if nm := strings.TrimSpace(r.Job.Job.Name); nm != "" {
					detail += " · " + nm
				}
				if ok {
					detail += " ✓"
				} else {
					detail += " 未完成"
					if r.Attempts > 1 {
						detail += fmt.Sprintf("（已尝试 %d 次）", r.Attempts)
					}
				}
				cb(row.Name, float64(doneJobs)*100/float64(totalJobs), detail)
			})
		}
		for _, cp := range preps {
			ok := cp.Status == cxPrepDone
			if cp.Status == cxPrepJobs {
				ok = !failedChapters[cp.Index]
			}
			if ok {
				donePoints++
			} else {
				failures = append(failures, fmt.Errorf("%s 章节 %s 未完成", row.Name, cp.Point.ID))
			}
		}
	}
	cb("完成", 100, fmt.Sprintf("学习通刷课结束 %d/%d 章节", donePoints, totalPoints))
	return errors.Join(failures...)
}
