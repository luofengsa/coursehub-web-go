# 02 · Rust 实现代码级协议清单与缺口（coursehub-web）

- 研究对象：`D:\Projects\coursehub-web\rust\coursehub`（只读深读，未修改任何 rust/ 与 docs/ 现有文件）
- 研究时间：2026-12-10
- 证据等级：**A** = 本仓库代码/资源文件的实测事实（可直接按行号复核）；**B** = 公开项目源码/公开文档；**C** = 由代码推断、未在真实服务端验证
- 全篇凡写"未取得"处，表示本仓库内无对应实现或无可验证记录，不做补写

---

## 0. 一句话结论

本仓库的超星（学习通）实现是**"登录 + 课程/任务点读取 + 视频/文档任务点进度上报 + 作业扫描"**这一段协议的子集：
**完全没有签到（checkin/sign）能力**，且在 Web 层用一条硬门禁把"刷课/做题"任务提交直接封死（`rust/coursehub/src/web/app.rs:724-729` 返回 HTTP 501）。

---

## 1. 文件清单与职责（A）

| 文件 | 行数 | 与超星相关的职责 |
|---|---|---|
| `rust/coursehub/src/platform/chaoxing.rs` | 1564 | 超星全部协议实现：登录、课程列表、任务点解析、视频日志上报、作业扫描、二维码登录状态机 |
| `rust/coursehub/src/platform/qrlogin.rs` | 181 | 通用二维码会话存储（进程内 `BTreeMap`，10 分钟过期，最多 32 条） |
| `rust/coursehub/src/platform/helpers.rs` | 106 | `state_file_path`、`encode`（form-urlencoded）、`now_millis` |
| `rust/coursehub/src/platform/mod.rs` | 13 | `LogFn/ProgressFn/StopFn` 三个回调别名 |
| `rust/coursehub/src/http.rs` | 350 | 自研 HttpClient：手写 Cookie 罐、手动重定向、8 MiB 响应上限、固定 UA |
| `rust/coursehub/src/models.rs` | 103 | `CourseRow`/`HomeworkItem`/`TaskView`/`LoginStatus` 等数据结构 |
| `rust/coursehub/src/config.rs` | 159 | ini 读写、JSON 取值 helper（`object_bool/object_string/object_num/as_object/as_array`） |
| `rust/coursehub/src/queue.rs` | 401 | 任务队列：并发 worker、1024 队列上限、500 条终态保留、panic 捕获 |
| `rust/coursehub/src/profiles.rs` | — | 档案目录 `profiles/<slug>/state/`、登录态缓存 `login_status.json`（7 天有效期） |
| `rust/coursehub/src/web/app.rs` | 1277 | `/api/*` 路由与本机 Web 服务，超星 handler 在此接入 |
| `rust/coursehub/assets/app.js` | 405 | 前端 SPA，调用 `/api/*` |

---

## 2. 逐函数 / 逐端点表（A）

### 2.1 常量与基础定义

| 符号 | 行号 | 值 / 说明 |
|---|---|---|
| `PASS_HOST` | chaoxing.rs:25 | `https://passport2.chaoxing.com` |
| `AES_KEY` | chaoxing.rs:26 | `u2oh6Vu^HWe4_AES`（16 字节，同时当 key 与 iv） |
| `LIST_URL` | chaoxing.rs:27 | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` |
| `LIST_REFERER` | chaoxing.rs:28 | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans` |
| `INTERACTION_URL` | chaoxing.rs:29 | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction` |
| `STUDENT_URL` | chaoxing.rs:30 | `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse` |
| `CARDS_URL` | chaoxing.rs:31 | `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards` |
| `LIST_BODY` | chaoxing.rs:32 | `courseType=1&courseFolderId=0&query=&superstarClass=0` |
| `VIDEO_REFERER` | chaoxing.rs:33-34 | `https://mooc1.chaoxing.com/ananas/modules/video/index.html?v=2025-0725-1842` |
| `AUDIO_REFERER` | chaoxing.rs:35-36 | `https://mooc1.chaoxing.com/ananas/modules/audio/index_new.html?v=2025-0725-1842` |
| `Aes128CbcEnc` | chaoxing.rs:23 | `cbc::Encryptor<aes::Aes128>` |

### 2.2 登录与登录态

| Rust 符号（行号） | 方法 / URL | 请求字段构造 | 响应解析 | 错误分支（含未登录/限流判定） |
|---|---|---|---|---|
| `Chaoxing::reload_cookies`（126-136） | 无 HTTP | 读 `<state_dir>/chaoxing_cookies.txt`，按 `;` 拆分 `k=v` 写入内存 Cookie 罐 | — | 读文件失败直接 return（静默） |
| `Chaoxing::verify_login`（138-156） | POST `LIST_URL` | body=`LIST_BODY`；Header `Referer: LIST_REFERER` | 只看 `response.ok() && !is_login_page(body)` | **未登录判定**：内存 Cookie 无 `_uid` 且无 `UID` → 直接返回 `"NONE"`；否则 `"VALID"` / `"EXPIRED"`（非 2xx 一律 EXPIRED） |
| `login_password_root`（159-202） | POST `{PASS_HOST}/fanyalogin`（181） | `fid=-1&uname=<AES>&password=<AES>&refer=https%3A%2F%2Fi.chaoxing.com&t=true&forbidotherlogin=0&validate=&doubleFactorLogin=0&independentId=0`（173-177）；Referer=`https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com` | JSON：`status`（bool，195）、`msg2`（string，196） | slug 非法 → `(false,"无效的档案名")`；账号/密码空白 → `(false,"账号或密码为空")`；网络错误 → `(false, err.to_string())`；`status` 非真 → `(false, msg2)`；cookie 落盘失败仍返回成功并附带提示（198-201）。**无验证码/滑块/二次验证处理**：`doubleFactorLogin=0`、`validate=` 空 |
| `save_cookies_root`（204-207）/ `save_cookies_to_path`（209-221） | 无 HTTP | 把 Cookie 罐拼成 `k=v;k=v` 写文件 | — | IO 错误向上传播为 `AppError` |
| `is_login_page`（249-251） | 无 HTTP | — | `body.contains("passport2.chaoxing.com") \|\| body.to_lowercase().contains("login")` | 判据极宽（见 §7 风险） |
| `start_cx_qr`（1367-1391） | 无 HTTP（拉起后台任务） | 建 `QrStore` 会话 → `tokio::spawn(CxQrSession::run)` | 轮询 80 次 × 100 ms 等首个 qr | slug 非法 → `Err("无效的档案名：{slug:?}")` |
| `CxQrSession::fetch_qr`（1398-1425） | GET `{PASS_HOST}/createqr?uuid=<enc>&fid=-1`（1402-1406） | 无 body | 取 `response.raw`（PNG 字节）→ 落盘 `<state_dir>/qrcode_cx.png` → Base64 注入 `QrSessionView.qr` | `status != 200` 或 `raw` 为空 → `Err("二维码响应异常：status={n}")` |
| `CxQrSession::run`（1427-1545） | ① GET `{PASS_HOST}/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com`（1430-1434）② POST `{PASS_HOST}/getauthstatus/v2`（1466-1473）③ 成功后 GET 返回的 `url`，再 GET `https://i.chaoxing.com/`（1484-1486）④ POST `{PASS_HOST}/refreshQRCode`（1515-1519） | ① 无 body ② `enc=<enc>&uuid=<uuid>&doubleFactorLogin=0&forbidotherlogin=0`，Referer=`{PASS_HOST}/login` ④ body 为空字符串 | ① 正则抽 `uuid`/`enc` 隐藏域（`extract_input`，1548-1564）② JSON：`status`(bool)、`url`、`type`(int)、`mes` ④ JSON：新 `uuid`、`enc` | ① uuid/enc 缺失 → `failed/"无法获取登录令牌"` ② 轮询 50 次 × 3 s（≈150 s），超时 → `expired/"二维码超时"`；type=4 → `scanned/"已扫码，请在手机确认"`；type=6 → `expired/"已取消"`；type=7 → 透传 `mes`；type=2 → 刷新二维码；type 其他 → 忽略。cookie 保存失败 → `failed`。网络错误 → `continue`（不计数，靠 50 次上限兜底） |

### 2.3 课程与章节结构

| Rust 符号（行号） | 方法 / URL | 请求字段 | 响应解析 | 错误分支 |
|---|---|---|---|---|
| `decode_course_list`（279-351） | 无 HTTP（HTML 解析） | — | 以 `<div class="...course...">` 切段；段内含 `not-open-tip` 跳过；`<input>` 的 class/id 含 `clazzid`/`courseid` 取 `value`；`<a href>` 里正则 `cpi=([^&]*)`；标题优先 `course-name` 的 `title` 属性，退回 span 文本 | 缺 clazzid 或 courseid → 丢弃该课程 |
| `student_course_url`（353-355） | — | `{STUDENT_URL}?courseid=&clazzid=&cpi=&ut=s` | — | — |
| `cards_page_url`（357-361） | — | `{CARDS_URL}?clazzid=&courseid=&knowledgeid=&ut=s&cpi=&v=2025-0424-1038-3&mooc2=1&num=` | — | — |
| `decode_folders`（363-383） | 无 HTTP | — | `<ul class="...file-list...">...</ul>` 内 `<li fileid="...">` 抽 folder id | 无匹配 → 空 Vec |
| `extract_marg`（385-396） | 无 HTTP | — | 正则 `mArg\s*=\s*(\{.*?\});`（非贪婪 + `s` 标志）→ `serde_json` 解析 | 解析失败 → 空 Map（**静默**，会把"解析失败"伪装成"无任务点"） |
| `video_ratio`（427-449） | 无 HTTP | — | 遍历 `mArg.attachments`，`type ∈ {video,document,live}` 计 total，`isPassed` 计 passed，返回 passed/total | total=0 → 0.0 |
| `pending_works`（492-523） | 无 HTTP | — | `type == "workid"` 且未 `isPassed`；标题取 `property.title` → `property.name` → "测验"；`workid` 非空则追加 ` [前8位]` | — |
| `Chaoxing::courses`（551-630） | POST `LIST_URL`（562-567）；GET `INTERACTION_URL`（574）；再逐个 POST `LIST_URL`，body `courseType=1&courseFolderId=<folder>&query=&superstarClass=0`（576-581） | 见左 | `decode_course_list`；deep=true 时逐课 `decode_video_progress` | **未登录**：无 `_uid`/`UID` → `Err("学习通还没登录（缺少 _uid）")`（553-559）；响应非 ok 或 `is_login_page` → `Err("学习通 cookie 已失效（返回登录页）")`（568-572）；folder 请求失败静默跳过（579-584） |
| `Chaoxing::find_info`（526-549） | POST `LIST_URL` | 同 `courses` 首页 | `decode_course_list` 按 `course_id` 精确匹配 | `extra["clazzId"]` 非空则**不请求**，直接构造 `CourseInfo`（531-540）；请求失败 → `None` |
| `Chaoxing::decode_video_progress`（632-693） | GET `student_course_url`（638-644）；逐知识点 GET `cards_page_url(...,num="0")`（668-681） | 无 query 附加 | `<li>...</li>` 中 `id="cur\d+"` 的块计 1 个任务点；`checkbox_value` 取 `<input type=checkbox value>`；无 value 时用 `catalog_state`+`icon_yiwanc` 判完成；有 value 则抓 cards 页算 `video_ratio` 累加 | cards 请求失败回退到 `icon_yiwanc` 判定（683-689）；最终 `done.round()`（692） |
| `Chaoxing::cx_points`（695-733） | GET `student_course_url` | — | `id="cur\d+"` 捕获章节 id；`finished = block.contains("bntHoverTips") && block.contains("已完成")`（724-725）；标题 `point_title` 取 `a.clicktitle` | 请求错误向上返回 `AppError` |
| `Chaoxing::get_jobs`（735-801） | GET `cards_page_url`，`num` 依次 `"0".."6"`（743） | — | 先去空格（757）再 `extract_marg`；跳过 `isPassed` 与空 `type`；字段映射见下表 | 单次请求失败 `continue`（755），不中断 |

**`CxJob` 字段映射（chaoxing.rs:53-69 + 773-797）**

| 字段 | 取值来源 | 备注 |
|---|---|---|
| `kind` | `card.type`（小写） | 分派键，见 §4 |
| `job_id` | `card.jobid` → `property.jobid` | — |
| `object_id` | `property.objectid` → `card.objectId` | 用于 `ananas/status` 与日志参数 |
| `other_info` | `card.otherInfo` | 含 `nodeId_xxx-` 与 `-rt_1d/-rt_1` 语义 |
| `jtoken` | `property.jtoken` | — |
| `mid` / `aid` | `property.mid` / `card.aid` | 标记 `#[expect(dead_code)]`（60-63），**未使用** |
| `play_time` | `card.playTime` 解析 i64 | 毫秒 |
| `face_enc` | `property.videoFaceCaptureEnc` | 透传 |
| `att_dur` / `att_enc` | `card.attDuration` / `card.attDurationEnc` | 透传 |
| `rt` | `property.rt` | 播放倍率 |

### 2.4 任务点上报

| Rust 符号（行号） | 方法 / URL | 请求字段 | 响应解析 | 错误分支 |
|---|---|---|---|---|
| `study_simple`（803-835） | document：GET `https://mooc1.chaoxing.com/ananas/job/document?jobid=&knowledgeid=<nodeId>&courseid=&clazzid=&jtoken=&_dc=<ms>`（817-822）；其他（read）：GET `https://mooc1.chaoxing.com/ananas/job/readv2?jobid=&knowledgeid=<pointId>&jtoken=&courseid=&clazzid=`（824-829） | `nodeId_(.*?)-` 正则从 `other_info` 抽 nodeId，失败回退 `point_id`（811-816） | 仅 `status == 200` 视为成功 | 任何错误 → `false`；**无重试** |
| `cx_log_params`（838-885） | — | 13 个固定参数 + 3 个可选参数（见 §3.2） | — | userid 取 `_uid` → `UID` → 空串 |
| `cx_video_log`（887-936） | GET `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}`（907-909） | `cx_log_params` + `rt` + `_t` | `isPassed`(bool)（459-474）；非 200 记 `status` | rt 来源：`job.rt` 非空直接用；否则 `other_info` 中 `-rt_([1d])` → `d`="0.9"、否则 "1"（895-906）；rt 为空时按 `["0.9","1"]` 顺序试，**403 才继续下一个**，其他状态码 break（921-935） |
| `video_log_request`（938-972） | 同上 | `_t = now_millis()` 追加（947） | — | **限流判定**：首次响应 `403` 或 `blocked_body(body)` → 换新 `_t` 重发一次（953-969）；仍失败由上层处理 |
| `refresh_meta`（974-1000） | GET `https://mooc1.chaoxing.com/ananas/status/{objectId}?k={fid}&flag=normal` | fid 取 cookie `fid`，缺省 `1024`（1002-1009） | JSON `status == "success"` → `(dtoken, duration)` | 非 200 / status 非 success → `None` |
| `study_video_type`（1011-1137） | ① GET `ananas/status/{objectId}?k={fid}&flag=normal`（1033-1039）② 循环 GET 视频日志 | ① Referer = `VIDEO_REFERER`/`AUDIO_REFERER`（1025-1029）② 首帧用 `playingTime=duration`、`isdrag=4`（1066-1068）；循环内用真实 `play_time`、`isdrag=3`（1084-1086） | ① `status=="success"` 取 `dtoken`/`duration` ② `isPassed` | 见"重试/限流"表 |
| `study_video`（1139-1164） | 先 `"Video"` 再回退 `"Audio"` | — | — | Video 失败且未 stop → 打"诊断"日志并再试 Audio（1157-1163） |
| `Chaoxing::brush`（1166-1286） | 见状态机 | — | — | 单点失败累积到 `failures`，最终 `Err(failures.join("\n"))`（1281-1285）；课程找不到信息/章节读取失败 → `continue` 并记 failure |
| `Chaoxing::scan_homework`（1288-1357） | GET `student_course_url` → GET `cards_page_url` | — | 只处理同时含 `id="cur\d+"` 与 `knowledgeJobCount` 的 `<li>`（1315）；`pending_works` 生成条目 | `courses(false)` 失败 → 空 Vec；单课/单卡失败 → `continue`；条目 `key = "cx:{course_id}:{knowledge_id}:{homework标题}"`（1346-1349） |

**video 日志重试/限流行为（`study_video_type`，A）**

| 条件 | 行为 | 行号 |
|---|---|---|
| 首帧即 `isPassed` | 直接 true | 1069-1074 |
| 每帧间隔 | `wait_time = random(30..=90)` 秒 | 1076、1124 |
| 进度推进 | 每秒 `+delta`，封顶 `duration`；`sleep(1s)` | 1130-1134 |
| 日志返回 403 | `forbidden_retries < 2`：`sleep(random(2..=4))` → `refresh_meta` 换 `dtoken/duration` → `continue`；≥2 次 → 放弃 | 1091-1119 |
| 日志非 200 且未 passed | 立即 false | 1121-1123 |
| 状态接口 403 / `blocked_body` | 记"视频状态被拦截"，返回 false | 1050-1058 |
| `blocked_body` 判据 | 去标签文本含 `验证码` / `validate` / `访问频繁` / `操作频繁` | 451-457 |

### 2.5 Web / HTTP 层端点（A）

**服务端（`rust/coursehub/src/web/app.rs`）**

| 端点 | 方法 | 入参 | 出参 | 行号 |
|---|---|---|---|---|
| `/api/status` | GET | `account` | `logged_in.{zhs,icve,chaoxing}`、`account` | 328-343 |
| `/api/accounts` | GET | — | `items`（档案列表） | 344-346 |
| `/api/accounts/verify` | GET | `account` | `items[].{slug,name,zhs,icve,chaoxing}`，值为 `VALID/EXPIRED/NONE` | 347-351、595-625 |
| `/api/courses` | GET | `platform`、`account`、`deep=1` | `{platform,count,courses[]}`，单课含 `platform,key,name,total,done,pct,status,brushable,platform_name,extra` | 352-364、627-651、972-985 |
| `/api/homework` | GET | `platform`、`account`、`only_undone=1` | `{count,items[]}` | 365-377、653-672 |
| `/api/login/poll` | GET | `platform`、`id` | `QrSessionView`（`id,slug,platform,qr,state,message`） | 409-422 |
| `/api/login/password` | POST | `slug,username,password` | `{ok,message}` | 500-516 |
| `/api/qrlogin/start` | POST | `slug,platform` | `{id,slug,qr,platform}` | 533-587 |
| `/api/tasks/submit` | POST | `action,name,platform,keys[],courses[],account` | `{ok,task_id,message?}` | 491、721-761 |
| `/api/tasks`、`/api/tasks/get`、`/api/tasks/cancel` | GET/GET/POST | `status`/`id`/`id` | 任务视图与统计 | 378-394、492-495 |
| `/api/logs`、`/api/logs/clear` | GET/POST | `after` | `{logs,next}` | 395-408、496-499 |
| `/api/settings` | POST | `require_all,tiku_enabled,zhs_jobs,zhs_speed,chaoxing_jobs` | `{ok}`；`chaoxing_jobs` 被 clamp 到 4..8 | 490、674-719 |

**服务端门禁（A）**

- 中间件校验 `Origin`：只允许 `http://127.0.0.1|localhost|::1` 且端口相同（app.rs:238-263）。
- `POST /api/*` 必须 `Content-Type: application/json`（264-275），否则拒绝。
- `POST /api/tasks/submit` 对 `action ∈ {brush, doHomework}` **直接返回 501** `{"ok":false,"error":"此版本不提交学习进度或作业"}`（724-729）。因此 `run_task` 里已经写好的超星 `brush` 分支（844-857）在 Web 端**不可达**。

**前端调用（`rust/coursehub/assets/app.js`，A）**

| 行号 | 调用 | 说明 |
|---|---|---|
| 47 | `fetch(API+path, opts)` | 统一封装 |
| 140 | `GET /api/accounts/verify?account=` | 登录态刷新 |
| 203 | `POST /api/qrlogin/start {slug,platform}` | 超星："生成二维码" |
| 208 | `GET /api/login/poll?platform=&id=`，1200 ms 轮询 | 状态机前端侧 |
| 221 | `POST /api/login/password {slug,username,password}` | 超星账号密码 |
| 260 | `GET /api/courses?platform=&deep=&account=` | 课程页 |
| 282 | `POST /api/tasks/submit {action:'brush',keys:[key],courses:[row],account}` | **会被 501 拒绝** |
| 315 | `GET /api/homework?platform=` | 作业页 |
| 347 | `POST /api/tasks/submit {action:'doHomework',keys,...}` | 超星侧无实现 |
| 369 | `POST /api/tasks/cancel {id}` | — |
| 374/378 | `GET /api/logs`、`POST /api/logs/clear` | — |
| 392 | `POST /api/settings {...chaoxing_jobs}` | — |

---

## 3. 加密 / 签名逻辑（A）

### 3.1 密码加密（`aes_encrypt`，chaoxing.rs:223-231）

```
算法: AES-128-CBC
key : "u2oh6Vu^HWe4_AES" (16 字节 ASCII)
iv  : "u2oh6Vu^HWe4_AES" (与 key 相同)
padding: PKCS7
输出编码: base64 STANDARD（带 = 填充）
输入: username / password 先 trim()
```

- 代码证据：`Aes128CbcEnc::new(AES_KEY.as_bytes().into(), AES_KEY.as_bytes().into())`（224），`encrypt_padded_mut::<Pkcs7>`（228），`STANDARD.encode`（230）。
- 表单里再做一次 URL 编码：`encode(&uname)`、`encode(&password)`（175-176），`encode` = `form_urlencoded::byte_serialize`（helpers.rs:50-52）。
- 注意：缓冲区按 `plain.len()+16` 分配（225），仅够一轮 PKCS7 填充，**依赖明文长度恰好整除 16 时不额外补块**——标准 PKCS7 会补整块，此处属"足够但不严谨"，不改写。

### 3.2 视频日志 `enc`（`cx_enc`，chaoxing.rs:233-247）

```
raw = "[{clazz_id}][{userid}][{job_id}][{object_id}][{playing_sec*1000}][d_yHJ!$pdA~5][{duration_sec*1000}][0_{duration_sec}]"
enc = md5(raw) 的小写 hex
```

- 固定盐 `d_yHJ!$pdA~5`（242）。
- `playing_sec`/`duration_sec` 为**秒**，拼进串时 ×1000 变毫秒；末段 `0_{duration_sec}` 用的是秒。
- `userid` 取 cookie `_uid`，空则 `UID`，仍空则空串（848-851）。

### 3.3 其他签名字段

| 字段 | 生成方式 | 位置 |
|---|---|---|
| `_t` | `now_millis()` 毫秒时间戳，字符串 | 947、956 |
| `_dc` | `now_millis()`，仅 document 任务 | 821 |
| `videoFaceCaptureEnc` | 服务端下发、原样透传（`property.videoFaceCaptureEnc`） | 793、875-877 |
| `attDurationEnc` / `attDuration` | 服务端下发、原样透传 | 794-795、878-883 |
| `fid` | cookie `fid`，缺省 `"1024"` | 1002-1009 |
| 二维码 `uuid`/`enc` | 登录页隐藏域抓取，`refreshQRCode` 返回新值 | 1444-1445、1529-1530 |

- **未取得**：`_token`、`uid`（区别于 `_uid`）、任何主动签名（如 `sign`/`token` 计算）、时间戳反重放校验、设备指纹。全仓库检索 `checkin|sign|activeSort|otherId|ifphoto` 只有 `icve.rs:360` 的一处字符串 "签到"（职教作业类型过滤），与超星无关（A）。

---

## 4. 签到类型分派（结论：未实现）

任务书要求的 `otherId / ifphoto / activeSort → 提交分支` 在本仓库**不存在**（A）。证据：

1. `chaoxing.rs` 全文无 `activeSort`、`ifphoto`、`otherId`、`latitude`/`longitude`/`lat`/`lon`、`sign`、`checkin`、`qrcodeEnc` 等标识符（全仓库 grep 结果为空，仅 `icve.rs:360` 命中中文"签到"）。
2. 唯一的"类型分派"发生在 `Chaoxing::brush`（1223-1245），只有四类：

| `job.kind` | 分支 | 行为 | 参数差异 | 行号 |
|---|---|---|---|---|
| `video` / `live` | `study_video` → `study_video_type` | 拉 `ananas/status` 取 dtoken/duration，循环上报 | `playingTime`、`duration`、`clipTime=0_{duration}`、`objectId`、`otherInfo`、`jobid`、`userid`、`isdrag`、`view=pc`、`enc`、`dtype`、`rt`、`_t`；可选 `videoFaceCaptureEnc/attDuration/attDurationEnc`；**无经纬度、无 objectId 之外的签到参数** | 1224-1234、838-885 |
| `document` / `read` | `study_simple` | GET document 或 readv2 | 仅 `jobid/knowledgeid/courseid/clazzid/jtoken(_dc)`；**nodeId 从 `otherInfo` 正则抽取** | 1235-1243、803-835 |
| 其他 | `_ => true` | 视为通过，不做任何请求 | — | 1244 |

3. `otherInfo` 的两处用途仅是：抽 `nodeId_(.*?)-`（811-816）与推断 `rt`（897-905），**不是签到 `otherId`**。

因此：位置签到（经纬度）、拍照签到（`ifphoto`/`objectId` 上传）、二维码签到（`enc`）、手势签到（`sign`）、签到码/口令签到 —— **全部未取得**，代码中没有对应 URL、字段或分支。任何声称"本实现支持超星签到"的结论都与源码不符。

---

## 5. 状态机

### 5.1 总体链路（A）

```
[登录]
  ├─ 密码: /api/login/password → POST fanyalogin(AES 账号/密码) → 解析 status
  └─ 扫码: /api/qrlogin/start → QrStore 新建会话 → spawn run()
        GET passport2/login (取 uuid,enc) → GET createqr(png→base64)
        → 每 3s POST getauthstatus/v2 → type=4/6/7/2 分别处理
        → status=true → GET url → GET i.chaoxing.com → 写 chaoxing_cookies.txt → success
  ↓ 落盘 profiles/<slug>/state/chaoxing_cookies.txt
[登录态]
  Chaoxing::new → reload_cookies
  verify_login → 无 _uid/UID = NONE；POST courselistdata ok 且非登录页 = VALID；否则 EXPIRED
  profiles.login_status: cookies.txt 存在即"已登录"（缓存 login_status.json，7 天有效）
  ↓
[课程] /api/courses → Chaoxing::courses(deep)
  POST courselistdata → decode_course_list
  → GET interaction → decode_folders → 每个 folder 再 POST courselistdata 合并
  → 每课 extra={clazzId,cpi}；deep 时 decode_video_progress 统计 total/done
  ↓
[章节] Chaoxing::cx_points → GET studentcourse → 抓 id="cur\d+" 与 "bntHoverTips+已完成"
  ↓
[任务点] get_jobs → GET cards?num=0..6 → mArg.attachments → 过滤 isPassed/空 type
  ↓
[预检] video: GET ananas/status/{objectId}?k={fid}&flag=normal → dtoken,duration
        document/read: 无预检，直接 GET job 接口
  ↓
[提交] video: GET multimedia/log/a/{cpi}/{dtoken}?..., isdrag=4(首帧) → isdrag=3(循环)
        document: GET ananas/job/document 或 readv2
  ↓
[结果回写] parse_video_log_response → isPassed/status
  brush: ok → done_points++；失败 → failures[]；结束 cb("完成",100,"刷课结束 x/y 章节")
  有 failure → Err(join("\n")) → 队列置 failed
  ↓
[队列] TaskQueue: submit → mpsc(1024) → worker(并发) → running/done/failed/cancelled
```

### 5.2 重试 / 轮询 / 队列行为（A）

| 机制 | 参数 | 位置 |
|---|---|---|
| 二维码轮询 | 50 次 × 3 s；`tokio::select!` 同时等 `done` 通知 | chaoxing.rs:1456-1460 |
| 首帧等待 | `start_cx_qr` 80 次 × 100 ms 等 qr | 1383-1389 |
| 二维码会话清理 | 10 分钟过期 / 终态即清 / 上限 32 条 | qrlogin.rs:75-100 |
| 视频日志重试 | 403 时换 `_t` 重发 1 次；再 403 走 `refresh_meta` 恢复，最多 2 次 | 953-969、1091-1119 |
| 上报节奏 | 30–90 s 随机；失败重试前 2–4 s 随机 | 1076、1101、1124 |
| rt 回退 | `["0.9","1"]`，仅 403 继续 | 921-935 |
| Video→Audio 回退 | 一次 | 1139-1164 |
| 任务点间隔 | 每个 job 后 `sleep(200ms)` | 1249 |
| HTTP 重定向 | 手动最多 10 跳，跨域保留 Cookie | http.rs:86-105 |
| 队列并发 | `TaskQueue::new(concurrency)`，`semaphore`；队列满 1024 → 直接 failed "任务队列已满" | queue.rs:16-17、178-193 |
| 终态保留 | 最多 500 条，FIFO 淘汰 | queue.rs:280-292 |
| 取消 | `AtomicBool`，`cancel_flag` 每次进循环检查 | queue.rs:221-235、chaoxing.rs:1177/1206/1220 |
| panic 隔离 | `catch_unwind` + `JoinHandle` 判定，记 "任务执行异常: {msg}" | queue.rs:98-115 |

---

## 6. 与前端/后端契约的对齐情况（A）

| 契约点 | 现状 |
|---|---|
| 课程字段 | 前端用 `r.platform`/`r.key`/`r.name`/`r.total`/`r.done`/`r.pct`/`r.status`，与 `course_json`（972-985）一致 |
| 刷课提交 | 前端 282 行提交 `brush`，后端 724-729 恒 501，**永远失败**，前端提示仍是"提交失败"以外无专门分支（283 行只看 `d.task_id`） |
| 作业提交 | 前端 347 行提交 `doHomework`，后端同样 501；且 `run_task` 的 `doHomework` 只走 `Zhs::do_homework`（885-898），超星无对应实现 |
| 登录态展示 | 前端 `PLAT_STATUS` 来自 `/api/accounts/verify` 的 `VALID/EXPIRED/NONE`，与 `verify_login` 三态一致 |
| 二维码图片 | 后端给 base64（无 `data:` 前缀），前端 `qrSrc` 补前缀（app.js:57） |

---

## 7. 缺口 / 风险清单（明确未实现项）

### 7.1 功能缺口

1. **签到全链路缺失**（A）：无 `activeSort` 探测、无签到列表接口、无提交接口、无经纬度/拍照/二维码/手势分支。见 §4。
2. **作业作答缺失**（A）：`scan_homework` 只产出"待完成"条目（state 固定 `待完成`，1345），无取题、无提交、无题库接入；`doHomework` 在 Web 层被 501 拦死。
3. **讨论/考试/直播互动**（A）：`kind` 只处理 `video|live|document|read`，其余 `_ => true` 直接视为通过（1244）——即"假装成功"，不产生任何协议交互。
4. **验证码/滑块/二次验证**（A）：登录固定 `validate=`、`doubleFactorLogin=0`；`blocked_body` 只用于"发现被拦"，无破解或降速策略。
5. **代理/IP 轮换**（A）：`HttpClient` 无代理配置；UA 固定（http.rs:10）。
6. **节流参数不可配**（A）：30–90 s、2–4 s、200 ms、num 0..6、50×3 s 全部硬编码；`chaoxing_jobs` 只写入 `config.ini`（app.rs:698-714），**超星代码从不读取该配置**。
7. **无 `_token`/`uid` 类令牌处理**（A）：仅 `_uid`/`UID`/`fid` 三个 Cookie 被消费。
8. **无课程缓存**（A）：每次 `courses` 都重新拉列表；deep 时逐课再拉 studentcourse + cards，请求量随课程线性增长。

### 7.2 代码级风险

| 风险 | 依据 | 影响 |
|---|---|---|
| `is_login_page` 判据过宽 | `body.to_lowercase().contains("login")`（250） | 正常页面只要出现 "login" 字样即判 EXPIRED，`verify_login` 会误报 |
| `extract_marg` 正则非贪婪 + `.*?` | 386 | `mArg` JSON 内含 `};` 片段时会提前截断，静默得到空 Map |
| `login_status` 只判文件存在 | profiles.rs:132 | `chaoxing_cookies.txt` 存在即显示"已登录"，与实际有效性无关 |
| 未登录判定双份实现 | `verify_login`（138-156）与 `courses`（553-572）各写一套 | 文案/行为不一致，易漂移 |
| `study_simple` 无重试、无响应体解析 | 831-835 | document/read 只要 200 就算成功，服务端业务失败无法识别 |
| `_dc` 与 `_t` 均为毫秒时间戳 | 821、947 | 同一毫秒内并发会被服务端识别；无随机扰动 |
| 单例 Http 客户端持有全量 Cookie | http.rs:34、62-63 | 多任务并发共享 Cookie 罐，登出/换号会互相干扰 |
| 8 MiB 响应硬上限 | http.rs:9、239-243 | 大页面（cards 全量）可能直接报错 |
| `chaoxing_jobs` 死配置 | app.rs:698-714 vs chaoxing.rs 全文 | 设置页对超星无效，属"假开关" |

### 7.3 TODO / 注释掉的端点

- 全仓库 `grep -E "TODO|FIXME|XXX|unimplemented|todo!|暂未|未实现|not implemented"` 在 `rust/` 下**无命中**（A）。
- 唯一"显式放弃"标记：`#[expect(dead_code, reason = "kept from the original job shape")]` 修饰 `CxJob.mid`、`CxJob.aid`（chaoxing.rs:60-63）——保留字段但不参与任何请求。
- 唯一"显式禁用"逻辑：`submit_task` 的 501 门禁（app.rs:724-729），注释语义为"此版本不提交学习进度或作业"。
- 无被注释掉的端点代码块（全文无 `//\s*(axios|fetch|\.get\(|\.post\()` 形式的注释请求）。

---

## 8. "未取得"清单（不得推断补全）

| 项目 | 状态 |
|---|---|
| 超星签到相关任何 URL / 字段 / 参数 | 未取得 |
| 签到 `activeSort` / `ifphoto` / `otherId` / `sign` / 经纬度字段 | 未取得 |
| 作业取题/交卷接口 | 未取得 |
| 讨论、考试、直播互动协议 | 未取得 |
| 服务端真实响应样本（fanyalogin / getauthstatus / cards / log） | 未取得（仓库内无抓包、无 fixture、无测试快照） |
| 限流响应头（Retry-After / X-RateLimit-*）解析 | 未取得 |
| 验证码识别、设备指纹、`_token` 生成 | 未取得 |
| `enc` 中固定盐 `d_yHJ!$pdA~5` 的来源与版本演进 | 未取得（代码仅硬编码，无注释溯源，标 C：推测为历史抓包值） |

---

## 9. 复核索引（按行号速查）

- 常量：`chaoxing.rs:25-36`
- `CxJob` 结构：`chaoxing.rs:53-69`
- `AES`：`chaoxing.rs:223-231`；`cx_enc`：`233-247`
- 登录表单：`chaoxing.rs:171-197`
- 未登录/失效：`138-156`、`553-572`
- 限流判据：`451-457`、`953-969`、`1091-1119`
- 课程/章节/任务点：`551-630`、`695-733`、`735-801`
- 上报：`803-835`、`838-885`、`887-936`、`1011-1137`
- 分派：`1223-1245`
- 二维码：`1367-1564`
- Web 门禁：`web/app.rs:724-729`
- 队列：`queue.rs:16-17`、`178-193`、`221-235`、`280-292`

---

*本报告仅基于 `D:\Projects\coursehub-web` 现有源码静态阅读；所有"服务端真实行为"类结论均为 C 级推断，未做任何联网验证。*
