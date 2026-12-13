# 45 · 考试/作业「试卷加载 + 题目 JSON + 保存答案」三段协议（courseId=267876145 实测）

采集时间：2026-12-10 23:04–23:16（CST）｜账号 uid=<REDACTED_UID>｜课程「军事理论（同济大学版）」courseId=267876145 / clazzId=156718205 / cpi=567514089
采集方式：CDP(9222) + 真实会话 Cookie（live/cookie.txt）；**所有非 GET 请求在 Fetch.requestPaused(Request 阶段) 直接 failRequest(Aborted)，从未落到服务端**。
边界：本文只做前三段（列表 → 试卷加载/题目 → 保存答案），交卷/提交端由另一 agent 负责，此处不重复实现。

> **一处必须先纠正的认知**：任务里给的 `enc=e46e8aa7159cbcc0d7271e1aea763e48` 不是作业/考试的闸门票，它是课程主页隐藏域 **`#oldenc`**（章节/旧接口用）。作业列表要的是 **`#workEnc`**，考试列表要的是 **`#examEnc` + `#openc`**。直接拿 `enc=e46e8aa…` 打 `/mooc2/work/list` 得到的是 **200 / 1167 B「无权限的操作！」**（伪成功）。

---

## 0. 三段总览（本课程实测）

| 段 | 端点 | 方法 | 本课程实测 | 数据形态 |
|---|---|---|---|---|
| ① 作业列表 | `/mooc2/work/list` | GET | 200 / **7456 B**，正文含 `暂无作业`（本课程无作业） | **服务端渲染 HTML 壳** + 行内 JS |
| ①′ 作答记录 | `/mooc2/work/answer-list` | GET | 未触发（无作业条目） | **AJAX 返回 HTML 片段**（不是 JSON） |
| ①″ 考试列表 | `/exam-ans/mooc2/exam/exam-list` | GET | 200 / **34634 B**，1 场考试 | 服务端渲染 HTML |
| ② 试卷（作业） | `/mooc-ans/mooc2/work/dowork` / `/mooc-ans/mooc2/work/task` | GET | 本课程无 workId，无法实例化；契约见 §2.2（历史实测 + 静态 JS） | **纯服务端渲染 HTML，无题目 JSON** |
| ② 试卷（考试） | `/exam-ans/exam/test/reVersionTestStartNew` | GET | 200 / **1164 B 提示页**；examnotes 页明确 `考试尚未开始`（2026-12-16 00:00 开考） | 同左：DOM 渲染 |
| ③ 保存（作业） | `/mooc-ans/work/addStudentWorkNewWeb` | POST | 未发（POST 一律 abort）；body 由 #submitForm 全量序列化 | 表单 |
| ③ 保存（考试） | `$("#saveUrl").val()`（服务端注入） | POST | 同上；端点族实测存在的是 `/exam-ans/exam/test/reVersionSubmitTestNew` | 表单 |

**结论先行**：这条链上**没有"题目 JSON"这一层**。题目、选项、分值、答题卡全部是服务端渲染进 HTML 的 DOM，前端只负责序列化回 POST。作业与考试共用同一套"隐藏域取票 → HTML 取题 → 表单回传"的骨架。

---

## 1. 第一段：作业列表与每套作业的参数来源

### 1.1 取票链（必须先走课程主页）

```http
GET https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid=267876145&clazzid=156718205&cpi=567514089&ismooc2=1&v=2
→ 302 https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu?courseid=…&enc=32610bc543aadb0893194e82947730e8&t=1796915426377&pageHeader=1&v=2&hideHead=0
```

课程主页隐藏域实测（`live/raw/exam_paper_coursehome.html:280-295`）：

| 隐藏域 | 值 | 用途 |
|---|---|---|
| `#workEnc` | `889c6b5f03437970cad130c18c48a5fb` | **作业列表唯一硬门槛** |
| `#examEnc` | `25fc815a20be0efdf82a2f0ff81df979` | 考试列表闸门 |
| `#openc` | `b4e40c497a8833d55a18e5fb2e3ff5ba` | 考试网关票（进 exam-list / 作答页都要） |
| `#enc2` | `a64203f81fd6b6fa92f7e8d5b04c900e` | 列表页附带校验 |
| `#enc` | `32610bc543aadb0893194e82947730e8` | 即 `stuenc`（课程级 enc） |
| `#oldenc` | `e46e8aa7159cbcc0d7271e1aea763e48` | 章节/旧接口（**任务里给的那个 enc**） |
| `#t` | `1796915426377` | 时间戳，随页面签发 |

菜单不是 `<a href>` 而是 `data-url` + JS 拼接（`raw/exam_stu_js.html:260-281`）：

```text
作业(zy):  url += "&enc=" + $("#workEnc").val();              // 只加 workEnc
考试(ks):  url += "&enc=" + $("#examEnc").val() + "&openc=" + openc;
公共尾巴:  url += "&stuenc=" + enc
```

### 1.2 列表请求

```http
GET https://mooc1.chaoxing.com/mooc2/work/list
    ?courseId=267876145&classId=156718205&cpi=567514089&ut=s
    &enc=889c6b5f03437970cad130c18c48a5fb
    &enc2=a64203f81fd6b6fa92f7e8d5b04c900e     ← 可选，实测不带也 200
```
- 实测：**200 / 7456 B**，`<title>作业列表</title>`，条目区 `<div class="null-data">暂无作业</div>`（该课程确实无作业）。
- 单变量对照（沿用 09 号报告结论，本次复核一致）：只带 `enc=workEnc` → 正常页；不带 / 只带 `enc2` / 只带 `oldenc` → **200 + 1167 B「无权限的操作！」**。
- 页内隐藏域（`raw/exam_paper_work_list_doc.html:73-78`）给下一跳用：`#courseId #classId #cpi #enc(=workEnc) #status #topicId`。
- 状态过滤：`changeStatus()` 重写 URL，追加 `&status=0|1|2`（全部/已完成/未完成），路径切成 `/mooc-ans/mooc2/work/list`。

### 1.3 作业条目：workId / answerId / enc 从哪来

条目里**没有隐藏域**，整条链接塞在 `<li data="…">` 属性上，由 `goTask(this)` 读取（同页 JS `raw/exam_paper_work_list_doc.html:136-143`）：

```html
<li onclick="goTask(this);"
    data="https://mooc1.chaoxing.com/mooc-ans/mooc2/work/task?courseId=245917342&classId=159524703&cpi=567514089&workId=58281375&answerId=55578823&enc=524d3d8ab441117777b43b94f50ed5d1">
```
（此行为历史会话 `live/raw/a4_worklist_get.html:112` 的真实条目，本课程为空态，格式同源）

- `workId`：作业 id（`work/task` 与 `work/dowork` 的主键）
- `answerId`：该生该次作答 id（未作答时可为空/由服务端补）
- `enc`：**per-work enc**，与课程级 `workEnc` 不同，只能从条目 URL 里取
- `relationId`：作业侧叫 `answerId`；考试侧对应 `testUserRelationId / examRelationId`（见 §3）
- `goTask` 还会追加 `&workListUrl=<encodeURIComponent(location.pathname+search)>`，仅用于返回跳转，不是鉴权。

### 1.4 列表页内嵌的 AJAX：`/mooc2/work/answer-list`

`raw/exam_paper_work_list_doc.html:188-213` 的 `answerList(workId, answerId, enc)`：

```js
$.ajax({ type:"get", url:_HOST_CP2_ + "/mooc2/work/answer-list",
  data:{ courseId, classId, cpi, workId, answerId, enc },
  dataType:"html", success: d => $("#content").html(d) });
```
→ **作答记录弹层是 HTML 片段，不是 JSON**；同样的"HTML over AJAX"模式在后面 `selfTestTopic`、`work/task` 反复出现。

---

## 2. 第二段：试卷加载（作业）

### 2.1 入口

```http
GET https://mooc1.chaoxing.com/mooc-ans/mooc2/work/dowork
    ?courseId=&classId=&cpi=&workId=&answerId=&knowledgeId=&jobid=&standardEnc=<standardEnc>&enc=<workEnc>
GET https://mooc1.chaoxing.com/mooc-ans/mooc2/work/task?courseId&classId&cpi&workId&answerId&enc=<per-work enc>
```
- `dowork` = 旧作答页；`work/task` = 现役详情页（未作答→可作答，已交→只读批阅）。
- 两者都是 **200 + 约 96 KB 的完整 HTML**，题面直接可读，**没有任何 XHR 取题**（历史会话逐请求核对，见 15/35 号报告）。

### 2.2 题目 DOM 契约（"题目 JSON"的真实替代物）

```html
<div class="marBom60 questionLi singleQuesId" id="question215418398" data="215418398" typeName="单选题">
  …题干/选项…
  <input id="answertype215418398" name="answertype215418398" value="1">   <!-- 题型码 -->
  <textarea id="answer215418398" name="answer215418398"></textarea>       <!-- 作答域（简答） -->
</div>
<li id="answerSheet215418398" data="215418398">…</li>                      <!-- 答题卡项 -->
```
字段含义：`data`/`id` 后缀 = qid；`typeName` = 题型中文名；`answertype<qid>` = 题型码（1 单选 / 2 多选 / 3 判断 / 4 简答 / 5 填空 …）；作答域统一 `answer<qid>`。
→ **要"题目 JSON"，只能自己从 DOM 抽**：遍历 `.questionLi`，读 `data`、`typeName`、`answertype<qid>`、选项节点。

### 2.3 考试入口链（本课程实测走完）

```text
① GET /exam-ans/mooc2/exam/exam-list?courseid&clazzid&cpi&ut=s&t&userId&enc2&enc=<examEnc>&openc&stuenc
   → 200 / 34634 B，条目：
     onclick="goTest('267876145',11003752,0,'2026-12-18 23:59:59.0',575475272,false,'91d5f0b76281977c1fd7da0fb4e92e88','0')"
② goTest(courseId, tId, id, endTime, paperId, isRetest, lookpaperEnc, stopExam)
     → toExamNotesAction(tId, id, isRetest)
③ GET /exam-ans/exam/test/examcode/examnotes?courseId&classId&examId=<tId>&cpi
   → 本课程 200 / 2496 B「考试尚未开始　开始时间：2026-12-16 00:00　结束时间：2026-12-18 23:59」
④ （开考后）作答页 GET /exam-ans/exam/test/reVersionTestStartNew?courseId&classId&cpi&examId&tId&id=<answerId>&ut=s&enc&openc
```
参数映射（`raw/stu-exam-list.js:4,80-109`）：`tId`=考试 id（`examId`）、`id`=作答关系 id（未作答为 0）、`paperId`=试卷 id（**只用于看卷 `/exam/lookPaper`，进考场不用**）、`lookpaperEnc` 同理只给看卷。
本课程试卷页实测 **1164 B 提示页**，原因不是权限而是 **未到开考时间** —— 与历史"已交卷 → 无权限"是两种不同的失败面，判读时看正文文案，不看状态码。

### 2.4 列表入口的两套大小写（踩坑点）

- 考试列表：**必须小写** `courseid/clazzid` + `t` + `userId` + `enc2` + `stuenc`；用 `courseId/classId` 或漏 `t/enc2` → **200 / 1170 B「参数传递不正确！」**（本次 5 组变体全撞此墙，最后按 `course-stu.js:279-281` 逐字符拼装才通过）。
- 作业列表：**必须大写 I** `courseId/classId`（与考试相反）。

---

## 3. 第三段：保存答案接口

### 3.1 作业：`POST /mooc-ans/work/addStudentWorkNewWeb`

前端形态：作答页里 `<form id="submitForm" action="/mooc-ans/work/addStudentWorkNewWeb?_classId=…&courseid=…&token=<enc_work>&totalQuestionNum=<32hex>&pyFlag=1&ua=pc&formType=post&saveStatus=1&version=1">`，保存时全量 `serialize()`。

| 位置 | 字段 | 说明 |
|---|---|---|
| query | `_classId`,`courseid`,`token`(=`#enc_work`),`totalQuestionNum`,`wMicroNodeId`,`pyFlag`,`ua=pc`,`formType=post`,`saveStatus=1`,`version` | token 是鉴权核心；`version` 每次 +1 |
| body | `answerwqbid` | **qid 串联串，尾随逗号**（`"215422845,"`），由 JS 从 `#questionIds` 写入；空串 → 后端"保存成功"但不入库 |
| body | `answertype<qid>` | 题型码（与 DOM 一致） |
| body | `answer<qid>` | 答案文本/选项串 |
| body | `tempSave=1` | 暂存；不带即正式提交 |
| 响应成功 | 200 / 39 B `{"msg":"保存成功！","status":true}` | |
| 响应失败 | 200 / 52 B `{"msg":"无效的参数：code-2！","status":false}`（token/workRelationId 非法） | |
| 旁证 | GET 同 URL → 43 B `{"msg":"无效的课程！","status":false}` | 端点只收 POST 表单 |

本课程因无作业条目，**未实际构造该 POST**；以上字段来自历史同源实测（`live/raw/hw_save_answer.json`、15 号 W5、35 号 E6）与本次下载的列表页/作答页 JS 静态推导，二者一致。

### 3.2 考试：`$("#saveUrl").val()`（= `/exam-ans/exam/test/reVersionSubmitTestNew`）

`raw/stu-do-exam.js:255-331` 的 `submitForm(tempSave, isback, callback)`：

```js
$("#tempSave").val(tempSave);
setStuAnswerOfSomeQues();
var param = getParamStr();                       // ?classId=&courseId=&testPaperId=&testUserRelationId=&cpi=&tempSave=
param = param + "&pos=" + getEnc() + "&version=1";
$.ajax({ type:"post", url: $("#saveUrl").val() + param, data: $("#submitTest").serialize(), dataType:"json" });
```
- **URL 由作答页隐藏域 `#saveUrl` 服务端注入**，本账号两门课都取不到（本课程未开考；历史课程已交卷），属唯一 C 级未知。
- 端点族里**实测存在**的是 `POST /exam-ans/exam/test/reVersionSubmitTestNew`：GET → 405；全 0 参数 → 57 B `提交失败：课程不存在`；courseId 合法 → 60 B `提交失败：无权限访问！`（缺 saveUrl 内的 enc/token/作答上下文）。
- 语义：**保存草稿与交卷同一端点，只靠 `tempSave` 区分**（true=暂存，false=交卷），响应 `status` ∈ `error|submitted|forceSubmitted`，成功回 `monitorparam`/`consumeMinutes`。
- 交卷/提交端的完整序列由另一 agent 负责，本文只到"保存"。

### 3.3 CDP 侧的铁律（本次执行的证据）

`live/exam_paper_cdp.mjs`：`Fetch.enable({patterns:[{urlPattern:"*",requestStage:"Request"}]})`，回调里凡 `method ∉ {GET,HEAD,OPTIONS}` 一律：

```js
await c.send('Fetch.failRequest', { requestId, errorReason: 'Aborted' });   // 记录 postData 后立刻掐断
```
- 本次共 abort 1 个 POST（`https://miao.baidu.com/abdr`，签到页埋点），`postData` 已留证但**未发出**；mooc 域内所有 GET 正常放行，页面渲染完整。
- 这条策略保证：任何一次"点保存/交卷"都只能被观测、不能被落库。

---

## 4. 证据清单（全部在 live/ 下）

| 文件 | 内容 |
|---|---|
| `raw/exam_paper_coursehome.html/.json` | 课程主页 38 985 B，6 个隐藏域 + 网络瀑布 |
| `raw/exam_paper_work_list_doc.html` | 作业列表响应体 7 456 B（空态 + answer-list JS） |
| `raw/exam_paper_work_list_probe.html` | 缺 workEnc 的 1 167 B「无权限的操作！」对照组 |
| `raw/exam_paper_exam_list_probe.html` | 考试列表 34 634 B，含 `goTest(...)` 条目 |
| `raw/exam_paper_examnotes.html/.json` | 「考试尚未开始」2 496 B，含姓名/学号/起止时间 |
| `raw/exam_paper_start_probe.html` | `reVersionTestStartNew` 1 164 B 提示页 |
| `raw/stu-exam-list.js` `raw/stu-do-exam.js` | 考试列表/作答页 JS（goTest→examnotes、submitForm/saveUrl） |
| `raw/exam_stu_js.html` | 课程页 `course-stu.js`（作业/考试 URL 拼装） |
| `live/exam_paper.json` | 机读版契约 |
| `live/exam_paper_cdp.mjs` | 采集器（含 POST 全 abort 策略） |

## 5. 未取得 / 需后续（本课程限制）

| 项 | 状态 | 补法 |
|---|---|---|
| 本课程作业条目 | 空（无 workId） | 需一门有作业的课，走 §1.2 → §2.1 |
| 考试作答页 HTML 与 `#saveUrl` | 未开考（2026-12-16 00:00） | 开考后重跑 `exam_paper_cdp.mjs` 同 URL，取 `#saveUrl`/`#testPaperId`/`#testUserRelationId` |
| 题目 JSON | **不存在**（架构性结论） | 只能 DOM 抽取；不要臆造 `getQuestionList` 接口 |
| `#answer-list` 响应体 | 未触发 | 有作业时点"作答记录"即可 |
