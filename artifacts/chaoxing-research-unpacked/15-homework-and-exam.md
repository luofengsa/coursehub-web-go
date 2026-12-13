# 15 · 作业与考试全链路接口实测（Homework & Exam）

> 实测账号：fid=2676 / _uid=<REDACTED_UID>（Cookie 见 `live/cookie.txt`）
> 实测时间：2026-12-10
> 状态码与字节数全部为**真实响应**；证据分级：**A**=实测拿到真实数据页/JSON，**B**=实测拿到错误页/边界响应 + JS 静态佐证，**C**=仅静态 JS/页面推断。
> 可复跑脚本：`live/_hw2.py`、`_hw4.py`…`_hw21.py`；原始响应：`live/raw/*`；结构化证据：`live/hw_exam_evidence_work.json`、`live/hw_exam_evidence_exam.json`、`live/hw_exam_scan.json`。

---

## 0. 结论速览（TL;DR）

| 主题 | 结论 |
|---|---|
| 两个子系统 | 作业 = `/mooc-ans/...`（mooc1.chaoxing.com）；考试 = `/exam-ans/...`（mooc1.chaoxing.com） |
| 作业参数形态 | `courseId / classId / cpi / enc=<workEnc>`（**驼峰**） |
| 考试参数形态 | `courseid / clazzid / cpi / enc=<examEnc>`（**全小写**，写成 courseId 直接 1170B 报错） |
| 响应形态 | 列表/详情/作答页 = HTML（服务端渲染，无 JSON 列表接口）；提交/风控/交卷 = 窄 JSON |
| 令牌链 | 列表 `enc=workEnc` → 任务页下发 `answerId/standardEnc/enc_work` → 提交表单 `token=enc_work` |
| 考试令牌链 | 列表 `enc=examEnc` → 回执/试卷页 `answerId(testUserRelationId)+examRelationId(testPaperId)` |
| 考试页必须过网关 | `/exam-ans/mycourse/transfer?...&refer=<urlencode(目标)>` 否则 `869B + [3004]` 温馨提示 |
| 写入接口 | 作业提交 = `POST /mooc-ans/work/addStudentWorkNewWeb`（表单序列化，**实测成功**）；考试交卷 = `POST /exam-ans/exam/test/reVersionSubmitTestNew`（实测端点存在但未持有考试上下文→ error） |
| 风控 | `GET /mooc-ans/work/validate` 三态；`GET /mooc-ans/work/verify/code` 图形码；高频请求触发 **403 + 2382B** 拦截页 |

---

## 1. 实测环境与公共约定

```text
Host          : https://mooc1.chaoxing.com
Cookie        : fid, _uid, _d, UID, vc3, uf, JSESSIONID, p_auth_token, xxtenc, DSSTASH_LOG, source, spaceFid
UA            : Chrome/131 (桌面)
Referer(作业)  : https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu?courseid=&clazzid=&cpi=&enc=<课程enc>
Referer(考试)  : 同上 / 或考试列表页
```

实测中观察到的两条**工程级注意事项**：

1. **限流/风控**：连续快速请求 `/mooc-ans/mooc2/work/task` 会返回 `403` + 2382B 拦截页（HTML，非 JSON）。同一 URL 静置 9s 后重试即恢复 200。客户端必须实现**403 退避重试**（建议 4s 起、指数递增、最多 4 次）。
2. **Referer 不是硬性校验，但早期一次 1167B「无权限的操作！」** 是在缺少 `ut=s` 组合时出现；加上 Referer + 完整参数后稳定 20884B。为稳妥起见统一携带课程页 Referer。

---

## 2. 作业域接口清单（`/mooc-ans/`）

| # | 方法 | 路径 | 关键参数 | 实测 | 证据 |
|---|---|---|---|---|---|
| W1 | GET/POST | `/mooc-ans/mooc2/work/list` | `courseId, classId, cpi, ut=s, enc=<workEnc>` | **200 / 20884B**，10 条作业 | A |
| W1f | GET | `/mooc-ans/mooc2/work/list` | +`status=0/1/2` | 20884B / **10017B(2条)** / **18599B(8条)** | A |
| W2 | GET | `/mooc-ans/mooc2/work/task` | `courseId, classId, cpi, workId, answerId, enc=<workEnc>` | **200 / 96739B**（未交，直接渲染作答表单，下发 `answerId`） | A |
| W2b | GET | 同上（已交作业） | 同上，answerId=已存在 | **200 / 64468B**，`<title>作业详情</title>`，含「继续作答」跳 dowork | A |
| W3 | GET | `/mooc-ans/mooc2/work/dowork` | `courseId, classId, cpi, workId, answerId, knowledgeId=&jobid=&standardEnc=<standardEnc>&enc=<workEnc>` | **200 / 96739B**，3 处 questionLi，`textarea#answer215422845` | A |
| W4 | GET | `/mooc2/work/answer-list` | `courseId, classId, cpi, workId, answerId, enc` | **200 / 431B**：`没有作答记录...`（作答记录弹层 HTML 片段） | A |
| W5 | POST | `/mooc-ans/work/addStudentWorkNewWeb` | query: `_classId, courseid, token=<enc_work>, totalQuestionNum, wMicroNodeId=`；body: 表单全字段 | **200 / 39B** `{"msg":"保存成功！","status":true}` | A |
| W6 | GET | `/mooc-ans/work/validate` | `courseId, classId, cpi` | **200 / 12B** `{"status":3}`（3=可直接提交） | A |
| W7 | GET | `/mooc-ans/work/verify/code` | `courseId, classId, cpi, workId, answerId, inputCode` | 403/2382B（被风控页拦截，端点存在性 B 级） | B |

### 2.1 W1 作业列表：字段与分页

- **分页不存在**：对 `page/pageNum/currPage/pageIndex/currentPage/pageNo=2` 全部返回同一份 20884B；`p=2` 直接 404(766B)。列表**一次性全量返回**（该课 10 条）。
- **状态筛选**：`/mooc-ans/mooc2/work/list?...&status=N`，N∈{0,1,2}；实测 **status=0 → 10 条（20884B）、status=1 → 2 条（10017B，未交）、status=2 → 8 条（18599B，待批阅 7 + 已完成 1）**，与页面统计一致。
  > 实测口径：`aria-label="<标题> ; <状态>"` 统计 = `{'待批阅': 7, '未交': 2, '已完成': 1}`；`goTask(this)` 出现 20 次 = 10 条 × (onclick+onkeydown)。
- **列表项结构（可直接正则/scraper 抽取）**：

```html
<li onclick="goTask(this);"
    data="https://mooc1.chaoxing.com/mooc-ans/mooc2/work/task?courseId=266935526&classId=154264698&cpi=567514089&workId=59390542&answerId=0&enc=38b027c71bc2feb09cee8bf4248dceb8"
    aria-label="任务8-2、任务8-4 ; 未交" role="link" tabindex="0">
  <div class="tag work-icon icon-zy"></div>
  <div class="right-content">
    <p class="overHidden2 fl">任务8-2、任务8-4</p>
    <p class="status fl">未交</p>
  </div>
  <div class="time notOver">剩余107小时50分钟</div>
</li>
```

| 字段 | 来源 | 说明 |
|---|---|---|
| 标题 | `p.overHidden2` / `aria-label` 前半 | 去空白 |
| 状态 | `p.status` | `未交`/`待批阅`/`已完成` |
| 详情跳转 | `li[data]` | **自带 answerId 与 per-work enc**（未交时 answerId=0） |
| 剩余时间 | `div.time` 文本 | 「剩余X小时Y分钟」，无结构化字段 |
| 已交/成绩 | 列表页**不含分数** | 分数需进 task/dowork 详情页 |

### 2.2 W2/W3 作业详情 → 作答页：令牌链

打开 `/mooc2/work/task?...&workId=59390542&answerId=0&enc=<workEnc>` 即**创建/绑定作答记录**，页面 16 个隐藏域（实测）：

```text
courseId=266935526   classId=154264698   cpi=567514089   knowledgeid=0
workRelationId=59390542   workAnswerId=55823840(=answerId)   jobid=""
standardEnc=d175f6b8e8c6fa6321701d65a77180bb   enc_work=ac2fa1ca62621b3db1918f308f596602
totalQuestionNum=2d5974984018f63717f37e62700cb7d7   pyFlag   answerwqbid
mooc2=1   randomOptions=false   workTimesEnc=""   answertype215422845=4
```

提交表单（未交作业的 task 页 = 作答页，96739B 与 dowork 同尺寸）：

```html
<form id="submitForm" method="post"
      action="/mooc-ans/work/addStudentWorkNewWeb?_classId=154264698&courseid=266935526
              &token=ac2fa1ca62621b3db1918f308f596602
              &totalQuestionNum=2d5974984018f63717f37e62700cb7d7&wMicroNodeId=">
```

> **`token` 就是 `enc_work`**（同一字符串），而 `enc_work` 又来自列表 `enc=workEnc` 派生。即：`workEnc → 页面 enc_work → 表单 token`。
> `dowork` 额外需要 `standardEnc`（task 页下发），缺失时 1149B「作答状态异常！」。

题目块结构：

```html
<h2 class="type_tit">一. 简答题（共1题，100分）</h2>
<div class="padBom50 questionLi fontLabel singleQuesId" typeName="简答题"
     id="question215422845" data="215422845">
  <input type="hidden" id="answertype215422845" name="answertype215422845" value="4"/>
  <textarea id="answer215422845" name="answer215422845"></textarea>
</div>
```

`answertype` 实测编码：`4`=简答；考试试卷侧 `initAssistant(..., '0','单选题')`、`'3','判断题'` ⇒ `0`=单选、`3`=判断（其余未观测，按 `C` 级处理）。

### 2.2b 已交/待批阅作业详情（含批阅字段）

`GET /mooc-ans/mooc2/work/task?...&workId=59253177&answerId=55798665&enc=...` → **200 / 44941B**（`raw/hw_task_59253177.html`，状态「待批阅」）：

```html
<div class="fanyaMarking TiMu" id="fanyaMarking">        <!-- 题目容器 -->
  <h2 class="mark_title">任务7-3 使用PPP封装实现授权接入广域网</h2>
  <div class="marBom60 questionLi singleQuesId" id="question215418398" data="215418398">
    <h3 class="mark_name colorDeep">1. <span class="colorShallow">(简答题)</span>
        <span class="qtContent workTextWrap">题干…</span></h3>
    <dt class="positionStyle"><i class="fontWeight">我的答案：</i>
      <div class="mark_score">…</div>                 <!-- 得分 -->
      <dd class="textwrap stuAnswerContent reserve-newline">               <!-- 学生作答 -->
        <p><img class="ans-ued-img" src="https://p.ananas.chaoxing.com/star4/<hash>/origin.png"/></p>
      </dd>
    </dt>
  </div>
</div>
```

| 字段 | 选择器 | 说明 |
|---|---|---|
| 作业标题 | `h2.mark_title` | 详情页标题（列表标题一致） |
| 题号/类型 | `span.colorShallow` | 如 `(简答题)`，无分值 |
| 题干 | `span.qtContent` | 富文本，含图片 `375_1024 → origin` 替换逻辑 |
| 学生作答 | `.stuAnswerContent` | 富文本 + 图片答案（`p.ananas.chaoxing.com/star4/<hash>/origin.png`） |
| 得分 | `div.mark_score` | 未批阅时为空；已批阅才填 |
| 隐藏域 | `#workId/#answerId/#enc/#creatorId` | 详情页仍带 enc，可直接跳 dowork 回看 |

> 实测两条样本：59253177（待批阅，44941B）结构完整；59006430（已完成）连续请求触发 **403/2331B** 限流，需退避后重试——再次印证 §1 的限流结论。

### 2.3 W5 作业提交/暂存：实测成功的契约

从作答页 JS（`raw/hw4_dowork_59390542.html:1742-1905`）抠出的真实逻辑：

```js
// 统一附加参数
function version(url){ /* 追加 &ua=pc&formType=post&saveStatus=1，并把 &version=1 递增 */ }

// 暂存草稿
saveAnswer(options){
  url = form.action + "&pyFlag=" + pyFlag
      + "&ua=pc&formType=post&saveStatus=1&version=1";
  $.ajax({ type:"post", url:url, data: $("#submitForm").serialize(), dataType:"json" })
}

// 正式提交
confirmSubmitWork(){
  $.ajax({ type:form.method, url:version(form.action),
           data:$("#submitForm").serialize(), dataType:"json",
           success: function(data){
             if(data.status){ ... }
             if(data.stuStatus == 5){ /* 提示并跳 data.backUrl */ }
           }});
}
```

**实测复现（A 级）**：

```http
POST /mooc-ans/work/addStudentWorkNewWeb?_classId=154264698&courseid=266935526
     &token=ac2fa1ca62621b3db1918f308f596602
     &totalQuestionNum=2d5974984018f63717f37e62700cb7d7&wMicroNodeId=
     &pyFlag=1&ua=pc&formType=post&saveStatus=1&version=1
Content-Type: application/x-www-form-urlencoded

courseId=266935526&classId=154264698&cpi=567514089&workRelationId=59390542
&workAnswerId=55823840&standardEnc=d175f6b8e8c6fa6321701d65a77180bb
&enc_work=ac2fa1ca62621b3db1918f308f596602&totalQuestionNum=2d5974...
&answerwqbid=215422845,&answertype215422845=4&answer215422845=<答案文本>
&tempSave=1&pyFlag=1&mooc2=1
→ 200  39B  {"msg":"保存成功！","status":true}
```

要点：

- **不需要额外签名/mArg**：鉴权靠 cookie + `token(=enc_work)`，其余是业务字段完整性校验。
- `tempSave=1` 为**暂存**；`tempSave=0/false`（`confirmSubmitWork` 默认）为**正式提交**。两者 URL 完全一致，仅 `tempSave` 不同 —— 因此本次实测以 `tempSave=1` 验证了完整契约而不改动成绩。
- **缺字段会被显式拒绝**：只带 6 个字段时返回 `200 / 52B` `{"msg":"无效的参数：code-2！","status":false}`。→ 客户端必须原样序列化 task 页的全部隐藏域。
- 若 `answerwqbid` 为空会「保存成功」但答案不入库：提交前 JS 会先执行 `saveWork()` 置 `answerwqbid="215422845,"`、`pyFlag=1`。

返回体判定（JS 契约，B 级）：

| 字段 | 语义 |
|---|---|
| `status` | 布尔，提交/暂存是否成功 |
| `msg` | 失败提示（前端 toast） |
| `stuStatus==5` | 特殊态：提示后跳 `data.backUrl` |
| `backUrl` | 提交成功后跳转地址 |

### 2.4 风控链（B 级，实测三态之一）

| 接口 | 实测返回 | 语义 |
|---|---|---|
| `GET /mooc-ans/work/validate?courseId&classId&cpi` | `{"status":3}`（12B） | 1=账号异常需重登；2=需图形验证码；3=可直接提交 |
| `GET /mooc-ans/work/verify/code?courseId&classId&cpi&workId&answerId&inputCode` | 403/2382B（被限流拦截，端点存在） | 返回 `{status,msg,enc}`，`enc` 回写 `#workTimesEnc` 后再提交 |

---

## 3. 考试域接口清单（`/exam-ans/`）

| # | 方法 | 路径 | 关键参数 | 实测 | 证据 |
|---|---|---|---|---|---|
| E1 | GET | `/exam-ans/mooc2/exam/exam-list` | `courseid, clazzid, cpi, ut=s, enc=<examEnc>, status=0, openc=`（**全小写**） | **200 / 34701B**，1 条 | A |
| E1b | GET | 同上 | `courseId, classId, ...`（驼峰） | 200 / **1170B 参数传递不正确！** | B |
| E2 | GET | `/exam-ans/mycourse/transfer` | `moocId=<courseid>, clazzid, ut=s, refer=<urlencode(目标URL)>` | **200 / 127842B**（直接返回试卷详情，绕过需二次跳转） | A |
| E3 | GET | `/exam-ans/exam/test/reVersionPaperMarkContentNew` | `courseId, classId, cpi, p=1, id=<answerId>, ut=s, newMooc=true` | 裸请求 200 / **869B 温馨提示[3004]**；经 E2 后 127842B | A/B |
| E4 | GET | `/exam-ans/exam/test/examcode/examnotes` | `courseId, classId, examId, cpi` | **200 / 32235B**「交卷成功」回执 | A |
| E5 | GET | `/exam-ans/exam/test/reVersionTestStartNew` | `courseId, classId, cpi, examId, tId, id=<answerId>, ut=s` | GET 200 / **1164B 提示页**；POST **405**（→ 端点存在，作答入口） | B |
| E6 | POST | `/exam-ans/exam/test/reVersionSubmitTestNew` | query `classId, courseId, testPaperId=<examId>, testUserRelationId=<answerId>, cpi, tempSave, pos=<enc>, version=1`；body 表单 | **200 / 60B** `{"msg":"提交失败：无权限访问！","status":"error"}` | B |
| E7 | GET | `/exam-ans/mooc2/exam/exam-question-count` | `courseId, classId, cpi, examId` | 200 / 40B `{"msg":"不支持自测","status":false}` | A |
| E8 | GET | `/exam-ans/mooc2/exam/checkuinfo` | `courseId, classId, cpi` | 200 / 16B `{"status":false}` | A |
| E9 | GET | `/exam-ans/mooc2/js/exam/stu-do-exam.js` | — | **200 / 40929B**（作答页 JS，交卷契约来源） | A |
| E10 | GET | `/exam-ans/mooc2/js/exam/stu-exam-list.js` | — | 200 / 35993B | A |
| E11 | GET | `/exam-ans/mooc2/js/exam/stu-view-paper.js` | — | 200 / 13744B（试卷详情页 JS） | A |

### 3.1 E1 考试列表：参数大小写是硬陷阱

```text
✅ 200 34701B : /exam-ans/mooc2/exam/exam-list?courseid=268085255&clazzid=157216377
                &cpi=567514089&ut=s&status=0&openc=
❌ 200  1170B : /exam-ans/mooc2/exam/exam-list?courseId=268085255&classId=157216377...
                （正文：参数传递不正确！）
```

- `enc` **非必需**：不带 `enc` = 34701B；带 `enc=<examEnc>` = 34733B（仅 +32B 差异，内容一致）。→ Rust 侧可先不带 enc，失败再补。
- `status` 参数**无效**：0/1/2 三种取值均返回同一份内容（32861B/32861B/32861B 实测同页）。
- 页面自身 JS 的筛选逻辑原文：
  ```js
  location.href="/exam-ans/mooc2/exam/exam-list?courseid=...&clazzid=...&cpi=...&enc=332629f...&status="+data+"&openc="
  ```

列表项结构：

```html
<li>
  <div onclick="viewExamAnswer('11208038','171093110')"> ... </div>
  <p class="status fl">待批阅</p>
</li>
```

| 字段 | 说明 |
|---|---|
| `examId`(=examRelationId) | 第一个参数，如 11208038 |
| `answerId`(=testUserRelationId) | 第二个参数，如 171093110 |
| 状态 | 待批阅 / 已完成 / 未交 |
| 空态 | `<div class="null-data">暂无考试</div>` |

19 门课扫描结果（`live/hw_exam_scan.json`）：**8 门有作业**（245917342/159524703=2、245917342/158038979=2、267351237/156133705=4、266911718/154758994=10、266935526/154264698=10、266933679/154259584=12、266910213/154195197=12、266766589/153815882=10 条）。考试 **4 条**：268085255/157216377=1（11208038/171093110）、224451327/154953027=2（10862037/170566487、10861997/170559945）、261864092/154556485=1（10977235/171918690），状态均为「待批阅」。
  > 注：`hw_exam_scan.json` 里 `ex_items` 恒为 0 是**扫描脚本口径缺陷**——作业列表用 `goTask(this)` 计数（每条 2 次），考试列表用 `viewExamAnswer('<examId>','<answerId>')`，两者正则不同；考试条数以本节人工核对为准。

### 3.2 E2/E3 考试详情 = 试卷详情：必须先过 transfer 网关

```text
裸请求 : GET /exam-ans/exam/test/reVersionPaperMarkContentNew?courseId&classId&cpi&p=1&id=<answerId>&ut=s&newMooc=true
         → 200  869B   温馨提示 ... [3004]
网关后 : GET /exam-ans/mycourse/transfer?moocId=<courseid>&clazzid=<clazzid>&ut=s&refer=<urlencode(上面的URL)>
         → 200 127842B  试卷详情（transfer 直接 302/渲染到目标页，Python 单跳即拿到正文）
```

试卷页结构（A 级实测）：

| 项 | 实测值 |
|---|---|
| 题量 | **23 题**（`id="question<qid>"` 23 个唯一） |
| 大题 | 一.单选题 6题/6.0分；二.判断题 10题/10.0分；三.填空题 2题/13.0分；四.简答题 5题/25.0分 |
| 满分 | **54.0** |
| `answerStatus` | 4（隐藏域） |
| 每题的字段 | `我的答案: <span class="stuAnswerContent">`、`正确答案: <span class="rightAnswerContent">`、`答案解析：<span class="qtAnalysis">`、`<div class="mark_score">`（得分） |
| 附件/AI | `initAssistant('question<qid>','<type>','<类型名>','<hash>','0','1','<examId>')` |
| 依赖 JS | `/exam-ans/mooc2/js/exam/stu-view-paper.js?v=2026-1125-2000` |

> 实测：本次 4 条考试均「待批阅」，`stuAnswerContent` 仅 5 处非空、`mark_score` 全空 —— 教师未批阅时**不给分**，字段存在但为空串。判分结构以 `mark_score` 容器为准，需容忍空值。

### 3.3 E4 交卷回执（考试"详情/成绩"落地页）

`GET /exam-ans/exam/test/examcode/examnotes?courseId=268085255&classId=157216377&examId=11208038&cpi=567514089` → 200 / 32235B，正文「交卷成功」，含：

```text
姓名=<REDACTED_NAME>  学号=<REDACTED_STUDENT_ID>
领取时间 2026-11-15 19:43   提交时间 19:50   考试用时 6 分钟   提交方式=学生交卷
隐藏域 answerId=171093110   examRelationId=11208038
「查看试卷详情」= 经 /exam-ans/mycourse/transfer 包装的 reVersionPaperMarkContentNew
```

### 3.4 E5/E6 作答与交卷契约（JS 静态 + 端点实测）

`raw/js_stu_do_exam.js`（40929B）核心：

```js
// 交卷/暂存统一入口
function submitForm(tempSave, isback, callback){
  var pos = getEnc();                       // 页面注入的加密位置串
  $("#tempSave").val(tempSave);
  setStuAnswerOfSomeQues();                 // UEditor 同步 / 选项归一
  var param = getParamStr();                // ?classId=&courseId=&testPaperId=&testUserRelationId=&cpi=&tempSave=
  param += "&pos=" + pos + "&version=1";
  var ajax_url = $("#saveUrl").val() + param;   // ★ 真正的保存/交卷 URL 由页面 saveUrl 隐藏域给出
  $.ajax({ type:"post", url:ajax_url, data:$("#submitTest").serialize(), dataType:"json",
    success:function(result){
      if(result.status=="error"){ toast(result.msg); return; }
      if(result.status=="submitted" || result.status=="forceSubmitted"){
        toast('考试已经提交，正在跳转...'); jumpExamLook(); return;
      }
      if(!tempSave) finalSubmitExamLog({'submitStyle':0});
      // 超时提交弹层：result.consumeMinutes
    }});
}
```

- `saveUrl` 是**服务端注入**的隐藏域（未交考试页面才有），因此作答页无法离线构造；本账号 4 场考试均已交卷，无法取得 `saveUrl` 原文 —— 这是本次唯一未拿到原值的写入端点（`C` 级）。
- 按命名族实测（POST 探针）锁定交卷端点：`/exam-ans/exam/test/reVersionSubmitTestNew` **存在**（200 + JSON），其余 15 个候选（`saveExamAnswer / submitTest / handInPaper / reVersionSaveTestNew ...`）全部 404(742-745B)。
- 实测返回 `{"msg":"提交失败：无权限访问！","status":"error"}`：**有端点、无该场考试的作答上下文**（缺 `saveUrl` 中的 `enc/token`，或已交卷），这正是预期结果，可作为"端点存在性"证据。

**交卷返回结构（B 级，来自 JS 判定分支）**：

| 字段 | 取值/语义 |
|---|---|
| `status` | `error` / `submitted`（正常提交）/ `forceSubmitted`（超时强制）/ 其他=成功但未跳转 |
| `msg` | 失败原因（`error` 时 toast） |
| `consumeMinutes` | 超时提交时的用时（分钟） |
| `monitorparam` | 暂存时回传的监考参数（`answerRecordLog`） |
| `data` | 回调透传体 |

**作答页相关 URL（B 级）**：

```text
作答入口 : /exam-ans/exam/test/reVersionTestStartNew?courseId&classId&cpi&examId&tId&id=<answerId>&ut=s
           GET=200(1164B 提示页，已交卷)；POST=405  ← 端点存在
跳转回执 : jumpExamLook() → /exam-ans/exam/test/examcode/examnotes?courseId&classId&examId&cpi
试卷查看 : /exam/lookPaper?courseId&classId&paperId&position=test&examRelationId&cpi&enc=<lookpaperEnc>
有效期   : /exam/test/isExpire
排名     : /exam/test/myExamRank
```

---

## 4. 实测证据总表

| 对象 | 请求 | 状态 | 字节 | 关键内容 | raw 文件 |
|---|---|---|---|---|---|
| 作业列表 | GET `work/list?...&enc=<workEnc>` | 200 | 20884 | 10 条（未交2/待批阅7/已完成1） | `hw2_wl_266935526_154264698.html` |
| 作业列表 POST | POST 同 URL | 200 | 20884 | 与 GET 等价 | — |
| 作业列表 status=1 | +`status=1` | 200 | 10017 | 2 条 | `hw_wl_g_status1.html` |
| 作业列表 status=2 | +`status=2` | 200 | 18599 | 8 条 | — |
| 作业任务页 | GET `work/task?...answerId=0` | 200 | 96739 | answerId=55823840，含提交表单 | `hw_task_59390542_v2.html` |
| 作业任务页(已交) | GET `work/task` workId=58281375 | 200 | 64468 | title=作业详情 | `hw_wt_detail.html` |
| 作业详情(待批阅) | GET `work/task` workId=59253177 | 200 | 44941 | `mark_title/questionLi/stuAnswerContent/mark_score` | `hw_task_59253177.html` |
| 作业详情(已完成) | GET `work/task` workId=59006430 | 403 | 2331 | 限流拦截页（退避重试特征） | — |
| 作答页 | GET `work/dowork?...standardEnc=...` | 200 | 96739 | 3 处 questionLi、`textarea#answer215422845` | `hw_dowork_59390542_v2.html` |
| 作答记录弹层 | GET `work/answer-list` | 200 | 431 | 没有作答记录... + `showAnswer(times)` | `hw_anslist.html` |
| 风控校验 | GET `work/validate` | 200 | 12 | `{"status":3}` | — |
| **作业暂存/提交** | POST `work/addStudentWorkNewWeb` | 200 | 39 | `{"msg":"保存成功！","status":true}` | `hw_save_answer.json` |
| 参数缺失对照 | POST 同上（仅 6 字段） | 200 | 52 | `{"msg":"无效的参数：code-2！","status":false}` | — |
| 考试列表 | GET `exam-list?courseid...` 小写 | 200 | 34701 | 1 条 (11208038,171093110) | `hw2_ex_268085255_157216377.html` |
| 考试列表 | GET 驼峰 `courseId` | 200 | 1170 | 参数传递不正确！ | — |
| 试卷详情 | GET `mycourse/transfer?...&refer=...` | 200 | 127842 | 23 题 / 满分 54.0 | `ex_paper_transfer.html` |
| 试卷详情(裸) | GET `reVersionPaperMarkContentNew` | 200 | 869 | 温馨提示 [3004] | — |
| 交卷回执 | GET `examcode/examnotes` | 200 | 32235 | 交卷成功 / 用时6分钟 | `ex_notes_11208038.html` |
| 交卷端点 | POST `reVersionSubmitTestNew?...` | 200 | 60 | `提交失败：无权限访问！` | `ex_submit_session.json` |
| 作答入口 | GET `reVersionTestStartNew` | 200 / 405(POST) | 1164 | 提示页 | `ex_start_page.html` |
| 自测计数 | GET `exam-question-count` | 200 | 40 | `不支持自测` | — |
| 用户校验 | GET `checkuinfo` | 200 | 16 | `{"status":false}` | — |
| 作答页 JS | GET `stu-do-exam.js` | 200 | 40929 | `submitForm/getParamStr/saveUrl` | `js_stu_do_exam.js` |
| 限流特征 | 高频 GET `work/task` | 403 | 2382 | HTML 拦截页，静置 9s 恢复 | — |

---

## 5. 对 rust/coursehub 的落地建议

### 5.1 建议模块划分

```text
src/chaoxing/
├── endpoints.rs   // 常量：MOOC1, WORK_LIST, WORK_TASK, WORK_DOWORK, WORK_SUBMIT,
│                  //       EXAM_LIST, EXAM_TRANSFER, EXAM_PAPER, EXAM_NOTES,
│                  //       EXAM_START, EXAM_SUBMIT, WORK_VALIDATE, WORK_VERIFY_CODE
├── dto.rs         // HomeworkItem/HomeworkStatus/WorkForm/ExamItem/ExamPaper/ExamQuestion/SubmitResult
├── parse.rs       // scraper/selectors：列表 li、隐藏域、题目块、试卷大题
├── client.rs      // 统一 Referer + UA + cookie 注入，403 退避重试，令牌缓存
├── homework.rs    // list → task → dowork → save/submit
└── exam.rs        // list → transfer → paper → (start/submit)
```

### 5.2 关键实现约定（按实测坑位）

| 坑 | Rust 侧对策 |
|---|---|
| 考试列表参数必须小写 | `ExamListQuery{courseid, clazzid, cpi, ut, status, openc}`，字段名就用小写，禁止复用 `CourseId` 结构 |
| 作业参数是驼峰 | 独立 `WorkListQuery{course_id → "courseId", class_id → "classId"}`，用 `#[serde(rename)]` |
| 403 是限流不是逻辑错误 | `retry_policy`: 403 且 body 含拦截页特征 → 退避（4s,7s,10s,13s）；其余 4xx 直接抛 `ChaoxingError::Http` |
| 写入必须带全量隐藏域 | `WorkForm` 直接存 `Vec<(String,String)>` + `form_action`，提交时 `serialize()` 原样 + `pyFlag/ua/formType/saveStatus/version` 追加，**不要**手工挑字段（否则 `code-2`） |
| 暂存/提交仅一键之差 | `enum WorkCommit{ Draft(临时保存), Final }` → 仅 `tempSave` 字段不同；测试默认 Draft，避免污染成绩 |
| 考试页需 transfer | `fn open_exam_paper()` 内部先打 `mycourse/transfer?refer=<urlencoded>`，全局 cookie jar 必须跟随（用 jar 而不是裸 header，否则回跳丢会话） |
| 令牌一次性/易过期 | 缓存 `(courseid, clazzid) -> workEnc/examEnc` + `(workId) -> (answerId, standardEnc, enc_work)`，TTL 建议 10 分钟；1149B「作答状态异常！」时自动重取 task 页 |
| 分数可能为空 | `ExamQuestion.score: Option<f32>`，`stuAnswer: Option<String>`，绝不 `unwrap` |
| 回执即成绩页 | `examnotes` 是解析「用时/提交时间/成绩」的唯一稳定入口，优先实现 |

### 5.3 建议的函数签名

```rust
pub async fn work_list(&self, c: &CourseRef, status: WorkFilter) -> Result<Vec<HomeworkItem>, Error>;
pub async fn work_task(&self, c: &CourseRef, work_id: u64) -> Result<WorkPage, Error>;   // 返回 form_action + hidden fields
pub async fn work_save(&self, page: &WorkPage, answers: &AnswerMap, mode: CommitMode) -> Result<SubmitResult, Error>;
pub async fn exam_list(&self, c: &CourseRef) -> Result<Vec<ExamItem>, Error>;
pub async fn exam_paper(&self, c: &CourseRef, answer_id: u64) -> Result<ExamPaper, Error>; // 内部自动走 transfer
pub async fn exam_notes(&self, c: &CourseRef, exam_id: u64) -> Result<ExamReceipt, Error>;
```

### 5.4 测试策略

- `live/raw/` 已存 20+ 份真实响应：直接作为**离线 fixture**，用 `insta` 做快照测试解析器，零网络即可测 `parse.rs`。
- 集成测试默认 `SaveMode::Draft` + 只读接口；`Final` 提交仅在显式 `#[ignore]` 测试里跑。
- 断言点：列表条数、`answerId` 绑定、`enc_work==token`、试卷 23 题 / 54.0 分、回执含「交卷成功」。

---

## 6. 尚未拿到的部分（诚实边界）

| 项 | 现状 | 原因 |
|---|---|---|
| 考试作答页 `saveUrl` 原值 | 未取得（C 级：`$("#saveUrl").val()` 存在且被拼接 `pos&version=1`） | 账号 4 场考试均已交卷，`reVersionTestStartNew` 只回 1164B 提示页 |
| 考试真实提交成功返回 | 未取得（B 级：`status ∈ {submitted, forceSubmitted}`） | 同上；`reVersionSubmitTestNew` 仅验证到端点存在 |
| 填空题/多选/判断的 `answertype` 全编码 | 部分（0 单选、3 判断、4 简答已观测） | 只有 1 份含简答题作业与 1 份已批阅试卷 |
| 作业列表分页 | 确认无分页（全量返回） | 试 7 种分页参数均返回同一份 |
