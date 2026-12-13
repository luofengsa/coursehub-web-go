证据时间 2026-12-10，uid=<REDACTED_UID> fid=2676

# 35 · 学习通「做题（作业）」全链路协议取证

对象：作业域 `/mooc-ans/`（courseId=266935526 / classId=154264698 / cpi=567514089）与第二、三样本课（266933679/154259584、266910213/154195197）。全部数字为本次真实 HTTP 回执的 status 与 body 字节数；原始报文留在 `docs/chaoxing-research/live/raw/hw35_*`，脚本在 `live/probe35/_hw35b.py ~ _hw35f.py`。全程未做任何写操作（未真提交、未保存草稿、未创建作答记录），仅用明显非法参数观察错误语义。

## 0. 六问速答

| 问题 | 结论 |
|---|---|
| 1) 作业列表与 workEnc 关系 | **三级票链**：课程页 `#workEnc` = 列表查询票；列表每条 `<li data>` 自带 per-work `enc`；task 页内 `#enc` 与该 per-work 票同值。旧报告 14/15 号把某条作业的 per-work 票当成 workEnc 是错的（用它会撞 1167B「无权限的操作！」） |
| 2) doHomeWorkNew 与题目 JSON | `GET /mooc-ans/work/doHomeWorkNew` **端点存在但不可用**：200/886B「温馨提示…[3004]」，追加 `ut=s`/`mooc2=1`/`tId`/`flag=1`/`oldEnc+enc2` 四种变体全同；`POST` → 405/779B。当前前端改用 `/mooc-ans/mooc2/work/task`。**页面没有任何题目 JSON 变量**（只有 `var imgList`），题目是服务端渲染的 DOM：`div.questionLi[typeName][data=qid]` + `input#answertype<qid>` + 作答控件 `#answer<qid>` |
| 3) 题型结构与 answer 编码 | 实测只出现 type 4（简答，`textarea#answer<qid>` 富文本 HTML）。同页 JS 的类型分支给出 0/1/2/3/9/10/11/13/14/15/17/19/24/26 的编码规则（见 §2.3）；考试复盘页实证单选值 `B/C/A`、判断值 `错` |
| 4) 16 个隐藏域 | 逐个含义见表 §2.1。特别注意 `totalQuestionNum=2d5974984018f63717f37e62700cb7d7` **不是题量，是 32 位十六进制校验串** |
| 5) 提交成功回执前置条件 | `{"msg":"保存成功！","status":true}` 是**同一端点**的通用成功回执（暂存与提交共用）；前置：`token`(=`enc_work`) 与页面一致 + `workRelationId/workAnswerId` 与列表票一致 + 16 域齐全 + `validate` 返回 `{"status":3}` + 由 `#submitForm` 序列化（浏览器侧还要求 `saveLock/submitLock=false`）。token 由服务端渲染进 form action 与 `#enc_work`，同页同会话常量，需每次重新拉 task 页刷新 |
| 6) 批阅/得分查询 | `GET /mooc-ans/mooc2/work/answer-list?...`（200/981B，表格列「作业重做次数/提交时间/分数/操作」，已完成 100.0、待批阅 0.0）→ `GET /mooc2/work/view?...&selectTimes=N`（200/46364B，`div.mark_score` =「100 分」） |

## 1. 全链路时序（实测可复现路径）

```
① 课程入口  GET /visit/stucoursemiddle?courseid&clazzid&cpi&ismooc2=1&v=2
              → 302/200 落到 mooc2-ans /mycourse/stu?...&enc=<课程enc>      [200/150636B]
              → 从 DOM 取 8 张票：enc / oldenc / enc2 / workEnc / examEnc / openc / bbsid / showAIEnc
② 作业列表  GET /mooc-ans/mooc2/work/list?courseId&classId&cpi&ut=s&enc=<workEnc>
              → 200/20884B，10 条 <li data="...task?...workId&answerId&enc=...">  [每条 1 张 per-work 票]
③ 拉题      GET /mooc-ans/mooc2/work/task?courseId&classId&cpi&workId&answerId&enc=<per-work enc>
              → 200/46364B~97614B，题目 DOM + 16 隐藏域 + #submitForm        [title=作业作答/作业详情]
   （旧入口 /mooc-ans/mooc2/work/dowork?...&standardEnc=<standardEnc> 返回同尺寸同结构 200/96732B；
     /mooc-ans/work/doHomeWorkNew 已被 [3004] 门禁挡住）
④ 作答      前端只改 DOM：#answer<qid>（简答=textarea/UE 富文本）+ #answertype<qid>=4
             暂存：saveWork() → #questionIds=answerwqbid 填 "<qid>," → #pyFlag=1 → POST 同 action
⑤ 提交      submitValidate() → GET /mooc-ans/work/validate → status=3 → ready2Submit()
             → confirmSubmitWork() → 同一 action + &ua=pc&formType=post&saveStatus=1&version=1
⑥ 结果      GET /mooc-ans/mooc2/work/answer-list?...  → 分数列
             GET /mooc2/work/view?...&selectTimes=N    → mark_score「100 分」
             提交成功后 JS 跳 /mooc-ans/mooc2/work/prompt?...（并由 data.stuStatus==5 决定是否提示"再做一次"）
```

## 2. 端点表

| # | 方法 | 端点 | 必需参数 | 实测回执 | 作用 |
|---|---|---|---|---|---|
| E1 | GET | `/visit/stucoursemiddle` | courseid, clazzid, cpi, ismooc2=1, v=2 | 200 / 150636B → 落 `mooc2-ans/mycourse/stu?...enc=5941a1a7…` | 取全量票（含 workEnc） |
| E2 | GET | `/mooc-ans/mooc2/work/list` | courseId, classId, cpi, ut=s, **enc=workEnc** | 200 / 20884B / 10 条 | 作业列表（含 per-work enc） |
| E2b | GET | 同上（缺 enc） | — | 200 / **1167B**「无权限的操作！」 | 缺票对照 |
| E2c | GET | 同上 + status | status=1 / 2 / 0 | 200 / 10017B(2条) / 18599B(8条) / 20884B(10条) | 状态过滤：1=未完成(未交)，2=已完成(含待批阅)，0/省略=全部 |
| E3 | GET | `/mooc-ans/mooc2/work/task` | courseId, classId, cpi, workId, answerId, **enc=per-work** | 200 / 96732B(未交 answerId=0)、46364B(已完成)、45831B(待批阅)、97196B/96782B/97614B/95527B(其他课 4 例) | 拉题+作答页（唯一可用入口） |
| E4 | GET | `/mooc-ans/mooc2/work/dowork` | 同上 + **standardEnc** | 200 / 96732B（与 E3 同构） | 旧作答页，仍可用 |
| E5 | GET | `/mooc-ans/work/doHomeWorkNew` | courseId, classId, cpi, workId, answerId, enc, ut, knowledgeId, jobid, standardEnc | 200 / **886B**「您长时间没有操作，或没有此页面访问权限…[3004]」；无参 200/925B「无效的课程！」；POST **405** / 779B | 历史作答入口，现被会话门禁挡住 |
| E6 | POST | `/mooc-ans/work/addStudentWorkNewWeb` | query: _classId, courseid, **token=enc_work**, **totalQuestionNum=32hex**, wMicroNodeId + `&ua&formType&saveStatus=1&version=1`；body: 16 域 | 非法 token → 200 / **52B** `{"msg":"无效的参数：code-2！","status":false}`；非法 workRelationId(99999999) → 同 52B；GET 同 URL → 200 / **43B** `{"msg":"无效的课程！","status":false}` | 保存草稿 / 提交作业（同一端点） |
| E7 | GET | `/mooc-ans/work/validate` | courseId, classId, cpi | 200 / **12B** `{"status":3}` | 提交前风控：1=账号异常，2=弹验证码，3=可直接提交 |
| E8 | GET | `/mooc-ans/mooc2/work/answer-list` | courseId, classId, cpi, workId, answerId, enc | 200 / **981B**（已完成：第1次 11-30 11:34 **100.0** 查看）；200 / **979B**（待批阅：第1次 12-07 10:40 **0.0**） | 作答次数+分数列表 |
| E9 | GET | `/mooc2/work/view` | courseId, classId, cpi, workId, answerId, enc, **selectTimes=N**（0 基） | 200 / 46364B，title「作业详情」，`div.mark_score`=「100 分」 | 单次作答详情/批阅结果 |
| E10 | GET | `/mooc-ans/mooc2/work/prompt` | courseId, classId, cpi, workId, answerId, enc | 仅 JS 引用（doStep），未实测 | 提交完成提示页 |

补充：列表页/AI 入口等非作业域端点（`/mooc-ans/mooc2/work/answerList` 之类猜测路径）**未做盲扫**，避免无谓请求触发风控。

## 3. 参数表

### 3.1 提交表单 16 个隐藏域（逐条含义，取自 hw35_task_59390542.html L706–L732）

| 序 | name | 实测值 | 含义 / 来源 | 缺失或错值的后果 |
|---|---|---|---|---|
| 1 | `courseId` | 266935526 | 课程号，与页面 URL 同源 | 52B code-2 或 43B「无效的课程！」 |
| 2 | `classId` | 154264698 | 教学班号 | 同上 |
| 3 | `knowledgeid` | 0 | 知识点 id；普通作业恒 0，章节作业填章节节点 | 一般可空但会被 code-2 拦截（实测缺字段 52B） |
| 4 | `cpi` | 567514089 | 学校/平台实例号，全程恒定 | 同上 |
| 5 | `workRelationId` | 59390542 | **作业 id（←URL 的 workId）** | 传 99999999 → 52B code-2（服务端做归属校验，不新建记录） |
| 6 | `workAnswerId` | 55823840 | **作答记录 id（←列表 answerId）**；未交时列表给 0，打开 task 页后服务端回填真实 id | 与 workId 不匹配 → code-2 |
| 7 | `jobid` | 空 | 分组/协作作业的任务 id；个人作业恒空 | 空合法 |
| 8 | `standardEnc` | d175f6b8e8c6fa6321701d65a77180bb | 作业标准票（服务端按 work+班级派生）；dowork 旧入口必须显式带它 | 缺失时旧入口不可用 |
| 9 | `enc_work` | ac2fa1ca62621b3db1918f308f596602 | **提交 token**，与 form action 的 `token=` **同值**；每次拉 task 页由服务端重新下发 | 任意替换 → 52B code-2 |
| 10 | `totalQuestionNum` | 2d5974984018f63717f37e62700cb7d7 | **名为"题目总数"，实为 32 位十六进制校验串**（题量 2 不体现在此）；action query 内重复出现 | 缺失/改值 → code-2 |
| 11 | `pyFlag` | ""（提交）/ "1"（暂存） | 暂存标记：`saveWork()` 置 1；`submitValidate()` 无参 → 置空 → 走"提交"语义；同时被拼到 action query | 语义切换点，见 §3.4 |
| 12 | `answerwqbid` | "215422845," | 题目 id 串联串（**尾随逗号**），由 JS 从 `#questionIds` 写入；保存前按此串逐题 `syncAnswer(id,type)` | 空串 → 后端认为无题可存 |
| 13 | `mooc2` | 1 | 新版页面标记，恒 1 | 应为 1 |
| 14 | `randomOptions` | false | 选项乱序标记（教师端开关），true 时按 `matchEnc` 还原 | false 合法 |
| 15 | `workTimesEnc` | 空 | **重做次数票**（第 N 次重做才有值，JS `$("#workTimesEnc").val(enc)` 赋值） | 首做为空合法 |
| 16 | `answertype<qid>` | answertype215422845=4 | **逐题类型码**（每题一个隐藏域，name 动态拼接） | 缺失 → 类型判定失败 |

同页还有 12 个**不带 name** 的辅助隐藏域（不进 serialize，仅供 JS/上传 SDK）：`workObj=false`、`uploadTimeStamp=1796911142130`、`userId=<REDACTED_UID>`、`uploadUid=<REDACTED_UID>`、`uploadEnc=efe4ae7e78f26a110698b2c5e1baeb7f`、`uploadtype=work`、`creatorId=567514089`、`enc=38b027c71bc2feb09cee8bf4248dceb8`(per-work 票)、`matchEnc=2600def688dac3addd699e24b46d29c7`、`submitStep=1`、`cfid=2676`、`totalQuestionNum`(与 #10 同)。

### 3.2 form action 的 query 参数（与 body 双写）

```
POST /mooc-ans/work/addStudentWorkNewWeb
     ?_classId=154264698            # 注意：下划线开头，与 body 的 classId 并存
     &courseid=266935526            # 注意：全小写，与 body 的 courseId 并存
     &token=ac2fa1ca62621b3db1918f308f596602      # = 隐藏域 enc_work
     &totalQuestionNum=2d5974984018f63717f37e62700cb7d7
     &wMicroNodeId=                 # 微节点（小程序/微服务场景），个人作业为空
     &ua=pc&formType=post&saveStatus=1&version=1   # JS saveAnswer() 追加
     &pyFlag=1                      # 仅暂存分支追加
```

### 3.3 三级票链与答题字段编码

| 层级 | 字段 | 取值样例 | 用于 |
|---|---|---|---|
| L1 | `#workEnc`（课程页） | d267bd6c37925bb6b41d7489731c0d7a | 仅 `work/list` 的 `enc` |
| L2 | 列表 `<li data>` 内的 `enc` | 38b027c71bc2feb09cee8bf4248dceb8 | `work/task`、`dowork`、`answer-list`、`work/view` |
| L3 | 页内 `#enc_work`（=action token） | ac2fa1ca62621b3db1918f308f596602 | `addStudentWorkNewWeb` 鉴权 |

答题控件编码（`#answer<qid>` 为统一写回点，`loadEditorAnswerd(qid,type)` 做非空校验）：

| type | 名称 | DOM / 取值编码 | 证据 |
|---|---|---|---|
| 4 | 简答 | `textarea#answer<qid>`，UE 富文本 HTML（含 `<p>`/`<img>`），服务端按 HTML 存 | 实测 4 份作业全部 typeName="简答题"、answertype=4 |
| 0 / 1 | 单选 / 多选 | `input type=radio/checkbox name=answer<qid>`，值域 = 选项字母 `A/B/C/D`；多选逗号串联（服务端梳理值 `answerArr`） | 类型分支 L1995–L1997；考试复盘页「正确答案: B/C/A」 |
| 2 / 9 / 10 | 填空 | `input[name=tiankongsize<qid>]` 给空数 N，逐空 `answerEditor<qid><n>`；总取值写回 `#answer<qid>` | L1952–L1961 |
| 3 | 判断 | `#answer<qid>` 值域为中文 `对/错` | 考试复盘页「正确答案: 错」 |
| 11 | 连线 | `JSON.stringify([{name,content},…])`，按 name 数值升序 | `setConnLineAnswer()` L1238–L1259 |
| 13 | 排序 | `.sortSelect<qid>` 依次 `value` 直接拼接成字符串 | `setSortAnswer()` L1261–L1270 |
| 14 | 完形/选词 | `JSON.stringify([{itemId:{answer:""}}])` | `setClozeTextAnswer()` L1323–L1338 |
| 15 / 19 | 阅读理解 | 逐小题再按 0/1/2/3 嵌套取值，外层 item 由 `.readingItem<qid>` 驱动 | 校验分支 L1989–L2004 |
| 17 | 特殊题 | 跳过字数校验（`continue`），仍以 `#answer<qid>` 承载 | L1504–L1506 |
| 24 | 选词填空 | 拖拽 `.fillBlanksChoose`，`data-qid`/`data-choose-name`，落空后写回 `#answer<qid>` | `fill-in-blank.js`（200/6093B） |
| 26 | 作文/写作 | `#answer<qid>` 富文本 + 教师字数上下限（`wordminnum/wordmaxnum`，属性） | L1482–L1502 |

### 3.4 暂存 vs 提交（同一端点、字段级差）

| 维度 | 暂存 `saveWork()` | 提交 `confirmSubmitWork()` |
|---|---|---|
| 前置 | 无 validate | 先 `GET /work/validate`，必须 `{"status":3}` |
| pyFlag | 显式 `"1"`（body + query 都带） | 空串（`submitValidate()` 无参调用导致） |
| 追加 query | `&ua=pc&formType=post&saveStatus=1&version=1` | `&ua=pc&formType=post&saveStatus=1&version=1`（`version()` 在有 version 时自增） |
| 锁 | `saveLock` | `submitLock` |
| 成功处理 | toast「保存成功！完成后请及时提交作业！」 | `data.status` → `data.stuStatus==5` 弹"再做一次"（`data.backUrl`）→ `submitStep` → `/mooc-ans/mooc2/work/prompt?...` |

### 3.5 拉题 / 结果查询参数

| 场景 | 参数集 |
|---|---|
| 拉题 | courseId, classId, cpi, workId, answerId（未交填 0，服务端回填）, enc |
| 旧作答 | 上述 + standardEnc（+ ut=s, knowledgeId, jobid） |
| 列表过滤 | status（1 未完成 / 2 已完成 / 0或省略 全部） |
| 分数列表 | courseId, classId, cpi, workId, answerId, enc |
| 单次详情 | 上述 + selectTimes（0 基，第 N 次 = N-1） |

## 4. 实测回执

统一请求头：`User-Agent: Chrome/131`、`Cookie: <cookie.txt 单行>`、表单 `Content-Type: application/x-www-form-urlencoded`、每请求间隔 2.0s。

**R1 课程票（200 / 150636B）** — 落点与 8 张票：
```
final: https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu?courseid=266935526&clazzid=154264698&cpi=567514089&enc=5941a1a78870b1bb66e24eada3923257&t=1796911200353&pageHeader=-1&v=2&hideHead=0
enc=5941a1a78870b1bb66e24eada3923257  oldenc=3892f45ab780066e965526a87d4d9421  enc2=3dc47bf62aef92221a0e28cdbfce69b1
workEnc=d267bd6c37925bb6b41d7489731c0d7a  examEnc=2424e48ba3ac8dcd245b89fc62da67fb
openc=eb92e7239b9888ada6f07020071c7505   bbsid=d128145503d9350501d861b41dac8d8a  showAIEnc=8514df2ccf4c34409f339c6aa50f7b02
```

**R2 作业列表（200 / 20884B / 10 条；status 分布 未交2 / 待批阅7 / 已完成1+1）**
```
<li onclick="goTask(this);" data=".../mooc-ans/mooc2/work/task?courseId=266935526&classId=154264698&cpi=567514089
     &workId=59390542&answerId=55823840&enc=38b027c71bc2feb09cee8bf4248dceb8" ... aria-label="任务8-2、任务8-4 ; 未交"
59253177/55798665/19c04c9c69d336373a489495c75fe916   待批阅  任务7-3 使用PPP封装实现授权接入广域网
59006430/55751956/de32a48b0dfb76603ee7030381371f0b   已完成  无线网络
```
缺票对照：`work/list?...&ut=s`（无 enc）→ **200 / 1167B**，正文 `<p>无权限的操作！</p>`。

**R3 拉题（200 / 96732B，answerId=0 未交态）** — 16 域就在开表单处：
```
L706 <form action="/mooc-ans/work/addStudentWorkNewWeb?_classId=154264698&courseid=266935526
        &token=ac2fa1ca62621b3db1918f308f596602&totalQuestionNum=2d5974984018f63717f37e62700cb7d7
        &wMicroNodeId=" method="post" id="submitForm" name="submit…
L712 <input type="hidden" id="workId"      name="workRelationId" value="59390542" />
L713 <input type="hidden" id="answerId"    name="workAnswerId"   value="55823840"/>
L727 <input type="hidden" id="enc"         value="38b027c71bc2feb09cee8bf4248dceb8" />
L738 <div class="padBom50 questionLi fontLabel singleQuesId" typeName="简答题" id="question215422845" data="215422845" …>
L744 <input type="hidden" id="answertype215422845" name="answertype215422845" value="4" />
L751 <textarea id="answer215422845" name="answer215422845">&#33258;&#21160;&#21270;&#23454;&#27979;&#33695;&#31295;…</textarea>
```
题目数据变量：**不存在**。全文只有 `var imgList`（图片预览）与逐题内联脚本 `var qtype="4"`；题目文本、题型、分值都在 DOM（`h2.type_tit` 写 "一. 简答题（共1题，100分）"）。rollback：`var answerArr/answerObj` 只是作答序列化中间量，非题目源。

**R4 doHomeWorkNew 门禁（4 组变体全同）**
```
GET  ?courseId&classId&cpi&workId=59390542&answerId=0                       → 200 / 886B  <title>温馨提示</title>
GET  同上 +&enc=<workEnc>                                                 → 200 / 886B  同
GET  同上 +&enc&ut=s&knowledgeId=&jobid=&standardEnc=                     → 200 / 886B  同
GET  同上 +&ut=s&mooc2=1&tId=0 / +&flag=1&newMooc=true / +&oldEnc&enc2    → 200 / 886B  同
POST 同 URL                                                               → 405 / 779B
正文关键行：<p class="font_top">您长时间没有操作，或没有此页面访问权限，请尝试重新进入课程[3004]</p>
无参 GET                                                                   → 200 / 925B  「无效的课程！」
```

**R5 非法提交探针（未产生任何写入）**
```
POST /mooc-ans/work/addStudentWorkNewWeb?_classId=154264698&courseid=266935526
     &token=deadbeefdeadbeefdeadbeefdeadbeef&totalQuestionNum=2d5974984018f63717f37e62700cb7d7
     &wMicroNodeId=&ua=pc&formType=post&saveStatus=1&version=1
body: courseId=266935526&classId=154264698&cpi=567514089&workRelationId=59390542&workAnswerId=55823840
      &answerwqbid=215422845,&answertype215422845=4&answer215422845=x&tempSave=1
→ 200 / 52B  {"msg":"无效的参数：code-2！","status":false}

同 action、token 正确、workRelationId=99999999
→ 200 / 52B  {"msg":"无效的参数：code-2！","status":false}     # 归属校验先于写入

GET 同 action → 200 / 43B  {"msg":"无效的课程！","status":false}
```
→ 说明：`code-2` 是统一鉴权失败码（token/归属/字段集任一不符都归到它），**不能**用它区分是哪一项校验失败；`tempSave=1` 是旧版参数，当前页面已改用 `pyFlag`+`saveStatus`。

**R6 风控前置（200 / 12B）**
```
GET /mooc-ans/work/validate?courseId=266935526&classId=154264698&cpi=567514089
→ {"status":3}      # 1=账号异常需重登，2=需弹验证码（ready2Submit 前），3=直接可提交
```

**R7 得分/批阅（两条路径，互证）**
```
GET /mooc-ans/mooc2/work/answer-list?...&workId=59006430&answerId=55751956&enc=de32a48b…   → 200 / 981B
  <div class="td_num">第1次</div><div class="td_time">11-30 11:34</div>
  <div class="td_fraction td_fraction_14">100.0</div><a onclick="showAnswer(0);">查看</a>
  function showAnswer(times){ var url = _HOST_CP2_ + "/mooc2/work/view?courseId=266935526&classId=154264698
        &cpi=567514089&workId=59006430&answerId=55751956&enc=de32a48b0dfb76603ee7030381371f0b&selectTimes=" + times; }

待批阅同端点 → 200 / 979B：第1次 12-07 10:40 「0.0」（未批阅给 0.0，不是空）

GET /mooc2/work/view?...&selectTimes=1 → 200 / 46364B，<title>作业详情</title>
  <div class="mark_score">100 分</div>      # 已完成作业 task 页同样位置也是「100 分」
  待批阅 59253177 的 task 页 → 200 / 45831B，mark_score 为空串
```

**R8 多题型抽样（4 个作业，均为纯简答 → 题型缺口）**
```
266910213/59396205 answerId=55968850 → 200/97196B  typeNames=["简答题"] answertype=405585192:4 qid=405585192
266910213/59054757 answerId=55905457 → 200/96782B  同  qid=405792599
266910213/58898034 answerId=55878282 → 200/97614B  同  qid=405585190
266933679/58972134 answerId=55965556 → 200/95527B  同  qid=406461044
radio=0 checkbox=0 textinput=1 textarea=1 → 控件维度也印证"只有简答"
```

**R9 列表状态过滤（同一 workEnc）**
```
&status=1 → 200 / 10017B  aria-label 首项「未完成」，2 条（任务8-2、任务8-4 / 任务5-2 配置静态路由）
&status=2 → 200 / 18599B  首项「已完成」，8 条（待批阅7 + 已完成1）
&status=0 或省略 → 200 / 20884B  10 条；列表正文仅出现一次"批阅"字样（状态标签），无平均分
```

## 5. 未闭合边界

1. **提交成功回执未由本次取证独立复现**：`{"msg":"保存成功！","status":true}`（39B）来自 14/15 号报告的既有实测；本次只用非法参数把失败分支钉死（52B code-2 / 43B 无效的课程）。真提交与草稿保存都需要有效 token + 有效 workRelationId，一旦发出即为写操作，按任务约束未执行。**因此"成功回执"与"提交"的字段级差异仍属推断**，推断依据是前端 `pyFlag`/`saveStatus`/`version` 的赋值分支。
2. **`doHomeWorkNew` 的 [3004] 门禁成因未拆开**：四种参数变体（ut/mooc2/tId、flag/newMooc、oldEnc+enc2、standardEnc+jobid）全部 886B。可能与旧版 `tId` 校验、`cpi` 会话绑定或该接口只对特定端（App/小程序、`ua=app`）放行有关；未尝试伪造 `ua=app` 或切移动端 UA（避免只改 UA 造成的无效请求堆积）。
3. **选择题/判断/填空在作业域没有实样**：本账号 3 门课 18 份作业全为 type 4。§3.3 中 0/1/2/3/9/10/11/13/14/15/17/19/24/26 的编码来自作业页 JS 的校验分支 + 考试复盘页的正确答案取值（`B/C/A`、`错`），未在作业域取得 `radio name=answer<qid>` 的真实 HTML。**单选/多选的具体 value 形态（字母 vs 序号）与多选分隔符（逗号 vs 无分隔）属未验证推断**。
4. **批阅评语/教师批阅时间未观测**：已完成的 100 分作业在 `work/view` 与 task 页都只有 `mark_score`，全文无「评语/教师批阅/批阅时间」字样（`has_pingyu=[]`）。评语可能存在 `mark_score` 的同级兄弟节点或需另一端点（如教师域），未继续探测。
5. **token 轮换规律未定量**：本次同会话内 `ac2fa1ca…` 恒稳（跨 5 次请求），但未隔时长/换 UA 复测；不能断言"每次刷新必换"或"会话级恒定"。
6. **`totalQuestionNum` 语义**：实测值 32 位十六进制，与题量 2 无关；其与 `workId` 的派生算法（是否 md5(workId+salt)）未逆推。
7. **重做（`workTimesEnc`/`selectTimes`）分支未跑通**：当前所有作业均"第1次"，`workTimesEnc` 恒空；重做时的票与 `answer-list` 多行结构未取到实样。
8. **风控未触发**：本次 30+ 请求、2s 间隔，未出现 202/403【9010/9011】；单账号安全阈值、连续请求上限、以及 403 拦截页（2382B/9s 退避）的触发边界仍按 15 号报告的旧观测，本次未复现。

## 6. 抓取实现要点（可直接落地的约束）

- 每次会话先走 R1 取 `workEnc`；**列表、拉题、得分必须用各自层级的票**，串层一律 1167B「无权限的操作！」。
- `answerId`：未交作业列表给 0，必须先用 `work/task?answerId=0` 打开一次拿到服务端回填的真实 answerId，再用于提交与查分（否则 workAnswerId 不匹配 → code-2）。
- 提交前必须 `GET /work/validate` 且 `status==3`；返回 2 时前端会弹验证码，程序侧应停手而不是重试。
- 提交体 = `#submitForm` 全量 serialize（16 域，含逐题 `answertype<qid>` 与 `answerwqbid` 尾逗号串），query 必须同时带 token/totalQuestionNum/_classId/courseid 与 `ua&formType&saveStatus&version`；暂存额外 `pyFlag=1`。
- 得分读取有两条等价路径：`answer-list`（轻，12 字段表格）与 `work/view?selectTimes=N`（重，46KB 全详情）；批量统计优先前者。
