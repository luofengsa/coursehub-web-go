// SPDX-FileCopyrightText: 2026 luofengsa and contributors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"time"

	"coursehub/internal/core"
)

// LiveService 学习通直播观看（saveTimePc 每分钟上报，移植自 live_process.py）。
type LiveService struct {
	http *core.Http
	log  func(string, string)
}

type LiveInfo struct {
	Name, StreamName, Vdoid, LiveID, JobID, KnowledgeID string
}

func NewLiveService(h *core.Http, log func(string, string)) *LiveService { return &LiveService{h, log} }

func (l *LiveService) Watch(info LiveInfo, course courseInfo, userID string, stop func() bool) bool {
	if info.StreamName == "" || info.Vdoid == "" || userID == "" {
		return false
	}
	minutes := l.minutes(info, course, userID)
	if l.log != nil {
		l.log("info", fmt.Sprintf("开始直播任务: %s, 总时长: %ds", info.Name, minutes*60))
	}
	failures := 0
	for minute := 0; minute < minutes; minute++ {
		if stop != nil && stop() {
			return false
		}
		if l.finish(info, course, userID) {
			failures = 0
		} else {
			failures++
			if failures >= 3 {
				if l.log != nil {
					l.log("warn", "直播时长连续失败，停止："+info.Name)
				}
				return false
			}
		}
		for s := 0; s < 59; s++ {
			if stop != nil && stop() {
				return false
			}
			time.Sleep(time.Second)
		}
	}
	if l.log != nil {
		l.log("ok", "直播观看完成："+info.Name)
	}
	return true
}

func (l *LiveService) finish(info LiveInfo, course courseInfo, userID string) bool {
	u := "https://zhibo.chaoxing.com/saveTimePc?streamName=" + url.QueryEscape(info.StreamName) +
		"&vdoid=" + url.QueryEscape(info.Vdoid) + "&userId=" + url.QueryEscape(userID) +
		"&isStart=0&t=" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "&courseId=" + url.QueryEscape(course.CourseID)
	r, err := l.http.Get(u, map[string]string{"Referer": "https://mooc1.chaoxing.com/ananas/modules/live/index.html?v=2022-1214-1139"})
	if err != nil || !r.OK() {
		return false
	}
	return liveAccepted(r.Body)
}

func liveAccepted(body string) bool {
	b := trimSpace(body)
	if b == "@success" {
		return true
	}
	o := core.JObj(core.Parse(b))
	if d, ok := o["data"].(map[string]interface{}); ok {
		if av, exists := d["accepted"]; exists && !core.JBool(av) {
			return false // accepted 可能是 bool/string/number，统一按真值判定
		}
	}
	if core.JStr(o, "legacy") == "@success" {
		return true
	}
	v := o["result"]
	return v == 1 || v == "1" || v == true
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\r' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

func (l *LiveService) minutes(info LiveInfo, course courseInfo, userID string) int {
	u := "https://mooc1.chaoxing.com/ananas/live/liveinfo?liveid=" + url.QueryEscape(info.LiveID) +
		"&userid=" + url.QueryEscape(userID) + "&clazzid=" + url.QueryEscape(course.ClazzID) +
		"&knowledgeid=" + url.QueryEscape(info.KnowledgeID) + "&courseid=" + url.QueryEscape(course.CourseID) +
		"&jobid=" + url.QueryEscape(info.JobID) + "&ut=s"
	r, err := l.http.Get(u, nil)
	if err == nil && r.OK() {
		o := core.JObj(core.Parse(r.Body))
		temp := core.JObj(o["temp"])
		data := core.JObj(temp["data"])
		sec := core.JNum(data, "duration", 0)
		if sec > 0 {
			return int(math.Max(1, float64((int(sec)+59)/60)))
		}
	}
	return 30
}
