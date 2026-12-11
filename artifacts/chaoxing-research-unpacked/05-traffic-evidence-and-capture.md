# 05 · 流量证据与可复采端点

> 只读研究产物。采集时间基准：2026-12-10（UTC 12:08–12:10）。本文件不新增任何写操作、不提交签到、不调用进度上报接口。
>
> **证据分级**（沿用 `docs/chaoxing-site/signin-protocol.md` 的 A/B/C，并对 A 做子类标注）：
> - **A-流量**：本仓库已落盘的浏览器响应记录（JSON），可直接复核。
> - **A-文档**：本仓库在同一轮实测中写下的记录（状态、次数、回执原文），有来源但无原始报文。
> - **A-代码**：本仓库源码里的 URL/参数常量，能证明"代码会这样发"，不能证明"服务端这样答"。
> - **B**：第三方公开项目的实测报告（本仓库只转引，未复核）。
> - **C**：由代码/字段命名反推的结论，未取得直接证据；一律写明推断依据。

---

## 1. 流量文件逐条还原

### 1.1 `analysis-temp/activity-endpoint-traffic.json`（136 条样本 / 5 类）

字段集固定为 `type, method, host, path, keys, status, mime`（**无时间戳、无响应体、无查询值**）。`docs/chaoxing-site/evidence/activity-endpoint-traffic.json` 与之**字节完全相同**（sha256 前 16 位 `c4d784820b9b1df7`，两文件均 31071 字节 / 1498 行），可视为同一份证据的两处副本。

| # | type | 方法 | 主机 | 路径 | 查询键（白名单后） | 状态 | MIME | 样本数 |
|---|---|---|---|---|---|---|---|---|
| 1 | document | GET | mooc1-2.chaoxing.com | `/visit/stucoursemiddle` | courseid, clazzid, cpi | 302 | （空） | 38 |
| 2 | document | GET | mooc1-2.chaoxing.com | `/mooc-ans/mycourse/studentcourse` | courseId, clazzid, cpi | 200 | text/html | 30 |
| 3 | xhr | POST | mooc1-2.chaoxing.com | `/mooc-ans/schoolCourseInfo/getgrouptopic` | （无） | 200 | text/html | 30 |
| 4 | xhr | POST | mooc1-2.chaoxing.com | `/mooc-ans/mycourse/studentsnotice` | （无） | 200 | text/html | 30 |
| 5 | document | GET | mooc1-2.chaoxing.com | `/antispiderShowVerify.ac` | （无） | **202** | text/html | 8 |

来源：`analysis-temp/activity-endpoint-traffic.json`（全文件）；文件说明见 `docs/chaoxing-site/signin-protocol.md`「文件说明」段。

读法与限制：
- 136 条是**同一组 5 个请求的重复循环**（38/30/30/30/8），不是一条自然浏览时序；`/visit/stucoursemiddle` 每次 302，随即被 `/mooc-ans/mycourse/studentcourse` 接住，属于"课程中间页 → 课程主页"的固定跳转对（A-流量）。
- 主机只有 `mooc1-2.chaoxing.com` 一个，说明这一轮落在分片 2 上（A-流量；分片主机名随账号/机构变化，属 C 级解释）。
- `/antispiderShowVerify.ac` 返回 **202 + text/html** 共 8 次，且与上述循环同文件出现，是本仓库唯一"站点风控挑战被真实触发"的流量级证据（A-流量）；`docs/chaoxing-site/signin-protocol.md` 亦记载"课程主页随后被站点切换到 `/antispiderShowVerify.ac`，页面标题为'提示页面'"（A-文档）。
- 两条 POST 的**请求体未记录**，因此 `getgrouptopic`、`studentsnotice` 的字段名未取得（缺口，见 §4）。

### 1.2 `docs/chaoxing-site/public-course-traffic.json`（25 条样本，免登录）

元数据：`utc=2026-12-10T12:09:52.883559+00:00`、`entry=https://mooc1.chaoxing.com/`、`public_links_seen=10`、`pages_visited=3`（A-流量）。字段为 `sample, kind, method, host, path, query_keys, status, mime`；`top_level_keys` 字段在本次**全部为空**（25 条 MIME 只有 `text/html`、`application/javascript`、空串，没有 JSON 响应）。

去重后 8 类（主机均为 `mooc1.chaoxing.com`）：

| # | kind | 方法 | 路径 | 查询键 | 状态 | MIME | 出现样本 |
|---|---|---|---|---|---|---|---|
| 1 | document | GET | `/mooc-ans/course/portal/{…}` | （无） | 302 | （空） | 1 |
| 2 | document | GET | `/course-ans/courseportal/portal/{…}` | （无） | 200 | text/html | 1 |
| 3 | xhr | GET | `/course-ans/courseportal/portalbtnstate` | courseId, clazzId, t, courseEnc | 200 | text/html | 1 |
| 4 | document | GET | `/ananas/modules/innerbook/simple.html` | v | 200 | text/html | 1,2,3 |
| 5 | xhr | GET | `/course-ans/moocstatistics/chapterlist` | courseId, fromVm, t, courseEnc | 200 | text/html | 1 |
| 6 | document | GET | `/mooc-ans/course/portal/{…}` | （无） | 200 | text/html | 2,3 |
| 7 | xhr | GET | `/mooc-ans/course/{…}` | courseId, clazzId, courseEnc, t（样本 2）；courseId, courseEnc, t（样本 3） | 200 | text/html | 2,3 |
| 8 | xhr | GET | `/mooc-ans/{…}/{…}` | 空 / courseId, courseEnc, t | 200 | application/javascript 或 text/html | 2,3 |

要点：
- 样本 1 走 `/course-ans/courseportal/portal/{…}` 门户壳，样本 2、3 留在 `/mooc-ans/` 下，**没有观测到 #3/#5 两个精确路径**（A-流量；与 `docs/chaoxing-site/README.md`「另外两个样本留在 `/mooc-ans/` 下」一致）。
- #7、#8 的路径段已被 `route()` 脱敏为 `{…}`，原路径未取得（A-流量 记录 / 缺口）。
- `portalbtnstate`、`chapterlist` 以 XHR 方式加载却返回 `text/html`，说明前端把 HTML 片段当数据用；不能据 MIME 断言 JSON 结构（A-流量）。

### 1.3 `docs/chaoxing-site/sessions/20261210T120805543614Z.json`（76 次响应 → 29 组）

字段为 `method, host, path, query_keys, status, mime, count`；查询键统一小写（A-流量，`docs/chaoxing-site/README.md` 明示"该次网络采集只覆盖指定主机，将查询键统一为小写"）。出现主机仅 4 个：`i.chaoxing.com`、`mobilelearn.chaoxing.com`、`mooc1.chaoxing.com`、`mooc2-ans.chaoxing.com`。

| 主机 | 方法 | 路径（脱敏后） | 查询键 | 状态 | MIME | count |
|---|---|---|---|---|---|---|
| i.chaoxing.com | GET | `/` | — | 302 | unknown | 1 |
| i.chaoxing.com | GET | `/base` | t | 200 | text/html | 2 |
| i.chaoxing.com | GET | `/base` | t | 302 | unknown | 1 |
| i.chaoxing.com | GET | `/base` | t | 307 | unknown | 1 |
| i.chaoxing.com | GET | `/base/getNoticeCount` | — | 200 | text/html | 2 |
| i.chaoxing.com | GET | `/base/{…}` | fid, id, type, uid | 200 | text/html | 4 |
| mobilelearn.chaoxing.com | GET | `/page/active/{…}` | clazzid, courseid, cpi, fid, t, ut | 200 | text/html | 3 |
| mobilelearn.chaoxing.com | GET | `/page/active/{…}` | clazzid, courseid, fid | 200 | text/html | 1 |
| mobilelearn.chaoxing.com | GET | `/page/{…}/{…}` | activeid, classid, courseid, fid | 200 | text/html | 1 |
| mobilelearn.chaoxing.com | GET | `/v2/{…}/active/getData` | classid, courseid | 200 | application/json | 4 |
| mobilelearn.chaoxing.com | GET | `/v2/{…}/active/student/{…}` | classid, courseid, fid | 200 | application/json | 4 |
| mobilelearn.chaoxing.com | GET | `/v2/{…}/active/{…}` | activeid | 200 | application/json | 2 |
| mobilelearn.chaoxing.com | GET | `/v2/{…}/class/getClassDetail` | classid, courseid, fid | 200 | application/json | 4 |
| mobilelearn.chaoxing.com | GET | `/v2/{…}/class/{…}` | courseid, fid | 200 | application/json | 4 |
| mobilelearn.chaoxing.com | GET | `/v2/{…}/{…}/{…}` | activeid | 200 | application/json | 1 |
| mobilelearn.chaoxing.com | GET | `/{…}/{…}` | — | 200 | aplication/octet-stream | 2 |
| mobilelearn.chaoxing.com | GET | `/{…}/{…}` | — | 200 | text/html | 1 |
| mobilelearn.chaoxing.com | GET | `/{…}/{…}` | — | 200 | unknown | 8 |
| mooc1.chaoxing.com | GET | `/exam-ans/mooc2/exam/exam-list` | clazzid, courseid, cpi, enc, t, ut | 200 | text/html | 2 |
| mooc1.chaoxing.com | GET | `/mooc2/work/list` | classid, courseid, cpi, enc, t, ut | 200 | text/html | 3 |
| mooc1.chaoxing.com | GET | `/visit/{…}` | clazzid, courseid, cpi, v | 302 | unknown | 1 |
| mooc2-ans.chaoxing.com | GET | `/mooc2-ans/coursedata/{…}` | clazzid, courseid, cpi, t, ut | 200 | text/html | 3 |
| mooc2-ans.chaoxing.com | GET | `/mooc2-ans/mycourse/studentcourse` | clazzid, courseid, cpi, t, ut | 200 | text/html | 3 |
| mooc2-ans.chaoxing.com | GET | `/mooc2-ans/mycourse/{…}` | — | 200 | text/html | 6 |
| mooc2-ans.chaoxing.com | GET | `/mooc2-ans/mycourse/{…}` | clazzid, courseid, cpi, enc, t, v | 200 | text/html | 2 |
| mooc2-ans.chaoxing.com | GET | `/mooc2-ans/visit/{…}` | — | 200 | text/html | 2 |
| mooc2-ans.chaoxing.com | GET | `/mooc2-ans/{…}/v2/{…}/activities` | clazzid, courseid | 200 | application/json | 4 |
| mooc2-ans.chaoxing.com | GET | `/visit/interaction` | — | 200 | text/html | 2 |
| mooc2-ans.chaoxing.com | POST | `/mooc2-ans/visit/courselistdata` | — | 200 | text/html | 2 |

**脱敏路径的逆向映射**（C 级，依据 `tools/chaoxing_site_capture.py:78` 的 `WORDS` 与 `:97 route()` 逐段比对）：

- `/v2/{…}/active/student/{…}` ← 极可能是 `/v2/apis/active/student/activelist`：`apis` 与 `activelist` 都不在 `WORDS`（`WORDS` 含 `api`、`active`、`student`，不含复数 `apis` 与 `activelist`）。但**原路径未落盘，不能当作已证实的 activelist 流量**。
- `/page/active/{…}` ← `/page/active/stuActiveList`（`stuActiveList` 不在 `WORDS`），与 `docs/chaoxing-site/course-views.json`「任务」菜单记录一致（A-文档）。
- `/mooc2-ans/{…}/v2/{…}/activities` ← 中间两段均被脱敏，**无法还原**。
- `/v2/{…}/active/getData`、`/v2/{…}/active/{…}`、`/v2/{…}/{…}/{…}`：末段被脱敏，仅能确认主机与"v2 + active"层级，具体资源名未取得。

### 1.4 `analysis-temp/sign-page-inventory.json`（3 条）

| 方法 | 主机 | 路径 | type | 状态 | MIME |
|---|---|---|---|---|---|
| GET | mobilelearn.chaoxing.com | `/page/active/stuActiveList` | document | 200 | text/html |
| GET | mobilelearn.chaoxing.com | `/properties/language.properties` | xhr | 200 | aplication/octet-stream（原文拼写，未改） |
| GET | mobilelearn.chaoxing.com | `/properties/language_zh_CN.properties` | xhr | 200 | aplication/octet-stream |

用途：活动页（任务菜单）确实会额外拉取 `/properties/*.properties` 做文案，属页面资源而非业务 API（A-流量）。

### 1.5 空与无效样本

| 文件 | 内容 | 结论 |
|---|---|---|
| `docs/chaoxing-site/sessions/20261210T124849001084Z.json` | `[]`（2 字节） | 该次采集窗口没有满足白名单/未"开始"的请求（A-流量） |
| `analysis-temp/current-activities.json` | `[]`（2 字节） | 最后一次重载课程列表未恢复出课程链接，活动快照为空（A-流量 + `signin-protocol.md`「文件说明」） |
| `docs/chaoxing-site/evidence/current-activities.json` | `[]`（2 字节） | 同上副本 |

### 1.6 `analysis-temp/original-web.json` 与 `analysis-temp/compare-runs/*.json`：**不是超星流量**

这 16 条是**本仓库自身 CourseHub Web 服务**（`CourseHub Web 1.0.0`）的端点响应快照，字段为 `name, status, content_type, body`，用于 original↔rust 行为比对（A-流量，但主体是本地服务）：

`health`(200 json) · `root`(200 html) · `app-js`(200 js) · `accounts-empty`(200 json) · `unknown-get`(404) · `bad-method`(405) · `bad-host`(403) · `cross-site`(403) · `bad-origin`(403) · `create-account`(200) · `accounts-after-create`(200) · `save-settings`(200) · `invalid-account`(400) · `non-json-post`(403) · `malformed-json`(400) · `clear-logs`(200)。

`compare-runs/original.json` 与 `compare-runs/rust.json` 端点名集合与状态码完全一致，仅两处 body 长度不同：`accounts-empty` 126→13 字节、`accounts-after-create` 126→126 字节（A-流量）。**这与超星采集无关，不应混入站点协议结论**；本报告只把它记为"本地实现回归比对样本"。

---

## 2. 活动/签到请求时序（能还原多少写多少）

### 2.1 流量里实际存在的时序（A-流量）

公开门户（免登录）：`GET /mooc-ans/course/portal/{…}` → 302 → `GET /course-ans/courseportal/portal/{…}` 200 → 页面 XHR `portalbtnstate` 200 / `chapterlist` 200 → iframe `/ananas/modules/innerbook/simple.html?v=` 反复加载（`docs/chaoxing-site/public-course-traffic.json`）。

登录态课程浏览：`/visit/stucoursemiddle`(302) → `/mooc-ans/mycourse/studentcourse`(200) → XHR `getgrouptopic`(POST 200) + `studentsnotice`(POST 200)；循环 30 轮后出现 `/antispiderShowVerify.ac`(202)（`analysis-temp/activity-endpoint-traffic.json`）。

### 2.2 签到链：**流量为空，仅文档 + 代码**

必须明确：**本仓库没有任何一次签到提交的报文**。`signin-protocol.md` 记载"扫描没有提交签到"「所有签到活动的 status 都是 2」，`all-protocols.json` 对 `stuSignajax` 标 `state: "not executed"`。

可还原的时序来自 A-代码（`analysis-temp/presign.py`、`analysis-temp/base.py`）与 B 级转引（`analysis-temp/upstream-protocol.md` §5–§6）：

```
[页面] GET mobilelearn.chaoxing.com/page/active/stuActiveList        ← 活动页，A-流量(200 text/html)
   ↓ XHR
[列表] GET /v2/apis/active/student/activelist?fid&courseId&classId&showNotStartedActive=0&_=<ms>
        → {"result":1,"data":{"activeList":[{id,nameOne,otherId,status,startTime,endTime}]}}   A-文档/B
   ↓（判定 status==1 且 otherId∈0..5）
[详情] GET /v2/apis/active/getPPTActiveInfo?activeId=<id>            → data{otherId,ifphoto,activeSort}  B
   ↓ 提交前预检（三步，代码强制顺序）
[1] GET /newsign/preSign?courseId&classId&activePrimaryId=<activeId>&general=1&sys=1&ls=1&appType=15&tid&uid&ut=s   A-代码
[2] GET /pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid=<activeId>
        → 返回 JS：`$.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDOM&code='+'<32hex>',...})`   B（实测原文见 upstream-protocol.md:155）
[3] GET /pptSign/analysis2?DB_STRATEGY=RANDOM&code=<32hex>            → 纯文本 `success`   B
   ↓ sleep 500ms（presign.py SUBMIT_DELAY）
[提交] GET/POST /pptSign/stuSignajax
        activeId,uid,fid,courseId,classId,clientip="",appType=15,name,useragent[,deviceCode]
        [+ 类型字段] 普通/手势: latitude=-1&longitude=-1
                     位置: address&latitude&longitude&ifTiJiao=1
                     签到码: signCode        二维码: enc[&location={json}]
                     拍照: objectId&latitude=-1&longitude=-1
        → 纯文本回执：success / success2 / fail / fail-need-qrcode / validate /
          「签到失败，请重新扫描」/「您已经签到过了」/「距离签到位置 N 米」      A-代码 + B
```

拍照签到的前置（B，`analysis-temp/photo.py` 实现）：`GET /api/token/uservalid` → `GET /` 抓 `enc`/`_rootdir` → `POST /opt/listres` 找 `0.jpg` 的 `objectId` 或 `POST /upload?_from=mobilelearn&_token=` 上传取得。

**无法从现有证据回答的问题**（不编造）：
- `preSign` 的响应体内容与 `enc` 是否出现（仅 B 级"偶尔带 enc"）。
- `analysis` 的 code 是否与 `activeId`/时间绑定（B 只给出一次样例）。
- 跳过预检链后服务端是否仍计数（B 声称会失败，本仓库未验证）。
- 位置签到 `ifTiJiao` 缺失时的服务端行为（B 声称"只回距离不落库"）。

### 2.3 未登录形态（用于判定采集是否有效）

| 接口 | 未登录表现 | 等级 |
|---|---|---|
| `activelist` | 302 → `passport2.chaoxing.com/mlogin` | A-文档/B |
| `newsign/preSign` | 302 → `/widget/mobileError?errormsg=请登录…`（不是 passport2） | A-文档/B |
| `getPPTActiveInfo` | 200 + `{"result":0,"data":null,"errorMsg":"未登录或其他"}` | A-文档/B |
| `pptSign/stuSignajax` | 200 + 纯文本「请先登录再进行签到」 | A-文档/B |
| `sign/stuSignajax` | 200 + 「用户未登录」/「未登陆或其他」 | A-文档/B |
| `pan-yz /api/token/uservalid` | `{"code":-4,"msg":"你没有权限"}` | A-文档/B |

出处：`analysis-temp/upstream-protocol.md:27-32`、`analysis-temp/base.py`（`is_logged_out_reply` 与注释）`、`analysis-temp/activity.py`（`is_logged_out_payload`）。

---

## 3. 采集工具能力评估与复采命令

### 3.1 `tools/chaoxing_site_capture.py`（唯一浏览器采集器，231 行）

三种模式的真实行为（A-代码，行号可核）：

| 模式 | 入口 | 抓什么 | 输出 | 关键限制 |
|---|---|---|---|---|
| `public` | `public()` `tools/chaoxing_site_capture.py:40`，站点表 `:18 SITES` | 逐个访问 11 个第一方入口（`i.chaoxing.com`、`www.xuexitong.com`、`mooc1.chaoxing.com`、`passport2`、open 平台、ShowDoc、4 个 robot-docs 页），记录 status/最终 host/title/sha256，并把 `robot-docs`/`document`/`www.xuexitong.com` 的 200 响应体存 `public/*.html` | `docs/chaoxing-site/public-index.json` + `public/` | 只存**匿名静态文档**；登录 HTML 明文注释"can contain tokens"故不存（`:63` 附近）；jsbridge 只额外记录 `document.chaoxing.com` 的 fetch/xhr 三元组 |
| `visitor` | `visitor()` `:108` | 从 `mooc1.chaoxing.com` 首页取 `a[href*="/course/portal/"]`（`:117`），前 3 个链接逐页访问 1.6s | `docs/chaoxing-site/public-course-traffic.json` | 仅 `mooc1.chaoxing.com`、仅 document/fetch/xhr、只记 8 字段；路径经 `route()` 脱敏、查询键经 `KEYS` 白名单；JSON 响应只取 `top_level_keys`（`:130`，本次 0 命中）；**只读 GET** |
| `session` | `session()` `:143` | 开有头 Edge（`:229` `channel="msedge"`, 非 headless），先开 `passport2.chaoxing.com/login`；控制页两个按钮切换 `window.phase`（`:146` 注入），"开始"后才记录 | `docs/chaoxing-site/sessions/<UTC>.json` | 登录期间不记录；host 白名单 11 个（`:170`）；路径含 `auth|login|passport|captcha|token|ticket|sso|/log|/track` 一律丢弃（`:175`）；合并键为`(method,host,route(path),keys,status,mime)`（`:181`）→ 只留计数；每 5s 落盘一次 |

脱敏机制（决定"能还原多少"）：
- `WORDS` 白名单（`:78`）+ `KEYS` 白名单（`:91`）+ `route()`（`:97`）：非白名单路径段→`{…}`，非白名单查询键→丢弃，**查询值从不落盘**。
- `KEYS` 不含 `ws`、`pageHeader`、`hideHead`、`openc`、`showAIEnc`、`supportAI`、`learnSilverStartTime/EndTime`，所以这些键即使真实出现也不会进 JSON（C 级结论，依据 `:91-95` 与 `course-views.json` 的键集差）。
- MIME 归一化：非 `type/subtype` 形态一律记 `unknown`（`:178`），所以会话里 `unknown` 不等于无 Content-Type。

### 3.2 Windows 侧辅助（无网络采集能力）

| 脚本 | 作用 | 约束 |
|---|---|---|
| `tools/chaoxing_window.ps1` | UI Automation 定位名为"采集控制"的标签页，执行 `tabs/start/stop/select/open/inspect/reload` | 只认标题含"采集控制"的 Edge 窗口；`Click-One` 命中数≠1 直接抛错 |
| `tools/chaoxing_views.ps1` | 依次 `open` 每个菜单（正则精确匹配），再用 UIA 读 Document 的 `ValuePattern` 取 URL，脱敏后写 `{view, documents:[{host,path,query_keys}]}` | 只读 URL；host 白名单 7 个；路径段仅保留 `^[A-Za-z._-]{1,45}$` 或 `mooc[12](-ans)?` 形态，其余→`{id}`；产出即 `docs/chaoxing-site/course-views.json` 的来源 |

### 3.3 端点探测（无登录，只读）

`analysis-temp/probe.py` 对 11 个签到相关 URL + 10 个二维码候选路径发 GET，判据写在 docstring：`500 + tengine` = 路径不存在；302 到 passport2/mlogin/wlogin/mobileError = 存在需登录；200 + 非空 = 存在有返回（A-代码，`probe.py` 顶部）。注意：探测会向 `stuSignajax` 发 `activeId=1&uid=1` 这类参数（`TARGETS` 中 `stuSignajax`/`sign/stuSignajax` 条目），虽未登录必然失败，但**方法上仍属对写接口发请求**，下一轮应逐条确认或跳过（见 §5）。

### 3.4 可执行复采命令（仓库根目录）

```bash
# 1) 公开入口 + 静态文档快照（无需登录，headless）
uv run --with playwright python tools/chaoxing_site_capture.py public

# 2) 免登录公开课程门户（只走页面链接，不构造参数）
uv run --with playwright python tools/chaoxing_site_capture.py visitor

# 3) 登录态元数据采集（有头 Edge，人工登录后点"开始"）
uv run --with playwright python tools/chaoxing_site_capture.py session

# 4) 复用独立 profile 起的 Edge（9222），先 attach 再人工登录
uv run --with playwright python tools/chaoxing_site_capture.py session attach

# 5) 只列已开 CDP 目标的标题与 URL（不长跑采集）
uv run --with playwright python tools/chaoxing_site_capture.py session remote http://127.0.0.1:9222

# 6) 只读端点存活探测（先看脚本再决定是否跑写端点）
uv run python -m analysis-temp.probe            # 或 python analysis-temp/probe.py --qr

# 7) Windows 侧：列出采集窗口标签 / 开始 / 结束
pwsh -File tools/chaoxing_window.ps1 -Action tabs
pwsh -File tools/chaoxing_window.ps1 -Action start
pwsh -File tools/chaoxing_window.ps1 -Action stop

# 8) 按菜单读文档 URL（只读，产出 course-views 形状）
pwsh -File tools/chaoxing_views.ps1 -Menus 任务,讨论 -OutFile analysis-temp/views.json
```

命令 5 的依据：`main` 先校验 `sys.argv[1] ∈ {session,public,visitor}`（`:210`），之后才判断 `"remote" in sys.argv`，因此必须带一个合法 mode 前缀（C 级，读代码得出，未实跑）。

---

## 4. 当前证据缺口

### 4.1 只有文档/代码、没有流量的端点

| 端点 | 现有最高证据 | 缺什么 |
|---|---|---|
| `/v2/apis/active/student/activelist` | A-文档（20 门课 200 JSON）+ C 级脱敏映射 | 原始响应、真实路径落盘、字段全量（`activeSort/ifphoto` 未出现在列表样例） |
| `/v2/apis/active/getPPTActiveInfo` | B | 本账号调用记录 |
| `/newsign/preSign` | A-代码 + B | 响应体、是否带 `enc` |
| `/pptSign/analysis`、`/pptSign/analysis2` | A-代码 + B（一次 JS 样例） | 真实 code 与会话绑定关系 |
| `/pptSign/stuSignajax`、`/sign/stuSignajax` | A-代码 + B | 任何一次真实回执（成功/失败均无） |
| `/sign/preStuSign` | A-代码 + B | 群活动上下文参数实值 |
| `pan-yz /api/token/uservalid`、`/`、`/opt/listres`、`/upload` | A-代码 + B | 全部无流量 |
| `/ananas/job/document`、`/ananas/job/readv2`、`/ananas/status/{id}`、`/mooc-ans/multimedia/log/a/{cpi}/{dtoken}` | A-代码（`rust/coursehub/src/platform/chaoxing.rs:818,825,908,980` 已核对） | 全部无流量；`enc` 计算过程未验证 |
| `/mooc-ans/knowledge/cards` | A-代码（`chaoxing.rs:357`） | 无流量 |
| `createqr` / `getauthstatus/v2` / `refreshQRCode` | A-代码（`chaoxing.rs:1403,1469,1516`） | 无流量 |
| `groupweb.chaoxing.com/course/topic/topicList`、`stat2-ans.chaoxing.com/study-data/index` | A-文档（`course-views.json`） | **会话 JSON 中零流量**（4 个 host 里没有 groupweb / stat2-ans），与 README「讨论与学习记录的域名当时未纳入网络采集」一致 |
| `detect.chaoxing.com/api/monitor`、`im.chaoxing.com/webim/me` | A-代码/B | 无流量 |
| 8 个"不存在"候选（`checkSignCode`、`getQrCode`、`getEnc` 等） | B 级否定 + `CHECK_SIGN_CODE_WORKS=False`（`analysis-temp/endpoints.py:39-42`） | 未在 2026-12 复测 |

### 4.2 被脱敏/丢弃的字段

- 查询**值**：全部丢弃，只留键名（`chaoxing_site_capture.py:91-95`）。
- 路径段：`{…}`（`:97-105`），且不同请求可能被合并成同一行（README 明示）。
- POST 请求体：不记录 → `courselistdata`、`getgrouptopic`、`studentsnotice` 的字段名未取得。
- 请求头与 Cookie：不记录；`vc3`（HttpOnly）只在文档里被描述，流量中无痕迹。
- 响应体：不记录；JSON 只保留 `top_level_keys` 且要求 MIME 含 `json`（`:126-131`），本次`public` 模式 0 命中。
- 时间维度：`activity-endpoint-traffic.json` 无时间戳，无法做毫秒级时序；`public`/`session` 只有文件级 UTC。
- 主机覆盖：`session` 白名单外的 host（含 `mooc1-api`、`mooc1-1`、`pan-yz`、`notice`、`stat2-ans`、`groupweb`）即使出现也不记录（`:170`），所以"未出现"不能推出"未发生"。

### 4.3 结论性缺口

- 无一条"进行中签到"（`status==1`）的活动样本，因此 `ifphoto/activeSort` 只能靠 B 级映射（`signin-protocol.md` 已如此声明）。
- 无签到成功回执，无法验证 `success/success2` 之外的边界（`validate`、距离提示）。
- `current-activities.json` 为空，活动快照不可复算。

---

## 5. 下一轮最小采集计划（只读优先）

目标：把"有文档无流量"的只读端点补成 A-流量，且**不提交任何写操作**。

| 步骤 | 动作 | 命令/入口 | 判定通过 | 预计产物 |
|---|---|---|---|---|
| P1 | 拓宽采集器 host 白名单与键白名单（**改 `tools/` 副本，不动现有文件**），补 `groupweb`、`stat2-ans`、`pan-yz`、`mooc1-api`，并加入 `ws/pageHeader/hideHead/openc/showAIEnc/supportAI/activeSort/ifphoto` | 复制为 `tools/chaoxing_site_capture_v2.py` | 会话 JSON 出现 `groupweb`/`stat2-ans` 行 | 新 `sessions/<UTC>.json` |
| P2 | 登录后只浏览"任务/讨论/学习记录"三菜单各 30s，点"开始→结束" | `uv run --with playwright python tools/chaoxing_site_capture_v2.py session` + `pwsh tools/chaoxing_window.ps1 -Action start/stop` | 出现 `/v2/apis/active/student/activelist` 的**未脱敏**行（或至少 `/v2/{…}/active/student/{…}` 计数≥课程数） | 同上 |
| P3 | 只读活动详情：对 `status==1` 的活动单独发 `getPPTActiveInfo`，**不发 preSign/stuSignajax** | 手工在 DevTools 复制请求，或用 `httpx` 单发（需 Cookie 含 `vc3`） | 200 + `data.otherId/ifphoto/activeSort` 齐全 | 脱敏后的 JSON 摘要 |
| P4 | 端点存活复测（只读子集）：`activelist`、`getPPTActiveInfo`、`analysis`、`analysis2`、`pan token`、`webim/me`；**跳过** `stuSignajax/sign/stuSignajax` | 改 `probe.py` 的 `TARGETS` 为只读子集后运行 | 状态与 2026-11 一致；`analysis` 仍 200+JS | 探测表 |
| P5 | 风控观测：记录 `/antispiderShowVerify.ac` 出现的触发点（第几次页面跳转、间隔多久） | 复用 P2 会话 JSON 的计数 | 202 出现次数与页面序号可对齐 | 一页观测记录 |

硬约束（写进下一轮执行说明）：
1. 不调用 `pptSign/stuSignajax`、`sign/stuSignajax`、`ananas/job/*`、`multimedia/log`、`pan-yz/upload`。
2. 不保存 Cookie、请求头、查询值、响应正文；只存键名、状态、MIME、计数。
3. 每次采集前确认账号无进行中活动时**不做** P3；有活动也只读详情、不签到。
4. 任何 302 到 `passport2`/`mlogin`/`wlogin` 或 200+`result:0` 一律按"未登录"处理，不重试爆破。
5. 出现 `/antispiderShowVerify.ac` 立即停止该轮，不尝试自动过验证。

---

## 附：本次核对过的文件清单

- `analysis-temp/activity-endpoint-traffic.json`（136 条，5 类）
- `docs/chaoxing-site/evidence/activity-endpoint-traffic.json`（同字节副本）
- `docs/chaoxing-site/sessions/20261210T120805543614Z.json`（29 组）
- `docs/chaoxing-site/sessions/20261210T124849001084Z.json`（`[]`）
- `docs/chaoxing-site/public-course-traffic.json`（25 条 / 8 类）
- `analysis-temp/sign-page-inventory.json`（3 条）
- `analysis-temp/original-web.json`、`analysis-temp/compare-runs/{original,rust}.json`（本地服务，16 端点）
- `analysis-temp/current-activities.json`、`docs/chaoxing-site/evidence/current-activities.json`（`[]`）
- `docs/chaoxing-site/{all-protocols.json,course-views.json,public-index.json,README.md,signin-protocol.md}`
- `tools/chaoxing_site_capture.py`、`tools/chaoxing_views.ps1`、`tools/chaoxing_window.ps1`
- `analysis-temp/{probe.py,qrcode.py,photo.py,endpoints.py,base.py,presign.py,activity.py,upstream-protocol.md}`
- `rust/coursehub/src/platform/chaoxing.rs`（抽查 13 处行号，全部命中）
