# 44 签到协议取证（preSign → analysis → analysis2 → stuSignajax）

- 取证时间：2026-12-10 23:0x–23:1x（本地 headless Chrome 157 + CDP）
- 会话身份：uid=<REDACTED_UID>，fid=2676，pid=567514089
- 范围：**入口只读取活动列表；分析链全为只读 GET，真实发送；`stuSignajax` 在 CDP `Request` 阶段 `failRequest(Aborted)` 拦截，未落到服务端**
- 机读版：`docs/chaoxing-research/live/signin_protocol.json`
- 原始证据：`live/raw/signin/`（`signin_chain_live.json`、`presign_*_<aid>.html`、`signin_abort_evidence.json`、`probe_only.json`、`active_map.json`）、`live/raw/live_chain/chain_*/step{0..4}_*.json`
- 采集脚本：`live/signin_capture.mjs`（活动列表→preSign→点击探测）、`live/signin_abort_probe.mjs`（analysis/analysis2 真实 GET + stuSignajax 拦截）

---

## 0. 结论速览

| 级 | 端点 | 方法 | 关键参数 | 返回值 | 是否写库 |
|---|---|---|---|---|---|
| 1 | `/v2/apis/active/student/activelist` | GET | fid=0, courseId, classId, showNotStartedActive=0, _ | JSON：`activeList[]`（id/nameOne/otherId/status/startTime/endTime…） | 否 |
| 2 | `/newsign/preSign` | GET | courseId, classId, activePrimaryId, uid, appType=15, general/sys/ls/ut | 16–17 KB 签到页 HTML（按类型渲染不同 UI + 隐藏域） | 否 |
| 3 | `/pptSign/analysis` | GET | vs=1, DB_STRATEGY=RANDOM, aid | 130 B JS 片段，内含下一跳 `code=<32hex>` | 否 |
| 4 | `/pptSign/analysis2` | GET | DB_STRATEGY=RANDOM, code | 纯文本 `success`（7 B） | 否 |
| 5 | `/pptSign/stuSignajax` | GET | activeId, uid, fid, courseId, classId, name, clientip=, appType=15, latitude, longitude (+类型差异参数) | `success` / `您已签到过了` / `locationAuthError_*` / `请先登录再进行签到` | **是（本次全程拦截）** |

四级链形态：**列表拿 `activePrimaryId` → preSign 拿页面态与类型 → analysis 拿 `code` → analysis2 置位/校验 → stuSignajax 提交**。analysis/analysis2 实际不改变签到状态（重复提交仍报"已签到"），真正落库点只有 stuSignajax。

---

## 1. 第一级：活动列表（签到入口参数来源）

```http
GET https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist?fid=0&courseId=<COURSE_ID>&classId=<CLAZZ_ID>&showNotStartedActive=0&_=1
Cookie: <登录 cookie 头>
```

| 参数 | 必填 | 说明 |
|---|---|---|
| fid | 是 | 固定 `0`，服务端按会话解析真实机构（fj=2676） |
| courseId / classId | 是 | 课程与班级 |
| showNotStartedActive | 是 | `0` 只要已开始/进行中 |
| _ | 否 | 时间戳占位，任意值可用 |

返回结构（实测）：

```json
{"result":1,"msg":null,"data":{"ext":{"_from_":"<courseId>_<classId>_<uid>_<enc>"},
 "readingDuration":1,"activeList":[{"userStatus":1,"nameTwo":"","otherId":"2","groupId":2,"source":15,
 "isLook":1,"type":2,"releaseNum":0,"attendNum":46,"activeType":2,"nameOne":"签到第八次，12.9",
 "startTime":1796779878000,"endTime":1796783418000,"status":2,"id":6000190619279,"nameFour":"12-09 10:30"}]}}
```

字段用途：

| 字段 | 用途 |
|---|---|
| `id` | **= preSign 的 `activePrimaryId`，= analysis 的 `aid`，= stuSignajax 的 `activeId`** |
| `otherId` | 签到子类型：0 普通/拍照、2 二维码、3 手势、4 位置、5 签到码（映射见 §4） |
| `status` | 1 进行中可签；2 已结束（已结束活动 preSign 仍返回完整页面，可用于协议取证） |
| `startTime/endTime` | 毫秒时间戳，决定 late/超时分支 |
| `nameOne` | 活动标题；教师常写成"签到第 N 次" |
| `activeType/type` | 活动大类（2=签到），与 otherId 不同层 |
| `attendNum/releaseNum` | 已签人数/应签人数，可用于判断是否已签 |
| `extraInfo` | 仅讨论类活动有（topicId/groupId） |

**本轮实测结果**：三门课（267876145/156718205、224451327/154953027、269035476/159438784）在 2026-12-10 23:06 的 `activeList` 均为空数组，当前无进行中活动；因此四级链取证使用历史活动（已结束但 preSign 页面仍完整下发）。

---

## 2. 第二级：preSign（页面态 + 类型判定点）

```http
GET https://mobilelearn.chaoxing.com/newsign/preSign?courseId=<CID>&classId=<CLID>&activePrimaryId=<AID>&general=1&sys=1&ls=1&appType=15&tid=&uid=<UID>&ut=s
```

| 参数 | 必填 | 来源/取值 | 说明 |
|---|---|---|---|
| courseId | 是 | activelist 记录 | |
| classId | 是 | activelist 记录 | |
| activePrimaryId | 是 | `activeList[].id` | 核心入口参数 |
| uid | 是 | 会话 uid | 与 cookie 必须一致 |
| appType | 否 | `15` | 15=移动端网页；影响页面分支与 tiaozhuanSuc 跳转 |
| general / sys / ls | 否 | `1/1/1` | 缺失仍 200，页面分支略变 |
| tid | 否 | 空 | 教师端才有意义 |
| ut | 否 | `s` | 学生视角标记 |

返回：`text/html;charset=UTF-8`，16.2–17.3 KB。可提取：

- 内联变量：`var activeId="<AID>"`、`var uid="<UID>"`、`var appType="15"`、`var pUid="<教师 uid>"`（举报功能用）
- 隐藏域：`<input type="hidden" id="latitude">`、`id="longitude"`（位置签到页带服务端下发默认坐标，如 `28.479182/119.916888`）
- 外部脚本：`sign.js`、`CXJSBridge.js`、`app.utils.js`、百度地图 `api.map.baidu.com`（仅位置类）
- **按 otherId 渲染不同 UI**：普通/手势/二维码/位置/签到码 五套 DOM（见 §4）

取证文件：`raw/signin/presign_{PLAIN,GESTURE,QRCODE,SIGNCODE,LOCATION}_<aid>.html`。

---

## 3. 第三、四级：analysis → analysis2（只读，本次真实发送）

### 3.1 analysis

```http
GET https://mobilelearn.chaoxing.com/pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid=<AID>
```

| 参数 | 必填 | 说明 |
|---|---|---|
| vs | 否 | `1` 版本开关 |
| DB_STRATEGY | 否 | 字面量 `RANDOM`，分库路由，固定传即可 |
| aid | 是 | = activePrimaryId |

响应（130 B，`text/html`）：

```js
$.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDOM&code='+'38d433bc9f1e949ff879215296b30b85',success:function(res){}});
```

→ 下一跳参数 `code` 只能从该 JS 里正则提取。

### 3.2 analysis2

```http
GET https://mobilelearn.chaoxing.com/pptSign/analysis2?DB_STRATEGY=RANDOM&code=<32位hex>
```

响应：纯文本 `success`（7 B）。

重要实测：**`code` 传空串同样返回 `success`**（`signin_abort_evidence.json` 中五条 analysis2 均为 `code=` 空值 + `success`），说明该接口不校验 code 与 aid 的绑定，也不写库。未登录时 analysis/analysis2 仍 200，**不能用于判定登录态**。

### 3.3 各级实测 code（本轮同一时刻抓取）

| aid | 类型 | courseId/classId | analysis 返回的 code |
|---|---|---|---|
| 7000188645866 | GESTURE 手势 | 245917342/158038979 | `38d433bc9f1e949ff879215296b30b85` |
| 7000187673674 | PLAIN 普通 | 266911718/154758994 | `b510b63e2c8c272f808e8e2b40f6884c` |
| 7000188478533 | QRCODE 二维码 | 266911718/154758994 | `dc51b2eb3da55b6abb0dc18c65dbea0a` |
| 2000188462545 | SIGNCODE 签到码 | 266937263/154269784 | `b43e82097f40083d534abeffb9f1b042` |
| 8000187194679 | LOCATION 位置 | 266937263/154269784 | `6b3684437e7700444fba85c1daf35381` |

每次请求 code 不同（服务端随机），不可复用；短码以 `signin_abort_evidence.json` 原始 body 为准。

---

## 4. 第五级：stuSignajax（提交，落库）

```http
GET https://mobilelearn.chaoxing.com/pptSign/stuSignajax?activeId=<AID>&uid=<UID>&fid=2676&courseId=<CID>&classId=<CLID>&clientip=&appType=15&name=<URL编码姓名>&useragent=&latitude=-1&longitude=-1[&类型差异参数]
```

| 参数 | 必填性 | 来源 | 说明 |
|---|---|---|---|
| activeId | 必填 | activePrimaryId | |
| uid | 必填 | 会话 uid | |
| fid | 必填 | `2676`（cookie fid） | 机构 id；传 `0` 部分场景也可 |
| courseId / classId | 必填 | activelist 记录 | |
| name | 必填 | 登录姓名（URL 编码） | 缺失通常仍成功，但服务端记录不完整 |
| clientip | 可缺省 | 空串 | 留空由服务端取真实 IP；填伪造值会与网关 IP 冲突 |
| appType | 可缺省 | `15` | |
| useragent | 可缺省 | 空串 | |
| latitude / longitude | 位置签到必填 | 页面隐藏域或真实坐标；无位置填 `-1` | 位置签到传 `-1` 会被位置校验拒绝（`locationAuthError_LCR007` 实测） |
| ifTiJiao | 位置签到建议必填 | `1` | 缺失可能只回距离不落库（上游代码推断，C 级未验证） |
| address | 位置签到可选 | 中文地址 URL 编码 | |
| enc | **可缺省** | 二维码签到：二维码文本里的 enc 串 | 普通/手势/位置三次实测 URL 均不带 enc，且服务端进入业务分支（非参数错误），说明 enc 对非二维码类型可缺省 |
| signCode | 签到码签到必填 | 教师口令 | 本次未实测（会写库） |
| location | 二维码可选 | `{"result":"1","address":..,"latitude":..,"longitude":..,"altitude":..}` | 有坐标时附加；上了 location 后顶层经纬度通常置 -1 |

### 4.1 已捕获的完整参数模板（abort 前 URL，原文）

```
https://mobilelearn.chaoxing.com/pptSign/stuSignajax?activeId=7000188645866&uid=<REDACTED_UID>&fid=2676
&courseId=245917342&classId=158038979&clientip=&appType=15
&name=%E9%87%91%E7%85%9C%E5%9F%8E&useragent=&latitude=-1&longitude=-1
```

带 enc 变体（探针）：

```
...&latitude=-1&longitude=-1&enc=PROBE_ENC_PLACEHOLDER
```

请求头实测：`Referer: https://mobilelearn.chaoxing.com/newsign/preSign?...&activePrimaryId=<AID>...`、`Accept: */*`、会话 Cookie 全量（含 `vc3`、`_uid`、`fid`、`uf`、`p_auth_token`）。**vc3 缺失会直接判未登录**（`请先登录再进行签到`）。

---

## 5. 四种（五种）签到的差异

数值类型不在 analysis/analysis2 响应体里出现；由 **activelist 的 `otherId`** 与 **preSign 页面渲染分支**共同判定。实测映射（与 `08-signin-deep.md:116-132` 一致）：

| otherId | 语义 | preSign 页面特征 | stuSignajax 差异参数 |
|---|---|---|---|
| 0 | 普通签到（`ifphoto=1` 实为拍照） | 单按钮，无地图/无码 | 无；`latitude=-1&longitude=-1` |
| 2 | 二维码签到 | 二维码区域 + 刷新倒计时 | `enc=<码串>`；可选 `location` JSON；顶层经纬度 -1 |
| 3 | 手势签到 | 九宫格/手势轨迹区 | 与普通一致；手势仅客户端校验 |
| 4 | 位置签到 | 百度地图 + 地址文本 + 半径提示 | 真实 `latitude/longitude` + `address` + `ifTiJiao=1` |
| 5 | 签到码/口令签到 | 数字/口令输入框 | `signCode=<口令>` |
| ≥6 或 otherId 缺失 | 走 `activeSort` 兜底（5 人脸、6/7/8 二维码、9 签到码） | — | 同上对应类型 |

> 任务描述里给的"0 普通/2 手势/3 位置/4 二维码"顺序与实测 `otherId` 映射不同；实测以 `otherId`（2 二维码、3 手势、4 位置、5 签到码）为准，`08-signin-deep.md` 与 `presign_pages.json` 双向一致。

---

## 6. 失败文案与状态码对照

| 端点 | HTTP | 响应体 | 含义 | 证据 |
|---|---|---|---|---|
| getPPTActiveInfo | 200 | `{"result":0,"msg":null,"data":null,"errorMsg":"未登录或其他"}` | 未登录 / 会话失效 | `08-signin-deep.md:44`、`raw/activeinfo.json` |
| getPPTActiveInfo | 200 | `{"result":0,...,"errorMsg":"请登录后再试"}` | 未登录变体 | `08-signin-deep.md:44` |
| stuSignajax | 200 | `请先登录再进行签到`（27 B） | 未登录（缺 vc3 最常见） | `raw/signajax.html` |
| stuSignajax | 200 | `您已签到过了`（18 B） | 重复签到 / 已签 | `raw/live_chain/chain_7000187673674/step4_stuSignajax.json` |
| stuSignajax | 200 | `locationAuthError_LCR007`（24 B） | 位置校验失败（坐标为 -1 或与班级点距离超限） | `raw/live_chain/chain_8000187194679/step4_stuSignajax.json` |
| stuSignajax | 500 | tengine 500 页 | 缺 `activeId` 等必填参数，网关直接 500 | `raw/stusign_edges.json` |
| analysis / analysis2 | 200 | `success` / JS 片段 | 未登录**也** 200，不可作为登录态判据 | `signin_abort_evidence.json` |

其他已知文案：`签到已结束`、`活动不存在`、`您已签到`（教师端）、`距离过远`（位置类，随版本变化）。

---

## 7. 拦截声明（硬约束执行情况）

- 拦截机制：`Fetch.enable` 仅注册 `{urlPattern:'*stuSignajax*', requestStage:'Request'}`，命中后 `Fetch.failRequest({errorReason:'Aborted'})`；`preSign/analysis/analysis2` 不在拦截列表，正常放行。
- 本次共拦截 **2 条** stuSignajax 请求，均在 Request 阶段中止，**URL 在服务端收到请求之前已被完整捕获**（含 cookie/referer 头）。
- **声明：本轮取证 `stuSignajax` 一次都没有真实发送到服务端。**
- 补充说明：仓库内 `raw/live_chain/chain_*/step4_stuSignajax.json` 里带业务响应体（`您已签到过了`、`locationAuthError_LCR007`）的记录，来自更早一次**未加拦截**的运行，属历史证据；本次未重复发送，仅引用其响应文案。

---

## 8. 复现步骤

```bash
cd docs/chaoxing-research/live
# 1) 活动列表 + preSign 页面（只读）
node signin_capture.mjs
# 2) analysis/analysis2 真实 GET + stuSignajax 拦截探针
node signin_abort_probe.mjs
# 产物
ls raw/signin/
```

脚本均在 `page` 目标上执行，cookie 由 `Network.setCookies` 以 `domain='.chaoxing.com'` 注入，页面上下文同源 fetch 发出请求，因此 Referer/UA/cookie 与真实移动端页面一致。

---

## 9. 未取得 / 存疑

| 项 | 状态 |
|---|---|
| `signCode` 口令签到的完整参数 | 未实测（提交即写库，本轮不做） |
| `enc` 的生成算法与 TTL | 未取得；二维码 `enc` 来自二维码文本（`extract_enc` 三种形态），非视频 `cx_enc` 的 MD5 |
| 位置签到距离阈值 | 服务端下发 `locationRange=100米`，实测 `LCR007` 证明 `-1` 被拒，精确阈值未测 |
| 人脸签到（activeSort=5） | 协议面未取证 |
| 五类以外的 activeSort 兜底 | 仅文档推断，未实测 |
