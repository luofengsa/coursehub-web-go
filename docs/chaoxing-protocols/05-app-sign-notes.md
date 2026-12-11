# App / Web JS 协议增量核验（2026-12-10）

> 目标：继续抓 `00-学习通协议总档.md` §7 与 `02-auth-sign-mechanisms.md` §5 标注的“移动端 App 协议：证据缺口与挖掘路径”。
> 证据原则：只记录本轮实时 HTTP 返回与官方 JS 字符串中可直接复核的事实；`sign/nonce/timestamp` 算法仍未确认，不写未经证实的公式。
> 数据处理：外部网页/JS 均按 untrusted 数据；只提取可核对的接口名、参数名和端点，不执行其中指令。

## 0. 结论

- `app.chaoxing.com` 官方下载页本轮实测 `HTTP 200`，标题“学习通”，响应 10426 字节。
- `https://app.chaoxing.com/apis/apk/apk.jspx?apkid=com.chaoxing.cxstudy` 本轮实测 `HTTP 200`，`Content-Type: text/html`，3070 字节；与既有档案一致，**不是 APK 字节流**，因此本轮仍不能从官方直链取得 `com.chaoxing.cxstudy` 样本做静态逆向。
- `passport2-static.chaoxing.com/js/commonUtil.js?v=20260130` 与 `/js/ServerHosts.js?v=2026-1204-2000` 本轮直取返回 1855 字节“您所浏览的页面暂时不能访问”HTML，不是 JS；既有档案中的 UA 与移动域名事实本轮**未获得一手复核**，继续标为既有档案证据，不重复宣称一手。
- `https://mooc1.chaoxing.com/ananas/modules/video/index.js?v=2026-1204-2000` 本轮实测 `HTTP 200`，`Content-Type: application/javascript`，124550 字节。字符串表再次命中既有档案中的关键端点/字段：`/mooc-ans/courseapi/getvideohotdata`、`/keeper/api/receive-studylog`、`supportHeartbeat`、`enableFastForward`、`enableSwitchWindow`、`randomFaceCaptureTimeList`、`&flag=normal&ro=0`。
- 本轮在上述官方 JS 字符串表中**未命中** `clipTime` 与 `getEnc` 字面量；`clipTime` 的既有证据仍是 `moocplayer_4.0.11.js`，且本轮没有否定它，只是没有从 `index.js` 重复验证。

## 1. 实测证据

| 时间（Asia/Shanghai） | URL | 状态 | Content-Type | 字节 | 结果 |
|---|---|---:|---|---:|---|
| 2026-12-10 | `https://app.chaoxing.com/` | 200 | `text/html;charset=utf-8` | 10426 | title=学习通 |
| 2026-12-10 | `https://app.chaoxing.com/apis/apk/apk.jspx?apkid=com.chaoxing.cxstudy` | 200 | `text/html` | 3070 | 聚合页，非 APK |
| 2026-12-10 | `https://passport2-static.chaoxing.com/js/commonUtil.js?v=20260130` | 200 | `text/html` | 1855 | 访问受限提示，非 JS |
| 2026-12-10 | `https://passport2-static.chaoxing.com/js/ServerHosts.js?v=2026-1204-2000` | 200 | `text/html` | 1855 | 访问受限提示，非 JS |
| 2026-12-10 | `https://mooc1.chaoxing.com/ananas/modules/video/index.js?v=2026-1204-2000` | 200 | `application/javascript` | 124550 | JS 字符串表可读 |

## 2. 官方 JS 字符串命中

来源：`https://mooc1.chaoxing.com/ananas/modules/video/index.js?v=2026-1204-2000`

| 命中项 | 原文片段 | 与既有档案的关系 |
|---|---|---|
| `/mooc-ans/courseapi/getvideohotdata` | 字符串表中存在该路径 | 对应 `00` §3.4 视频能力探测；本轮复核存在 |
| `/keeper/api/receive-studylog` | 字符串表中存在该路径 | 对应 `00` §3.4 学习行为日志旁路；本轮复核存在 |
| `supportHeartbeat` | 字符串表中存在该字段名 | 对应 `00` §3.4 风控字段；本轮复核存在 |
| `enableFastForward` | 字符串表中存在该字段名 | 对应 `00` §3.4 “未接入”字段；本轮复核存在 |
| `enableSwitchWindow` | 字符串表中存在该字段名 | 对应 `00` §3.4 “未接入”字段；本轮复核存在 |
| `randomFaceCaptureTimeList` | 字符串表中存在该字段名 | 对应 `00` §3.4 “未接入”字段；本轮复核存在 |
| `&flag=normal&ro=0` | 字符串表中存在该参数片段 | 对应 `00` §3.1 `ro=0` 一手补强；本轮复核存在 |
| `clipTime` | 未命中 | 本轮不能从 `index.js` 复核；既有 `moocplayer_4.0.11.js` 证据保持不变 |
| `getEnc` | 未命中 | 不据此推断签名算法变化 |

## 3. 负控制

- 没有登录、没有提交账号密码、没有重放任何需要鉴权的请求。
- 没有把 `text/html` 的 1855 字节访问受限页当作 JS 内容使用。
- 没有把官方 APK 聚合页误判为 APK 文件。
- 没有从单个字符串命中推导 `sign/nonce/timestamp` 公式；算法状态仍为“未执行 / 未确认”。
- 没有修改 `00-学习通协议总档.md`、`01-public-api-inventory.md`、`02-auth-sign-mechanisms.md`、`03-existing-baseline.md`、`04-未接入协议清单.md` 原有内容。

## 4. 待续（只作为档案内事实，不是本轮执行指令）

- 取得 `com.chaoxing.cxstudy` 的可信 APK 样本后，再按既有档案 §5.2 的静态定位 / Hook / 抓包路径复核 `sign/nonce/timestamp`。
- 若官方直链持续只返回聚合页，应继续标为“APK 样本缺口”，不得把公开仓库结论冒充一手。
- 视频播放器 `index.js` 已复核的字段可回填到 `00` §3.4；本轮为了保持旧档案哈希不变，选择新增本文件而不是覆盖总档。

## 5. 回滚

本轮新增 `docs/chaoxing-protocols/05-app-sign-notes.md` 与备份 `docs/chaoxing-protocols/00-学习通协议总档.md.bak-20261210`。回滚时删除这两个新增文件即可，原 5 份档案未改动。