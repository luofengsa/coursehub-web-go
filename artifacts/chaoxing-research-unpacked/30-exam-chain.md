证据时间 2026-12-10，账号 uid=<REDACTED_UID> fid=2676

# 30 · 考试全链路协议（exam-ans，只读观察，未交卷）

> 本文全部结论来自 2026-12-10 对 mooc1.chaoxing.com 的真实 HTTP 回执，原始响应落在 `docs/chaoxing-research/live/raw30/`（探针脚本 `_ex30_probe1.py` … `_ex30_probe12.py`）。
> 全程仅 GET 与「明显非法参数」的 POST 观察；请求间隔 1.7s；**未命中** 202/403【9010/9011】风控；未进入任何考试、未提交、未重考、未打卡。

---

## 0. 前置事实与取证方法

| 项 | 值 | 证据 |
|---|---|---|
| 考试域 | `https://mooc1.chaoxing.com/exam-ans` | 页面内联脚本 `_HOST_ = "//mooc1.chaoxing.com"; _CP_ = "/exam-ans";`（`r1_transfer_paper.html:5-9`） |
| 前端基址常量 | `_HOST_CP2_ = _CP_ = "/exam-ans"`（同源相对路径，`_HOST_ + _CP_` 被注释） | `r1_transfer_paper.html:8-9` |
| 响应编码 | **UTF-8**（此前误判为 GBK 是 cp936 控制台假象；页面与 JSON 均 UTF-8） | `_ex30_probe10.py` 对 10 个回执 utf-8 解码全部无错 |
| 方法学对照 | **GET 打到"仅 POST"路由 → 405/781B；打到不存在的路由 → 404/772B**。故 404 可判定"路由不存在"，405 可判定"路由存在但方法不符" | `A GET reVersionSubmitTestNew → 405/781B` vs `B POST 同路径 → 200/57B`（`_ex30_probe6.py`） |
| 账号考试面 | 19 门课共 4 场考试，**全部 answerStatus=4（待批阅）**，即已交卷，**无任何可进入的进行中考试** | `r1_examlist.html` 200/34701B；`r1_transfer_paper.html:96` `id="answerStatus" value="4"` |

---

## 1. 端点表（实测，非推测）

> 表中"实测"列格式：`status / 字节数 / 可见文案或原文片段`。参数为**实测生效**的最小集合。

### 1.1 只读端点（200 有内容）

| # | 端点 | 方法 | 必填参数 | 实测回执 | 语义 |
|---|---|---|---|---|---|
| E1 | `/exam-ans/mooc2/exam/exam-list` | GET | `courseid, clazzid, cpi, ut=s, status, openc` | **200 / 34701B** · 标题含「考试列表」，4 场考试 | 考试列表页（参数必须全小写，驼峰→200/1170B「参数传递不正确！」） |
| E2 | `/exam-ans/mycourse/transfer` | GET | `moocId, clazzid, ut=s, refer=<urlencode(目标页含查询)> ` | **200 / 127842B** · 最终 URL 被补 `cpi=567514089&openc=2cac804d8ea3231daa9ad6775c24a715` | **网关**：校验课程/班级关系后注入 `cpi`+`openc` 并 302 到目标页 |
| E3 | `/exam-ans/exam/test/reVersionPaperMarkContentNew` | GET | `courseId, classId, cpi, p=1, id=<answerId>, ut=s, openc, newMooc=true` | **200 / 127842B** · 「考试详情 应知应会 题量：23 满分：54.0 考试时间：2026-11-14 10:48 至 2026-11-24 20:48 待批阅」 | 试卷详情（含我的答案/正确答案/答案解析） |
| E3' | 同上，**去掉 openc** | GET | 同上（无 openc） | **200 / 869B** · 「温馨提示 您长时间没有操作，或没有此页面访问权限，请尝试重新进入课程[3004]」 | 反证：**openc 是网关凭证** |
| E4 | `/exam-ans/exam/test/answerlist` | GET | `courseId, classId, cpi, id=<answerId>, ut=s, openc, newMooc=true` | **200 / 2675B** · HTML 片段：「…领取时间 …提交时间 …分数…」答题记录表 | 答题记录表（**不是**题目 JSON，见 §4） |
| E4' | 同上，去 openc | GET | 同上 | **200 / 869B** · 同一 [3004] 提示 | 反证：answerlist 也需 openc |
| E5 | `/exam-ans/exam/test/myExamRank` | GET | `classId, courseId, answerId, cpi, mooc2=1` | **200 / 68B** · `{"msg":"此考试不允许查看排名","examRank":0,"status":false}` | 排名接口（业务拒绝，JSON 契约成立） |
| E6 | `/exam-ans/mooc2/exam/checkuinfo` | GET | `courseId, classId, cpi` | **200 / 16B** · `{"status":false}` | 考生信息/前置校验 |
| E7 | `/exam-ans/mooc2/exam/exam-question-count` | GET | `courseId, classId, cpi, createType=0, doNoRepeat=false` | **200 / 40B** · `{"msg":"不支持自测","status":false}` | 随机抽题数量（仅自测卷支持） |
| E8 | `/exam-ans/exam/test/isExpire` | GET | `id=tId, courseId, classId, cpi, endTime, moocTeacherId` | **200 / 46B** · `{"msg":"该考试已被删除！","status":-1}`（参数名不符时） | 考试过期判定（`status`：2=已交卷→lookPaper，1=已交卷→examnotes，0=未达标准，3=未通过，-1=错误） |
| E9 | `/exam-ans/exam/test/examcode/examnotes` | GET | `courseId, classId, examId, cpi` | **200 / 32235B** · 「考试 交卷成功 当前时间 2026-12-10 21:59:28 … 提交时间：2026-11-15 19:50 考试用时：6 分钟 提交方式：学生交卷」 | 交卷回执 / 进入考试页（同页双职责） |
| E10 | `/exam-ans/exam/test/look` | GET | `courseId, classId, examId, examAnswerId, cpi` | **200 / 32235B**（与 E9 字节级同页） | 交卷后只读回执 |
| E11 | `/exam-ans/exam/lookPaper` | GET | `courseId, classId, paperId, p=1, ut=s, cpi, examRelationId, newMooc=true, openc` | **200 / 1158B** · 「提示 非法访问」 | 参考试卷（需作答上下文，已交卷账号被拒） |
| E12 | `/exam-ans/exam/test/reVersionTestStartNew` | GET | `courseId, classId, tId=<paperId>, id=<examRelationId>, p=1, tag=1, enc, cpi, openc, newMooc=true` | **200 / 1164B** · 「提示 无权限访问！」（带/不带 openc 同结果） | 进入考试入口（已交卷→无作答上下文） |
| E13 | `/exam-ans/mooc2/exam/preview` | GET | `courseId, classId, start=1, cpi, examRelationId, examRelationAnswerId, newMooc=true, openc, monitorStatus, monitorOp, remainTimeParam, relationAnswerLastUpdateTime, enc` | **200 / 1164B** · 「提示 无权限访问！」 | **作答页**（不可达 → 保存端点无法从页面取值） |

### 1.2 写端点（只观察错误语义，未产生副作用）

| # | 端点 | 方法 | 参数 | 实测回执 | 语义 |
|---|---|---|---|---|---|
| W1 | `/exam-ans/exam/test/reVersionSubmitTestNew` | **POST** | `classId, courseId, testPaperId, testUserRelationId, cpi, tempSave, pos, version=1`（+ 表单体 `answer<qid>` 等） | **200 / 60B** · `{"msg":"提交失败：无权限访问！","status":"error"}`（courseId 合法） | 交卷/暂存同一端点 |
| W1' | 同上，全 0 非法参数 | POST | `classId=0&courseId=0&testPaperId=0&testUserRelationId=0&cpi=0&tempSave=1&pos=0&version=1` | **200 / 57B** · `{"msg":"提交失败：课程不存在","status":"error"}` | **校验顺序**：courseId 存在性 → 权限，先于任何写入 |
| W1'' | 同上 | **GET** | 同上 | **405 / 781B**（405 页） | 端点仅 POST（也证明 404/405 可区分方法） |
| W2 | `/exam-ans/exam/test/getIdentifyCode` | GET | `callback, id=tId, inpCode, classId, courseId, mooc2=1` | **404 / 772B** | 验证码换 `enc` 的前置接口在 mooc1 主机**不存在**（JS 引用但路由已迁走/下线） |

### 1.3 已排除的路由（404 即"路由不存在"，因方法不符会返回 405）

`GET` 与 `POST` 双方法均实测：

| 路由 | GET | POST |
|---|---|---|
| `/exam-ans/exam/test/saveOrUpdateTestNew` | 404 / 772B | 404 / 772B |
| `/exam-ans/exam/test/saveOrUpdateAnswer` | 404 / 772B | — |
| `/exam-ans/exam/test/saveOrUpdateTest` | 404 / 775B | — |
| `/exam-ans/exam/test/reVersionSaveTestNew` | 404 / 772B | 404 / 772B |
| `/exam-ans/exam/test/saveTestAnswer` | — | 404 / 772B |
| `/exam-ans/exam/test/getRemainTime` | 404 / 772B | — |
| `/exam-ans/exam/test/remainTime` | 404 / 772B | — |
| `/exam-ans/exam/test/heartbeat` | 404 / 772B | — |
| `/exam-ans/exam/test/getQuestionList` | 404 / 774B | — |
| `/exam-ans/exam/test/lookPaper`（错前缀） | 404 / 774B | — |
| `/v2/apis/exam/{getExamList,getExamInfo,getExamDetail,getPaperInfo,list,stuExam}`（mobile） | 404 JSON 128-130B | 404 JSON |

> 结论：**「心跳 / 服务端剩余时间 / 题目 JSON 列表 / saveOrUpdate 系列」在 mooc1 侧没有独立路由**。这三类能力都由页面渲染 + URL 参数承担（见 §3）。

---

## 2. 参数表

### 2.1 全局必填（每个 exam-ans 请求）

| 参数 | 来源 | 实测值 | 说明 |
|---|---|---|---|
| `courseId` | 列表页隐藏域 | 268085255 | 小写版本 `courseid` 仅列表页用 |
| `classId` | 同上 | 157216377 | |
| `cpi` | **transfer 注入** | 567514089 | 裸拼错误值 → [3004]/无权限 |
| `ut` | 固定 | `s` | 学生端 |
| `openc` | **transfer 注入** | `2cac804d8ea3231daa9ad6775c24a715`（32 hex） | 页面级访问凭证；等价于"过网关" |
| `newMooc` | 固定 | `true` | |
| `answerId / examRelationId` | 列表页 | 171093110 / 11208038 | answerId=作答记录，examRelationId=考试（=paperId） |

### 2.2 进入考试

```
GET /exam-ans/exam/test/reVersionTestStartNew
    ?courseId=&classId=&tId=<testPaperId>&id=<testUserRelationId>
    &p=1&tag=1&enc=<getIdentifyCode 返回的 enc>&cpi=&openc=&newMooc=true
```
- `tId` = 试卷/考试 id（11208038），`id` = 考试-学生关系 id（171093110）；**两者不可互换**（实测拿 answerId 当 tId 仍 200/1164B 无权限，无法区分，见 §4）。
- `enc` 由 `GET /exam-ans/exam/test/getIdentifyCode?callback=?&id=<tId>&inpCode=<验证码>&classId&courseId&mooc2=1` 返回的 `data.enc` 提供（该路由实测 404，见 W2）。
- 重考另走 `GET /exam-ans/exam/test/reVersionReTest?courseId&classId&tId&id&p=1&tag=1`（**未实测**，会创建重考记录）。

### 2.3 拉题（试卷页与记录表）

```
GET /exam-ans/exam/test/reVersionPaperMarkContentNew
    ?courseId&classId&cpi&p=1&id=<answerId>&ut=s&openc&newMooc=true[&times=<n>]
GET /exam-ans/exam/test/answerlist
    ?courseId&classId&cpi&id=<answerId>&ut=s&openc&newMooc=true   （dataType: html）
```
- `times`：第 n 次作答的回顾（`showAnswer(times)`），实测 `times=1` → **200 / 127136B**（比默认 127842B 少 706B，为该次作答视图）。
- **题目不是 JSON**：题面、选项、"我的答案/正确答案/答案解析" 全部服务端渲染进 HTML；答案列表 `answerlist` 返回的也是 HTML 片段（200/2675B）。

试卷实体（实测，`r1_transfer_paper.html`）：

| 字段 | 值 |
|---|---|
| 题量 | 23 |
| 满分 | 54.0 |
| 考试时间 | 2026-11-14 10:48 至 2026-11-24 20:48 |
| 状态 | 待批阅（`answerStatus=4`）、`retestTimes=3` |
| 大题结构 | 单选题 6 题×1.0=6.0；判断题 10 题×1.0=10.0；简答类 7 题（4.0+9.0+5.0×5=38.0）→ 合计 54.0 ✔ |
| qid 列表 | 886247218…886247223, 886247227, 886247246, 886247228…886247235, 886247241, 886247242, 886247239, 886247240, 886247243…886247245（共 23） |
| DOM 契约 | 题目块 `<div class="marBom60 questionLi scroll_<qid>" id="question<qid>" data="<qid>">`；答题卡项 `<li id="answerSheet<qid>" data="<qid>">`（23 个） |

### 2.4 保存草稿（作答表单契约）

前端提交函数（`stu-do-exam.js`，线上 200/40929B 与本地副本字节一致）：

```js
// 第 252-467 行为注释块
function submitForm(tempSave, isback, callback) {
  var pos = getEnc();                       // pos = 位置指纹
  $("#tempSave").val(tempSave);             // 1=暂存 / 0=交卷
  setStuAnswerOfSomeQues();                 // 把当前题同步进隐藏域
  var param = getParamStr() + "&pos=" + pos + "&version=1";
  var ajax_url = $("#saveUrl").val() + param;   // ← saveUrl 来自作答页隐藏域
  $.ajax({type:"post", url:ajax_url, data:$("#submitTest").serialize(), ...});
}
function getParamStr(){                      // 第 577-600 行
  return "?classId="+classId+"&courseId="+courseId+"&testPaperId="+testPaperId
       + "&testUserRelationId="+testUserRelationId+"&cpi="+cpi+"&tempSave="+tempSave;
}
```

**保存草稿 = 交卷同一端点，仅 `tempSave` 区分**（依据：同一函数同一 URL 分支，且 `getParamStr` 恒带 `tempSave`；W1 实测该端点存在并接受 `tempSave=1`）。

表单字段命名（来自 `setStuAnswerOfSomeQues()` 与题型分支）：

| 题型 | 字段 | 值形态 |
|---|---|---|
| 单选/判断 | `input[name="answer<qid>"]` | 选项字母串（如 `B`） |
| 多选 | `input[name="answers<qid>"]`（勾选）+ `answer<qid>` | 合并后写入（`answers`→`answer`） |
| 填空（多空） | UEditor 实例 `answerEditor<qid>` + `answerEditor<qid><i>` | 逐空 JSON 化后回写 `answer<qid>` |
| 简答/论述 | UEditor 实例 `answer<qid>` | HTML 串 |
| 连线 | `answer<qid>` = `JSON.stringify(answerPair)` | `[{...}]` |

题型分支（`questionType`）：`4/5/6/7/8/17/18` → UEditor 富文本；`2/9/10` → 填空多空；`11` → 连线；`13` → 其它。

### 2.5 剩余时间与心跳

```js
// stu-do-exam.js 第 196-247 行（进入作答页后的跳转）
url += "&remainTimeParam=" + remainTime
     + "&relationAnswerLastUpdateTime=" + lastUpdateTime
     + "&enc=" + enc;            // 三值由服务端在 callback data 里用 "|" 拼好
```
- **无服务端心跳**：`heartbeat` / `remainTime` / `getRemainTime` 三条路由 GET 全 404（而"仅 POST"路由会返回 405），可判定不存在。
- 倒计时纯前端：`setInterval("singleQuesLimitTimeTimer()",1000)`、`groupPaperLimitTimeTimer()`；剩余秒存 `sessionStorage`，key=`singleQuesLimitTime_<receiveTime>_<testUserRelationId>_<classId>_<questionId>`。
- 时间续传靠 URL：`remainTimeParam` + `relationAnswerLastUpdateTime`（服务端下发的一次性快照），页面间跳转即"续命"。
- 监考日志（另一域）：`POST /keeper/api/receiveExamLogs`，体 `{log:JSON.stringify({courseId,clazzId,personId,examId,eventType,ip,data}), enc:$('#monitorEnc').val()}`，`eventType` 0=进入 / 2=最终提交 / 3=答案暂存。**未实测**。

---

## 3. 实测回执与时序表

### 3.1 「进入考试 → 拉题 → 心跳 → 交卷」时序

| # | 步骤 | 端点 | 方法 | 必填参数 | 实测 |
|---|---|---|---|---|---|
| 1 | 打开考试列表 | `/exam-ans/mooc2/exam/exam-list` | GET | courseid, clazzid, cpi, ut=s, status, openc | 200 / 34701B |
| 2 | 校验考生/课程 | `/exam-ans/mooc2/exam/checkuinfo` | GET | courseId, classId, cpi | 200 / 16B `{"status":false}` |
| 3 | 验证码换 enc | `/exam-ans/exam/test/getIdentifyCode` | GET | callback, id=tId, inpCode, classId, courseId, mooc2=1 | **404 / 772B**（路由不存在） |
| 4 | **进入考试** | `/exam-ans/exam/test/reVersionTestStartNew` | GET | courseId, classId, tId, id, p=1, tag=1, enc, cpi, openc, newMooc | 200 / 1164B「提示 无权限访问！」 |
| 5 | 过网关 | `/exam-ans/mycourse/transfer` | GET | moocId, clazzid, ut=s, refer | 200 / 127842B，注入 cpi+openc |
| 6 | **拉题/试卷** | `/exam-ans/exam/test/reVersionPaperMarkContentNew` | GET | courseId, classId, cpi, p=1, id=answerId, ut=s, openc, newMooc | 200 / 127842B（23 题 / 54.0 分） |
| 7 | 答题记录表 | `/exam-ans/exam/test/answerlist` | GET | 同上 + dataType html | 200 / 2675B（HTML 片段） |
| 8 | 作答页 | `/exam-ans/mooc2/exam/preview` | GET | courseId, classId, start, cpi, examRelationId, examRelationAnswerId, openc, remainTimeParam, relationAnswerLastUpdateTime, enc | 200 / 1164B「提示 无权限访问！」 |
| 9 | 心跳 | —— | —— | —— | **无端点**（heartbeat/remainTime/getRemainTime 全 404） |
| 10 | **保存草稿** | `saveUrl`(=W1 同端点) | POST | classId, courseId, testPaperId, testUserRelationId, cpi, **tempSave=1**, pos, version=1 + `answer<qid>` 表单 | 200 / 60B `{"msg":"提交失败：无权限访问！"}`（无作答上下文） |
| 11 | **交卷** | `/exam-ans/exam/test/reVersionSubmitTestNew` | POST | 同上，**tempSave=0**（或被前端置 0） | 200 / 60B 同上；全 0 参数 → 200/57B「课程不存在」 |
| 12 | 交卷回执 | `/exam-ans/exam/test/examcode/examnotes` | GET | courseId, classId, examId, cpi | 200 / 32235B「交卷成功」 |
| 13 | 只读复查 | `/exam-ans/exam/test/look` | GET | courseId, classId, examId, examAnswerId, cpi | 200 / 32235B（同 E9） |
| 14 | 参考试卷 | `/exam-ans/exam/lookPaper` | GET | courseId, classId, paperId, p, ut, cpi, examRelationId, newMooc, openc | 200 / 1158B「提示 非法访问」 |
| 15 | 排名 | `/exam-ans/exam/test/myExamRank` | GET | classId, courseId, answerId, cpi, mooc2=1 | 200 / 68B「此考试不允许查看排名」 |

前端交卷返回判定（`stu-do-exam.js`）：
- `status=="error"` → 弹 `msg`；
- `status=="submitted" || "forceSubmitted"` → 清超时定时器、`closeMonitor()`、提示「考试已经提交，正在跳转...」→ `jumpExamLook()`；
- `tempSave` 真 → `answerRecordLog(result.monitorparam)`，否则 `finalSubmitExamLog({'submitStyle':0})`；
- `timeOver=="true"` → 用 `result.consumeMinutes` 弹超时确认层。

### 3.2 关键原文片段

```
# 进入考试 / 作答页（同一页）
200 / 1164B  →  「提示 无权限访问！」

# 裸试卷页（缺 openc）
200 / 869B   →  「温馨提示 您长时间没有操作，或没有此页面访问权限，请尝试重新进入课程[3004]」

# 参考试卷
200 / 1158B  →  「提示 非法访问」

# 交卷回执（E9/E10）
200 / 32235B →  「考试 交卷成功 当前时间 2026-12-10 21:59:28 姓名：<REDACTED_NAME> 学号：<REDACTED_STUDENT_ID>
                 领取时间： 2026-11-15 19:43 提交时间： 2026-11-15 19:50
                 考试用时： 6 分钟 提交方式：学生交卷 查看试卷详情」
                 弹层文案：「作答时间耗尽，试卷已提交」「确认交卷？」「进入考试/取消」「继续考试/退出考试」

# 交卷端点（合法 courseId）
200 / 60B    →  {"msg":"提交失败：无权限访问！","status":"error"}
# 交卷端点（全 0）
200 / 57B    →  {"msg":"提交失败：课程不存在","status":"error"}
# GET 同一路由
405 / 781B   →  <title>405</title>

# 排名 / 自测 / 考生校验 / 过期
200 / 68B    →  {"msg":"此考试不允许查看排名","examRank":0,"status":false}
200 / 40B    →  {"msg":"不支持自测","status":false}
200 / 16B    →  {"status":false}
200 / 46B    →  {"msg":"该考试已被删除！","status":-1}
```

### 3.3 重考分支（只读证据，未触发）

回执页内联 JS 与弹层留下重考契约：
- `GET /exam-ans/exam/test/reVersionReTest?courseId=268085255&classId=157216377&tId=11208038&id=171093110`（`r1_look.html:657`）；
- `examnotes` 加 `reset=true` 即"重新领取"（`r1_look.html:635`：`url.replace('?','?reset=true&')`）；
- 弹层文案：「开始重考后，请重新提交考试，否则可能影响最终成绩。本次考试教师已设置取最高成绩为最终成绩，请确认是否重考？」`retestTimes=3`。
- **未实测**：该 GET 会在服务端创建重考作答记录，属写副作用。

---

## 4. 未闭合边界

| # | 边界 | 现状与证据 | 只读推进路径 |
|---|---|---|---|
| U1 | **作答页 `#saveUrl` 原值** | `stu-do-exam.js` 里 `$("#saveUrl").val()` 取值实现整段被注释；作答页 `/mooc2/exam/preview` 与 `reVersionTestStartNew` 实测均 **200/1164B 无权限**，取不到 HTML | 需要一个**进行中**的考试（未领取）才能取到作答页；或按 `submitForm` 同一函数推断 `saveUrl` == W1 端点（本报告采用的推断，未验证） |
| U2 | **真实交卷成功回执**（`status:"submitted"`） | 只能看到前端分支逻辑；端点侧实测均为 60B 权限错误 | 同上，需可作答上下文 |
| U3 | **题目 JSON** | 全库与实测均无题目 JSON 路由：`getQuestionList` 404/774B；试卷与答题记录均为服务端渲染 HTML | 题面解析应走 HTML DOM 契约（§2.3 已给 `#question<qid>` / `#answerSheet<qid>`） |
| U4 | **心跳/服务端剩余时间** | `heartbeat`、`remainTime`、`getRemainTime` 三路由 GET 404（且 POST-only 路由会 405，故确证不存在） | 结论：剩余时间由 `remainTimeParam`+`relationAnswerLastUpdateTime` 一次性下发，前端 setInterval 递减 |
| U5 | **`getIdentifyCode` 宿主** | mooc1 上 404/772B（`exam-ans` 前缀下无此路由）；JS 却以相同前缀调用 | 需验证是否已迁至 `mooc2-ans` / 其它子域，或在 `exam-ans` 的 controller 前缀变化 |
| U6 | **`tId`/`id` 语义互换性** | 已交卷时两种取值都返回同一「无权限」页，无法区分 | 需进行中考试才能做 A/B |
| U7 | **重考链路** `reVersionReTest` | 未实测（会创建重考记录） | 若允许副作用，可用 `retestTimes=3` 的 11208038 实测 |
| U8 | **监考日志** `/keeper/api/receiveExamLogs` | 仅前端代码可见，未实测 | 需作答页上下文，或构造非法 `enc` 观察错误语义 |
| U9 | **题型编码全表** | 仅得 `questionType` 分支集合（2/4/5/6/7/8/9/10/11/13/17/18）；本卷实际题型为单选 6 / 判断 10 / 简答类 7 | 需跨不同试卷样本汇总，单卷无法覆盖 |
| U10 | **`openc` 有效期/绑定域** | 实测同一 `openc` 对 paper/answerlist 均放行，对 `reVersionTestStartNew` 不放行；未见过期回执 | 静置后复用同一 `openc` 观测是否失效（只读） |

---

### 附：本轮产物索引

| 文件 | 内容 |
|---|---|
| `live/raw30/r1_examlist.html` | 考试列表 200/34701B |
| `live/raw30/r1_transfer_paper.html` | 试卷详情 200/127842B（23 题 / 54.0 分） |
| `live/raw30/r3_paper_openc.html` | **仅凭 openc 直取**试卷页 200/127842B（与 transfer 等价） |
| `live/raw30/r5_paper_times1.html` | `times=1` 回顾视图 200/127136B |
| `live/raw30/r1_paper_bare.html` | 无 openc → 200/869B [3004] |
| `live/raw30/r4_answerlist.html` | 答题记录表 200/2675B |
| `live/raw30/r1_look.html` | 交卷回执 200/32235B |
| `live/raw30/r4_myexamrank.json` `r4_checkuinfo.json` `r4_qcount.json` `r1_isexpire.txt` | 4 个 JSON 契约回执 |
| `live/raw30/r1_start_11208038.html` `r3_preview_11208038.html` `r5_start_openc.html` | 入口/作答页 3 次 200/1164B 无权限 |
| `live/raw30/r8_lookpaper2.html` | lookPaper 200/1158B 非法访问 |
| `live/raw30/r5_submit_illegal.json` `r2_*.txt` | 交卷错误语义 + 11 条 404 排除 |
