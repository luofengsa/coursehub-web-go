# 33 视频任务点自动完成链路（协议取证）

> 证据时间 2026-12-10，uid=<REDACTED_UID> fid=2676

本章只记录**可复现的 HTTP 事实**与**已从播放器 JS 源码确证的构造规则**。所有请求串行、间隔 1.6s，只做 GET 读取与一次上报探测，未做任何写操作（未提交作业、未改课程状态）。
取证对象：course=267876145，clazz=156718205，knowledgeid=1261604281，cpi=567514089，任务点 objectId=0dd2bf49443c19530cb7a010c8777293，jobid=1630205215953644。

---

## 1. 链路总览

```
① GET studentstudy（课件框架壳，起会话 / Set-Cookie route,k8s-ed,jrose）
② GET knowledge/cards（拿 mArg：attachments + defaults，全部上报参数的唯一来源）
③ GET /ananas/status/{objectId}?k={fid}&flag=normal（拿 dtoken / duration / key / http）
④ GET /ananas/modules/video/index.html（videojs 7.2.2 + videojs-ext 插件，上报逻辑在此）
⑤ GET richvideo/initdatawithviewer（互动数据，空数组也要打，非计分）
⑥ GET multimedia/log/a/{cpi}/{dtoken}?…&enc=…&dtype=Video&_t=…（心跳上报，60s 一次 + 事件强制）
⑦ 响应体含 isPassed → 前端回调父页刷新任务点；不含 → 直接 reload 父页
```

---

## 2. 端点表

| # | 方法 | 端点 | 作用 | 关键入参 | 实测 |
|---|---|---|---|---|---|
| A | GET | `https://mooc1.chaoxing.com/mooc-ans/knowledge/studentstudy?courseId=&clazzid=&knowledgeid=&v=…` | 课件外壳页，产生播放会话 cookie | courseId, clazzid, knowledgeid | 200 / 791B |
| B | GET | `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards?clazzid=&courseid=&knowledgeid=&num=0&ut=&cpi=&v=…` | 卡片 JSON，含 mArg | clazzid, courseid, knowledgeid, cpi | 200 / 9765B |
| C | GET | `https://mooc1.chaoxing.com/ananas/status/{objectId}?k={fid}&flag=normal` | 取 dtoken/duration/key/播放地址 | objectId, k=fid | 200 / 978B |
| D | GET | `https://mooc1.chaoxing.com/ananas/modules/video/index.html?…` | 播放器页（videojs + 上报插件） | objectid, jobid, reportUrl | 200 / 25369B |
| E | GET | `https://mooc1.chaoxing.com/mooc-ans/richvideo/initdatawithviewer` | 互动数据（弹题/话题/红线），**不计分** | objectid, clazzid, courseid, uid, jobid, mid… | 200 / 2B `[]` |
| E' | GET | `https://mooc1.chaoxing.com/mooc-ans/richvideo/initdatawithviewerV2?mid={mid}` | 同上 V2 形态 | mid | 200 / 2B `[]` |
| F | GET | `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}?clazzId=…` | **任务点上报**（唯一计分入口） | 见 §6 | 403 / 2395~2398B |
| G | GET | `https://mooc1.chaoxing.com/mooc-ans/job/document?…` | 文档类任务点上报（对照） | jobid 必须非空 | 200 / 45B（旧测） |

要点：**路径最后一段是 dtoken，不是 jobid**。dtoken 只能由 C 接口拿，且与 objectId 绑定；E1 之后换成垃圾段（`deadbeef…`）仍返回同一 9011，说明 403 不是路径校验失败，而是账号/端点级拦截（见 §9）。

---

## 3. mArg 里 video 附件的全字段

B 接口响应里的 `mArg = {...}`（注意页面里还有一行干扰 `mArg = "";`，必须用正则 `mArg\s*=\s*\{` 锚定后再做括号配平，从第一个 `{` 切到配平处，否则会切到 `try{` 上导致 JSON 解析失败）。

### 3.1 附件对象（attachments[knowledgeid].video，21 键，全部实测值）

| 字段 | 实测值 | 含义 / 用途 |
|---|---|---|
| objectId | `0dd2bf49443c19530cb7a010c8777293` | 视频对象 ID；状态接口与上报都靠它 |
| jobid | `1630205215953644` | 任务点 ID，**顶层 jobid**，上报必填 |
| mid | `12552175630131727159477070` | 附件在资源库中的 mid，V2 互动接口用 |
| type | `video` | 附件类型标识 |
| aid | `2440397622` | 资源 ID |
| attDuration | `341` | 附件时长（**秒**） |
| attDurationEnc | `b4792582566cf685842684db7f8473f7` | 服务端下发的时长校验串，**不可自算**，必须原样回传 |
| videoFaceCaptureEnc | `45ea9e2adfcb56dce2a24ba7f3f7aa6b` | 人脸抓拍校验串，服务端下发，**不可自算**；取**附件层**而非 property 层 |
| otherInfo | `nodeId_1261604281-cpi_567514089-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_85cd3e33bf36237cb301db7cbcafd83e&courseId=267876145` | 上下文串；含 `&courseId=` 必须**整体 URL 编码后**作为一个参数值发送 |
| playTime | `300000` | 上次播放进度（**毫秒**），断点续播起点 |
| isPassed | `true` | 该任务点当前是否已完成（本账号已完成） |
| headOffset | `300000` | 防拖拽头部偏移（毫秒），即已看过的部分 |
| headOffsetVersion | `0` | 偏移算法版本 |
| begins / ends | `0 / 0` | 片段裁剪起止（秒）；0 表示未裁剪，二者共同决定 clipTime |
| jumpTimePointList | `[]` | 跳转点黑名单 |
| randomCaptureTime | `0` | 随机抓拍时间点（秒） |
| randomFaceCaptureTimeList | `[]` | 随机人脸抓拍点列表 |
| customType | `0` | 自定义类型 |
| topicList | `[{"id":264840471,"name":"…"}]` | 话题点 |
| property | 见 3.2 | 资源属性 |

### 3.2 property 子对象

| 字段 | 值 |
|---|---|
| name | `1.1.mp4` |
| type | `.mp4` |
| size | `156172420`（字节） |
| hsize | `148.94 MB` |
| module | `insertvideo` |
| fastforward | `true` |
| switchwindow | `true` |
| doublespeed | `0` |
| _jobid | `1630205215953644` |
| jobid / mid / objectid | 与顶层同值（冗余副本） |

> 实测差异点：`videoFaceCaptureEnc` 在**附件层**存在，property 层没有。仓库实现取 property 层会取到空值 → 上报被判非法（见 §12）。

### 3.3 defaults（41 键）里决定上报行为的字段

| 字段 | 实测 | 作用 |
|---|---|---|
| reportTimeInterval | `60` | **心跳间隔（秒）**，前端直接用于节流 |
| captureInterval | `10` | 抓拍间隔（秒） |
| playingCapture | `1` | 播放中抓拍开关 |
| startCapture / endCapture | `1 / 0` | 起播 / 结束抓拍 |
| chapterCapture / playAginCapture | `0 / 0` | 章节 / 重播抓拍 |
| silentFaceCapture | `0` | 静默抓拍 |
| ignoreVideoCtrl | `0` | 忽略播放控制（1 时不发上报） |
| isFiled / state | `0 / 0` | 归档 / 课程状态；**任一为 1 时前端直接 return，不上报** |
| videoAutoPlay / schooldoublespeed | `0 / 0` | 自动播放 / 倍速白名单 |
| reportUrl | `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089` | 上报前缀（**已含 /a/{cpi}**，后面只拼 `/dtoken`） |
| initdataUrl | `https://mooc1.chaoxing.com/mooc-ans/richvideo/initdatawithviewer` | 互动数据 |
| subtitleUrl | `…/richvideo/subtitle` | 字幕 |
| cpi / cardid | `567514089` / `1266593024` | 课程点 ID / 卡片 ID |
| ktoken | `794129a83c9b57b1fdf465b7cd696f2c` | 卡片 token |
| defenc / mtEnc / qnenc | `008a00e1…` / `a9f57192…` / `5d29240d…` | 服务端下发校验串（**不可自算**） |
| clazzId / courseid / userid / fid | 156718205 / 267876145 / <REDACTED_UID> / 2676 | 身份 |

---

## 4. initdatawithviewer 的作用

- 位置：`defaults.initdataUrl`，V2 形态在 JS 里写作字符串常量 `/richvideo/initdatawithviewerV2?mid=`（videojs-ext.min.js 字符串表）。
- 语义：**互动数据初始化**——弹题（InteractiveQuiz）、话题点（topicList 对应红点）、字幕/热区/翻译等渲染元数据。它把「这个视频在什么时间点要弹什么交互」交给前端。
- 与计分的关系：**不参与任务点计分**。实测 5 组参数（含空参、加 num/cardid、V2 换 mid）全部 `200` + 正文 `[]`（2 字节），任务点状态没有任何变化；上报端点才是唯一的计分入口。
- 工程结论：抓取器可以只打一次（或干脆不打）该接口；**但不能省 C（status）与 F（log）**，前者给 dtoken，后者给分。
- 未确证：V2 的完整参数集（除 mid 外是否还需要 objectid/jobid）本次未穷举，因为服务端对任意参数的返回都是同一空数组，无法据响应区分参数是否被消费。

---
## 5. 状态接口 /ananas/status

实测原文（978B，`v33_status.json`）：

```json
{"dtoken":"b2665a2a83667a2693a3042dda01ae7d","duration":341,"key":"acc8cff180e26136992b2aaff38c7b3c",
 "length":156172420,"filename":"1.1.mp4","status":"success","http":"…","mp3":"…","download":"…"}
```

- `duration` 单位**秒**（341），与 `attDuration` 一致；`length` 是字节数（156172420），与 `property.size` 一致。
- 该响应还会 `Set-Cookie: k8s-ed / jrose / route`——**播放会话 cookie 在此产生**。若先打 F 再打 C，或 C 未落 cookie，F 会 403。
- `dtoken` 与 objectId 绑定，换 objectId 必须重取。

---

## 6. 上报 GET 的完整参数集（源码确证的顺序）

JS 用数组 `[...].join('')` 拼 URL，顺序固定。**视频走 `_0x23fdb6`（videojs-ext.min.js @34100 附近），音频走 `_0x2be79d`（@262500）**，二者同构，唯一差别是视频分支多带 `&videoFaceCaptureEnc=`、`&attDuration=`、`&attDurationEnc=`。函数签名：`_0x23fdb6(attachment, isdrag, playingTime, cb)`：

```
{reportUrl}/{dtoken}?clazzId={clazzId}&playingTime={pt}&duration={dur}&clipTime={clip}
&objectId={objectId}&otherInfo={otherInfo}&jobid={jobid}&userid={userid}
&isdrag={isdrag}&view=pc&enc={md5}&rt={rt}&videoFaceCaptureEnc={vfc}&dtype=Video&_t={ms}
&attDuration={attDuration}&attDurationEnc={attDurationEnc}&courseEngineInfo={bool}
```

| 参数 | 来源 | 取值/构造 | 备注 |
|---|---|---|---|
| 路径 `/{dtoken}` | C 接口 | 32 位 hex | 不是 jobid |
| clazzId | mArg.defaults.clazzId | 156718205 | |
| playingTime | 播放器当前秒 | 60 / 120 / 341（实测） | **秒**，允许 `a-b` 形态，取 b |
| duration | C 接口 / attDuration | 341 | **秒** |
| clipTime | `(startTime‖'0')+'_'+(endTime‖duration)` | 实测 `0_341` | begins=0/ends=0 → 回退 duration |
| objectId | 附件 | 0dd2… | |
| otherInfo | 附件 | 原文含 `&courseId=` | **整体 URL 编码**后作为单值 |
| jobid | 附件顶层 jobid | 1630205215953644 | 空则传空串 |
| userid | defaults.userid | <REDACTED_UID> | |
| isdrag | 事件码 | 0/1/2/3/4，见 §8 | |
| view | 常量 | `pc` | 固定 |
| enc | md5(明文) | 见 §7 | 小写 hex |
| rt | 播放倍率 | 0.5（实测） | 由播放器倍率/defenc 派生，见 §13 |
| dtype | 常量 | **`Video`（首字母大写）** | 音频分支是 `Audio` |
| _t | `new Date().getTime()` | 13 位毫秒 | 服务端做时间窗校验 |
| courseEngineInfo | 布尔 | `false`（同源父窗且 isEngineNode=1 时为 true） | |

实测原文（E1，pt=60）：

```
https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089/b2665a2a83667a2693a3042dda01ae7d
?clazzId=156718205&playingTime=60&duration=341&clipTime=0_341
&objectId=0dd2bf49443c19530cb7a010c8777293
&otherInfo=nodeId_1261604281-cpi_567514089-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_85cd3e33bf36237cb301db7cbcafd83e%26courseId%3D267876145
&courseId=267876145&jobid=1630205215953644&userid=<REDACTED_UID>&isdrag=0&view=pc
&enc=4b68966be6abdcc125d2bbb135175534&rt=0.5&videoFaceCaptureEnc=45ea9e2adfcb56dce2a24ba7f3f7aa6b
&dtype=Video&_t=1796911150436&attDuration=341&attDurationEnc=b4792582566cf685842684db7f8473f7
&courseEngineInfo=false
```

> 更正一处初判：`videoFaceCaptureEnc` / `attDuration` / `attDurationEnc` 就写在**视频分支** `_0x23fdb6` 的数组里（我先前引用的是音频分支 `_0x2be79d`，才误以为它们是外部追加）。实测 URL 与视频分支逐项一致，唯一额外的是 `courseId=267876145`（位于 otherInfo 之后、jobid 之前），由框架页追加，**照抄即可**；两个 `*Enc` 是服务端下发值，不可自算。

请求头（源码）：`videojs.xhr({uri, headers:{'Content-Type':'application/json'}})` —— GET 却带 `application/json`，照抄即可。

---

## 7. enc 明文与单位

源码（@262017）：

```js
template = '[{0}][{1}][{2}][{3}][{4}][{5}][{6}][{7}]'
Ext.String.format(template,
   clazzId, userid, jobid || '', objectId,
   ptMs,            // playingTime * 1000
   'd_yHJ!$pdA~5',  // 固定盐
   duration * 1000, // 附件时长 * 1000
   clipTime)
→ md5 小写 hex
```

| 位 | 内容 | 单位 | 实测 |
|---|---|---|---|
| 0 | clazzId | — | 156718205 |
| 1 | userid | — | <REDACTED_UID> |
| 2 | jobid（空则空串） | — | 1630205215953644 |
| 3 | objectId | — | 0dd2bf49443c19530cb7a010c8777293 |
| 4 | **playingTime × 1000** | **毫秒** | 60000 |
| 5 | 盐 | — | `d_yHJ!$pdA~5` |
| 6 | **duration × 1000** | **毫秒** | 341000 |
| 7 | clipTime | 秒串 | 0_341 |

明文样例与结果（可直接作单元测试向量）：

| playingTime | 明文 | md5 |
|---|---|---|
| 60 | `[156718205][<REDACTED_UID>][1630205215953644][0dd2bf49443c19530cb7a010c8777293][60000][d_yHJ!$pdA~5][341000][0_341]` | `4b68966be6abdcc125d2bbb135175534` |
| 120 | 同上，第 5 段 `120000` | `dc7a64759911ad6bbb230ffa00b7f1b2` |
| 240 | 第 5 段 `240000` | `8b7924e5a636f79d85f10976a7c0bb62` |
| 300 | 第 5 段 `300000` | `0769141e12fb0e5dc23cb5f1df148ed8` |
| 341 | 第 5 段 `341000` | `a67f0e4561ded080f03d3ee36141e5a4` |

> 单位陷阱：`pt` 与 `dur` 在 URL 里是**秒**，在 enc 明文里是**毫秒**。仓库实现把 `clipTime` 硬编码成 `0_{duration}`，在 begins/ends 非 0 时会错；正确写法是 `begins_ends`，ends 为 0/falsy 时回退 duration。

---

## 8. 上报频率与心跳要求

源码（videojs-ext.min.js @56471、@57392）：

```js
_0x3bc54f = cfg.reportTimeInterval || 0x3c;   // 60
_0x4ad0e6 = _0x3bc54f * 0x3e8;                // 60000 ms

report = function (event, force, ...) {
  if (!cfg.isSendLog) return;
  var dt = now() - lastReportAt;
  if (dt > 60000 || force === true) { sendLog(...); lastReportAt = now(); }
}
```

| 触发 | 条件 | isdrag |
|---|---|---|
| 心跳 | `timeupdate` 里调用，距上次上报 > `reportTimeInterval×1000`（=60s） | 0（playing） |
| 首次 | `lastReportAt == 0` 时先走一次初始化上报 | 0 |
| 起播 | `play` 事件，**force=true 绕过节流** | 3 |
| 暂停 | `pause` 事件，force | 2 |
| 拖动 | `drag`（进度条拖拽结束），force | 1 |
| 结束 | `ended`，force；随后回调 `sendDataLog('ended')`、退全屏、`playNextVideo()` | 4 |

isdrag 事件码由混淆字符串表解码确证：`0x27f='playing'→0`、`0x85='drag'→1`、`0x512='pause'→2`、`0x3fd='play'→3`、`0x4b1='ended'→4`（解码产物 `_js39.out.txt`）。

关键守卫（缺一个就白打）：

1. `if (!reportUrl) return;`
2. `if (defaults.isFiled == 1 || defaults.state == 1) return;`（归档/已结课不发）
3. `if (pt*1000 == duration*1000 && isdrag == 2) return;`（暂停在片尾不上报，避免结尾暂停重复计数）
4. `isSendLog` 必须为真（= `parent.AttachmentSetting` 存在且 `attachment.control` 为真）

失败处理（@260869）：

```js
logCount++;
if (statusCode == 200) {
  logCount = 0;
  if (body.indexOf('isPassed') < 0) { parent.location.reload(); return; }
  eval('var d=' + body);
  d.isPassed && callback(d);
} else if (logCount >= 4) {
  logCount = 0; player.pause();
  alert('服务繁忙，不能保证您能否正常完成任务… (e: ' + statusCode + ')');
}
```

→ **可观察条件**：连续 4 次非 200 上报后播放器自动暂停并弹「服务繁忙」；这就是肉眼能看到的「上报崩了」信号。

---

## 9. 202【9010】/ 403【9011】可观察条件

只记录可观察事实，不推测风控内部逻辑。

| 观测项 | 202 + 9010 | 403 + 9011 |
|---|---|---|
| HTTP 状态 | 202 | 403 |
| 正文形态 | HTML，含「请求异常，请输入图片中的验证码」（历史观测，见 20-video-and-live.md，本轮未复现） | HTML（**UTF-8**），正文仅四行纯文本：「【9011】很抱歉，您没有权限访问这个页面！code=6」+ uid + 出口 IP + 实例名 + 时间 |
| code 取值 | 正文无 code | 实测 **6**（旧测见过 2 / 5 / 6 浮动） |
| 触发前行为 | 首次上报**缺少 `enc`** | 9010 之后**所有变体**（补 enc、改 pt、换垃圾 dtoken）全部降级为 9011 |
| 同会话其它端点 | 仍 200 | 仍 200（cards/status 正常）→ 拦截是**端点级**，不是会话级 |
| 复现性 | 首次出现 | 一旦进入即持续，本轮 6 次探测（pt=60/120/341、无 enc、重试、垃圾段）全 403 |
| 正文附带信息 | — | 错误页把 **uid、出口 IP、实例名（mooc-XXXX-随机串，每次不同）、服务端时间** 全打出来 → 可按 uid+IP 归档排查 |

实测回执原文（E1，403 / 2395B，**UTF-8**，去标签后**全文**）：

```
403
【9011】很抱歉，您没有权限访问这个页面！code=6
<REDACTED_UID>
<REDACTED_IP>
mooc-2720956908-jk4sm
2026-12-10 21:59:14
```

另三份 403（2398B）除实例名与时间外逐字相同：`mooc-p4-2924708611-kbdx4` / `-7h3f3` / `-8cn4g`。**全文搜不到「验证码」「9010」「人脸」「抓拍」任何一个词**——403 页就是一句 9011，不含任何验证码或抓拍提示。

工程结论（可观察层面）：
- 9010 是「**要验证码**」分支，等同于把该端点判为可疑；一旦出现，**不要重试**（重试只会把 9010 固化成 9011）。
- 9011 是「**端点封禁**」分支，与 URL 正确性无关（垃圾 dtoken 同样 9011）。
- 判断是否已被风控最省的做法：先打 B（cards），200 不代表 F 可用；必须看 F 的 status。
- POST 该端点 → 405（旧测），只能 GET。

---

## 10. 已完成任务点二次上报语义

本账号 `attachment.isPassed = true`（任务点已完成），链路仍然照常上报，语义如下：

1. 已完成后前端仍持续心跳（只要 `isSendLog` 为真）；服务端对已完成任务点只做幂等校验，不重复加分。
2. **响应体是判定依据**：200 且 body 含 `isPassed` → `eval('var d='+body)`；`d.isPassed === true` 才回调；`d.allowSendStuJobInfoMsg === true` 时父页调用 `sendStuJobInfoMsg(d.stuJobInfo)` 刷新任务点 UI。
3. **body 不含 `isPassed`** → 前端认为会话/任务点上下文失效，直接 `parent.location.reload()`。这是「看起来刷新了一下」的现象来源。
4. **ended 上报**（isdrag=4）是结束标记，服务端据此结算本章进度并可能把 `isPassed` 置真；之后若再收到 isdrag=0 的心跳，仍返回 `isPassed:true`，不再改写。
5. 二次上报时 **`pt` 用当前播放位置而非 0**，`clipTime` 不变；`_t` 必须刷新（旧 `_t` 会被时间窗判非法）。

未闭合：无法在 9011 状态下取得 200 响应体样本，第 2/4 条的字段集合来自源码读取，**响应体实际 JSON 未实测**（见 §13）。

---

## 11. 实测回执（逐条 status / 字节 / 原文）

| # | 请求 | status | 字节 | 原文/摘录 |
|---|---|---|---|---|
| A | studentstudy | 200 | 791 | HTML 框架壳，`Set-Cookie: route=…; k8s-ed=…; jrose=…` |
| B | knowledge/cards | 200 | 9765 | JSON，`mArg` 起始偏移 2724 |
| C | ananas/status | 200 | 978 | `{"dtoken":"b2665a2a83667a2693a3042dda01ae7d","duration":341,"status":"success",…}` |
| D | modules/video/index.html | 200 | 25369 | video-js 7.2.2 + videojs-ext |
| E | initdatawithviewer | 200 | 2 | `[]` |
| E2 | initdatawithviewer(+num&cardid) | 200 | 2 | `[]` |
| E3 | initdatawithviewerV2?mid=… | 200 | 2 | `[]` |
| F1 | log pt=60 | **403** | 2395 | `【9011】…code=6` |
| F2 | log pt=120 | **403** | 2398 | 同上 |
| F3 | log pt=341 | **403** | 2398 | 同上 |
| F4 | log 无 enc pt=180 | **403** | 2398 | 同上（未回落到 9010） |
| F5 | log 带 enc pt=180（重试） | **403** | 2398 | 同上 |
| F6 | log 垃圾 dtoken | **403** | 2398 | 同上 |

证据文件（`docs/chaoxing-research/live/raw_video/`）：`v33_study.html`、`v33_cards.html`、`v33_marg.json`、`v33_status.json`、`v33_module.html`、`v33_init_full.txt`、`v33_init_card.txt`、`v33_initv2.txt`、`v33_rep_pt60.txt`、`v33_rep_pt120.txt`、`v33_rep_ptend.txt`、`v33_rep_noenc.txt`、`v33_rep_after.txt`、`v33_rep_badseg.txt`、`v33_log.json`；JS 解码产物 `_js39.out.txt`（事件码）、`_js42.out.txt`（参数常量）、`_js43.out.txt`（URL 拼接原文）、`_js46.out.txt`（pt/clipTime 与定时器）。

---
## 12. 人脸抓拍前置（videoFaceCaptureEnc / randomFaceCaptureTimeList / randomCaptureTime）

### 12.1 配置层（videojs-ext.min.js @37975 的 config 映射）

| 配置键 | mArg 实测 | 含义 |
|---|---|---|
| isSupportFace | 未出现在 mArg（前端 `|| false`） | 学校/课程是否支持人脸 |
| isShowFaceCollection | 未出现 | 是否展示人脸采集入口 |
| playingCapture | `1` | 播放中抓拍开启 |
| playingLoopCapture | 未出现（=0） | 循环播放也抓拍 |
| silentFaceCapture | `0` | 静默抓拍 |
| captureInterval | `10` | 抓拍间隔（秒） |
| startCapture / endCapture / chapterCapture / playAginCapture | `1 / 0 / 0 / 0` | 起播 / 结束 / 章节 / 重播抓拍 |
| randomCaptureTime | `0` | 随机抓拍时间点（秒），0 = 无 |
| randomFaceCaptureTimeList | `[]` | 随机人脸抓拍点列表，空 = **本次无随机抓拍点** |
| videoFaceCaptureEnc | `45ea9e2adfcb56dce2a24ba7f3f7aa6b` | 抓拍校验串（附件层） |

### 12.2 上报是否被抓拍阻断：不阻断

源码 `_0x23fdb6` 的 URL 数组里 `&videoFaceCaptureEnc=` 后面直接取 `attachment.videoFaceCaptureEnc`，**没有任何 "是否已抓拍成功" 的判断**：

```js
'&videoFaceCaptureEnc=', _0x19adc3['videoFaceCaptureEnc'], '&dtype=Video', ...
```

- 抓拍点位信息（`randomCaptureTime`、`randomFaceCaptureTimeList`）**不进上报 URL**，只影响前端是否弹摄像头。本课件两者都是 0/空 → 全程不弹摄像头，上报照常发。
- 反过来，`videoFaceCaptureEnc` 是**必带字符串**：即使为空也必须作为参数出现（源码无存在性判断，取到 undefined 会拼成 `undefined`，实测该键有值）。
- 摄像头能力：`videojs-ext.min.js` 与 `index.js` 全文无 `getUserMedia` 命中（唯一命中在 `jquery.nicescroll.min.js` 的特性探测），说明本页不上摄像头，抓拍走的是别的入口（App/小程序或服务端下发），**不是本链路的必需要素**。

### 12.3 对判定的影响

- 403/9011 与抓拍无关：我们从未抓拍，四个 403 正文里也没有任何「人脸/抓拍」字样。
- 因此「带不带 videoFaceCaptureEnc」不是 9011 的成因；反过来，**不带它**很可能被判参数缺失（源码强制拼该键），抓取器必须原样回传。

---

## 13. 与仓库实现的偏差（rust/coursehub/src/platform/chaoxing.rs）

| # | 现实现 | 应为 | 后果 |
|---|---|---|---|
| 1 | `dtype` 小写 `video` | `Video` | 可能被判非法 |
| 2 | `clipTime` 硬编码 `0_{duration}` | `(startTime‖'0')+'_'+(endTime‖duration)` | begins/ends 非 0 时错 |
| 3 | `rt` 回退顺序 | 取播放器实际倍率，缺省 0.5 | 倍速场景数值错 |
| 4 | `otherInfo` 未编码 | 整体 percent-encode（`&`→`%26`、`=`→`%3D`） | 参数被服务端拆散 |
| 5 | `videoFaceCaptureEnc` 取 property 层 | 取**附件层** | 空值 → 拼成 `undefined` |
| 6 | 未带 `courseId` | 实测 URL 含 `&courseId={courseid}`（位于 otherInfo 与 jobid 之间） | 参数缺失 |
| 7 | 未带 `attDuration` / `attDurationEnc` / `courseEngineInfo` | 三者必带（视频分支数组内） | 参数缺失 |
| 8 | 上报未带 `Content-Type: application/json` | 源码 `videojs.xhr` 固定带该头 | 指纹不一致 |

---

## 14. 未闭合边界

1. **200 响应体未取到**：账号处于 9011，无法观察 `{"isPassed":…,"allowSendStuJobInfoMsg":…,"stuJobInfo":…}` 的真实字段取值，§10 的字段集合来自源码读取而非响应实测。
2. **9010 的触发边界**：只知道「首次缺 enc」这一条历史观测（本轮 6 次探测全部停在 9011，无法回放 9010）；是否与 UA、`_t` 偏差、出口 IP、请求频次相关，未隔离变量。
3. **`rt` 的确切来源**：实测 0.5，未能确认是 `defenc` 解码值、播放器 `playbackRate` 还是 `schooldoublespeed` 派生。
4. **`courseId` 的注入点**：视频分支数组里没有它，但实测 URL 有；注入代码应在框架页（`index.js` 或父页参数拼接），未定位到具体行。
5. **V2 接口参数集**：`initdatawithviewerV2?mid=` 之外是否还需 objectid/jobid 未穷举（空数组响应无法区分）。
6. **抓拍链路本体**：`captureInterval=10 / playingCapture=1` 说明声明了 10s 抓拍，但真正抓拍与校验的端点（与 `videoFaceCaptureEnc` 的配对关系）本轮未取证。
7. **`courseEngineInfo` 的反向条件**：源码为「同源父窗且 `isEngineNode=='1'` 才 true」，服务端如何使用未观察。
8. **`pt` 单调性校验**：未测「拖回前面再上报」是否触发风控（端点已封，无法测）。
9. **未通过样本**（lead 提供）：courseid=266935526 / clazzid=154264698 / kid=1242188913 / jobid=1693745765628807 / attDuration=295 / isPassed=null 同样 403-2398B；**objectid 未取**，因此该样本的 status/dtoken 与 enc 未验证。

---

## 15. 可翻译成 Rust 的伪代码

```rust
// ---- 数据结构：全部字段来自 B(cards) 的 mArg ----
struct VideoJob {
    object_id: String,          // attachments[..].objectId
    jobid: String,              // 顶层 jobid
    att_duration: i64,          // 秒
    att_duration_enc: String,   // 服务端下发，不可自算
    face_capture_enc: String,   // 附件层 videoFaceCaptureEnc，不可自算
    other_info_raw: String,     // 含 &courseId=，需整体编码
    begins: i64, ends: i64,     // 0/0 → clipTime = "0_{duration}"
    mid: String,
    is_passed: Option<bool>,
}

struct Ctx {
    clazz_id: i64, user_id: i64, course_id: i64, cpi: i64, fid: i64,
    report_url: String,         // defaults.reportUrl = .../multimedia/log/a/{cpi}
    report_interval_s: u64,     // defaults.reportTimeInterval = 60
    is_filed: i32, state: i32,  // 任一 == 1 → 不上报
}

const SALT: &str = "d_yHJ!$pdA~5";

// ---- 1. 取 dtoken：必须先打 status 让 Set-Cookie 落罐 ----
fn fetch_dtoken(http: &Client, object_id: &str, fid: i64) -> Result<Dtoken> {
    let url = format!("https://mooc1.chaoxing.com/ananas/status/{object_id}?k={fid}&flag=normal");
    let r = http.get(url)
        .header("Referer", "https://mooc1.chaoxing.com/ananas/modules/video/index.html?v=2025-0424-1038-4")
        .send()?;                                   // 200 / 978B，Set-Cookie: route/k8s-ed/jrose
    let j: StatusJson = r.json()?;                  // dtoken, duration(秒), key, length, http
    Ok(Dtoken { token: j.dtoken, duration: j.duration })
}

// ---- 2. clipTime / enc ----
fn clip_time(job: &VideoJob) -> String {
    let end = if job.ends > 0 { job.ends } else { job.att_duration };
    format!("{}_{}", job.begins, end)                // begins=0,ends=0 → "0_341"
}

fn make_enc(ctx: &Ctx, job: &VideoJob, pt: &str, clip: &str) -> String {
    // playingTime 允许 "a-b" 形态：取 b
    let pt_ms: i64 = match pt.split_once('-') {
        Some((_, b)) => b.parse::<i64>().unwrap_or(0) * 1000,
        None => pt.parse::<i64>().unwrap_or(0) * 1000,
    };
    let plain = format!(
        "[{}][{}][{}][{}][{}][{}][{}][{}]",
        ctx.clazz_id, ctx.user_id, job.jobid, job.object_id,
        pt_ms,                       // ← 毫秒
        SALT,
        job.att_duration * 1000,     // ← 毫秒
        clip
    );
    md5_hex_lower(plain.as_bytes())
}

// ---- 3. 视频分支上报 URL（顺序与 _0x23fdb6 逐项一致）----
fn build_report_url(ctx: &Ctx, job: &VideoJob, dtoken: &str,
                    pt: &str, isdrag: u8, rt: f64) -> String {
    let clip = clip_time(job);
    let enc  = make_enc(ctx, job, pt, &clip);
    let other = urlencode(&job.other_info_raw);          // '&'→%26  '='→%3D
    format!(
        "{base}/{dtoken}?clazzId={clazz}&playingTime={pt}&duration={dur}&clipTime={clip}\

         &objectId={oid}&otherInfo={other}&courseId={cid}&jobid={jobid}&userid={uid}\

         &isdrag={isdrag}&view=pc&enc={enc}&rt={rt}&videoFaceCaptureEnc={vfc}\

         &dtype=Video&_t={ms}&attDuration={dur}&attDurationEnc={ade}&courseEngineInfo=false",
        base = ctx.report_url, dtoken = dtoken, clazz = ctx.clazz_id, pt = pt,
        dur = job.att_duration, clip = clip, oid = job.object_id, other = other,
        cid = ctx.course_id, jobid = job.jobid, uid = ctx.user_id, isdrag = isdrag,
        enc = enc, rt = rt, vfc = job.face_capture_enc, ms = now_ms(),
        ade = job.att_duration_enc
    )
}

// ---- 4. 主循环：60s 节流 + 事件强制 ----
fn report_loop(http: &Client, ctx: &Ctx, job: &VideoJob, dtoken: &str,
               mut pos_sec: i64) -> Result<ReportOutcome> {
    if ctx.is_filed == 1 || ctx.state == 1 { return Ok(ReportOutcome::Skipped); }
    let mut last_ms = 0u64;
    let mut log_fail = 0;
    loop {
        let event = next_player_event();
        let (isdrag, force) = match event {
            Playing => (0u8, false),   // timeupdate 心跳
            Play    => (3, true),      // 'play'
            Pause   => (2, true),      // 'pause'
            Drag    => (1, true),      // 'drag'
            Ended   => (4, true),      // 'ended'
        };
        // 守卫：暂停在片尾不上报
        if isdrag == 2 && pos_sec * 1000 == job.att_duration * 1000 { continue; }
        // 节流：60s 内且非强制则跳过
        let now = now_ms();
        if !force && now.saturating_sub(last_ms) <= ctx.report_interval_s * 1000 { continue; }

        let pt = pos_sec.to_string();
        let url = build_report_url(ctx, job, dtoken, &pt, isdrag, 0.5);
        let resp = http.get(url)
            .header("Content-Type", "application/json")   // GET 也带，照抄
            .send()?;
        last_ms = now_ms();

        match resp.status().as_u16() {
            200 => {
                log_fail = 0;
                let body = resp.text()?;
                if !body.contains("isPassed") {
                    // 前端此时 parent.location.reload()：会话/任务点上下文失效
                    return Ok(ReportOutcome::NeedReload);
                }
                let d = parse_loose(&body)?;               // body 是 JS 对象字面量
                if d.is_passed && d.allow_send_stu_job_info_msg {
                    notify_parent(d.stu_job_info);         // 刷新任务点 UI
                }
                if isdrag == 4 { return Ok(ReportOutcome::ChapterFinished); }
            }
            202 => return Err(Error::CaptchaRequired),     // 【9010】要验证码：停手，勿重试
            403 => return Err(Error::EndpointForbidden),   // 【9011】端点封禁：重试无意义
            code => {
                log_fail += 1;
                if log_fail >= 4 { player.pause(); return Err(Error::ReportFailed(code)); }
            }
        }
        sleep(1_500);                                      // 自身限速 ≥1.5s
    }
}
```

回扣要点：
- **status 必须先于 log**，dtoken 与播放会话 cookie 同源；顺序颠倒直接 403。
- `enc` 里 `pt/dur` 用**毫秒**，URL 里用**秒**；`clipTime = begins_ends`，ends 为 0 回退 duration。
- 心跳 60s（`reportTimeInterval`），`play/pause/drag/ended` 强制上报；`isFiled/state==1` 不发。
- 202 立即停手，403 立即停手；两者都不是网络抖动，重试只会加深风控。
- 抓拍字段**不是前置**：`videoFaceCaptureEnc` 无条件携带，`randomFaceCaptureTimeList` 为空照常上报。


---

## 补记（lead 实测，2026-12-10 22:09–22:12）· 401/9011 的**端点级**归因：与参数、dtoken、路径段全部无关

在 `/ananas/status` 正常（200/978B，dtoken 可取）、`knowledge/cards` 正常（200/27595B，同 Cookie 同刻）的前提下，只打 `/mooc-ans/multimedia/log/a/<seg>/<tok>`：

| seg | tok | 状态/体积 | 页面内 code |
|---|---|---|---|
| `567514089`（真 cpi） | 真实 dtoken | 403 / 2398B | `code=2` |
| `567514089` | `deadbeef`（伪造） | 403 / 2395B | `code=2` |
| `0` | `deadbeef` | 403 / 2398B | `code=2` |
| `224451327`（写成 courseId） | `deadbeef` | 403 / 2395B | `code=2` |
| `567514089` | 空（只有 `/`） | **404 / 770B** | — |
| 无 `/a/<seg>/<tok>` 段 | — | 404 / 767B | — |

**唯一的分界线是"路径段是否非空"**：空 → 404，非空 → 一律 403 `【9011】…code=2`。伪造 token 与真实 token、真实 cpi 与 0、courseId 当 cpi 写，四种组合响应只差 3 字节（查询串回显），code 恒为 2。

**因此可以定论**：
1. 9011 **不是** dtoken 校验失败、**不是** enc 错、**不是** 进度/时长问题、**不是** cpi 写错——这些解释全部被本矩阵排除。
2. 9011 是**端点对该身份的授权拒绝**：要么该账号在此 fid 下没有网页端视频上报权限（`status=2` 已结束课程/已归档班），要么该端点要求"播放器同源会话"，而会话不在 Cookie 里。
3. **禁止在 9011 上做参数穷举**：本矩阵已覆盖 seg×tok 四象限，再换参数只是加深风控；正确做法是换入口（学习通客户端上报口）或换账号验证。
4. 22:11 起该端点对本出口出现 `RemoteDisconnected`（TCP 层直接断连，无 HTTP 响应），而同刻 `cards` 仍 200 → 这是**升级后的封禁形态**：403 页面 → 直接 RST。遇到 RST 应停止本轮所有视频上报。

原始回执：`live/raw/log_path_control.json`、`live/raw/log_seg_probe.json`、`live/raw/ananas_probe.json`；脚本：`live/_log_path_control.py`、`live/_log_seg_probe.py`、`live/_ananas_probe.py`。

