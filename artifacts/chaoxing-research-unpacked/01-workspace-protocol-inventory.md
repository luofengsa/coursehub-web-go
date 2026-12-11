# 项目现状协议总表 · coursehub-web / 超星（chaoxing）

> 只读研究产物。所有条目均给出本仓库出处（路径:行号或 URL），未取得的一律标注 **未取得**。
> 生成方式：仅读取本仓库既存文档、采集证据与 Rust 源码，未对线上服务发起新请求。

## 0. 阅读说明

### 0.1 证据等级

| 等级 | 含义 | 在本报告中的典型来源 |
|---|---|---|
| **A** | 本仓库实测记录：docs/chaoxing-site 采集快照中的请求/状态码，或 rust/ 中已实现并固定下来的请求构造 | docs/chaoxing-site/*.json、sessions/*.json、evidence/*.json、rust/coursehub/src/** |
| **B** | 公开项目源码/文档快照：本仓库 analysis-temp 内 cxsign（Python 移植源）与第三方项目说明 | analysis-temp/upstream-protocol.md、analysis-temp/endpoints.py |
| **C** | 推断：由页面行为、字段命名或类型映射反推，未用真实响应校验 | 各文档中的“推断/应为/可能”表述 |

### 0.2 出处缩写

| 缩写 | 实际路径 |
|---|---|
| AP | docs/chaoxing-site/ALL-PROTOCOLS.md |
| RD | docs/chaoxing-site/README.md |
| SP | docs/chaoxing-site/signin-protocol.md |
| APJ | docs/chaoxing-site/all-protocols.json |
| CV | docs/chaoxing-site/course-views.json |
| PI | docs/chaoxing-site/public-index.json |
| PCT | docs/chaoxing-site/public-course-traffic.json |
| AET | docs/chaoxing-site/evidence/activity-endpoint-traffic.json |
| SESS | docs/chaoxing-site/sessions/20261210T120805543614Z.json |
| UP | analysis-temp/upstream-protocol.md |
| EP | analysis-temp/endpoints.py |
| SPI | analysis-temp/sign-page-inventory.json |
| RS | rust/coursehub/src/platform/chaoxing.rs |
| HTTP | rust/coursehub/src/http.rs |
| QRL | rust/coursehub/src/platform/qrlogin.rs |

### 0.3 全局事实（多域共用）

| 事实 | 内容 | 等级 | 出处 |
|---|---|---|---|
| 默认 UA | `Mozilla/5.0 ... Chrome/131` | A | rust/coursehub/src/http.rs:10 |
| Cookie 容器 | BTreeMap，按域名/名称累积，请求时拼 Cookie 头 | A | rust/coursehub/src/http.rs:34、202-204 |
| Set-Cookie 解析 | 只取每行首段的 name=value | A | rust/coursehub/src/http.rs:244-249 |
| 重定向策略 | 不自动跟随（redirect none），超时 30s | A | rust/coursehub/src/http.rs:47-53 |
| Cookie 落盘格式 | `k=v;k=v`，文件 chaoxing_cookies.txt | A | RS:204-221 |
| 会话必备 Cookie | _uid、fid、_d、vc3（缺 vc3 时 activelist 302、getPPTActiveInfo 200+result:0、pan token code:-4、courselistdata 302） | B | UP:286-314 |
| 风控页 | /antispiderShowVerify.ac（本站实测状态 202，标题“提示页面”） | A | AET（202 ×8）、SP:32 |

---

### 0.4 功能域索引

| 域 | 小节 | 主用主机 | 本仓库是否有代码实现 |
|---|---|---|---|
| 登录（账号密码） | 1.1 | passport2 / i.chaoxing | 有（RS:159、181） |
| 二维码登录 | 1.2 | passport2 | 有（RS:1367-1545） |
| 课程列表 | 1.3 | mooc2-ans / mooc1-1 / mooc1-api | 有（RS:551） |
| 活动列表 | 1.4 | mobilelearn | 无 |
| 活动详情 | 1.5 | mobilelearn | 无 |
| 签到预检 | 1.6 | mobilelearn | 无 |
| 签到提交 | 1.7 | mobilelearn / pan-yz | 无 |
| 签到类型 | 1.8 | mobilelearn | 无 |
| 作业 | 1.9 | mooc1 / mooc2-ans | 有（RS:1288，走 cards 解析） |
| 考试 | 1.10 | mooc1 | 无 |
| 章节 | 1.11 | mooc1 / mooc2-ans | 部分（RS:353-361、818） |
| 讨论 | 1.12 | mooc1 / mooc1-2 | 无 |
| 资料 | 1.13 | mooc2-ans / mooc1 | 无 |
| 学习记录 | 1.14 | mooc1 / mooc2-ans | 有（RS:838-935、980） |
| IM | 1.15 | im / detect | 无 |
| 公开门户 | 1.16 | mooc1 / passport2 / robot-docs | 无 |

---

## 1. 按功能域的协议总表

### 1.1 登录（账号密码）

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | passport2.chaoxing.com | GET /login | fid=-1、newversion=true、refer=https%3A%2F%2Fi.chaoxing.com | 无（前置） | text/html，隐藏域 uuid、enc 由 extract_input 抽取 | A | RS:1427-1455；RS:1548-1564（extract_input）；AP:20 |
| 2 | passport2.chaoxing.com | POST /fanyalogin | fid=-1、uname（本仓库实现为 AES 密文）、password（AES 密文）、refer=https%3A%2F%2Fi.chaoxing.com、t=true、forbidotherlogin=0、validate=、doubleFactorLogin=0、independentId=0 | 无；成功后 Set-Cookie 下发 _uid/fid/_d/vc3 | JSON：status（bool）、msg2（提示文本） | A | RS:171-197、181；UP:44-72 |
| 3 | passport2.chaoxing.com | GET /mlogin | 无记录参数 | 无 | 登录页 HTML | B | EP:22 |
| 4 | passport2.chaoxing.com | GET /mooc/accountManage | 无记录参数（取真实姓名） | 需会话 | HTML，正则 id="messageName" value="张三" | B | EP:23；UP:76-78 |
| 5 | i.chaoxing.com | GET /base | 无记录参数 | 需会话 | 个人主页 HTML | B | EP:24；SESS 内含 /base、/base/getNoticeCount |
| 6 | i.chaoxing.com | GET / | 无 | 需会话 | 首页 HTML（扫码登录成功后二次访问以落 Cookie） | A | RS:1486 |
| 7 | mooc2-ans.chaoxing.com | POST /mooc2-ans/visit/courselistdata（复用为登录态探针） | 见 1.3 | 需会话 | 200 且非登录页 → VALID；出现 passport2/login → EXPIRED | A | RS:138-158、249 |
| 8 | — | 加密实现 | AES-128-CBC + PKCS7，key=iv=u2oh6Vu^HWe4_AES，输出 base64 | — | 无 DES 兜底 | A | RS:26、223-231 |
| 9 | mobilelearn.chaoxing.com | 未登录探针（登录态判定的另一套口径） | activelist → 302 /mlogin | 无 | — | B | EP:10-12；UP:25-32 |

补充（登录失败的处置口径）：UP:72 记载 status=false 且 msg2 提示验证时为滑块风控，“此时无解，只能换 IP / 稍后重试”（B）。本仓库 Rust 未实现滑块 validate 提交（A：RS:173-177 中 validate 恒为空）。

### 1.2 二维码登录

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | passport2.chaoxing.com | GET /login | fid=-1、newversion=true、refer | 无 | HTML，隐藏域 uuid + enc | A | RS:1427-1455；AP:20 |
| 2 | passport2.chaoxing.com | GET /createqr | uuid、fid=-1 | 无 | image/png（保存 qrcode_cx.png） | A | RS:1398-1403；AP:21 |
| 3 | passport2.chaoxing.com | POST /getauthstatus/v2 | enc、uuid、doubleFactorLogin=0、forbidotherlogin=0 | 无 | JSON（含 type 与登录成功后的跳转 url） | A | RS:1461-1500；APJ raw_file→RS:1469 |
| 4 | passport2.chaoxing.com | POST /refreshQRCode | 空表单体 | 无 | JSON：uuid、enc | A | RS:1502-1545；APJ raw_file→RS:1516 |
| 5 | passport2.chaoxing.com | GET /login?fid=-1&newversion=true | Referer 用于 getauthstatus 请求 | 无 | 轮询请求的 Referer 值 | A | RS:1461-1470 |
| 6 | passport2.chaoxing.com/i.chaoxing.com | GET 成功返回的 url，再 GET / | — | 成功分支落 Cookie | — | A | RS:1486 |

状态机（getauthstatus/v2 的 type 分支）：4 = 已扫码待确认；6 = 已取消/失效；7 = mes（提示）；2 = 需调 /refreshQRCode 换新 uuid+enc；轮询间隔 3 秒、上限 50 次（A：RS:1461-1545；AP:22-23）。

**未取得**：uuid/enc 的服务端生成算法（无接口可调，只能从 /login HTML 与 /refreshQRCode 取）；二维码登录成功后 `doubleFactorLogin` 非 0 分支的行为（A：RS 固定传 0）。

### 1.3 课程列表

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc2-ans.chaoxing.com | POST /mooc2-ans/visit/courselistdata | 本仓库：courseType=1、courseFolderId=0、query=（空）、superstarClass=0；上游文档：courseType=1、courseFolderId=0、courseFolderSize=0 | 需会话；Referer 必须为 /visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans（缺则空列表） | text/html 片段，含 div.course clearfix 块、course_{id}_{clazzid}、checkbox value、not-open-tip | A | RS:27-28、32、551-560、303-349、398；UP:85-95 |
| 2 | mooc1-1.chaoxing.com | POST /visit/courselistdata | 同上（老入口兜底） | 需会话 | text/html | B | EP:28；UP:95 |
| 3 | mooc1-api.chaoxing.com | 记录为 /mycourse/backclazzdata | 未取得具体参数 | 需会话 | JSON | B | EP:29 |
| 4 | mooc2-ans.chaoxing.com | GET /mooc2-ans/visit/interaction | moocDomain、s | 需会话 | 课程主页 HTML | A | RS:29；CV |
| 5 | mooc2-ans.chaoxing.com | GET /mooc2-ans/mycourse/studentcourse | courseid、clazzid、cpi、ut=s | 需会话 | 课程内页 HTML（章节树/作业计数入口） | A | RS:30、353-355；AP:31；AET（200 text/html ×30） |
| 6 | i.chaoxing.com | GET /base | ws、t | 需会话 | HTML 外壳 | A | CV（七视图公共前缀） |
| 7 | mooc2-ans.chaoxing.com | GET /mooc2-ans/mycourse/stu | courseid、clazzid、cpi、enc、t、pageHeader、v、hideHead | 需会话 | 课程框架页 | A | CV |
| 8 | — | cpi 抽取 | 正则 cpi=([^&]*) | — | — | A | RS:292 |

### 1.4 活动列表（签到监听核心）

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mobilelearn.chaoxing.com | GET /v2/apis/active/student/activelist | fid、courseId、classId、showNotStartedActive=0、_=毫秒时间戳 | 需会话；未登录 302 → passport2 | JSON：result、data.activeList[]，元素含 id、nameOne、otherId、status、startTime、endTime、activeSort、ifphoto | B | EP:35；UP:100-119；AP:77-79 |
| 2 | mobilelearn.chaoxing.com | （限流判定） | 同 #1 | 需会话 | data==null 表示请求过频，须退避；activeList 为空数组 [] 才表示没有活动 | B | UP:118-119、360-363 |
| 3 | — | 本站观测 | 20 门课程各 1 次 | 需会话 | 20 次全部 200（未保存响应体，evidence/current-activities.json 内容为 []） | A | SP:17、101；docs/chaoxing-site/evidence/current-activities.json |

补充（签到页资源清单，A：analysis-temp/sign-page-inventory.json:1-26）：签到页 GET mobilelearn.chaoxing.com/page/active/stuActiveList 返回 200、mime text/html（:3-8），随后加载 /properties/language.properties（:11-16）与 /properties/language_zh_CN.properties（:19-24）；后两条 mime 记为 aplication/octet-stream（原文拼写如此，非本报告笔误）。该清单内**没有**任何 JSON 接口，说明 2026-11 探测时签到页仍以服务端渲染 HTML 为主，接口化程度低于 activelist/v2 系。

**代码覆盖**：rust/ 内无 activelist 字样（grep 22 文件零命中），本仓库无 A 级的响应结构落地。

### 1.5 活动详情

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mobilelearn.chaoxing.com | GET /v2/apis/active/getPPTActiveInfo | activeId | 需会话；未登录仍 200 + result:0 + errorMsg“未登录” | JSON：data{otherId、ifphoto、activeSort、nameOne、startTime、…} | B | EP:36、EP:11-12；UP:126-133；AP:80 |

**代码覆盖**：rust/ 无 getPPTActiveInfo（grep 零命中）。

### 1.6 签到预检（反作弊链，不可跳）

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mobilelearn.chaoxing.com | GET /newsign/preSign | courseId、classId、activePrimaryId、general=1、sys=1、ls=1、appType=15、tid=、uid、ut=s | 需会话；未登录 302 → /widget/mobileError?errormsg=请登录 | HTML；新版页面文本中偶尔夹带二维码签到的 enc | B | EP:37、EP:7-8；UP:148-151、167；AP:80 |
| 2 | mobilelearn.chaoxing.com | GET /pptSign/analysis | vs=1、DB_STRATEGY=RANDOM、aid=activeId | 不校验登录态（未登录同样 200 + 相同 JS） | JS 文本：$.ajax({url:'/pptSign/analysis2?...&code='+'32位hex'})，正则取 code | B | EP:38；UP:152-156、165 |
| 3 | mobilelearn.chaoxing.com | GET /pptSign/analysis2 | DB_STRATEGY=RANDOM、code=32位hex | 需会话 | 纯文本 success | B | EP:39；UP:158-160 |
| 4 | mobilelearn.chaoxing.com | 节奏要求 | 第 3 步后 sleep 500ms 再提交 | — | — | B | UP:162 |
| 5 | mobilelearn.chaoxing.com | GET /pptSign/stu/checkSignCode、/pptSign/checkSignCode | 签到码预校验 | — | tengine 500（路径不存在，CHECK_SIGN_CODE_WORKS=False） | B | EP:8-9、40；UP:215-228 |

**代码覆盖**：rust/ 无 preSign/pptSign（grep 零命中）。

### 1.7 签到提交

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mobilelearn.chaoxing.com | GET 或 POST /pptSign/stuSignajax | 公共：activeId、uid、fid（可 0）、courseId、classId、name、clientip=（空）、appType=15、useragent（GET 带、POST 不带）；分类型额外参数见 1.8 | 需会话；未登录返回文本“请先登录再进行签到” | **纯文本**回执：success / success2 / fail / fail-need-qrcode / validate / 签到失败，请重新扫描 / 您已经签到过了 / 距离签到位置 N 米 | B | EP:41；UP:174-213；AP:81-92 |
| 2 | mobilelearn.chaoxing.com | GET /sign/preStuSign | activeId、chatId、tid（群签到，无课程） | 需会话 | HTML | B | EP:44；UP:251-257 |
| 3 | mobilelearn.chaoxing.com | GET /sign/stuSignajax | 同上群签到参数 | 需会话；未登录 200 +“用户未登录 / 未登陆或其他” | 纯文本 | B | EP:45；UP:265-266 |
| 4 | pan-yz.chaoxing.com | GET /api/token/uservalid | — | 需会话；未登录 {"code":-4,"msg":"你没有权限"} | JSON | B | EP:49；UP:235-244 |
| 5 | pan-yz.chaoxing.com | GET / | — | 需会话 | HTML，解析 enc 与 _rootdir | B | EP:47；UP:235-244；AP:99-101 |
| 6 | pan-yz.chaoxing.com | POST /opt/listres | puid、shareid、parentId、page、size、enc | 需会话 | JSON，取 name=="0.jpg" 的 objectId | B | EP:48；UP:235-244；AP:100 |
| 7 | pan-yz.chaoxing.com | POST /upload（multipart） | file、puid、_token、_from=mobilelearn | 需会话 | JSON | B | EP:50；UP:235-244；AP:101 |

**代码覆盖**：rust/ 无 stuSignajax、pan-yz（grep 零命中）。本仓库对“签到注入面”的结论是无可核实的任意签到注入点，vc3 是 HttpOnly 硬门槛（B：SP:67-82；UP:286-314）。

### 1.8 签到类型（otherId / ifphoto / activeSort）

| 类型 | 判定 | 提交额外参数 | 动词 | 等级 | 出处 |
|---|---|---|---|---|---|
| 普通 | otherId=0 且 ifphoto!=1 | latitude=-1、longitude=-1 | GET | B | UP:135、206；AP:83 |
| 拍照 | otherId=0 且 ifphoto==1 | objectId（云盘）+ latitude=-1、longitude=-1 | GET | B | UP:135、210；AP:84 |
| 二维码 | otherId=2 | enc（可附 location JSON：result/address/latitude/longitude/altitude） | GET | B | UP:136、211；AP:85 |
| 手势 | otherId=3 | 同普通 | GET | B | UP:137、207；AP:86 |
| 位置 | otherId=4 | address、latitude、longitude（BD-09）、ifTiJiao=1 | GET | B | UP:138、209、213；AP:87 |
| 签到码 | otherId=5 | signCode | GET | B | UP:139、208；AP:88 |
| 兜底细分 | otherId 未命中时读 activeSort：5=人脸、6/7/8=二维码（7 约 30 秒轮换）、9=签到码 | 依据细分类型沿用上表 | GET | **C**（文档自述推断，无真实响应校验） | UP:141；AP:88；SP:63 |

其它已记录观察：本站合成采集里出现过的 otherId 取值集合为 [0,2,3,4,5]（A：all-protocols.json → observed_counts.signin_type_values_seen）；本站从未取得 status=1 的进行中活动（A：SP:30、97）。

### 1.9 作业

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc1.chaoxing.com | GET /mooc2/work/list | courseId、classId、cpi、ut、t、stuenc、enc（查询键实际大小写随页面，见 4 节） | 需会话 | text/html（**响应结构未取得**） | A（仅请求与状态码） | AP:34；RD:19；AET；SESS |
| 2 | mooc2-ans.chaoxing.com | GET /mooc-ans/mycourse/studentcourse | courseid、clazzid、cpi、ut=s | 需会话 | HTML，课程内 li 需含 knowledgeJobCount | A | RS:353-355、1288-1357 |
| 3 | mooc1.chaoxing.com | GET /mooc-ans/knowledge/cards | clazzid、courseid、knowledgeid、ut=s、cpi、v=2025-0424-1038-3、mooc2=1、num=0 | 需会话 | HTML，pending_works 解析为待办作业 | A | RS:31、357-361、1288-1357 |

**口径冲突**：文档把 /mooc2/work/list 记为作业接口（A 级请求记录），但 Rust 作业扫描完全不调用它，改用 studentcourse 页 + cards(num=0) 的 HTML 解析（A：RS:1288-1357）。两条路径的响应从不曾同时比对。

### 1.10 考试

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc1.chaoxing.com | GET /exam-ans/mooc2/exam/exam-list | courseid、clazzid、cpi、ut、t、userId、stuenc、enc、openc | 需会话 | text/html（**结构未取得**） | A（仅请求记录） | AP:34-35；CV；AET；SESS |

**未取得**：响应结构；本站采集明确“未进入考试”（RD:41）。**代码覆盖**：rust/ 无 exam-list（grep 零命中）。

### 1.11 章节

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc2-ans.chaoxing.com | GET /mooc2-ans/mycourse/studentcourse | courseid、clazzid、cpi、ut=s | 需会话 | 章节树 HTML | A | RS:30、353-355 |
| 2 | mooc1.chaoxing.com | GET /mooc-ans/knowledge/cards | clazzid、courseid、knowledgeid、ut=s、cpi、v=2025-0424-1038-3、mooc2=1、num | 需会话 | HTML，含任务/知识点列表 | A | RS:31、357-361；APJ raw_file→RS:357 |
| 3 | mooc1.chaoxing.com | GET /ananas/job/document | jobid、knowledgeid、courseid、clazzid、jtoken、_dc（毫秒） | 需会话 | HTML 任务页 | A | RS:810-818；AP:59 |

### 1.12 讨论

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc1.chaoxing.com | GET /groupweb/course/topic/topicList | courseid、clazzid、cpi、bbsid、enc、learnSilverStartTime、learnSilverEndTime、showAIEnc、supportAI | 需会话 | text/html（**结构未取得**） | A（仅请求 200 记录） | AP:37；CV |
| 2 | mooc1-2.chaoxing.com | POST /mooc-ans/schoolCourseInfo/getgrouptopic | **未取得**具体参数 | 需会话 | 实测 200（mime 未细分） | A（仅请求记录） | AET（200 ×30） |

**代码覆盖**：rust/ 无 topicList、getgrouptopic。

### 1.13 资料

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc2-ans.chaoxing.com | GET /mooc2-ans/mooc2-ans/coursedata/stu-datalist | courseid、clazzid、cpi、enc、t（公共前缀见 CV，末端参数未逐一记录） | 需会话 | HTML（**结构未取得**） | A（仅请求 200 记录） | AP:38；CV |
| 2 | mooc1.chaoxing.com | GET /ananas/modules/innerbook/simple.html | **未取得**参数 | — | HTML 阅读器壳 | A（请求记录） | PCT；AP:45 |

**代码覆盖**：rust/ 无 stu-datalist、innerbook。

### 1.14 学习记录 / 播放进度

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc1.chaoxing.com | GET /ananas/job/document | jobid、knowledgeid（取 otherInfo 中 nodeId_…- 段）、courseid、clazzid、jtoken、_dc | 需会话 | HTML | A | RS:810-818；APJ raw→818 |
| 2 | mooc1.chaoxing.com | GET /ananas/job/readv2 | jobid、knowledgeid、jtoken、courseid、clazzid | 需会话 | HTML | A | RS:825；APJ raw→825 |
| 3 | mooc1.chaoxing.com | GET /ananas/status/{objectid} | k、flag=normal | 需会话 | JSON（媒体元信息/rt 等） | A | RS:980、1034；APJ raw→980 |
| 4 | mooc1.chaoxing.com | GET /mooc-ans/multimedia/log/a/{cpi}/{dtoken} | clazzId、playingTime、duration、clipTime=0_{duration}、objectId、otherInfo、courseId、jobid、userid、isdrag、view=pc、enc、dtype；非空时追加 videoFaceCaptureEnc、attDuration、attDurationEnc | 需会话 | JSON（成功/失败决定是否重试） | A | RS:838-935、907-909；APJ raw→908；AP:62 |
| 5 | — | enc 公式 | md5("[{clazz}][{uid}][{jobid}][{objectid}][{playing*1000}][d_yHJ!$pdA~5][{duration*1000}][0_{duration}]") | — | 32 位 hex | A | RS:233-247 |
| 6 | mooc1.chaoxing.com | 视频/音频播放页 Referer | .../ananas/modules/video/index.html?v=2025-0725-1842、.../audio/index_new.html?v=2025-0725-1842 | — | — | A | RS:34-36 |
| 7 | mooc2-ans.chaoxing.com | GET /stat2-ans/study-data/index | **未取得**具体参数 | 需会话 | HTML（**结构未取得**） | A（仅请求 200 记录） | AP:38；CV |
| 8 | — | rt 取值规则 | job.rt 或 otherInfo 中 -rt_([1d])：d→0.9，否则 1；失败先按 0.9 重试再按 1，仅 403 继续 | — | — | A | RS:895-935 |

### 1.15 IM

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | im.chaoxing.com | GET /webim/me | **未取得**参数 | 需会话；未登录 302 → passport2/wlogin | myName、myToken、myTuid（文档表述） | B | EP:51；UP:265-266 |
| 2 | detect.chaoxing.com | GET /api/monitor | **未取得**参数 | 需会话 | 打点回执（结构未取得） | B | EP:52 |

**代码覆盖**：rust/ 无 im.chaoxing.com、detect.chaoxing.com。

### 1.16 公开门户（未登录可访问）

| # | 主机 | 方法 + 路径 | 关键参数 | Cookie/鉴权 | 响应结构 | 等级 | 出处 |
|---|---|---|---|---|---|---|---|
| 1 | mooc1.chaoxing.com | GET /mooc-ans/course/portal/{opaque} | 路径含脱敏段 {opaque} | 无需登录 | 302 → /course-ans/courseportal/portal/{opaque}，随后 200 | A | PCT；AP:46 |
| 2 | mooc1.chaoxing.com | GET /course-ans/courseportal/portal/{opaque} | 同上 | 无需登录 | text/html 门户页 | A | PCT；AP:47 |
| 3 | mooc1.chaoxing.com | GET /course-ans/courseportal/portalbtnstate | courseId、clazzId、t、courseEnc | 无需登录 | text/html（按钮状态片段） | A | PCT（仅样本 1）；AP:50 |
| 4 | mooc1.chaoxing.com | GET /course-ans/moocstatistics/chapterlist | courseId、fromVm、t、courseEnc | 无需登录 | text/html（章节列表片段） | A | PCT（仅样本 1）；AP:51 |
| 5 | mooc1.chaoxing.com | GET /mooc-ans/course/{opaque} | courseId、clazzId、courseEnc、t | 无需登录 | 200 | A | PCT（样本 2/3） |
| 6 | mooc1.chaoxing.com | GET /mooc-ans/{opaque}/{opaque} | 部分无参数 | 无需登录 | 200，部分 application/javascript | A | PCT |
| 7 | www.xuexitong.com / mooc1.chaoxing.com / i.chaoxing.com | GET 首页 | — | 无需登录 | 200 | A | PI |
| 8 | passport2.chaoxing.com | GET /login（公开可达） | fid=-1&newversion=true | 无需登录 | 200 | A | PI；RS:1427 |
| 9 | auth.open.chaoxing.com | GET / | — | — | 证书主机名不匹配（ERR_CERT_COMMON_NAME_INVALID） | A | PI；AP:110 |
| 10 | document.chaoxing.com | GET /web/#/1/1223（ShowDoc 壳） | — | — | 200 外壳；正文依赖 POST /server/index.php → **403** | A | PI（doc_site_requests）；AP:111 |
| 11 | robot-docs.chaoxing.com | 文档站 /docs/auth/ | appId、appKey → appAuthToken（OAuth2 授权码模式） | — | 200 文档页 | A（页面可达）/ C（Token 有效期 24 小时） | PI；AP:109；public/robot-auth.html 正文 |
| 12 | robot-docs.chaoxing.com | /docs/sdk/robotsdk/aihelper/ | — | — | 200 | A | PI |
| 13 | robot-docs.chaoxing.com | /docs/sdk/robotsdk/normal、/channel、/taskFlow | — | — | 403 | A | PI |

---

## 2. 已记录但未验证 / 互相矛盾

| # | 争点 | 说法甲 | 说法乙 | 判定 | 等级 |
|---|---|---|---|---|---|
| 1 | 登录参数 uname 是否加密 | 本仓库实现：uname 也做 AES 加密（RS:171） | 上游文档：uname 明文手机号/用户名（UP:53） | **直接矛盾**，两侧都未对真实服务端复测；本报告不裁决 | A vs B |
| 2 | 密码算法兜底 | 上游：AES 失败再 DES-ECB（key u2oh6Vu^HWe40fj，大写 hex）（UP:56-62） | 本仓库：只有 AES-128-CBC，无 DES 分支（RS:26、223-231） | 本仓库缺 DES 兜底 | A/B |
| 3 | courselistdata 表单体 | 本仓库：courseType=1&courseFolderId=0&query=&superstarClass=0（RS:32） | 上游：courseType=1&courseFolderId=0&courseFolderSize=0（UP:88） | 第三参数名不同，是否等效 **C** | A vs B |
| 4 | activelist 样例是否含 activeSort/ifphoto | 上游样例含 activeSort:0、ifphoto:0（UP:112-118） | 本站照录称“样例无 activeSort/ifphoto”（SP:30） | 矛盾，可能来自不同页面/版本 | B vs A(采集转述) |
| 5 | 签到码是否可预校验 | EP:40 标注 [✗] 不存在、CHECK_SIGN_CODE_WORKS=False | UP:208 写“提交前可先 checkSignCode”，而同文件 UP:215-228 又说接口不存在 | 同一文件内自相矛盾，以 UP:215-228 为准 | B |
| 6 | 否定路径清单规模 | AP:121-124 列 12 条 | EP:40 只列 1 条；UP:371-381 列 10 条 | 三处清单不一致（不同探测批次），未合并 | A/B |
| 7 | 作业入口 | 文档记 /mooc2/work/list 且实测 200（AP:34、RD:19、AET） | 代码从不调用，改用 cards 解析（RS:1288-1357） | “已记录但未被实现采用” | A |
| 8 | activeSort 语义（5 人脸 / 6,7,8 二维码 / 9 签到码） | UP:141 自述推断 | AP:88 标“推断”；SP:63 称第三方推断 | 保持 **C**，无真实响应校验 | C |
| 9 | 位置签到坐标系 BD-09 | UP:138、272 声明 BD-09 并加 8 米抖动 | SP:61 只写“第三方称 BD-09” | 未用逆地理校验，**B/C** | B/C |
| 10 | 二维码 enc 归属 | UP:386-392：enc 不绑学生、全班通用、有 TTL | 无第二来源 | 单一来源，未复测 | B |
| 11 | appAuthToken 有效期 24 小时 | AP:109 写明 | public/robot-auth.html 正文只有 OAuth2 与 appAuthToken 字段，**全文无“24 小时”字样** | 降级为 **C** | A（页面）/ C（时长） |
| 12 | 登录页入口 | 本仓库用 /login?fid=-1&newversion=true（RS:1427） | EP:22 记 /mlogin；AP:20 记 passport2/login | 三个入口并存，关系未记录 | A/B |
| 13 | 活动 status 观察 | SP:30：本站 38 条全部 status=2，无 status=1 | SP:97：复测需 status=1 的活动 | 说明采样全部为已结束活动，进行中链路**从未实测** | A（空白） |
| 14 | 登录态判定口径 | 代码：courselistdata 返回登录页即 EXPIRED（RS:138-158） | 上游：六种未登录表现（activelist 302 / preSign 302 / getPPTActiveInfo 200+result:0 等）（UP:25-32） | 两套口径未交叉验证 | A vs B |
| 15 | 采集脚本模式名 | RD:36-39 写 public｜session | 脚本自身支持 visitor（RD:36-39 引用的 tools/chaoxing_site_capture.py:108-109、210-211） | 文档与实现不一致 | A |
| 16 | 风控页状态码 | 文档只写“被切到 /antispiderShowVerify.ac（标题 提示页面）”（SP:32） | 采集证据为 **202** text/html ×8（AET） | 状态码未在文档中记录 | A |

### 2.1 核对通过（无矛盾，可放心引用）

| 项 | 内容 | 等级 |
|---|---|---|
| all-protocols.json 的 raw_file 行号 | fanyalogin→RS:181、login→1432、createqr→1403、getauthstatus/v2→1469、refreshQRCode→1516、courselistdata→27、interaction→29、studentcourse→30、cards→357、document→818、readv2→825、status→980、multimedia/log→908，逐条与源码复核一致 | A |
| 采集计数 | 76 次响应合 29 组、公开门户 25 次、课程 20 门、签到入口 38 个、进行中签到 0 个（AP:130、RD:21、SP:17） | A |
| 未保存内容 | 采集未保存 Cookie 与响应正文，未提交签到/未播放/未交作业/未进考试（RD:41；APJ notes） | A |

---

## 3. 文档出现、但本仓库代码未覆盖的缺口

判据：在 rust/ 全量（22 个文件，含 assets）内 grep 关键词，命中数为 0 或仅剩无关片段。除特别注明外，下列能力在本仓库只有文档与快照，没有可达代码路径。

| # | 能力域 | 文档记载的入口 | 代码状态 | 影响 |
|---|---|---|---|---|
| 1 | 签到全链路 | activelist、getPPTActiveInfo、newsign/preSign、pptSign/analysis、analysis2、stuSignajax、sign/stuSignajax | rust/ 仅命中 createqr（RS:1403）、getauthstatus（RS:1469）；无 activelist/pptSign/preSign/stuSignajax | 签到不可执行，也无法本地复算回执 |
| 2 | 签到类型细化 | otherId 0/2/3/4/5、ifphoto、activeSort、BD-09 | 无类型判定代码 | 无法区分拍照/二维码/位置/签到码 |
| 3 | 真实姓名获取 | passport2 /mooc/accountManage（EP:23、UP:76） | 未实现 | 签到 name 参数无法填充 |
| 4 | 云盘（拍照签到） | pan-yz token/listres/upload | 未实现 | 拍照签到缺 objectId 来源 |
| 5 | 考试 | mooc1 /exam-ans/mooc2/exam/exam-list | 未实现；zsh.rs 的 exam_sso/exam_post（zhs.rs:1379、1568）属另一平台 | 考试页只存在于快照 |
| 6 | 作业列表接口 | /mooc2/work/list | 代码改走 studentcourse + cards（RS:1288-1357） | 两条路径结果未比对 |
| 7 | 讨论 | topicList、getgrouptopic | 未实现 | 无数据结构模型 |
| 8 | 资料 | stu-datalist、innerbook | 未实现 | — |
| 9 | 学习记录统计页 | stat2-ans/study-data/index | 未实现（播放进度走 multimedia/log） | 学习时长无统计口径 |
| 10 | IM | im.chaoxing.com/webim/me、detect 打点 | 未实现 | — |
| 11 | 公开门户 | portal、courseportal、portalbtnstate、chapterlist、/mooc-ans/course/{opaque} | 未实现 | 未登录抓取能力缺失 |
| 12 | 首页与通知 | i.chaoxing.com/base、/base/getNoticeCount | 未实现（SESS 有请求记录） | — |
| 13 | 备用课程入口与班级数据 | mooc1-1 /visit/courselistdata、mooc1-api /mycourse/backclazzdata | 未实现 | 主入口失效时无兜底 |
| 14 | 滑块/风控处置 | validate 参数、/antispiderShowVerify.ac | validate 恒为空（RS:173-177），无风控识别分支 | 触发风控时只会登录失败 |
| 15 | 多因子扫码分支 | doubleFactorLogin 非 0 | 恒传 0（RS:1461-1470） | 需二次验证的账号无法扫码登录 |
| 16 | DES 密码兜底 | DES-ECB（UP:56-62） | 无（RS:223-231 仅 AES） | 与 §2 第 2 条同源 |

### 3.1 与代码已有能力对照（避免误判为缺失）

| 已有能力 | 函数/位置 | 等级 |
|---|---|---|
| 密码登录 | RS:159 login_password_root | A |
| 登录态校验 | RS:138 verify_login | A |
| 二维码登录（含刷新/状态机/落 Cookie） | RS:1367 start_cx_qr、1398-1545 | A |
| 课程列表解析 | RS:551 courses、303-349 块解析、292 cpi 正则 | A |
| 课程内页与章节卡片 | RS:353-361 | A |
| 视频/音频进度上报 | RS:838-935（cx_log_params + log/a/{cpi}/{dtoken}） | A |
| 作业扫描 | RS:1288 scan_homework | A |
| 刷课主流程 | RS:1166 brush | A |
| 扫码会话存储（跨平台通用） | QRL:24-60 QrStore | A |

---

## 4. 字段字典（含义与大小写差异）

### 4.1 同名不同串：课程/班级三胞胎

| 字段 | 出现位置（举例） | 含义 | 变体与差异 | 等级 | 出处 |
|---|---|---|---|---|---|
| courseId | activelist、getPPTActiveInfo 的参数组、portalbtnstate、chapterlist、preSign、提交签到 | 课程 id（camelCase，多见于 mobilelearn /v2 与 course-ans 系页面） | 与 courseid 同一实体；大小写随页面生成，**服务端不统一** | B（语义）/ A（观测） | UP:104-119；AP:50-51、79-92；RD:19 |
| courseid | studentcourse、cards、topicList、exam-list、document、readv2、coursedata、sessions 查询键 | 同上 | 全小写，见于 mooc1 / mooc2-ans 的 PHP 与 HTML 表单 | A | RS:353-361、818-825；CV；SESS |
| classId | work/list、activelist、preSign、portalbtnstate、提交签到 | 班级 id（camelCase） | 与 classid/clazzid 同一实体 | B/A | AP:34、50、79-92 |
| classid | 部分 v2 查询与页面表单、sessions 查询键 | 同上 | 全小写 | A | SESS；AP:19 |
| clazzid | cards、studentcourse、topicList、exam-list、courselistdata 返回的 course_{id}_{clazzid} | 同上（超星旧拼写 clazz=class） | 只在 mooc 系页面出现；与 classId 混用会造成参数丢失 | A | RS:27-31、303-349、357-361；CV |
| clazzId（驼峰） | multimedia/log 的查询参数 | 同上 | **同一接口内**路径用 cpi/dtoken、查询用 clazzId | A | RS:838-885 |

### 4.2 会话与身份

| 字段 | 含义 | 说明 | 等级 | 出处 |
|---|---|---|---|---|
| fid | 机构（学校）id | 登录固定 -1；Cookie 里另有 fid；提交签到可传 0；activelist 查询要 fid | B/A | RS:173-177；UP:49、195 |
| uid / _uid / UID | 用户 id | 提交参数用 uid；来源是 Cookie _uid，代码回退读 UID | A | RS:848-851；UP:194 |
| vc3 | 会话校验 Cookie（HttpOnly） | 缺失即签到链路不可用；JS 无法读取 | B | UP:286-314；SP:67-82 |
| _d、uf、lv | 其它登录 Cookie | 采集时并列观测 | B | UP:16-19、286-314 |
| uuid | 二维码会话 id | 来自 /login HTML 或 /refreshQRCode | A | RS:1427-1545 |
| nameOne | 活动名（活动标题） | **不是**姓名；与 name 极易混淆 | A | UP:112；AP:83-88 |
| name | 真实姓名（签到提交参数） | 由 accountManage 页取；代码未实现 | B | UP:197；EP:23 |
| ut、t、stuenc、userId | 页面会话参数 | 课程/章节/考试页 URL 中成组出现，值来源为当前页面 | A | RS:353-361；CV；AP:30-35 |

### 4.3 enc 的多义性（最易踩坑）

| 语境 | 含义 | 生成/获取 | 等级 | 出处 |
|---|---|---|---|---|
| 登录页隐藏域 enc | 二维码登录会话令牌 | 从 /login HTML 抽取，刷新时由 /refreshQRCode 下发 | A | RS:1427-1516、1548-1564 |
| 课程/章节/讨论页 URL 的 enc | 页面签名参数 | 由上一页链接带出，不可自行构造 | A | CV；AP:30-38 |
| 播放进度参数 enc | 进度上报签名 | md5 公式（见 1.14 #5） | A | RS:233-247 |
| 二维码签到 enc | 老师屏幕上的动态签到码 | 只能现场从 preSign/详情页取；不绑学生、全班通用、有 TTL | B | UP:386-392；AP:85 |
| 云盘 enc / _rootdir | 云盘目录令牌 | 从 pan-yz 首页 HTML 解析 | B | EP:47；UP:235-244 |

### 4.4 其它高频字段

| 字段 | 含义 | 备注 | 等级 | 出处 |
|---|---|---|---|---|
| cpi | 课程页实例参数 | 出现在 studentcourse、cards、log/a/{cpi}/、exam-list；**官方定义未取得**，本仓库只将其作为不透明参数透传（正则 cpi=([^&]*)） | A（用法）/ C（语义） | RS:292、357-361；AP:30-35 |
| otherId | 签到类型主分类 | 0/2/3/4/5；0 需再看 ifphoto | B | UP:135-139 |
| ifphoto | 是否要求拍照 | 1=拍照签到（0 号类型下生效），需 objectId | B | UP:135、210 |
| activeSort | 签到细分类型 | 5 人脸、6/7/8 二维码、9 签到码；**C 级推断** | C | UP:141；AP:88 |
| _token | 云盘上传令牌 | 上传 /upload 时携带，_from=mobilelearn | B | UP:235-244；AP:101 |
| objectId | 媒体/云盘对象 id | 拍照签到时是云盘文件 id；播放时是媒体对象 id | B/A | UP:210；RS:838-885 |
| dtoken、jtoken、_dc | 任务令牌与防缓存时间戳 | _dc=毫秒时间戳 | A | RS:810-830 |
| signCode | 签到码（数字/字母） | otherId=5 时使用 | B | UP:139、208 |
| address、latitude、longitude | 位置签到三件套 | 坐标系 BD-09；latitude=-1/longitude=-1 表示普通签到占位 | B | UP:206-213、272-277 |
| ifTiJiao=1 | 位置签到落库开关 | 不带则服务端只回距离不落库 | B | UP:213 |
| clientip、appType、deviceCode、useragent | 提交签到的行为参数 | clientip 恒空；appType=15；useragent 只在 GET 版带 | B | UP:189-200；AP:90 |
| courseEnc、fromVm | 公开门户参数 | chapterlist/portalbtnstate 使用；fromVm 为来源标记 | A | PCT；AP:50-52 |
| bbsid、showAIEnc、supportAI、learnSilverStartTime/EndTime | 讨论列表参数 | 与 AI 助手/学习时长联动 | A | AP:37 |
| openc | 考试列表参数 | 语义未取得 | A（存在） | AP:34-35 |
| type | 二维码状态机 | 4 已扫码、6 取消、7 mes、2 需刷新 | A | RS:1502-1541 |
| k、flag=normal | 媒体状态接口参数 | flag 固定 normal | A | RS:980 |
| validate、doubleFactorLogin、forbidotherlogin、independentId | 登录行为参数 | 分别对应滑块、二次验证、互斥登录、独立登录标识 | A/B | RS:173-177；UP:49-72 |

### 4.5 大小写差异的工程结论

1. 同一实体存在 4 种拼写：courseId / courseid / classId / classid / clazzid / clazzId（A：RS:838-885 与 RS:27-31 并存）。
2. 规律（观测所得，非官方约定）：mobilelearn /v2 与 course-ans 系页面用 camelCase；mooc1、mooc2-ans 的 PHP 页面与 HTML 表单用全小写；class 在 mooc 系页面写作 clazz（A：RS、CV、AP 对照）。
3. 因此任何跨主机复用查询串的实现都必须按目标页面重新取键名，不能把一处的键名直搬到另一处（C，来自 §1.9 与 §1.4 的对照）。
4. docs 中“查询键统一小写”是采集脚本的归一化结果，**不是**服务端约定（A：RD:21）。

---

## 5. 未取得清单（明确缺口，不可据以推测）

以下内容在本仓库全部文档、快照、证据文件中均无字段/响应样本，一律标注 **未取得**：

1. /mooc2/work/list、/exam-ans/mooc2/exam/exam-list、/groupweb/course/topic/topicList、/coursedata/stu-datalist、/stat2-ans/study-data/index 的响应正文结构（只有 200 与 mime 记录）。
2. activelist、getPPTActiveInfo 的真实响应体（采集未保存正文，evidence/current-activities.json 为 []）。
3. 任一签到提交的真实回执样本（未提交过签到）。
4. 二维码 enc 的服务端生成规则与 TTL 实测值（只有 UP 的文字描述）。
5. activeSort 的真实取值分布（只用 C 级映射）。
6. cpi 的官方定义。
7. im.chaoxing.com/webim/me、detect.chaoxing.com/api/monitor 的响应结构。
8. robot-docs 的 appAuthToken 有效期与刷新机制。
9. 滑块 validate 的通过方式（文档明言“无解”）。
10. 2026-12-10 之后服务端的任何变更（采集日期见 RD:3）。

---

## 6. 统计口径

| 指标 | 值 | 出处 |
|---|---|---|
| 采集日 | 2026-12-10 | RD:3 |
| 会话侧响应 | 76 次，合并 29 组 | RD:21 |
| 公开门户响应 | 25 次（3 个页面样本） | RD:25-32；PCT |
| 课程数 | 20 门（38 个签到入口） | SP:17；AP:130 |
| 进行中签到 | 0（全部 status=2） | SP:30、97 |
| 活动端点实测 | 5 类：stucoursemiddle 302×38、studentcourse 200×30、getgrouptopic 200×30、studentsnotice 200×30、antispiderShowVerify.ac 202×8 | AET |
| 文档记载入口总数 | 40（5 登录/扫码、10 课程菜单、5 公开门户、4 学习内容、8 签到、4 拍照、3 第一方、1 官方失败） | AP:130 |
| 代码实际覆盖入口 | 13 个 URL/路径常量（passport2 3 条 + 登录页 1 条 + mooc2-ans 4 条 + mooc1 5 条 + i.chaoxing 1 条，含重复） | RS:25-36、185、818-825、908、980、1034、1486 |

---

## 7. 边界与未纳入范围

1. **未纳入同目录并发实测产物**：docs/chaoxing-research/live/ 下的 _crawl.py、_auth_crawl.py、_portal_api.py、_probe_risk*.py 与 index.json、portal_api_index.json、probe-risk*.json（生成时间 2026-12-10 13:11–13:14 UTC，含 Edge 浏览器 profile）属于同批研究中的实时取证，晚于本报告采信的资料，且可能仍在更新；本报告不引用其结论，未做交叉校验。需要最新线上状态时，以该目录与 docs/chaoxing-research/05-traffic-evidence-and-capture.md 为准。
2. **未发起任何线上请求**：本报告全程只读，未登录、未扫码、未提交签到，因此文中所有 A 级结论都来自仓库内既有快照，不等于 2026-12-10 之后的线上行为。
3. **兄弟报告分工**：02-rust-implementation-map.md 讲代码实现映射、05-traffic-evidence-and-capture.md 讲流量证据、07-course-and-content.md 讲课程与内容；本报告只负责“协议总表 + 矛盾 + 缺口 + 字段字典”，不复述实现细节。
4. **可复核性**：所有行号对应当前工作区文件状态；若源文件被修改，行号可能漂移，检索时优先用条目中给出的路径与字符串（如 /pptSign/stuSignajax）而非行号。

---

## 8. 生成信息

| 项 | 值 |
|---|---|
| 生成者 | docs-reader（coursehub-web 只读研究员） |
| 读取范围 | docs/chaoxing-site 全部 10 个文件 + analysis-temp 的 upstream-protocol.md、experience.md、webgo-plan.md、endpoints.py、sign-page-inventory.json + rust/coursehub/src 全量 22 文件中的相关项 |
| 写入文件 | docs/chaoxing-research/01-workspace-protocol-inventory.md（本文件，仅新建，未改动 rust/ 与 docs/ 既有文件） |
| 报告规模 | 450 行 / 约 41 KB（含本行，UTF-8） |