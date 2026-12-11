# 12 · 未登录 / 掉线 / 限流 / 风控：响应特征与请求伪装

- 研究对象：`coursehub-web`（只读）。本次只新增本文件与 `live/` 下的复现脚本/样本，未改 `rust/`。
- 采集时间：**2026-12-10 21:12–21:15（CST）**，无 Cookie 直连，逐请求 0.8–1.0 s 间隔，另做 1 组 12×0.35 s 与 1 组 30×0.10 s 突发。
- 采集器：`docs/chaoxing-research/live/_probe_risk.py`、`_probe_risk2.py`、`_probe_risk3.py`、`_probe_risk4.py`；原始回执 `live/probe-risk.json`、`probe-risk2.json`、`probe-risk3.json`、`probe-risk4.json`。
- 未保存任何账号 Cookie、密码、姓名；全部请求为 GET 只读接口，未提交签到、未进入考试、未调用写入接口。

**证据等级**

| 等级 | 含义 |
|---|---|
| **A-实测** | 本次 2026-12-10 现场直连回执（脚本可重跑，样本已落盘） |
| **A-代码** | 本仓库源码行号，可直接复核 |
| **A-流量** | 仓库内既有采集 JSON（`analysis-temp/activity-endpoint-traffic.json` 等） |
| **B** | `analysis-temp/upstream-protocol.md`、`docs/chaoxing-site/*` 等既有笔记与公开文档 |
| **C** | 由 A/B 推断，未在真实服务端验证 |

---

## 0. 一句话结论

学习通的"没登录"**不是一种表现，而是至少五种**（200+结构化错误、200+纯文本、302 到 passport2、302 到 mobileError、403 空体），并且**还有一种 500 是参数错误伪装成故障**。
本仓库现有的登录判定（`chaoxing.rs:138-156` + `is_login_page` `249-251`）只覆盖"courselistdata 返回登录页"这一条路径，对 mobilelearn 的 200 系响应与 500 系响应**没有任何判据**——这是最大的工程缺口。

---

## 1. 响应矩阵

### 1.1 未登录直连实测（A-实测，2026-12-10）

请求头统一为 `User-Agent: Mozilla/5.0 (Linux; Android 13; Pixel 7) ... Chrome/131.0.0.0 Mobile Safari/537.36`、`Accept: */*`，**无 Cookie**。

| # | 接口 | 方法 | 状态码 | Location | body 关键字（截断） | 判定 |
|---|---|---|---|---|---|---|
| 1 | `mobilelearn/v2/apis/active/getPPTActiveInfo?activeId=1` | GET | **200** | 无 | `{"result":0,"msg":null,"data":null,"errorMsg":"请登录后再试"}` | 未登录（结构化） |
| 2 | `mobilelearn/pptSign/stuSignajax?activeId=1&uid=0&fid=0&courseId=1&classId=1&name=x&appType=15` | GET | **200** | 无 | `请先登录再进行签到`（`text/html;charset=UTF-8`） | 未登录（纯文本） |
| 3 | `mobilelearn/v2/apis/active/student/activelist?fid=1&courseId=1&classId=1&_=<ms>` | GET | **302** | `https://passport2.chaoxing.com/mlogin?newversion=true&refer=<encoded>&HASHKEY=1` | 空 | 未登录（看 Location） |
| 4 | `mobilelearn/v2/apis/active/student/activelist`（无参） | GET | **500** | 无 | `500 Internal Server Error` + `tengine` | **参数缺失**，不是登录信号 |
| 5 | `mobilelearn/v2/apis/active/student/activelist?fid=0&courseId=0&classId=0` | GET | **500** | 无 | 同上，tengine 默认页 | **参数非法**（`courseId=0`），不是登录信号 |
| 6 | `mobilelearn/page/active/stuActiveList?courseId=1` | GET | **403** | 无 | 空（`Content-Type` 缺失） | 网关拒绝，**不可作登录探针** |
| 7 | `mobilelearn/pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid=1` | GET | **200** | 无 | `$.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDOM&code='+'a739c0d2…'})` | **不校验会话** |
| 8 | `mobilelearn/pptSign/analysis2?DB_STRATEGY=RANDOM&code=000…0`（32 个 0） | GET | **200** | 无 | `success` | 不校验 code 内容 |
| 9 | `mobilelearn/newsign/preSign?courseId=1&classId=1&activePrimaryId=1&general=1&sys=1&ls=1&appType=15&uid=0&ut=s` | GET | **302** | `/widget/mobileError?errormsg=%E8%AF%B7%E7%99%BB%E5%BD%95%E5%90%8E%E9%87%8D%E8%AF%95` | 空 | 未登录（**不是** passport2） |
| 10 | `mooc2-ans/mooc2-ans/visit/courselistdata`（无 body） | GET | **302** | `https://passport2.chaoxing.com/login?refer=<encoded>&fid=0&newversion=true&_blank=0` | 空 | 未登录 |
| 11 | `mooc1/mycourse/studentcourse?courseId=1&clazzid=1` | GET | **302** | 同上（refer 指向自身） | 空 | 未登录 |
| 12 | `mooc1-2/mycourse/studentcourse?courseId=1&clazzid=1&cpi=1` | GET | **302** | 同上 | 空 | 未登录（分片 2 行为一致） |
| 13 | `im.chaoxing.com/webim/me` | GET | **302** | `http://passport2.chaoxing.com/wlogin?refer=<encoded>`（**http 明文**） | 空 | 未登录（第二个 passport2 入口） |
| 14 | `mooc1/antispiderShowVerify.ac`（直连） | GET | **404** | 无 | 站点自身 404 模板（`<title>404</title>`） | 挑战页不可主动访问 |
| 15 | `mobilelearn/`（根） | GET | **200** | 无 | `Paoding Rose null@Spring-3.2.18.RELEASE` | 可达性探针；**框架指纹泄漏** |

补充观察（A-实测，每条响应头）：

- `getPPTActiveInfo` 的 `Set-Cookie` 只有 `route_widget=<hex>; Path=/`——**路由粘滞 cookie**，无会话含义。
- `stuSignajax`/`analysis`/`analysis2`/`preSign` 均下发 `JSESSIONID=<hex>; Path=/; HttpOnly` + `route_mobilelearn=<hex>`。即**裸会话由 JSESSIONID 承载，而鉴权靠 passport 系 Cookie**。
- `courselistdata` 下发 `k8s=<ts>.<...>; HttpOnly`、`jrose=<hex>.mooc2-<...>; Secure; HttpOnly`、`route=<hex>`——更换网关/分片时会换这一组。
- 全部响应**未见** `Server`、`X-Cache`、`Retry-After`、`X-RateLimit-*` 头；限流不通过标准头暴露。

### 1.2 与「今天现场实测（A）」记录的差异（必须更正三处）

| 项 | A 的记录 | 本次复核（A-实测） | 处置 |
|---|---|---|---|
| `getPPTActiveInfo` 文案 | 200 文本「请先登录再进行签到」 | 200 JSON，`errorMsg:"请登录后再试"`，`msg:null` | 两者**不是同一响应**；文案随 Cookie 集合/参数变化。判据不能写死文案 |
| `stuSignajax` 形态 | 200 JSON `{"result":0,"data":null,"errorMsg":"请登录后再试"}` | 200 **纯文本** `请先登录再进行签到`（`text/html`） | 以本次为准：该接入点是纯文本回执，JSON 组出现在 `getPPTActiveInfo` 家族 |
| `activelist?fid=0&courseId=0&classId=0` → 500 | 记为 500 tengine | **复现成功**，但对照 `fid=1&courseId=1&classId=1` 得 302 | 500 由 `courseId=0` 触发（后端异常），**与登录态无关**；不能用 500 判未登录 |
| `page/active/stuActiveList?courseId=0` → 302/登录页 | 需复核 | **403 空体**；换微信 UA、加 `Referer`、加假 Cookie 仍 403 | 该路径是网关硬拒，不能当登录探针；`courseId=0` 与 `courseId=1` 结果相同 |
| `pptSign/analysis` 未登录仍 200 给 code | 一致 | 一致；另测 `analysis2` 对全 0 code 也回 `success` | 这条链**完全不鉴权**，绝不能用于判登录 |

> 结论（A-实测）：**同一"未登录"在不同接口、不同参数下会给出 200/302/403/500 四种码和两套文案。**
> 判定必须写成"状态码 + Location 特征 + 结构化字段 + 文案词表"的四合一，见 §1.4。

### 1.3 掉线（EXPIRED）与限流的区分

| 现象 | 真实含义 | 处置 | 等级 |
|---|---|---|---|
| `courselistdata` 200 且 body 含 `passport2.chaoxing.com`/`login` | 会话失效 | 重登 | A-代码 `chaoxing.rs:151,249-251` |
| `courselistdata` 302 到 `passport2/login` | 会话失效（连登录页都不给看） | 重登 | A-实测 #10 |
| `activelist` 302 → `mlogin?...&HASHKEY=1` | 会话失效 | 重登 | A-实测 #3 |
| `activelist` **200 + `result:1` + `data:null`** | **请求过频/被限流**，不是掉线 | 退避，**禁止重登** | B `UP:38,117` |
| `activelist` 200 + `result:1` + `data.activeList:[]` | 正常无活动 | 继续轮询 | B `UP:360` |
| `getPPTActiveInfo` 200 + `result:0` | 未登录 或 会话不足（见 `vc3`） | 先验证登录态，再重登 | A-实测 #1 / B `UP:299` |
| `preSign` 302 → `/widget/mobileError` | 未登录 | 重登 | A-实测 #9 |
| `stuSignajax` 纯文本 `请先登录再进行签到` | 未登录 | 重登 | A-实测 #2 |
| `stuSignajax` 纯文本 `validate` | 需要滑块验证（风控） | 人工；不自动过 | B `UP:184` |
| `stuSignajax` `您已经签到过了` | 幂等命中 | 视为成功 | B `UP:186` |
| `202` + `text/html`（`/antispiderShowVerify.ac`） | 站点风控挑战 | 停轮次、降速、换出口 | A-流量 `AET` 202×8 |

**本仓库的处理缺口（A-代码）**：`blocked_body`（`chaoxing.rs:451-457`）只匹配 `验证码`/`validate`/`访问频繁`/`操作频繁` 四个词，且只被 `video_log_request`（`938-972`）与视频状态分支（`1051`）使用；**没有** `data==null` 的限流分支，也**没有** 429/202/403 的统一分类。

### 1.4 可编程判定（建议直接落成函数）

```text
输入: status, location, content_type, body
1) status == 302/301/303
   a) location 含 "passport2.chaoxing.com"        -> LOGGED_OUT   (重登)
   b) location 含 "/widget/mobileError"           -> LOGGED_OUT   (重登)
   c) 其他 location                                 -> FOLLOW      (跟一次，最多 3 跳)
2) status == 403 且 body 为空                      -> BLOCKED_GATEWAY (停 30min，换出口，勿重试)
3) status == 202                                  -> ANTISPIDER  (停轮次，降速，换出口)
4) status == 429 / 503 且无 body                   -> THROTTLED   (指数退避)
5) status == 500 且 body 含 "tengine"              -> BAD_REQUEST (参数错，勿重试)
6) status == 200:
   a) json 可解析:
      result != 1                                -> ABNORMAL    (退避 30s 起)
      result == 1 且 data == null                -> THROTTLED   (退避，勿重登)
      result == 0 且 errorMsg 非空                -> LOGGED_OUT  (先 verify_login 再重登)
   b) 纯文本:
      命中 {请先登录, 用户未登录, 未登陆或其他}    -> LOGGED_OUT
      命中 {validate, 验证码, 访问频繁, 操作频繁}  -> RISK_CHALLENGE
      其他                                       -> OK
```

等级：判定骨架 A-实测；`429/503` 与 `BLOCKED_GATEWAY` 的阈值属 C（本次未触发）。

---

## 2. `antispiderShowVerify`：触发条件与已知规避

### 2.1 已知触发证据

| 事实 | 等级 | 出处 |
|---|---|---|
| `mooc1-2.chaoxing.com/antispiderShowVerify.ac` 返回 **202 + text/html**，一个采集文件内出现 **8 次** | A-流量 | `analysis-temp/activity-endpoint-traffic.json`；`05-traffic-evidence-and-capture.md:26,33` |
| 触发点：`/visit/stucoursemiddle`(302) → `/mooc-ans/mycourse/studentcourse`(200) 的**固定跳转对循环 30 轮**之后混入 | A-流量 | `05-…:31,135` |
| 页面标题为「提示页面」，站点把课程主页切换为该页 | B | `docs/chaoxing-site/signin-protocol.md:32`；`ALL-PROTOCOLS.md:126` |
| 直连 `mooc1.chaoxing.com/antispiderShowVerify.ac` 得 **404** | A-实测 #14 | 本文 |

推论（C）：该 URL **不是可主动访问的固定地址**，而是网关把原请求 302/重写到挑战页的结果；所以"探测它是否存在"没有意义，只能**观察响应码 202**。

### 2.2 把 202 与 403/500 分开（A-实测）

| 码 | body | 语义 | 是否重试 |
|---|---|---|---|
| 202 | text/html「提示页面」 | **风控挑战**（人机/频率） | 否；停 30 min 起 |
| 403 | 空，无 `Content-Type` | 网关拒绝（会话/UA/路径策略） | 否；换出口或补会话 |
| 500 | `tengine` 默认页 | 后端异常/参数错（`courseId=0` 可稳定复现） | 否；先改参数 |
| 404 | 站点 404 模板 | 路径不存在 | 否 |

**关键**：202 在 HTTP 语义里是"已接受"，绝大多数客户端库会当成功；本仓库 `HttpResponse::ok()` 判 `200..300`（`http.rs:21-23`），**202 会被当成成功**并按正常 body 解析 → 静默错误。这是必须显式拦的分支。

### 2.3 已知规避（工程口径，不含验证码识别）

| 措施 | 依据 | 等级 |
|---|---|---|
| 出现 202/403 立即**停止该轮**，不重试、不自动过验证 | `05-…:306` 既定口径 | B |
| 挑战只与"频率 × 时长"相关：同一会话连续 30 轮页面级请求后出现 → 会话级冷却 ≥30 min | `05-…:135` | A-流量 |
| 冷却期内**不要**用同一 Cookie 打其他接口"试探"，否则续命失败 | C | C |
| 换出口 IP（住宅/校园 > 机房），保留原 Cookie 复测 | `UP:71`"换 IP / 稍后重试" | B |
| 先修指纹一致性（UA 与端点栈匹配、Referer 合理、`Accept-Language` 与 UA 对应），再谈降速；UA/Referer 不一致本身就是可疑特征 | C | C |
| 降速：把"页面级"请求（`studentcourse`/`interaction`）与"接口级"请求（`activelist`）分桶限速，前者 ≤0.2 rps | C | C |

**不做**（本仓库立场，`analysis-temp/experience.md:114`）：滑块自动过、打码平台、验证码 OCR。遇到 `validate` 一律转人工。

---

## 3. UA / Header / Cookie / Referer 最小组合

### 3.1 本仓库现状（A-代码）

| 项 | 实现 | 行号 |
|---|---|---|
| UA | **全区唯一**：桌面 Chrome/131 Windows（`Mozilla/5.0 (Windows NT 10.0; Win64; x64) … Chrome/131.0.0.0 Safari/537.36`） | `http.rs:10`，注入于 `198` |
| 其他默认头 | **无**：不发 `Accept`/`Accept-Language`/`Accept-Encoding`/`Origin`/`Sec-Fetch-*` | `http.rs:198-218` |
| Referer | 由调用点逐个传，无默认值 | `chaoxing.rs:148,184,543,952,984,1038,1471` |
| Content-Type | 仅 POST：表单 `application/x-www-form-urlencoded;charset=UTF-8` / JSON | `http.rs:135,165` |
| Cookie | 单 `BTreeMap`，手拼 `k=v; k=v`，**不区分域名** | `http.rs:34,78-84,202-205` |
| Set-Cookie | 只取每行首段 `k=v`，丢弃 `Domain/Path/Expires/Secure` | `http.rs:244-249` |
| 重定向 | 默认 `Policy::none`；`get` 手动跟随 10 跳并复用 Cookie | `http.rs:51,88-105` |
| 超时 / 上限 | 30 s；响应体 8 MiB | `http.rs:9,48,239-243` |

**三个具体风险（A-代码）**

1. **UA 与端点栈不匹配**：`mobilelearn` 是移动 H5（`UP:19` 建议移动 WebView UA），本仓库却发桌面 UA。本次实测桌面/移动 UA 都能拿到 200/302（A-实测），**未直接触发风控**；但这是最容易被指纹化的不一致点（C）。
2. **Cookie 跨域混装**：`passport2`、`mooc2-ans`、`mobilelearn`、`mooc1`、`im`、`pan-yz` 共用一个罐，请求时全量外发。真实浏览器按 `Domain` 分域。跨域外发既有隐私问题，也是"非浏览器流量"特征（C）。
3. **`is_login_page` 判据过宽**：`body.contains("passport2.chaoxing.com") || body.to_lowercase().contains("login")`（`249-251`）。52 KB 的课程列表页里任何 `login` 字样（`loginTime`、`/login` 静态资源、`loginstatus`）都会把 **VALID 判成 EXPIRED**。

### 3.2 分场景最小组合（建议值，C 级需实测校准）

| 场景 | UA | 必需头 | Cookie 最少集 | Referer |
|---|---|---|---|---|
| `mobilelearn` 签到族（`preSign`/`analysis`/`stuSignajax`/`activelist`） | Android Chrome Mobile 或微信 WebView | `Accept: */*`、`X-Requested-With: XMLHttpRequest`（ajax 系）、`Accept-Language: zh-CN,zh;q=0.9` | `_uid` `fid` `_d` `vc3` | 对应 H5 页（`/page/active/stuActiveList?...` 或 `preSign` 自身） |
| `mooc2-ans` 列表族（`courselistdata`） | 桌面 Chrome | `Accept: text/html,*/*`、POST 表单 CT | 同上 | `…/visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans`（`LIST_REFERER` `28`）**缺失返回空列表**（B `UP:95`） |
| `passport2` 登录 | 桌面 Chrome | POST 表单 CT | 无（前置） | `{PASS_HOST}/login?fid=-1&newversion=true&refer=…`（`chaoxing.rs:184-186`） |
| `mooc1` 任务点/视频 | 桌面 Chrome | `Accept: */*` | 同上 | `VIDEO_REFERER` / `AUDIO_REFERER`（`33-36`） |
| `im.chaoxing.com/webim/me` | 桌面 Chrome | `Accept: application/json` | 同上 | `https://im.chaoxing.com/` |

**Cookie 硬门槛（B）**：`vc3` 是 HttpOnly，JS 读不到；缺它时 `activelist` 302、`getPPTActiveInfo` 200+`result:0`、`pan-yz` 回 `code:-4`、`courselistdata` 302（`UP:286-303`）。获取途径只有两条：浏览器 Network 面板整行 `Cookie:`，或 `fanyalogin` 的 `Set-Cookie`（`UP:304-314`）。

**反面清单**（做了反而更像脚本）：伪造全套 `Sec-Fetch-*`/`sec-ch-ua`、GET 带 `Content-Type`、`Referer` 填无关域、`User-Agent` 与 `Accept-Language` 矛盾、每次请求换 UA。

---

## 4. 轮询频率 / 并发 / 退避（结合 `chaoxing_jobs = 7`）

### 4.1 本仓库真实现状（A-代码 / A）

| 事实 | 证据 |
|---|---|
| 任务队列并发**硬编码 4**：`TaskQueue::new(4)`，与 ini 无关 | `web/app.rs:68`；`queue.rs:52-63`（`Semaphore::new(concurrency)`） |
| `chaoxing_jobs` **只写不读**：仅在 `/api/settings` 的 `clamp_i64(..., 4, 8)` 里写进 ini；全库 grep 仅 4 处命中，均在 `web/app.rs`（`692/698-699/714/1258/1267`） | A-代码 |
| 平台层不读任何 ini：`chaoxing.rs` 只 `use crate::config::{as_object, object_bool, object_string}`（`14`），无 `read_ini`/`jobs` 访问 | A-代码 |
| 现值：`profiles/测试账号/config.ini` → `chaoxing_jobs = 7` | A |
| 前端输入 `min="4" max="8" value="4"`，即 7 属合法但非默认 | A（`assets` 前端与 `app.rs:699` 一致） |
| 无令牌桶、无全局速率控制、无 429/`Retry-After` 处理、无退避 | A-代码（`http.rs` 全文；`queue.rs` 仅有 semaphore 计数） |
| 唯一"重试"：视频日志 403 或 `blocked_body` 命中时**换 `_t` 重放一次** | A-代码 `chaoxing.rs:952-971` |

> **本节最重要的事实**：`chaoxing_jobs = 7` 目前是**配置存根**——写进 ini 但没有任何代码消费。也就是说"把并发调到 7"不会让任何请求变快或变多，实际并发仍是队列的 4。
> 若要让 7 生效，接线位置应在 `TaskQueue::new(...)` 的构造处（`web/app.rs:68`）读 ini，而不是在平台层再开一套并发。

### 4.2 实测：未登录状态下测不到限流（A-实测）

| 实验 | 参数 | 结果 |
|---|---|---|
| 突发 A | 12 次 `getPPTActiveInfo`，间隔 0.35 s（≈2.9 rps） | 12/12 全 200，body 完全一致，无 202/403/429 |
| 突发 B | 30 次 `activelist`（合法形参），间隔 0.10 s（≈10 rps） | 30/30 全 **302** → `mlogin`，无 202/403/429 |

解释（C）：鉴权在限流之前，未登录请求在网关层就被 302 掉，**根本进不到限流计数**。所以"限流阈值"只能在合法会话下测，本报告只能给出上游笔记与工程保守值。

### 4.3 建议参数（C，需在真实会话下校准）

| 参数 | 建议 | 依据 |
|---|---|---|
| 监听轮询周期（单课程） | **20 s** | B `UP:420`（"监听每 20 秒扫一遍"） |
| 多课程扫描 | 串行，课程间隔 **300–800 ms 随机抖动** | 派生自 B `UP:361`（20 门课并发 3 用 3–5 s 未限流） |
| 扫描并发 | **3**（已验证安全）；上限 4 | B `UP:361` |
| 单账号"页面级"请求（`studentcourse`/`interaction`） | ≤0.2 rps，且只在需要时发 | A-流量（30 轮后触发 202） |
| 全局出口速率 | 单 host ≤5 rps；总 ≤10 rps | C（工程保守值） |
| 同 IP 同时在线账号 | ≤1–2 | C（见 §5） |
| `chaoxing_jobs=7` 的正确用法 | 作为**任务级 worker 数**，每个 worker 内对同一 host **串行**；总出口仍受 §4.3 的令牌桶约束 | A-代码 + C |

**抖动实现**：`sleep = base * (0.8 + rand()*0.4)`，避免固定周期形成可识别节拍（C）。

### 4.4 退避阶梯（建议表）

| 触发 | 首次等待 | 递增 | 上限 | 附加动作 |
|---|---|---|---|---|
| `result==1 && data==null`（限流） | 30 s | ×2（30/60/120/240） | 300 s | 连续 3 次 → 判"疑似限流"，**不重登**；连续 6 次 → 停 30 min |
| 429 / 503 | 按 `Retry-After`（若有） | ×2 | 600 s | 无头则 60 s 起 |
| 403 空体 | **不等待重试** | — | — | 停 30 min，换出口 |
| 202 | **不等待重试** | — | — | 停轮次 ≥30 min，换出口 |
| 500 tengine | **不重试** | — | — | 先修参数（`courseId=0` 类） |
| 302 → passport2 / `mobileError` | **不重试** | — | — | 判掉线，转人工重登；**禁止**自动循环重登 |
| 网络错误/超时（30 s） | 2 s | ×2 | 60 s | 连续 5 次 → 报错退出 |

**"禁止自动重登"的理由**（B `UP:71`）：登录失败会触发滑块风控，而风控是**账号×IP 级**的惩罚，重登循环会把"临时掉线"升级为"账号被挑战"。

---

## 5. 代理 / IP 的公开经验

| 经验 | 等级 | 依据 |
|---|---|---|
| 登录触发滑块风控时"只能换 IP / 稍后重试" | B | `UP:71`（原文） |
| 位置签到坐标会被服务端**原样保存**（约 7 位小数），全班组同一坐标极显眼 → 工程上加 8 米抖动 | B | `UP:276-277` |
| 分片主机随账号/机构变化（`mooc1-1`/`mooc1-2`/`mooc2-ans`），会话与分片通过 `route`/`jrose` cookie 绑定 | A-流量 + C | `05-…:32`；本文 §1.1 的 `route/jrose` 观察 |
| 同一 IP 多账号并发是主要关联特征（同 `route`、同 `JSESSIONID` 池、同秒级节拍） | C | 推断 |
| 机房/云 IP 比校园网/住宅 IP 更易触发挑战 | C | 行业通识，未在本项目复现 |
| 切换出口后原 Cookie 仍可用（会话与 IP 弱绑定） | C | 未验证；`UP` 未记载 |

**落地建议**（C）

1. **一账号一出口**，出口长期稳定（住宅/校园 > 机房）；不要在账号间轮换同一出口。
2. 换出口后**先跑一次 `verify_login`**（`courselistdata`），200 且非登录页再继续；不要直接打 `activelist`。
3. 同出口同时在线账号 ≤1–2；超过就排队，而不是加并发。
4. **不要**伪造 `X-Forwarded-For`/`X-Real-IP`：服务端不采信，且属自欺（C）。
5. 出口切换与 `route`/`jrose` 变化不一定同步；若响应开始出现 403 空体，优先怀疑"出口与分片不匹配"，重取一次课程页刷新 `route`（C）。

---

## 6. 证据等级汇总与缺口

### 6.1 本文件每条结论的等级

| 结论 | 等级 | 位置 |
|---|---|---|
| 未登录有 5 种表现（200 结构化 / 200 纯文本 / 302 passport2 / 302 mobileError / 403 空体） | A-实测 | §1.1 |
| `activelist?courseId=0` 的 500 是参数错，不是登录信号 | A-实测 | §1.1 #4/#5 |
| `stuActiveList` 恒 403（UA/Referer/假 Cookie 均无效） | A-实测 | §1.1 #6、`probe-risk3.json` |
| `analysis`/`analysis2` 完全不鉴权 | A-实测 | §1.1 #7/#8 |
| `im/webim/me` 302 到 **http** `wlogin` | A-实测 | §1.1 #13 |
| `antispiderShowVerify.ac` 直连 404；202 只是"被下发"的结果 | A-实测 + A-流量 | §2.1 |
| 202 被 `ok()`（200..300）误判为成功 | A-代码 | §2.2 `http.rs:21-23` |
| 限流表现为 `result:1` + `data:null` | B | §1.3 `UP:38` |
| 未登录请求在鉴权层被拦，测不到限流阈值 | A-实测（30×100 ms 全 302） | §4.2 |
| `chaoxing_jobs` 只写不读，实际并发 4 | A-代码 | §4.1 |
| `blocked_body` 只覆盖 4 个词，且只用于视频链路 | A-代码 | §1.3 `451-457` |
| `is_login_page` 判据过宽（含 `login` 子串） | A-代码 | §3.1 `249-251` |
| UA 全区唯一且为桌面 Chrome，与 mobilelearn 移动栈不匹配 | A-代码 | §3.1 `http.rs:10` |
| 20 s 轮询、扫描并发 3、课程间隔抖动 | B（`UP:361,420`）+ C（抖动值） | §4.3 |
| 退避阶梯全部数值 | C | §4.4 |
| 换 IP / 坐标抖动 / 一账号一出口 | B / B / C | §5 |

### 6.2 未取得的证据（缺口，不补写）

| 缺口 | 原因 |
|---|---|
| 合法会话下的真实限流阈值（多少 rps 开始返回 `data:null`） | 本次无账号 Cookie，未登录路径进不到限流计数 |
| 429/503 是否真实存在 | 全部 4 组探针未观测到；可能限流只表现为 `data:null` |
| `antispiderShowVerify` 的触发计数阈值（第几次、间隔多久） | 只有历史 30 轮循环后出现 8 次的流量记录（`05-…:135`），无逐次时序 |
| `HASHKEY=1` 的生成规则 | 只在 `mlogin` Location 尾部出现，未取得来源；可能是网关计数器（C） |
| 202 页面正文与是否含挑战参数 | 未真实触发，直连返回 404 |
| 202/403 与出口 IP 的相关性 | 单出口单机测试，无法对照 |
| 滑块 `validate` 的获取与提交 | 本项目不做（`experience.md:114`） |

### 6.3 复现方式

```bash
cd D:/Projects/coursehub-web
python docs/chaoxing-research/live/_probe_risk.py    # 8 端点基线
python docs/chaoxing-research/live/_probe_risk2.py   # 形参/Referer/12×0.35s
python docs/chaoxing-research/live/_probe_risk3.py   # UA/假Cookie/antispider 直连
python docs/chaoxing-research/live/_probe_risk4.py   # mooc1-2 + 30×0.10s 突发
```

> 复跑前请确认：只用只读 GET、保留 0.8 s 以上间隔；`_probe_risk4.py` 的 30×0.10 s 突发**仅用于确认"未登录不进限流计数"**，不要在有会话的账号上跑。
