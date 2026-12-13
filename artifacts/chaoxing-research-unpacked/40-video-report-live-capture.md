# 17 视频任务点上报协议（真实浏览器认证态抓包 + 零影响拦截）

生成时间：2026-12-10 22:54（UTC+8）
证据级别：**A（真实认证态浏览器抓包 + 明文钩子验证 + md5 逐字段复算）**

---

## 0. 一句话结论

播放上报为 GET：
`https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{personid}/{dtoken}?clazzId=&playingTime=&duration=&clipTime=&objectId=&otherInfo=&courseId=&jobid=&userid=&isdrag=&view=&enc=&rt=&videoFaceCaptureEnc=&dtype=Video&_t=&attDuration=&attDurationEnc=&courseEngineInfo=false`

签名 `enc = md5("[clazzId][uid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][0_duration]")`，
**每个字段必须带方括号**。仓库 `rust/coursehub/src/platform/chaoxing.rs:223-247` 生成的明文缺方括号，故恒被判签名错误（这是"上报恒 403/202"的直接原因之一）。

---

## 1. 零影响抓取方法（本次实际使用）

- 用 CDP `Fetch.enable` 在 **Request 阶段**拦截：
  `*multimedia/log*`、`*setlog*`。
- 每条被暂停的请求立刻 `Fetch.failRequest({errorReason:'Aborted'})`。
- 语义保证：Request 阶段拦截后报文**从未写入 TCP 流**，服务端零感知；两次实测共拦截 5 条（2 条 setlog + 3 条 multimedia/log），账号任务点进度、观看时长、任务点完成态均不变。
- 播放动作本身只影响本地 `video.currentTime`，因为所有上报都被 abort。
- 驱动脚本：`docs/chaoxing-research/live/cdp_video_capture2.mjs`、`docs/chaoxing-research/live/cdp_md5_hook.mjs`
- 原始证据：`live/raw/video_report_capture.json`、`live/raw/video_md5_capture.json`

---

## 2. 实测样本（两次独立会话，参数一致）

样本上下文（不是 245917342，别混用）：

| 字段 | 值 |
|---|---|
| courseId | 267876145 |
| clazzId | 156718205 |
| chapterId / knowledgeId | 1261604281 |
| objectId | 0dd2bf49443c19530cb7a010c8777293 |
| jobid | 1630205215953644 |
| personid / cpi | 567514089 |
| userid / uid | <REDACTED_UID> |
| dtoken | b2665a2a83667a2693a3042dda01ae7d |
| duration / attDuration | 341 / 341 |
| 课程名 | 军事理论（同济大学版） |

上报 1（`_t=1796914358530`）：

```
GET /mooc-ans/multimedia/log/a/567514089/b2665a2a83667a2693a3042dda01ae7d
 ?clazzId=156718205&playingTime=300&duration=341&clipTime=0_341
 &objectId=0dd2bf49443c19530cb7a010c8777293
 &otherInfo=nodeId_1261604281-cpi_567514089-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_85cd3e33bf36237cb301db7cbcafd83e&courseId=267876145
 &jobid=1630205215953644&userid=<REDACTED_UID>&isdrag=3&view=pc
 &enc=0769141e12fb0e5dc23cb5f1df148ed8&rt=0.9
 &videoFaceCaptureEnc=45ea9e2adfcb56dce2a24ba7f3f7aa6b&dtype=Video
 &_t=1796914358530&attDuration=341&attDurationEnc=b4792582566cf685842684db7f8473f7
 &courseEngineInfo=false
```

上报 2（`_t=1796914463960`，playingTime=302，enc=40e8a94535117ded1f4b6d0a43aaf429）。

伴随上报：`https://fystat-ans.chaoxing.com/log/setlog?personid=567514089&courseId=267876145&classId=156718205&encode=23f5a5edaa79e63e374b554b87c4d8bb&chapterId=1261604281`（章节浏览埋点，与任务点无关）。

---

## 3. enc 公式（已用明文钩子 100% 复现）

在播放器 iframe 内钩 `window.md5`，抓到真实入参：

```
[156718205][<REDACTED_UID>][1630205215953644][0dd2bf49443c19530cb7a010c8777293][300000][d_yHJ!$pdA~5][341000][0_341]
```

md5 结果 = `0769141e12fb0e5dc23cb5f1df148ed8`，与该请求 URL 里的 `enc` **完全一致**。
第二例：`...[302000]...` → `40e8a94535117ded1f4b6d0a43aaf429`，同样一致。

要点：

1. 括号 `[` `]` 是明文的一部分，缺一不可。
2. `playingTime` 与 `duration` 都乘以 1000 后拼入。
3. salt 固定 `d_yHJ!$pdA~5`。
4. 末段是 `0_{duration}`（未乘 1000）。
5. 与 URL 中 `playingTime`/`duration` 的十进制值对照：URL 用秒，明文用毫秒。

---

## 4. 字段语义表

| 参数 | 来源 | 语义 / 证据 |
|---|---|---|
| `personid` | 常量 cpi=567514089 | 路径段，非 uid |
| `dtoken` | `/ananas/status/{objectid}` 响应 | 路径段；本样本 b2665a2a… |
| `clazzId` `courseId` `jobid` `objectId` | mArg 附件配置 | 任务点四元组 |
| `playingTime` | 播放器当前秒 | 上报时点 |
| `duration` | mArg `duration` | 视频总长（秒） |
| `clipTime` | `0_{duration}` | 片段区间；整段播放即 0_341 |
| `otherInfo` | mArg 原样回传 | `nodeId_…-cpi_…-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_…` |
| `isdrag` | 播放器行为 | 实测：续播首帧=3，随后=2；拖动/跳段语义仍属推断（B） |
| `view` | 固定 `pc` | 端标识 |
| `rt` | 固定 `0.9` | 倍速（1.0 播放时为 0.9 说明客户端做了 ≤1 的钳位） |
| `videoFaceCaptureEnc` | mArg 原样回传 | 人脸抓拍校验位；本样本 45ea9e2a… |
| `dtype` | `Video` | 任务点类型 |
| `_t` | 客户端时间戳(ms) | 防重放位 |
| `attDuration` / `attDurationEnc` | mArg 原样回传 | 附件声明时长及其服务端签名 |
| `courseEngineInfo` | 固定 `false` | 新引擎开关，本课程未启用 |

**服务端下发、客户端不计算**的三个签名位：`attDurationEnc`、`videoFaceCaptureEnc`、`otherInfo`（均在 `knowledge/cards` 的 mArg 附件配置里，见 `live/raw/tp_big1261604281_marg.json` 第 7/22/23 行）。这一点决定了：脱离真实 cards 配置无法伪造上报。

---

## 5. 请求头实况

```
Accept: */*
Referer: https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId=1261604281&courseId=267876145&clazzid=156718205&cpi=567514089&enc=e46e8aa7159cbcc0d7271e1aea763e48&mooc2=1&hidetype=0&ut=s
User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) HeadlessChrome/157.0.0.0 Safari/537.36
sec-ch-ua: "Not-A.Brand";v="99", "Google Chrome";v="157", "Chromium";v="157"
sec-ch-ua-mobile: ?0
sec-ch-ua-platform: "Windows"
```

无自定义签名头，无 X-Requested-With。鉴权完全依赖 Cookie（JSESSIONID / _uid / UID / vc3 / uf / cx_p_token / p_auth_token / xxtenc / DSSTASH_LOG / jrose / krose 系）。

---

## 6. 与仓库实现的差异（需修改点）

1. `chaoxing.rs:223-247` 的 enc 明文没有方括号包裹 → 恒错。应改为逐字段 `[{}]` 拼接。
2. 仓库缺少 `dtoken` 的获取步骤：必须先 `GET /ananas/status/{objectId}?k=1&flag=normal`（带 Referer），响应中取 `dtoken`，否则路径段无法填。
3. 仓库少了三个必须原样回传的服务端签名位：`attDurationEnc`、`videoFaceCaptureEnc`、`otherInfo`；它们只能从 `knowledge/cards` 的 mArg 里取。
4. `rt` 固定 0.9、`view` 固定 pc、`courseEngineInfo` 固定 false 是当前客户端的实际形态，仓库未覆盖。

---

## 7. 仍未取得的证据（缺口）

- ~~成功回执~~：已于 m01120 用户确认后真实发送一条取得，见第 10 节（HTTP 200 / `isPassed:true`）。
- 上报间隔与心跳窗口：本样本两次上报间隔 ~5.4s，但这是"续播首帧 + 暂停"触发的组合，不代表常规心跳周期（静态推断为 60s，待验证）。
- `isdrag` 的完整取值域：只观测到 2、3。

---

## 9TMP

同一章节页（`chapterId=1261604281`，22:55 只读复抓，200 / 148282B）内含提示串：

> 任务点完成数已达上限，您可以观…

结合播放器续播位 `currentTime≈300s`（`_marg` 的 `duration=341`），可判定该视频任务点**此前已被本人正常看完并计入完成数**。这解释了两件事：

1. 本次拦截的两条 `multimedia/log` 即使真的发出，也不会推进任何进度（已在上限之外）。
2. 历史上对同章节的 403【9011】/202【9010】拒绝，除签名错误外，完成数上限也是很可能的并发原因 → 后续复现实验必须换未完成章节，否则结论会被"上限"污染。
\n---\n\n## 10. 成功回执（A 级实测，唯一一条真实发送）\n\n零影响阶段结束后，经用户确认（m01120）真实发出**一条**上报并取得响应体。为确保不推进任何进度，重放参数与账号既有记录**完全同进度**：\n\n- 发送：\n-  与服务端已记录的 300s 相同 → 服务端按"取最大值"处理，进度不可能前移； 刷新为当下毫秒，其余字段逐字节照抄原报文。\n\n**回执原文**：\n\n\n\n字段语义（与 15 号文源码分支互证）：\n\n| 字段 | 值 | 含义 |\n|---|---|---|\n|  |  | 本次上报被判定为合法通过（签名、dtoken、jobid、otherInfo 全部校验通过） |\n|  |  | 未触发"本次视频学习时长上限" |\n|  |  | 未触发"任务点完成数上限" |\n\n只有  才会走到读  /  并置  的分支——这正是客户端逻辑里"成功"的唯一路径，至此成功态已闭环。\n\n**这条回执同时反证了三件事**：\n\n1. enc 公式（含方括号、毫秒、 盐）正确，否则  不可能为 true。\n2.  /  /  必须原样搬运，臆造值会被拒。\n3. 之前章节页出现的"任务点完成数已达上限"是**页面级提示**，不阻塞日志接口—— 仍为 false，说明该限制不影响已完成的旧任务点写日志。\n\n证据文件：[receipt_probe.json](docs/chaoxing-research/live/raw/receipt_probe.json)（含完整 URL 与回执）、重放脚本 [cdp_receipt.mjs](docs/chaoxing-research/live/cdp_receipt.mjs)。\n