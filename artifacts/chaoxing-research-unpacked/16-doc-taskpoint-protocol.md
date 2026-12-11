# 16 · 文档/PPT 任务点协议（document / ppt / pdf / word / read）

> 研究对象：超星学习通（mooc1.chaoxing.com / mooc2-ans.chaoxing.com）章节中的**非视频类附件任务点**。
> 证据来源：本人账号 cpi=567514089 的只读实抓（2026-12-10，见文末清单）+ 站点前端 JS 静态代码。
> 全程只发只读 `GET`；未调用任何 `POST/PUT/DELETE`，未提交作业/考试/签到，未播放任何视频，未修改账号数据。

---

## 0 结论速览

**链式一行版：**

```
/mooc2-ans/mycourse/stu（章节入口）→ /mycourse/studentstudy（enc）→ /mycourse/studentstudyAjax（cardcount+cards iframe）
→ /mooc-ans/knowledge/cards?num=N（mArg.attachments 下发 jobid+jtoken）→ uParse 渲染 modules/pdf/index.html（iframe 带 jobid）
→ /ananas/status/{objectid}（文件元数据）→ [滚动到底/关闭遮罩/postMessage isFinished]
→ GET /mooc-ans/job/document?jobid&knowledgeid&courseid&clazzid&jtoken&checkMicroTopic&microTopicId&courseEngineInfo
→ {"msg":"考核点已经完成","status":true} → 父节点加 class ans-job-finished
```

**一句话差异：** 视频上报要**客户端算 md5 签名**（`enc=md5(...)` 含 `playingMs/attDuration/clipTime`）+ 服务端下发 `dtoken`，是"带载重的分片心跳"；文档上报**没有任何客户端签名、没有时长/进度参数、没有 dtoken**，只是"把卡片里服务端下发的 `jtoken` 原样回传一次"的一次性幂等确认，且用**同步 GET**。

---

## 1 证据级别定义

| 级别 | 含义 | 本文标记 |
|---|---|---|
| L1 | 本人 live 只读实抓，有状态码+字节数+响应体 | ✅L1 |
| L2 | 站点在生产环境实际下发的 JS/HTML 源码 | ✅L2 |
| L3 | 由 L1+L2 交叉推导，未直接观测 | ⚠️L3 |

凡未标 L1 的字段，一律按 L2/L3 对待，不得当作已验证事实。

---

## 2 完整链：打开 → 渲染 → 上报

### 2.1 阶段一：章节入口到卡片页（L1 已验证）

| 步 | 方法 | URL | 关键参数 | 实测 |
|---|---|---|---|---|
| L1 | GET | `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu` | `courseid`、`clazzid`、`cpi` | 章节列表页 |
| L2 | GET | `/mycourse/studentcourse` | 同上 | 下发新 `enc` |
| L3 | GET | `/mycourse/studentstudy` | `chapterId`、`courseId`、`clazzid`、`cpi`、`enc`、`mooc2=1`、`ut=s` | 200 / 151416 B ✅L1（enc 错则 791 B「无效的参数」） |
| L4 | GET | `/mycourse/studentstudyAjax` | `courseId`、`clazzid`、`chapterId`、`cpi`、`microTopicId=0`、`cardIndex=0`、`verificationcode=` | 200 / 18808 B ✅L1，返回 `<input id="cardcount" value="1">` 与 cards iframe |
| L5 | GET | `/mooc-ans/knowledge/cards` | `clazzid`、`courseid`、`knowledgeid`、`num=0`、`ut=s`、`cpi`、`mooc2=1`、`isMicroCourse=false`、`editorPreview=0` | 200 / 26901 B ✅L1，正文内联 `mArg` |

L4 返回的 iframe 原文（✅L1，A 课程）：

```html
<iframe height="500px" id="iframe" info="card" frameborder="0" scrolling="no"
  src="/mooc-ans/knowledge/cards?clazzid=154195197&courseid=266910213&knowledgeid=1241505377&num=0&ut=s&cpi=567514089&v=2025-0424-1038-3&mooc2=1&isMicroCourse=false&editorPreview=0"
  allowfullscreen="true" onload="clickImg()"></iframe>
<input id="cardcount" type="hidden" value="1">
```

> `num` 为 **0 基卡片序号**；`cardcount` 是卡片总数，不是任务点数。

### 2.2 阶段二：mArg 取任务点（L1 已验证）

cards 页内联 `mArg = {...}`（页内 `mArg` 出现 4 次，首个是 `mArg = "";`，必须锚定 `mArg = {` 再花括号配平）。`attachments[]` 即任务点数组。

样本 A 的 document 附件（✅L1 原样）：

```json
{
  "aid": 2407163782,
  "begins": 0,
  "enc": "e90950e4c0be35268669e18af6bf39bf",
  "ends": 0,
  "jobid": "1602382379304255",
  "jtoken": "97eedbe6870f489464d54648bf3a47b2",
  "mid": "5982872654041602382379005",
  "otherInfo": "nodeId_1241505377-cpi_567514089",
  "property": {
    "module": "insertdoc",
    "type": ".ppt",
    "jobid": "1602382379304255",
    "_jobid": "1602382379304255",
    "mid": "5982872654041602382379005",
    "objectid": "a6551d568174e8d870aee7b7d9fe99d3",
    "pagenum": 45,
    "size": 11578368,
    "name": "第1章 Python概述.ppt"
  },
  "type": "document"
}
```

字段统计（4 个 document 附件，✅L1）：键集合恒为 `{aid,begins,enc,ends,jtoken,mid,otherInfo,property,type}`，其中**只有 1 个**带 `jobid`；**4/4 都没有 `job` 键、没有 `_jobid`（顶层）、没有 `isPassed`**。`microTopicId` 恒 `null`、`downloadEnc` 恒 `null`。

> 关键：**文档附件没有顶层 `_jobid`**，`_jobid` 只在 `property._jobid`。这是与视频/作业附件最容易踩坑的差别——照抄视频逻辑取 `data._jobid` 会拿到 `undefined`。

### 2.3 阶段三：uParse 渲染分派（L2 已验证）

`/ananas/ueditor/ueditor.parse.js` 按 `module` + 后缀选择模板：

| 附件形态 | 模板键 | 落地 iframe | 带 `jobid`？ | 带 `data`？ | 渲染 `ans-job-icon`？ |
|---|---|---|---|---|---|
| .ppt/.pptx | `insertdoc-online-ppt` | `modules/pdf/index.html?v=2026-1204-2000` | ✅ | ✅ | ✅ 仅当 jobid 存在 |
| .pdf | `insertdoc-online-pdf` | `modules/pdf/index.html?v=2026-1204-2000` | ✅ | ✅ | ✅ 仅当 jobid 存在 |
| .doc/.docx | `insertdoc-online-doc` | `modules/doc/index.html?v=2026-1204-2000` | ❌ | ❌ | ❌ 永不 |
| 微课版 | `insertdoc-online-micro` | `modules/pdf/index-micro.html` | ✅ | ✅ | ✅ 仅当 jobid 存在 |
| read | `insertread` 系列 | `modules/read/index.html` → 跳 `/mooc-ans/api/work?type=read` | 透传 | — | — |

模板原文（✅L2，`ueditor.parse.js:505`）：

```js
'insertdoc-online-ppt' : new Ext.XTemplate(
  '<div class="ans-attach-ct">',
  '<tpl if="jobid"><div class="ans-job-icon ' + isEn + '"></div></tpl>',
  '<iframe src="' + me.baseUrl + 'modules/pdf/index.html?v=2026-1204-2000" {[this.jobid(values)]} data=\'{[this.values(values)]}\''
  + ' class="ans-attach-online insertdoc-online-ppt" objectid="{objectid}" download="{download}" ...></iframe>',
  '</div>',
  { jobid : function(d){ return d.jobid ? 'jobid="'+d.jobid+'"' : ''; }, values : replaceComma }
)
```

而 `insertdoc-online-doc`（`:558`）**完全没有 jobid 与 data 属性** → **.doc/.docx 类任务点前端不具备上报通道**，只能通过 `/download/{objectid}` 下载。实测 `modules/doc/index.html` 200 / 4844 B，全文不含 `documentJob`、不含 `jobid` 字样 ✅L1。

> 因此"Word 任务点"在本协议里属于 **不可上报类型**（后端仍可能生成 jobid，但前端不渲染图标也不发请求）。pptx/pdf 才是可上报类型。

### 2.4 阶段四：模块页内部流程（L1+L2 已验证）

`/ananas/modules/pdf/index.html` 200 / 89377 B ✅L1，引用：
`/ananas/ext/ed_complete.js?v=20231103`、`/ananas/ueditor/documentJob.js?v=2026-1204-2000`、`/ananas/ueditor/tools.js`、`/ananas/ueditor/form.utils.js`、`https://officeonline.superlib.com/3rd/js/messenger.js`、`/mooc-ans/js/ServerHost.js`。

内部时序（L2 行号为该 89 KB 文件实际行号）：

1. `Ext.Ajax.request({url:'/ananas/status/'+objectid+'?flag=normal'})`（`:1213`）→ 轮询直到 `status` 为 `success`；
2. `if(fid=='1731')` 才调 `/mooc-ans/document/reading-record/get`（`:1228-1246`）——**A 账号 `fid=2676`，此分支不进入**，故页面不会读阅读进度；
3. `initIframe(data, documentPage, objectid)`（`:1286`）→ `renderImg()`（图片式阅片，`ypInitUrl`）或 `renderOfficeOnline()`（`/ananas/wpsview?objectId=...&extInfo=...&watermarkText=...`）；
4. 绑定完成触发器：
   - `bindScroll()`（`:1454`）：iframe 内容 **不满一屏**（`scrollHeight==clientHeight`）立即算完成；否则 `onscroll` 滚到 `scrollHeight-clientHeight-100` 内触发一次（`finishFlag` 防重）；
   - 跨域捕获后改用 `postMessage`：`data.isFinished==1` 触发（`:1474`）；
   - `wpsMessageCallBack`（`:1481`）同样监听 `isFinished==1`；
   - `renderOfficeOnline` 中 `xls/xlsx` **不等滚动直接完成**（`:1416-1418`）；
   - 点击遮罩 `unMaskAndFinishJob()`（`:1788`）也算完成。
5. 上述触发点均写作 `!checkJobFinish() && finishJob()`。

```js
// :1454
function bindScroll () {
  var ifm = document.getElementById("panView").contentWindow.document.documentElement;
  if(ifm.scrollHeight == ifm.clientHeight) { !checkJobFinish() && finishJob(); }
  window.document.getElementById("panView").contentWindow.onscroll = function iframeScroll() {
    if (getScrollTop() > ifm.scrollHeight - ifm.clientHeight - 100) {
      if (!finishFlag) { !checkJobFinish() && finishJob(); finishFlag = true; }
    }
  };
}
```

### 2.5 阶段五：上报（L1+L2 已验证）

`documentJob.js:149 finishJob()` 的判定顺序**必须先复述**，它决定了上报是否发出：

```js
function finishJob(outerUrl, webUrl, isRefreshLocation) {
  if (ut == 't' && webUrl) { window.open(webUrl,'_blank'); return; }        // 教师视角只开页
  if (!(setting && setting.defaults) && webUrl) { window.open(webUrl,'_blank'); return; }
  if (setting.defaults.isFiled == 1 || setting.defaults.state == 1) return;  // 已归档/已完成：直接不发
  if (webUrl && !isJob()) { window.open(webUrl,'_blank'); return; }          // 无 jobid：只开页
  if (setting && setting.control && ut == 's' && isJob()) {
     var url = "/mooc-ans/job/document?jobid={0}&knowledgeid={1}&courseid={2}&clazzid={3}"
             + "&jtoken={4}&checkMicroTopic={5}&microTopicId={6}&courseEngineInfo=" + courseEngineInfo;
     var jtoken = jobToken();                       // 取 attachments[i].jtoken（顶层）
     var microTopicId = getMicroTopicId();          // 取 attachments[i].microTopicId
     var o = setting.defaults;
     url = Ext.String.format(url, jobid, o.knowledgeid, o.courseid, o.clazzId, jtoken, true, microTopicId);
     Ext.Ajax.request({ url: url, async: false,    // ← 未写 method，Ext 默认 GET；同步阻塞
       success: function(response) {
         var r = eval('(' + response.responseText + ')');
         if (r.status) { greenligth(); ed_complete && ed_complete(); ... }
       },
       failure: function(resp){ if(webUrl) alert("获取任务点失败2"); }
     });
  }
}
```

实际展开的 URL（A 课程，✅L1 逐字请求过）：

```
GET https://mooc1.chaoxing.com/mooc-ans/job/document
    ?jobid=1602382379304255
    &knowledgeid=1241505377
    &courseid=266910213
    &clazzid=154195197
    &jtoken=97eedbe6870f489464d54648bf3a47b2
    &checkMicroTopic=true
    &microTopicId=
    &courseEngineInfo=false
Referer: /mooc-ans/knowledge/cards?...   （实测可省，见 §6）
```

响应（200，45 B，一字不多）：

```json
{"msg":"考核点已经完成","status":true}
```

成功后的前端副作用（L2）：
- `greenligth()`：`Ext.get(window.frameElement).parent().addCls('ans-job-finished')`，并回调父窗 `refreshScroll()`；
- `ed_complete()`：向上遍历父窗找 `p.JC && typeof window._jobindex == 'number'` → `p.JC.completed(window._jobindex)`，让章节页把该卡片标记完成；
- `documentJob.js` 载入时还挂了 `Ext.Function.interceptAfter(window,'ed_complete',greenligth)`，故 `ed_complete` 被任何一方调用都会补一次绿标。

---

## 3 与视频任务点上报的差异

### 3.1 核心差异表

| 维度 | 视频任务点 | 文档/PPT 任务点 | 证据 |
|---|---|---|---|
| 上报端点 | /mooc-ans/multimedia/log/a/{cpi}/{dtoken} | /mooc-ans/job/document | L1 |
| HTTP 方法 | GET（16 个 query 参数） | GET；Ext.Ajax.request 未写 method，默认 GET；且 **async:false 同步** | L2 + L1（POST 返回 405） |
| 客户端计算签名 | **有**：enc = md5("[" + clazzId + "][" + userid + "][" + jobid + "][" + objectId + "][" + playingMs + "][d_yHJ!$pdA~5][" + attDuration*1000 + "][" + clipTime + "]") | **无任何 md5**，无 enc、无 utenc | L2 |
| 服务端下发签名 | dtoken（由 /ananas/status/{objectid} 下发） | jtoken（由 cards 的 mArg.attachments[i].jtoken 下发，32 位 hex） | L1 |
| 载重/进度参数 | playingMs、attDuration、clipTime、duration（播放进度） | **完全没有**，只有 id 类字段 + jtoken | L1 |
| 调用次数 | 周期性心跳，多次 | **一次性确认**；重复调用结果逐字节相同 | L1（4 次复测） |
| 时长门槛 | 需累计观看达标 | 无时长概念，触发即完成（滚到底 / 关遮罩 / postMessage） | L2 |
| 前置元数据端点 | /ananas/status/{objectid} 返回 duration、dtoken | 同端点，返回体 **无 dtoken、无 duration**，只有 filename/length/pdf/download/swf/thumb/pagenum/crc/key | L1 |
| 端点级风控 | 实测 403【9011】/ 202【9010】 | 参数校验先于状态判断，本轮未复现 403/202 | L1 |
| 成功判据 | 语义化 isPassed/status | 仅 r.status 布尔为真即绿标，**不看 msg 文案** | L2 |
| DOM 完成标记 | .ans-job-icon 变色 / ans-job-finished | 同（greenligth() 加 ans-job-finished） | L2 |

### 3.2 签名来源分类（客户端计算 vs 服务端下发）

| 字段 | 来源 | 客户端计算？ | 证据级别 |
|---|---|---|---|
| jobid | 服务端下发 mArg.attachments[i].jobid（同值亦在 property.jobid / property._jobid） | 否，纯透传 | L1 |
| jtoken | 服务端下发 attachments[i].jtoken（32 位小写 hex） | 否，纯透传；同长度改 1 字符即被拒 | L1 |
| enc（附件字段） | 服务端下发的 attachments[i].enc（md5 形态但由服务端生成） | 否 | L1 |
| checkMicroTopic | 前端**写死常量 true**（Ext.String.format(..., true, ...)） | 是（常量） | L2 |
| microTopicId | 服务端下发 attachments[i].microTopicId（本样本恒 null，序列化后为空串） | 否 | L1 |
| courseEngineInfo | 前端计算：同源父窗 isEngineNode=='1' 则为 true，否则 false | 是（布尔衍生） | L2 |
| 视频 enc | **客户端 md5**，含 playingMs / attDuration*1000 / clipTime / 固定盐 | 是 | L2（视频报告已实测） |
| 视频 dtoken | 服务端下发 | 否 | L1 |

**一句话**：视频是"客户端自证进度"，文档是"服务端凭证回传"。文档任务点没有可伪造的时间维度，只有可重放的 jtoken。

---

## 4 完成态判定字段与幂等性

### 4.1 判定字段全景

| 候选字段 | 位置 | 实测值 | 可作判据？ | 说明 |
|---|---|---|---|---|
| attachments[i].job | cards mArg | **4/4 缺失** | 是（前端实际判据） | 存在 = 待完成需上报；缺失 = 已完成跳过上报（见 4.2） |
| defaults.isFiled | mArg.defaults | 0 | 是（短路开关） | ==1 时 finishJob() 直接 return，不发请求 |
| defaults.state | mArg.defaults | 0 | 是（短路开关） | ==1 同上 |
| attachments[i].isPassed | 附件 | **键不存在** | 否 | 文档附件没有该字段；照抄视频代码会拿到 undefined |
| mArg.attachments.length | — | A=1，C=1 | 否 | 只是任务点个数 |
| 章节页 ans-job-icon 计数 | studentstudy | 0 | 否 | 图标由 uParse 在 cards 运行时生成，静态章节页没有 |
| job/document 的 msg | 服务端 | "考核点已经完成" | 只能读，不能当"我刚完成" | 已完成与重复调用都返回它 |
| job/document 的 status | 服务端 | true | 同上 | 语义是"请求被接受"，不是"本次使其完成" |

### 4.2 前端完成态的真实判据：attachments[i].job

documentJob.js:231（函数名与语义相反，它判断的是"**已完成、无需再报**"）：

    function checkJobFinish() {
      try {
        if (sameOriginParentWindow.location.href.indexOf("isPortalVisit=true") > -1) return true;   // H5 门户不校验
        if (sameOriginParentWindow.location.pathname.indexOf('teacherstudy') != -1
         || sameOriginParentWindow.location.pathname.indexOf('mycourse/tch') != -1) return false;    // 教师视角
      } catch (e) { return false; }
      if (setting && setting.control && setting.attachments && setting.defaults.clazzId) {
        if (jobid.length == 0) return false;
        for (var index in setting.attachments) {
          var item = setting.attachments[index];
          var itemJobid = typeof item.jobid !== 'undefined' ? item.jobid : '';
          if (itemJobid.length != 0 && itemJobid == jobid && !(item.job)) return true;   // 无 job 键 = 已完成
        }
        return false;
      }
      return false;
    }

调用处一律 !checkJobFinish() && finishJob()，因此：

- attachments[i].job **缺失** → 返回 true → **不发请求**（已完成）；
- attachments[i].job **存在** → 返回 false → **发一次请求**（未完成）。

配套的 hasJobToFinish()（:262）以 (item.job) 为真返回 true，语义自洽：**item.job = 待办任务点对象**。

> 本环境 4 个 document 附件全部无 job 键，且 A 的服务端已回"考核点已经完成"，两者一致，可确认"无 job = 已完成"。
> 反向（有 job 时的完整结构）无样本，标 L3 待补。

### 4.3 幂等性

| 试验 | 次数 | 结果 |
|---|---|---|
| 完全相同的 8 参数 GET（jobid=1602382379304255 已完成任务点） | 4 次（间隔 2 s，跨两轮脚本） | **每次 200 / 45 B，响应体逐字节相同** |

结论：

- **服务端幂等**：已完成任务点重复上报不报错、不改状态、msg 不变；
- **前端幂等**：finishFlag（滚动只触发一次）+ checkJobFinish()（已完成根本不发）+ isFiled/state 短路，三重防重；
- **无时间戳、无 nonce**：同一 URL 可无限重放且结果恒定，说明没有防重放设计，安全性完全依赖 jtoken 与 (jobid, courseid, clazzid, knowledgeid) 的绑定校验（见第 6 节）。

---

## 5 未完成 / 已完成 两种账号状态下的接口返回差异

### 5.1 已实测（L1）

| 场景 | 请求 | 状态码 | 字节 | 响应体 |
|---|---|---|---|---|
| 任务点**已完成** | 正确 jobid + jtoken + kid + course + clazz | 200 | 45 | {"msg":"考核点已经完成","status":true} |
| **未登录** | 同参但无 Cookie | 200 | 40 | {"msg":"用户未登录","status":false} |
| **参数非法**（jtoken 错 / jobid 不存在 / id 错配 / 缺必填位） | 见第 6 节 | 200 | 39 | {"msg":"illegal params","status":false} |

### 5.2 未观测部分（必须标注为推断）

本账号下**不存在可上报的未完成文档任务点**：

- A 课程（cid=266910213）唯一 document 任务点 jobid=1602382379304255 已达完成态（服务端 45 B 回执 + 附件无 job 键）；
- C 课程（cid=224451327）的 5 个 document 任务点**顶层无 jobid**（仅 property._jobid 有值），前端 isJob() 恒 false，根本不上报，也不会产生"未完成 → 完成"迁移。

因此"未完成账号首次上报"的响应体文案**无法 L1 实测**。以下为推断（L3）：

- 首次成功预期形如 {"msg":"<其它文案>","status":true}，字节数可能不等于 45 B；
- status 语义是"本次请求被接受"，两种状态下都应为 true —— 依据：已完成回执里 status 也是 true，服务端没有第二个布尔位区分"刚刚完成 / 早就完成"；
- 失败态一律 status:false（illegal params、用户未登录两种均已实测）。

> 要拿到未完成态样本，只能在另一个**确有未完成文档任务点**的本人账号上复现，且必须接受"该动作会把任务点标记完成"的副作用，超出本次只读约束，故不做。

**实施建议**：判成功只读 status 布尔，不要按字节数（45/39/40）或 msg 文案分支，否则未完成态会误判。

---

## 6 参数校验与错误码矩阵（全部只读 GET 实测）

固定基线：jobid=1602382379304255、knowledgeid=1241505377、courseid=266910213、clazzid=154195197、jtoken=97eedbe6870f489464d54648bf3a47b2。该任务点已完成，故任何合法变体都不会改变账号数据。

| # | 变体 | 状态码 | 字节 | 响应 | 结论 |
|---|---|---|---|---|---|
| T1 | 基线完整 8 参数 | 200 | 45 | 考核点已经完成 / status:true | 基线 |
| T2 | jobid=0 | 200 | 39 | illegal params | jobid 必须为正整数且存在 |
| T3 | knowledgeid=0 | 200 | 39 | illegal params | kid 参与校验 |
| T4 | courseid=0 | 200 | 39 | illegal params | courseid 参与校验 |
| T5 | clazzid=0 | 200 | 39 | illegal params | clazzid 参与校验 |
| T6 | **省略 courseEngineInfo 整个参数位** | 200 | 45 | 正常 | 该参数可整体省略 |
| T7 | checkMicroTopic=false | 200 | 45 | 正常 | 值不校验 |
| T8 | microTopicId=123 | 200 | 45 | 正常 | 值不校验 |
| T9 | **无 Referer** | 200 | 45 | 正常 | Referer 不校验 |
| T10 | 换 host 到 mooc2-ans.chaoxing.com | **404** | 534 | HTML 404 页 | 该端点只在 mooc1 |
| T11 | **无 Cookie** | 200 | 40 | 用户未登录 / status:false | 登录校验先执行 |
| T12 | jtoken 全大写 | 200 | 45 | 正常 | **大小写不敏感**（后端归一化） |
| T13 | 追加未知参数 &_t=... | 200 | 45 | 正常 | 多余参数被忽略 |
| T14 | jtoken 同长度改末位 1 字符 | 200 | 39 | illegal params | jtoken 严格校验（但忽略大小写） |
| T15 | jtoken 空串 | 200 | 39 | illegal params | 必填 |
| T16 | jtoken = 32 个 0 | 200 | 39 | illegal params | 必须与该 jobid 绑定 |
| T17 | jobid=1602382379304000（幽灵 16 位号） | 200 | 39 | illegal params | jobid 与 jtoken 一一绑定 |
| T18 | knowledgeid=1241505378（同课程另一 kid） | 200 | 39 | illegal params | jobid 必须属于给定 kid |
| T19 | 三元组整体换成 C 课程、jobid 仍用 A | 200 | 39 | illegal params | jobid 必须属于给定 course/clazz |
| T20 | **省略 jtoken 参数位** | 200 | 39 | illegal params | 等同空 |
| T21 | **省略 knowledgeid 参数位** | 200 | 39 | illegal params | 必填 |
| T22 | **省略 jobid 参数位** | 200 | 39 | illegal params | 必填 |
| T23 | **省略 checkMicroTopic 参数位** | 200 | 45 | 正常 | 可整体省略 |
| T24 | 基线第 4 次重放 | 200 | 45 | 逐字节相同 | 幂等 |
| — | POST 同 URL（34 号报告历史记录，本轮未复测） | 405 | 779 | 错误页 | 只接受 GET |
| — | 34 号报告"去 checkMicroTopic 参数位 → 202/4599B" | 202 | 4599 | 提示页 | **本轮 T23 未复现**，触发条件存疑，降级 L3 |

**校验顺序**（由矩阵反推，L3 但一致性很强）：

    Cookie/登录  →  参数存在性 + 数字合法性  →  jobid ↔ jtoken ↔ (courseid, clazzid, knowledgeid) 绑定  →  任务点状态判断

证据：T14（改 jtoken）与 T1（已完成任务点）同参对照，只有前者 39 B，说明状态判断在绑定校验之后，且状态判断不会吞掉校验错误。

响应头（T1）：Content-Type: application/json;charset=utf-8；Set-Cookie 轮换 k8s / jrose / route，无风控标记头。

---

## 7 实测过的 URL 与状态码清单（L1）

domain 省略时为 mooc1.chaoxing.com。

| # | 方法 | URL | 状态码 | 字节 | 备注 |
|---|---|---|---|---|---|
| R1 | GET | /mooc-ans/knowledge/cards?clazzid=154195197&courseid=266910213&knowledgeid=1241505377&num=0&ut=s&cpi=567514089&v=20251204&mooc2=1&isMicroCourse=false&editorPreview=0 | 200 | 26901 | mArg 来源 |
| R2 | GET | /ananas/status/a6551d568174e8d870aee7b7d9fe99d3 | 200 | 755 | 无 dtoken / 无 duration |
| R3 | GET | /ananas/modules/pub/preview.html?objectid=a6551d568174e8d870aee7b7d9fe99d3&v=2024-0506-1322 | 200 | 9147 | 预览壳页 |
| R4 | GET | /mooc-ans/document/reading-record/get?classId=154195197&knowledgeId=1241505377&originJobId=1602382379304255&cpi=567514089 | 200 | 54 | {"msg":"获取成功","documentPage":"","status":true} |
| R5 | GET | 同上，originJobId=1648705627160452 | 200 | 54 | 同构，不校验归属 |
| R6 | GET | /mooc-ans/job/document?jobid=1602382379304255&knowledgeid=1241505377&courseid=266910213&clazzid=154195197&jtoken=97eedbe6...&checkMicroTopic=true&microTopicId=&courseEngineInfo=false | 200 | 45 | 首次幂等复测 |
| R7 | GET | /mooc-ans/knowledge/cards?...&knowledgeid=556027363&courseid=224451327&clazzid=154953027... | 200 | 27015 | C 课程，无顶层 jobid |
| R8 | GET | /mycourse/studentstudy?chapterId=1241505377&courseId=266910213&clazzid=154195197&cpi=567514089&enc=...&mooc2=1&hidetype=0&ut=s | 200 | 151416 | 章节页 |
| R9 | GET | /ananas/modules/pdf/index.html?v=2026-1204-2000 | 200 | 89377 | 文档落地页 |
| R11 | GET | /mycourse/studentstudyAjax?courseId=266910213&clazzid=154195197&chapterId=1241505377&cpi=567514089&microTopicId=0&cardIndex=0... | 200 | 18808 | cardcount=1 |
| R12 | GET | /mycourse/studentstudyAjax?...&chapterId=556027363&courseId=224451327&clazzid=154953027... | 200 | 18842 | 无 cardcount |
| M1 | GET | /ananas/modules/doc/index.html?v=2026-1204-2000 | 200 | 4844 | **无 documentJob、无 jobid** |
| M2 | GET | /ananas/modules/pdf/index-micro.html?v=2026-1204-2000 | 200 | 97740 | 微课版同构 |
| M3 | GET | /ananas/modules/read/index.html?v=2026-1204-2000 | 200 | 2420 | 跳 /mooc-ans/api/work?type=read |
| T1–T24 | GET | /mooc-ans/job/document?...（见第 6 节） | 200 | 39 / 40 / 45 | 参数矩阵 |
| T10 | GET | https://mooc2-ans.chaoxing.com/mooc-ans/job/document?... | 404 | 534 | 端点不存在 |

**未调用（越界，仅静态记录，本文不执行）**：

- POST /mooc-ans/document/reading-record/save（pdf/index.html:1808，仅 fid==1731 时由 postMessage 触发，写阅读页码）；
- POST /mooc-ans/course/phone/resourceToScreen（投屏）；
- GET /ananas/wpsview、/ananas/wpsview_mirror（Office 在线转换，重资源，未抓）。

---

## 8 实施要点（给采集 / 回放侧）

1. **入口不要自己拼 cards**：必须走 studentstudy → studentstudyAjax → cards，否则 enc 与 v 不匹配，cards 只回 791 B「无效的参数」。
2. **解析 mArg 必须配平花括号**，且先锚定 "mArg = {"（页内 mArg 出现 4 次，首个是 mArg = "";）。
3. **文档任务点的 jobid 取顶层，_jobid 取 property._jobid**；两者可能不一致（C 样本只有后者）。
4. **无顶层 jobid 一律不上报**（isJob() 恒 false），不要用 property._jobid 冒充。
5. **上报用 GET**；courseEngineInfo / checkMicroTopic / microTopicId / Referer 均可省略；但 jobid、jtoken、knowledgeid、courseid、clazzid 五者必须齐全且互相匹配。
6. **判成功只看 status 布尔**，不要按字节数或 msg 文案匹配（未完成态文案未知）。
7. **重复上报安全**（已完成幂等 45 B），但不要对未完成任务点做试探性调用——调用本身就是完成动作。
8. **.doc / .docx 无上报通道**（uParse 模板无 jobid、无 data；doc 模块页无 documentJob.js）；pptx / pdf 才有。
9. **jtoken 大小写不敏感**，但必须与该 jobid 及课程三元组绑定，不能跨 kid / 跨课程搬运。

---

## 9 证据文件

| 文件 | 内容 |
|---|---|
| docs/chaoxing-research/live/doc16_probe.json | R1–R8 首轮探针（状态码 / 字节 / 响应体） |
| docs/chaoxing-research/live/doc16_probe2.json | R9–R12 模块页与 ajax |
| docs/chaoxing-research/live/doc16_probe3.json | T1–T13 参数矩阵 |
| docs/chaoxing-research/live/doc16_probe4.json | U1–U7 jtoken 校验顺序 |
| docs/chaoxing-research/live/doc16_probe5.json | M1–M3 doc / micro / read 模块页 |
| docs/chaoxing-research/live/doc16_probe6.json | V1–V4 幂等复测 + 缺参 + 响应头 |
| docs/chaoxing-research/live/raw/doc16_*.html | cards A/C、pdf/doc/read 模块页、preview、ajax 原文 |
| docs/chaoxing-research/live/raw/tp_documentJob.js | 上报逻辑母本（290 行） |
| docs/chaoxing-research/live/raw/tp_ed_complete.js | ed_complete() / JC.completed() 桥接 |
| docs/chaoxing-research/live/raw/tp_ueditor_parse.js | uParse 模板分派 |
| docs/chaoxing-research/live/_doc16_probe*.py | 可复跑的只读探针脚本 |

> 全部探针均为纯 GET，请求间隔 ≥2 s，脚本中不含任何写操作。
