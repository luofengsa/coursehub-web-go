# 04 · 前端 SDK 资产提取：真实 API、参数、鉴权与签名

> 范围：rust/coursehub/assets/app.js、docs/chaoxing-site/public/*.html、docs/chaoxing-site/public-index.json，并用 analysis-temp/ 的实测记录与 rust/coursehub/src/platform/chaoxing.rs 交叉核对。
> 证据分级：**A** = 本仓库流量抓取或实测记录；**B** = 公开项目源码/官方文档快照；**C** = 推断（无直接证据）。拿不到的一律写「未取得」。
> 本文件为只读研究产出，未改动 rust/ 与 docs/ 下既有文件。

## 0. 结论先行

1. **前端资产里没有任何超星端点。** rust/coursehub/assets/app.js:2 定义 `const API = 空串;`（同源），全文只请求同源 /api/*；grep chaoxing.com 在 app.js 命中 0 次。真实超星 API 只存在于三处：analysis-temp/ 的实测/探测记录、docs/chaoxing-site/ 的协议整理、rust/coursehub/src/platform/chaoxing.rs 的 Rust 实现。
2. **课程学习端是纯 Cookie 会话，没有请求级签名。** 唯一带算法的是登录密码（AES-128-CBC）与播放进度的 enc（MD5 拼接串）。所谓 _token 是云盘接口的会话令牌，不是 API 签名。
3. **AI 助教/智能体 SDK 是另一条链路。** OAuth 2.0：服务端用 appId + appKey 换 appAuthToken（有效期 24h），前端只填 token；数据源主机是 robot-lc1 / robot-lc2 / robot-lc.chaoxing.com，与学习端 Cookie 不通用。
4. **可复用面**：课程列表、课程目录、章节、文档/阅读任务、播放进度回传（含 enc）在 Rust 侧已实现；签到整链（activelist → preSign → analysis → analysis2 → stuSignajax）、云盘拍照、IM、行为打点只有 Python 侧证据，Rust 未实现。

## 1. API 逐条清单

### 1.1 CourseHub 前端（app.js）→ 本地后端（同源，无鉴权）

调用层只有一个封装：app.js:45-55 的 api(path, opts)（fetch(API+path, opts)，响应非 JSON 抛错），app.js:58 的 post(path,data) 只加 Content-Type: application/json。全文无 Authorization、无 CSRF token、无自定义签名头；账号身份靠 localStorage 的 ch-account（app.js:4、app.js:11）与后端会话。

| # | 方法 | 路径 | 参数 / Body | 触发处（文件:行） |
|---|---|---|---|---|
| 1 | GET | /api/accounts | — | rust/coursehub/assets/app.js:9、:80 |
| 2 | GET | /api/health | — | rust/coursehub/assets/app.js:67 |
| 3 | GET | /api/accounts/verify?account={slug} | account | rust/coursehub/assets/app.js:140 |
| 4 | GET | /api/accounts/verify | — | rust/coursehub/assets/app.js:170、:217 |
| 5 | POST | /api/accounts/switch | {slug} | rust/coursehub/assets/app.js:152 |
| 6 | POST | /api/accounts/delete | {slug} | rust/coursehub/assets/app.js:158 |
| 7 | POST | /api/accounts/create | {name} | rust/coursehub/assets/app.js:165 |
| 8 | POST | /api/qrlogin/start | {slug, platform} | rust/coursehub/assets/app.js:203 |
| 9 | GET | /api/login/poll?platform={p}&id={id} | platform、id（1200ms 轮询） | rust/coursehub/assets/app.js:208-213 |
| 10 | POST | /api/login/password | {slug, username, password} | rust/coursehub/assets/app.js:221 |
| 11 | POST | /api/login/icve/token | {slug, token} | rust/coursehub/assets/app.js:225 |
| 12 | GET | /api/courses?platform={p}&deep={0/1}&account={slug} | platform、deep、account | rust/coursehub/assets/app.js:260-262 |
| 13 | GET | /api/homework?platform={p}&account={slug} | platform、account | rust/coursehub/assets/app.js:315-316 |
| 14 | POST | /api/tasks/submit | {action: brush, name, platform, keys:[key], courses:[row], account} | rust/coursehub/assets/app.js:282 |
| 15 | POST | /api/tasks/submit | {action: doHomework, name, keys:[...], account} | rust/coursehub/assets/app.js:347 |
| 16 | GET | /api/tasks | 返回 items、stats{running,queued,done,failed,total}、concurrency | rust/coursehub/assets/app.js:359、:80 |
| 17 | POST | /api/tasks/cancel | {id} | rust/coursehub/assets/app.js:369 |
| 18 | GET | /api/logs | 返回 logs[]、next | rust/coursehub/assets/app.js:374 |
| 19 | POST | /api/logs/clear | {} | rust/coursehub/assets/app.js:378 |
| 20 | POST | /api/settings | {account, zhs_jobs, zhs_speed, chaoxing_jobs, require_all, tiku_enabled} | rust/coursehub/assets/app.js:392-397 |

后端路由与上表一一对应，见 rust/coursehub/src/web/app.rs:323-533（含 app.js 未使用的 /api/status：rust/coursehub/src/web/app.rs:328）。

### 1.2 课程学习端 · 登录与扫码（passport2.chaoxing.com）

鉴权形态：Cookie 会话；登录成功由 Set-Cookie 下发 _uid / UID / fid / _d / uf / vc3 / xxtenc / cx_p_token / DSSTASH_LOG / JSESSIONID / p_auth_token / route（analysis-temp/upstream-protocol.md:310-314，A）。**vc3 为 HttpOnly，document.cookie 读不到，缺它时上述接口全部 302 到登录页**（analysis-temp/upstream-protocol.md:285-307，A）。

| 用途 | 请求 | 参数 | 头 / 备注 | 证据 |
|---|---|---|---|---|
| 账号密码登录 | POST https://passport2.chaoxing.com/fanyalogin | fid=-1、uname(AES)、password(AES)、refer=https%3A%2F%2Fi.chaoxing.com、t=true、forbidotherlogin=0、validate=(滑块 token，空)、doubleFactorLogin=0、independentId=0 | Referer: https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com；返回 {"status":true,"msg2":...} | rust/coursehub/src/platform/chaoxing.rs:171-197（A 实现）；analysis-temp/upstream-protocol.md:45-70（A） |
| 登录页（取 uuid/enc） | GET https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=... | — | HTML 内 uuid、enc | rust/coursehub/src/platform/chaoxing.rs:1432、:1444；docs/chaoxing-site/ALL-PROTOCOLS.md:20（A） |
| 二维码图片 | GET https://passport2.chaoxing.com/createqr?uuid={uuid}&fid=-1 | uuid、fid | PNG | rust/coursehub/src/platform/chaoxing.rs:1398-1404（A） |
| 扫码状态轮询 | POST https://passport2.chaoxing.com/getauthstatus/v2 | 表单 enc、uuid、doubleFactorLogin=0、forbidotherlogin=0 | JSON 状态 | rust/coursehub/src/platform/chaoxing.rs:1462-1469 |
| 刷新二维码 | POST https://passport2.chaoxing.com/refreshQRCode | 空表单 | 返回 uuid、enc | rust/coursehub/src/platform/chaoxing.rs:1516-1535 |
| 取真实姓名 | GET https://passport2.chaoxing.com/mooc/accountManage | — | HTML；2026-11 已无 id=messageName，改为 p.fr.colorBlue 内姓名，兜底实名认证行 | analysis-temp/endpoints.py:23、analysis-temp/upstream-protocol.md:316-337（A） |

### 1.3 课程与内容学习链路

| 用途 | 请求 | 参数 | 备注 | 证据 |
|---|---|---|---|---|
| 课程列表 | POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata | courseType=1&courseFolderId=0&query=&superstarClass=0 | **Referer 敏感**，缺失返回空列表；响应 HTML 需按 div.course clearfix 切块，块内取 courseId / clazzId | rust/coursehub/src/platform/chaoxing.rs:27-32、analysis-temp/upstream-protocol.md:85-95、:343-356（A） |
| 课程目录 | GET https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans | moocDomain、s | 首页/菜单 HTML | rust/coursehub/src/platform/chaoxing.rs:29；docs/chaoxing-site/ALL-PROTOCOLS.md:30（A） |
| 章节页 | GET https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse | courseid、clazzid、cpi、ut、t、userId、stuenc | HTML | rust/coursehub/src/platform/chaoxing.rs:30；docs/chaoxing-site/ALL-PROTOCOLS.md:31（A） |
| 课程任务页 | GET https://mobilelearn.chaoxing.com/page/active/stuActiveList | 课程/班级上下文 | 无参直访报「参数缺失」 | analysis-temp/sign-page-inventory.json:2-9（A）；docs/chaoxing-site/ALL-PROTOCOLS.md:32 |
| 课程任务 JSON | GET https://mooc1-api.chaoxing.com/mycourse/backclazzdata | — | JSON | analysis-temp/endpoints.py:30（B） |
| 知识点卡片 | GET https://mooc1.chaoxing.com/mooc-ans/knowledge/cards | clazzid、courseid、knowledgeid、cpi、num | HTML | rust/coursehub/src/platform/chaoxing.rs:31；docs/chaoxing-site/ALL-PROTOCOLS.md:38 |
| 文档任务 | GET https://mooc1.chaoxing.com/ananas/job/document | jobid、knowledgeid（由 nodeId_ 与 - 之间的值提取）、courseid、clazzid、jtoken、_dc={now_millis} | 写完成状态 | rust/coursehub/src/platform/chaoxing.rs:817-822 |
| 其它章节任务 | GET https://mooc1.chaoxing.com/ananas/job/readv2 | jobid、knowledgeid、jtoken、courseid、clazzid | 写完成状态 | rust/coursehub/src/platform/chaoxing.rs:824-829 |
| 媒体元数据 | GET https://mooc1.chaoxing.com/ananas/status/{objectid}?k={k}&flag=normal | k、flag | JSON（dtoken / 时长等） | rust/coursehub/src/platform/chaoxing.rs:980、:1034 |
| 播放进度回传 | GET https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken} | clazzId、playingTime、duration、clipTime=0_{duration}、objectId、otherInfo、courseId、jobid、userid、isdrag、view=pc、enc、dtype、可选 videoFaceCaptureEnc / attDuration / attDurationEnc；另带 rt（0.9 或 1，来自 other_info 的 -rt_[1d]） | 写学习进度 | rust/coursehub/src/platform/chaoxing.rs:860-884、:895-930；docs/chaoxing-site/ALL-PROTOCOLS.md:61-63 |
| 作业列表 | GET https://mooc1.chaoxing.com/mooc2/work/list | courseId、classId、cpi、enc | HTML | docs/chaoxing-site/ALL-PROTOCOLS.md:34（A，仅页面入口） |
| 考试列表 | GET https://mooc1.chaoxing.com/exam-ans/mooc2/exam/exam-list | courseid、clazzid、cpi、enc、openc | HTML | docs/chaoxing-site/ALL-PROTOCOLS.md:35 |
| 讨论 | GET https://groupweb.chaoxing.com/course/topic/topicList | courseid、clazzid、cpi、bbsid、enc | HTML | docs/chaoxing-site/ALL-PROTOCOLS.md:33 |
| 资料 | GET https://mooc2-ans.chaoxing.com/mooc2-ans/coursedata/stu-datalist | 课程/班级/用户/stuenc | HTML | docs/chaoxing-site/ALL-PROTOCOLS.md:36 |
| 学习记录 | GET https://stat2-ans.chaoxing.com/study-data/index | 同上 | HTML | docs/chaoxing-site/ALL-PROTOCOLS.md:37 |
| 公开课程门户 | GET https://mooc1.chaoxing.com/mooc-ans/course/portal/{opaque}；GET https://mooc1.chaoxing.com/course-ans/courseportal/portal/{opaque} | — | 3 样本：1×302、2×200 | docs/chaoxing-site/ALL-PROTOCOLS.md:46-47 |
| 门户按钮状态 | GET /course-ans/courseportal/portalbtnstate | courseId、clazzId、t、courseEnc | 以 XHR 加载但返回 HTML | docs/chaoxing-site/ALL-PROTOCOLS.md:48 |
| 门户章节列表 | GET /course-ans/moocstatistics/chapterlist | courseId、fromVm、t、courseEnc | 同上 | docs/chaoxing-site/ALL-PROTOCOLS.md:49 |

### 1.4 签到（mobilelearn.chaoxing.com）

| 用途 | 请求 | 参数 | 备注 | 证据 |
|---|---|---|---|---|
| 活动列表 | GET /v2/apis/active/student/activelist | fid、courseId、classId、showNotStartedActive=0、_={毫秒} | 未登录 302 → passport2.chaoxing.com/mlogin；data:null 是**限流**不是「无活动」 | analysis-temp/endpoints.py:33；analysis-temp/upstream-protocol.md:99-119（A） |
| 活动详情 | GET /v2/apis/active/getPPTActiveInfo | activeId | 未登录 **200** + {"result":0,"data":null,"errorMsg":"未登录或其他"} | analysis-temp/endpoints.py:34；analysis-temp/upstream-protocol.md:126-130（A/B） |
| 签到意图登记 | GET /newsign/preSign | courseId、classId、activePrimaryId、general=1、sys=1、ls=1、appType=15、tid、uid、ut=s | 未登录 302 → /widget/mobileError?errormsg=请登录...（不是 passport2） | analysis-temp/endpoints.py:35；analysis-temp/upstream-protocol.md:147-151（A） |
| 风控分析 | GET /pptSign/analysis | vs=1、DB_STRATEGY=RANDOM、aid={activeId} | 返回 JS，内含 32 位 hex 的 code；**不校验会话**，200 不等于已登录 | analysis-temp/endpoints.py:36；analysis-temp/upstream-protocol.md:152-156（A） |
| 风控上报 | GET /pptSign/analysis2 | DB_STRATEGY=RANDOM、code={code} | 返回纯文本 success | analysis-temp/endpoints.py:37；analysis-temp/upstream-protocol.md:158-160（A） |
| 签到提交 | GET/POST /pptSign/stuSignajax | 公共：activeId、uid、fid、courseId、classId、clientip=(空)、appType=15、name、useragent、可选 deviceCode；分类型见下表 | 返回**纯文本**；未登录也 200（请先登录再进行签到） | analysis-temp/base.py:110-129；analysis-temp/upstream-protocol.md:171-213 |
| 群签到预备 | GET /sign/preStuSign | activeId、code、uid、courseId=null、classId=0、general=0、chatId、appType=0、tid、atype=null、sys=0 | 未登录 200 + 用户未登录 | analysis-temp/endpoints.py:45；analysis-temp/upstream-protocol.md:250-257 |
| 群签到提交 | GET/POST /sign/stuSignajax | 同上上下文 + 类型字段 | 未登录 200 + 未登陆或其他 | analysis-temp/endpoints.py:46 |
| 签到码预校验 | GET /pptSign/stu/checkSignCode、/pptSign/checkSignCode | activeId、signCode | **实测不存在**（tengine 500）；CHECK_SIGN_CODE_WORKS = False | analysis-temp/endpoints.py:39-42；analysis-temp/upstream-protocol.md:220-228（A） |

分类型附加参数（B，来自公开项目实测；本仓库 analysis-temp/base.py:33-46 的 SignOptions 与之一致）：

| 类型 | 判定 | 附加参数 / 动词 |
|---|---|---|
| 普通 | otherId=0 且 ifphoto 不为 1 | latitude=-1 与 longitude=-1，GET |
| 拍照 | otherId=0 且 ifphoto=1 | objectId + 经纬度 -1 |
| 二维码 | otherId=2；新版 activeSort=6/7/8（7 约 30s 轮换） | enc（可附 location={result,address,latitude,longitude,altitude}） |
| 手势 | otherId=3 | 无独立答案字段（老师画完自动开放） |
| 位置 | otherId=4 | address + latitude/longitude（**BD-09**）+ ifTiJiao=1 |
| 签到码 | otherId=5；新版 activeSort=9 | signCode |
| 人脸 | 推断 activeSort=5 | 未验证（C） |

回执映射（analysis-temp/base.py:65-85）：success / success2 成功；fail、fail-need-qrcode、validate（滑块）、签到失败请重新扫描（enc 失效）、您已经签到过了、距离签到位置 N 米（位置超范围）。

### 1.5 云盘（拍照签到取 objectId，pan-yz.chaoxing.com）

| 用途 | 请求 | 参数 | 说明 | 证据 |
|---|---|---|---|---|
| 上传令牌 | GET https://pan-yz.chaoxing.com/api/token/uservalid | — | 纯文本 _token；未登录 {"code":-4,"msg":"你没有权限"} | analysis-temp/endpoints.py:51（A） |
| 首页配置 | GET https://pan-yz.chaoxing.com/ | — | 正则抽 enc、_rootdir | analysis-temp/endpoints.py:49；analysis-temp/upstream-protocol.md:235-236 |
| 文件列表 | POST https://pan-yz.chaoxing.com/opt/listres | puid=0、shareid=0、parentId={_rootdir}、page=1、size=50、enc | 找 0.jpg / 0.png 的 objectId | analysis-temp/upstream-protocol.md:237-239 |
| 上传 | POST https://pan-yz.chaoxing.com/upload?_from=mobilelearn&_token={token} | multipart file、puid={uid} | 返回 objectId | analysis-temp/upstream-protocol.md:240-241 |

### 1.6 其它学习端接口

| 用途 | 请求 | 证据 |
|---|---|---|
| IM 身份 | GET https://im.chaoxing.com/webim/me → myName / myToken / myTuid；未登录 302 → passport2.chaoxing.com/wlogin | analysis-temp/endpoints.py:55；analysis-temp/upstream-protocol.md:265（A） |
| 行为打点 | GET https://detect.chaoxing.com/api/monitor | analysis-temp/endpoints.py:56（B） |

### 1.7 AI 助教 / 智能体 SDK（第一方文档，B）

文档快照：docs/chaoxing-site/public/robot-course-sdk.html（AI 助教专版）、robot-auth.html（授权）、docs/chaoxing-site/public-index.json:76-84（来源 URL https://robot-docs.chaoxing.com/docs/sdk/robotsdk/aihelper/，200）。

初始化对象（见 robot-course-sdk.html:49-61 示例代码；字段表在同一文件第 48 行正文区）：

| 字段 | 必填 | 说明 / 取值 |
|---|---|---|
| appId | 是 | 智能体开放平台应用 ID |
| appAuthToken | 是 | SDK 接入 token（OAuth 换取，24h） |
| origin | 是 | 数据源地址：测试 https://robot-lc1.chaoxing.com / 灰度 https://robot-lc2.chaoxing.com / 生产 https://robot-lc.chaoxing.com |
| unitId | 是 | 单位 ID（历史别名 belongschoolid，仅在有 courseId 时可用） |
| courseId | 是 | 课程 ID |
| courseGroupId / mirrorCourseId | 与 courseId 三选一 | 课程组 / 镜像课程维度取配置 |
| scene | 是 | 固定 course |
| locale | 否 | zh-CN（默认）/ en-US |
| openType / openPage | 否 | inset（默认）/ openUrl；openPage：digital |
| useToonFigure / toonPreset | 否 | 0 或 1；normal（小星）/ star（小星星） |
| asr / speak / wakeword / wakewordAuxs / wakeResponse | 否 | 语音识别、语音输出、主/辅唤醒词（逗号分隔）、唤醒响应 |
| 其余 UI 开关 | 否 | ignoreRemoteConfig、rootClass、useBuiltInNotify、allowOpenChatWin、autoOpen、showTalkContent、dragable、resizeable、openWinOnWakeupChat、miniToonPreset、discoverHost |
| 任意业务参数 | 否 | 以任意 key 传入，非 ASCII 值需 encodeURIComponent |

授权方式（robot-auth.html 第 48 行正文）：OAuth 2.0；接入方服务端持 appId + appKey 请求授权接口换 appAuthToken，前端只填 appId + appAuthToken；**token 有效期 24 小时**；appKey 不得泄露；文档站演示页内置演示凭证，明确要求不要复制到自建项目。授权接口正文只写「点此查看」，链接指向 https://robot-docs.chaoxing.com/apis/api-319072458 —— **接口路径、方法、请求体：未取得**。

旁证（B，docs/chaoxing-site/public-index.json）：通用版 SDK 页 robot-web-sdk、robot-channel、robot-taskflow 均返回 **403**（第 67-99 行）；开放平台历史文档 auth.open.chaoxing.com/open/doc/list/... 为 net::ERR_CERT_COMMON_NAME_INVALID（第 34-39 行）。

### 1.8 JS 原生桥（document.chaoxing.com/web/#/1/1223）

docs/chaoxing-site/public/jsbridge.html 只是 **ShowDoc 外壳**：全局配置 window.DocConfig = { server: ../server/index.php?s= , originalServer: 同, lang: zh-cn, staticPath: ./ }（jsbridge.html:29-34），正文位置是 INDEX_HTML / ITEM_HTML 占位（jsbridge.html:51-52）。抓取记录显示文档站对 POST /server/index.php 返回 **403**（docs/chaoxing-site/public-index.json:49-55，与 jsbridge.html 的 sha256 c9f12c98... 同行）。**桥接方法、参数、返回值：未取得。**

### 1.9 明确不存在 / 不可用（否定记录）

- 二维码「凭 activeId 换 enc」的 10 个候选路径全部 tengine 500：/pptSign/getQrCode、/pptSign/getQRCode、/pptSign/qrcode、/pptSign/stu/getEnc、/pptSign/getEnc、/newsign/getEnc、/newsign/qrcode、/v2/apis/active/getQRCode、/v2/apis/active/getQrCode、/pptSign/stu/qrcode（analysis-temp/upstream-protocol.md:369-378，A；探测清单见 analysis-temp/probe.py:48-63）。
- 签到码预校验路径不存在（见 1.4）。
- 课程链路会切到风控页 /antispiderShowVerify.ac（docs/chaoxing-site/signin-protocol.md:32，A）。

## 2. 算法、签名与调用链

### 2.1 登录密码：AES-128-CBC（PKCS7 → Base64）

- 常量：AES_KEY = u2oh6Vu^HWe4_AES（rust/coursehub/src/platform/chaoxing.rs:26），key 与 IV **同值**：Aes128CbcEnc::new(AES_KEY.as_bytes().into(), AES_KEY.as_bytes().into())（chaoxing.rs:224）。
- 实现：明文拷入 len+16 缓冲 → encrypt_padded_mut::<Pkcs7> → STANDARD.encode（chaoxing.rs:223-231）。
- 调用链：login() 先 aes_encrypt(user)、aes_encrypt(pass)（chaoxing.rs:171-172），再拼 body（chaoxing.rs:173-177），POST {PASS_HOST}/fanyalogin 并带登录页 Referer（chaoxing.rs:181-187），按 status 判成败并落 Cookie（chaoxing.rs:193-201）。
- 差异提示：analysis-temp/upstream-protocol.md:54-55 记载 uname 为「手机号/用户名（明文）」、只有 password 加密；Rust 实际把 **uname 也做了 AES**。两者是否都被服务端接受未复核（C）。

### 2.2 兼容方案：DES-ECB（仓库无实现）

analysis-temp/upstream-protocol.md:63-68 记录两套并用：主用 AES-128-CBC，兼容 DES-ECB + PKCS7，key 为 u2oh6Vu^HWe40fj，输出**大写 hex**；策略是先 AES，失败再 DES。Rust 侧只有 Aes128CbcEnc（chaoxing.rs:23），**无 DES 回退**。证据级别 B（第三方项目口径）。

### 2.3 播放进度 enc：MD5 拼接串

```rust
// rust/coursehub/src/platform/chaoxing.rs:233-247
pub fn cx_enc(clazz_id, userid, job_id, object_id, playing_sec, duration_sec) -> String {
    let raw = format!(
        "[{clazz_id}][{userid}][{job_id}][{object_id}][{}][d_yHJ!$pdA~5][{}][0_{duration_sec}]",
        playing_sec * 1000,
        duration_sec * 1000,
    );
    format!("{:x}", Md5::digest(raw.as_bytes()))
}
```

- 常量盐 d_yHJ!$pdA~5；播放与时长段以**毫秒**参与（playing_sec*1000、duration_sec*1000），末段 0_{duration_sec} 用**秒**，前后不一致是刻意还原。
- userid 优先取 Cookie _uid，空则回退 UID（chaoxing.rs:848-851）。
- 调用链：cx_log_params() 组参 → cx_video_log() 打 https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}；rt 取 job.rt，否则由 other_info 的 -rt_[1d] 决定 0.9 或 1，两者都试，仅 403 才换（chaoxing.rs:860-934）。
- 该 enc 与「签到 enc」**不是同一个东西**：签到 enc 是二维码内容，服务端查表校验，不能生成（analysis-temp/upstream-protocol.md:383-392）。

### 2.4 风控 code：页面下发，非本地计算

/pptSign/analysis 返回的 JS 文本形如 type:get、url:/pptSign/analysis2?DB_STRATEGY=RANDOM&code= 后再拼接一段 32 位 hex 常量（真实报文见 analysis-temp/test_live_payloads.py:17-20，A，code 为 a739c0d230f97395c474edc5ee55762e）。取码方式：正则提取 code 参数后的 32 位 hex，再打到 analysis2，**sleep 500ms** 后提交签到（analysis-temp/upstream-protocol.md:147-163）。**不是本地签名，而是必须按序执行的前置链。**

### 2.5 _uid / _token / uid 的关系

- _uid：登录后 Cookie；签到公共参数 uid 即它（analysis-temp/base.py:118）；播放进度 userid 亦取它（chaoxing.rs:848）。
- _token：pan-yz.chaoxing.com/api/token/uservalid 返回的**纯文本**云盘令牌，只用于 upload?_token=（analysis-temp/endpoints.py:51-52），与学习端会话无签名关系。
- 页面级 enc：课程列表/门户/作业链接里带的 enc 查询参数（docs/chaoxing-site/ALL-PROTOCOLS.md:34、:48-49）；Rust 未对其做计算，仅透传 jtoken、stuenc 等页面下发值。

### 2.6 时间戳

- activelist 的 _ 为**毫秒**时间戳，用于破缓存（analysis-temp/upstream-protocol.md:104）。
- 文档任务 _dc={now_millis}（chaoxing.rs:821）。
- 活动 startTime / endTime 为毫秒（analysis-temp/upstream-protocol.md:119）。

### 2.7 会话门槛 vc3（HttpOnly）

document.cookie 可见 17 项但不含 vc3；缺 vc3 时 activelist 302、getPPTActiveInfo 返回 未登录或其他、pan-yz/api/token/uservalid 返回 code:-4、i.chaoxing.com/base 与 courselistdata 均 302（analysis-temp/upstream-protocol.md:285-307，A）。正确获取路径：Network 面板整行 Cookie，或走 fanyalogin 让服务端 Set-Cookie 下发（同文件 :304-314）。**任何复用方案必须先解决 vc3 持久化。**

### 2.8 智能体 appAuthToken

服务端 appId + appKey → appAuthToken（24h），前端仅持有 token（docs/chaoxing-site/public/robot-auth.html 第 48 行，B）。仓库内**未取得**该授权接口的 URL、参数与签名方式。

## 3. 「课程学习端 SDK」与「AI 助教 / 智能体授权」的区分

| 维度 | 课程学习端（学习通 / 超星慕课） | AI 助教 / 智能体 SDK |
|---|---|---|
| 入口主机 | passport2 / mooc2-ans / mooc1 / mobilelearn / pan-yz | robot-lc1 / robot-lc2 / robot-lc.chaoxing.com（robot-course-sdk.html:48） |
| 鉴权 | Cookie 会话（_uid、fid、vc3 HttpOnly） | OAuth 2.0：appId + appKey → appAuthToken（24h） |
| 主体 | 学生个人账号 | 机构 / 合作方应用（需开放平台凭证） |
| 载荷 | HTML 片段 + 少量 JSON + 纯文本回执 | JS SDK 初始化对象（CxRobotSdkJs.init(options)） |
| 签名 | 无请求签名；仅密码 AES、播放 enc MD5、风控 code 链 | 未取得（文档未展开授权接口体） |
| 能力 | 课程 / 章节 / 任务 / 作业 / 考试 / 签到 | 智能体对话、卡通形象、跨页通信、任务流 |
| 互通性 | 与智能体 token **不通用** | 同左（docs/chaoxing-site/ALL-PROTOCOLS.md:109-115） |
| 证据级别 | A（本仓库实测 + Rust 实现） | B（第一方文档快照） |

## 4. 可被 CourseHub 复用的候选端点，及与 Rust 实现的差异

### 4.1 Rust 已实现（可直接复用，无需新增协议研究）

fanyalogin（chaoxing.rs:181）、courselistdata 与 Referer（chaoxing.rs:27-28、:32）、interaction（:29）、studentcourse（:30）、knowledge/cards（:31）、ananas/job/document（:818）、ananas/job/readv2（:825）、ananas/status（:980）、multimedia/log/a/{cpi}/{dtoken} 与 cx_enc（:852、:908）、createqr / getauthstatus/v2 / refreshQRCode（:1403、:1469、:1516）。

### 4.2 有协议证据、Rust 未实现（复用候选，按价值排序）

| 优先级 | 端点 | 缺口 |
|---|---|---|
| 高 | v2/apis/active/student/activelist + getPPTActiveInfo | 只读、风险最低；需 vc3 与移动端 UA |
| 高 | newsign/preSign → pptSign/analysis → analysis2 → pptSign/stuSignajax | 写操作；需 deviceCode 做身份隔离（analysis-temp/base.py:110-129），且必须保留 500ms 间隔 |
| 中 | pan-yz 四端点（拍照签到） | 需同时维护 _token 与 enc |
| 中 | mooc2/work/list、exam-ans/mooc2/exam/exam-list | 仅页面入口证据，未做结构化解析 |
| 低 | im.chaoxing.com/webim/me、detect.chaoxing.com/api/monitor | 用途待定 |

### 4.3 与 Rust 实现的具体差异（复用前必须处理）

1. **uname 是否加密**：Rust 加密（chaoxing.rs:171），协议文档记明文（analysis-temp/upstream-protocol.md:55）。需一次真实登录确认，否则可能被判凭证错误。
2. **DES 回退缺失**：文档口径为 AES 失败转 DES（analysis-temp/upstream-protocol.md:63-68），Rust 只有 AES（chaoxing.rs:223）。滑块风控（status=false 且 msg2 提示验证）时无兜底路径。
3. **Cookie 落盘方式**：Rust 把 key=value 用分号拼成一行写 chaoxing_cookies.txt（chaoxing.rs:204-220），不区分 HttpOnly 与域；vc3 能存，但回放时是否随请求发出取决于 HttpClient（rust/coursehub/src/http.rs，本次未展开，**未取得**）。
4. **签到整链缺失**：activelist / preSign / analysis / analysis2 / stuSignajax 只存在于 analysis-temp/（Python），Rust 无对应模块；CHECK_SIGN_CODE_WORKS = False 的口径（analysis-temp/endpoints.py:42）也未迁移。
5. **前端不直连超星**：app.js:2 的同源 API 常量意味着所有超星调用必须经 Rust 后端代理，浏览器不会也不应持有 vc3；新增能力应加 /api/* 路由而不是在 app.js 里拼超星 URL（对照 rust/coursehub/src/web/app.rs:323-533）。
6. **未登录判定要分层**：stuSignajax / sign/stuSignajax 未登录是 **200 + 中文文本**，getPPTActiveInfo 未登录是 **200 + result:0**（analysis-temp/upstream-protocol.md:23-33），只按 302 判定会漏掉一半情形。
7. **Referer 不能省**：courselistdata 缺 Referer 直接返回空列表（analysis-temp/upstream-protocol.md:85-95），Rust 已有 LIST_REFERER（chaoxing.rs:28），新增端点需照抄同款来源头。

## 5. 「未取得」清单

- 智能体授权接口的真实 URL / 方法 / 请求体 / 签名（robot-auth.html 仅写「点此查看」，外链 https://robot-docs.chaoxing.com/apis/api-319072458 未取正文）。
- JS 原生桥（jsbridge）的任何方法：文档站正文 POST /server/index.php 返回 403（docs/chaoxing-site/public-index.json:49-55）。
- 通用版 SDK（/sdk/robotsdk/normal/）方法体：403（docs/chaoxing-site/public-index.json:67-73）。
- 跨页通信、任务流、插件签名（taskFlow / plugin / invoke-plugin、iframe-check）：403（docs/chaoxing-site/public-index.json:85-99）。
- getPPTActiveInfo 的本账号实测：当次无进行中活动（docs/chaoxing-site/signin-protocol.md:41）。
- HttpClient 的请求头集合与 Cookie 回放细节（rust/coursehub/src/http.rs 未在本次范围内展开）。
- 答题（作业/考试）提交接口：仓库仅见页面入口与前端 doHomework 任务参数，未见提交端点。

---

### 附：本报告使用的仓库内证据文件

- rust/coursehub/assets/app.js（405 行）— 前端全部 /api/* 调用与无鉴权事实。
- rust/coursehub/src/platform/chaoxing.rs（1564 行）— AES、cx_enc、登录、课程、学习、二维码登录。
- rust/coursehub/src/web/app.rs（路由表，323-533 行）。
- analysis-temp/upstream-protocol.md（436 行，A 级实测速查表）。
- analysis-temp/endpoints.py / base.py / probe.py / test_live_payloads.py / sign-page-inventory.json（A 级端点与真实报文回归）。
- docs/chaoxing-site/ALL-PROTOCOLS.md、signin-protocol.md、public-index.json、public/robot-course-sdk.html、public/robot-auth.html、public/jsbridge.html。



