// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"coursehub/internal/core"
)

// ── 智慧树 AI 智课刷课（kg-ai-run 协议）────────────────────────────
// 协议来源：zhs 0.1.5 ai/course.py + ai/video.py，可靠性规则取自 StudyFlow
// zhs_upstream_patch（studyflow-zhs-reliability-20261115-v1）：
//   - 上报/资源失败必须向上抛错，绝不假报完成（ZHS_AI_*_UNCONFIRMED）
//   - 最后一次上报后不多睡一个间隔

// aiQuery 走 ai_key（或指定 cipher）加密通道：内层 JSON 加密成 secretStr，
// 外层发 {"secretStr": "...", "dateFormate": "<毫秒>"} 的 JSON body，按业务码校验。
func (s *Zhs) aiQuery(endpoint string, data map[string]interface{}, cipher *AesCipher, okCode int) (map[string]interface{}, error) {
	ts := time.Now().UnixMilli()
	payload := make(map[string]interface{}, len(data)+1)
	for k, v := range data {
		payload[k] = v
	}
	payload["dateFormate"] = ts // 加密层用新的毫秒时间戳覆盖
	inner, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	secret, err := cipher.Encrypt(string(inner))
	if err != nil {
		return nil, err
	}
	outer, _ := json.Marshal(map[string]interface{}{"secretStr": secret, "dateFormate": strconv.FormatInt(ts, 10)})
	h := map[string]string{
		"Content-Type": "application/json;charset=UTF-8",
		"Origin":       "https://studyh5.zhihuishu.com",
		"Referer":      "https://studyh5.zhihuishu.com/",
	}
	r, err := s.http.PostJSON(endpoint, string(outer), h)
	if err != nil {
		return nil, err
	}
	o := core.JObj(core.Parse(r.Body))
	code := core.JNum(o, "code", -1)
	status := core.JStr(o, "status")
	if code == -12 || status == "-12" {
		return nil, fmt.Errorf("触发平台风控（code=-12：需要滑块验证）")
	}
	// 兼容 code 字段与 status 字符串两种成功判据（智慧树不同接口返回格式不一致）。
	statusOK := status == strconv.Itoa(okCode) || (okCode == 0 && status == "200") || (okCode == 200 && status == "0")
	if code != okCode && !statusOK {
		return nil, fmt.Errorf("AI 接口 code=%d status=%s %s", code, status, core.JStr(o, "message"))
	}
	return o, nil
}

// aiCourseBasic 知识点树：cakeThemeList[].knowledgeList[]
func (s *Zhs) aiCourseBasic(courseID, classID int64) ([]map[string]interface{}, error) {
	o, err := s.aiQuery(zhsAI+"/run/gateway/t/stu/knowledge-study/course-basic",
		map[string]interface{}{"courseId": courseID, "classId": classID}, s.aiCipher, 200)
	if err != nil {
		return nil, err
	}
	out := []map[string]interface{}{}
	for _, theme := range core.JArr(core.JObj(o["data"])["cakeThemeList"]) {
		for _, k := range core.JArr(core.JObj(theme)["knowledgeList"]) {
			out = append(out, core.JObj(k))
		}
	}
	return out, nil
}

// aiKnowledgeResources 资源列表：data.resourceList[]
func (s *Zhs) aiKnowledgeResources(courseID, classID, knowledgeID int64) ([]map[string]interface{}, error) {
	o, err := s.aiQuery(zhsAI+"/run/gateway/t/stu/resources/list-knowledge-resource",
		map[string]interface{}{"courseId": courseID, "classId": classID, "knowledgeId": knowledgeID}, s.aiCipher, 200)
	if err != nil {
		return nil, err
	}
	out := []map[string]interface{}{}
	for _, r := range core.JArr(core.JObj(o["data"])["resourceList"]) {
		out = append(out, core.JObj(r))
	}
	return out, nil
}

// aiCompleteResource 非视频资源直接完成。
func (s *Zhs) aiCompleteResource(courseID, classID, knowledgeID int64, resUID int64) error {
	_, err := s.aiQuery(zhsAI+"/run/gateway/t/stu/studyRecord/completed",
		map[string]interface{}{
			"courseId": courseID, "classId": classID, "knowledgeId": knowledgeID,
			"resourcesUid": resUID, "watchUId": 1,
		}, s.aiCipher, 200)
	return err
}

// aiVideoTime 视频总长（秒）。
func (s *Zhs) aiVideoTime(courseID, classID, fileID int64) (int64, error) {
	o, err := s.aiQuery(zhsAI+"/run/gateway/t/stu/resources-lab/get-video-time",
		map[string]interface{}{"courseId": courseID, "classId": classID, "videoIdList": []int64{fileID}}, s.aiCipher, 200)
	if err != nil {
		return 0, err
	}
	arr := core.JArr(o["data"])
	if len(arr) == 0 {
		return 0, fmt.Errorf("get-video-time 空响应")
	}
	return int64(core.JNum(core.JObj(arr[0]), "time", 0)), nil
}

// aiReportVideo 视频进度上报；任何错误都返回（StudyFlow：失败即硬失败）。
func (s *Zhs) aiReportVideo(courseID, classID, fileID, knowledgeID int64, watchTime int64) error {
	_, err := s.aiQuery(zhsAI+"/run/gateway/t/stu/studyRecord/report",
		map[string]interface{}{
			"courseId": courseID, "classId": classID, "fileId": fileID,
			"knowledgeId": knowledgeID, "lastWatchTime": watchTime,
			"studyTotalTime": 10, "shareCourseId": "", "nodeType": 0, "watchUId": 1,
		}, s.aiCipher, 200)
	return err
}

// aiWatchVideo 明文 GET initVideo 模拟真实播放（异步，失败可忽略）。
func (s *Zhs) aiWatchVideo(fileID int64) {
	go func() {
		_, _ = s.http.Get(zhsNEWBASE+"/video/initVideo?fileId="+strconv.FormatInt(fileID, 10),
			map[string]string{"Referer": "https://studyh5.zhihuishu.com/"})
	}()
}

// brushAICourse 刷一门 AI 智课的完整流程。
// 返回 error 表示该课有未确认完成的资源（StudyFlow 绝不假报完成）。
func (s *Zhs) brushAICourse(row core.CourseRow, cb func(string, float64, string)) error {
	courseID, _ := strconv.ParseInt(row.Extra["courseId"], 10, 64)
	classID, _ := strconv.ParseInt(row.Extra["classId"], 10, 64)
	if courseID == 0 {
		courseID, _ = strconv.ParseInt(row.Key, 10, 64) // listAi 里 key=courseId
	}
	if classID == 0 {
		classID = courseID // 多数 AI 课 classId 等同 courseId，需实测校正
	}
	knowledges, err := s.aiCourseBasic(courseID, classID)
	if err != nil {
		return err
	}
	// 阈值：配置 ai_threshold（默认90），倍速用 zhs_ai_speed。
	threshold := 90
	if v := core.GlobalConfig(s.root).GetInt("video", "ai_threshold", 90); v > 0 && v <= 100 {
		threshold = v
	}
	speed := s.aiSpeed
	if speed <= 0 {
		speed = 10
	}
	step := speed * 2 // 每次心跳推进 speed*2 秒（zhs 协议）
	gap := time.Duration(float64(2) / speed * float64(time.Second))
	if gap < 50*time.Millisecond {
		gap = 50 * time.Millisecond
	}
	unconfirmed := 0
	doneK := 0
	for ki, k := range knowledges {
		progress := core.JNum(k, "studyProgress", 0)
		if progress >= 101 { // StudyFlow/zhs 跳过阈值
			continue
		}
		kid := int64(core.JNum(k, "knowledgeId", 0))
		if kid == 0 {
			continue
		}
		resources, err := s.aiKnowledgeResources(courseID, classID, kid)
		if err != nil {
			unconfirmed++
			s.emit("brush", "warn", fmt.Sprintf("AI 知识点 %d 资源列表失败：%v", kid, err))
			continue
		}
		resFail := 0
		for _, res := range resources {
			det := core.JObj(res["resourcesDetail"])
			if core.JNum(res, "studyStatus", 0) == 1 { // 已完成
				continue
			}
			syncType := core.JNum(det, "resourcesSyncType", 1)
			if syncType != 1 { // 选学资源跳过
				continue
			}
			rtype := core.JNum(det, "resourcesType", 0)
			dist := core.JNum(det, "resourcesDistributeType", 0)
			uid := int64(core.JNum(det, "resourcesUid", 0))
			fileID := int64(core.JNum(det, "resourcesFileId", 0))
			if (rtype == 1 && dist == 3) || (rtype == 2 && dist == 2) { // 视频/课程视频
				if fileID == 0 {
					resFail++
					continue
				}
				length, err := s.aiVideoTime(courseID, classID, fileID)
				if err != nil || length <= 0 {
					resFail++
					s.emit("brush", "warn", "AI 视频时长读取失败："+fmt.Sprint(fileID))
					continue
				}
				schedule := core.JNum(res, "schedule", 0)
				start := int64(float64(length) * float64(schedule) / 100)
				end := int64(float64(length) * float64(threshold) / 100)
				if end <= start {
					continue // 已达阈值
				}
				s.aiWatchVideo(fileID)
				played := start
				for played < end {
					played += int64(step)
					if played > end {
						played = end
					}
					if err := s.aiReportVideo(courseID, classID, fileID, kid, played); err != nil {
						resFail++ // StudyFlow：上报失败即硬失败
						s.emit("brush", "err", fmt.Sprintf("AI 视频上报失败 %d：%v", fileID, err))
						break
					}
					if played < end { // 末尾不多睡
						time.Sleep(gap)
					}
				}
			} else { // 文本/PPT/其它 → 直接完成
				if err := s.aiCompleteResource(courseID, classID, kid, uid); err != nil {
					resFail++
					s.emit("brush", "warn", "AI 资源完成失败："+fmt.Sprint(uid))
				}
			}
		}
		if resFail > 0 {
			unconfirmed++
			s.emit("brush", "warn", fmt.Sprintf("AI 知识点 %d 有 %d 个资源未确认", kid, resFail))
		} else {
			doneK++
		}
		cb(row.Name, float64(ki+1)*100/float64(maxInt(1, len(knowledges))),
			fmt.Sprintf("知识点 %d/%d 完成", ki+1, len(knowledges)))
	}
	if unconfirmed > 0 {
		return fmt.Errorf("%s：%d 个知识点未确认完成（ZHS_AI_RESOURCE_UNCONFIRMED）", row.Name, unconfirmed)
	}
	cb(row.Name, 100, fmt.Sprintf("AI 智课刷完 %d 个知识点", doneK))
	return nil
}
