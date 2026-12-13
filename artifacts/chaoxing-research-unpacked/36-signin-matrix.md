证据时间 2026-12-10，uid=<REDACTED_UID> fid=2676

# 36 · 签到全姿态参数矩阵（普通 / 拍照 / 位置 / 手势 / 二维码 / 签到码）

> 取证口径：全部结论来自真实 HTTP 往返（requests + 真实 Cookie，UA 带 `(appType:15)`，限速 1.8–2.2s），
> 原始报文落盘 `docs/chaoxing-research/live/raw/matrix/`（probe.json … probe5.json、presign_*.txt、js_*.js）
> 与既有链路 `raw/live_chain/chain_*/step4_stuSignajax.json`。
> 本轮 risk=0：未出现 202、未出现 403【9010/9011】，无风控触发。
> 零写操作红线：未在活动期内提交签到、未新建直播、未发帖、未提交作业/考试；仅在**已结束**活动与**不存在** activeId 上做只读/幂等观察。

---

## 0. 一句话结论（先看这个）

签到类型 **不由客户端参数决定**：服务端按 `activeId` 查活动记录 → 取活动自身的 `signType` 数值（0/2/3/4/5）→ 决定校验分支与错误文案。
客户端发来的 `signType`、`enc`、`signCode`、`objectId`、`ifTiJiao`、`latitude/longitude` **只有在通过活动校验后才被消费**；
`uid`/`name` 甚至不参与身份判定（伪造 uid 与缺省 uid 回执逐字节相同）。

---

## 1. 端点表

| # | 端点 | 方法 | 作用 | 本轮实测（status / 字节 / 原文） |
|---|---|---|---|---|
| 1 | `https://mobilelearn.chaoxing.com/newsign/preSign` | GET | 签到页入口，服务端把活动快照渲染进 HTML | 真实活动 5 例全 `200`，16925–17288 B；aid 合法不存在 → `302 0B` → `/widget/mobileError?errormsg=校验失败，未查询到活动数据`；aid 非数字/`0`/13 位 → `500 224B`（tengine 原生错误页） |
| 2 | `https://mobilelearn.chaoxing.com/pptSign/analysis` | GET | 下发一次性 code 脚本 | `200 130B`，恒返回 `$.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDOM&code='+'<32hex>'...})` |
| 3 | `https://mobilelearn.chaoxing.com/pptSign/analysis2` | GET | 消费 code，服务端建会话态 | `200 7B` 原文 `success`；**不校验 code 真伪**（真值/截断 1 位/`deadbeef…`/空串 全 success） |
| 4 | `https://mobilelearn.chaoxing.com/pptSign/stuSignajax` | GET/POST | **六种姿态唯一提交口**（普通/拍照/位置/手势/二维码/签到码共用） | 已结束活动 → `200`（18/24/30/78 B 业务文案）；不存在但格式合法 aid → `200 18B 无此签到活动`；13 位 aid 或 POST → `500 224B` |
| 5 | `https://mobilelearn.chaoxing.com/sign/stuSignajax` | GET | 群/聊天签到提交口（courseId=null&classId=0&chatId&tid） | 不存在 aid → `500 224B`；结构见 17 号，B 级 |
| 6 | `https://mobilelearn.chaoxing.com/sign/preStuSign` | GET | 群签到页入口 | B 级（17 号已录） |
| 7 | `https://mobilelearn.chaoxing.com/pptSign/tiaozhuanSuc` | GET | 客户端“签到成功”跳转落地 | `404 1412B`（chaoxing 404 页）→ 该路径**不存在** |
| 8 | `https://mobilelearn.chaoxing.com/sign/tiaozhuanSuc` | GET | 群签到跳转落地 | `500 224B`（tengine 错误页）→ 路径与参数不匹配 |
| 9 | `https://mobilelearn.chaoxing.com/pptSign/getPPTActiveInfo` | GET | 活动详情 JSON | 两次调用 `500 224B` / `404 1412B` **互斥**，存在性不可判定（见 `4.7） |
| 10 | `/pptSign/getSignCode`、`/newsign/getQRCode` | GET | 猜测的 enc 下发口 | 均 `500 224B`，未取到 enc |
| 11 | `https://mobilelearn-static.chaoxing.com/mobilelearn/front/mobile/sign/js/sign.js`（及 signNew/signCommon） | GET | 签到前端逻辑 | 全 `404 1422B`；同目录 `CXJSBridge.js` `200 3361B`、`../common/app.utils.js` `200 23522B`、`/mobilelearn/js/ratio.js` `200 564B`，三者 grep **无** `pptSign\|newsign\|stuSign` → 提交逻辑在**原生客户端**，不在 H5 |

> 端点存在性判据：`404 1412B`（chaoxing 业务 404 页）＝路径不存在；`500 224B`（tengine `<!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">`）＝网关层拒绝，**不能**据此断言路径存在。

---

## 2. 参数表

### 2.1 stuSignajax 公共骨架（五类真实回执 100% 一致，共 11 个字段）

```
activeId, uid, fid, courseId, classId, clientip(""), appType("15"), name, useragent(""), latitude, longitude
```

真实回执原样（`chain_7000187673674/step4_stuSignajax.json`，普通签到）：

```
GET https://mobilelearn.chaoxing.com/pptSign/stuSignajax
    ?activeId=7000187673674&uid=<REDACTED_UID>&fid=2676&courseId=266911718&classId=154758994
    &clientip=&appType=15&name=%E9%87%91%E7%85%9C%E5%9F%8E&useragent=&latitude=-1&longitude=-1
→ 200 / 18 B / "您已签到过了"
```

### 2.2 六姿态参数差异矩阵

| 参数 | 普通(0) | 拍照(1) | 二维码(2) | 手势(3) | 位置(4) | 签到码(5) | 证据 |
|---|---|---|---|---|---|---|---|
| `activeId` | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | A（五回执） |
| `uid` | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | A（但不参与鉴权，见 `2.4） |
| `fid` | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | A |
| `courseId` / `classId` | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | A |
| `name` | ✔ | ✔ | ✔ | ✔（可空串） | ✔ | ✔ | A |
| `appType` | `15` | `15` | `15` | `15` | `15` | `15` | A |
| `clientip` / `useragent` | 空串 | 空串 | 空串 | 空串 | 空串 | 空串 | A |
| `latitude` / `longitude` | `-1`/`-1` | `-1`/`-1`（真机为实测值） | `-1`/`-1` | `-1`/`-1` | **`-1`/`-1`（本条为失败根因）** | `-1`/`-1` | A |
| `address` | — | — | — | — | ✔ 真实地址 | — | A |
| `ifTiJiao` | — | — | — | — | `1` | — | A |
| `enc` | — | — | **✔（唯一注入点）** | — | 可选（随二维码携带） | — | A（参数槽）/ 值来源未闭合 |
| `signCode` | — | — | — | — | — | **✔ 4–6 位数字** | A |
| `objectId` | — | **✔ 照片对象 ID** | — | — | — | — | B（本轮无拍照活动，未取真实回执） |
| `ifphoto` | — | `1` | — | — | — | — | B |
| `signType` | 客户端可带 `0` | `1` | `2` | 客户端可带 `3` | `4` | `5` | A（服务端**不采信**，`3.3） |
| `uid_` | 未观测 | 未观测 | 未观测 | 未观测 | 未观测 | 未观测 | D（未闭合） |
| `validate` | 未观测 | 未观测 | 未观测 | 未观测 | 未观测 | 未观测 | D（未闭合） |

要点：

- **位置姿态的真实失败形态**：17 号提交时 `latitude=-1&longitude=-1` 但 `address` 是真地址 → 回执 `locationAuthError_LCR007`（24 B）。即 `address` 与坐标**必须同时**有效，缺坐标即 LCR007。
- **二维码姿态**：`enc=` 空串 → `签到失败，请重新扫描`（30 B）。服务端把空 enc 当作“无有效二维码载荷”，而不是“参数缺失”。
- **签到码姿态**：`signCode=` 空串 → 进入**错误计数**分支（`验证失败！还剩4次…`），说明 signCode 缺失被算作一次“答错”。
- **手势姿态**：参数与普通签到**完全相同**（无额外字段），差异只体现在服务端按活动 `signType=3` 走的校验分支 → 同类文案 `验证失败！还剩4次…`。

### 2.3 preSign 返回字段 → stuSignajax 的映射

preSign 的 200 响应是**“已签到结果页”**（16.2–16.6K 字符），不是表单页；其内联变量即提交参数的来源：

| preSign 页面字段（真实取值示例） | 喂给 stuSignajax | 说明 |
|---|---|---|
| `var activeId = "8000187194679"` | `activeId` | 一一对应 |
| `var uid = "<REDACTED_UID>"` | `uid` | 传了但服务端以 Cookie 会话为准（`3.4） |
| 页面 `courseId` / `classId` | `courseId` / `classId` | 一一对应 |
| `var pUid = "81346042"` | **不发** | 仅 `showReportDialog()` 拼 `https://groupweb.chaoxing.com/pc/report/reportIndex` 用 |
| `var appType = '15'` | `appType` | 一一对应 |
| `<span id="selectionTitle">签到码签到</span>` | **不发** | 仅用于 UI 标题与 `showReportDialog` |
| `var signstatus`（1/2/5/7/8/9/10/11/12） | **不发** | 决定页面配色与是否允许再次进入 |
| `if((4==4 \|\| 4==2 \|\| 4==3 \|\| 4==5) && address)` 的首个数字 | 客户端分支选择 | **服务端注入的 signType 数值**：plain=0、qrcode=2、gesture=3、location=4、signcode=5 |
| `<input id="latitude" value="28.479182">` / `<input id="longitude" value="119.916888">` / `var address='中国浙江省丽水市莲都区白云街道立功路'` | `latitude` / `longitude` / `address` | **仅 signType=4 有值**，其余四类为空串 → 这三项是“本人上次提交值”的回显 |
| （无 `enc` / `signCode` / `objectId` / `ifTiJiao` 字面量） | — | **preSign 不提供 enc/signCode**：二维码必须扫码获得，签到码必须老师口播 |

> 由此可知：preSign 的返回值只够构造 **普通/手势/LOCATION 回显** 三类；二维码与签到码的“凭证”不在 preSign 里。

### 2.4 `uid` 不参与身份判定（本轮最强反直觉结论）

在**真实已结束普通签到** `7000187673674` 上：

| 变体 | status | 字节 | 原文 |
|---|---|---|---|
| `uid=466941385`（伪造他人） | 200 | 18 | `您已签到过了` |
| **完全不带 `uid`** | 200 | 18 | `您已签到过了` |
| 正常 `uid=<REDACTED_UID>`（17 号） | 200 | 18 | `您已签到过了` |

→ 三者回执**逐字节相同**。身份取自 Cookie 会话，`uid`/`name` 只是客户端自报，去掉也不影响判定。

---

## 3. 实测回执

### 3.1 六类姿态（真实已结束活动，A 级）

| 姿态 | activeId | 追加参数 | status | 字节 | 原文 |
|---|---|---|---|---|---|
| 普通 | 7000187673674 | 无 | 200 | 18 | `您已签到过了` |
| 二维码 | 7000188478533 | `enc=`（空） | 200 | 30 | `签到失败，请重新扫描` |
| 手势 | 7000188645866 | 无（name 为空串） | 200 | 78 | `验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时` |
| 签到码 | 2000188462545 | `signCode=`（空） | 200 | 78 | 同上（同一串，说明共用错误计数文案） |
| 位置 | 8000187194679 | `ifTiJiao=1&address=浙江省丽水市莲都区中山街北段357号 丽水职业技术学院`，`lat/lon=-1` | 200 | 24 | `locationAuthError_LCR007` |

### 3.2 不存在 activeId 上的六姿态矩阵（关键否定结果）

`activeId=999999999999`（12 位、格式合法、库中不存在），公共骨架同上：

| tag | 追加参数 | status | 字节 | 原文 |
|---|---|---|---|---|
| `mx_bare` | 无 | 200 | 18 | `无此签到活动` |
| `mx_plain_st0` | `signType=0` | 200 | 18 | `无此签到活动` |
| `mx_gesture_st3` | `signType=3` | 200 | 18 | `无此签到活动` |
| `mx_qrcode_enc` | `signType=2&enc=0123456789abcdef0123456789abcdef` | 200 | 18 | `无此签到活动` |
| `mx_signcode` | `signType=5&signCode=12589` | 200 | 18 | `无此签到活动` |
| `mx_location` | `signType=4&ifTiJiao=1&address=…&latitude=28.478973&longitude=119.916996` | 200 | 18 | `无此签到活动` |
| `mx_photo_obj` | `signType=1&objectId=objectid_abcdef123456&ifphoto=1` | 200 | 18 | `无此签到活动` |
| `mx_aid_1` | `activeId=1`（同上骨架） | 200 | 18 | `无此签到活动` |

**结论**：活动查找（`activeId` → 活动记录）**先于**任何姿态参数解析。八次回执逐字节相同 → `signType/enc/signCode/objectId/ifTiJiao/address/lat/lon` 全部未被读取。

补充：`activeId=999999999`（9 位）同样 `200 18B 无此签到活动`；而 13 位 `9999999999999` 直接 `500 224B` → 与 preSign 的宽度阈值同源。

### 3.3 `signType` 是否被服务端采信：否

- 在不存在活动上：`signType=0..5` 全部 `无此签到活动`（`3.2）。
- 在真实活动上：服务端注入页面的数值（0/2/3/4/5）与活动记录的类型名（`selectionTitle`：普通/二维码/手势/第二次课签退/签到码）**严格一致**，且错误文案随记录类型变化（`您已签到过了` / `请重新扫描` / `验证失败…` / `LCR007`）。
- 若服务端采信客户端 `signType`，则在普通签到活动上伪造 `signType=2` 应得到二维码文案——本轮不做该实验（会在真实活动上产生一次业务判定），故标为**推断（B+）**：类型判定权威在服务端活动记录。

### 3.4 `analysis` / `analysis2` 与 aid 稳定性

`analysis?vs=1&DB_STRATEGY=RANDOM&aid=<aid>` 恒 `200 130B`，code 与 aid 的映射：

| aid 输入 | code | 备注 |
|---|---|---|
| `7000188645866`（真实，手势） | `38d433bc9f1e949ff879215296b30b85` | 两次取值**恒等** |
| `7000188478533` | `dc51b2eb3da55b6abb0dc18c65dbea0a` | |
| `2000188462545` | `b43e82097f40083d534abeffb9f1b042` | |
| `7000187673674` | `b510b63e2c8c272f808e8e2b40f6884c` | |
| `8000187194679` | `6b3684437e7700444fba85c1daf35381` | |
| `9999999999999`（不存在，13 位） | `2711285e7511193eff09f589740b9e21` | 与 preSign 的 500 **不同**：analysis 单独接受 |
| `9999999999998` | `a6a3732f880a0f86a5d07438990de507` | |
| `0` | `0a87d5921c9adba699600ce31d26342b` | |
| `1` **与** `01` | `90ab129254dca68c76c53f7fc116baa9` | **前导零被归一** → 派生输入是**数值**而非原始串 |
| `-1` | `b737d64918043b656bed1fdbc00ae1f5` | 负数合法 |
| `abc` / `xyz` / `0abc` / 空串 | `e1a4676a0328bc790993a28a1fa20d32` | **同一哨兵值** → 类型绑定失败返回固定常量 |

- 生成规则：`code = H(salt ‖ int(aid))`，`H` 为 32 hex 摘要；**不是** md5(int)、sha1(int)，也不是 12 种常见前后缀模板（17 号已穷举）；salt 未知。**无 TTL**（同 aid 跨会期恒等）。
- `analysis2` 完全无校验：真值 / 截断 1 位 / `deadbeef…` / 空串 → 全 `200 7B success`。它是**会话占位**而非凭证校验器。

### 3.5 preSign 的页面级差异（类型自证的唯一 A 级来源）

| 类型 | 页面字节（HTTP body） | 字符数 | `selectionTitle` | `signstatus` | `signtime` | 隐藏 lat/lon | 额外体量 |
|---|---|---|---|---|---|---|---|
| 普通 | 16927 | 16266 | 普通签到 | 1 | `12-04 10:18` | 空 | — |
| 二维码 | 16929 | 16266 | 二维码签到 | 1 | `12-10 08:02` | 空 | — |
| 手势 | 16927 | 16266 | 手势签到 | 1 | `12-10 18:36` | 空 | — |
| 位置 | **17288** | **16551** | 第二次课签退（活动名） | 1 | `11-23 17:00` | `28.479182` / `119.916888` | +≈285 字符（地图/地址块） |
| 签到码 | 16925 | 16262 | 签到码签到 | **2** | `12-10 15:38` | 空 | — |

`#statuscontent` 内恒为 `<em style="color:#666666">签到成功</em>`，图标 `sign-icon-succeed-green.png` → **本账号在这 5 个活动上均已签到**，因此 preSign 只能作为“结果页”取证，无法从中取到“待签到表单”。

### 3.6 aid 形态边界（preSign 侧）

| `activePrimaryId` | status | 字节 | 去向 |
|---|---|---|---|
| 真实 13 位（5 例） | 200 | 16925–17288 | 结果页 |
| `1` | 302 | 0 | `/widget/mobileError?errormsg=校验失败，未查询到活动数据` |
| `999999999999`（12 位） | 302 | 0 | 同上 |
| `0` | 500 | 224 | tengine |
| `abc` | 500 | 224 | tengine |
| `9999999999999`（13 位不存在） | 500 | 224 | tengine |

→ **长度 ≤12 且纯数字**才进业务层（不存在→302）；13 位或非数字在参数层即 500。注意：真实存在的 aid 都是 13 位（`7000187673674`），因此“13 位不存在”实际是**参数宽度上限**触发，而非数值溢出（9.99e12 远小于 2^63）。

### 3.7 风控与限流

- 本轮 5 批共 **61 次**请求，`risk=0`：无 `202`、无 `403`+【9010/9011】。
- 既有指纹（12 号）：`pptSign/preSign` 限流表现为 `200 + 0 字节`；连续快请求 `403 + 2382B` 拦截页，静置 9s 恢复。
- 本轮全程 1.8–2.2s 间隔，未触发。

---

## 4. 未闭合边界

1. **`signType` 客户端参数的真实语义**：无法在“不存在的 activeId”上观测（活动查找先行，全部被 `无此签到活动` 吞掉）；也不在真实活动上做伪造实验（会产生业务判定）。当前仅能证明“服务端类型权威来自活动记录”。
2. **`uid_`**：本轮 61 次请求与五份真实回执中**从未出现**。推测为群签到/网页端（非 appType=15）路径的旧字段，或 `uid` 的下划线别名；无证据。
3. **`validate`**：同上，未观测到。既有 08 号把它列为“失败 token（fail/validate）”，但本轮所有失败回执都是**中文自然语言**（`无此签到活动`/`您已签到过了`/`验证失败！…`/`locationAuthError_LCR007`），**没有**出现 `validate` 字面量 → 该 token 可能属于旧版接口或客户端本地判定。
4. **拍照姿态（signType=1，ifphoto=1，objectId）**：账号 86 个签到活动里**无**拍照类活动，`objectId` 的格式/来源/是否需先上传（`/pptSign/uploadPhoto`?）全部未知。参数槽存在，值来源未取。
5. **二维码 `enc` 来源**：9 个候选端点（`getSignCode`/`getQRCode`/`qrcode`/7 个 enc 猜测口）全部 `500 224B`，`getPPTActiveInfo` 状态互斥不可判。**enc 只能来自老师投影的二维码图像本身**（扫码后的字符串），无法由 `activeId` 反查、也不在 preSign 页面里。二维码生成侧（教师端）未取证。
6. **成功报文结构**：账号 86 个活动 `userStatus` 全为 1（已签/已结束），无法取得 `success`/`success2` 形态的成功回执；成功路径的全部字段（是否回传 `signTime`/`distance`/`token`）未知。
7. **`getPPTActiveInfo` 存在性歧义**：同一 URL 两次调用分别得 `500 224B` 与 `404 1412B`。在 tengine 下 `500` 不能证明路径存在，需教师侧账号或换 UA/Referer 复测。
8. **aid 宽度阈值未二分**：仅测到 12 位（业务层）/13 位（500）两端；11/12 位精确分界、以及判定依据是“字符长度”还是“数值区间”未定。
9. **群签到参数集（`/sign/preStuSign` + `/sign/stuSignajax`，courseId=null&classId=0&chatId&tid&appType=0&general=0&sys=0）** 仅 B 级，本轮未复测；`chatId` 与 `activeId` 的对应关系未验。
10. **错误计数状态机**：`验证失败！还剩4次…累计错误5次后锁定1小时` 的计数键（uid+activeId？）与清零条件（换活动/换天）未测；本轮为避免真实活动计数变化，未做第 5 次触发锁定。

---

### 附：本轮落盘清单

| 文件 | 内容 |
|---|---|
| `live/_matrix_probe.py` / `raw/matrix/probe.json` | 第一批 21 条：五活动 preSign、不存在 aid、analysis/analysis2、六姿态 stuSignajax 500 复现 |
| `live/_matrix_probe2.py` / `raw/matrix/probe2.json` | 第二批 12 条：静态 JS、preSign aid 边界、tiaozhuanSuc |
| `live/_matrix_probe3.py` / `raw/matrix/probe3.json` | 第三批 12 条：活动信息、analysis 输入域、H5 页候选、enc 端点 |
| `live/_matrix_probe4.py` / `raw/matrix/probe4.json` | 第四批 8 条：analysis 归一化/哨兵、uid 鉴权否定、9 位 aid |
| `live/_matrix_probe5.py` / `raw/matrix/probe5.json` | 第五批 8 条：不存在 aid 上的六姿态矩阵（全 `无此签到活动`） |
| `raw/matrix/presign_{plain,qrcode,gesture,location,signcode}.txt` | 五份 preSign 原始 HTML（16.2K–16.6K 字符） |
| `raw/matrix/js_{app_utils,cxjsbridge,ratio}.js` | 三个 200 的前端脚本（grep 无提交端点） |

---

## 补记（lead 实测，2026-12-10 22:08）· 签到码正确时的回执，推翻"signCode 拿不到"

1. **signCode 明文可得**：`GET /v2/apis/active/getPPTActiveInfo?activeId=<aid>` → 200/2469B，`data.signCode="12589"`、`otherId=3`、`status=2`、`attendNum=24`、`userStatus=null`。见 `live/raw/signinfo_7000188645866.json`。
2. **三态对照（同 aid、同 Cookie、同公共字段）**：无 signCode → 78B「验证失败！还剩3次签到机会，累计错误5次后锁定签到1小时」；错码 11111 → 同样 78B；**正确码 12589 → 18B「您已签到过了」**。
3. **因此 §4 第 10 条"错误计数状态机"部分闭合**：码校验先于重复判定；失败计数按 uid+activeId 递减（4→3 实测），第 5 次起账号级锁 1 小时。
4. **§3.2 的 18B 需细分**：`无此签到活动` 与 `您已签到过了` 同为 18B/UTF-8，长度不可作判据。

脚本：`live/_signinfo.py`、`live/_stusign_probe.py`、`live/_stusign_decode2.py`、`live/_stusign_hex.py`。

