# 07 · 课程域接口深度（课程列表 / 七菜单 / 章节任务点 / 记录资料讨论考试作业）

- 研究对象：`D:\Projects\coursehub-web`（只读；未修改 `rust/` 与 `docs/` 下任何既有文件，本文件为新建）
- 研究时间：2026-12-10
- 证据口径（按本次任务指定）：
  - **A** = 本仓库流量记录或本仓库实测记录。细分：**A-流量**（`docs/chaoxing-site/*.json` 落盘的响应记录）、**A-文档**（同一轮实测写下的记录/字段表）、**A-代码**（Rust 源码里的 URL、参数、解析逻辑；只证明"代码会这样发/这样解析"，不证明服务端真这样答）。
  - **B** = 公开项目源码/公开文档。本次外网可达性受限：`raw.githubusercontent.com` 抓取失败、Exa 通道未开通、搜索引擎仅返回超星官网首页（见 §6），**本次未取得任何可复核的 B 级来源**，因此全文不引用 B 级结论。
  - **C** = 推断，均标注依据。
- 凡"未取得"处，表示仓库内无实现、落盘记录中无该字段，且本次未能从公开源补齐；不做补写。

---

## 0. 一句话结论

课程列表是一个 **POST 表单 + HTML 片段**接口（`mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata`），`courseid/clazzid` 从返回 HTML 的 `<input>` 里抠、`cpi` 从课程卡片 `<a href>` 的查询串里抠；七个菜单全部是 **HTML 页面**（不是 JSON API），查询键大小写不统一（作业用 `courseId/classId`，其余多用 `courseid/clazzid`）；章节任务点在 `mooc1.chaoxing.com/mooc-ans/knowledge/cards` 的 HTML 里以 `mArg = {...};` 内嵌 JSON 给出，视频进度上报的 `enc` 是 **MD5(拼接串) 的小写 hex**，公式已完整落在代码里（`chaoxing.rs:233-247`）。可直接复用的只有 `ananas/status`（JSON）与进度 log（JSON 判定），其余都需要 HTML 解析。

---

## 1. 课程列表：POST 表单与 HTML 解析规则

### 1.1 请求形态（A-代码 + A-流量）

| 项 | 值 | 证据 |
|---|---|---|
| 方法 | POST | `chaoxing.rs:560-567`；`ALL-PROTOCOLS.md`「课程与菜单」表记为 POST |
| URL | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` | `chaoxing.rs:27`（常量 `LIST_URL`） |
| Content-Type | `application/x-www-form-urlencoded` | `ALL-PROTOCOLS.md` 同表；`analysis-temp/endpoints.py:27` 标注 "[稳] POST 表单" |
| 固定 body | `courseType=1&courseFolderId=0&query=&superstarClass=0` | `chaoxing.rs:32`（`LIST_BODY`） |
| Referer | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans` | `chaoxing.rs:28`（`LIST_REFERER`），在 `560-567` 与 `verify_login` 的 `143-150` 都带上 |
| 响应 | 200 + `text/html` | `README.md`「个人空间浏览课程列表时…两次均返回 200，text/html」；`all-protocols.json` 第 70-79 条 |
| 响应体 | **未落盘**（采集器只记方法/主机/路径/查询键/状态/MIME） | `README.md`「没有保存…响应正文」 |

补充：`analysis-temp/endpoints.py:28` 还登记了老入口 `https://mooc1-1.chaoxing.com/visit/courselistdata`（标注 [稳]，本仓库 Rust 代码未使用）。

### 1.2 表单字段含义

- `courseType=1`：课程类型过滤，1 为学生课程（C：由"我的课程"场景与固定值推断；未取得字段字典）。
- `courseFolderId=0`：课程文件夹 ID，0 为默认/全部；遍历文件夹时替换为 `decode_folders` 得到的 `fileid`（A-代码：`chaoxing.rs:574-584`）。
- `query=`：搜索关键字，固定空串（A-代码：`32`）。
- `superstarClass=0`：是否超星班（C：字段名直译；未取得文档）。

### 1.3 HTML 解析规则（A-代码，响应体结构未实测）

解析函数 `decode_course_list`（`chaoxing.rs:279-351`）完全基于正则，规则如下（顺序即代码执行顺序）：

1. **切段**：匹配所有 `<div ... class="...">`（`280-281`），若 `class` 按空白拆分后存在等于 `course`（忽略大小写）的 token，则记为一个课程段起点；下一段起点或文末为段尾（`293-305`）。→ 依赖 `<div class="course ...">` 这一结构。
2. **跳过未开放课程**：段内出现 `not-open-tip` 直接丢弃（`306-308`）。
3. **取 `clazzid` / `courseid`**：遍历段内 `<input ...>`（`282`, `311-318`），把 `class` 与 `id` 拼成小写字符串；含 `clazzid` 且首个非空 → `clazz_id = value`；含 `courseid` 且首个非空 → `course_id = value`。二者任一为空则该课程被丢弃（`341`）。
4. **取 `cpi`**：取段内第一个 `<a href="...">`（`283-284`, `320-329`），对 href 跑正则 `cpi=([^&]*)`（`292`）。
5. **取标题**：优先 `<span class="...course-name..." title="...">` 的 `title` 属性；为空则取该 span 的 inner HTML，去标签 + 反转义（`285-291`, `330-340`, `263-277`）。
6. 输出 `CourseInfo { course_id, clazz_id, cpi, title }`（`342-348`）。

**重要边界**：以上是"A-代码 解析假设"。本次落盘的流量只证明该 POST 返回 200/`text/html`（`README.md` 菜单段），**没有保存响应正文**，所以"真实 HTML 是否一定含上述 class/input"未取得直接证据；代码在 `analysis-temp` 的实测里被使用过（`probe-work-rust-compare` 等目录存在），但本次未复核其输出。

### 1.4 `courseid` / `clazzid` / `cpi` / `enc` 的来源矩阵

| 字段 | 来源 | 证据 | 备注 |
|---|---|---|---|
| `courseid` | 课程列表 HTML 中 `<input>` 的 `value`（class/id 含 `courseid`） | `chaoxing.rs:313-317` | 大小写不敏感匹配（统一转小写后 `contains`） |
| `clazzid` | 同上，class/id 含 `clazzid` | `chaoxing.rs:313-317` | 同上 |
| `cpi` | 课程卡片 `<a href>` 查询串里的 `cpi=` | `chaoxing.rs:292`, `320-329` | 缺失时为空串，不阻断（`346`） |
| `title` | `course-name` 的 `title` 属性或 inner text | `chaoxing.rs:330-340` | — |
| `enc`（课程菜单） | **本仓库不生成、不解析** | 反证：`student_course_url` 只拼 4 个键（`353-355`） | `course-views.json` 的浏览器 URL 带 `enc`，值未保存（A-文档） |
| `enc`（登录页） | 登录页 `<input id="enc">` 隐藏域 | `chaoxing.rs:1445`、`extract_input` `1548-1564` | 与课程菜单的 `enc` **不是同一个东西**，不要混用 |
| `fid` | Cookie `fid`，缺省 `1024` | `chaoxing.rs:1002-1009` | 用于 `ananas/status?k=` |

**结论**：课程域并不存在"从登录响应里拿 courseid/clazzid/cpi"的链路；一切来自课程列表 HTML。`enc` 在菜单 URL 里出现（A-文档），但仓库用极简 URL 也能取到 `studentcourse`（A-代码）；服务端是否对缺 `enc` 宽松，本次未验证（C：大概率由页面 JS 生成、非强校验，但无证据，不写入实现建议）。

### 1.5 文件夹遍历与去重

`courses()`（`551-630`）先按默认 body 拉一次，再 GET `INTERACTION_URL`（`29`）解析 `<ul class="file-list">` 下 `<li fileid="...">`（`363-383`），对每个 `fileid` 重新 POST `courseType=1&courseFolderId={folder}&query=&superstarClass=0` 并追加结果（`574-584`）。**代码没有去重**：同一课程若同时出现在"全部"和某文件夹，会被追加两次；后续按 `key` 选课时由 `pick_courses` 处理（Web 层）。

---

## 2. 七个菜单：主机 / 路径 / 查询键 / 大小写

### 2.1 公共前置链（每个菜单都先经过同一串页面）

`docs/chaoxing-site/course-views.json` 显示：七个 view 的 `documents` 前三个完全一致，第四个才是菜单页：

| 顺序 | 主机 | 路径 | 查询键 | 证据 |
|---|---|---|---|---|
| ① | `i.chaoxing.com` | `/base` | `ws`, `t` | `course-views.json`（每个 view 的第 1 个 document） |
| ② | `mooc2-ans.chaoxing.com` | `/visit/interaction` | `s` | 同上第 2 个 |
| ③ | `mooc2-ans.chaoxing.com` | `/mooc2-ans/mycourse/stu` | `courseid`, `clazzid`, `cpi`, `enc`, `t`, `pageHeader`, `v`, `hideHead` | 同上第 3 个 |
| ④ | 各菜单自己的主机 | 见 2.2 | 见 2.2 | 同上第 4 个 |

注意 ③ 是"课程主页 Shell"，`studentcourse` 不是它的替代品：③ 用 `courseid/clazzid` 小写，且带 `pageHeader/v/hideHead` 这些前端壳参数（A-文档）。

### 2.2 菜单明细（严格保留大小写）

| 菜单 | 主机 | 路径 | 查询键（保序、保留大小写） | 形态 | 证据 |
|---|---|---|---|---|---|
| 任务 | `mobilelearn.chaoxing.com` | `/page/active/stuActiveList` | `courseid`, `clazzid`, `cpi`, `ut`, `t`, `userId`, `stuenc`, `fid` | HTML 页面 | `course-views.json` view=任务；`README.md` 菜单表 |
| 讨论 | `groupweb.chaoxing.com` | `/course/topic/topicList` | `courseid`, `clazzid`, `cpi`, `ut`, `t`, `userId`, `stuenc`, `bbsid`, `learnSilverStartTime`, `learnSilverEndTime`, `showAIEnc`, `supportAI`, `enc` | HTML 页面 | 同上 view=讨论 |
| 作业 | `mooc1.chaoxing.com` | `/mooc2/work/list` | `courseId`, `classId`, `cpi`, `ut`, `t`, `stuenc`, `enc` | HTML 页面 | 同上 view=作业；实测 GET 200（README 菜单表） |
| 考试 | `mooc1.chaoxing.com` | `/exam-ans/mooc2/exam/exam-list` | `courseid`, `clazzid`, `cpi`, `ut`, `t`, `userId`, `stuenc`, `enc`, `openc` | HTML 页面 | 同上 view=考试 |
| 资料 | `mooc2-ans.chaoxing.com` | `/mooc2-ans/coursedata/stu-datalist` | `courseid`, `clazzid`, `cpi`, `ut`, `t`, `userId`, `stuenc` | HTML 页面 | 同上 view=资料 |
| 学习记录 | `stat2-ans.chaoxing.com` | `/study-data/index` | `courseid`, `clazzid`, `cpi`, `ut`, `t`, `userId`, `stuenc` | HTML 页面 | 同上 view=学习记录 |
| 章节 | `mooc2-ans.chaoxing.com` | `/mooc2-ans/mycourse/studentcourse` | `courseid`, `clazzid`, `cpi`, `ut`, `t`, `userId`, `stuenc` | HTML 页面 | 同上 view=章节；实测 GET 200 text/html |

### 2.3 大小写差异：不是笔误，是站点真实混用

1. **作业菜单是唯一的驼峰**：`courseId`、`classId`；其余六个用全小写 `courseid`、`clazzid`。这条在 `README.md` 菜单表下方有专门说明："这个作业列表的查询串使用 `courseId`、`classId`，章节列表使用 `courseid`、`clazzid`。两者都有 `cpi`。"
2. **同一个 `studentcourse` 路径，实测出现过两种写法**：`analysis-temp/activity-endpoint-traffic.json:19-27` 记录的是 `GET /mooc-ans/mycourse/studentcourse` 带 `courseId`（大写 I）+ `clazzid`（小写）+ `cpi`，200/`text/html`，30 次；而 `docs/chaoxing-site/course-views.json` 的章节 view 记录的是 `courseid`（全小写）。→ 站点/前端前后不一致（A-流量 + A-文档），**不能据此断言服务端大小写敏感**；复用时建议按来源原样透传，不要"统一小写"。
3. **`/visit/stucoursemiddle` 又是第三种**：`analysis-temp/activity-endpoint-traffic.json:4-12` 用 `courseid/clazzid/cpi`，302，随后被 `studentcourse` 接住（A-流量；`05-traffic-evidence-and-capture.md` §1.1 也记录了这对固定跳转）。
4. **公开门户不走这套**：`course-ans` 系列用 `courseId/clazzId/courseEnc`（`public-course-traffic.json`），是另一套鉴权参数（`courseEnc` 而非 `cpi/enc`）。

### 2.4 菜单页的形态

七个菜单页全部返回 `text/html`（`README.md` 菜单表：章节/作业/考试有 GET 200 `text/html` 记录；其余为"菜单后的文档"）。**没有一个菜单提供可直接消费的 JSON 列表**。`ALL-PROTOCOLS.md` 明确写了"网页表单、HTML 页面、iframe、JavaScript 模块和 JSON 数据接口都列在表内，但会分别标注；页面路径不能冒充稳定 API"。

---

## 3. 章节 / 知识点 / 任务点

### 3.1 章节列表 `studentcourse`

| 项 | 值 | 证据 |
|---|---|---|
| URL | `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse` | `chaoxing.rs:30` |
| 仓库实际拼参 | `?courseid={course_id}&clazzid={clazz_id}&cpi={cpi}&ut=s` | `chaoxing.rs:353-355` |
| 浏览器实测拼参（菜单点击） | `courseid, clazzid, cpi, ut, t, userId, stuenc`（另有 `enc` 见 2.1 的 stu 壳） | `course-views.json` view=章节 |
| 流量实测（另一分片） | `courseId, clazzid, cpi`，200 HTML | `analysis-temp/activity-endpoint-traffic.json:19-27` |
| 关键差异 | 仓库**没有** `t/userId/stuenc`，也没有 `enc` | 直接对比 `353-355` 与 `course-views.json` |

**是否可用**：代码路径在实测中跑通过（`docs/chaoxing-site/README.md` 章节"文档 + GET 200，text/html"）；但极简参数与浏览器参数不一致，说明这些键大概率非强制（C）。报告不把它写成"可省略"的结论。

### 3.2 章节列表 HTML 解析（A-代码）

- 以 `<li ...>...</li>` 切块（`476-485`）。
- 只保留带 `id="curNNN"` 的块（`487-490`）；NNN 即 `knowledgeid`（`695-733`）。
- 每个块里第一个 `<input type="checkbox" value="...">` 的 `value` = 知识点 ID（`398-412`）。
- 标题取 `<a class="...clicktitle...">` 的 inner text（`414-425`）。
- 完成判定有两条互斥路径：
  - `bntHoverTips` + 文本"已完成"（`724-725`）；
  - 无 checkbox 时，块含 `catalog_state` 且含 `icon_yiwanc`（`661-666`、`684-688`）。
- 每个 `li` 计 1 个"章节点"，完成度 = 已完成点 / 总点（`651-692`）。

### 3.3 知识点卡片 `knowledge/cards`

| 项 | 值 | 证据 |
|---|---|---|
| URL | `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards` | `chaoxing.rs:31` |
| 完整查询串 | `?clazzid={clazz}&courseid={course}&knowledgeid={know}&ut=s&cpi={cpi}&v=2025-0424-1038-3&mooc2=1&num={num}` | `chaoxing.rs:357-361` |
| `num` | `"0"`…`"6"` 逐个请求（`735-743`） | 代码按 7 个序号探测任务点分组；**不是分页**，是卡片序号/分组 |
| `v` | 固定 `2025-0424-1038-3` | 前端资源版本号（C：由命名推断） |
| 响应 | HTML（内嵌 `mArg` JSON） | `385-396` 解析逻辑；`ALL-PROTOCOLS.md`「知识点卡片」标 HTML |

**`mArg` 提取**：正则 `mArg\s*=\s*(\{.*?\});`（单行、非贪婪，`385-396`）。注意 `get_jobs` 先 `body.replace(' ', "")` 再解析（`757`）——因为真实页面会在 `mArg = {...}` 中插入空格，导致正则失配。这是一个实测出来的细节（A-代码）。

**`mArg.attachments[]` 字段（代码实际消费的）**：

| 字段 | 位置 | 用途 | 证据 |
|---|---|---|---|
| `type` | 顶层 | `video`/`document`/`live`/`workid`/`read`；决定分派 | `435-438`, `498-503`, `769`, `1223-1245` |
| `isPassed` | 顶层 | 是否已完成；已完成直接跳过 | `440`, `500`, `763` |
| `jobid` | 顶层，回退 `property.jobid` | 任务 ID | `773-776` |
| `objectid` | `property.objectid`，回退 `objectId` | 媒体对象 ID（用于 status/log） | `777-781` |
| `otherInfo` | 顶层 | 原样带入 log；并用于解析 `nodeId_...` 与 `-rt_1/-rt_d` | `786`, `811-816`, `897-905` |
| `jtoken` | `property.jtoken` | job/document 与 readv2 必带 | `787`, `818-829` |
| `playTime` | 顶层 | 已播放毫秒（除以 1000 变秒） | `790-792`, `1062` |
| `rt` | `property.rt` | 播放速率/倍率字段，空则从 otherInfo 推 | `796`, `895-906` |
| `videoFaceCaptureEnc` | `property` | 人脸采集凭证，非空才带 | `793`, `875-877` |
| `attDuration` / `attDurationEnc` | 顶层 | 附加上报时长及其签名，非空才带 | `794-795`, `878-883` |
| `workid` | `property.workid` | 作业扫描用 | `514` |
| `property.title` / `property.name` | `property` | 作业标题 | `507-513` |
| `mid` / `aid` | `property.mid` / `card.aid` | 读入但 `dead_code`（保留原结构） | `60-63`, `788-789` |

### 3.4 文档/其它任务点完成：`ananas/job/document` 与 `ananas/job/readv2`

**document**（`chaoxing.rs:810-822`）：

```
GET https://mooc1.chaoxing.com/ananas/job/document
    ?jobid={job.job_id}
    &knowledgeid={nodeId}
    &courseid={course_id}
    &clazzid={clazz_id}
    &jtoken={job.jtoken}
    &_dc={now_millis}
```

- `knowledgeid` 的取值：从 `otherInfo` 正则 `nodeId_(.*?}-` 捕获（代码 `nodeId_(.*?)-`，`811-816`），捕获不到才退回章节点 ID。
- `_dc` 为毫秒时间戳（`helpers::now_millis`，`821`），模拟 jQuery 缓存击穿。
- 成功判定：仅 `status == 200`（`831-834`），**不看响应体**。

**readv2**（`chaoxing.rs:824-829`）：

```
GET https://mooc1.chaoxing.com/ananas/job/readv2
    ?jobid={job.job_id}
    &knowledgeid={point_id}
    &jtoken={job.jtoken}
    &courseid={course_id}
    &clazzid={clazz_id}
```

- 这里的 `knowledgeid` 直接用章节点 ID，不做 `nodeId` 提取。
- 两个接口都是"会改变完成状态"的写型 GET（`ALL-PROTOCOLS.md`「内容学习链路」标注"未执行"）；本次未调用，响应体结构**未取得**。

### 3.5 媒体元数据 `ananas/status/{objectid}`

```
GET https://mooc1.chaoxing.com/ananas/status/{objectId}?k={fid}&flag=normal
Referer: 视频页或音频页（见下）
```

- 证据：`chaoxing.rs:980-983`（`refresh_meta`）、`1034-1037`（`study_video_type`）。
- `k` = Cookie `fid`，缺省 `1024`（`1002-1009`）。
- Referer 二选一：视频 `https://mooc1.chaoxing.com/ananas/modules/video/index.html?v=2025-0725-1842`、音频 `https://mooc1.chaoxing.com/ananas/modules/audio/index_new.html?v=2025-0725-1842`（`33-36`, `1025-1029`）。
- 响应 JSON：`status == "success"` 时取 `dtoken`（字符串）与 `duration`（数字，秒）（`991-999`）。
- 这是本域**少数真正的 JSON 接口**之一。

### 3.6 播放进度 log：完整参数与 `enc`

**URL 模板**（`chaoxing.rs:907-909`）：

```
GET https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}
```

**查询参数（按代码追加顺序，`860-884` + `946-947`）**：

| 参数 | 值 | 证据 |
|---|---|---|
| `clazzId` | 班级 ID | `861` |
| `playingTime` | 当前播放秒 | `862` |
| `duration` | 总时长秒 | `863` |
| `clipTime` | `0_{duration}` | `864` |
| `objectId` | 媒体对象 ID | `865` |
| `otherInfo` | 卡片原样 `otherInfo` | `866` |
| `courseId` | 课程 ID（注意这里是大写 I） | `867` |
| `jobid` | 任务 ID | `868` |
| `userid` | Cookie `_uid`，空则 `UID` | `848-851`, `869` |
| `isdrag` | 首帧 `4`；播放中 `3` | `867`, `1067`, `1085` |
| `view` | 固定 `pc` | `871` |
| `enc` | 见下方公式 | `852-859`, `872` |
| `dtype` | `Video` 或 `Audio` | `873`, `1025`, `1149/1162` |
| `videoFaceCaptureEnc` | 可选，非空才带 | `875-877` |
| `attDuration` | 可选 | `878-880` |
| `attDurationEnc` | 可选 | `881-883` |
| `rt` | `0.9`/`1`（或 `property.rt` 原值） | `895-906`, `946` |
| `_t` | 毫秒时间戳 | `947` |

**`enc` 公式（A-代码，`233-247`）**：

```rust
let raw = format!(
    "[{clazz_id}][{userid}][{job_id}][{object_id}][{}][d_yHJ!$pdA~5][{}][0_{duration_sec}]",
    playing_sec * 1000,
    duration_sec * 1000
);
format!("{:x}", Md5::digest(raw.as_bytes()))
```

即：

```
enc = lower_hex( MD5(
  "[" + clazzid + "][" + userid + "][" + jobid + "][" + objectid + "]" +
  "[" + playingTime*1000 + "][d_yHJ!$pdA~5][" + duration*1000 + "][0_" + duration + "]"
) )
```

要点（易错）：
- `playingTime` 与 `duration` 在签名字符串里是**毫秒**（×1000），但查询参数 `playingTime/duration` 传的是**秒**；`clipTime` 是 `0_秒`；最后一个方括号内是 `0_秒`。
- 固定盐 `d_yHJ!$pdA~5` 位于第 6 段。
- 输出是小写 hex，无 `0x`、无分隔。

**上报节流与重试（A-代码）**：
- 首次先发 `playingTime = duration`、`isdrag=4` 的一帧（`1066-1071`），试图直接判定完成。
- 循环内每 `30..=90` 秒随机间隔发一次 `isdrag=3`（`1076`, `1083-1085`）；本地秒数按 1s 心跳递增、封顶 `duration`（`1130-1134`）。
- 响应 `isPassed` 为 true 即停止（`459-474`）。
- 403 时：延迟 2-4s，重取 `ananas/status` 刷新 `dtoken/duration`，最多 2 次（`1091-1120`）。
- `rt` 解析：`property.rt` 为空时，从 `otherInfo` 匹配 `-rt_([1d])`，`d → "0.9"`，否则 `"1"`（`895-905`）；`rt` 为空则按 `["0.9","1"]` 依次试，非 403 即停（`921-935`）。
- 所有 log 请求都带 `Referer`（视频/音频页，`952`），403 或响应体命中 `blocked_body`（验证码/validate/访问频繁/操作频繁，`451-457`）时换新 `_t` 重放一次（`953-969`）。

### 3.7 任务点遍历与分派（A-代码）

`brush()`（`1166-1286`）：
1. 取课程下的 `cx_points`（章节点），过滤 `finished`（`1196-1199`）。
2. 对每个未完成点，`get_jobs` 拉 `num=0..6` 的 cards，收集所有 `!isPassed` 的 attachments（`735-800`）。
3. 按 `type` 分派：`video|live` → 视频/音频上报；`document|read` → job/document 或 readv2；其它类型直接视为完成（`1223-1245`）。
4. 每个 job 之间 sleep 200ms（`1249`）。

**实现观察**：`get_jobs` 对 7 个 `num` 的结果**不去重**，同一 `jobid` 可能在多个 num 里重复出现，导致重复上报（A-代码；是否为站点真实返回重复，未取得响应体）。

---

## 4. 学习记录 / 资料 / 讨论 / 考试 / 作业：入口与可分页参数

### 4.1 入口总表

| 域 | 主机 | 路径 | 查询键 | 分页参数 | 证据 |
|---|---|---|---|---|---|
| 学习记录 | `stat2-ans.chaoxing.com` | `/study-data/index` | `courseid, clazzid, cpi, ut, t, userId, stuenc` | **未取得** | `course-views.json` view=学习记录 |
| 资料 | `mooc2-ans.chaoxing.com` | `/mooc2-ans/coursedata/stu-datalist` | `courseid, clazzid, cpi, ut, t, userId, stuenc` | **未取得** | 同上 view=资料 |
| 讨论 | `groupweb.chaoxing.com` | `/course/topic/topicList` | `courseid, clazzid, cpi, ut, t, userId, stuenc, bbsid, learnSilverStartTime, learnSilverEndTime, showAIEnc, supportAI, enc` | **未取得** | 同上 view=讨论 |
| 考试 | `mooc1.chaoxing.com` | `/exam-ans/mooc2/exam/exam-list` | `courseid, clazzid, cpi, ut, t, userId, stuenc, enc, openc` | **未取得** | 同上 view=考试 |
| 作业 | `mooc1.chaoxing.com` | `/mooc2/work/list` | `courseId, classId, cpi, ut, t, stuenc, enc` | **未取得** | 同上 view=作业 |

补充（同一课程主页的其它实测入口，A-流量）：
- `GET /visit/stucoursemiddle?courseid&clazzid&cpi` → 302（`analysis-temp/activity-endpoint-traffic.json:4-12`）。
- `GET /mooc-ans/mycourse/studentcourse?courseId&clazzid&cpi` → 200 HTML（同文件 `:19-27`）。
- `POST /mooc-ans/schoolCourseInfo/getgrouptopic`（无查询键，200 text/html，30 次）→ 讨论/小组话题的可能数据源，**请求体未记录、字段未取得**。
- `POST /mooc-ans/mycourse/studentsnotice`（无查询键，200 text/html，30 次）→ 课程通知，**body 未取得**。
- `GET /antispiderShowVerify.ac` → 202 text/html，8 次（风控挑战，见 §5.3）。

### 4.2 分页参数：没有取得，不能编

- 五个入口的实测 URL **只带身份/课程/班级/用户/签名类字段，没有 `page`/`pageSize`/`start`/`offset`/`limit`**（`course-views.json` 全量；`sessions/20261210T120805543659Z.json` 合并记录同样无页码键）。
- 仓库代码**没有实现**这五个菜单的任何调用（`chaoxing.rs` 只有课程列表、章节、cards、job、status、log、作业扫描；见 §2 与 `02-rust-implementation-map.md`）。
- 因此：**分页键名、默认页大小、是否服务端分页，全部"未取得"**。
- 可区分的两个"像分页但不是"的参数：
  - `num=0..6`（cards）：任务点分组/序号，不是页码（`735-743`）。
  - `pageHeader`（课程主页壳 ③）：前端组件/页头参数，不是页码（`course-views.json`）。
- C 级推断（仅作后续探测候选，不作为结论）：作业/考试/讨论列表在前端多为 XHR 局部刷新，页码大概率由点击"下一页"时动态追加，需在浏览器 Network 里复采才能拿到；现有采集器只记录白名单查询键，可能把分页键过滤掉了（依据：`tools/chaoxing_site_capture.py:89` 的键白名单里没有 page/limit）。

### 4.3 作业：仓库里唯一的"列表级"实现

`scan_homework()`（`1288-1357`）不是调 `/mooc2/work/list`，而是：
1. 遍历课程 → `studentcourse`；
2. 只挑 `<li id="cur...">` 且含 `knowledgeJobCount` 的章节（`1314-1317`）；
3. 拉该章节 `cards?num=0`；
4. 从 `mArg.attachments` 里取 `type == "workid"` 且 `!isPassed` 的项，拼成"章节标题 · 作业标题 [workid 前 8 位]"（`492-523`, `1340-1353`）。

即：**作业发现走 cards 内嵌 JSON，不走作业菜单 HTML**（A-代码）。这条路径能拿到 `workid`，但没有作业详情/提交参数；`/mooc2/work/list` 的 HTML 结构、翻页、筛选参数均未取得。

---

## 5. HTML vs JSON，以及"能否直接复用"

### 5.1 形态判定

| 端点 | 形态 | 判定依据 |
|---|---|---|
| `POST /mooc2-ans/visit/courselistdata` | **HTML 片段** | 实测 200 `text/html`（`README.md`）；代码按正则解析 div/input/a（`279-351`） |
| `GET /mooc2-ans/visit/interaction` | **HTML** | 实测（`README.md`）；代码解析 `ul.file-list`（`363-383`） |
| `GET /mooc2-ans/mycourse/stu`（课程壳） | **HTML** | `course-views.json`；`README.md` |
| `GET /mooc2-ans/mycourse/studentcourse` | **HTML** | 实测 200 `text/html`（`activity-endpoint-traffic.json:19-27`；`README.md` 章节行） |
| `GET /mooc1.chaoxing.com/mooc-ans/knowledge/cards` | **HTML + 内嵌 JSON（`mArg`）** | 代码 `385-396`；`ALL-PROTOCOLS.md` 标 HTML |
| `GET /ananas/job/document` | **未取得**（写型；代码只看 200） | `chaoxing.rs:831-834` |
| `GET /ananas/job/readv2` | **未取得**（写型） | `chaoxing.rs:824-834` |
| `GET /ananas/status/{id}` | **JSON** | 代码解析 `status/dtoken/duration`（`991-999`）；`ALL-PROTOCOLS.md` 标 JSON |
| `GET /mooc-ans/multimedia/log/a/{cpi}/{dtoken}` | **JSON**（成功时） | 代码解析 `isPassed`（`459-474`）；失败可能是 HTML/纯文本（`blocked_body` 按 HTML 文本匹配） |
| 七个菜单页 | **HTML** | `course-views.json`；`README.md` |
| `POST /v2/apis/active/student/activelist`（任务域相邻） | **JSON** | `README.md` 签到章；`all-protocols.json` 标 JSON（本次未调用） |
| `GET https://mooc1-api.chaoxing.com/mycourse/backclazzdata`（候选） | **JSON**（地址表标注 [稳]） | `analysis-temp/endpoints.py:30`；仓库代码未使用，本次未实测 |

### 5.2 复用结论（按"改动成本 / 稳定性"排序）

**可直接复用（低风险）**
1. `ananas/status/{objectId}?k={fid}&flag=normal`：纯 JSON，字段少，已用于刷新 `dtoken/duration`（`974-1000`）。复用前提：持有课程 Cookie（`_uid/UID/fid`）与 `objectId`。
2. 进度 `multimedia/log`：只要按 §3.6 公式算 `enc`、带对 Referer，就是标准 GET；代码里 403 重试/换 `_t` 的逻辑可直接搬。
3. `courselistdata` + `decode_course_list`：**请求侧**可直接复用（body 固定 4 键），但**解析侧**依赖具体 DOM（`div.course`、`input[class/id*=courseid]`、`a[href*=cpi=]`），站点改版即失效；建议保留"解析失败返回空 + 记录原始 HTML"的兜底。

**需要解析、不宜当 API（中风险）**
4. `studentcourse`：三个正则（`li`、`curN`、`checkbox value`）+ 两个完成标记（`bntHoverTips/已完成`、`catalog_state/icon_yiwanc`）。可在同构页面复用，但无法保证所有课程模板一致。
5. `knowledge/cards`：`mArg` 是**非严格 JSON 的 JS 对象字面量**（含空格、可能含单引号/尾逗号），代码用 `\{.*?\}` + 去空格硬解（`385-396`, `757`）。一旦内容里出现 `};` 之外的嵌套分号或转义，解析会失败。复用时应改用括号配平扫描，而不是非贪婪正则。
6. `job/document` / `job/readv2`：参数已完整（§3.4），但**响应结构和幂等性未取得**；且是写型 GET，重放会改变学习状态，不能当只读接口反复探测。

**只能当页面入口（高风险）**
7. 七个菜单：都是 HTML，且查询键大小写不统一（§2.3）。如果目标是"取列表数据"，应优先找页面内部的 XHR（例如 `getgrouptopic`、`studentsnotice`），而不是抓菜单 HTML。
8. `/mooc2/work/list`、`/exam-ans/.../exam-list`：页面能开，但列表数据从哪来、怎么翻页，**未取得**；不能在报告里写成"GET 加 page 参数"。

### 5.3 风控与失败面（A-流量/A-代码）

- `/antispiderShowVerify.ac` 返回 **202 + text/html** 共 8 次（`analysis-temp/activity-endpoint-traffic.json`；`05-traffic-evidence-and-capture.md` §1.1）：课程主页链路会触发站点挑战页，`README.md` 也记录"本账号浏览课程后出现 `/antispiderShowVerify.ac` 风控提示页面"。
- 代码侧只做了**文本级**识别：`blocked_body` 命中"验证码/validate/访问频繁/操作频繁"（`451-457`），命中后仅换 `_t` 重放一次（`953-969`），没有验证码/挑战求解。
- `is_login_page`（`249-251`）判据极宽：正文含 `passport2.chaoxing.com` 或任意 `login` 子串即判失效——课程列表页若含 `login` 字样（如"登录"按钮），会误判为 cookie 失效。
- `verify_login` 与 `courses` 都以 `_uid`/`UID` Cookie 存在作为前置（`140-141`, `553-558`）；缺失直接报"还没登录"，不发请求。

---

## 6. 未取得清单（明确缺口）

1. `courselistdata` 的**响应正文/真实 HTML 结构**：只知 200 `text/html`，不知 `div.course`/`input`/`cpi` 是否如代码假设（A-流量未存 body）。
2. `job/document`、`job/readv2` 的**响应体**与成功语义（代码只判 HTTP 200）。
3. 七个菜单的**分页参数**、默认页大小、是否服务端分页（§4.2）。
4. `/mooc2/work/list`、`exam-list`、`topicList`、`stu-datalist`、`study-data/index` 的 **HTML 内部结构**（列表项 class、数据属性、XHR 端点）。
5. `getgrouptopic`、`studentsnotice` 的**请求体字段**（流量只记 path/status，body 未存）。
6. 课程菜单 `enc` 的**生成算法**（仓库不生成；实测值未保存）。
7. 公开项目（B 级）交叉验证：本次 `raw.githubusercontent.com` 抓取失败、Exa 通道不可用、搜索引擎仅返回超星官网（`i.chaoxing.com`、`v6.chaoxing.com`、`z.chaoxing.com`），**未取得可复核 B 级材料**。
8. `backclazzdata` 是否仍可用（地址表标 [稳]，但仓库未调用、本次未探测）。

---

## 7. 证据索引

| 主题 | 主要证据 |
|---|---|
| 课程列表常量/表单 | `rust/coursehub/src/platform/chaoxing.rs:27-32`；`docs/chaoxing-site/README.md`「登录后」段；`docs/chaoxing-site/all-protocols.json` course 段 |
| HTML 解析 | `chaoxing.rs:279-351`（切段/input/cpi/title）、`263-277`（去标签/反转义） |
| 文件夹遍历 | `chaoxing.rs:363-383`, `574-585` |
| 七菜单字段 | `docs/chaoxing-site/course-views.json`（view=任务/讨论/作业/考试/资料/学习记录/章节）；`docs/chaoxing-site/README.md` 菜单表 |
| 大小写混用 | `analysis-temp/activity-endpoint-traffic.json:4-12`, `:19-27`；`README.md`「字段名也随页面而变」段 |
| 章节列表与完成态 | `chaoxing.rs:476-490`, `632-733` |
| cards/mArg | `chaoxing.rs:357-361`, `385-396`, `735-800` |
| document/readv2 | `chaoxing.rs:803-835` |
| status | `chaoxing.rs:974-1000`, `1030-1065` |
| log + enc | `chaoxing.rs:233-247`, `837-936`, `938-972` |
| 作业扫描 | `chaoxing.rs:492-523`, `1288-1357` |
| 风控 | `analysis-temp/activity-endpoint-traffic.json` antispider 记录；`chaoxing.rs:451-457`；`README.md` 风控段 |
| 地址表 | `analysis-temp/endpoints.py:27-30` |
| 既有交叉报告 | `docs/chaoxing-research/02-rust-implementation-map.md`、`05-traffic-evidence-and-capture.md` |

---

*本报告为只读研究产物：未修改 `rust/`、未修改 `docs/` 下既有文件，仅新建本文件。*
