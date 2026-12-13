# 18 · Ananas 视频上报：实测协议契约（只读）

> 本轮边界：只挖协议，不写实现方案、不改 `rust/` 下任何文件。
> 证据级别：**A** = 真实服务端回执 / 前端源码逐行；**B** = 静态确证（反混淆源码）；**C** = 推断。
> 实测锚点：`docs/chaoxing-research/live/raw/receipt_probe.json` —— 200 + `{"isPassed":true,"videoTimeLimit":false,"hasJobLimit":false}`；同文件保留了被服务端接受的完整 URL。
> 关联文档：14（taskpoint/status 字段）、15（响应语义与状态机）、17（实抓与成功回执）、11（签名）、01（接口清单）。

---

## 1. 上报链路（一条视频任务点）

~~~text
knowledge/cards (HTML)
  └─ mArg = {...};  ──►  mArg.attachments[i]
        ├─ jobid / property.objectid / otherInfo / videoFaceCaptureEnc
        ├─ attDuration / attDurationEnc
        └─ mArg.defaults.reportUrl = https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}
                                  │
GET /ananas/status/{objectId}?k=1&flag=normal   （带 Referer: ananas 视频模块页）
  └─ 200 JSON {status:"success", dtoken, duration(秒), http/httpshd, ...}
                                  │
GET {reportUrl}/{dtoken}?clazzId=...&playingTime=...&enc=...   （Referer 同上）
  └─ 200 {"isPassed":true|false, "videoTimeLimit":bool, "hasJobLimit":bool}
     403 + body 含 code=20 + [restTime:N]  → 单次学习时长上限
~~~

- 路径段是 **dtoken**，不是 jobid（14 号文用前端源码 `reportUrl + '/' + dtoken` 定死）。
- `reportUrl` 尾部已含 `/a/{cpi}`，与硬编码 `/mooc-ans/multimedia/log/a/{cpi}/{dtoken}` 等价。

---

## 2. enc 明文模板（逐字节）

~~~text
enc = md5( "[" + clazzId + "][" + uid + "][" + jobid + "][" + objectId + "]"
         + "[" + playingTime*1000 + "][d_yHJ!$pdA~5]["
         + duration*1000 + "][" + clipTime + "]" )      // 小写 hex
~~~

| 段 | 取值 | 单位 | 说明 |
|---|---|---|---|
| 1 | clazzId | — | 页面 / URL 的 clazzid |
| 2 | uid | — | Cookie `_uid`（缺失时 `UID`），实测 `<REDACTED_UID>` |
| 3 | jobid | — | `attachments[i].jobid` 顶层；可为空串（前端 `jobid||''`） |
| 4 | objectId | — | `attachments[i].property.objectid` |
| 5 | playingTime × 1000 | **毫秒** | 拖动时为 `"起-止"` 的**止**端 ×1000（见 §3） |
| 6 | `d_yHJ!$pdA~5` | — | 固定盐，10 字符 |
| 7 | duration × 1000 | **毫秒** | 时长取 `/ananas/status` 的 `duration`（秒）×1000 |
| 8 | clipTime | — | `(startTime||'0') + '_' + (endTime||duration)`，默认 `0_{duration}` |

**三条硬约束（缺一即 403/拒收）**：
1. 八个方括号全部保留，盐在**第 6 段**；
2. 第 5、7 段是**毫秒**，而 URL 里的 `playingTime`/`duration` 是**秒**；
3. 第 8 段是**秒**，且随 clipTime 变化（不是固定串）。

**实测复核（A）**：回执样本
```
[156718205][<REDACTED_UID>][1630205215953644][0dd2bf49443c19530cb7a010c8777293][300000][d_yHJ!$pdA~5][341000][0_341]
```
MD5 = `0769141e12fb0e5dc23cb5f1df148ed8`，与 URL 中 `enc` 完全一致；该请求返回 `isPassed:true`。

---

## 3. 上报参数与来源

| 参数 | 来源 | 计算/透传 | 备注 |
|---|---|---|---|
| clazzId | 页面 URL `clazzid` | 透传 | 驼峰；路径段用 cpi |
| playingTime | 播放器 `currentTime`（秒） | 客户端 | 拖动时为 `起-止`；enc 取止端×1000 |
| duration | `/ananas/status` 的 `duration` | 服务端下发 | 秒；不进附件 |
| clipTime | `(startTime||'0')_(endTime||duration)` | 客户端 | 默认 `0_341` |
| objectId | `attachments[i].property.objectid` | 服务端下发 | 与 status 路径同值 |
| otherInfo | `attachments[i].otherInfo` | **原样拼接** | 尾部自带 `&courseId={courseId}`；服务端据此得到 courseId |
| courseId | otherInfo 尾部 | 服务端下发 | 前端 URL 数组里**没有**独立 courseId 段 |
| jobid | `attachments[i].jobid` | 服务端下发 | 顶层字段，不是 property._jobid |
| userid | Cookie `_uid` | 服务端下发 | 实测 <REDACTED_UID> |
| isdrag | 事件码 | 客户端 | 0 心跳 / 1 拖动 / 2 暂停 / 3 播放 / 4 结束 |
| view | 常量 `pc` | 客户端 | — |
| enc | §2 | 客户端计算 | md5 小写 |
| dtype | `Video` / `Audio` | 客户端 | 由任务类型决定 |
| rt | `attachment.rt || 0.9` | 服务端下发/缺省 | 样本无 rt → 实测 0.9 |
| videoFaceCaptureEnc | `attachments[i].videoFaceCaptureEnc` | 服务端下发 | 原样，不得臆造 |
| attDuration | `attachments[i].attDuration` | 服务端下发 | 原样 |
| attDurationEnc | `attachments[i].attDurationEnc` | 服务端下发 | 原样 |
| courseEngineInfo | 父窗 `isEngineNode=='1'` | 客户端 | 普通页面 false，可缺省 |
| _t | `Date.now()` | 客户端 | 毫秒防缓存 |

> otherInfo 的**编码语义**：前端是字符串拼接、**不做 URL 编码**，所以 `...-enc_85cd...&courseId=267876145` 里的 `&` 会被服务端当成参数分隔符，`courseId` 成为独立 query 参数。实测 URL 原文可证。

---

## 4. dtoken 获取链与生命周期

1. 先取 taskpoint：`GET /mooc-ans/knowledge/cards?...` 解析 `mArg`，拿 `objectId` 与 `reportUrl`。
2. `GET https://mooc1.chaoxing.com/ananas/status/{objectId}?k=1&flag=normal`，**必须带 Referer**（视频模块页 `/ananas/modules/video/index.html?...`；音频换 audio 页）。
3. 响应 200 且 `status=="success"` → 取 `dtoken`（32 位 hex）与 `duration`（秒）。实测样本：`dtoken=b2665a2a83667a2693a3042dda01ae7d`、`duration=341`。
4. 上报：`{reportUrl}/{dtoken}?{query}`。
5. dtoken 失效/403 时重取 status 刷新 dtoken 与 duration，**不是**重算 enc 能解决的。

关于 `k`：任务书给 `k=1`；14 号文实测样例亦为 `k=1`，另有一例 `k=`（空）同样 200。服务端是否强校验 `k` **未知**，只知三者都能拿到 dtoken。

---

## 5. 响应分支语义

| 条件 | 客户端行为 | 上报方应采取的语义 |
|---|---|---|
| 200 | `logCount=0` | 失败计数清零（任何一次成功即清零） |
| 200 且 body 无 `isPassed` | `parent.location.reload()` | 本次作废（典型登录态失效返回 HTML） |
| 200 且 `isPassed:true` | 计入；若 `hasJobLimit/videoTimeLimit=true` 则封后续视频入口 | **唯一成功态**；同时读两个 limit 标志 |
| 200 且 `isPassed:false` | jobid 为空才回调，否则静默丢弃 | 不推进、不重试 |
| 403 且 body 含 `code=20` | 取 `[restTime:N]` → 提示休息 N 分钟 → **return** | **单次学习时长上限，本轮必须停止** |
| 403 其他（HTML 风控页 9010/9011） | 计入失败计数 | 可换 dtoken/会话重试，但受计数约束 |
| `logCount>=4` | 清零并 `player.pause()`；202/302 重载、403 截取提示、其他 alert | 连续 4 次非 200 即暂停 |
| status 0（网络失败） | 同受 `logCount>=4` 约束 | 网络错误也计数 |

实测成功回执（A）：
~~~json
{"isPassed":true,"videoTimeLimit":false,"hasJobLimit":false}
~~~
→ 同时反证：enc 模板正确；`videoFaceCaptureEnc/attDuration/attDurationEnc` 必须原样搬运；页面级「完成数上限」提示不阻塞已登录态的日志接口。

---

## 6. 仓库实现与实测契约的差异清单

> 仅描述差异，不写改法。行号基于本轮读取时的 `rust/coursehub/src/platform/chaoxing.rs`（1636 行），文件本轮**未被修改**。

| 字段/行为 | 仓库现状（文件:行号） | 实测正确形态 | 差异性质 |
|---|---|---|---|
| enc 拼接 | `cx_enc` 234-249；调用 917-925 | 八段方括号、第 5/7 段毫秒、第 8 段 `0_{duration}` | **无差异**（逐字节一致，已用回执复核） |
| clipTime | 916：固定 `format!("0_{duration}")` | `(startTime||'0')_(endTime||duration)`，续播/拖动时起点非 0 | 取值模型差异（断点续播场景会签错） |
| courseId | 933：直接用调用方 `course_id` 参数 | 由 `otherInfo` 尾部 `&courseId=` 决定 | 取值来源差异 |
| otherInfo 编码 | 932 取值 + 1020-1022 整体 form 编码（`&`→`%26`） | 原样字符串拼接，不编码；`&` 被服务端当分隔符 | 序列化差异（服务端看到的 otherInfo 边界不同） |
| ananas/status 的 k | 1052-1055 / 1106-1109：`k={fid}`（缺省 1024） | 实测样例 `k=1`（另有 `k=` 空值成功） | 参数取值差异；服务端校验强度未知 |
| 首帧上报 | 1138-1143：`playingTime=duration`、`isdrag=4` 直接判完成 | 客户端 `isdrag=4` 只在 **ended** 事件发；首帧是 play(`3`) | 行为策略差异（不是签名差异） |
| 心跳事件码 | 1156-1158：循环内固定 `isdrag=3` | 心跳用 `0`（timeupdate），play 才用 `3` | 事件码语义差异 |
| 暂停/拖动 | 无 `isdrag=2` / `1` 分支 | 2=暂停（末尾暂停不报）、1=拖动（可能双发，`playingTime="起-止"`） | 事件覆盖缺失 |
| 心跳节流 | 1148、1196：随机 30..=90 秒；本地秒数自增 1202-1206 | `reportTimeInterval||60`，仅 playing 节流；play/pause/seek/ended 全部 force；force 也刷新 lastSentAt | 节流模型差异 |
| 403 分支 | 1163-1191：一律 sleep 2-4s、重取 dtoken、最多 2 次 | 先判 body `code=20`+\[restTime:N\] → 本轮停止；其他 403 才计入失败计数 | 分支语义缺失（会把时长上限当普通失败重试） |
| 响应体解析 | 508-523：只取 `isPassed`，丢弃 body | 还需 `videoTimeLimit`、`hasJobLimit`、`restTime` | 字段覆盖缺失 |
| 失败计数 | 无 | 连续 4 次非 200 → 暂停播放；200 即清零 | 状态机缺失 |
| 附件三字段 | 833-836、853-854 从 card 顶层取、property 兜底；941-949 追加 | `attachments[i]` 原样透传 | **基本一致**（兜底不影响取值，属防御性差异） |
| userid / duration | 912-915（cookie `_uid`/UID）；1133（status.duration） | 同 | **无差异** |
| 成功判定 | 514-522：200 且 `isPassed` | 同 | **无差异** |

---

## 7. 仍未覆盖 / 待实测

1. `k` 参数是否被服务端校验（`1` / `fid` / 空 三态都 200，未做差异对照）。
2. `403 + code=20 + [restTime:N]` 仅有静态确证，未真实触发；`restTime` 的单位（秒）来自源码正则，未实测。
3. `hasJobLimit/videoTimeLimit` 置 true 的真实触发条件与后续封禁范围。
4. `reportTimeInterval` 在 mArg 中是否出现、不同课程是否不同（样本为缺省 60）。
5. Audio 分支的 `dtype`/Referer/上报体差异（仅确认 dtype=Audio 与 audio 模块页）。
6. `videoFaceCaptureEnc` 为空时是否必须缺省该参数（仓库按非空才带，前端样本恒有值）。
7. 多端并发/双开：`videojs_id` cookie 被改写会触发旧页面 pause(`isdrag=2`)，对上报节奏的影响未测。
8. 网络层失败（status 0）与 202/302 重载分支未实测。

---

## 8. 证据索引

| 证据 | 位置 |
|---|---|
| 被接受的完整 URL + 200 回执 | `docs/chaoxing-research/live/raw/receipt_probe.json` |
| 重放脚本 | `docs/chaoxing-research/live/cdp_receipt.mjs` |
| enc 模板 / isdrag 映射 / 响应分支源码 | `docs/chaoxing-research/15-video-report-protocol.md` §1-§4 |
| status 字段与 reportUrl、k=1 实测 | `docs/chaoxing-research/14-chapter-map.md` §5；`14-taskpoint-rendering.md` §5-§6 |
| 实抓与成功回执 | `docs/chaoxing-research/17-video-report-live-capture.md` §10 |
| 签名矩阵与盐 | `docs/chaoxing-research/11-crypto-and-signing.md` §3 |
| 本轮仓库行号 | `rust/coursehub/src/platform/chaoxing.rs`（234-249、508-523、902-951、1046-1072、1102-1206） |

**一句话结论**：enc 公式与成功判定在仓库中已与实测一致；真正的契约缺口集中在 **clipTime/courseId 的取值来源、otherInfo 的原样编码、status 的 k、isdrag 事件语义与节流、403 code=20 与 limit 字段的响应分支**。
