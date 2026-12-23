// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"coursehub/internal/core"
)

// durationStr 秒数 → 0:01:40（对齐 Java Duration.ofSeconds().toString()）。
func durationStr(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h, m, s := sec/3600, (sec%3600)/60, sec%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// prelearningNote 预学习令牌：[zwsds(base64 token), server_time]。
// 协议字段（对照 Python 原版 zhidao/video.py::_prelearning_note）：
//
//	lessonVideoId = video.id    → Go 的 v.EntryID（单视频课 small.id=0，填 0；填 videoId 会 421 无权限）
//	videoId       = video.video_id → Go 的 v.VideoID
func (s *Zhs) prelearningNote(v VideoInfo, recruitID, courseID string) (string, int, error) {
	data := fmt.Sprintf(`{"ccCourseId":%s,"chapterId":%s,"isApply":1,"lessonId":%s,"lessonVideoId":%s,"recruitId":%s,"videoId":%s}`,
		courseID, numOrZero(v.ChapterID), numOrZero(v.LessonID), numOrZero(v.EntryID), numOrZero(recruitID), numOrZero(v.VideoID))
	o, err := s.zhidaoQuery(zhsSTUDY+"/gateway/t/v1/learning/prelearningNote", data)
	if err != nil {
		return "", 0, err
	}
	dto := core.JObj(core.JObj(core.JObj(o["data"])["studiedLessonDto"]))
	tokenID := core.JStr(dto, "id")
	if tokenID == "" {
		tokenID = "0"
	}
	token := base64.StdEncoding.EncodeToString([]byte(tokenID))
	serverTime, _ := strconv.Atoi(core.JStr(dto, "studyTotalTime"))
	return token, serverTime, nil
}

func numOrZero(s string) string {
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return s
	}
	return "0"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// playVideo 把 played 从 serverTime 推到 videoSec*0.91，每 5 秒一跳，每 30 秒窗口上报。
// 协议对齐（StudyFlow zhs 0.1.5 可靠性补丁 / 桌面《协议文档》§5）：
//   - 保持原版节奏、速度、加密、心跳，不做额外 sleep / 退避 / 随机抖动。
//   - 通过 HTTP 状态码与业务 code 区分错误，不解析错误字符串（429 是 HTTP 层限流）。
//   - lastSubmit 记录服务端确认的最新进度；结束时若 lastSubmit < played，明确报错，
//     不把"推到末尾"谎报成"完成"（对齐补丁 ZHS_SHARED_PROGRESS_UNCONFIRMED）。
func (s *Zhs) playVideo(v VideoInfo, recruitID, courseID, uuid string,
	cb func(string, float64, string), idx, total int) error {
	if v.Done {
		cb(v.VideoID, 100, "已完成跳过")
		return nil
	}
	end := int(float64(v.VideoSec) * 0.91)
	if end < 1 {
		end = 1
	}
	token, serverTime, err := s.prelearningNote(v, recruitID, courseID)
	if err != nil {
		return err
	}
	wp := NewWatchPoint()
	played := serverTime
	if played < 0 {
		played = 0
	}
	lastSubmit := played // 服务端已确认的进度（对齐补丁 last_submit）
	delta := 0
	consecutiveFail := 0
	// 协议原版节奏（zhidao/video.py）：每次 time.sleep(1) 真实秒，进度 += speed 虚拟秒。
	// 默认倍速 4：每真实秒推进 4 秒进度，杜绝秒刷，也避免固定高速请求触发风控。
	for played < end {
		time.Sleep(1 * time.Second)
		// 每个 tick 重新读取设置：运行中在设置页改倍速，下一个 1 秒即生效。
		speed := s.currentSpeed()
		step := int(speed + 0.5)
		if step < 1 {
			step = 1
		}
		played = minInt(end, played+step)
		delta += step
		wp.Add(played)
		// 前端进度显示与服务端上报解耦：每秒 tick 都刷新显示（平滑），
		// 不改变 30 秒的上报窗口（协议要求，改频会触发风控）。
		if s.videoSink != nil {
			s.videoSink(v.VideoID, float64(played)/float64(maxInt(1, end))*100, played, v.VideoSec)
		}
		cb(v.VideoID, float64(idx)*100/float64(maxInt(1, total))+float64(played)/float64(end)*100/float64(maxInt(1, total)),
			fmt.Sprintf("进度 %d/%ds", played, end))
		if delta >= 30 || played >= end {
			raw := []interface{}{recruitID, v.LessonID, v.EntryID, v.VideoID, v.ChapterID, "0",
				delta, played, durationStr(minInt(v.VideoSec, played)), uuid + "zhs"}
			sdsew := NewEvEncode("zzpttjd").Encode(raw)
			data := fmt.Sprintf(`{"ewssw":"%s","sdsew":"%s","zwsds":"%s","courseId":%s}`,
				wp.Get(), sdsew, token, numOrZero(courseID))
			body, err := s.encryptedForm(data, s.videoCipher)
			if err != nil {
				return err
			}
			r, err := s.http.PostForm(zhsSTUDY+"/gateway/t/v1/learning/saveDatabaseIntervalTimeV2", body, zhsHeaders)
			if err != nil {
				s.debug("warn", "上报异常 "+err.Error())
				consecutiveFail++
				continue
			}
			// HTTP 层错误（429 限流 / 5xx）单独判读，不解析响应体字符串、不伪造业务 code。
			if r.Status == 429 || r.Status >= 500 {
				s.debug("warn", fmt.Sprintf("上报被限流或暂不可用 HTTP=%d", r.Status))
				consecutiveFail++
				if consecutiveFail >= 5 {
					return fmt.Errorf("上报连续失败：HTTP %d（限流或服务暂不可用）", r.Status)
				}
				continue
			}
			o := core.JObj(core.Parse(r.Body))
			code := core.JNum(o, "code", -999)
			msgText := core.JStr(o, "message")
			// 服务端风控：明确提示用户去网页/APP 完成滑块验证，不用内部代号。
			if code == -12 {
				if msgText == "" {
					msgText = "需要验证码"
				}
				return fmt.Errorf("触发平台风控（code=-12：%s）——请在智慧树/知到网页端/APP 完成滑块验证后再重试", msgText)
			}
			if code == -10 { // 多窗口（ApiError.code == -10）：刷 token 重试一次
				time.Sleep(3 * time.Second)
				token, serverTime, err = s.prelearningNote(v, recruitID, courseID)
				if err != nil {
					return err
				}
				if serverTime > played {
					played = serverTime
				}
				continue
			}
			if code == -9 {
				if msgText == "" {
					msgText = "学习时长已达上限"
				}
				return fmt.Errorf("学习时长已达上限（code=-9：%s），今日进度已封顶，请明天再刷", msgText)
			}
			if code != 0 {
				s.debug("warn", fmt.Sprintf("上报返回 code=%d（%s），重试", code, msgText))
				consecutiveFail++
				if consecutiveFail >= 5 {
					return fmt.Errorf("上报连续失败 %d 次（最近 code=%d：%s）", consecutiveFail, code, msgText)
				}
				continue
			}
			// code==0：服务端确认本次进度。
			lastSubmit = played
			consecutiveFail = 0
			delta = 0
			wp.Reset()
			wp.Add(played)
		}
	}
	// 协议补丁：末次进度未被服务端确认 = 未确认，明确失败，绝不谎报完成。
	if lastSubmit < played {
		return fmt.Errorf("视频 %s 末次进度未确认（已确认 %d/%ds），不报完成", v.VideoID, lastSubmit, played)
	}
	if s.videoSink != nil {
		s.videoSink(v.VideoID, 100, v.VideoSec, v.VideoSec) // 完成，前端移除该路
	}
	cb(v.VideoID, float64(idx+1)*100/float64(maxInt(1, total)), "完成")
	return nil
}

// Brush 刷课主入口：知到 videolist→prelearningNote→saveDatabaseIntervalTimeV2 + polymas。
func (s *Zhs) Brush(rows []core.CourseRow, cb func(string, float64, string)) error {
	s.reloadCookies()
	uuid := s.parseUUID()
	if len(rows) == 0 {
		cb("无课程", 100, "没有选中课程")
		return nil
	}
	if s.stealth != nil {
		s.stealth.PauseIfNight(s.stealthLog)
	}
	failures := []error{}
	for ri, row := range rows {
		// 防风控：课程之间自适应延迟 + 每 N 门休息。
		if ri > 0 && s.stealth != nil {
			s.stealth.AdaptiveSleep()
			s.stealth.RestAfterUnit(s.stealthLog)
		}
		s.emit("brush", "info", "开始刷课："+row.Name)
		if row.Extra["kind"] == "polymas" {
			if err := s.brushPolymas(row, cb); err != nil {
				s.debug("warn", row.Name+"："+err.Error())
				s.emit("brush", "err", row.Name+" AI智课刷课失败："+err.Error())
				failures = append(failures, fmt.Errorf("%s：%w", row.Name, err))
			} else {
				s.emit("brush", "ok", row.Name+" AI智课刷课完成")
			}
			continue
		}
		// AI 智课（kg-ai-run 协议，区别于 polymas）：知识点树→资源→视频上报。
		// StudyFlow 可靠性规则：未确认完成的资源要报错，不假报完成。
		if row.Extra["kind"] == "ai" {
			if err := s.brushAICourse(row, cb); err != nil {
				s.debug("warn", row.Name+"："+err.Error())
				s.emit("brush", "err", row.Name+" AI智课刷课失败："+err.Error())
				failures = append(failures, fmt.Errorf("%s：%w", row.Name, err))
			} else {
				s.emit("brush", "ok", row.Name+" AI智课刷课完成")
			}
			continue
		}
		rac := row.Extra["rac"]
		recruitID := row.Extra["recruitId"]
		cid := row.Extra["courseId"]
		if rac == "" {
			cb(row.Name, 100, "跳过：缺少 racId")
			s.emit("brush", "warn", row.Name+" 跳过：缺少 racId")
			continue
		}
		// 跨站登录（study 域种 SESSION）——刷课前置，缺了上报会 421 无权限
		// 必须用 GetFollowCookies 手动跟随：普通 Get 由 http.Client 自动跟随重定向时，
		// 中间 302 响应上的 Set-Cookie 不会出现在最终响应里，study 域 SESSION 会丢失，
		// 后续 prelearningNote / saveDatabaseIntervalTimeV2 上报即报 421 无权限。
		loginStudy := func() {
			fromurl := "https://studyh5.zhihuishu.com/videoStudy.html#/studyVideo?recruitAndCourseId=" + rac
			if _, err := s.http.GetFollowCookies(zhsSTUDY+"/login/gologin?fromurl="+esc(fromurl), 12); err != nil {
				s.debug("warn", "gologin 失败："+err.Error())
			} else {
				s.debug("dim", fmt.Sprintf("%s gologin 后 cookies=%d", row.Name, len(s.http.Cookies())))
			}
		}
		loginStudy()
		if recruitID == "" || recruitID == "0" {
			qo, err := s.zhidaoQuery(zhsSTUDY+"/gateway/t/v1/learning/queryCourse",
				fmt.Sprintf(`{"recruitAndCourseId":"%s"}`, rac))
			if err != nil {
				cb(row.Name, 100, "queryCourse 失败："+err.Error())
				s.emit("brush", "err", row.Name+" queryCourse 失败："+err.Error())
				failures = append(failures, fmt.Errorf("%s queryCourse：%w", row.Name, err))
				continue
			}
			qd := core.JObj(qo["data"])
			recruitID = core.JStr(qd, "recruitId")
			cid = core.JStr(core.JObj(qd["courseInfo"]), "courseId")
		}
		vo, err := s.zhidaoQuery(zhsSTUDY+"/gateway/t/v1/learning/videolist",
			fmt.Sprintf(`{"recruitAndCourseId":"%s"}`, rac))
		if err != nil {
			s.debug("warn", row.Name+" videolist："+err.Error())
			s.emit("brush", "err", row.Name+" 读取视频列表失败："+err.Error())
			failures = append(failures, fmt.Errorf("%s videolist：%w", row.Name, err))
			continue
		}
		vd := core.JObj(vo["data"])
		videos := collectVideos(vd["videoChapterDtos"], rac)
		states := s.queryWatchState(videos, recruitID)
		pending := []VideoInfo{}
		for _, v := range videos {
			if st, ok := states[v.VideoID]; ok {
				if !st {
					pending = append(pending, v)
				}
			} else if !v.Done {
				pending = append(pending, v)
			}
		}
		s.debug("info", fmt.Sprintf("%s：%d 个视频，待刷 %d", row.Name, len(videos), len(pending)))
		s.emit("brush", "info", fmt.Sprintf("%s：共 %d 个视频，待刷 %d", row.Name, len(videos), len(pending)))
		cb(row.Name, 0, fmt.Sprintf("待刷 %d 个视频", len(pending)))
		if recruitID == "" {
			recruitID = "0"
		}
		if cid == "" {
			cid = "0"
		}
		stopped := false
		okCount := 0
		gologinRetried := false // 整门课只重做一次 gologin，避免 28 个视频各重试一次空转
		for i, v := range pending {
			err := s.playVideo(v, recruitID, cid, uuid, cb, i+1, len(pending))
			// 421 = study 域 SESSION 未建立/过期。重做 gologin 种回 SESSION 后重试该视频一次。
			if err != nil && strings.Contains(err.Error(), "421") && !gologinRetried {
				s.debug("warn", v.VideoID+" 报 421，重做 gologin 后重试一次")
				loginStudy()
				err = s.playVideo(v, recruitID, cid, uuid, cb, i+1, len(pending))
				gologinRetried = true
			}
			if err != nil {
				msg := err.Error()
				// 账号级/全局性错误：风控验证码、无权限、时长上限、连续失败 —— 立即停止整门课，不空转刷完所有视频。
				// 421 可能来自 prelearningNote 的 zhidaoQuery（"API code=421 ..."）或上报层（"无权限(421)"）。
				if strings.Contains(msg, "触发平台风控") || strings.Contains(msg, "code=-12") ||
					strings.Contains(msg, "学习时长已达上限") || strings.Contains(msg, "无权限(421)") ||
					strings.Contains(msg, "API code=421") || strings.Contains(msg, "该账号无权限") ||
					strings.Contains(msg, "连续失败") || strings.Contains(msg, "从未确认") {
					s.debug("err", row.Name+" 停止刷课："+msg)
					s.emit("brush", "err", row.Name+" 停止刷课（已完成 "+strconv.Itoa(okCount)+"/"+strconv.Itoa(len(pending))+"）："+msg)
					cb(row.Name, 100, "已停止："+msg)
					failures = append(failures, fmt.Errorf("%s：%w", row.Name, err))
					stopped = true
					break
				}
				s.debug("warn", v.VideoID+"："+msg)
				s.emit("brush", "warn", row.Name+" 视频 "+v.VideoID+" 失败："+msg)
				failures = append(failures, fmt.Errorf("%s %s：%w", row.Name, v.VideoID, err))
			} else {
				okCount++
				s.emit("brush", "ok", fmt.Sprintf("%s 视频 %s 完成（%d/%d）", row.Name, v.VideoID, okCount, len(pending)))
			}
		}
		if stopped {
			return errors.Join(failures...)
		}
		cb(row.Name, 100, fmt.Sprintf("课程完成 %d 个", okCount))
		s.emit("brush", "ok", fmt.Sprintf("%s 刷课完成：%d/%d 个视频", row.Name, okCount, len(pending)))
	}
	return errors.Join(failures...)
}
