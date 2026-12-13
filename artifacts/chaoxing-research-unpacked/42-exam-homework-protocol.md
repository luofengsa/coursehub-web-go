# 19 · 考试 / 作业「保存答案 → 交卷」写链路取证

> 取证时间 2026-12-10 23:06（UTC+8），账号 uid=<REDACTED_UID> / cpi=567514089。
> **全程零写入**：本次 CDP 实抓 123 个请求，方法集合仅 `GET`，POST 数 = 0（证据 `live/raw/exam_homework_task_net.json`）。
> 历史探针中所有写端点均用非法参数或 Fetch Request 阶段 abort 观察错误语义，未产生任何作答记录、草稿、交卷。
> 本文只覆盖**保存 / 交卷两段**；试卷加载与题目 JSON 见 exam-paper-agent 的 20 号文档。

---

## 0. 一句话结论

| 场景 | 保存草稿 | 交卷 | 关键区分 |
|---|---|---|---|
| 作业（/mooc-ans） | 同一 URL，`pyFlag=1` | 同一 URL，`pyFlag` 置空 + `saveStatus=1&version=1` | **同一个 POST 端点** `/mooc-ans/work/addStudentWorkNewWeb`，靠 query 与 `pyFlag` 切换语义 |
| 考试（/exam-ans） | 同一 `saveUrl`，`tempSave=true` | 同一 `saveUrl`，`tempSave=false` | **saveUrl 是页面隐藏域**（服务端注入），由 `submitForm(tempSave,...)` 统一 POST |

两套链都不是 REST 风格，而是**服务端渲染表单 + 页面注入 token**：URL/query/隐藏域必须与当次拉取的页面一致，跨页复用一律 `code-2` 或 `status:"error"`。

---

## 1. 四级链

### 1.1 作业（实测可复现）

```text
① 列表  GET /mooc-ans/mooc2/work/list?courseId&classId&cpi&ut=s&enc=<workEnc>
          → 200/20884B，每条 <li data="...task?...workId&answerId&enc=<per-work enc>">
② 作答  GET /mooc-ans/mooc2/work/task?courseId&classId&cpi&workId&answerId&enc=<per-work enc>
          → 200 作业作答页：#submitForm + 33 个隐藏域（本次实测 33 个，含无 name 辅助域）
          → 自动 302 到 /mooc-ans/mooc2/work/dowork?...&standardEnc=<standardEnc>&enc=<per-work enc>
③ 保存  POST <#submitForm action> &pyFlag=1        （saveWork()，body = serialize(#submitForm)）
④ 交卷  GET  /mooc-ans/work/validate → {"status":3}
          POST <#submitForm action>&ua=pc&formType=post&saveStatus=1&version=1
```

**③/④ 的 action（本次 CDP 实抓原值，2026-12-10 23:07）**：

```text
/mooc-ans/work/addStudentWorkNewWeb
  ?_classId=154264698
  &courseid=266935526
  &token=ac2fa1ca62621b3db1918f308f596602        # = 隐藏域 enc_work
  &totalQuestionNum=2d5974984018f63717f37e62700cb7d7  # 32 位 hex，非题量
  &wMicroNodeId=                                  # 个人作业为空
```

- 方法：`POST`，`Content-Type: application/x-www-form-urlencoded`
- body：`#submitForm` 全量序列化（见 §3.1），逐题答案在 `answer<qid>` / `answertype<qid>` 中
- 暂存与交卷**共用该 action**；`saveWork()` 追加 `&pyFlag=1`，交卷路径 `submitValidate()` 先 `GET /mooc-ans/work/validate`，`status=3` 才允许真正提交

### 1.2 考试（静态 JS 完整，原值受限）

```text
① 列表  GET /exam-ans/mooc2/exam/exam-list?courseid&clazzid&cpi&ut=s&status&openc
② 入口  GET /exam-ans/exam/test/reVersionTestStartNew?courseId&classId&tId=<paperId>&id=<examRelationId>&p=1&tag=1&enc&cpi&openc&newMooc=true
          → 作答页注入 #saveUrl、#testPaperId、#testUserRelationId、#tempSave、#submitTest
③ 保存  POST <#saveUrl 原值> + param + "&pos=<getEnc()>&version=1"
          body = $("#submitTest").serialize()，其中 #tempSave=true
④ 交卷  POST 同一 URL + 同一 param，其中 #tempSave=false
```

**param 的精确拼装**（`raw/js_stu_do_exam.js` L577-600，函数体在当前构建中被注释保留，但调用点 L270 仍使用同一参数集）：

```text
?classId=<#classId>
&courseId=<#courseId>
&testPaperId=<#testPaperId>            # 试卷关系 id
&testUserRelationId=<#testUserRelationId>  # 作答关系 id
&cpi=<#cpi>
&tempSave=<#tempSave>                  # true=暂存 / false=交卷
&pos=<getEnc()>                        # 页面注入的加密位置串
&version=1
```

- 交卷端点（命名族实测）：`POST /exam-ans/exam/test/reVersionSubmitTestNew` → **200 + JSON**（`{"msg":"提交失败：课程不存在","status":"error"}`，非法课程参数下的预期拒绝，证明端点存在）。其余 15 个候选（`saveExamAnswer / submitTest / handInPaper / reVersionSaveTestNew` 等）全部 404。
- `reVersionSaveTestNew`、`saveOrUpdateTestNew`、`saveOrUpdateAnswer` 三个“暂存候选”实测均为 404 HTML → **考试没有独立暂存路由，暂存复用 saveUrl**。
- `saveUrl` 原文：本账号 4 场考试全部已交卷，`reVersionTestStartNew` 只回 1164B「无权限访问！」，**无法取得原值**（C 级）。可确定的是它由服务端注入、含该场考试的 `enc/token` 与 `/exam-ans` 基址，离线无法构造。

---

## 2. 端点总表（保存/交卷两段）

| # | 场景 | 方法 | URL | query / body 关键项 | 实测回执 |
|---|---|---|---|---|---|
| W1 | 作业保存/交卷 | POST | `/mooc-ans/work/addStudentWorkNewWeb` | query: `_classId,courseid,token,totalQuestionNum,wMicroNodeId` + `ua,formType,saveStatus=1,version=1`（+`pyFlag=1` 暂存）；body: 16 域 | 非法 token/workRelationId → 200/52B `{"msg":"无效的参数：code-2！","status":false}` |
| W2 | 作业提交前置 | GET | `/mooc-ans/work/validate` | `courseId,classId,cpi` | 200/12B `{"status":3}`（1=账号异常 2=验证码 3=可提交） |
| W3 | 作业回执 | GET | `/mooc-ans/mooc2/work/answer-list` | `courseId,classId,cpi,workId,answerId,enc` | 200/981B，分数列 |
| E1 | 考试暂存/交卷 | POST | `<#saveUrl>`（实际落点 `/exam-ans/exam/test/reVersionSubmitTestNew`） | `classId,courseId,testPaperId,testUserRelationId,cpi,tempSave,pos,version=1` | 无上下文 → 200 JSON `status:"error"` |
| E2 | 考试提交前置 | GET | `/exam-ans/exam/test/isExpire` / `checkuinfo` | `id,courseId,classId,cpi` | `{"status":...}`，非写操作 |
| E3 | 交卷回执页 | GET | `/exam-ans/exam/test/examcode/examnotes` | `courseId,classId,examId,cpi` | 200/32235B「交卷成功…提交方式：学生交卷」 |

---

## 3. 字段结构

### 3.1 作业提交 body 的 16 个具名隐藏域

| name | 示例值 | 来源 | 缺失/错值 |
|---|---|---|---|
| `courseId` | 266935526 | URL courseId | code-2 / 无效课程 |
| `classId` | 154264698 | URL classId | 同上 |
| `knowledgeid` | 0 | 章节作业=章节节点 | 缺字段被拒 |
| `cpi` | 567514089 | 平台实例，恒定 | 同上 |
| `workRelationId` | 59390542 | **URL workId** | 不匹配 → code-2 |
| `workAnswerId` | 55823840 | **列表 answerId**；未交为 0，打开页面后服务端回填 | 不匹配 → code-2 |
| `jobid` | 空 | 分组作业任务 id，个人作业空 | 空合法 |
| `standardEnc` | d175f6b8… | 服务端按 work+班级派生，dowork 旧入口必需 | 缺失旧入口不可用 |
| `enc_work` | ac2fa1ca… | **提交 token**，= action 的 `token=`，每次拉页刷新 | 替换 → code-2 |
| `totalQuestionNum` | 2d597498…（32hex） | 校验串，query 内重复 | 改值 → code-2 |
| `pyFlag` | ""/1 | 暂存标记，同时拼进 query | 语义切换点 |
| `answerwqbid` | "215422845," | 题目 id 串联，**尾随逗号** | 空 → 无可存题 |
| `mooc2` | 1 | 新版标记 | 应为 1 |
| `randomOptions` | false | 选项乱序 | false 合法 |
| `workTimesEnc` | 空 | 第 N 次重做票 | 首做空合法 |
| `answertype<qid>` | answertype215422845=4 | **逐题类型码**，name 动态 | 缺 → 类型判定失败 |

### 3.2 作业提交 query 的追加项（JS 侧）

```text
ua=pc&formType=post&saveStatus=1&version=1     # 交卷
pyFlag=1                                       # 暂存（saveWork）
```

---

## 4. 隐藏域来源映射（哪些必须原样回传）

| 值 | 来源 | 是否可离线构造 | 必须原样回传 |
|---|---|---|---|
| `workId / workRelationId` | 作业列表 `<li data>` 的 `workId` | 可从列表解析 | 是 |
| `answerId / workAnswerId` | 列表 `answerId`；未交=0，拉页后服务端回填 | 否（需服务端回填） | 是 |
| `enc`（per-work） | 列表每条 `data` 自带 | 否 | 是 |
| `standardEnc` | task/dowork 页注入 | 否 | 是（旧入口） |
| `enc_work / token` | task 页 + form action，服务端注入 | 否 | 是 |
| `totalQuestionNum` | 页面注入的 32hex | 否 | 是 |
| `cpi` | 课程页外层注入 | 会话常量 | 是 |
| 考试 `saveUrl` | 作答页隐藏域（服务端注入） | 否 | 是 |
| 考试 `testPaperId / testUserRelationId` | 作答页隐藏域 | 否 | 是 |
| 考试 `pos` | `getEnc()` 运行时生成 | 否（页面 JS） | 是 |

---

## 5. 响应语义

| 回执 | 语义 | 处理 |
|---|---|---|
| `{"msg":"保存成功！","status":true}` | **暂存成功**（同一端点通用回执，不代表交卷） | 作业：可继续编辑；考试：continue 计时 |
| `{"msg":"无效的参数：code-2！","status":false}` | token / 归属 / 校验串不匹配 | 重拉 task 页换票 |
| `{"msg":"无效的课程！","status":false}` | 缺 courseid 或方法错 | 检查 query |
| 考试 `status:"error"` + `msg` | 无权限/课程不存在/超时 | toast，不跳转 |
| 考试 `status:"submitted"` | 正常交卷 | `jumpExamLook()` 跳回执页 |
| 考试 `status:"forceSubmitted"` | 超时强制交卷 | 同上，可能带 `consumeMinutes` |
| 考试 `monitorparam` | 暂存时回传监考参数 | 写 `answerRecordLog` |

---

## 6. 未取证与限制（明确声明）

1. **未真实提交**：作业未点保存/交卷，考试未进入任何作答页，历史探针的 POST 全部为非法参数或 Fetch abort。
2. **考试 saveUrl 原值未取得**（C 级）：账号 4 场考试均已交卷，`reVersionTestStartNew` 仅返回 1164B 无权限页；作业页 `hasSaveUrl=false`，两套页面不同构。
3. **`answerSubmitDateControl` 未出现**：在 2026-12 构建的 `js_stu_do_exam.js` 与作业页 JS 中均无该字段；该名疑为旧版/移动端字段，当前 Web 端以 `tempSave + pos + version` 为准。若后续在移动端包中发现，应单列，不得混入 Web 表单。
4. **`totalQuestionNum` 派生算法未逆推**（32hex 与题量无关），只能原样回传。
5. 作业页本次 DOM 仅 1 个 `.questionLi`（题库随机/分页渲染），不代表全部题量；提交 body 仍按 `answerwqbid` 串联。

---

## 7. 实现建议（只读复现路径）

1. **作业**：列表页取 per-work `enc/workId/answerId` → 拉 `/mooc2/work/task` → 从 DOM 读 `#submitForm action`、`#enc_work`、`#totalQuestionNum`、全部具名 hidden → 组 body；暂存加 `pyFlag=1`，交卷先 `GET /work/validate` 判 `status==3`，再 `saveStatus=1&version=1`。
2. **考试**：只认页面注入的 `#saveUrl`，按 `getParamStr()` 顺序拼接（classId,courseId,testPaperId,testUserRelationId,cpi,tempSave），末尾 `pos&version=1`；body 用 `#submitTest` 序列化。**不要**自造 URL 或复用上一场考试的 token。
3. 自动化必须以「新拉页面 → 新票 → 立即提交」为一次原子会话，票有时效且与页面同源。
4. 任何真实写请求前先 `GET /work/validate` 或 `isExpire`，把风控拒绝与业务拒绝分开处理。

---

## 8. 证据清单

| 文件 | 内容 |
|---|---|
| `live/raw/exam_homework_task_net.json` | 本次 CDP 实抓：123 请求，全 GET，0 POST；含 task→dowork 302 链 |
| `live/raw/exam_homework_task_dom.json` | 作答页 DOM：#submitForm action、33 隐藏域、hasSaveUrl=false |
| `live/raw/hw35_task_59390542.html` | 作业页 HTML 原文件（form action L706、hidden L706-732） |
| `live/raw/js_stu_do_exam.js` | 考试 JS：submitForm L252-331、getParamStr L577-600、成功分支 |
| `live/raw30/r5_submit_illegal.json` | 考试交卷端点非法参数回执 |
| `live/raw30/r2_reVersionSaveTestNew.txt`、`r2_saveOrUpdateTestNew.txt` | 暂存候选 404 反证 |
| `docs/chaoxing-research/live/exam_protocol.json` | 机读接口表 |
---

## 9. 考试 saveUrl 实测/构造链（P0 补测，2026-12-10 23:15）

### 9.1 全课程考试面扫描（只读 GET）

入口：`GET /exam-ans/mooc2/exam/exam-list?courseid=<CID>&clazzid=<CLZ>&cpi=567514089&ut=s`，**不带 openc 也返回 200 完整列表**（33–36KB）。
课程清单取 `live/raw/a2_courselist.html` 的 `stucoursemiddle` 链接，共 **19 门课 / 19 个 clazzid**，全部扫完（原始 HTML：`live/raw/examlist_<cid>_<clz>.html`；汇总：`live/raw/exam_lists_all.json`）。

| 课程 | clazzId | 考试数 | 卡片关键参数（relationId / paperId / answerId / enc / 状态） |
|---|---|---|---|
| 267876145 军事理论 | 156718205 | 1 | **11003752 / 575475272 / 0 / 91d5f0b76281977c1fd7da0fb4e92e88 / 未开始**；结束 2026-12-18 23:59:59，限时 90 分钟，卡片另标「完成80%任务点可参加考试」 |
| 224451327 | 154953027 | 2 | 10861997、10862037，均**已完成** |
| 261864092 实验室安全 | 154556485 | 1 | 10977235 / 171918690，**已完成** |
| 268085255 | 157216377 | 1 | 11208038，**已完成**（30 号报告 12-10 21:59 交卷那场） |
| 其余 15 门 | — | 0 | 正文「暂无考试」 |

结论：**账号无任何「进行中」考试**——3 场已交卷，唯一未交的 11003752 为「未开始」且被 80% 任务点门槛锁定。

### 9.2 进入未开始考试的结果

```text
GET /exam-ans/exam/test/reVersionTestStartNew
    ?courseId=267876145&classId=156718205&tId=575475272&id=11003752
    &p=1&tag=0&enc=91d5f0b76281977c1fd7da0fb4e92e88&cpi=567514089&newMooc=true
→ 200 / 1164B / <title>提示</title> / 正文「无权限访问！」
（补 openc 后同结果；列表页 #openc 自身为空）
```

未取到 `#saveUrl` / `#testPaperId` / `#testUserRelationId` 任一隐藏域——**作答页未生成**（证据：`live/raw/exam_start_267876145_11003752.html`、`..._openc.html`）。

### 9.3 saveUrl 构造表达式

`live/raw/stu-do-exam.js` L252-272（与 `js_stu_do_exam.js`、`r2_stu_do_exam_plain.js`、`r2_stu_do_exam_v2026.js` 一致；该段以 `/* */` 随包下发，运行时执行同构代码）：

```js
function submitForm(tempSave, isback, callback) {
  var pos = ""; try { pos = getEnc(); } catch(ex) {}
  $("#tempSave").val(tempSave);                 // true=暂存 / false=交卷
  setStuAnswerOfSomeQues();
  var param = getParamStr();                    // 以 "?" 开头，见下
  param = param + "&pos=" + pos + "&version=1";
  var ajax_url = $("#saveUrl").val() + param;   // ★ saveUrl = 服务端注入基址
  $.ajax({ type:"post", url:ajax_url, data:$("#submitTest").serialize(), dataType:"json" });
}
```

`getParamStr()`（L577-600）**参数顺序固定**：

| 序 | 参数 | 来源隐藏域 |
|---|---|---|
| 1 | `classId` | `#classId` |
| 2 | `courseId` | `#courseId` |
| 3 | `testPaperId` | `#testPaperId`（试卷关系 id） |
| 4 | `testUserRelationId` | `#testUserRelationId`（作答关系 id） |
| 5 | `cpi` | `#cpi`（undefined → 0） |
| 6 | `tempSave` | `#tempSave` |
| 7 | `pos` | 运行时 `getEnc()` |
| 8 | `version` | 常量 1 |

完整式：`saveUrl + "?classId=..&courseId=..&testPaperId=..&testUserRelationId=..&cpi=..&tempSave=..&pos=..&version=1"`，POST body = `#submitTest` 序列化。

### 9.4 定级：构造链 **B** / 字面值 **C**

- **构造链 B 依据**：① 同一实现存在于两份随包 JS，变量名/拼接顺序/字段名完全一致；② 6 个字段均有同名隐藏域读取语句，闭合无歧义；③ `POST /exam-ans/exam/test/reVersionSubmitTestNew` 实测存在（非法参数 200 JSON，GET→405），与页面内 `_CP_="/exam-ans"` 拼接后落点唯一；④ 同名族其余候选（reVersionSaveTestNew、saveOrUpdateTestNew 等 15 个）全 404，排除歧义。
- **字面值仍为 C 的依据**：`#saveUrl` 由服务端按场次注入并携带该场 `enc/token`；19 门课无进行中考试、作答页不可达，未观测到形如 `/exam-ans/exam/test/reVersionSubmitTestNew?courseId=...&classId=...&enc=...` 的原值。
- **不可离线反推**：`enc` 按 relation 服务端派生；且 saveUrl 自身可能已带 `courseId/classId/enc`，与 JS 追加参数是否双写无法离线判定。

### 9.5 取原值的触发条件

1. 考试进入可作答窗口且满足任务点门槛；
2. 打开 `reVersionTestStartNew` 后直接读 DOM `#saveUrl` 的 value（一条字符串）；
3. 任何真实 POST 仍须 Fetch Request 阶段 abort。

### 9.6 本轮新增证据

| 文件 | 内容 |
|---|---|
| `live/raw/exam_lists_all.json` | 19 门课考试列表扫描汇总（http/bytes/noExam/卡片行） |
| `live/raw/examlist_<cid>_<clz>.html` | 每门课考试列表原始 HTML |
| `live/raw/exam_cards.json`、`exam_cards_detail.json` | goTest 卡片参数与状态文本（relationId/paperId/enc） |
| `live/raw/exam_start_267876145_11003752.html`、`..._openc.html` | 未开始考试入口 1164B「无权限访问」 |

