# 20 · 超星学习通 视频 / 文档 / 音频 / 直播 播放与任务点上报链路

> 采集环境：Windows 宿主 + Python 3.14(uv) urllib + 真实登录 Cookie（fid=2676, _uid=<REDACTED_UID>, cpi=567514089）
> 采集时间：2026-12-10 21:30–21:45（服务端时间同时区）
> 证据目录：`docs/chaoxing-research/live/raw_video/`（本文件引用的 `v_*`/`w_*`/`x_*`/`y_*`/`r_*` 全部真实响应原文）
> 脚本目录：同目录 `_q9.py`～`_q14.py`（可复跑）、`_pw/_dec6.js`（播放器脚本解码器）

---

## 1. 结论速览（可直接落地的四条）

| # | 链路 | 状态 | 端点 |
|---|------|------|------|
| 1 | 视频元数据（duration / dtoken / 播放地址 / mp3 / 缩略图） | **实测通过** | `GET https://mooc1.chaoxing.com/ananas/status/{objectid}?k={fid}&flag=normal` |
| 2 | 视频任务点上报 | **实测 403（服务端播放会话鉴权）**，参数与 enc 公式已完整还原 | `GET https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}?…` |
| 3 | 文档/阅读任务点上报 | **实测通过**（`{"msg":"知识点已经完成","status":true}`），无 enc 签名 | `GET https://mooc1.chaoxing.com/mooc-ans/job/document?…&checkMicroTopic=true` |
| 4 | 直播任务点 | 端点存在（`/ananas/job/live`），样本课程无 live 任务点，参数待样本 | `GET https://mooc1.chaoxing.com/ananas/job/live?…` |

补充实测边界：`/ananas/job/audio`、`/ananas/job/video`、`/ananas/videodown`、`/mooc-ans/knowledge/live`、`/mooc-ans/live/list` 全部 **404**（不是"需要参数"，是路由不存在）；`/mooc-ans/richvideo/subtitle` 存在但返回 `[]`。

---

## 2. 接口总表

| 名称 | 方法与 URL | 关键参数 | Referer 要求 | 实测 |
|------|-----------|---------|--------------|------|
| 视频状态/元数据 | GET `https://mooc1.chaoxing.com/ananas/status/{objectid}?k={fid}&flag=normal` | `k`=`fid`（2676）；`flag`=`normal`（`0` 亦可） | 模块页 `/ananas/modules/video/index.html` | 200 / 978B JSON（`v_status_0.txt`） |
| 视频播放模块页 | GET `https://mooc1.chaoxing.com/ananas/modules/video/index.html?v=…&objectid=&clazzid=&courseid=&knowledgeid=&jobid=&ut=s&cpi=&ktoken=&num=0&cardid=` | 见左 | 章节页 | 200 / 25369B HTML（`v_module_page.txt`） |
| 播放体初始化 | GET `https://mooc1.chaoxing.com/mooc-ans/richvideo/initdatawithviewer` | `objectid、clazzid、courseid、knowledgeid、jobid、ut=s、cpi、ktoken、num、cardid` | 模块页 | 200 / **2B `[]`**（`v_init_*.txt`，5 组参数变体全空） |
| 字幕 | GET `https://mooc1.chaoxing.com/mooc-ans/richvideo/subtitle` | `objectid、clazzid、courseid` | 章节页 | 200 / `[]`（`y_subtitle.txt`） |
| **视频上报** | GET `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}?…` | 见 §3 参数表 | 模块页或章节页 | **403**（`w_t1_pt60.txt`、`r_p_*.txt`） |
| **文档任务点** | GET `https://mooc1.chaoxing.com/mooc-ans/job/document?…` | 见 §4 | 章节页 studentstudy | **200 `status:true`**（`x_doc_154195197.txt`） |
| 直播任务点 | GET `https://mooc1.chaoxing.com/ananas/job/live?…` | `clazzid、courseid、knowledgeid、jobid、ut=s、cpi` | 章节页 | 200 `{"msg":"这个任务点不存在","status":false}`（`y_live_*.txt`） |
| 课程卡片（任务点矩阵来源） | GET `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards?clazzid=&courseid=&knowledgeid=&num=0&ut=s&cpi=&v=2025-0725-1842` | 见左 | 章节页 | 200 / 9790B，含 `mArg`（`v_cards.html`、`v_marg.json`） |

### 2.1 `/ananas/status` 响应字段（真实原文，`v_status_0.txt`）

```json
{"length":198581180,"thumbnailsEnc":"e04db70a260a68df1c7388ba366a60b5",
 "screenshot":"https://p2.cldisk.com/sv-w8/video/bf/0f/7f/df112e7add055c022b69a925c6dda6d0/snapshot.jpg",
 "dtoken":"9c384f42432aafd3608769a6935b13e1","duration":427,
 "mp3":"https://s2.cldisk.com/sv-w8/video/bf/0f/7f/df112e7add055c022b69a925c6dda6d0/mp3/",
 "download":"http://d0.cldisk.com/download/df112e7add055c022b69a925c6dda6d0?at_=…&ak_=…&ad_=…",
 "filename":"1.4.mp4","crc":"1285a5116cc58f6ee99dcc9d56ded8c2","public_cdn_prefix":["s2","s1"],
 "http":"https://s2.cldisk.com/sv-w8/video/bf/0f/7f/df112e7add055c022b69a925c6dda6d0/sd.mp4?at_=…&ak_=…&ad_=…",
 "thumbnails":"https://p2.cldisk.com/sv-w8/video/…/thumbnails/","objectid":"df112e7add055c022b69a925c6dda6d0",
 "key":"8a1615a69b1d80c53cf5d2696a09c6a6","status":"success"}
```

要点：
- `duration` 单位为**秒**（427），写 enc 时必须 ×1000。
- `dtoken` 是上报路径的第二段，**由 status 下发**，不是页面常量（同一 objectid 多次请求稳定返回同值，实测 4 次一致）。
- 该接口同时下发 `mp3` 与 `download`，音频/下载链路可直接复用。
- 该接口会 `Set-Cookie` 三个会话 cookie：`k8s-ed=…; Path=/ananas`、`jrose=…; Path=/ananas`、`route=…; Path=/`，主机为 `mooc-p4-*`。也就是说**播放会话 cookie 确实在此产生**。

---

## 3. 视频任务点上报：完整参数表与 enc 计算

### 3.1 参数表（来自反混淆后的 `videojs-ext.min.js` 真实构造，非猜测）

上报 URL 由 `_0x23fdb6(faceCaptureObj, isdrag, playingTime, extra)` 拼装（该函数来自 `videojs-ext.min.js`，275744B，obfuscator.io，已完整解码，脚本 `raw_video/_pw/_dec6.js`）：

```js
var _0x21518a = [
  mArg.reportUrl, '/', mArg.dtoken, '?clazzId=', mArg.clazzId,
  '&playingTime=', playingTimeRaw,
  '&duration=', mArg.duration,
  '&clipTime=', clipTime,
  '&objectId=', mArg.objectId,
  '&otherInfo=', mArg.otherInfo,
  '&courseId=', mArg.courseId,
  '&jobid=', mArg.jobid,
  '&userid=', mArg.userid,
  '&isdrag=', isdrag,
  '&view=pc',
  '&enc=', md5(encRaw),
  '&rt=', mArg.rt,
  '&videoFaceCaptureEnc=', faceCaptureObj.videoFaceCaptureEnc,
  '&dtype=Video',
  '&_t=', new Date().getTime(),
  '&attDuration=', mArg.attDuration,
  '&attDurationEnc=', mArg.attDurationEnc,
  '&courseEngineInfo=', isSameOriginParent
].join('');
```

| 参数 | 来源 | 取值/示例 | 说明 |
|------|------|----------|------|
| 路径段 1 | `mArg.reportUrl` | `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089` | **已含 `/a/{cpi}`**，cpi=567514089，不是 clazzid |
| 路径段 2 | `status.dtoken`（`mArg.dtoken`） | `9c384f42432aafd3608769a6935b13e1` | 由 `/ananas/status` 下发 |
| `clazzId` | `mArg.clazzId` | `156718205` | **驼峰**，与路径里的 cpi 不同 |
| `playingTime` | 播放器当前秒 | `60` | 若含 `-`（如 `0-60`）则取后半段 |
| `duration` | status / mArg | `427` | 秒 |
| `clipTime` | `(mArg.startTime||'0') + '_' + (mArg.endTime||mArg.duration)` | 从头播 = `0_427` | **不是常量**，跳播时为 `拖拽起点_终点` |
| `objectId` | 附件 | `df112e7add055c022b69a925c6dda6d0` | |
| `otherInfo` | 附件 | `nodeId_1261604285-cpi_567514089-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_f86e811e20372a1de81bdd3c751a704c&courseId=267876145` | **末尾自带 `&courseId=…`**，必须整体 URL 编码，否则参数被截断 |
| `courseId` | mArg | `267876145` | |
| `jobid` | 附件 | `1630205351721129` | video 附件**无 jtoken** |
| `userid` | `_uid` | `<REDACTED_UID>` | 不是 fid |
| `isdrag` | 播放器事件 | `0`=正常心跳，`1`/`2`=拖动 | 见 §3.3 的短路条件 |
| `enc` | md5(见 §3.2) | `a9aaadff40a6147c3b8802745916f1c8`（pt=60,dur=427） | 32 位小写 hex |
| `rt` | mArg.rt / otherInfo `rt_d`/`rt_1` | `0.5`（默认）／`0.9`（`rt_d`）／`1`（`rt_1`） | 仓库已有该回退逻辑 |
| `videoFaceCaptureEnc` | 附件 | `3264fd441172967faa852804ff1b6add` | 人脸抓拍，无抓拍时为空串 |
| `dtype` | 常量 | **`Video`（首字母大写）** | 反混淆常量 `0x29f` = `"&dtype=Video"` |
| `_t` | `Date.getTime()` | 13 位毫秒 | |
| `attDuration` | 附件 | `427` | |
| `attDurationEnc` | 附件 | `d9e908739f82f14501dd7c145ee655a8` | 附件自带，不是自己算的 |
| `courseEngineInfo` | 同源父窗口判定 | `false` | `sameOriginParentWindow.xxx=='1'` 时为 `true` |

### 3.2 enc 计算（三方对照）

**服务端要求的明文（反混淆 `Ext.String.format` 调用，常量 `0x548`）**

```
[{0}][{1}][{2}][{3}][{4}][{5}][{6}][{7}]
 0 clazzId  1 userid  2 jobid||''  3 objectId  4 ptMs  5 'd_yHJ!$pdA~5'  6 durationMs  7 clipTime
```

即

```
encRaw = "[" + clazzId + "][" + userid + "][" + (jobid || "") + "][" + objectId + "][" + pt*1000 + "][d_yHJ!$pdA~5][" + duration*1000 + "][" + clipTime + "]"
enc    = md5_hex(encRaw)
```

**实测样本（-- 可直接作为测试向量）**

| 场景 | encRaw | md5 |
|------|--------|-----|
| pt=60, dur=427, 从头播 | `[156718205][<REDACTED_UID>][1630205351721129][df112e7add055c022b69a925c6dda6d0][60000][d_yHJ!$pdA~5][427000][0_427]` | `a9aaadff40a6147c3b8802745916f1c8` |
| pt=120, dur=427 | `[156718205][<REDACTED_UID>][1630205351721129][df112e7add055c022b69a925c6dda6d0][120000][d_yHJ!$pdA~5][427000][0_427]` | `dfcbf44d1ba855367cbfc04004a2c1c8` |
| pt=60，末段误写 `0_427` 以外的 `0_0` | — | `9ba0735ed1f8818717956590ef5504bc`（对照用） |
| jobid 置空 | `[…][][…]` | `9a3ca645a2daa04158ea9318fd0bbd1b` |

**与仓库实现（`rust/coursehub/src/platform/chaoxing.rs`）对照**

```rust
// 233-247
pub fn cx_enc(clazz_id, userid, job_id, object_id, playing_sec, duration_sec) -> String {
    let raw = format!(
        "[{clazz_id}][{userid}][{job_id}][{object_id}][{}][d_yHJ!$pdA~5][{}][0_{duration_sec}]",
        playing_sec * 1000, duration_sec * 1000);
    format!("{:x}", Md5::digest(raw.as_bytes()))
}
```

| 项 | 仓库实现 | 实测/反混淆真值 | 判定 |
|----|----------|-----------------|------|
| 字段顺序 | clazz,userid,jobid,objectId,ptMs,盐,durMs,clip | 同 | ✅ 一致 |
| 盐 | `d_yHJ!$pdA~5` | 同 | ✅ |
| pt/dur ×1000 | 是 | 是 | ✅ |
| clipTime | 硬编码 `0_{duration}` | `(startTime‖'0')_{endTime‖duration}` | ⚠️ 仅"从头顺序播放"等价；跳播/续播场景必错 |
| jobid 空值 | 直传 | `job_id || ''` | ✅ 等价（Rust 传空串即可） |
| dtype | `dtype` 变量（调用处传 `"video"`，见 873 行） | **`Video`** | ❌ 大小写不符 |
| rt | `0.9`/`1` 二选回退 | `mArg.rt` 优先，默认 `0.5` | ⚠️ 顺序应"先用 mArg.rt，缺省再回退" |
| otherInfo | 直传附件值 | 附件值含 `&courseId=…` | ⚠️ 若拼接时不编码，会污染 courseId |
| 路径 | `/a/{cpi}/{dtoken}`（907-909 行） | 同 | ✅ |
| 缺参 | 未传 `_t`? | `_t` 毫秒必带 | ✅ 946-947 行已补 `rt`、`_t` |

### 3.3 上报的短路条件（不满足就别发请求）

反混淆原文：

```js
if (!mArg.reportUrl) return;                       // 无 reportUrl 不上报
if (mArg.xx == 1 || mArg.yy == 1) return;          // 页面级开关（播放限制/忽略控制）
...
if (ptMs == mArg.duration * 1000 && isdrag == 2) return;  // 已播到结尾且非拖动 → 不上报
```

含义：`playingTime == duration` 且 `isdrag==2` 时不发；正常心跳（`isdrag=0`）到结尾仍会发一次"完成"。

### 3.4 实测结果：403 的准确形态

6 类假设（lead 侧）+ 我方 3 组路径 × 会话 cookie 复测，**全部 403**：

```
GET /mooc-ans/multimedia/log/a/567514089/9c384f42432aafd3608769a6935b13e1?…  → 403
GET /mooc-ans/multimedia/log/a/567514089/1630205351721129?…                    → 403
GET /mooc-ans/multimedia/log/a/156718205/1630205351721129?…                    → 403
```

响应正文（`w_t1_pt60.txt`，2395B HTML 错误页）关键行：

```html
<dd>【9011】很抱歉，您没有权限访问这个页面！code=6 </dd>
<div class="infoCon">
  <p><REDACTED_UID></p>          <!-- userid 已被识别 -->
  <p><REDACTED_IP></p>     <!-- 出口 IP -->
  <p>mooc-p4-2924708611-pbkdq</p>  <!-- 服务端实例 -->
  <p>2026-12-10 21:42:07</p>
</div>
```

同一路径不同时刻 `code` 在 2 / 5 / 6 之间浮动，说明是服务端**状态机/会话校验**分支，而非参数格式错误（参数错误会返回 JSON `{"status":false,"msg":…}`，见 §4 反例）。
对照：垃圾路径 `/log/zzz` → 404，说明该路径"存在但校验失败"。

附加证据：`/ananas/status` 会发 `k8s-ed`/`route` 会话 cookie，即使把这些 cookie 带进上报请求（`r_p_*`）仍 403；`POST` 返回 405（只接受 GET）。

**结论（实测边界）**：`multimedia/log` 需要浏览器播放器上下文产出的会话/风控凭证（可能绑定 `referer`+播放器心跳时序+IP+UA 指纹），纯 HTTP 重放拿不到。参数表与 enc 公式已可 100% 复现，失败点在会话鉴权层。

---

## 4. 文档/阅读任务点上报（实测通过）

### 4.1 接口与参数

```
GET https://mooc1.chaoxing.com/mooc-ans/job/document
      ?jobid={attachment.jobid}
      &knowledgeid={章节 knowledgeid}
      &courseid={courseid}
      &clazzid={clazzid}
      &jtoken={attachment.jtoken}
      &checkMicroTopic=true
      &microTopicId=
      &courseEngineInfo=false
Referer: https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId={knowledgeid}&courseId={courseid}&clazzid={clazzid}&cpi={cpi}&mooc2=1
```

- **无 enc、无 md5、无 dtoken**，一次 GET 即完成。
- `jtoken` 必须逐任务点取（`attachment.jtoken`），不能用 `defaults.ktoken`。
- `checkMicroTopic` 必须字面量 `true`。
- 幂等：已完成的点再打，返回 `{"msg":"知识点已经完成","status":true}`。

### 4.2 成功与失败的真实分野（关键发现）

对 5 个 document 任务点做矩阵实测（`_q14.py`）：

| 课程 clazz/course | knowledgeid | 附件 `jobid` | `property._jobid` | 结果 |
|---|---|---|---|---|
| 154195197 / 266910213 | 1241505377 | `1602382379304255` | 同值 | **200 `{"msg":"知识点已经完成","status":true}`（45B）** |
| 159438784 / 269035476 | 1281408509 | `1793782447973153` | 同值 | **200 `{"msg":"知识点已经完成","status":true}`（45B）** |
| 154953027 / 224451327 | 556027363 | **null** | `1648705627160452` | 200 `{"msg":"illegal params","status":false}`（39B） |
| 154953027 / 224451327 | 556027364 | **null** | `1648705710019634` | 同上 illegal params |
| 154953027 / 224451327 | 556027365 | **null** | `1648705775013419` | 同上 illegal params |

→ **规则：只有附件顶层 `jobid` 存在时可直接调用；顶层 `jobid` 为 null 的 document，`property._jobid` 不是上报 jobid**，服务端不认，返回 `illegal params`。这类点必须从文档 iframe 页（`/ananas/modules/document/index.html` 的 data 参数）取真实 jobid，否则永远 39B。

### 4.3 反例证据（`docs/chaoxing-research/live/raw_video/e_*.txt`、`x_*.txt`）

| 变体 | 结果 |
|------|------|
| 漏 `jtoken` | 200 39B `illegal params` |
| `checkMicroTopic=false` | 200 39B `illegal params` |
| `clazzId`/`courseId` 驼峰 | 200 39B `illegal params` |
| 追加 `ut=s` / `enc=` / `_dc=` | 200 39B `illegal params` |
| 走 `/ananas/job/document` | 200 46B `无效的参数`（GBK） |
| 走 `/mooc-ans/job/readv2` | 200 39B `illegal params` |

---

## 5. 直播任务点

### 5.1 端点实测

| 候选 | 结果 |
|------|------|
| `GET /ananas/job/live?clazzid&courseid&knowledgeid[&jobid][&ut=s][&cpi]` | **200 / 46B `{"msg":"这个任务点不存在","status":false}`** → 路由存在，参数不足或该章无 live 点 |
| `GET /mooc-ans/job/live…` | 404 |
| `GET /mooc-ans/live/list…` | 404 |
| `GET /ananas/live/liveInfo…` | 404 |
| `GET /mooc-ans/knowledge/live…` | 404 |

### 5.2 现状与待补

- 已抽样的 4 门课 44 章卡片里**没有 type=live 的任务点**（只有 video/document），所以 `/ananas/job/live` 无法拿到真实 `jobid` 验证成功分支。
- 代码层已识别 live 类型但无独立实现：`rust/coursehub/src/platform/chaoxing.rs:436` `if !matches!(kind.as_str(), "video" | "document" | "live")`、`:1224` `"video" | "live" => …`（live 目前按 video 路径兜底）。
- 建议拿到 live 样本后按同构路径验证：任务点完成 → `/ananas/job/live`（无 enc，参考 document 模式）；观看时长若走 `multimedia/log`，`dtype` 预计为 `Live`，enc 明文结构需重新抓播放器脚本（live 播放器为独立 iframe）。
- 拉流地址：`/ananas/status` 只服务点播文件；live 拉流需从 live iframe 页的 `mArg`/`liveInfo` 取（当前无样本，标注为未实测边界，不做脑补）。

---

## 6. 音频任务点

- `/ananas/job/audio` → **404**，不存在独立音频任务点完成接口。
- 音频播放元数据复用 `/ananas/status`（响应里直接给 `mp3:"…/mp3/"`），播放地址即 `status.mp3`。
- 若课程以 audio 型任务点下发，其完成上报预计复用 `multimedia/log` 且 `dtype=Audio`；当前 44 章样本中**无 audio 型任务点**，未取得成功样本（标注为未实测边界）。

---

## 7. 差异修正建议（按优先级）

1. **`dtype` 改为 `Video`**（大写 V）。依据：`videojs-ext.min.js` 常量 `0x29f = "&dtype=Video"`；仓库 `chaoxing.rs:873` 把变量透传，调用方传的是 `"video"`。
2. **`clipTime` 不再硬编码 `0_{duration}`**：改为 `(startTime || "0") + "_" + (endTime || duration)`。`chaoxing.rs:864` 固定 `0_{duration}`，仅在从头连续播放时正确；一旦支持续播/跳播就会与服务端记录不一致。
3. **`enc` 与 `clipTime` 必须同源**：`cx_enc()` 目前内部又拼了一次 `0_{duration_sec}`，应把 clipTime 作为入参传入，避免两处各算一套。
4. **`rt` 取值顺序**：先 `mArg.rt`（页面下发），为空再按 `otherInfo` 里的 `rt_d`→`0.9` / `rt_1`→`1` 回退；当前实现直接按 otherInfo 推断，若页面给了 `rt` 会覆盖错。
5. **`otherInfo` 必须整体 URL 编码**：其值形如 `nodeId_…-enc_…&courseId=267876145`，内含 `&`。若与 `&courseId=` 参数并列拼接而不编码，服务端会把 `courseId` 解析成 otherInfo 的尾巴，主参数缺失。
6. **文档任务点加"顶层 jobid 存在性"守卫**：`attachment.jobid == null` 时不要用 `property._jobid` 直接上报（必 39B `illegal params`），应先取 iframe 页真实 jobid，取不到就跳过并记日志。
7. **文档任务点无需 enc**，不要在实现里给它套 md5；仅 `checkMicroTopic=true` + `jtoken` + 正确 Referer 三者必需。
8. **上报失败分类**：把 403 HTML（含 `【9011】…code=N`）与 200 JSON 分开处理。403 属于会话/风控层，重试无意义；200 `illegal params` 才需要修参数。

---

## 8. 证据文件索引（`docs/chaoxing-research/live/raw_video/`）

| 文件 | 内容 |
|------|------|
| `v_status_0.txt` `v_status_1.txt` `v_status_2.txt` `v_status_flag0.txt` | `/ananas/status` 4 次响应（978B），dtoken/duration/播放地址 |
| `v_module_page.txt` | 视频模块页 HTML 25369B |
| `v_init_v1..v4.txt` `v_init_basic.txt` `v_init_card.txt` `v_init_nomid.txt` `w_init_full.txt` | initdatawithviewer 全部 `[]` |
| `v_cards.html` `v_marg.json` | cards 页与解析出的 mArg（含 reportUrl/ktoken/attDurationEnc/videoFaceCaptureEnc） |
| `w_t1_pt60.txt` `w_t2_pt120.txt` | 视频上报 403 原始 HTML（含 9011/code/实例号） |
| `r_p_dtoken.txt` `r_p_job.txt` `r_p_clz.txt` | 三种路径段 + 会话 cookie 复测，仍 403 |
| `x_doc_154195197.txt` `x_doc_159438784.txt` `x_doc_154953027.txt` | 文档任务点成功/失败原文 |
| `e_1_as_is`…`e_6_ananas.txt` `d_*.txt` | 文档任务点 6 组反例 |
| `y_live_jobid.txt` `y_live_job_ut.txt` `y_live_mooc_know.txt` `y_live_list.txt` `y_live_api.txt` `y_live_taskpoint.txt` | live 端点族探测 |
| `y_audio_job.txt` `y_video_job.txt` `y_videodown.txt` `y_subtitle.txt` `y_knowledge_cards.txt` | audio/video/videodown/subtitle/cards 探测 |
| `js/videojs-ext.min.js` `js/index.js` | 播放器脚本原件（解码器 `_pw/_dec6.js`） |
| `_q9.py`…`_q14.py` `_v.py` `_rep.py` `_doc*.py` | 全部可复跑实测脚本 |

---

## 9. 复现步骤

```bash
cd docs/chaoxing-research/live/raw_video
printf '%s' "$(cat ../cookie.txt)" > /dev/null   # 确保 Cookie 就位

python _q9.py     # 抓 cards 并抽 reportUrl/initdataUrl/attDurationEnc（得到 mArg 真值）
python _v.py      # status 4 次 + 模块页 + initdata 5 变体
python _q10.py    # 用真实 otherInfo/attDurationEnc 上报（预期 403 HTML）
python _q13.py    # live/audio/videodown/subtitle 端点族探测
python _q14.py    # document 任务点成功/失败矩阵（预期 2 成功 3 illegal params）
```

解码播放器脚本：

```bash
cd docs/chaoxing-research/live/raw_video/_pw
node _dec6.js ../js/videojs-ext.min.js 0x548 0x428 0x29f 0x370 0x124
# → {"0x548":"[{0}][{1}][{2}][{3}][{4}][{5}][{6}][{7}]", "0x428":"&playingTime=",
#    "0x29f":"&dtype=Video", "0x370":"&attDurationEnc=", "0x124":"&enc="}
```
