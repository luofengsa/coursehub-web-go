# 22 · rust/coursehub 落地补丁清单（按实测协议对齐）

> 全部条目都来自本轮认证态实测，行号对应 `rust/coursehub/src/platform/chaoxing.rs`（1564 行）与 `http.rs`。
> 每条给：**现状 → 实测事实 → 改法**。

## P0 · 阻断级（现在的文档/阅读任务点打卡根本没打到正确端点）

### P0-1 端点路径写错：`/ananas/job/...` → `/mooc-ans/job/...`

- 现状：`chaoxing.rs:818` 用 `https://mooc1.chaoxing.com/ananas/job/document`，`:825` 用 `.../ananas/job/readv2`。
- 实测：`/ananas/job/document` 命中的是静态资源路由；真正的打卡端点是 `https://mooc1.chaoxing.com/mooc-ans/job/document`，实测 200 `{"msg":"考核点已经完成","status":true}`。
- 改法：两处 host+path 前缀都换成 `/mooc-ans/job/`。

### P0-2 文档任务点缺 `checkMicroTopic=true`

- 现状：`chaoxing.rs:818` 的 URL 没有 `checkMicroTopic`/`microTopicId`。
- 实测：缺参或传 `false` → 200 / 39B `{"msg":"illegal params","status":false}`；传 `checkMicroTopic=true&microTopicId=` → 正常。
- 改法：query 追加 `checkMicroTopic=true&microTopicId={microTopicId}`（`microTopicId` 取 `card.microTopicId`，通常为空）。

### P0-3 `jtoken` 取错层级

- 现状：`chaoxing.rs:787` `jtoken: object_string(property, "jtoken")` —— 读的是 `property` 子对象。
- 实测：`jtoken` 在**附件顶层**（`attachments[i].jtoken`，如 `6e67c9b036d5cfe34dbbe866de0dc808`），`property` 里没有。前端 `jobToken()` 也是拿顶层 `item.jtoken`。
- 改法：`jtoken: object_string(card, "jtoken").or_else(|| object_string(property, "jtoken"))`。

### P0-4 文档任务点 `jobid` 回退错字段

- 现状：`chaoxing.rs:773-776` 先读 `card.jobid`，空则读 `property.jobid`。
- 实测：`property` 里保存的是 **`_jobid`**（下划线开头），`property.jobid` 不存在；但**顶层 `jobid` 为空时服务端不接受 `property._jobid` 顶替**（6 种组合全 illegal params）。
- 改法：回退顺序 `card.jobid` → 空。**顶层为空就不要发打卡请求**：前端 `isJob()` 恒 false 时会直接 `window.open` 打开文档，不发 `/job/document`；`property._jobid` 只用于文档内页匹配 `downloadEnc`，不能顶替。

## P1 · 正确性（会导致视频链路对不上真实页面）

### P1-1 `rt` 正则覆盖不足

- 现状：`chaoxing.rs:897` `Regex::new(r"-rt_([1d])")`。
- 实测：`otherInfo` 里会出现 `-rt_0.5` 这类小数（不止 `d`/`1`）。
- 改法：`-rt_([0-9.]+)`，解析为 f64 后再用。

### P1-2 `videoFaceCaptureEnc` 取错层级

- 现状：`:793` 从 `property` 取。
- 实测：在附件顶层（`attachments[i].videoFaceCaptureEnc = 45ea9e2adfcb56dce2a24ba7f3f7aa6b`）。
- 改法：先读 `card`，再回退 `property`。

### P1-3 `extract_marg` 的解析方式脆弱

- 现状：`chaoxing.rs:385` `extract_marg(page)`，且下游有 `body.replace(' ',"")` 之类处理。
- 实测：`cards` 页里 `mArg` 出现 4 次（`mArg = ""` 干扰、真值、`}; }catch(e){}`、`var attachments = mArg.attachments`）。必须用 `mArg\s*=\s*\{` 锚定后做**花括号配平**截取，再 `serde_json::from_str`。字符串压缩会破坏 `otherInfo` 原样串。
- 改法：正则锚定 + 配平扫描，禁止对整页做空白压缩。

### P1-4 视频上报 URL 不是硬拼出来的

- 现状：`chaoxing.rs:242` 的 enc 公式 + 自拼 URL。
- 实测：`mArg.defaults.reportUrl = https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/567514089`（路径段是 **cpi**，不是 clazzid），前端拼 `reportUrl + '/' + dtoken`，`dtoken` 来自 `GET /ananas/status/{objectid}?k=<fid>&flag=normal`。
- 改法：reportUrl 从 `mArg.defaults` 读，路径段用 **`dtoken`**（不是 jobid），并带 `_t=<毫秒>`；dtoken 从 `ananas/status` 取。

### P1-5 视频上报仍会被 403 挡（未解决，需记录为已知边界）

- 实测：不管 enc 用哪种公式、Referer 用章节页还是播放页、路径段用 cpi/jobid/dtoken，`/mooc-ans/multimedia/log/...` 一律 403 `【9011】很抱歉，您没有权限访问这个页面！code=2`；POST → 405。垃圾路径 `/log/zzz` → 404（说明不是路径封锁）。
- 结论：该端点有**播放会话鉴权**，纯 HTTP 侧暂未拿到放行条件。实现应把 403 当「不可用」而非「重试」，并把「视频任务点上报」标记为实验性。

### P1-6 `dtype` 大小写：`video` → `Video`

- 现状：仓库上报串里 `dtype=video`。
- 实测：`js/videojs-ext.min.js` 反混淆后常量为 **`&dtype=Video`**（首字母大写）；视频链路其余参数与仓库一致。
- 改法：改常量。

### P1-7 `clipTime` 必须与 `enc` 同源

- 现状：`chaoxing.rs:864` 硬编码 `0_{dur}`，而 `cx_enc()` 另算一套。
- 实测：`clipTime = (startTime||'0') + '_' + (endTime||duration)`；`enc` 明文末段用的也是同一个 `clipTime`。二者不同源就会出现「enc 与 clipTime 对不上」的自相矛盾请求。
- 改法：先算出 `clip_time`，再分别喂给 `enc` 与 query。

### P1-8 `rt` 优先取 `mArg.rt`

- 现状：`:897` 只从 `otherInfo` 正则抠 `rt_`。
- 实测：外层 `mArg.rt` 常直接存在，`otherInfo` 里的 `rt_d`/`rt_1` 只是回退。
- 改法：`marg.rt` → `otherInfo` 正则（`([0-9.]+)`）→ 缺省 1.0。

### P1-9 `otherInfo` 必须整体 URL 编码

- 现状：直接拼进 query。
- 实测：`otherInfo` 末尾自带 `&courseId=…`（如 `...-enc_85cd…&courseId=267876145`），不编码会把真实 `courseId` 参数截断。
- 改法：`urlencoding::encode(&other_info)`。

### P1-10 文档打卡的三种结果要分开归类

- `200 {"status":true,"msg":"知识点已经完成"}` / `"考核点已经完成"` = 成功（措辞随课程配置不同，别只匹配一种）。
- `200 39B "illegal params"` = 顶层 jobid 为空（语义性失败，重试无用）。
- `403 + HTML 拦截页` = 风控，退避后重试。
## P2 · 能力缺口（协议已探明，代码零实现）

| 能力 | 现状 | 实测协议 | 落点 |
|---|---|---|---|
| 签到 | `chaoxing.rs:1223-1245` 的 `kind` 只分派 `video\|live\|document\|read`，其余 `_ => true` 假成功；全仓无 `activelist`/`preSign` 调用 | 见 17 号报告：activelist 必须逐课；preSign→analysis→analysis2→stuSignajax；`analysis2` 无服务端校验 | 新增 `sign.rs`，`SignKind` 由 `otherId` 判定 |
| 作业/考试 | `POST /api/tasks/submit` 对 `brush`/`doHomework` 恒 501（`web/app.rs:724-729`） | 见 15 号报告：`/mooc-ans/mooc2/work/list`、`/mooc-ans/mooc2/work/task?workId=&answerId=&enc=`、`/exam-ans/mooc2/exam/exam-list?enc=<examEnc>&openc=` | 新增 `work.rs`/`exam.rs` |
| 资源/云盘/下载 | 全仓零实现；`refresh_meta` 只从 `ananas/status` 取 `dtoken`/`duration`，同响应里的 `download`/`pdf`/`filename` 被丢弃 | 见 19 号报告：`s3.cldisk.com/sv-w7/doc/{md5末6位两两分段}/{oid}/pdf/{oid}.pdf` 免鉴权；`batchDownload` 优于 `downloadData` | 新增 `chaoxing_res.rs` |
| 消息/讨论 | 无 | 见 16 号报告 | 新增 `im.rs` |
| 课程/章节 | 只扫描不落库 | 见 07/09/10 号报告（enc 三级传递、8 票据页） | 复用现有 `course` 结构 |

## P3 · 工程项

1. **`http.rs:9` `MAX_RESPONSE_BYTES = 8 << 20`** 会截断大 zip/pdf（实测有 10.9MB 的 mp4、6.5MB 的 pdf）。下载通道要独立流式落盘，不要走这个上限。
2. **`chaoxing_jobs` 配置从未被读取**：`web/app.rs:699/714` 只在写 ini，平台侧没有消费；并发度实际固定。建议 `chaoxing.rs` 的扫描循环读它（clamp 到 4~8）。
3. **`is_login_page`（`chaoxing.rs:250`）判据过松**：`body` 含小写 `login` 即判过期，正常页面也会命中（页面里到处是 `loginstatus.js`）。建议改用「页面是否含 `passport2` 跳转」或「`i.chaoxing.com/base` 是否 200」。

## 复现材料

| 材料 | 位置 |
|---|---|
| 任务点矩阵（4 门课 44 章） | `live/taskpoint_matrix.json`、`live/taskpoint_matrix2.json` |
| cards 原文（含 mArg） | `live/raw3/cards_big.html`、`live/raw3/cards_doc.html` |
| 文档打卡成功回执 | 21 号报告 §8 |
| 视频上报负结果矩阵 | 21 号报告 §7 |
| 原始脚本 | `live/_marg3.py`、`_docjob.py`、`_docjob3.py`、`_ananas.py`、`_vidlog*.py`、`_vidgate.py` |
