# 14 · 章节任务点真实渲染链路（jobid / objectid / mArg 溯源）

> 结论先行：**mArg 不需要额外接口**，它就是 `/mooc-ans/knowledge/cards` 这一层 HTML 里的**内联 JS 变量**；
> 但真正决定"能不能拿到非空 mArg"的是它前面两级：`studentcourse`（下发 enc）与 `studentstudyAjax`（下发 num / cardcount / iframe src）。
> 所有实测样本存于 `docs/chaoxing-research/live/raw/`，复现脚本为 `docs/chaoxing-research/live/_tp_*.py`。

测试账号：fid=2676，userid=<REDACTED_UID>，cpi=567514089。
样本课程：courseid=267876145 / clazzid=156718205 / knowledgeId=1261604281（含视频任务点）；
courseid=224451327 / clazzid=154953027 / knowledgeId=556027363（含文档任务点）。

---

## 1. 结论速览

| 问题 | 答案 | 证据 |
|---|---|---|
| jobid / objectid / mArg 从哪个接口返回 | `GET https://mooc1.chaoxing.com/mooc-ans/knowledge/cards` 的 **HTML 内联 JS 变量 mArg** | raw/tp_big1261604281_marg.json、raw/cards_0.html |
| cards 的 URL（含 num）谁给的 | `GET https://mooc1.chaoxing.com/mycourse/studentstudyAjax` 返回片段里的 `<iframe id="iframe" src="/mooc-ans/knowledge/cards?...&num=N">` | §3.2 |
| cards 的 enc 谁给的 | `GET https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse`（目录页）下发的 enc | §3.1 |
| 为什么直连 cards 只有 24KB 空壳 | 该知识点 `attachments=[]`、`nullpage=true`，与接口无关 | raw/cards_0.html |
| 视频任务点上报地址 | `mArg.defaults.reportUrl` + `'/' + dtoken` | defaults.reportUrl = `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089` |
| dtoken / duration 来源 | `GET https://mooc1.chaoxing.com/ananas/status/{objectid}?k=&flag=normal` | raw/tp_status_*.json（实测 dtoken/duration 均在其中） |
| 文档任务点完成接口 | `GET /mooc-ans/job/document?jobid=&knowledgeid=&courseid=&clazzid=&jtoken=&checkMicroTopic=true&microTopicId=&courseEngineInfo=` | raw/tp_documentJob.js（服务端明文 JS） |
| 阅读任务点完成接口 | `GET /mooc-ans/job/readv2?jobid=&knowledgeid=&courseid=&clazzid=&jtoken=&checkMicroTopic=&microTopicId=&courseEngineInfo=` | raw/tp_module_readv2.html |

---

## 2. 完整渲染链路（5 级）

| 级 | 方法 | URL | 关键参数 | 返回物 | 证据文件 |
|---|---|---|---|---|---|
| L1 | GET | `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu` | courseid, clazzid, cpi, enc=A, t, pageHeader=-1, v=2, hideHead=0 | 20KB 精简壳页（只有 enc=A） | — |
| L2 | GET | `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse` | courseid, clazzid, cpi, enc=A, ut=s | 章节目录页 + **新 enc=B**；节点 `onclick="toOld('<courseid>','<knowledgeId>','<clazzid>',0)"` | — |
| L3 | GET | `https://mooc1.chaoxing.com/mycourse/studentstudy` | chapterId, courseId, clazzid, cpi, **enc=B**, mooc2=1, hidetype=0, ut=s | 151512B 真实章节页；用 enc=A 只得 791B「无效的参数」 | — |
| L4 | GET | `https://mooc1.chaoxing.com/mycourse/studentstudyAjax` | courseId, clazzid, chapterId, cpi, verificationcode=, mooc2=1, toComputer=false, microTopicId=0, editorPreview=0, isPreviewVideo=false, videoWidth=0, videoHeight=0, targetVideoJobId=, cardIndex=0；需 Referer=studentstudy、X-Requested-With: XMLHttpRequest | HTML 片段：`<li cardid>` 卡片页签、`<input id="cardcount" value="N">`、`<iframe id="iframe" src="/mooc-ans/knowledge/cards?...&num=0..N-1...">` | raw/tp_big1261604281_ajax.html（19557B） |
| L5 | GET | `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards` | clazzid, courseid, knowledgeid, **num**, ut=s, cpi, v, mooc2=1, isMicroCourse=false, editorPreview=0；Referer=L3 | HTML 含 `mArg = {...}`（attachments[] = 任务点） | raw/tp_big1261604281_marg.json |

要点：

- **L4 是可选但推荐**：`studentstudyAjax` 即使 L3 返回 791B 也照常工作（会话 Cookie 足够），它给出的是"该知识点有几张卡片（cardcount）"和每张卡片对应的 cards URL。num 是 **0 基**卡片序号。
- **num 不能猜**：一个 knowledgeId 可能有 cardcount≥2，漏掉 num≥1 就漏任务点。
- cards 页正文 >26KB 才有内容；空章节 24~25KB 且含 `nullpage` / 「暂无内容」。
- **`ans-job-icon` 在 cards 页出现次数恒为 5（脚本字符串），不能当任务点计数**；任务点数只看 `mArg.attachments.length`。

---

## 3. mArg 结构

### 3.1 顶层字段（20 个，实测全量）

```
attachments, chapterVideoTranslate, control, coursename, cutUseNewVeision,
defaults, hiddenConfig, isErya, isMirror, knowledgename, mooc2,
openShowHotMap, ut
```

`defaults` 是"接口参数仓库"，实测键（42 个）：

```
aiVideoInterpret, appInfo, belongschoolid, cFid, captureInterval, cardid,
chapterCapture, chapterCollectionType, clazzId, courseid, cpi, defenc,
endCapture, fid, hideChapterNote, ignoreVideoCtrl, imageUrl, initdataUrl,
isFiled, knowledgeid, ktoken, lastmodifytime, mtEnc, outlinkEnc, outlinkTime,
outlinkUt, playAginCapture, playingCapture, playingLoopCapture, qaModel,
qnenc, reportTimeInterval, reportUrl, schooldoublespeed, showDocWaterMark,
showVideoWaterMark, silentFaceCapture, startCapture, state, subtitleUrl,
userid, videoAutoPlay, videoTopicCloud
```

其中前端**直接消费**的：

| 键 | 样本值 | 用途 |
|---|---|---|
| `defaults.knowledgeid` | 1261604281 | document/readv2 完成接口的 `knowledgeid`（比从 otherInfo 正则抠 nodeId 更可靠） |
| `defaults.courseid` / `defaults.clazzId` | 267876145 / 156718205 | 同上传参 |
| `defaults.userid` | <REDACTED_UID> | enc 的第 2 段 |
| `defaults.cpi` | 567514089 | 上报 URL 里的 cp i |
| `defaults.reportUrl` | `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089` | 视频上报基址（前端拼 `reportUrl + '/' + dtoken`） |
| `defaults.isFiled` / `defaults.state` | 0 / 0 | 已交卷/已通过时前端直接 return，不发完成请求 |
| `defaults.reportTimeInterval` | 60 | 上报心跳间隔（秒） |
| `defaults.captureInterval` | 10 | 人脸抓拍间隔 |

### 3.2 attachments[] 字段（按 type 不同）

**视频（type=video）** —— 顶层字段：

| 字段 | 样本 | 说明 |
|---|---|---|
| `type` | video | 任务点类型 |
| `jobid` | 1630205215953644 | 顶层就有 |
| `objectId` | 0dd2bf49443c19530cb7a010c8777293 | **注意大写 I**（camelCase），与 `property.objectid` 并存且相等 |
| `mid` | 12552175630131727159477070 | 媒体 id |
| `aid` | 2440397622 | 附件 id（班级附件表） |
| `attDuration` | 341 | 时长（**秒**） |
| `attDurationEnc` | b4792582566cf685842684db7f8473f7 | 服务端下发，参与上报（非 md5(时长)，见 §6） |
| `playTime` | 300000 | 已看进度（**毫秒**） |
| `headOffset` | 300000 | 断点续播位置（毫秒） |
| `isPassed` | true | 是否已完成 |
| `videoFaceCaptureEnc` | 45ea9e2adfcb56dce2a24ba7f3f7aa6b | 人脸抓拍校验（**顶层**，不在 property） |
| `otherInfo` | `nodeId_1261604281-cpi_567514089-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_85cd3e33bf36237cb301db7cbcafd83e&courseId=267876145` | 上报必带原样串；内含 rt / ds / ff / be / vt / v / enc |
| `property` | `{jobid, _jobid, objectid, module:"insertvideo", name, mid, fastforward:"true", switchwindow:"true", size, hsize}` | 渲染参数 |
| `topicList` / `jumpTimePointList` / `randomCaptureTime` / `randomFaceCaptureTimeList` / `begins` / `ends` / `customType` | — | 知识点打点、随机抓拍等 |

**文档（type=document）** —— 顶层字段：

| 字段 | 样本 | 说明 |
|---|---|---|
| `type` | document | |
| `mid` | 2682526682671648705626869 | |
| `jtoken` | 6e67c9b036d5cfe34dbbe866de0dc808 | **顶层**！完成接口必带 |
| `enc` | 011a063fc7fe2469332f129374b74d95 | 下载/预览用 |
| `aid` | 1763326166 | |
| `otherInfo` | `nodeId_556027363-cpi_567514089` | |
| `property` | `{module:"insertdoc", name:"….pdf", mid, pagenum:"16", objectid:"8d6e…8e91", _jobid:"1648705627160452"}` | **无顶层 jobid / objectId**；`property._jobid` 只用于文档内页匹配 `downloadEnc`，**不是上报 jobid**（§5.4 实测） |

**阅读（type=read / insertread）**：本账号 10+ 门课程、200+ 章节全量扫描**未出现** read 任务点（负结果，见 §5.4）。
按服务端明文模板与 readV2 模块页推断其形态与 document 同构：`jobid`（顶层）+ `jtoken`（顶层）+ `property.objectid` + `property.module="insertread"`。

---

## 4. 前端渲染链路（uParse）

cards 页里的附件位置**先渲染为占位 iframe**，再由 `uParse`（`/ananas/ueditor/ueditor.parse.js`，服务端明文，104566B）按 module 替换：

```html
<!-- cards HTML 里的占位形态（raw/tp_big1261604281_marg.json 同源页面可见） -->
<iframe class="ans-module ans-insertvideo-retract ans-attach-online"
        module="insertvideo" type="online"
        data="{...objectid,name,size,hsize,type,mid,_jobid,jobid...}"></iframe>
```

`ueditor.parse.js` 支持的 module 全集（权威枚举，20 个）：

```
insertaddresource insertaudio insertbbs insertbook insertchapter insertclasstask
insertcrossurl insertcustom insertcxjour insertcxvideo insertdoc insertflash
insertlabreport insertlink insertlive insertmicro insertmooc insertnote
insertread insertsubject
```

最终模板（原文摘录）：

| 模板名 | iframe src | 关键属性 |
|---|---|---|
| `insertvideo-online` | `{baseUrl}modules/video/index.html?v=2026-1204-2000` | `class="ans-attach-online ans-insertvideo-online"`、`data='{JSON}'`、`objectid`、`jobid`、`mid`、`fastforward`、`switchwindow`、`vbegin/v_begin/v_end`；外层 `ans-job-icon ans-job-video` |
| `insertread` | `{baseUrl}modules/read/index.html?v=2026-1204-2000` | `data='{JSON}'`、`jobid`（由 `this.jobid(values)` 注入）；外层 `ans-job-icon` |
| `insertreadV2` | `{baseUrl}modules/read/indexV2.html?v=2026-1204-2000` | 同上 |
| `insertdoc-online-{doc,pdf,xls,ppt}-pad` | `{baseUrl}modules/{lujing}/{doc\|pdf\|xls\|ppt}/index.html?v=2026-1203-1900` | `class="ans-zt-attach-online"`、`objectid`（**无 jobid**） |
| `insertbook` | `{baseUrl}modules/innerbook/simple.html?v=2026-1204-2000` | `data`、`jobid`、`readurl`、`coverurl`、`bookname` |

> 即 jobid/objectid 在 cards 页出现**两处**：① 占位 iframe 的 `data` 属性 JSON（uParse 前）；
> ② 页尾 `mArg.attachments[]`。解析任一处都行，**mArg 更完整**（含 attDuration/isPassed/otherInfo）。

### 4.1 各模块页如何消费这些字段

| 模块页 | 读取方式 | 后续动作 |
|---|---|---|
| `/ananas/modules/video/index.html`（25369B 纯壳） | `/ananas/modules/video/index.js` + `/ananas/videojs-ext/videojs-ext.min.js`（275744B，混淆但结构可读） | 拉 `/ananas/status/{objectid}` 取 dtoken/duration → 播放 → 上报 log |
| `/ananas/modules/zt/doc/index.html`（17886B） | `_jobId = dataValues._jobid`；遍历 `setting.attachments`，用 `m.property._jobid == _jobId && m.mid == mid` 匹配，取 `m.downloadEnc`、`m._fromV2_`；`$.ajax({url: location.origin + '/ananas/status/' + objectid})` | `/ananas/ueditor/documentJob.js` 发完成请求 |
| `/ananas/modules/read/index.html`（2420B） | `data = Ext.decode(iframe.getAttribute('data'))`，`jobid = data.jobid`，`_jobid = data._jobid`，`courseid = parent.courseid` | `src = '/mooc-ans/api/work?api=1&workId=&j…'`（老版阅读走 api/work） |
| `/ananas/modules/read/indexV2.html`（7085B） | 同上 + `jtoken = jobToken()`（在 `setting.attachments` 里按 `jobid` 匹配取 `item.jtoken`） | ① 预览 `'/mooc-ans/readv2job/preview?jobid='+jobid+'&djobid='+_jobid+'&type=read'`；② 完成 `/mooc-ans/job/readv2?...` |

**`jobToken()` 原始实现（readv2 与 documentJob.js 完全一致）**：

```js
function jobToken() {
  var jtoken = '';
  var attachments = setting.attachments;
  for (var i in attachments) {
    var item = attachments[i];
    var itemJobid = typeof item.jobid !== 'undefined' ? item.jobid : '';
    if (itemJobid.length != 0 && itemJobid == jobid) { jtoken = item.jtoken; return jtoken; }
  }
  return jtoken;
}
```

> 关键：**jtoken 来自 attachment 顶层 `item.jtoken`，按顶层 `item.jobid` 匹配**，不是 `property.jtoken`。
> `property._jobid` **只服务于文档内页**（`zt/doc/index.html` 里按它匹配 `downloadEnc`），不能当作上报 jobid：把它填进 `/job/document` 会得到 `{"msg":"illegal params"}`（§5.4 实测）。

---

## 5. 接口表（任务点相关全部接口）

| # | 方法 | URL | 必填参数 | 关键返回字段 | 取证 |
|---|---|---|---|---|---|
| 1 | GET | `mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse` | courseid, clazzid, cpi, enc, ut | 目录 HTML、新 enc、knowledgeId 列表 | 实测 |
| 2 | GET | `mooc1.chaoxing.com/mycourse/studentstudy` | chapterId, courseId, clazzid, cpi, enc, mooc2=1, hidetype=0, ut=s | 章节页（151512B） | 实测 |
| 3 | GET | `mooc1.chaoxing.com/mycourse/studentstudyAjax` | courseId, clazzid, chapterId, cpi, cardIndex；Referer=studentstudy；X-Requested-With | `cardcount`、`<li cardid>`、iframe src(含 num) | 实测 |
| 4 | GET | `mooc1.chaoxing.com/mooc-ans/knowledge/cards` | clazzid, courseid, knowledgeid, num, ut=s, cpi, mooc2=1 | **mArg**（attachments = 任务点）、`nullpage` | raw/tp_big*_marg.json |
| 5 | GET | `mooc1.chaoxing.com/ananas/status/{objectid}?k=&flag=normal` | objectid（路径） | `duration`(秒)、`dtoken`、`objectid`、`filename`、`download`、`http/httpshd`、`crc`、`status:"success"`、`thumbnails`、`public_cdn_prefix` | raw/tp_status_*.json |
| 6 | GET | `mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}` | clazzId, jobid, objectId, playingTime, duration, clipTime, enc, rt, otherInfo, isdrag, dtype, view, userid, videoFaceCaptureEnc, attDuration, attDurationEnc, courseEngineInfo | 播放进度上报（返回 isPassed 等） | videojs-ext.min.js 实参表 |
| 7 | GET | `mooc1.chaoxing.com/mooc-ans/job/document` | jobid, knowledgeid, courseid, clazzid, jtoken, checkMicroTopic=true, microTopicId, courseEngineInfo | 文档任务点完成 | raw/tp_documentJob.js |
| 8 | GET | `mooc1.chaoxing.com/mooc-ans/job/readv2` | jobid, knowledgeid, courseid, clazzid, jtoken, checkMicroTopic=true, microTopicId, courseEngineInfo | 阅读任务点完成 | raw/tp_module_readv2.html |
| 9 | GET | `mooc1.chaoxing.com/mooc-ans/readv2job/preview` | jobid, djobid(=property._jobid), type=read | 阅读预览页 | raw/tp_module_readv2.html |
| 10 | GET | `mooc/phone/data/getdownloadfileJxchapter`（`/mooc-ans/phone/data/getdownloadfileJxchapter`） | courseId, dataName, size, objectId, classId, enc(`downloadEnc`), cpi | 文档下载 | raw/tp_moduledoc_zt.html |

### 5.1 #6 上报 URL 的拼装（前端原文）

```js
// videojs-ext.min.js（去混淆后结构）
var _0x21518a = [config.reportUrl, '/', config.dtoken,
  '?clazzId=', clazzId, '&jobid=', ?, '&duration=', attDuration,
  '&clipTime=', clipTime, '&objectId=', objectId, '&otherInfo=', otherInfo,
  '&playingTime=', playingTime, '&userid=', userid, '&type=', type,
  '&enc=', md5(format), '&rt=', rt, '&videoFaceCaptureEnc=', faceEnc,
  '&attDuration=', attDuration, '&attDurationEnc=', attDurationEnc,
  '&courseEngineInfo=', isEngineNode].join('');
```

- `config.reportUrl` = **mArg.defaults.reportUrl**（实测 `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089`）
- `config.dtoken` = **#5 `/ananas/status/{objectid}` 返回的 `dtoken`**（实测三例均返回）
- 该 URL 与 Rust 常量 `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}`（chaoxing.rs:907-909）等价，因为 `defaults.reportUrl` 尾部就是 `/a/{cpi}`。


### 5.2 一次完整复现（本轮实跑，2026-12-10）

```
studentstudy(GET, enc 已失效) -> 200 / 791B     # 不影响后续
cards(GET, Referer=studentstudy) -> 200 / 27458B
  mArg 出现 4 次：
    #1 14503  "mArg = \"\";"                     <- 干扰
    #2 14524  "mArg = {\"hiddenConfig\":false,…" <- 真值锚点
    #3 16955  "}; }catch(e){ } uParse(...)"      <- JSON 结束
    #4 17867  "var attachments = mArg.attachments;" <- 后续引用
配平解析 -> 2385B JSON，attachments=1
  type=video jobid=1630205215953644 objectid=0dd2bf49443c19530cb7a010c8777293
  attDuration=341 attDurationEnc=b4792582566cf685842684db7f8473f7 playTime=300000 isPassed=True
  defaults.reportUrl=https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089
  defaults.knowledgeid/courseid/clazzId=1261604281/267876145/156718205
```

**解析陷阱（实测踩到）**：直接从 `mArg` 后第一个 `{` 开始配平会命中错误片段（本轮首跑得到 2401B 的 JS 块，
`json.loads` 报 `Expecting property name enclosed in double quotes: line 2 column 5`）。
正确做法是先用正则锚定赋值：`mArg\s*=\s*\{`，再从左花括号配平。

```python
m = re.search(r'mArg\s*=\s*\{', html)
seg = balance(html, html.index('{', m.start()))   # 配平，跳过字符串字面量与转义
marg = json.loads(seg)
```

### 5.3 #6 视频上报端点的真实形态与风控实证（2026-12-10 二次实测）

**路径段是 `dtoken`，不是 `jobid`。** 前端原文（`tp_videojs_ext.js` @34538）无可辩驳：

```js
var _0x21518a = [_0x236b4f['reportUrl'], '/', _0x236b4f['dtoken'],
  '?clazzId=', _0x236b4f['clazzId'], '&jobid=', _0x520bb1, ...].join('');
```

`_0x236b4f` 是 `renderData`，其 `dtoken` 来自 `/ananas/status/{objectid}` 的返回（实测 `b2665a2a83667a2693a3042dda01ae7d`）。
用 `jobid` 替换该段属误用 —— 但它**不是** 403 的原因（见下）。

**完整参数表**（从字符串常量表还原，共 26 个 `&xxx=`，实际拼进 URL 的 16 个）：

| 参数 | 值来源 | 备注 |
|---|---|---|
| `clazzId` | defaults.clazzId | |
| `jobid` | attachment.jobid | |
| `duration` | attachment.attDuration | 秒 |
| `clipTime` | `(startTime||'0')+'_'+(endTime||attDuration)` | 首次播放 `0_341` |
| `objectId` | attachment.objectId | **大写 I** |
| `otherInfo` | attachment.otherInfo | 原样串（`nodeId_...-cpi_...`） |
| `playingTime` | 播放毫秒累计 | |
| `userid` | defaults.userid | <REDACTED_UID> |
| `type` | `video` | |
| `enc` | md5(§6 公式) | **唯一签名** |
| `rt` | 客户端随机/倍速 | 实测含 `0.5` |
| `videoFaceCaptureEnc` | attachment.videoFaceCaptureEnc | 服务端下发 |
| `_t` | `new Date().getTime()` | **易漏！毫秒时间戳** |
| `attDuration` | attachment.attDuration | |
| `attDurationEnc` | attachment.attDurationEnc | 服务端下发 |
| `courseEngineInfo` | 父窗口 `isEngineNode=='1'` | 普通学生端为 `false` |

**实测矩阵（同一 jobid/objectid/dtoken，四组对照）**：

| 组 | 路径段 | Referer | enc | 结果 |
|---|---|---|---|---|
| A | dtoken | cards iframe | 有 | **403** `【9011】很抱歉，您没有权限访问这个页面！code=2` |
| B | dtoken | studentstudy | 有 | **403** 同上 |
| C | jobid | cards iframe | 有 | **403** 同上 |
| D | dtoken | cards iframe | 无 | 首次 **202** `【9010】请求异常，请输入图片中的验证码`；复跑转 **403 9011** |
| E | dtoken（原方案，缺 `_t`） | studentstudy | 有 | **403** 同上 |

结论：
1. **403 发生在业务校验之前**，与 `enc` 是否正确、路径段是 dtoken 还是 jobid 均无关（A/B/C 完全同一响应，仅调试串里的节点名不同）。
2. 无 `enc` 的请求会掉进 **9010 人机验证**分支；一旦出现 9010 而未过验，后续所有变体统一降级为 **9011 封禁**。即该端点**前置风控**，不是签名算法问题。
3. 403 页脚调试串（`uid <REDACTED_UID> / 出口IP / mooc-2720956908-xxxxx / 时间戳`）证明身份已识别、被拒的是该请求本身。
4. 同会话紧接着请求 `cards` 仍 **200 / 27015B**（raw/tp_probe2_cards_doc.html），说明封禁是**端点级**，Cookie 未失效。

**`initdatawithviewer` 未返回播放体**：三组参数（objectid+duration+clazzid+courseid+knowledgeid+cpi+jobid / 精简组 / 带 userid 组）全部 `200` 且正文为 `[]`（2 字节空数组）。该 objectid 的播放源直接来自 `/ananas/status` 的 `http`/`public_cdn_prefix` 字段，**不经过 initdata**。
另：`tp_videojs_ext.js` 内确实存在 `/richvideo/initdatawithviewerV2?mid=` 的调用点，说明还有 V2 形态（按 `mid` 而非 `objectid` 取），本仓库现有样本未触发。

→ 因此「必须先取 initdata 才有播放会话」这一推断缺乏证据；已证实的是**风控前置**。若要跑通上报，须在真实浏览器上下文（有播放器会话 + 风控挑战已解）里发请求，纯 requests 侧无解。

### 5.4 #7 文档完成接口的真实触发条件（重要修正）

`tp_documentJob.js` 原文的三段逻辑决定了这条接口**不是无条件可用**：

```js
jobid = typeof data.jobid !== 'undefined' ? data.jobid : '';   // 来自 iframe 的 data 属性 JSON
function isJob() {                                            // 必须与附件顶层 item.jobid 相等
  if (jobid.length == 0) return false;
  for (var index in attachments) { var itemJobid = attachments[index].jobid;
    if (itemJobid.length != 0 && itemJobid == jobid) return true; }
  return false;
}
function jobToken() { /* 同一匹配，取 item.jtoken（顶层，非 property） */ }
if (webUrl && !isJob()) { window.open(webUrl, '_blank'); return; }  // isJob()=false -> 只开文档，不报完成
```

实测（raw/tp_probe2_document_ok.txt / _bad.txt，course 224451327 / clazz 154953027 / kid 556027363）：

| 传参 | 结果 |
|---|---|
| `jobid=property._jobid(1648705627160452)` + 顶层 jtoken + `checkMicroTopic=true` | `200` `{"msg":"illegal params","status":false}`（39B） |
| 同上但 `checkMicroTopic=false` | 完全相同 39B |

原因不是 `checkMicroTopic`，而是 **jobid 用错了层**：document 类附件的顶层键集只有 9 个（`aid/begins/enc/ends/jtoken/mid/otherInfo/property/type`），**既无 `jobid` 也无 `objectId`**，`property._jobid` 仅供文档内页匹配 `downloadEnc` 使用（`tp_moduledoc_zt.html`：`m.property._jobid==_jobId && m.mid==mid`）。

**修正 §8.2**：不要把 `property._jobid` 当作上报用 jobid 的回落值——它只服务预览/下载；`/job/document` 与 `/job/readv2` 的 `jobid` 必须是**附件顶层 jobid**。样本内 2/2 个 document 附件顶层 jobid 均为 `null`，前端 `isJob()` 恒 false，故这类任务点**前端本就不上报完成**，只能靠打开文档后由文档服务自身记进度。

---

## 6. enc = md5 的字段来源（关键）

前端格式串（videojs-ext.min.js 中唯一定义，8 个占位符）：

```js
var _0xfca833 = '[{0}][{1}][{2}][{3}][{4}][{5}][{6}][{7}]';
var _0x36f37e = Ext.String.format(_0xfca833,
    clazzId,                      // {0}
    cfg[A],                       // {1}  userid
    (cfg[B] || ''),               // {2}  jobid
    cfg[C],                       // {3}  objectId
    playingMs,                    // {4}  已播毫秒 = playingTime*1000
    'd_yHJ!\x24pdA~5',            // {5}  固定盐
    attDuration * 1000,           // {6}  时长毫秒
    clipTime                      // {7}  (startTime||'0')+'_'+(endTime||attDuration)
);
var enc = md5(_0x36f37e);
```

与 Rust `cx_enc`（chaoxing.rs:233-247）逐段对齐：

| 段 | 前端 | Rust | 来源字段 |
|---|---|---|---|
| {0} | clazzId | `clazz_id` | 课程 clazzid / `defaults.clazzId` |
| {1} | userid | `userid`（cookie `_uid`/`UID`） | `defaults.userid` = <REDACTED_UID>（**建议优先用 defaults**） |
| {2} | jobid | `job_id` | attachment **顶层** `jobid`（video 有；document 常为 `null`，此时前端不上报） |
| {3} | objectId | `object_id` | `property.objectid`（== 顶层 `objectId`） |
| {4} | playingTime*1000 | `playing_sec * 1000` | 客户端自报播放位置 |
| {5} | `d_yHJ!$pdA~5` | 同 | 常量 |
| {6} | attDuration*1000 | `duration_sec * 1000` | **`attachments[].attDuration`（秒）**；亦可取 `/ananas/status/{objectid}.duration`（实测二者一致：341/341、585/585、648/648） |
| {7} | `clipTime` = `"0_"+duration` | `0_{duration_sec}` | 起点 0、终点=时长时完全一致 |

结论：

- **pt（playingTime）来源**：前端播放器自报毫秒数，无服务端下发；mArg 里只有 `playTime`(已看进度)/`headOffset`(断点)，**不是**上报用的 pt。
- **dur 来源有两处且一致**：`mArg.attachments[].attDuration`（秒，随 cards 下发）与 `/ananas/status/{objectid}.duration`（秒）。建议以 attDuration 为准，缺失时回落 status。
- **`attDurationEnc` 不能自己算**：实测 md5('341')=3dd48ab3…、md5('341000')=00df5410…、md5('[341]')=e84b47c8… 均 ≠ 下发值 b4792582566cf685842684db7f8473f7，必须原样透传。

---

## 7. 实测样本

### 7.1 视频（course 267876145 / clazz 156718205 / kid 1261604281）

```json
{
  "type": "video",
  "jobid": "1630205215953644",
  "objectId": "0dd2bf49443c19530cb7a010c8777293",
  "aid": 2440397622,
  "mid": "12552175630131727159477070",
  "attDuration": 341,
  "attDurationEnc": "b4792582566cf685842684db7f8473f7",
  "playTime": 300000,
  "headOffset": 300000,
  "isPassed": true,
  "videoFaceCaptureEnc": "45ea9e2adfcb56dce2a24ba7f3f7aa6b",
  "otherInfo": "nodeId_1261604281-cpi_567514089-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_85cd3e33bf36237cb301db7cbcafd83e&courseId=267876145",
  "property": {
    "jobid": "1630205215953644", "_jobid": "1630205215953644",
    "module": "insertvideo", "objectid": "0dd2bf49443c19530cb7a010c8777293",
    "mid": "12552175630131727159477070", "name": "1.1.mp4",
    "fastforward": "true", "switchwindow": "true"
  }
}
```

其余两例（同一课程不同章节 / 另一课程）：

| kid | jobid | objectid | attDuration(s) | playTime(ms) | otherInfo 关键段 |
|---|---|---|---|---|---|
| 1261604281 | 1630205215953644 | 0dd2bf49443c19530cb7a010c8777293 | 341 | 300000 | `rt_d` |
| 1261604283 | 1630205238572588 | ff4939c1fbb6ea21f72694efbc5be4e4 | 585 | 540000 | `rt_d` |
| 1141895803（261864092/154556485） | 1630043551183483 | 5a70d08b0048c01491608e425ad08557 | 648 | 648000 | `rt_0.5` |

对应 `/ananas/status/{objectid}` 实测（raw/tp_status_*.json）：

| objectid | duration | dtoken |
|---|---|---|
| 0dd2bf49… | 341 | b2665a2a83667a2693a3042dda01ae7d |
| ff4939c1… | 585 | 11613e13a5a73305dbb82a94fdb449fe |
| 5a70d08b… | 648 | e420e5a2eefd572a5a9d368ab64f45af |

### 7.2 文档（course 224451327 / clazz 154953027 / kid 556027363）

```json
{
  "type": "document",
  "aid": 1763326166,
  "mid": "2682526682671648705626869",
  "jtoken": "6e67c9b036d5cfe34dbbe866de0dc808",
  "enc": "011a063fc7fe2469332f129374b74d95",
  "otherInfo": "nodeId_556027363-cpi_567514089",
  "property": {
    "module": "insertdoc",
    "name": "……实验室技术安全管理办法(2).pdf",
    "mid": "2682526682671648705626869",
    "pagenum": "16",
    "objectid": "8d6e1b91efa3713a2b2564b15f9a8e91",
    "_jobid": "1648705627160452"
  }
}
```

→ 完成调用：
```
GET /mooc-ans/job/document
    ?jobid=1648705627160452
    &knowledgeid=556027363
    &courseid=224451327
    &clazzid=154953027
    &jtoken=6e67c9b036d5cfe34dbbe866de0dc808
    &checkMicroTopic=true&microTopicId=
```

### 7.3 空章节负样本（course 245917342 / kid 1050991327）

`GET /mooc-ans/knowledge/cards?...` → 200 / 24544B / `mArg=false` / `attachments=0` / `nullpage=true`，
正文「暂无内容」。该课程仅 1 章「新建课程目录」。**不是鉴权问题，是该知识点真的没有任务点。**

### 7.4 阅读任务点：负结果 + 替代证据

- 全量扫描 course 267876145（前 80 章仅 78 个 video）、245917342（空）、224451327（全 46 章 document）、
  261864092 / 266911718 / 266910213 / 266935526 部分章节 → **无任何 read 类型**。
- 但服务端明文给出了阅读任务点的完整契约：
  - `/ananas/ueditor/ueditor.parse.js`：`insertread` / `insertreadV2` 模板（iframe + jobid + data）
  - `/ananas/modules/read/indexV2.html`：`/mooc-ans/job/readv2` 与 `/mooc-ans/readv2job/preview` 的完整参数模板
  - `/ananas/modules/read/index.html`：老版 `/mooc-ans/api/work?api=1&workId=…`

结论：read 的 jobid/jtoken 语义与 document 同构（顶层 `jobid` + 顶层 `jtoken`），可直接复用 document 分支。

---

## 8. 与 `rust/coursehub/src/platform/chaoxing.rs` 的对接建议

### 8.1 可直接使用（已与前端/实测一致）

| Rust 字段 | 位置 | 实测对齐 |
|---|---|---|
| `CARDS_URL` | chaoxing.rs:31 | ✅ |
| `job_id` = `card.jobid`（回退 `property.jobid`） | :773-776 | ✅ 视频；❌ 文档（见 8.2-①） |
| `object_id` = `property.objectid`（回退 `card.objectId`） | :777-781 | ✅ 两类皆可 |
| `other_info` = `card.otherInfo` | :786 | ✅ |
| `mid` = `property.mid` | :788 | ✅（顶层 mid 同值，可加回退） |
| `aid` = `card.aid` | :789 | ✅ |
| `play_time` = `card.playTime` | :790-792 | ✅ |
| `att_dur` = `card.attDuration` | :794 | ✅ |
| `att_enc` = `card.attDurationEnc` | :795 | ✅ |
| `cx_enc` 公式 | :233-247 | ✅ 与前端 8 段格式串完全一致 |
| 上报基址 `/mooc-ans/multimedia/log/a/{cpi}/{dtoken}` | :907-909 | ✅ 等于 `defaults.reportUrl + "/" + dtoken` |

### 8.2 必须修（否则文档类任务点直接失效）

**① 文档 jobid 不要拿 `property._jobid` 兜底（实测会 `illegal params`）**

```rust
// chaoxing.rs:773-776 现状（已可接受，仅保留 property.jobid 兜底）
let mut job_id = object_string(card, "jobid");
if job_id.is_empty() { job_id = object_string(property, "jobid"); }
// 不要再加：job_id = object_string(property, "_jobid");
//   -> 实测 /job/document 返回 {"msg":"illegal params","status":false}，原因见 §5.4：
//      document 附件顶层无 jobid，前端 isJob() 恒 false，本就不上报完成。
```

正确做法：jobid 为空即视为「该任务点前端不上报」，跳过完成请求，改为记录 `property._jobid` 作为内页标识。

**② jtoken 取错层级 —— 先顶层，再 property**

```rust
// chaoxing.rs:787 现状
jtoken: object_string(property, "jtoken"),
// 建议
jtoken: { let a = object_string(card, "jtoken");
          if a.is_empty() { object_string(property, "jtoken") } else { a } },
```

**③ videoFaceCaptureEnc 取错层级 —— 先顶层**

```rust
// chaoxing.rs:793 现状
face_enc: object_string(property, "videoFaceCaptureEnc"),
// 建议：attachment 顶层 videoFaceCaptureEnc（实测 45ea9e2a…），property 里没有
face_enc: { let a = object_string(card, "videoFaceCaptureEnc");
            if a.is_empty() { object_string(property, "videoFaceCaptureEnc") } else { a } },
```

**④ `rt` 不在 property —— 只从 otherInfo 抠，并补 `rt_0.5`**

现状 :796 + :895-905 只识别 `-rt_([1d])`（d→0.9、其余→1）。
实测存在 `-rt_0.5`（第三例），应改为：

```rust
Regex::new(r"-rt_([0-9.]+)")   // rt_d 特判为 0.9，其余取字面值
```

**⑤ `extract_marg` 非贪婪正则会截断 —— 改括号配平**

```rust
// chaoxing.rs:385-396 现状：r"(?s)mArg\s*=\s*(\{.*?\});"
// mArg JSON 内含 "};"（如 otherInfo 之外的嵌套串）时会提前闭合
fn extract_marg(page: &str) -> serde_json::Map<String, Value> {
    // 1) 定位 "mArg =" 之后第一个 '{'
    // 2) 配平 {} 计数（跳过字符串字面量与转义），得完整 JSON 切片
    // 3) serde_json::from_str
}
```

另注：当前实现先 `body.replace(' ',"")`（:757）再解析 —— 会破坏 `attachments.name` 里的空格与 `otherInfo` 原样串，
建议**只对 ``mArg = `` 赋值语句做定位，不要全局删空格**。

### 8.3 建议补充（提升覆盖率与稳定性）

1. **先走 studentstudyAjax 拿 cardcount/num**，再按 num 逐个拉 cards，避免多卡片知识点漏采（现在似乎只打 num=0）。
2. **用 `defaults` 当参数仓库**：
   `defaults.knowledgeid / defaults.courseid / defaults.clazzId / defaults.userid / defaults.cpi / defaults.reportUrl`
   都比从 URL 或 cookie 猜更稳；文档完成接口的 `knowledgeid` 直接用 `defaults.knowledgeid`，不必用
   `nodeId_(.*?)- ` 正则从 otherInfo 抠（chaoxing.rs:811-816）。
3. **`isFiled` / `state` 前置判断**：`defaults.isFiled==1 || defaults.state==1` 时前端直接 return，Rust 也不该再发完成请求。
4. **document/readv2 补 `checkMicroTopic=true&microTopicId=`**（前端固定带，缺失时服务端分支可能不同）。
5. **status 兜底**：`attDuration` 缺失时调 `/ananas/status/{objectid}` 取 `duration` 与 `dtoken`；
   `dtoken` 也可从这里预热缓存，减少上报时二次请求。
6. **read 类型**：`kind == "read"` 复用 document 分支即可（jtoken/jobid 语义同构），
   URL 换成 `/mooc-ans/job/readv2`（chaoxing.rs:823-830 现有实现方向正确，补参数即可）。

### 8.4 字段可用性总表

| 目标 | 直接可用字段 | 需要修 |
|---|---|---|
| 视频任务点识别 | `type`、`jobid`、`property.objectid`、`attDuration`、`attDurationEnc`、`otherInfo`、`playTime`、`isPassed` | `videoFaceCaptureEnc` 层级、`rt` 正则 |
| 视频上报 | `cx_enc` 公式、`cpi`、`dtoken`(来自 status) | pt 自报、`clipTime`=`0_dur`（已对） |
| 文档任务点识别 | `type`、`property.objectid`、`jtoken`(顶层)、`enc`、`property.pagenum`、`aid` | `jtoken` 层级；`jobid` 顶层为 null 时**不走完成接口** |
| 文档完成 | `/mooc-ans/job/document` 路径 | 补 `checkMicroTopic/microTopicId`，knowledgeid 用 defaults |
| 阅读任务点 | 同文档（jobid/jtoken 顶层） | 端点 `/mooc-ans/job/readv2` + 补参数 |

---

## 9. 复现与产物清单

复现脚本（`docs/chaoxing-research/live/`）：

| 脚本 | 作用 |
|---|---|
| `_tp_frontend.py` | 抓 ueditor.parse.js / import-all-classes.js，统计 module 枚举 |
| `_tp_js_ctx.py` | 抽取 uParse 模板上下文（insertread/insertdoc/insertvideo 的 iframe src） |
| `_tp_modules.py` | 抓 video/read/readV2 模块页 |
| `_tp_read_ctx.py` | 抽取 readV2 的 `/mooc-ans/job/readv2` 与 `readv2job/preview` 参数模板 |
| `_tp_status.py` | 实测 `/ananas/status/{objectid}`（duration/dtoken）、定位 `jobToken()` |
| `_tp_videojs.py` / `_tp_enc_fmt.py` | 抓 videojs-ext.min.js，取出 enc 格式串与上报 URL 实参表 |
| `_tp_docjob.py` / `_tp_docmod.py` | 抓 documentJob.js，取出 `/mooc-ans/job/document` 完整参数 |
| `_tp_fields.py` / `_tp_defaults.py` / `_tp_reporturl.py` | mArg 字段表、defaults 键值、reportUrl |

关键原始产物（`docs/chaoxing-research/live/raw/`）：

```
cards_0.html                 空章节 cards（nullpage 负样本）
tp_big1261604281_marg.json   视频 mArg（1 个 video 任务点）
tp_c224451327_marg.json      文档 mArg（1 个 document 任务点）
tp_status_{0dd2bf49,ff4939c1,5a70d08b}.json   status 实测（duration/dtoken）
tp_ueditor_parse.js          uParse 全量模板（104566B，module 权威枚举）
tp_videojs_ext.js            视频上报 URL + enc 格式串（275744B）
tp_module_readv2.html        阅读完成接口参数模板
tp_module_read.html          老版阅读 api/work
tp_moduledoc_zt.html         文档模块页（_jobid/downloadEnc 匹配逻辑）
tp_documentJob.js            文档完成接口 /mooc-ans/job/document
tp_all_classes.js            Ext 框架（989428B，无任务点逻辑，留作对照）
```

---

## 10. 注意事项

1. **不要把 `ans-job-icon` 出现次数当任务点数** —— cards 页恒为 5（脚本字符串）。
2. **cards 必须带 Referer=studentstudy**（否则可能返回登录页或空壳）。
3. `mArg` 前有 `mArg = "";` 干扰行、后有 `mArg.attachments` 引用，共出现 4 次；必须先用正则锚定 `mArg\s*=\s*\{` 再配平，否则会切到错误的 JS 片段（实测首跑得到 2401B 的 JS 块并 `json.loads` 失败，见 §5.2）。
4. `otherInfo` 必须**原样**上报（含 `&`、`_`），任何 URL 编码前先保留原始串再 encode。
5. `attDurationEnc` / `videoFaceCaptureEnc` / `jtoken` 都是**服务端下发的不透明串**，不可自行构造。
6. 空 `attachments` 时前端仍渲染 `ans-job-icon`/iframe 占位，**不要用 DOM 判断是否有任务点**，只看 `attachments.length`。
7. **视频上报路径段是 `dtoken`，不是 `jobid`** —— `reportUrl + "/" + config.dtoken`（`tp_videojs_ext.js` @34538 原文）。用 jobid 属误用，但不是 403 的原因（§5.3 矩阵 A/B/C 响应完全一致）。
8. **`/mooc-ans/multimedia/log/a/{cpi}/{dtoken}` 前置风控** —— 无 `enc` 先掉进 `【9010】请输入图片中的验证码`，未过验后所有变体统一 `403【9011】code=2`；同会话 `cards` 仍 200，说明是端点级封禁。纯 requests 侧无法跑通上报，须真实播放器上下文。
9. **`initdatawithviewer` 对本类视频返回 `[]`**（三组参数实测），播放源直接取 `/ananas/status` 的 `http`/`public_cdn_prefix`；另有 `initdatawithviewerV2?mid=` 形态存在于视频 JS 中，样本未触发。
10. **文档完成接口有前置条件** —— 附件顶层 `jobid` 为 `null` 时前端 `isJob()` 恒 false，只 `window.open` 打开文档、**不会**请求 `/job/document`；此时把 `property._jobid` 填进去会得到 `illegal params`（§5.4）。
