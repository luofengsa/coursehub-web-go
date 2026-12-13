证据时间 2026-12-10，账号 uid=<REDACTED_UID> fid=2676

# 25 · 移动端 API 面全量测绘（mobilelearn /v2/apis/** + mooc2-ans + App 专用域）

> 本文只记录本次亲手实测的回执。凡引自 18 号报告而未复测的，单独标 [B]。
> 全部请求：移动端 UA、带 cookie.txt 全量 Cookie、间隔 1.5 s、GET/POST 成对、无任何写操作。
> 原始矩阵：live/mobile_surface_matrix.json；脚本：live/_mobile_surface.py、_mobile_surface_min.py、_probe500.py、_mobile_surface_final.py、_surface_jitter.py、_surface_apihosts.py；证据原文：live/raw_mobile/surface/。

---

## 0. 五条结论（先看这个）

1. **/v2/apis/** 是 App 专属面，Web 前端零引用**。51 个 raw/*.js 里 v2/apis 出现 **0 次**；mobilelearn 只出现在 js_webim_0.js、serverhost_js.js 各 2 次（都是静态资源/域名常量）。页面 HTML 里只有 6 个根前缀裸路径（/sign/tiaozhuanSuc、/newsign/preSign、/pptSign/tiaozhuanSuc 等），没有一条 v2。
2. **oracle 有第四态：405 Method Not Allowed**，且 405 的 body 是 Spring 原生异常页（org.springframework.web.HttpRequestMethodNotSupportedException），**这是「handler 确实存在」的铁证**——比 200 更强，因为它证明路由已注册到 Spring 的 RequestMappingHandlerMapping。本次拿到 4 条 405。
3. **404/500 不可靠且会漂移**：21:59 同一路径返回 Spring Boot 的 404 JSON（{"timestamp":...,"status":404,...,"path":"..."}），22:07 起同一路径变成 tengine 的 500（224 B，页脚 tengine），静置 60 s 不复原。**只有 200/405 能证明存在；404/500 只能记「当窗口内未命中」。**
4. **500 是 tengine 兜底页，至少三种成因，字节完全同形（224 B）**：① 路由未注册（/v2/api/）；② 参数缺失（activelist 只给 fid）；③ 参数类型崩溃（activelist?courseId=abc）。**三者不可从响应区分**，必须结合同族已知 handler 的参数契约反推。
5. **题目点名的 15 个族里，7 个族在 v2 上完全不存在 handler**：msg/*(0/5)、job/*(0/5)、exam/*(0/5)、work/*(0/5)、user/*(0/4)、face/*(0/4)、location/*(0/3)。通知只有 notice/getUuid 一个换票接口，正文在 notice.chaoxing.com。

---

## 1. 端点表

### 1.1 方法学：四态 oracle（含本次修正）

| 观测 | 生成者 | 含义 | 可靠性 |
|---|---|---|---|
| **200 + JSON 信封** {"result":1,...} | Spring 业务层 | handler 存在且参数可接受 | **A（存在）** |
| **405 + JSON**，含 HttpRequestMethodNotSupportedException | Spring MVC | handler 存在，方法不对 | **A（存在，最强证据）** |
| **404 + JSON**，含 {"timestamp","status","error","message","path"} | Spring Boot 默认错误控制器 | 请求已到 Spring，但无该 handler | B（当窗口有效） |
| **500 + 224 B**，页脚 tengine | tengine 自身 | 路由未注册 / 参数缺失 / 参数崩溃 三者同形 | **C（不可判定）** |
| **302 → passport2** | 网关 | Cookie 失效 | A |
| **200 + 0 B** | 限流 | 退避 | B |

本次实测到的 404 原文（21:59，msg/list）：

    {"timestamp":1796911215459,"status":404,"error":"Not Found","message":"No message available","path":"/v2/apis/msg/list"}

405 原文（22:03，POST activelist）：

    {"timestamp":1796911633941,"status":405,"error":"Method Not Allowed",
     "exception":"org.springframework.web.HttpRequestMethodNotSupportedException",
     "message":"Request method 'POST' not supported","path":"/v2/apis/active/student/activelist"}

500 原文（22:07，/v2/api/）：

    <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">
    <html><head><title>500 Internal Server Error</title></head>
    <body><center><h1>500 Internal Server Error</h1></center>
    <hr><center>tengine</center></body></html>

**漂移实证**（同一路径、同一 Cookie、同一 UA）：

| 时刻 | msg/list | exam/list | notice/getNoticeList | activelist(三参数) |
|---|---|---|---|---|
| 21:59 | 404 / 120 B | 404 / 121 B | 404 / 132 B | 200 / 556 B |
| 22:07 | **500 / 224 B** | **500 / 224 B** | **500 / 224 B** | 200 / 556 B |
| 22:09（静置 60 s 后 ×2） | **500 / 224 B** | **500 / 224 B** | **500 / 224 B** | 200 / 556 B |

→ 已注册 handler（activelist）全程稳定 200；未注册路径从「透传 Spring 得 404」降级为「tengine 直接 500」。**集成代码不能把 500 当「接口挂了」，也不能把 404 当「永远不存在」。**

### 1.2 /v2/apis/** 全量矩阵（15 族 / 99 条请求）

记法：GET 状态/字节 · POST 状态/字节；存在列：✔=handler 存在（200 或 405），—=未命中，?=不可判定。

#### active（8 叶）

| 路径 | GET | POST | 存在 | 最小可用参数 |
|---|---|---|---|---|
| active/student/activelist | 200 / 556 | **405 / 238** | ✔ | fid,courseId,classId |
| active/getPPTActiveInfo | 200 / 2469 | **405 / 236** | ✔ | activeId |
| active/getData | 200 / 59 | 200 / 59 | ✔ | courseId,classId,DB_STRATEGY=DEFAULT |
| active/getStatusData | 200 / 59 | 200 / 59 | ✔ | courseId,classId,DB_STRATEGY=COURSEID,STRATEGY_PARA=courseId |
| active/getActiveStatus | 200 / 56 | **405 / 235** | ✔ | activeId |
| active/getIsDeleteActive | 200 / 73 | 200 / 73 | ✔ | activeId,DB_STRATEGY=PRIMARY_KEY,STRATEGY_PARA=activeId |
| active/info | **500 / 224** | **500 / 224** | ? | 18 号曾 200/538，本次恒 500（见 §4.1） |
| active/getActiveInfo（别名探测） | 500 / 224 | — | ? | 同上 |

#### notice / msg（7 + 5 叶）

| 路径 | GET | POST | 存在 | 备注 |
|---|---|---|---|---|
| notice/getUuid | 200 / 58 | 200 / 58 | ✔ | noticeId；无效 id → errorMsg:"已删除" |
| notice/getNoticeList | 404 / 132 | 404 / 132 | — | 22:07 起 500/224 |
| notice/getNoticeDetail | 404 / 134 | 404 / 134 | — | |
| notice/getNoticeInfo | 404 / 132 | 404 / 132 | — | |
| notice/list / notice/info / notice/unreadCount | 404 / 123 / 123 / 130 | 同 | — | |
| msg/getMsgList | 404 / 126 | 404 / 126 | — | |
| msg/getMessageList | 404 / 130 | 404 / 130 | — | |
| msg/list / msg/getList / msg/unreadCount | 404 / 120 / 123 / 127 | 同 | — | |

> 结论：mobilelearn 上**没有消息列表面**。Web 侧 im.chaoxing.com/ 返回 400 / 1422 B（环信 SDK 通道），消息在环信域名下，不在 v2。

#### course / chapter（5 + 5 叶）

| 路径 | GET | POST | 存在 | 最小可用参数 |
|---|---|---|---|---|
| course/getCourseList | 200 / 315 | 200 / 315 | ✔ | fid |
| course/getCourseDetail | 200 / 291 | 200 / 291 | ✔ | courseId |
| course/list / course/info / course/getList | 404 / 123 / 123 / 126 | 同 | — | |
| chapter/getChapterUrl | 200 / 209 | 200 / 209 | ✔ | courseId,classId,chapterId |
| chapter/getChapterList | 404 / 134 | 404 / 134 | — | |
| chapter/list / chapter/info / chapter/getChapter | 404 / 124 / 124 / 130 | 同 | — | |

> chapter/getChapterUrl 回 data.url = https://mooc1.chaoxing.com/mycourse/studentstudy?...，是**唯一**能给出章节深链的 v2 接口；章节目录本身还要走 mooc2-ans/mycourse/studentcourse。

#### job / exam / work（5 + 5 + 5 叶，全灭）

| 族 | 路径（全部 404） | GET/POST |
|---|---|---|
| job/* | getJobList, list, info, getInfo, getJob | 404 / 120~126，POST 同 |
| exam/* | getExamList, list, info, getPaper, getExamInfo | 404 / 121~128，POST 同 |
| work/* | getWorkList, list, info, getWork, getHomework | 404 / 121~128，POST 同 |

> 任务点（job）、考试（exam）、作业（work）在 mobilelearn 上**没有任何 v2 入口**；它们只在 mooc-ans / exam-ans 的 HTML 页与内联 JS 里。

#### user / face / location（4 + 4 + 3 叶，全灭）

| 族 | 路径（全部 404） | GET/POST |
|---|---|---|
| user/* | getUserInfo, info, getInfo, getUser | 404 / 121~128 |
| face/* | getFaceInfo, verify, compare, info | 404 / 121~128 |
| location/* | getLocation, address, info | 404 / 125~132 |

> 人脸签到（openCheckFaceFlag）的比对不在这三个路径上；getPPTActiveInfo 只下发开关，实际人像采集走 App 原生 / photo.chaoxing.com。

#### live / sign / answer / pptSign（v2 侧）

| 路径 | GET | POST | 存在 | 最小可用参数 |
|---|---|---|---|---|
| live/info | 200 / 70 | 200 / 70 | ✔ | liveId；不存在 → data:null + "get live info success" |
| live/list / live/getLiveInfo | 404 / 121 / 128 | 同 | — | |
| sign/getClassInfo | 200 / 232 | **405 / 230** | ✔ | fid,courseId,classId |
| answer/stuAnswer | 200 / 67 | 200 / 67 | ✔ | activeId；缺失 → "活动不能为空" |
| pptSign/getActiveInfo（v2 前缀） | 404 / 133 | 404 / 133 | — | 真实实现在根前缀 /pptSign/getActiveInfo |

#### 18 号已证、本次抽样复核的其余 v2 handler

| 路径 | 本次回执 | 存在 | 最小参数 |
|---|---|---|---|
| class/getClassList | 200 / **38** {"errorMsg":"参数缺失","result":0} | ✔ | 仅 fid 不够（18 号 2191 B 时带了更多参数） |
| discuss/getTopicDiscussInfo | 200 / 69 "获取话题id失败" | ✔ | activeId（须为讨论型活动） |
| feedback/getFeedbackInfo | 200 / 2368（pptActive.name="手势签到"） | ✔ | activeId |
| tencentMeeting/getdesEncrypt | 200 / 94，enc=78BE43C80F55B9B1D0497600B25A3F87 | ✔ | courseId,DB_STRATEGY=COURSEID,STRATEGY_PARA=courseId |
| ppt/getPptInfo | 200 / 70 "未查询到PPT信息" | ✔ | activeId |
| taskStu/getActiveInfoForMe | 200 / 56 "系统繁忙，请稍后再试" | ✔ | fid,courseId,activeId |
| yunpan/getYunpanFileInfo、yunpan/getFilePreviewUrl、drawLots/stuShowDrawLots、group/getBbsAndTopicUUID、taskStu/getActiveInfo [B] | 18 号 200 | ✔ | 见 18 号 §3.5 |

### 1.3 根前缀（非 v2，Web/App 共用）

| 路径 | GET | 字节 | 类型 | 说明 |
|---|---|---|---|---|
| /pptSign/getActiveInfo | 200 | 35 | JSON | {"result":0,"errorMsg":"不存在"} |
| /pptSign/preSign | **302** | 0 | 跳转 | 本次 302（18 号 36184 B HTML；缺 appType/courseId 时跳登录或活动页） |
| /pptSign/analysis | 200 | 162 | JS | 反射出 analysis2?...&code=<32hex> |
| /newsign/preSign | 200 | 16928 | HTML | 落地页 |
| /newsign/gesture | 200 | 9312 | HTML | 手势页（无权限时是页面而非文本） |
| /page/active/stuActiveList | 200 | **197384** | HTML | 活动列表 SPA，前端调用点源头 |
| /ketangfront/stuActivityList | 200 | 3033 | HTML | 课堂活动壳 |
| /service-domain/serviceDomainScript | 200 | 3392 | JS | **域名总表**（见 §1.5） |
| /widget/sign/group/pcStuSignGroupController/preSign | 200 | 3213 | HTML | 分组签到 |
| /sign/getClassInfo（根前缀） | 404 | 1412 | tengine 404 | 该路径只存在于 v2 前缀 |

### 1.4 mooc2-ans 面

| 路径 | 方法 | 状态/字节 | 结论 |
|---|---|---|---|
| /mooc2-ans/visit/courselistdata | POST | 200 / **51192** HTML | 课程列表页（19 门课的来源） |
| /mooc2-ans/mycourse/studentcourse | GET | 200 / 21378 HTML（假 enc 也出页） | 章节目录；enc 无效时不报错、返回空壳 |
| /mooc2-ans/mycourse/stu | GET | 200 / **791** HTML | 无 enc → 791 B『无效的参数』页 |
| /mooc2-ans/mycourse/get-textbook-details | GET | 200 / **36** JSON | {"result":0,"msg":"无效的用户"}，需 enc/登录上下文 |
| /mooc2-ans/coursedata/stu-datalist | GET | 200 / **158630** HTML | 学情数据（重页面） |
| /mooc2-ans/visit/getdropclazzlist | GET | 200 / 3338 HTML | 班级切换片段 |
| /mooc2-ans/wrongque/page | GET | 200 / **156597** HTML | 错题本页 |
| /mooc2-ans/visit/version-status | GET | 200 / 40 JSON | {"newVersionStatus":false,"status":true} |
| /mooc2-ans/visit/checksuperclassstatus | GET | 200 / 16 JSON | {"status":false} |
| /mooc2-ans/visit/announcement | GET | 302 / 0 | 需 courseid 上下文 |

模板里出现的 mooc2-ans 业务路径（去静态资源后 14 条）：mycourse/studentcourse(25)、mycourse/stu(2)、mycourse/get-textbook-details(9)、mycourse/sort-course、coursedata/stu-datalist(7)、wrongque/page(7)、visit/courselistdata、visit/checksuperclassstatus(2)、visit/getdropclazzlist、visit/announcement、visit/version-status、visit/archivecourse/teacher|student、coursetopic/getintomicrocoursedata(2)、questionBankTopic/getcommonrelationtopicpop（来自 gwjs_35.js:5947）。

### 1.5 App 专用域 / -api 域

serviceDomainScript 是官方域名总表（3392 B），本次落盘 raw_mobile/surface/serviceDomainScript.txt。关键条目：

| 键 | 域名 | 本次探测 |
|---|---|---|
| mobilelearnDomain | mobilelearn.chaoxing.com | 200 / 0（根空） |
| widgetApiDomain | **study-api.chaoxing.com** | / → 500 / 224（同 tengine 家族）；/v2/apis/... → 500 / 224 |
| moocApiDomain | **mooc1-api.chaoxing.com** | / → 200 / 7578 XHTML；/v2/apis/... → 404 / 770 HTML |
| passportApiDomain | **passport2-api.chaoxing.com** | / → 302 |
| mobilelearnStatDomain | mobilelearn-stat.chaoxing.com | / → 200 / 240，标题 **Paoding Rose null@Spring-3.2.18.RELEASE** |
| statAnsDomain | stat2-ans.chaoxing.com | / → 404 / 779 HTML |
| imDomain | im.chaoxing.com | / → **400 / 1422**（环信通道，非 HTTP 列表） |
| noticeDomain | notice.chaoxing.com | 通知正文域（18 号已证 67 KB 列表 + 47 字段详情） |
| xxtClassDomain | x.chaoxing.com | / → 200 / 15221，标题「智慧课堂」，是**投屏码页**，不是 App API |
| — | api.chaoxing.com | / → **404 / 36** {"error_msg":"404 Route Not Found"}（Kong/Go 风格网关） |

**技术栈证据**：mobilelearn 老接口是 **Paoding Rose + Spring 3.2.18**（mobilelearn-stat 的默认首页标题直接写着），DB_STRATEGY/STRATEGY_PARA 正是 Rose 的分库路由参数；而 /v2/apis 的 404/405 是 **Spring Boot 2.x 默认错误体**（带 timestamp/status/error/path）——两套应用并存，v2 是新写的 Boot 服务，挂在同一 tengine 后面。

### 1.6 JS 交叉验证

| 来源 | /v2/apis 命中 | mobilelearn 命中 | mooc2-ans 命中 |
|---|---|---|---|
| live/raw/*.js（51 个） | **0** | 2 文件各 2 次（js_webim_0.js、serverhost_js.js） | 2 次（gwjs_35.js:5947 业务路径；tp_video_index.js 混淆串） |
| live/raw/*.html | 0 | 6 个裸路径 | 68 个唯一路径（含静态资源） |
| live/mobile_calls_context.json（18 号提取的 34 个调用点） | 0 | 全部是根前缀（/sign/*、/newsign/*、/pptSign/*、/page/*） | — |

结论：**v2 面无法从 Web 前端反推**，只能按路径族穷举 + 405 确证。这也是 18 号 3876 条穷举必要的根本原因。

---

## 2. 参数表

| 参数 | 适用端点 | 实测语义 | 反例回执 |
|---|---|---|---|
| fid | 几乎全部 | 学校 id=2676；**必填** | activelist 只给 fid → 500/224（22:04） |
| courseId + classId | active、class、sign、chapter | **必须成对、非空、纯数字** | courseId=abc → 500/224；空串 → 500（18 号） |
| courseId=999999999（不存在但合法） | activelist | **不报错**，返回空列表 | 200 / 166，ext._from="999999999_159524703_<REDACTED_UID>_46f6..." |
| activeId | active/*、feedback、ppt、answer、taskStu | 活动主键（如 7000179669668 / 7000188645866） | answer/stuAnswer 缺 → 200/67 "活动不能为空" |
| activePrimaryId | pptSign/preSign、newsign/preSign | 通常等于 activeId；克隆活动时不同 | — |
| uid | 签到、云盘、状态回写 | 本人 <REDACTED_UID> | — |
| liveId | live/info | 直播主键 | 不存在 → 200/70，data:null 但仍 result:1 |
| noticeId | notice/getUuid | 通知 id | 无效 → 200/58 "已删除" |
| chapterId | chapter/getChapterUrl | 章节主键 | 缺失 → 500 或 404 |
| DB_STRATEGY | 多数 v2 | Rose 分库：RANDOM/DEFAULT/COURSEID/PRIMARY_KEY | 不传通常也能通，但 active/info 传了也 500 |
| STRATEGY_PARA | 配合 PRIMARY_KEY/COURSEID | 指明分片键名（activeId/courseId） | — |
| appType | 签到族 | 15=PPT/二维码，12=手势，0=旧版 | newsign/updateSignStatus 用 15 → error |
| showNotStartedActive | activelist | 0/1；本次两种都 556 B（该课活动已全结束） | — |
| _ | 全部 GET | 毫秒时间戳，防缓存 | 省掉仍 200（18 号） |
| domianKey | class/getIosDomainByDomainKey | **官方拼写错误**，照抄 | — |

**方法契约**（本次新增，18 号未做）：activelist、getPPTActiveInfo、getActiveStatus、sign/getClassInfo 是 **GET-only**（POST → 405）；getData、getStatusData、getIsDeleteActive、course/*、chapter/getChapterUrl、live/info、answer/stuAnswer、notice/getUuid **GET/POST 均可**。

---

## 3. 实测回执（原文片段）

| # | 请求 | 回执 |
|---|---|---|
| 1 | GET /v2/apis/active/student/activelist?fid=2676&courseId=245917342&classId=159524703 | 200 / 556 B {"result":1,"msg":null,"data":{"ext":{"_from_":"245917342_159524703_<REDACTED_UID>_<REDACTED_ENC>"... |
| 2 | POST 同上 | 405 / 238 B {"timestamp":...,"status":405,"error":"Method Not Allowed","exception":"org.springframework.web.HttpRequestMethodNotSupportedException","message":"Request method 'POST' not supported","path":"/v2/apis/active/student/activelist"} |
| 3 | GET /v2/apis/active/getPPTActiveInfo?activeId=7000188645866 | 200 / 2469 B {"result":1,"msg":"success","data":{"fid":null,"bsid":null,"locationTe... |
| 4 | GET /v2/apis/feedback/getFeedbackInfo?activeId=7000188645866 | 200 / 2368 B {"result":1,"msg":"获取成功","data":{"pptActive":{"id":7000188645866,"name":"手势签到","activeType"... |
| 5 | GET /v2/apis/active/getIsDeleteActive?activeId=7000188645866 | 200 / 73 B {"result":0,"msg":null,"data":null,"errorMsg":"该班级活动已删除"} |
| 6 | GET /v2/apis/active/getActiveStatus?activeId=7000188645866 | 200 / 56 B {"result":0,"msg":null,"data":null,"errorMsg":"no data"} |
| 7 | GET /v2/apis/notice/getUuid?noticeId=1 | 200 / 58 B {"result":0,"msg":null,"data":null,"errorMsg":"已删除"} |
| 8 | GET /v2/apis/live/info?liveId=686072862 | 200 / 70 B {"result":1,"msg":"get live info success","data":null,"errorMsg":null} |
| 9 | GET /v2/apis/class/getClassList?fid=2676 | 200 / **38 B** {"errorMsg":"参数缺失","result":0} |
| 10 | GET /v2/apis/tencentMeeting/getdesEncrypt?courseId=245917342&DB_STRATEGY=COURSEID&STRATEGY_PARA=courseId | 200 / 94 B {"result":1,"msg":"success","data":{"enc":"78BE43C80F55B9B1D0497600B25A3F87"}... |
| 11 | GET /v2/apis/msg/list（21:59） | 404 / 120 B {"timestamp":1796911215459,"status":404,"error":"Not Found","message":"No message available","path":"/v2/apis/msg/list"} |
| 12 | GET /v2/apis/msg/list（22:07 起，含 60 s 静置后） | 500 / 224 B，body 页脚 <hr><center>tengine</center> |
| 13 | GET /v2/api/、/v2/、/api/v2/ | 均 500 / 224 B（与 #12 同形）→ 证明 500 不能判「存在」 |
| 14 | GET /v2/apis/active/student/activelist?fid=2676&courseId=abc&classId=159524703 | 500 / 224 B → 证明 500 也可由参数类型触发 |
| 15 | GET /v2/apis/active/info?activeId=7000179669668（18 号验证过的同值） | 500 / 224 B（18 号历史文件为 200 / 538，raw_mobile/bigsweep/_v2_apis_active_info.json） |
| 16 | POST /mooc2-ans/visit/courselistdata | 200 / 51192 B HTML，含 <!--无课程提示--> 与课程卡片 |
| 17 | GET /mooc2-ans/mycourse/get-textbook-details?courseid=...&clazzid=... | 200 / 36 B {"result":0,"msg":"无效的用户"} |
| 18 | GET https://api.chaoxing.com/ | 404 / 36 B {"error_msg":"404 Route Not Found"} |
| 19 | GET https://mobilelearn-stat.chaoxing.com/ | 200 / 240 B，<title>Paoding Rose null@Spring-3.2.18.RELEASE</title> |
| 20 | GET https://x.chaoxing.com/ | 200 / 15221 B，<title>智慧课堂</title> + 「请输入手机上的投屏码」 |

会话级：全程无 202 / 无 403 / 无 0 字节限流；累计约 180 次请求，Cookie 未失效。

---

## 4. 未闭合边界

### 4.1 active/info 的 500（最需要复核的一条）

- 18 号在 21:2x 用 activeId=7000179669668 拿到 200 / 538，原文仍在 raw_mobile/bigsweep/_v2_apis_active_info.json。
- 本次 22:04–22:10 用**同一 activeId、同一 Cookie**，GET/POST、加/不加 DB_STRATEGY=PRIMARY_KEY、加/不加 uid,fid，**6 次全部 500 / 224**；同期 feedback/getFeedbackInfo 用同 id 稳定 200/2210。
- 因此不是「活动不存在」，而是该路由的 upstream 映射与 feedback 不同（或后端实例下线）。**在复原前，集成层不要依赖 active/info，改用 feedback/getFeedbackInfo（2210 B，含 signCode/chartid）或 getPPTActiveInfo（2469 B，含防作弊开关）。**

### 4.2 404↔500 漂移的触发条件

- 21:59–22:03 未注册路径稳定 404（Spring 透传）；22:05 起稳定 500（tengine）；60 s 静置不复原。
- 未知：是 tengine upstream 健康检查切换、还是按请求量降级、还是后端灰度。**判据建议：任何「不存在」结论必须在 5 分钟窗口内、与一个已知 200 端点交替采样两次。**

### 4.3 msg/* 与 notice/* 的真实归属

- v2 上 msg 5 条全灭、notice 7 条只有 getUuid。消息实际走环信（im.chaoxing.com 400）、通知正文走 notice.chaoxing.com。
- 未知：App 内的「消息」页是否直连环信 REST（需要 org/app/userToken 运行期下发），本次未取。

### 4.4 class/getClassList 的参数契约

- 本次 fid=2676 单参数 → 200/38 "参数缺失"；18 号 2191 B 时带了更多参数（可能 fid + 教师/学生角色 + semesterid）。**最小参数未复原**，需扫 fid+role、fid+semesterid 组合。

### 4.5 mooc2-ans 的 enc 依赖

- mycourse/studentcourse 用假 enc=x 也返回 21378 B 页面（空壳），get-textbook-details 直接 "无效的用户"。两条都需要真实 enc（三级传递的 B 票）才能出数据，本次未带。

### 4.6 api.chaoxing.com 网关未测绘

- 只确认存在（36 B {"error_msg":"404 Route Not Found"}，Go/Kong 风格），未枚举其路由族。若 App 有独立的 /api/** 面，最可能落在这个域。

### 4.7 人脸 / 定位的真实端点

- face/*(4)、location/*(3) 在 v2 全灭。签到页里的 openCheckFaceFlag、ifopenAddress 只是开关；实际采集推测在 App 原生层或 photo.chaoxing.com，未取证。

### 4.8 写操作清单（本次全部未触发）

live/create（18 号实测会真建直播）、live/add、newsign/updateSignStatus、ppt/taskAPI/updateIsLook、pptSign|sign/updateSignStatus、pptSign/stuSignajax（风控计数）、msg/sendMsg（不存在但名字敏感）。集成层的默认禁用名单应包含以上全部。
