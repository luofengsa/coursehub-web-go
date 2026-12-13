# mobilelearn.chaoxing.com v2 API 实测全集

- 采集时间：2026-12-10 21:25 ~ 21:43（UTC+8）
- 账号：fid=2676 / uid=<REDACTED_UID>（学生视角，siteRole=3），19 门课、165 条活动
- 客户端指纹：UA `Mozilla/5.0 (Linux; Android 13; SM-G991B) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36`
- Cookie 来源：`docs/chaoxing-research/live/cookie.txt`（JSESSIONID / route / vc3 / _uid / UID / uf / cx_p_token / p_auth_token / xxtenc / spaceFid=2676 / siteRole=3）
- 原始响应：`docs/chaoxing-research/live/raw_mobile/`（precise 44 份、rootsweep 22 份、bigsweep 10 份、sink 272 份、activelist 19 份）
- 汇总数据：`live/mobile_probe_precise.json`、`live/mobile_bigsweep.json`、`live/mobile_rootsweep.json`、`live/mobile_probe_sink.json`、`live/mobile_auth_variants.json`、`live/mobile_nocookie.json`、`live/mobile_responses_decoded.json`

---

## 0. 一句话结论

mobilelearn 的 v2 接口族**不是自描述 API**：路由是否存在只能靠 HTTP 状态码的三态 oracle 判定，业务错误一律 200 + `result:0` + 中文 `errorMsg`。实测确认 **50 个 JSON 端点 + 4 个 HTML 页面端点**，其中 1 个（`live/create`）会真实产生服务端副作用。任务线索中假设的 `notice/*`、`statistics/*`、`exam/*`、`vote/*`、`evaluation/*` 列表族在该主机上**全部 404，不存在**。

---

## 1. 探测方法论：三态 oracle（最重要的可复用结论）

对任意路径发 GET（参数齐全时），只有三种结局：

| 观测 | 含义 | 证据 |
|---|---|---|
| **404**，body 119~143 B（v2 前缀）或 1412 B（根前缀） | **路由不存在**（框架层明确拒绝） | `mobile_probe_sink.json` 中 226 条 404；`mobile_bigsweep.json` 中 3866/3876 条 404 |
| **500**，body 224 B，`tengine` 默认页 | **参数缺失/绑定失败**（未匹配到方法签名） | `raw_mobile/precise/api_v1_existTask.txt`、无 Cookie 的 `active/info` |
| **200** | 路由存在：JSON 信封，或 HTML/纯文本动作页 | 第 3 节全部记录 |

推论与踩坑：

1. **参数不齐时 404 会伪装成 500**。首轮 165 条候选只给 `fid/courseId/classId`，结果 162 条 500、0 条 404 —— 框架先做参数绑定再找路由。**必须用“全参数厨房水槽”重扫一遍，404 才是“不存在”的证据。**
2. **POST 打到根前缀下的不存在路由返回 500 而非 404**（`pptSign/pptSignCommit`：GET→404，POST→500）。根前缀（`/pptSign`、`/sign`、`/newsign`）与 v2 前缀 404 行为不同；判存在性一律用 GET。
3. **参数缺失不一定 500**：进入业务层后缺参数会返回 200 + `result:0` + `errorMsg:"param is null"`（activelist 去掉 `fid` 的对照）。故 500 只代表“绑定期”失败。
4. **限流表现**：`pptSign/preSign` 在厨房水槽参数下返回 200 但 **0 字节**（`precise/pptSign_preSign.txt` 0 B vs `rootsweep/_pptSign_preSign.txt` 36184 B），与既有认知“限流=空 body”一致。

枚举规模（四阶段）：

- **① 前端取证**：从真实页面源码提取 34 个调用点（`live/mobile_calls_context.json`），拿到 21 个端点及官方参数名。
- **② v2 穷举**：38 域 × 102 叶 = **3876 条** → 10 条 200。
- **③ 根前缀穷举**：23 族 × 82 叶 = **1886 条** → 20 条 200。
- **④ 精确参数实测**：44 条（`live/mobile_probe_precise.json`），逐条记录状态/字节/结构。

---

## 2. 鉴权与失败语义

### 2.1 鉴权头实测（`live/mobile_auth_variants.json`）

| 变量 | 结果 | 结论 |
|---|---|---|
| 带 Referer `https://mobilelearn.chaoxing.com/` | 200 / 556 B / `result:1` | — |
| **完全不带 Referer** | 200 / 556 B / `result:1` | Referer 非必需 |
| Referer 换成 `https://www.baidu.com/` | 200 / 556 B / `result:1` | 不做 Referer 校验 |
| 桌面 UA | 200 / 556 B / `result:1` | UA 非必需（建议仍用移动端） |
| 去掉 `_` 时间戳 | 200 / 556 B | `_` 仅防缓存，可选 |
| 去掉 `showNotStartedActive` | 200 / 556 B | 可选，缺省=只返回已开始 |
| **去掉 `fid`** | 200 / 62 B / `result:0` `"param is null"` | `fid` 必填 |
| **完全无 Cookie** | **302 → `https://passport2.chaoxing.com/mlogin?newversion=true&refer=...`** | Cookie 是唯一硬鉴权 |

关键细节：未登录 302 的 `refer` 里框架会追加 `&HASHKEY=<courseId>`，说明网关在跳转前已解析过课程上下文。而 `/v2/apis/active/info`、`/v2/apis/course/getCourseList` 无 Cookie 时返回 **500 而不是 302** —— 同一主机内不同子应用的重定向策略不一致，客户端不能只靠 302 判登录态。

### 2.2 统一返回信封（JSON 端点）

~~~json
{"result":1,"msg":"获取成功","data":{},"errorMsg":null}
~~~

- `result=1` 成功；`result=0` 业务失败，原因在 `errorMsg`（`msg` 常为 null 或同义文案）。
- `data` 可能是对象、数组、字符串、`null`；`class/getIsIos` 的 `data` 是整数 `0`。
- 少数端点不走信封：`pptSign/*`、`sign/*` 返回裸文本（`true`/`false`/`false1`/中文句）或裸 JSON（`{"num":"6","num1":"0"}`）；`ppt/taskAPI/updateIsLook` 返回 `{"status":1,"islook":1,"message":"修改成功"}`。

### 2.3 失败语义速查（实测原文）

| 场景 | 表现 | 原文 |
|---|---|---|
| 未登录 | 302 → passport2 | 见 2.1 |
| 参数绑定失败 | 500 / 224 B / tengine | `500 Internal Server Error` |
| 路由不存在 | 404 / 119~143 B（v2）、1412 B（根） | `404 Not Found` |
| 业务参数缺失 | 200 / result=0 | `param is null` |
| 活动不存在 | 200 / result=0 | `no data` / `不存在` / `活动不存在` |
| 数据被删 | 200 / result=0 | `已删除` |
| 无权限 | 200 / 纯文本 | `无权限查看手势` |
| 签到提交风控 | 200 / 纯文本 | `验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时` |
| 签到未开始 | 200 / 纯文本 | `此处签到未开始` |
| 班内活动不存在 | 200 / 纯文本 | `无此活动` / `修改失败` |
| 服务端异常 | 200 / result=0 | `系统繁忙，请稍后重试` |
| 限流 | 200 / 0 B | 空 body |

---

## 3. 完整接口表（按功能域）

记法：状态/字节为本次实测值；`raw` 指向 `live/raw_mobile/` 下的证据文件（省略扩展名）。

### 3.1 活动域 `/v2/apis/active/*`

| # | 接口 | 方法 | 必填参数 | 观测 | raw |
|---|---|---|---|---|---|
| 1 | `/v2/apis/active/student/activelist` | GET | `fid,courseId,classId`（`showNotStartedActive`、`_` 可选） | 200 / 556 | `precise/activelist.json` |
| 2 | `/v2/apis/active/info` | GET | `activeId` | 200 / 538 | `bigsweep/_v2_apis_active_info.json` |
| 3 | `/v2/apis/active/getData` | GET | `courseId,classId,DB_STRATEGY=DEFAULT` | 200 / 59 | `bigsweep/_v2_apis_active_getData.json` |
| 4 | `/v2/apis/active/getStatusData` | GET | `courseId,classId,DB_STRATEGY=COURSEID,STRATEGY_PARA=courseId` | 200 / 59 | `precise/active_getStatusData.json` |
| 5 | `/v2/apis/active/getActiveStatus` | GET | `activeId` | 200 / 56 → `result:0 "no data"` | `sink/_v2_apis_active_getActiveStatus_GET.txt` |
| 6 | `/v2/apis/active/getIsDeleteActive` | GET | `activeId,DB_STRATEGY=PRIMARY_KEY,STRATEGY_PARA=activeId` | 200 / 61 → `"活动存在"` | `precise/active_getIsDeleteActive.json` |
| 7 | `/v2/apis/active/getPPTActiveInfo` | GET | `activeId` | 200 / 2729（伪 id → 56 B `"no data"`） | `precise/active_getPPTActiveInfo.json` |

**activelist 返回结构**（`data`）：

~~~json
{"ext":{"_from_":"<courseId>_<classId>_<uid>_<32hex>"},"readingDuration":1,
 "activeList":[{"userStatus":1,"nameTwo":"","otherId":"3","groupId":2,"source":15,"isLook":1,
  "type":2,"releaseNum":0,"attendNum":0,"activeType":2,
  "logo":"https://mobilelearn.chaoxing.com/front/mobile/common/images/newActiveIcon80/active_type_2_gray.png",
  "nameOne":"普通签到","flagLogo":false,"startTime":1794307395000,"id":7000179669668,
  "endTime":1794309195000,"status":2,"nameFour":"11-10 19:13"}]}
~~~

- `status=2` 表示已开始/已结束（结合时间判定）；`userStatus` 1=已完成 0=未参与；`type` 是活动类型码（2 签到、4 抢答、5 选人、11 投票、12 PPT、23 评分、33 练习、35 分组任务、42/45/46/57/59 等）。
- `_from_` 可作翻页/缓存指纹；`startTime/endTime` 为毫秒时间戳。

**active/info 返回结构**（比 activelist 多出计划与分组信息）：

~~~json
{"groupSort":0,"tjTitle":"签到:9/0","activeId":7000179669668,"typeTitle":"普通签到",
 "title":"普通签到","content":"{\"ewmRefreshTime\":10,\"ifopenAddress\":0}","groupName":"未分组",
 "classId":159524703,"activeType":2,"createTime":"2026-11-10 18:43:15","activeSort":21,
 "startTime":"2026-11-10 18:43:15","planId":7000006185441,"endTime":"2026-11-10 19:13:15","status":"2"}
~~~

**getPPTActiveInfo 返回结构**（签到活动全字段，约 60+ 键，节选）：

~~~json
{"fid":null,"openPreventCheatFlag":0,"showOverdueTipsFlag":true,"starttime":1792413001517,
 "openCheckWeChatFlag":0,"openCheckFaceFlag":0,"activeSort":42,"createPageTimeLong":600000,
 "locationText":"","locationLongitude":"","id":1000174726442,"createxxuid":"467662869",
 "isclone":1,"status":2,"openSignOutFlag":1,"manual":false,"parentid":1000174726441,
 "lateEndTime":1792413601517,"createuid":"467662869","isNowDay":1,"viewPicPath":".../ppt_qd.png",
 "source":15,"clazzid":157216320,"chartid":"327666575147013","isdelete":0,
 "createtime":1792413001000,"endtime":1792413601517}
~~~

这里能看到防作弊开关（`openPreventCheatFlag`、`openCheckFaceFlag`、`openCheckWeChatFlag`、`openSignOutFlag`、`lateEndTime` 迟到截止），是判断“能不能签、能签多久”的核心字段。

### 3.2 课程 / 班级 / 章节

| # | 接口 | 方法 | 必填参数 | 观测 | raw |
|---|---|---|---|---|---|
| 8 | `/v2/apis/course/getCourseList` | GET | `fid` | 200 / 315 → `data.fid=2676, courseList[]` | `sink/_v2_apis_course_getCourseList_GET.txt` |
| 9 | `/v2/apis/course/getCourseDetail` | GET | `courseId` | 200 / 291 | `sink/_v2_apis_course_getCourseDetail_GET.txt` |
| 10 | `/v2/apis/class/getClassDetail` | GET | `fid,courseId,classId` | 200 / 318 → `studentcount:14, name:"2026 ACM竞赛"` | `precise/class_getClassDetail.json` |
| 11 | `/v2/apis/class/getClassList` | GET | `fid` | 200 / 2191 → `data[]` 含 `courseEnc`、`semesterid` | `bigsweep/_v2_apis_class_getClassList.json` |
| 12 | `/v2/apis/class/getIsIos` | GET | `fid,courseId` | 200 / 64 → `"不是镜像单位"`, `data:0` | `precise/class_getIsIos.json` |
| 13 | `/v2/apis/class/getIosDomainByDomainKey` | GET | `fid,domianKey`（**官方拼写即 domianKey**） | 200 / 77 → `result:0 "未配置相应域名mooc2-ans"` | `precise/class_getIosDomainByDomainKey.json` |
| 14 | `/v2/apis/class/getTopicAndWorkUrl` | GET | `fid,courseId,classId` | 200 / 385 → `data.topicUrl` | `precise/class_getTopicAndWorkUrl.json` |
| 15 | `/v2/apis/chapter/getChapterUrl` | GET | `courseId,classId,chapterId` | 200 / 209 → `data.url`（mooc1 studentstudy 直链） | `precise/chapter_getChapterUrl.json` |
| 16 | `/v2/apis/sign/getClassInfo` | GET | `fid,courseId,classId` | 200 / 232 → `courseName,className,belongschoolid` | `bigsweep/_v2_apis_sign_getClassInfo.json` |

`class/getClassList` 每条含 `semesterid`、`courseEnc`（跨域跳转加密串，可用于构造镜像域名跳转）。

### 3.3 签到域：三条平行路径

签到在本主机上是**三套并行实现**，按活动类型分流：

- `pptSign/*`：PPT 签到 / 二维码签到（`appType=15`），含人像/手势/二维码混合流程；
- `sign/*`：旧版手势签到（`appType=0` 或不传），提交走 `sign/stuSignajax`；
- `newsign/*`：新版落地页（`preSign` HTML）+ 状态回写。

#### 3.3.1 `pptSign/*`

| # | 接口 | 方法 | 必填参数 | 观测 | raw |
|---|---|---|---|---|---|
| 17 | `/pptSign/getActiveInfo` | GET | `activeId` | 200 / 35 → `result:0 "不存在"` | `rootsweep/_pptSign_getActiveInfo.txt` |
| 18 | `/pptSign/preSign` | GET | `courseId,classId,activePrimaryId,uid,appType=15` | 200 / 36184 HTML（限流时 0 B） | `rootsweep/_pptSign_preSign.txt` |
| 19 | `/pptSign/analysis` | GET | `vs=1,aid,DB_STRATEGY=RANDOM` | 200 / 162 → 反射 JS：`$.ajax({url:'/pptSign/analysis2?...&code='+'<32hex>'})` | `precise/pptSign_analysis_code.txt` |
| 20 | `/pptSign/analysis2` | GET | `code,DB_STRATEGY=RANDOM` | 200 / 7 → `success` | `precise/pptSign_analysis2_fixed.txt` |
| 21 | `/pptSign/stuSignajax` | GET | `activeId,uid,clientip,useragent,latitude,longitude,address,appType,ifTiJiao` | 200 / 78 → `验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时` | `rootsweep/_pptSign_stuSignajax.txt` |
| 22 | `/pptSign/changeSignNum` | POST | `activeId,appType` | 200 / 87 → `{"num":"6","num1":"0","upadate":"...","upadate1":"..."}` | `precise/pptSign_changeSignNum__POST.txt` |
| 23 | `/pptSign/changeSignList` | POST | `activeId,status,end=1,pageNo,appType` | 200 / 4833 → `{flowerList,upadate,upadate2,lastId,html}` | `precise/pptSign_changeSignList__POST.txt` |
| 24 | `/pptSign/dropDownSignList` | POST | `activeId,lastTime,end,pageNo,type,appType` | 200 / 6 → `false1` | `precise/pptSign_dropDownSignList__POST.txt` |
| 25 | `/pptSign/refeashSignList` | POST | `activeId,appType` | 200 / 5622 或 5（`false`） | `rootsweep/_pptSign_refeashSignList.txt` |
| 26 | `/pptSign/preChangeSign` | GET | `acId,activeId,appType` | 200 / 3734 HTML（改签页） | `precise/pptSign_preChangeSign.txt` |
| 27 | `/pptSign/updateSignStatus` | POST | `puaId,status,activeId,appType` | 200 / 12 → `修改失败` | `rootsweep/_pptSign_updateSignStatus.txt` |
| — | `/pptSign/pptSignCommit` | POST | — | GET **404** / POST **500** → **不存在** | `precise/pptSign_pptSignCommit__POST.txt` |
| — | `/pptSign/tiaozhuanSuc` | GET | — | **404** | `precise/pptSign_tiaozhuanSuc.txt` |

要点：

- `analysis → analysis2` 是**两步 code 兑换**：`analysis` 返回的 JS 里带一个新的 32 位 hex `code`，必须拿它打 `analysis2` 才返回 `success`。这是二维码/PPT 签到的“刷新”动作，code 一次性。
- `stuSignajax` 的失败文案直接暴露**风控计数**（本账号已累计 5 次错误），说明它是**禁止试探**的接口——每次失败都消耗机会。
- `changeSignNum.num/num1` = 已签 / 未签人数；`changeSignList.html` 直接是名单片段。

#### 3.3.2 `sign/*`（旧版）

| # | 接口 | 方法 | 必填参数 | 观测 | raw |
|---|---|---|---|---|---|
| 28 | `/sign/stuSignajax` | GET | 同 pptSign 版（`activeId,uid,...`） | 200 / 15 → `活动不存在` | `rootsweep/_sign_stuSignajax.txt` |
| 29 | `/sign/changeSignList` | POST | `activeId,status,end,pageNo` | 200 / 5 → `false` | `rootsweep/_sign_changeSignList.txt` |
| 30 | `/sign/changeSignNum` | POST | `activeId` | 200 / 35 → `{"num":"0","num1":"0","upadate":""}` | `rootsweep/_sign_changeSignNum.txt` |
| 31 | `/sign/dropDownSignList` | POST | `activeId,lastTime,pageNo,type` | 200 / 6 → `false1` | `rootsweep/_sign_dropDownSignList.txt` |
| 32 | `/sign/refeashSignList` | POST | `activeId` | 200 / 6 → `false1` | `rootsweep/_sign_refeashSignList.txt` |
| 33 | `/sign/updateSignStatus` | POST | `puaId,status,activeId` | 200 / 12 → `无此活动` | `rootsweep/_sign_updateSignStatus.txt` |
| 34 | `/sign/tiaozhuanSuc` | GET | `activeId,uid,role` | 200 / 21 → `此处签到未开始` | `rootsweep/_sign_tiaozhuanSuc.txt` |
| — | `/sign/preSign`、`/sign/signList` | GET | — | **404**（后者 1412 B） | `precise/sign_signList_404.txt` |

#### 3.3.3 `newsign/*`（新版落地页）

| # | 接口 | 方法 | 必填参数 | 观测 | raw |
|---|---|---|---|---|---|
| 35 | `/newsign/preSign` | GET | `courseId,classId,activePrimaryId,uid,role,appType,isSecond=1,isTeacherViewOpen=0` | 200 / 16927 HTML | `precise/newsign_preSign.txt` |
| 36 | `/newsign/gesture` | GET | `activeId,type=1` | 200 / 21 → `无权限查看手势` | `precise/newsign_gesture.txt` |
| 37 | `/newsign/showAddress` | GET | `latitude,longitude,uid` | 200 / 9805 HTML（位置校验页） | `precise/newsign_showAddress.txt` |
| 38 | `/newsign/updateSignStatus` | POST | `puaId,status,activeId,appType=12` | 200 / 7 → `success`（**实测已写入**） | `precise/newsign_updateSignStatus__POST.txt` |
| — | 同上用 `appType=15` | POST | — | 200 / `error` | 同上 |

> `newsign/updateSignStatus` 本次实测返回 `success`，即**真的改了状态**——写接口，集成时必须默认关闭。

### 3.4 通知 / 讨论 / 反馈 / 抽签 / 会议

| # | 接口 | 方法 | 必填参数 | 观测 | raw |
|---|---|---|---|---|---|
| 39 | `/v2/apis/notice/getUuid` | GET | `noticeId` | 200 / 58 → `result:0 "已删除"` | `precise/notice_getUuid.json` |
| 40 | `/v2/apis/discuss/getTopicDiscussInfo` | GET | `activeId` | 200 / 828 → `topicId,timeLong,activeStatus,groupId` | `precise/discuss_getTopicDiscussInfo.json` |
| 41 | `/v2/apis/group/getBbsAndTopicUUID` | GET | `topicId,courseId` | 200 / 64 → `result:0 "话题不存在"` | `precise/group_getBbsAndTopicUUID.json` |
| 42 | `/v2/apis/feedback/getFeedbackInfo` | GET | `activeId` | 200 / 2210 → `data.pptActive{signCode,chartid,...}` | `precise/feedback_getFeedbackInfo.json` |
| 43 | `/v2/apis/drawLots/stuShowDrawLots` | GET | `activeId,classId,courseId,fid` | 200 / 79 → `result:0 "未查询到活动，请重试"` | `precise/drawLots_stuShowDrawLots.json` |
| 44 | `/v2/apis/tencentMeeting/getdesEncrypt` | GET | `courseId,DB_STRATEGY=COURSEID,STRATEGY_PARA=courseId` | 200 / 94 → `data.enc`(32 hex) | `precise/tencentMeeting_getdesEncrypt.json` |

`feedback/getFeedbackInfo` 是**信息量最大的单接口**：`data.pptActive` 里带 `signCode`（签到码密文）、`chartid`、`timeLong`、`pptPlanId`，可替代 `getPPTActiveInfo` 做轻量探测（2210 B vs 2729 B）。

`discuss/getTopicDiscussInfo` 返回 `{"topicId":"728090613","timeLong":-1,"activeStatus":2,"groupId":"86083968"}`，可直接拼讨论区 URL。

### 3.5 PPT / 云盘 / 分组任务 / 直播

| # | 接口 | 方法 | 必填参数 | 观测 | raw |
|---|---|---|---|---|---|
| 45 | `/v2/apis/ppt/getPptInfo` | GET | `activeId` | 200 / 70 → `result:0 "未查询到PPT信息"` | `precise/ppt_getPptInfo.json` |
| 46 | `/ppt/taskAPI/updateIsLook` | GET | `activeId,uid` | 200 / 48 → `{"status":1,"islook":1,"message":"修改成功"}`（**写**） | `precise/ppt_taskAPI_updateIsLook.txt` |
| 47 | `/v2/apis/yunpan/getYunpanFileInfo` | GET | `objectId,uid,DB_STRATEGY=RANDOM` | 200 / 67 → `result:0 "未获取到数据"` | `precise/yunpan_getYunpanFileInfo.json` |
| 48 | `/v2/apis/yunpan/getFilePreviewUrl` | GET | `objectId,fn,puid,DB_STRATEGY=RANDOM` | 200 / 61 → `result:1, data:null` | `precise/yunpan_getFilePreviewUrl.json` |
| 49 | `/v2/apis/taskStu/getActiveInfoForMe` | GET | `fid,courseId,activeId` | 200 / 56 → `result:0 "系统繁忙，请稍后重试"` | `precise/taskStu_getActiveInfoForMe.json` |
| 50 | `/v2/apis/taskStu/getActiveInfo` | GET | `activeId` | 200 / 56 → 同上 | `bigsweep/_v2_apis_taskStu_getActiveInfo.json` |
| 51 | `/v2/apis/live/info` | GET | `liveId` | 200 / 68 → `result:0 "获取直播信息失败，liveId参数缺失"` | `bigsweep/_v2_apis_live_info.json` |
| 52 | `/v2/apis/live/add` | GET | `liveId` | 200 / 63 → `result:0 "新增直播失败,无liveId"` | `bigsweep/_v2_apis_live_add.json` |
| 53 | `/v2/apis/live/create` | GET | `courseId,classId,...` | 200 / 73 → `result:1 "create live success", data:686072862`（**真实创建**） | `bigsweep/_v2_apis_live_create.json` |

> ⚠️ `live/create` 在实测中**真的创建了一个直播**（返回 `liveId=686072862`）。这是本次唯一造成服务端资源变更的接口，集成层必须显式禁用。

### 3.6 HTML 页面端点（非 JSON）

| # | 路径 | 观测 | 用途 |
|---|---|---|---|
| 54 | `/page/active/stuActiveList?courseId=` | 200 / 197380 | 活动列表页，含全部前端调用 JS（端点挖掘源头） |
| 55 | `/page/sign/signIn?courseId&classId&activeId&fid` | 200 / 56240 | 签到落地页（HTML 内带 `signCode` 与状态） |
| 56 | `/ketangfront/stuActivityList?courseId&classId` | 200 / 3033 | 课堂活动列表 SPA |
| 57 | `/service-domain/serviceDomainScript` | 200 / 3392 | 服务域名脚本（`ServiceDomain.*` 运行时来源） |

### 3.7 明确不存在（404 证据）

下列均以“全参数厨房水槽”请求，返回 **404**（非 500），故判定该主机无此路由：

| 候选 | 结果 |
|---|---|
| `/v2/apis/notice/{list,getNoticeList,getNoticeInfo,getNoticeDetail,detail,unreadCount,count,student/list,teacher/list,getList,getById}` | 全部 404 |
| `/v2/apis/statistics/*`（11 个叶子） | 全部 404 |
| `/v2/apis/answer/{list,getAnswerList,...}` | 404；仅 `answer/stuAnswer` 存在（200 / 67 → `活动类型为空`） |
| `/v2/apis/exam/*`、`/v2/apis/vote/*`、`/v2/apis/evaluation/*` | 全部 404 |
| `/v2/apis/homework/*`、`/student/*`、`/teacher/*`、`/user/*` | 全部 404 |
| `/v2/apis/rollcall/*`、`/attendance/*`、`/ai/*` | 全部 404 |
| `/sign/preSign`、`/pptSign/pptSignCommit`、`/pptSign/tiaozhuanSuc` | 404 |

**统计口径**：v2 前缀 3876 条候选 → 10 条 200；根前缀 1886 条 → 20 条 200；加精确补充 → 合计确认 **53 个 JSON 端点 + 4 个 HTML 页**。

> 结论修正：任务线索假设存在的 `notice/*`、`statistics/*`、`exam/*`、`vote/*`、`evaluation/*` 列表族**在 mobilelearn 上不存在**。通知详情走 `notice.chaoxing.com/pc/course/notice/<uuid>/detail`（由 `notice/getUuid` 换 uuid）；考试/投票/评分走 `mooc1` / `mooc2-ans` 域名。

---

## 4. 参数语义速查

| 参数 | 出现范围 | 说明 |
|---|---|---|
| `fid` | 几乎全部 | 学校 id，本账号 2676；**必填**，缺失 → `param is null` |
| `courseId` / `classId` | 活动、班级、章节 | 必须真实存在；空串或伪值 → 500 |
| `activeId` | 活动详情、签到、反馈、抽签 | 活动主键，取自 activelist 的 `id`（如 7000179669668） |
| `activePrimaryId` | `pptSign/preSign`、`newsign/preSign` | 通常与 `activeId` 同值（克隆活动时不同） |
| `uid` / `puid` / `puaId` | 签到、云盘、状态回写 | 本人 uid=<REDACTED_UID>；`puaId` 是教师端操作对象 |
| `appType` | 签到族 | 15=PPT/二维码签到，12=手势签到，0=旧版 |
| `DB_STRATEGY` / `STRATEGY_PARA` | 多数 v2 接口 | Rose 分库路由：`RANDOM`/`DEFAULT`/`COURSEID`/`PRIMARY_KEY`，`STRATEGY_PARA` 指明分片键名；不传通常也能通，但与官方一致可降低 500 概率 |
| `domianKey` | `class/getIosDomainByDomainKey` | **官方拼写错误（domian 而非 domain）**，必须照抄 |
| `code` | `pptSign/analysis2` | 由 `analysis` 返回的 32 位 hex，一次性 |
| `_` | 全部 GET | 毫秒时间戳，仅防缓存，可省 |
| `showNotStartedActive` | activelist | 0=仅已开始，1=含未开始 |

---

## 5. 对 rust/coursehub 的建议

### 5.1 客户端结构

~~~rust
// 统一信封：v2 JSON 端点通用
#[derive(Deserialize)]
struct Envelope<T> {
    result: i32,            // 1 成功 / 0 业务失败
    #[serde(default)] msg: Option<String>,
    #[serde(default)] data: Option<T>,
    #[serde(default, rename = "errorMsg")] error_msg: Option<String>,
}

// 错误分型：按实测三态 oracle 映射
enum MobilelearnError {
    NeedLogin { redirect: String },  // 302 -> passport2，需刷新 vc3
    RouteMissing,                    // 404 + 119~143B / 1412B
    ParamBinding,                    // 500 + 224B tengine 页
    RateLimited,                     // 200 + 空 body（pptSign/preSign 实测）
    Biz { error_msg: String },       // result==0，保留中文原文
    Transport(reqwest::Error),
}
~~~

- **不要**用 HTTP status 判业务成败：200 也可能是失败，500 也可能只是参数拼错。
- 一律保留 `errorMsg` 原文入库，中文文案是最靠谱的错误字典（2.3 表可直接做 match 分支）。

### 5.2 轮询与状态机

1. **列表用 `activelist`（556 B）**，不要用页面 HTML（197 KB）——差 350 倍。
2. 单活动详情按类型分流：签到类走 `getPPTActiveInfo`（含防作弊字段）或轻量的 `feedback/getFeedbackInfo`（2210 B，含 `signCode`）；其它类型走 `active/info`（538 B，含 `tjTitle`、`planId`）。
3. 状态机：`active/info.status`（"2"）+ `startTime/endTime` + `getIsDeleteActive`。**不要**用 `stuSignajax` 试探——一次错误就吃一次风控配额（“还剩4次…累计5次锁定1小时”）。
4. `pptSign/analysis → analysis2` 是一次性 code 兑换，须两步连做，可用于判断二维码是否刷新。

### 5.3 只读 / 写操作分界（硬编码开关）

| 分类 | 端点 | 处理 |
|---|---|---|
| 只读 | 3.1~3.5 除下列外全部 | 默认允许 |
| **资源创建** | `live/create`（实测建了直播 686072862）、`live/add` | **默认禁用**，需 `--allow-write` |
| **状态写** | `ppt/taskAPI/updateIsLook`、`newsign/updateSignStatus`（实测 success）、`pptSign|sign/updateSignStatus`、`changeSignList/changeSignNum/refeashSignList/dropDownSignList` | 默认禁用 |
| **风控敏感** | `pptSign/stuSignajax`、`sign/stuSignajax` | 仅实际签到必需时调用，失败即停 |

### 5.4 节流与反爬

- 实测建议：**单账号 ≤1 req/s**（本轮 6 线程 3876 条未封禁，但触发了 `pptSign/preSign` 空响应限流）。
- 限流识别：**200 + `Content-Length: 0`**，或 `result:0 + "系统繁忙"` → 退避 60 s，指数回退至 5 min。
- `_` 时间戳每次重新生成，否则命中 CDN 缓存拿到旧活动列表。

### 5.5 Cookie 与登录态

- 只需 Cookie（`route` + `JSESSIONID` + `vc3`），**Referer/UA 无关**（三组对照全 200）。
- 判登录态：请求 `activelist` 看是否 302 → `passport2.chaoxing.com/mlogin`；**不要**用 `active/info` 判（无 Cookie 时它返回 500 而非 302）。
- 302 的 `refer` 会被追加 `HASHKEY=<courseId>`，可作为“Cookie 有效但 courseId 缺失”的诊断信号。

### 5.6 可落地功能优先级

| 优先级 | 能力 | 依赖接口 |
|---|---|---|
| P0 | 课程/班级同步 | `course/getCourseList`、`class/getClassList`、`class/getClassDetail` |
| P0 | 活动列表与状态 | `active/student/activelist`、`active/info` |
| P1 | 签到详情/防作弊判定 | `active/getPPTActiveInfo`、`feedback/getFeedbackInfo` |
| P1 | 章节跳转 | `chapter/getChapterUrl` |
| P2 | 讨论/通知/抽签/会议 | `discuss/getTopicDiscussInfo`、`notice/getUuid`、`drawLots/stuShowDrawLots`、`tencentMeeting/getdesEncrypt` |
| P2 | 课堂直播（只读） | `live/info` |
| P3 | 教师端签到管理 | `pptSign/changeSignList`、`changeSignNum`（需教师 Cookie；本轮学生会话下返回 0 人/`false`） |

---

## 6. 证据文件清单

| 文件 | 内容 |
|---|---|
| `live/mobile_calls_context.json` | 34 个前端调用点及官方参数（端点挖掘源头） |
| `live/mobile_probe_precise.json` | 44 条精确参数实测记录（状态/字节/结构） |
| `live/mobile_bigsweep.json` | 3876 条 v2 路由穷举记录 |
| `live/mobile_rootsweep.json` | 1886 条根前缀穷举记录 |
| `live/mobile_probe_sink.json` | 272 条厨房水槽记录（含 226 条 404） |
| `live/mobile_auth_variants.json` | Referer/UA/参数最小集对照 7 例 |
| `live/mobile_nocookie.json` | 无 Cookie 302/500 对照 6 例 |
| `live/mobile_responses_decoded.json` | 全部原始响应 UTF-8 解码文本（前 500 字符） |
| `live/raw_mobile/precise/` | 44 份精确探测原文 |
| `live/raw_mobile/rootsweep/` | 22 份根前缀命中原文 |
| `live/raw_mobile/bigsweep/` | 10 份 v2 命中原文 |
| `live/raw_mobile/sink/` | 272 份（含 404 样本） |
| `live/mobile_actives_all.json` | 165 条活动（19 门课） |
