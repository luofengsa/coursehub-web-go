# 21 · 静态端点采集（work / exam / sign / active）

- 生成时间：2026-12-10T15:08:16.235Z（UTC）
- 会话 cookie：`docs/chaoxing-research/live/cookie.txt`（UID=<REDACTED_UID>, fid=2676）
- 采集方式：Node 26 `fetch`，只读 GET，全程未发 POST；HTML 与 JS 原文落盘于 `docs/chaoxing-research/live/harvest/`。
- 机读结果：`docs/chaoxing-research/live/endpoint_harvest.json`（含 rawFindings 逐条 file:line/上下文）。
- 统计：页面 7 个，JS 64/64 个 200，原始命中 436 条，去重端点 208 个。

## 1. 页面抓取结果

| 页面 | HTTP | bytes | chars | URL |
|---|---|---|---|---|
| work-list | 200 | 1167 | 1149 | https://mooc1.chaoxing.com/mooc2/work/list?courseId=267876145&classId=156718205&cpi=567514089&enc=e46e8aa7159cbcc0d7271e1aea763e48 |
| visit-interaction | 200 | 11942 | 11122 | https://mooc1.chaoxing.com/visit/interaction |
| i-base | 200 | 92161 | 88079 | https://i.chaoxing.com/base |
| studentcourse | 200 | 371499 | 357899 | https://mooc1.chaoxing.com/mycourse/studentcourse?courseId=267876145&clazzid=156718205&enc=e46e8aa7159cbcc0d7271e1aea763e48 |
| work-getAllWork | 200 | 23275 | 22581 | https://mooc1.chaoxing.com/work/getAllWork?classId=156718205&courseId=267876145&isdisplaytable=2&mooc=1&ut=s&enc=e46e8aa7159cbcc0d7271e1aea763e48&cpi=567514089&openc=b4e40c497a8833d55a18e5fb2e3ff5ba |
| exam-test | 200 | 28257 | 26669 | https://mooc1.chaoxing.com/exam-ans/exam/test?classId=156718205&courseId=267876145&ut=s&enc=e46e8aa7159cbcc0d7271e1aea763e48&cpi=567514089&openc=b4e40c497a8833d55a18e5fb2e3ff5ba |
| work-list-openc | 200 | 1167 | 1149 | https://mooc1.chaoxing.com/mooc2/work/list?courseId=267876145&classId=156718205&cpi=567514089&enc=e46e8aa7159cbcc0d7271e1aea763e48&openc=b4e40c497a8833d55a18e5fb2e3ff5ba&mooc=1 |

关键事实：

1. `/mooc2/work/list`（题目给的四参 URL）返回 HTTP 200 但内容是「无权限的操作！」提示页（1149 字符）；补 `openc` + `mooc=1` 重试仍是同一提示页 → 该路由不是作业数据入口，只是壳/拦截页（见 `harvest/pages/work-list.html:1-40`、`work-list-openc.html`）。
2. 真正的作业入口在课程页 HTML 里：`harvest/pages/studentcourse.html:126` 的 `data="/work/getAllWork?...&openc=b4e40c...`；直接 GET 该地址返回 22.5KB 作业列表片段（`harvest/pages/work-getAllWork.html`）。
3. 考试入口同页 `studentcourse.html:127`：`data="/exam-ans/exam/test?...`；GET 返回 26.7KB 考试页（`harvest/pages/exam-test.html`），其引用的 `testPaper.js` 是考试端点最密集的文件。
4. 签到：本批 7 个页面 + 64 个 JS 中，**没有任何 /sign/、/active/ 形式的接口路径**（`sign` 仅出现在 CSS class 与 `signature` 头像 DOM；`active` 全是 `addClass("active")`）。签到端点在课程学习页/移动端，不在题目给定的四页内 → 见第 4 节覆盖缺口与既有文档 08/17/31/36。

## 2. 作业 work 端点

| 端点 | 方法猜测 | 参数名 | 出处 file:line | 命中 |
|---|---|---|---|---|
| `/api/removeworkreddot` | GET? | — | pages/work-getAllWork.html:378<br>pages/work-getAllWork.html:422 | 2 |
| `/api/workTestPendingNew` | GET? | — | pages/studentcourse.html:205<br>pages/work-getAllWork.html:180<br>pages/exam-test.html:191 | 3 |
| `/mooc-ans/css/work/viewer.min.css` | GET? | — | pages/studentcourse.html:22 | 1 |
| `/mooc-ans/space/work/js/viewer-jquery.min.js` | GET? | v | pages/studentcourse.html:3304 | 1 |
| `/mooc-ans/work/evaluation` | GET? | classId, courseId, cpi, enc, isdisplaytable, mooc, openc, ut | pages/work-getAllWork.html:294 | 1 |
| `/mooc-ans/work/getAllWork` | GET? | classId, courseId, cpi, enc, isdisplaytable, mooc, openc, pageNum, status, ut | pages/work-getAllWork.html:290<br>pages/work-getAllWork.html:526<br>pages/work-getAllWork.html:538 | 5 |
| `/work/doHomeWorkNew` | GET? | courseId | pages/work-getAllWork.html:412<br>pages/work-getAllWork.html:415 | 2 |
| `/work/getAllWork` | GET? | classId, courseId, cpi, enc, isdisplaytable, mooc, openc, ut | pages/studentcourse.html:126<br>pages/work-getAllWork.html:101 | 2 |
| `/work/isExpire` | GET? | — | pages/work-getAllWork.html:437 | 1 |
| `/work/phone/redo` | GET? | — | pages/work-getAllWork.html:483 | 1 |

作业链路要点：

- 列表：`GET /work/getAllWork`，必带 `courseId/classId/cpi/enc/openc/ut/mooc/isdisplaytable`，分页与状态过滤用 `pageNum`、`status`（`work-getAllWork.html:290`）。
- 作答：`GET /work/doHomeWorkNew?courseId=...`（`work-getAllWork.html:412`）；重做：`/work/phone/redo`（:483）；过期判断 `/work/isExpire`（:437）。
- 红点：`GET /api/workTestPendingNew`（`studentcourse.html:206` 的 jQuery.ajax，data 仅 `classIds`）、`/api/removeworkreddot`、`/api/addreddot`、`/api/removeRedDot`。
- 旧版入口：`/mooc-ans/work/getAllWork` 与 `/mooc-ans/work/evaluation`（`work-getAllWork.html:290/294`），参数同族。

## 3. 考试 exam 端点（70 个）

| 端点 | 方法猜测 | 参数名 | 出处 file:line | 命中 |
|---|---|---|---|---|
| `/exam-ans/css/course/course-portal-header.css` | GET? | v | pages/exam-test.html:86 | 1 |
| `/exam-ans/exam/test` | GET? | classId, courseId, cpi, enc, examsystem, openc, status, ut | pages/studentcourse.html:127<br>pages/work-getAllWork.html:102<br>pages/exam-test.html:116 | 6 |
| `/exam-ans/exam/test/evaluation` | GET? | classId, courseId, cpi, enc, examsystem, openc, ut | pages/exam-test.html:300 | 1 |
| `/exam-ans/js/course/course-portal-header.js` | GET? | v | pages/exam-test.html:85 | 1 |
| `/exam-ans/space/exam/js/testPaper.js` | GET? | v | pages/exam-test.html:20 | 1 |
| `/exam-ans/space/new/js/pageUtil.js` | GET? | — | pages/exam-test.html:19 | 1 |
| `/exam-ans/space/new/js/right.js` | GET? | v | pages/exam-test.html:18 | 1 |
| `/exam-ans/space/new/js/wayer_v1.2.mini.js` | GET? | — | pages/exam-test.html:22 | 1 |
| `/exam-ans/space/new/moocIndex/css/CeYan.css` | GET? | — | pages/exam-test.html:14 | 1 |
| `/exam-ans/space/new/moocIndex/css/moocLeft.css` | GET? | — | pages/exam-test.html:14 | 1 |
| `/exam-ans/space/new/moocIndex/css/teacherHeader.css` | GET? | — | pages/exam-test.html:13 | 1 |
| `/exam/check-forget` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6217 | 1 |
| `/exam/check-paper-password` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6190 | 1 |
| `/exam/createAnEmptyPaper` | GET? | _ | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6477 | 1 |
| `/exam/createExamPaperV2` | GET? | courseId, ut | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6488 | 1 |
| `/exam/insertdir` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5894 | 1 |
| `/exam/lookPaper` | GET? | courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3595<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3600<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4590 | 5 |
| `/exam/paperList` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3446 | 1 |
| `/exam/paperpwdreset-hint` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6133 | 1 |
| `/exam/paperpwdreset-send` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6159 | 1 |
| `/exam/test` | GET? | classId, courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1176<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1343<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2634 | 13 |
| `/exam/test/` | GET? | courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3168 | 1 |
| `/exam/test/autoReVersionPaperMarkList` | GET? | classId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1709<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3173<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3179 | 3 |
| `/exam/test/batchretest-data` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6395 | 1 |
| `/exam/test/copyTest` | POST? | id | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3302 | 1 |
| `/exam/test/correctrate` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5756 | 1 |
| `/exam/test/deleteReversionGroupTest` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3407 | 1 |
| `/exam/test/deleteTestNew` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3371 | 1 |
| `/exam/test/deleteTypical` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4234 | 1 |
| `/exam/test/examcode/examnotes` | GET? | courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4888 | 1 |
| `/exam/test/formatIP` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5687 | 1 |
| `/exam/test/getBelow50Class` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:361 | 1 |
| `/exam/test/getDistance` | GET? / POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:742<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1837<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2230 | 7 |
| `/exam/test/getIdentifyCode` | GET? | callback | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4903<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4928 | 2 |
| `/exam/test/getStuOfClass` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:411 | 1 |
| `/exam/test/groupPaperPublish` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2752<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2906 | 2 |
| `/exam/test/isExpire` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4489<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4575<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4729 | 3 |
| `/exam/test/myExamRank` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5271 | 1 |
| `/exam/test/packExam` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3625 | 1 |
| `/exam/test/paperMarkList` | GET? | classId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1184<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2788 | 2 |
| `/exam/test/paperMarkListNew` | GET? | classId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1474<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2925 | 2 |
| `/exam/test/paperTestSet` | GET? | paperIdList | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3204 | 1 |
| `/exam/test/publish` | POST? | sourceFrom | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1055 | 1 |
| `/exam/test/publishAnswer` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4252 | 1 |
| `/exam/test/publishScore` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4279 | 1 |
| `/exam/test/reTest` | GET? | id | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:19 | 1 |
| `/exam/test/reVersionGroupPaperPublish` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2033<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2544 | 2 |
| `/exam/test/reVersionpaperMarkList` | GET? | classId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1706 | 1 |
| `/exam/test/reVersionReTest` | GET? | courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4752 | 1 |
| `/exam/test/reVersionSearchMarkList` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3772 | 1 |
| `/exam/test/reVersionTestStartNew` | GET? | courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4840<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4849<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4915 | 3 |
| `/exam/test/searchBatchMarkList` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3835 | 1 |
| `/exam/test/searchMarkList` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3707 | 1 |
| `/exam/test/searchNoSubmitExamStuList` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5326 | 1 |
| `/exam/test/selfTest` | GET? | courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3344 | 1 |
| `/exam/test/submitTest` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4019<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4070 | 2 |
| `/exam/test/testStart` | GET? | courseId | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4623<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4706<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4743 | 3 |
| `/exam/test/toUpdateGroupExamSet` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1658 | 1 |
| `/exam/test/toUpdateGroupPaperSet` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3125 | 1 |
| `/exam/test/unSubmitStuIncreaseTime` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5412 | 1 |
| `/exam/test/updateEndTime` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4505 | 1 |
| `/exam/test/updateExamSet` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:265 | 1 |
| `/exam/test/updateFinishStandard` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4546 | 1 |
| `/exam/test/updateGroupExamSet` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1317<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1442 | 2 |
| `/exam/test/updateIdentifyCode` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3269<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3288 | 2 |
| `/exam/test/updateStatus` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:3598 | 1 |
| `/exam/test/validateIP` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5716 | 1 |
| `/exam/test/viewTypical` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4206 | 1 |
| `/exam/updatedir` | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5957 | 1 |
| `/exam/updatedirstatus` | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:5990 | 1 |

考试链路要点：

- 学生端入口：`GET /exam-ans/exam/test?classId&courseId&ut&enc&cpi&openc`（`studentcourse.html:127`），评测页 `/exam-ans/exam/test/evaluation`（`exam-test.html:300`）。
- `testPaper.js`（`harvest/js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js`，约 6.5k 行）以**教师/管理端**接口为主：建卷 `/exam/createExamPaperV2`、`/exam/paperList`、`/exam/test/groupPaperPublish`、`/exam/test/batchretest-data`、`/exam/test/paperMarkList`、`/exam/test/copyTest`、`/exam/test/deleteTestNew`、`/exam/check-paper-password` 等；方法猜测由上下文 `type:"post"` 标注为 POST?。
- 密卷/口令链路：`/exam/paperpwdreset-send`、`/exam/paperpwdreset-hint`、`/exam/check-forget`、`/exam/test/getIdentifyCode?callback=`（JSONP 形态）。

## 4. 签到 sign / active

本批语料命中数：**0**。逐文件核查结果：

| 关键词 | 出现位置 | 性质 |
|---|---|---|
| `sign` | `pages/i-base.html:667-671`（`signature`/`signatureCon`）、`js/.../modal1.js` | DOM/头像，非接口 |
| `active` | `pages/i-base.html:647/688/1000+`、`page.js:63/103`、`modal1.js:157/167` 等 34 处 | 全是 CSS class 切换 |
| `signIn / stusign / attend / rollcall / qr` | 无 | 未出现 |

原因判断：签到入口由**课程学习页（studentstudy/knowledge cards）与移动端**动态注入，题目给定的 `mooc2/work/list`、`visit/interaction`、`i/base`、`studentcourse` 四页均不承载签到 JS。补抓 `/mycourse/studentstudy?...&mooc2=1` 仅返回 780 字符空壳（HTTP 200），未拿到卡片 JS → 本条为**采样缺口**，不是"签到无接口"。既有档案：`08-signin-deep.md`、`17-live-signin.md`、`31-signin-live.md`、`36-signin-matrix.md`。

## 5. 其余端点（api / mooc-ans / other）

### 5.1 /api/ 前缀（全部 4 个）

| 端点 | 方法猜测 | 参数名 | 出处 file:line | 命中 |
|---|---|---|---|---|
| `/api/addreddot` | GET? | — | pages/work-getAllWork.html:353 | 1 |
| `/api/aiadmin/getconfig` | GET? | — | js/futurelearning.chaoxing.com/aHR0cHM6_index.js:15 | 1 |
| `/api/otherdomaincookie` | GET? | domain | pages/i-base.html:1193 | 1 |
| `/api/removeRedDot` | GET? | — | pages/studentcourse.html:286<br>pages/work-getAllWork.html:261<br>pages/exam-test.html:272 | 3 |

### 5.2 /mooc-ans/ 与 /mooc2-ans/ 前缀（75 个，含静态资源）

| 端点 | 方法猜测 | 参数名 | 出处 file:line | 命中 |
|---|---|---|---|---|
| `/mooc-ans/bbscircle/grouptopic` | api | GET? | clazzid, courseId, cpi, enc, openc, showChooseClazzId, ut | pages/studentcourse.html:131<br>pages/work-getAllWork.html:106<br>pages/exam-test.html:120 |
| `/mooc-ans/course/portal/DCBulRhyHCcyviNoCDK43A==` | api | GET? | — | pages/studentcourse.html:163<br>pages/work-getAllWork.html:138<br>pages/exam-test.html:149 |
| `/mooc-ans/coursedata` | api | GET? | classId, courseId, cpi, enc, openc, type, ut | pages/studentcourse.html:123<br>pages/work-getAllWork.html:98<br>pages/exam-test.html:112 |
| `/mooc-ans/css/course/course-portal-header.css` | static | GET? | v | pages/studentcourse.html:95<br>pages/work-getAllWork.html:74 |
| `/mooc-ans/css/courselist/teacherclass.css` | static | GET? | v | pages/work-getAllWork.html:14 |
| `/mooc-ans/css/courselist/teacherclassCH.css` | static | GET? | — | pages/studentcourse.html:15<br>pages/work-getAllWork.html:15 |
| `/mooc-ans/css/group/audio.css` | static | GET? | v | pages/studentcourse.html:21 |
| `/mooc-ans/css/uploadImg.css` | static | GET? | — | pages/studentcourse.html:17 |
| `/mooc-ans/images/courselist/float-backTop.png` | static | GET? | — | pages/visit-interaction.html:141 |
| `/mooc-ans/images/courselist/publicnotice.png` | static | GET? | — | pages/visit-interaction.html:127 |
| `/mooc-ans/images/courselist/useHelp.png` | static | GET? | — | pages/visit-interaction.html:136 |
| `/mooc-ans/images/group/addNotice.png` | static | GET? | — | pages/studentcourse.html:3309<br>pages/studentcourse.html:3310 |
| `/mooc-ans/js/build/bgiframe.js` | static | GET? | — | pages/studentcourse.html:3300 |
| `/mooc-ans/js/build/cour_list.css` | static | GET? | v | pages/studentcourse.html:14 |
| `/mooc-ans/js/build/jquery.js` | static | GET? | — | pages/studentcourse.html:77 |
| `/mooc-ans/js/common/jquery-migrate.min.js` | static | GET? | — | pages/visit-interaction.html:149 |
| `/mooc-ans/js/common/jquery.min.js` | static | GET? | — | pages/visit-interaction.html:148 |
| `/mooc-ans/js/cour_list/new-group-right_stu.js` | static | GET? | v | pages/studentcourse.html:3296 |
| `/mooc-ans/js/course/course-portal-header.js` | static | GET? | v | pages/studentcourse.html:94<br>pages/work-getAllWork.html:73 |
| `/mooc-ans/js/fanya.js` | static | GET? | — | pages/work-getAllWork.html:17 |
| `/mooc-ans/js/formUtils.js` | static | GET? | — | pages/studentcourse.html:3306 |
| `/mooc-ans/js/group/bbsVerifyCodeHandle.js` | static | GET? | v | pages/studentcourse.html:3295 |
| `/mooc-ans/js/group/imgViewer.js` | static | GET? | — | pages/studentcourse.html:3305 |
| `/mooc-ans/js/group/recordding/recorder.mp3.min.js` | static | GET? | — | pages/studentcourse.html:19 |
| `/mooc-ans/js/group/reportNew.js` | static | GET? | v | pages/studentcourse.html:3307 |
| `/mooc-ans/js/group/uploadNewV2.js` | static | GET? | v | pages/studentcourse.html:3297 |
| `/mooc-ans/js/group/uploadRecording.js` | static | GET? | v | pages/studentcourse.html:20 |
| `/mooc-ans/js/jquery.md5.js` | static | GET? | — | pages/studentcourse.html:3303 |
| `/mooc-ans/js/jquery.nicescroll.min.js` | static | GET? | — | pages/visit-interaction.html:150 |
| `/mooc-ans/js/lib/cropper/cropper.css` | static | GET? | — | pages/visit-interaction.html:16 |
| `/mooc-ans/js/lib/cropper/cropper.js` | static | GET? | — | pages/visit-interaction.html:153 |
| `/mooc-ans/js/ServerHost.js` | static | GET? | — | pages/visit-interaction.html:23<br>pages/studentcourse.html:18<br>pages/studentcourse.html:97 |
| `/mooc-ans/js/statistic/unnormal/lib/layui-v2.5.4/layui/css/modules/layer/default/layer.css` | static | GET? | — | pages/visit-interaction.html:21 |
| `/mooc-ans/js/statistic/unnormal/lib/layui-v2.5.4/layui/layui.js` | static | GET? | — | pages/visit-interaction.html:151 |
| `/mooc-ans/js/webuploader-0.1.5/webuploader.css` | static | GET? | — | pages/studentcourse.html:3293 |
| `/mooc-ans/js/webuploader-0.1.5/webuploader.nolog.min.js` | static | GET? | — | pages/studentcourse.html:3294 |
| `/mooc-ans/js/weebox/weebox.css` | static | GET? | v | pages/studentcourse.html:16 |
| `/mooc-ans/js/weebox/weebox.js` | static | GET? | v | pages/studentcourse.html:3301 |
| `/mooc-ans/mooc2/css/common.css` | static | GET? | v | pages/work-list.html:13<br>pages/work-list-openc.html:13 |
| `/mooc-ans/mooc2/css/common2.css` | static | GET? | v | pages/visit-interaction.html:15 |
| `/mooc-ans/mooc2/css/course/course.css` | static | GET? | v | pages/visit-interaction.html:20 |
| `/mooc-ans/mooc2/css/course/coursestyle.css` | static | GET? | v | pages/visit-interaction.html:19 |
| `/mooc-ans/mooc2/css/iconmoon/style.css` | static | GET? | v | pages/visit-interaction.html:18 |
| `/mooc-ans/mooc2/css/pop.css` | static | GET? | — | pages/visit-interaction.html:17 |
| `/mooc-ans/mooc2/images/add.png` | static | GET? | — | pages/visit-interaction.html:78 |
| `/mooc-ans/mooc2/images/mull_pic.png` | static | GET? | — | pages/work-list.html:29<br>pages/work-list-openc.html:29 |
| `/mooc-ans/mooc2/js/common.js` | static | GET? | — | pages/visit-interaction.html:154 |
| `/mooc-ans/mooc2/js/course/course.js` | static | GET? | v | pages/visit-interaction.html:157 |
| `/mooc-ans/mooc2/js/course/pagePopup.js` | static | GET? | v | pages/visit-interaction.html:158 |
| `/mooc-ans/mooc2/js/course/pcClientCourse.js` | static | GET? | v | pages/visit-interaction.html:160 |
| `/mooc-ans/mooc2/js/course/toTop.js` | static | GET? | v | pages/visit-interaction.html:159 |
| `/mooc-ans/mooc2/js/iframeResizer.contentWindow.min.js` | static | GET? | — | pages/visit-interaction.html:149 |
| `/mooc-ans/mooc2/js/poplayout.js` | static | GET? | — | pages/visit-interaction.html:155 |
| `/mooc-ans/mooc2/js/poptoast.js` | static | GET? | — | pages/visit-interaction.html:156 |
| `/mooc-ans/mycourse/studentcourse` | api | GET? | clazzid, courseId, cpi, enc, fromMiddle, openc, ut, v | pages/studentcourse.html:143<br>pages/work-getAllWork.html:94<br>pages/work-getAllWork.html:118 |
| `/mooc-ans/mycourse/studentstudy` | api | GET? | chapterId, clazzid, courseId, enc | pages/studentcourse.html:332<br>pages/studentcourse.html:352<br>pages/studentcourse.html:372 |
| `/mooc-ans/schoolCourseInfo/getNotifyList` | api | GET? | classId, courseId, cpi, enc, openc, ut | pages/studentcourse.html:124<br>pages/work-getAllWork.html:99<br>pages/exam-test.html:113 |
| `/mooc-ans/space/new/js/jquery.min.js` | static | GET? | — | pages/work-getAllWork.html:15 |
| `/mooc-ans/space/new/js/pageUtil.js` | static | GET? | — | pages/work-getAllWork.html:18 |
| `/mooc-ans/space/new/js/right.js` | static | GET? | v | pages/work-getAllWork.html:16 |
| `/mooc-ans/space/new/js/wayer_v1.2.mini.js` | static | GET? | — | pages/work-getAllWork.html:19 |
| `/mooc-ans/space/new/moocIndex/css/moocLeft.css` | static | GET? | — | pages/work-getAllWork.html:13 |
| `/mooc-ans/space/new/moocIndex/css/teacherHeader.css` | static | GET? | — | pages/work-getAllWork.html:12 |
| `/mooc-ans/space/new/moocIndex/css/ZuoYe.css` | static | GET? | — | pages/work-getAllWork.html:13 |
| `/mooc-ans/space/new/way-upload/css/DD_belatedPNG_0.0.8a-min.js` | static | GET? | — | pages/studentcourse.html:3299 |
| `/mooc-ans/space/new/way-upload/plupload.full.min.js` | static | GET? | v | pages/studentcourse.html:3298 |
| `/mooc-ans/static/js/domain.js` | static | GET? | — | pages/visit-interaction.html:22 |
| `/mooc-ans/studyprogress` | api | GET? | classId, courseId, cpi, enc, openc, ut | pages/studentcourse.html:122<br>pages/work-getAllWork.html:97<br>pages/exam-test.html:111 |
| `/mooc-ans/third/aq` | api | GET? | courseid | pages/studentcourse.html:132<br>pages/work-getAllWork.html:107<br>pages/exam-test.html:121 |
| `/mooc-ans/visit/filecourselist` | api | GET? | — | pages/visit-interaction.html:99 |
| `/mooc-ans/visit/getdropclazzlist` | api | GET? | — | pages/visit-interaction.html:105 |
| `/mooc-ans/visit/stuendcourselist` | api | GET? | — | pages/visit-interaction.html:102 |
| `/mooc2-ans/question-safe/forget/safepwd` | api | GET? | cpi | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:6142 |
| `/mooc2-ans/visit/announcement` | api | GET? | — | pages/visit-interaction.html:126 |
| `/mooc2-ans/visit/interaction` | api | GET? | moocDomain | js/mooc1.chaoxing.com/aHR0cHM6_course.js:564 |

### 5.3 other 桶（49 个）

| 端点 | 方法猜测 | 参数名 | 出处 file:line | 命中 |
|---|---|---|---|---|
| `/head/passport/allHead.shtml` | api | GET? | uri | pages/studentcourse.html:89<br>pages/work-getAllWork.html:68<br>pages/exam-test.html:80 |
| `/mycourse/createcourse` | api | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_course.js:614 |
| `/mycourse/noticeset` | api | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_new-group-right_stu.js:1406 |
| `/mycourse/studentsnotice` | api | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_new-group-right_stu.js:1385 |
| `/passport/login` | api | GET? | ut | pages/i-base.html:2466<br>pages/i-base.html:2478<br>pages/i-base.html:2479 |
| `/passport/logout.html` | api | GET? | refer | pages/i-base.html:350 |
| `/pc/notice/myNotice` | api | GET? | s | pages/i-base.html:820<br>pages/i-base.html:1130<br>pages/i-base.html:2471 |
| `/space/index` | api | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:4036 |
| `/space/index.shtml` | api | GET? | burl, ename | js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:1171<br>js/mooc1.chaoxing.com/aHR0cHM6_testPaper.js:2085 |
| `/space/out_link.shtml` | api | GET? | burl, ename | pages/i-base.html:1080<br>pages/i-base.html:1087 |
| `/static/space/js/cookie.js` | static | GET? | t | pages/i-base.html:48 |
| `/static/space/js/global.js` | static | GET? | — | pages/i-base.html:7 |
| `/static/space/js/initRobot.js` | static | GET? | t | pages/i-base.html:51 |
| `/static/space/js/jquery-3.7.0.min.js` | static | GET? | — | pages/i-base.html:6 |
| `/static/space/js/lang.js` | static | GET? | — | pages/i-base.html:865 |
| `/static/space/js/util.js` | static | GET? | t | pages/i-base.html:49 |
| `/static/space/nervous/css/appicons-no-hover.css` | static | GET? | t | pages/i-base.html:38 |
| `/static/space/nervous/css/common.css` | static | GET? | t | pages/i-base.html:41 |
| `/static/space/nervous/css/company-popup.css` | static | GET? | t | pages/i-base.html:45 |
| `/static/space/nervous/css/global.css` | static | GET? | t | pages/i-base.html:37 |
| `/static/space/nervous/css/iconStyle1.css` | static | GET? | t | pages/i-base.html:39 |
| `/static/space/nervous/css/index.css` | static | GET? | t | pages/i-base.html:44 |
| `/static/space/nervous/css/jquery.mCustomScrollbar.css` | static | GET? | t | pages/i-base.html:43 |
| `/static/space/nervous/css/menuList.css` | static | GET? | t | pages/i-base.html:42 |
| `/static/space/nervous/iconfont/iconfont.css` | static | GET? | — | pages/i-base.html:40 |
| `/static/space/nervous/images/back-btn.png` | static | GET? | — | pages/i-base.html:1638 |
| `/static/space/nervous/images/download.png` | static | GET? | — | pages/i-base.html:1656<br>pages/i-base.html:1659 |
| `/static/space/nervous/images/error-icon.png` | static | GET? | — | pages/i-base.html:1716 |
| `/static/space/nervous/images/errorTips.png` | static | GET? | — | pages/i-base.html:1683<br>pages/i-base.html:1742 |
| `/static/space/nervous/images/icon-link.png` | static | GET? | — | pages/i-base.html:671 |
| `/static/space/nervous/images/top-bg.png` | static | GET? | — | pages/i-base.html:226 |
| `/static/space/nervous/js/comon.js` | static | GET? | t | pages/i-base.html:1752 |
| `/static/space/nervous/js/iframeResizer.min.js` | static | GET? | t | pages/i-base.html:1754 |
| `/static/space/nervous/js/jquery.mCustomScrollbar.concat.min.js` | static | GET? | t | pages/i-base.html:1751 |
| `/static/space/nervous/js/page.js` | static | GET? | t | pages/i-base.html:1753 |
| `/static/space/newSpace/css/layui.css` | static | GET? | t | pages/i-base.html:36 |
| `/static/space/newSpace/images/icon-search.png` | static | GET? | — | pages/i-base.html:162 |
| `/static/space/staticfile/layui/layui.js` | static | GET? | t | pages/i-base.html:50 |
| `/static/space/upgrade/css/business/modal.css` | static | GET? | t | pages/i-base.html:47 |
| `/static/space/upgrade/js/modal1.js` | static | GET? | t | pages/i-base.html:1755 |
| `/visit/course-statistic` | api | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_course.js:530 |
| `/visit/course/homepagepopup` | api | GET? | type | js/mooc1.chaoxing.com/aHR0cHM6_course.js:206<br>js/mooc1.chaoxing.com/aHR0cHM6_pagePopup.js:76<br>js/mooc1.chaoxing.com/aHR0cHM6_pagePopup.js:91 |
| `/visit/courselistdata` | api | POST? | — | js/mooc1.chaoxing.com/aHR0cHM6_course.js:402 |
| `/visit/doarchive/student` | api | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_course.js:262 |
| `/visit/interaction` | api | GET? | s | pages/i-base.html:706<br>pages/i-base.html:2474<br>pages/i-base.html:2476 |
| `/visit/teacherfilecourse` | api | GET? | — | js/mooc1.chaoxing.com/aHR0cHM6_course.js:374 |
| `/wfw/space/marketAppsIndex` | api | GET? | — | pages/i-base.html:1551 |
| `/wfw/space/redirectUrl` | api | POST? / GET? | — | pages/i-base.html:1096<br>pages/i-base.html:1551 |
| `/wfw/space/verifyApp` | api | POST? | — | pages/i-base.html:1099 |

## 6. JS 资产清单（HTTP 200）

| 文件 | bytes | URL |
|---|---|---|
| aHR0cHM6_domain.js | 1679 | https://mooc1.chaoxing.com/mooc-ans/static/js/domain.js |
| aHR0cHM6_iframeResizer.contentWindow.min.js | 14203 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/iframeResizer.contentWindow.min.js |
| aHR0cHM6_ServerHost.js | 5733 | https://mooc1.chaoxing.com/mooc-ans/js/ServerHost.js |
| aHR0cHM6_layui.js | 6654 | https://mooc1.chaoxing.com/mooc-ans/js/statistic/unnormal/lib/layui-v2.5.4/layui/layui.js |
| aHR0cHM6_cropper.js | 53714 | https://mooc1.chaoxing.com/mooc-ans/js/lib/cropper/cropper.js |
| aHR0cHM6_jquery.nicescroll.min.js | 59928 | https://mooc1.chaoxing.com/mooc-ans/js/jquery.nicescroll.min.js |
| aHR0cHM6_jquery.min.js | 93060 | https://mooc-res2.chaoxing.com/mooc-ans/js/common/jquery.min.js |
| aHR0cHM6_jquery-migrate.min.js | 10067 | https://mooc-res2.chaoxing.com/mooc-ans/js/common/jquery-migrate.min.js |
| aHR0cHM6_poptoast.js | 5426 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/poptoast.js |
| aHR0cHM6_poplayout.js | 2395 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/poplayout.js |
| aHR0cHM6_common.js | 6584 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/common.js |
| aHR0cHM6_pagePopup.js | 4823 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/course/pagePopup.js?v=2026-0318-1757 |
| aHR0cHM6_course.js | 18172 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/course/course.js?v=2026-0616-1536 |
| aHR0cHM6_toTop.js | 1345 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/course/toTop.js?v=2025-1204-2022 |
| aHR0cHM6_pcClientCourse.js | 860 | https://mooc1.chaoxing.com/mooc-ans/mooc2/js/course/pcClientCourse.js?v=2023-0601 |
| aHR0cHM6_jquery-3.7.0.min.js | 219813 | https://i.chaoxing.com/static/space/js/jquery-3.7.0.min.js |
| aHR0cHM6_global.js | 547 | https://i.chaoxing.com/static/space/js/global.js |
| aHR0cHM6_util.js | 815 | https://i.chaoxing.com/static/space/js/util.js?t= |
| aHR0cHM6_comon.js | 2187 | https://i.chaoxing.com/static/space/nervous/js/comon.js?t= |
| aHR0cHM6_initRobot.js | 2109 | https://i.chaoxing.com/static/space/js/initRobot.js?t= |
| aHR0cHM6_lang.js | 17234 | https://i.chaoxing.com/static/space/js/lang.js |
| aHR0cHM6_jquery.mCustomScrollbar.concat.min.js | 45483 | https://i.chaoxing.com/static/space/nervous/js/jquery.mCustomScrollbar.concat.min.js?t= |
| aHR0cHM6_cookie.js | 545 | https://i.chaoxing.com/static/space/js/cookie.js?t= |
| aHR0cHM6_layui.js | 6676 | https://i.chaoxing.com/static/space/staticfile/layui/layui.js?t= |
| aHR0cHM6_modal1.js | 6328 | https://i.chaoxing.com/static/space/upgrade/js/modal1.js?t= |
| aHR0cHM6_page.js | 3480 | https://i.chaoxing.com/static/space/nervous/js/page.js?t= |
| aHR0cHM6_iframeResizer.min.js | 13054 | https://i.chaoxing.com/static/space/nervous/js/iframeResizer.min.js?t= |
| aHR0cHM6_uploadRecording.js | 8318 | https://mooc1.chaoxing.com/mooc-ans/js/group/uploadRecording.js?v=2024-0104-2118 |
| aHR0cHM6_jquery.js | 99085 | https://mooc1.chaoxing.com/mooc-ans/js/build/jquery.js |
| aHR0cHM6_recorder.mp3.min.js | 163974 | https://mooc1.chaoxing.com/mooc-ans/js/group/recordding/recorder.mp3.min.js |
| aHR0cHM6_guide-components.js | 46903 | https://mh.chaoxing.com/sv2/mh1plugs/guide-components.js |
| aHR0cHM6_index.js | 42495 | https://futurelearning.chaoxing.com/futureStudy/js/studyPartner/index.js |
| aHR0cHM6_course-portal-header.js | 1598 | https://mooc1.chaoxing.com/mooc-ans/js/course/course-portal-header.js?v=2026-0508-1130 |
| aHR0cHM6_uploadNewV2.js | 5909 | https://mooc1.chaoxing.com/mooc-ans/js/group/uploadNewV2.js?v=2026-1029-1345 |
| aHR0cHM6_bbsVerifyCodeHandle.js | 57177 | https://mooc1.chaoxing.com/mooc-ans/js/group/bbsVerifyCodeHandle.js?v=2024-0530-1100 |
| aHR0cHM6_webuploader.nolog.min.js | 70753 | https://mooc1.chaoxing.com/mooc-ans/js/webuploader-0.1.5/webuploader.nolog.min.js |
| aHR0cHM6_allHead.shtml | 12390 | https://mooc1.chaoxing.com/head/passport/allHead.shtml?uri= |
| aHR0cHM6_plupload.full.min.js | 102668 | https://mooc1.chaoxing.com/mooc-ans/space/new/way-upload/plupload.full.min.js?v=2020-1230-1020 |
| aHR0cHM6_new-group-right_stu.js | 66865 | https://mooc1.chaoxing.com/mooc-ans/js/cour_list/new-group-right_stu.js?v=2026-1029-1345 |
| aHR0cHM6_DD_belatedPNG_0.0.8a-min.js | 7019 | https://mooc1.chaoxing.com/mooc-ans/space/new/way-upload/css/DD_belatedPNG_0.0.8a-min.js |
| aHR0cHM6_reportNew.js | 1738 | https://mooc1.chaoxing.com/mooc-ans/js/group/reportNew.js?v=2026-0527-1900 |
| aHR0cHM6_jquery.md5.js | 6772 | https://mooc1.chaoxing.com/mooc-ans/js/jquery.md5.js |
| aHR0cHM6_formUtils.js | 670 | https://mooc1.chaoxing.com/mooc-ans/js/formUtils.js |
| aHR0cHM6_imgViewer.js | 498 | https://mooc1.chaoxing.com/mooc-ans/js/group/imgViewer.js |
| aHR0cHM6_viewer-jquery.min.js | 34130 | https://mooc1.chaoxing.com/mooc-ans/space/work/js/viewer-jquery.min.js?v=2025-1128-1511 |
| aHR0cHM6_bgiframe.js | 36003 | https://mooc1.chaoxing.com/mooc-ans/js/build/bgiframe.js |
| aHR0cHM6_weebox.js | 23497 | https://mooc1.chaoxing.com/mooc-ans/js/weebox/weebox.js?v=2025-0424-1038 |
| aHR0cHM6_setlog | 9 | https://fystat-ans.chaoxing.com/log/setlog?personid=567514089&courseId=267876145&classId=156718205&encode=23f5a5edaa79e63e374b554b87c4d8bb |
| aHR0cHM6_jquery.min.js | 94857 | https://mooc1.chaoxing.com/mooc-ans/space/new/js/jquery.min.js |
| aHR0cHM6_wayer_v1.2.mini.js | 5530 | https://mooc-res2.chaoxing.com/mooc-ans/space/new/js/wayer_v1.2.mini.js |
| aHR0cHM6_pageUtil.js | 6131 | https://mooc1.chaoxing.com/mooc-ans/space/new/js/pageUtil.js |
| aHR0cHM6_fanya.js | 5307 | https://mooc1.chaoxing.com/mooc-ans/js/fanya.js |
| aHR0cHM6_right.js | 15547 | https://mooc1.chaoxing.com/mooc-ans/space/new/js/right.js?v=2019-1025-1800 |
| aHR0cHM6_allHead.shtml | 12390 | https://mooc1.chaoxing.com/head/passport/allHead.shtml?uri= |
| aHR0cHM6_jquery.min.js | 93060 | https://mooc-res2.chaoxing.com/exam-ans/js/common/jquery.min.js |
| aHR0cHM6_course-portal-header.js | 1598 | https://mooc1.chaoxing.com/mooc-ans/js/course/course-portal-header.js?v=2026-0508-1130 |
| aHR0cHM6_pageUtil.js | 6131 | https://mooc1.chaoxing.com/exam-ans/space/new/js/pageUtil.js |
| aHR0cHM6_right.js | 15547 | https://mooc1.chaoxing.com/exam-ans/space/new/js/right.js?v=2019-1025-1800 |
| aHR0cHM6_jquery.color.js | 2301 | https://mooc1.chaoxing.com/exam-ans/js/jquery.color.js |
| aHR0cHM6_jquery-migrate.min.js | 10067 | https://mooc-res2.chaoxing.com/exam-ans/js/common/jquery-migrate.min.js |
| aHR0cHM6_wayer_v1.2.mini.js | 5530 | https://mooc-res2.chaoxing.com/exam-ans/space/new/js/wayer_v1.2.mini.js |
| aHR0cHM6_course-portal-header.js | 1598 | https://mooc1.chaoxing.com/exam-ans/js/course/course-portal-header.js?v=2026-0508-1130 |
| aHR0cHM6_fanya.js | 5307 | https://mooc1.chaoxing.com/exam-ans/js/fanya.js |
| aHR0cHM6_testPaper.js | 224933 | https://mooc1.chaoxing.com/exam-ans/space/exam/js/testPaper.js?v=2026-0121-1528 |

## 7. 复现

```bash
node scripts/harvest_endpoints.mjs   # 第一遍：四页 + 其引用 JS
node scripts/harvest_pass2.mjs      # 第二遍：work/getAllWork + exam/test 入口页
```

两脚本均为只读 GET，产物：`docs/chaoxing-research/live/harvest/{pages,js}/`、`docs/chaoxing-research/live/endpoint_harvest.json`。

## 8. 覆盖与限制

- 只做静态抓取，未执行页面 JS，未触发 XHR；`methodGuess` 依据邻近 160 字符内 `type:"post"/"get"`、`.post(`、`.ajax(` 推断，非运行时证据。
- 未登录态/无权限页面（`mooc2/work/list`）已如实记录，未绕过；改用页面内真实 `data=` 地址取得数据。
- 未覆盖：签到（见 §4）、课程卡片/章节 JS、移动端 `mobilelearn` API（另有 18/25 文档）。
- 端点总数 208（api 4 个非静态），原始命中 436 条可供精确回溯。
