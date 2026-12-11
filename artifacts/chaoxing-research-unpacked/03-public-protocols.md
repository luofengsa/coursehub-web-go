# 超星/学习通公开协议复现资料 — 深度对齐报告

> 报告文件：docs/chaoxing-research/03-public-protocols.md
> 生成时间：2026-12-10　作者：只读研究员（web-scout）
> 证据等级：**A** = 本仓库实测记录；**B** = 公开项目源码/README 可引；**C** = 推断（明确标注）
> 本报告只写能给出源码位置或实测记录的内容。拿不到的一律写「未取得」。

## 0. 可达性与取证方法（先读这段，否则复现不了）

| 项 | 结论 | 等级 |
|---|---|---|
| GitHub 直连 | 本机不可用。github.com / raw.githubusercontent.com / api.github.com 全部 fetch 失败，modsearch 报 private or reserved target github.com -> 127.0.0.1 | A |
| gh-proxy.com / ghfast.top / raw.gitmirror.com / cdn.jsdelivr.net | 不可用 | A |
| **可用镜像** | ~~~https://gcore.jsdelivr.net/gh/{owner}/{repo}@master/{path}~~~ 与 ~~~https://testingcf.jsdelivr.net/gh/...~~~ 取 raw 文件；~~~https://data.jsdelivr.com/v1/packages/gh/{owner}/{repo}@master~~~ 取文件树 | A |
| exa_search | 不可用（管理员未配置 Exa 通道） | A |
| web_search | 质量极差（返回与查询无关站点），本报告未采用其任何结论 | A |

**因此：本报告所有 B 级条目的 URL 均为 jsdelivr 镜像地址，等价于 GitHub 原文。引用时给 仓库:路径 + 镜像 URL。若评审环境能直连 GitHub，把镜像前缀换成 raw.githubusercontent.com 前缀即可。**

关于「年份」列：jsdelivr 不返回提交时间，本机也无法访问 GitHub API 取 commit 时间。**除仓库文件头版权声明或 README 自述外，年份一律写「未取得」**，另给「接口世代证据」（例如是否使用 v2/apis 与 easemob），不臆造日期。

---

## 1. 端点矩阵

约定：★ = 本项目（coursehub-web）已有同名实现，见第 1.6 节；「世代」栏描述该仓库所处接口世代，不是发布日期。

### 1.1 登录 / 账号

| 功能 | 方法 | 完整 URL | 参数 | 返回 | 来源（仓库:文件） | 年份 / 等级 |
|---|---|---|---|---|---|---|
| 登录页（拿 cookie 前置） | GET | ~~~https://passport2.chaoxing.com/mlogin?fid=&newversion=true&refer=http%3A%2F%2Fi.chaoxing.com~~~ | 无 | HTML | cxOrz/chaoxing-signin:apps/server/src/configs/api.ts（LOGIN_PAGE.URL） | 未取得 / B |
| 登录★ | POST | ~~~https://passport2.chaoxing.com/fanyalogin~~~ | 见 2.1 字段全集（form-urlencoded） | JSON status/msg/url | cxOrz 同上（LOGIN）；lihe-he/xuexitong:cxsign/auth.py；aquamarine5/ChaoxingSignFaker:api/ChaoxingHttpClient.kt:159 | 未取得 / B |
| 登录（旧·明文口令） | POST | ~~~https://passport2-api.chaoxing.com/v11/loginregister~~~ | uname, code=明文密码 | cookie jar（含 UID） | yuban10703/chaoxingsign:chaoxingsign.py（CxSign.login）；clansty/superstar-checkin:requests/login.ts | 旧世代（仅 v11）/ B |
| 登录（另一入口，用途未取得） | GET | ~~~https://sso.chaoxing.com/apis/login/userLogin4Uname.do~~~ | 未在代码中体现 | — | aqua:api/ChaoxingHttpClient.kt:158 | 未取得 / B（**用途未取得**） |
| 登录（无 passport 前缀同域名） | POST | ~~~https://chaoxing.com/fanyalogin~~~ | 同 fanyalogin | 同上 | aqua 同上 :148 | 未取得 / B |
| 图形验证码 | GET | ~~~https://passport2.chaoxing.com/num/code?<毫秒时间戳>~~~ | 无 | 图片二进制 | eric-gitta-moore/chaoxing-sign-app:api/user.js（getLoginCode） | 未取得 / B |
| 账号信息（取真实姓名） | GET | ~~~https://passport2.chaoxing.com/mooc/accountManage~~~ | 无 | HTML | cxsign/endpoints.py（ACCOUNT_MANAGE）；cxOrz api.ts（ACCOUNTMANAGE） | 未取得 / B |

### 1.2 课程 / 活动

| 功能 | 方法 | 完整 URL | 参数 | 返回 | 来源 | 等级 |
|---|---|---|---|---|---|---|
| 课程列表★ | POST | ~~~https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata~~~ | courseType=1&courseFolderId=0&courseFolderSize=0 | HTML（div.course 块） | cxsign/endpoints.py（COURSE_LIST）；eric api/user.js（getCourse 用 mooc1-1 域名） | B |
| 课程列表（备用域名） | POST | ~~~https://mooc1-1.chaoxing.com/visit/courselistdata~~~ | 同上 | 同上 | cxOrz api.ts（COURSELIST） | B |
| 课程列表（JSON） | GET | ~~~https://mooc1-api.chaoxing.com/mycourse/backclazzdata~~~ | 无 | JSON channelList[] | cxsign/endpoints.py（BACK_CLAZZ_DATA）；cxOrz api.ts；yuban chaoxingsign.py（subject） | B |
| 进行中活动（当前世代） | GET | ~~~https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist~~~ | fid=0&courseId=&classId=&_=毫秒（cxOrz）；fid=0&showNotStartedActive=0（aqua）；cxsign 另有 showNotStartedActive=0/1 | JSON data.activeList[] | cxOrz:apps/server/src/functions/activity.ts（getActivity）；aqua:api/ChaoxingActivityHelper.kt:39；cxsign/activity.py | B |
| 进行中活动（旧世代） | GET | ~~~https://mobilelearn.chaoxing.com/ppt/activeAPI/taskactivelist~~~ | courseId, classId, uid | JSON activeList[]（activeType==2 且 status==1 即进行中签到） | yuban10703/chaoxingsign:chaoxingsign.py（taskactivelist） | 旧世代 / B |
| 活动详情★ | GET | ~~~https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo~~~ | activeId | JSON result/data | cxsign/endpoints.py（ACTIVE_INFO）、cxOrz activity.ts（getPPTActiveInfo）、clansty:requests/getCheckinDetail.ts | B |
| 签到详情（新，含风控开关） | GET | ~~~https://mobilelearn.chaoxing.com/newsign/signDetail~~~ | activeId | JSON data（ifNeedVCode, openCheckFaceFlag, ifopenAddress, numberCount, signInId, signOutId, signOutPublishTimeStamp, locationLatitude, locationLongitude, locationRange） | aqua:signer/ChaoxingSigner.kt:80（常量）+ :230-260（字段读取） | 2025-2026 世代 / B |

### 1.3 签到（详见第 3 节）

| 功能 | 方法 | 完整 URL | 参数 | 返回 | 来源 | 等级 |
|---|---|---|---|---|---|---|
| 预签（当前世代） | GET | ~~~https://mobilelearn.chaoxing.com/newsign/preSign~~~ | 见 3.2 | HTML/JS | cxsign/endpoints.py（PRE_SIGN）；cxOrz activity.ts（preSign）；clansty:requests/checkin.ts | B |
| 预签（新主机） | GET | ~~~https://data-xxt.aichaoxing.com/newsign/preSign~~~ | 同 preSign，另加 isTeacherViewOpen=0 | 同上 | aqua:signer/ChaoxingSigner.kt:62（常量）+ :133-143（参数） | 2025-2026 / B |
| 分析（取 code） | GET | ~~~https://mobilelearn.chaoxing.com/pptSign/analysis?vs=1&DB_STRATEGY=RANDOM~~~ | + aid=activeId | JS 片段，内含 code 赋值 | cxsign/presign.py；cxOrz activity.ts；aqua:ChaoxingSigner.kt:66,316 | B |
| 分析2（提交 code） | GET | ~~~https://mobilelearn.chaoxing.com/pptSign/analysis2?DB_STRATEGY=RANDOM~~~ | + code=32位hex | 纯文本 success | 同上 :68,332 | B |
| **签到提交（课程活动）** | GET（也可 POST form） | ~~~https://mobilelearn.chaoxing.com/pptSign/stuSignajax~~~ | 见 3.1 | 纯文本回执 | cxsign/endpoints.py（STU_SIGN_AJAX）；cxOrz api.ts（PPTSIGN，METHOD GET）；clansty:requests/checkin.ts；aqua:ChaoxingSigner.kt:84 | B |
| 签到提交（新版带风控字段） | GET | ~~~https://mobilelearn.chaoxing.com/pptSign/stuSignajax?&clientip=&appType=15&ifTiJiao=1&vpProbability=-1&vpStrategy=~~~ | 见 3.1 | 同上 | aqua:ChaoxingSigner.kt:82 | 2025-2026 / B |
| 签到提交（群聊/无课程） | GET 或 POST | ~~~https://mobilelearn.chaoxing.com/sign/stuSignajax~~~ | 见 3.3 | 同上 | cxsign/endpoints.py（CHAT_SIGN_AJAX）；cxOrz api.ts（CHAT_GROUP.SIGN，注释「也存在是 POST 的情况」） | B |
| 群聊预签 | GET | ~~~https://mobilelearn.chaoxing.com/sign/preStuSign~~~ | 见 3.3 | 文本 | cxsign/endpoints.py（CHAT_PRE_SIGN）；cxOrz activity.ts（preSign2）；aqua:ChaoxingSigner.kt:70,99-109 | B |
| 签到码校验（新路径） | GET | ~~~https://mobilelearn.chaoxing.com/widget/sign/pcStuSignController/checkSignCode~~~ | activeId, signCode | JSON result==1 表示码有效 | aqua:signer/ChaoxingPasswordSigner.kt（companion URL_CHECK_SIGN_CODE） | 2025-2026 / B |
| 签到码校验（旧路径，已 500） | GET | ~~~https://mobilelearn.chaoxing.com/pptSign/stu/checkSignCode~~~ | — | tengine 500 | cxsign/endpoints.py（CHECK_SIGN_CODE，CHECK_SIGN_CODE_WORKS=False）；本项目 docs/chaoxing-site/signin-protocol.md | A |
| 云盘 token（拍照用） | GET | ~~~https://pan-yz.chaoxing.com/api/token/uservalid~~~ | 无 | _token | cxsign/signer/photo.py；cxOrz api.ts（PANTOKEN） | B |
| 云盘文件列表 | POST | ~~~https://pan-yz.chaoxing.com/opt/listres~~~ | puid=0&shareid=0&parentId=&page=&size=&enc= | JSON list[]（取 name 为 0.jpg/0.png 的 objectId） | cxsign/signer/photo.py；cxOrz:functions/photo.ts | B |
| 云盘上传（拿 objectId） | POST multipart | ~~~https://pan-yz.chaoxing.com/upload?_from=mobilelearn&_token=<token>~~~ | form: puid=uid；file=1.jpg/1.png | JSON objectId / objectid | cxsign/signer/photo.py；cxOrz:functions/photo.ts；aqua:signer/ChaoxingPhotoSigner.kt（URL_CLOUD_UPLOAD） | B |
| 云盘根目录参数 | GET | ~~~https://pan-yz.chaoxing.com~~~ | 无 | HTML，正则取 enc 与 _rootdir | cxOrz:functions/photo.ts；cxsign/signer/photo.py | B |

### 1.4 风控 / 验证码 / 打点

| 功能 | 方法 | 完整 URL | 参数 | 返回 | 来源 | 等级 |
|---|---|---|---|---|---|---|
| 滑块验证码配置 | GET | ~~~https://captcha.chaoxing.com/captcha/get/conf?callback=cx_captcha_function~~~ | callback | JSONP | aqua:signer/ChaoxingSigner.kt:74 | 2025-2026 / B |
| 取验证图 | GET | ~~~https://captcha.chaoxing.com/captcha/get/verification/image~~~ | captchaId, type=slide, version=1.1.20, captchaKey, token, iv | 图片 | 同上 :78,660-669 | B |
| 验证结果校验 | GET | ~~~https://captcha.chaoxing.com/captcha/check/verification/result?callback=cx_captcha_function~~~ | captchaId, type, token, textClickArr, coordinate, runEnv=10, version, t, iv | JSONP | 同上 :76,510-519 | B |
| 学习行为打点 | GET | ~~~https://detect.chaoxing.com/api/monitor~~~ | 未在源码中展开 | — | cxsign/endpoints.py（MONITOR_HEARTBEAT，标 稳） | B |

### 1.5 IM（监听）

| 功能 | 方法 | 完整 URL | 参数 | 返回 | 来源 | 等级 |
|---|---|---|---|---|---|---|
| IM 身份（**已下线**） | GET | ~~~https://im.chaoxing.com/webim/me~~~ | 无 | HTML，取 #myToken | clansty:requests/getImToken.ts；cxOrz api.ts（WEBIM）；aqua:ChaoxingIMHelper.kt（URL_IM_ME，@Deprecated，见 issue #188） | 旧世代 / B |
| IM 群列表（已下线） | GET | ~~~https://im.chaoxing.com/webim/message/list/getMessageList~~~ | — | — | aqua:ChaoxingIMHelper.kt（URL_IM_GROUPS，@Deprecated） | 旧 / B |
| **IM token（当前）** | GET | ~~~https://a1-vip6.easemob.com/cx-dev/cxstudy/token~~~ | Authorization: Bearer | JSON | aqua:ChaoxingIMHelper.kt（URL_EASEMOB_IM_TOKEN） | 2026 / B |
| **IM 已加入群** | GET | ~~~https://a1-vip6.easemob.com/cx-dev/cxstudy/users/<username>/joined_chatgroups?detail=true&version=v3&pagenum=1&pagesize=200~~~ | UA: Easemob-SDK(Android) 4.9.0.1 | JSON data[]（name/id/description.courseInfo） | aqua:ChaoxingIMHelper.kt（URL_EASEMOB_IM_JOINED_GROUPS + :120-146） | 2026 / B |
| 消息漫游 | GET | ~~~https://a1-vip6.easecdn.com/cx-dev/cxstudy/users/<username>/messageroaming~~~ | 未在代码中展开 | — | aqua:ChaoxingIMHelper.kt（URL_MESSAGE_ROAMING） | 2026 / B |
| XMPP/WebSocket 长连 | WS | ~~~wss://im-api-vip6-v2.easecdn.com/ws~~~ | appkey cx-dev#cxstudy，Host easemob.com，heartBeatWait 2000，autoReconnectNumMax=Infinity | 事件回调 onTextMessage 等 | clansty:providers/easemob.ts（WebIM.config 块）；SDK 为 Easemob-chat-3.6.3 | 旧世代 / B |
| IM 配置解密密钥 | — | — | DES key SL2(M/eD（DES/ECB/PKCS5Padding） | — | aqua:ChaoxingIMHelper.kt（IM_ENCRYPTED_KEY + desDecrypt） | 2026 / B |

### 1.6 本项目（coursehub-web）已有的相关端点（A 级）

| 功能 | 位置 | 说明 |
|---|---|---|
| PASS_HOST / fanyalogin / mlogin | rust/coursehub/src/platform/chaoxing.rs:25, 181, 185 | 与 cxsign / cxOrz 一致 |
| 课程列表 + referer | rust/coursehub/src/platform/chaoxing.rs:27-31 | LIST/INTERACTION/STUDENT/CARDS 四常量 |
| 视频/音频 ananas | 同上 :34, 36, 818, 825, 908, 980, 1034 | 公开仓库均未覆盖此节（差异化能力） |
| 二维码登录 | 同上 :1462, 1486, 1516 + crate::platform::qrlogin（create_session 1371 / poll_session 1384,1390 / set_state 1395） | **公开仓库无对应实现，见 2.3** |

---

## 2. 登录、密码加密、二维码

### 2.1 fanyalogin 字段全集（B，cxsign/auth.py）

~~~
fid=-1
uname=<账号>
password=<aes_encrypt(明文) 或 des_encrypt(明文)>
refer=https%3A%2F%2Fi.chaoxing.com
t=true
forbidotherlogin=0
validate=
doubleFactorLogin=0
independentId=0
~~~

请求头：Content-Type: application/x-www-form-urlencoded、X-Requested-With: XMLHttpRequest、Origin/Referer = passport2。
成功判据（cxsign 实现）：cookie 中出现 _uid 或 UID；否则 status=false。

对照实现差异：
- cxOrz 的登录函数在 apps/server/src/functions/user.ts（**本次未取到该文件正文，参数细节未取得**），其 api.ts 只声明 LOGIN.URL 与 METHOD=POST。
- yuban / clansty 走 v11/loginregister，**明文口令**，无加密（B）。
- eric 走 fanyalogin，但密码用 **DES**（api/user.js：transferKey = u2oh6Vu^HWe40fj，字段 fid:-1, uname, password, refer, t:"true"）。

### 2.2 密码加密（B）

| 算法 | 参数 | 输出形态 | 源码 |
|---|---|---|---|
| AES-128-CBC | key == iv == u2oh6Vu^HWe4_AES，PKCS7 | base64 | lihe-he/xuexitong:cxsign/crypto.py；同仓 auth.py 首选 |
| DES-ECB | key = u2oh6Vu^HWe40fj，PKCS7 | 大写 hex | cxsign/crypto.py（DES 退路）；eric:api/user.js（encryptByDES，key 同值） |

cxsign 的策略：先 AES 提交，若 status=false 再 DES 重试一次（B，cxsign/auth.py）。两家独立项目给出**同一个 DES 密钥**，交叉印证可信度较高。

### 2.3 二维码：必须区分「登录二维码」与「签到二维码」

**本次调研最重要的概念澄清。**

1) **登录二维码（qrlogin）**：公开的 8 个仓库**全部未实现**。它们要么用账密登录，要么要求用户手工贴 cookie。本项目 rust/coursehub/src/platform/chaoxing.rs:1462, 1486, 1516 + rust/coursehub/src/platform/qrlogin.rs 是**独有实现**（A 级）。
   - 链路：GET https://i.chaoxing.com/ 取二维码页 → 组 enc/uuid（doubleFactorLogin=0&forbidotherlogin=0，:1462）→ 轮询 qrlogin::poll_session（1384/1390）→ 成功 set_state（1395），图片落 state_dir/qrcode_cx.png（1419）→ 刷新用 PASS_HOST + /refreshQRCode（1516）。
   - 公开侧对应物（cxsign/auth.py 的 validate / whoami）只做「登录态是否有效」，不做扫码轮询。**「qrlogin 轮询的公开实现」= 未取得。**

2) **签到二维码（enc）**：公开资料充分，但它是**老师屏幕上那张图里的 enc**，不是登录凭证。
   - 二维码原文格式（B，aqua:signer/ChaoxingQRCodeSigner.kt）：以 SIGNIN: 前缀开头，后续 key=value 串；用 substringBefore("-") 截断（说明尾部可能还有附加段），解析出 enc 或 code（键名为 code 或单字母 c）。
   - enc 字符集与长度：cxsign/README 描述为「28 位字母数字」；cxsign/signer/qrcode.py 的 extract_enc 从文本切 enc= 起到 & / # / 空格（B）。
   - **enc 无法从服务端凭空取得**：本项目 2026-11 逐条探测 12 条猜测路径（/pptSign/getQrCode、/pptSign/stu/getEnc、/newsign/getEnc、/v2/apis/active/getQRCode 等）全部 tengine 500（A 级，docs/chaoxing-site/signin-protocol.md）；cxsign/endpoints.py 用叉号标记同类结论。**两个独立来源得到同一否定结论。**
   - **时效**：cxsign 默认 enc_ttl=120 秒复用（B，cxsign/config.py），README 称老师图约 30 秒轮换；本项目实测「过期后返回 签到失败，请重新扫描」（A）。**精确服务端 TTL 未取得。**
   - enc **跨账号共享**：本项目实测同一 enc 可被多人提交（A）；cxsign 的 enc 缓存（一次捕获多账号复用）是同一结论的工程实现（B）。
   - 解码方式三家不同：clansty 用腾讯云 OCR（utils/decodeQrCode.ts，QrcodeOCR 取 CodeResults[0].Url）；cxsign 用本地 opencv QRCodeDetector（cxsign/qrdecode.py，13~14ms）；aqua 用 Google ML Kit Barcode（parseQRCode(qrcode: Barcode)）。

---

## 3. 六类签到：完整参数与差异

### 3.1 课程活动签到（pptSign/stuSignajax）

公共参数（三家一致，B）：

~~~
activeId=<活动 id>
uid=<_uid>
clientip=          （空串，不是真实 IP）
useragent=         （部分实现省略）
latitude=-1        （非位置签到固定 -1）
longitude=-1
appType=15
fid=<学校/租户 fid，语义见 3.5>
name=<真实姓名，URL 编码>
~~~

| 类型 | otherId 判定 | 额外参数 | 方法差异 | 来源 |
|---|---|---|---|---|
| 普通签到 | otherId==0 且 ifphoto!=1 | 无 | GET | cxsign/signer/general.py；cxOrz api.ts |
| 手势签到 | otherId==3 | 无（不提交手势图案） | GET | 同上；aqua:ChaoxingSignHelper.kt 的 signIconMap 亦只按类型路由 |
| 位置签到 | otherId==4 | address=<文本>&latitude=<真实>&longitude=<真实>&ifTiJiao=1 | GET（课程版）/ POST form（群聊版） | cxOrz:functions/location.ts；cxsign/signer/location.py（先 float 抖动再 update） |
| 拍照签到 | otherId==0 且 ifphoto==1 | objectId=<云盘 objectId> | GET | cxOrz:functions/photo.ts；cxsign/signer/photo.py；aqua:ChaoxingPhotoSigner.kt |
| 二维码签到 | otherId==2 | enc=<enc>；cxOrz 另附 location=<JSON> 并强制 latitude=-1&longitude=-1；aqua 另有 enc2 | GET | cxOrz:functions/qrcode.ts；cxsign/signer/qrcode.py；aqua:ChaoxingSigner.kt:387-391（enc2） |
| 签到码签到 | otherId==5 | signCode=<数字码> | 先 GET checkSignCode 校验，再 stuSignajax | cxsign/signer/general.py（有 sign_code 时加 signCode）；aqua:signer/ChaoxingPasswordSigner.kt |

补充事实（B）：
- otherId 映射：{0:普通, 2:二维码, 3:手势, 4:位置, 5:签到码}；otherId==0 时若 ifphoto==1 → 拍照；未命中回退 activeSort，{5:人脸, 6:二维码, 7:二维码, 8:二维码, 9:签到码}（cxsign/activity.py）。
- 活动筛选：status==1 且 0<=otherId<=5（cxsign / cxOrz）；aqua 另用 type==2 或 type==74 判定是否签到类活动（api/ChaoxingActivityHelper.kt:64,149）。
- fid 取值三家不同：clansty 硬编码 200（utils/genCheckinParams.ts）、cxOrz 由上下文取、cxsign 由 session 取、aqua 用 client.puid。**fid 真实语义未取得。**
- 坐标系统：BD-09（百度）。依据：cxsign/README「坐标必须 BD-09」+ 失败回执「距离签到位置 N 米」；本项目同结论（A）。cxsign 默认 8 米随机抖动（config.location_jitter_m=8.0）。

### 3.2 preSign → analysis → analysis2 的确切字段与 code 提取

**preSign 参数（两版）**

| 实现 | 参数串 | 来源 |
|---|---|---|
| cxsign | courseId, classId, activePrimaryId, general=1, sys=1, ls=1, appType=15, tid=（空串）, uid, ut=s | cxsign/presign.py |
| cxOrz | courseId, classId, activePrimaryId, general=1, sys=1, ls=1, appType=15, tid=, uid=<_uid>, ut=s（拼在 URL 里，源码有双与号 + tid= 的痕迹） | apps/server/src/functions/activity.ts（preSign） |
| aqua | courseId, classId, activePrimaryId, general=1, sys=1, ls=1, appType=15, uid=<puid>, **isTeacherViewOpen=0**（**无 tid、无 ut**），主机 data-xxt.aichaoxing.com | signer/ChaoxingSigner.kt:133-143 |

**analysis**：?vs=1&DB_STRATEGY=RANDOM&aid=<activeId>（cxsign/cxOrz）；aqua 把 vs=1&DB_STRATEGY=RANDOM 放进常量 URL，实际只额外加 aid（:66, :315-316）。

**code 提取（三种实现，正则不同，容易踩坑）**

| 实现 | 写法 | 差异点 |
|---|---|---|
| cxsign | 正则 code 后允许空白、等号、可选加号，再取 [0-9A-Za-z]+ | 容许空白与可选加号；字符集含大小写+数字 |
| cxOrz | 先 indexOf("code=加引号加号") 再 +8，截到下一个单引号 | 硬编码偏移，格式一变就错 |
| aqua | 正则只接受小写 hex [a-f0-9]+ | **只接受小写 hex**，遇大写解析失败 |

**analysis2**：?DB_STRATEGY=RANDOM&code=<code>，返回纯文本 success（三家一致）。

**时序约束**：analysis2 之后 sleep 500ms 再提交（cxsign 的 _SUBMIT_DELAY=0.5；cxOrz 显式 setTimeout 500ms）。cxsign 设计原则：链上任一步失败不阻断签到（B）。

### 3.3 群聊签到（无课程活动，sign/stuSignajax）

**preStuSign 参数**（B）：
~~~
activeId, code=（空串）, uid, courseId=null, classId=0, general=0,
chatId=<群 id>, appType=0, tid=<tuid 或 "null">, atype=null, sys=0
~~~
（cxsign/chat.py；cxOrz activity.ts preSign2；aqua:ChaoxingSigner.kt:99-109 用 tid="null"）

**stuSignajax（群聊版）参数**：activeId, uid, clientip=, latitude, longitude, fid=**0**；有 address 时加 address + ifTiJiao=1 并改 **POST form**；有 objectId 时加 objectId（cxsign/chat.py；cxOrz functions/location.ts 的 LocationSign_2 / photo.ts 的 PhotoSign_2）。

### 3.4 两个「隐藏类型」：人脸与签退（只在一家出现，B）

aqua 是唯一给出人脸/签退细节的仓库：
- 人脸：currentFaceId=<objectId>&ifCFP=0&courseId=...&faceEnc=...&faceCode=...&faceFailConfirmed=0；faceEnc/faceCode 由 ChaoxingFaceHelper.checkFaceResultAndGetEnc 用 faceImageObjectId + activeId + preSignUrl 换取（signer/ChaoxingSigner.kt:401-420）。
- 开关位：ifNeedVCode==1 需滑块、openCheckFaceFlag==1 需人脸、ifopenAddress==1 需位置（:250-260）。
- 签退字段：signInId / signOutId / signOutPublishTimeStamp（:230-248；NO_SIGN_OFF_EVENT 表示无签退事件）。**签退提交接口未取得。**

### 3.5 本项目的 otherId 实测（A）

docs/chaoxing-site/signin-protocol.md：38 个入口 / 20 门课 activelist 全 200；otherId 0=普通/签退、2=二维码、3=手势、4=位置/上下课、5=签到码、null=非签到；抓取时所有签到 status 均为 2（已结束）。与公开源码的映射表一致（B 印证 A）。

---

## 4. 风控、限流、未登录的响应特征

| 现象 | 判定方式 | 来源 | 等级 |
|---|---|---|---|
| 302 到 passport2 | Location 含 passport2 / /mlogin / /wlogin / mobileerror，或 URL 解码后含「登录」 | cxsign/net.py（_logged_out_location，follow_redirects=False） | B |
| 200 + result:0 + 「未登录或其他」 | getPPTActiveInfo 未登录 | cxsign/net.py；本项目实测 | A+B |
| 200 + 「请先登录再进行签到」 | pptSign/stuSignajax 未登录 | cxsign/endpoints.py | B |
| 200 + 「用户未登录」 | sign/preStuSign 未登录 | cxsign/endpoints.py | B |
| 200 + 「未登陆或其他」 | sign/stuSignajax 未登录 | cxsign/endpoints.py | B |
| 302 到 passport2/wlogin | im.chaoxing.com/webim/me 未登录 | cxsign/endpoints.py | B |
| code:-4「你没有权限」 | pan-yz 云盘 token 未登录 | cxsign/endpoints.py | B |
| **data == null** | 视为「请求过频」 | cxOrz activity.ts（日志「请求似乎有些频繁，获取数据为空!」返回 Too Frequent）；cxsign/net.py | B |
| **空响应体** | 抛 TooFrequent「接口返回空响应」 | cxsign/net.py | B |
| 反爬提示页 | 课程主页被切到 /antispiderShowVerify.ac（标题「提示页面」） | 本项目实测 | A |
| 滑块验证码 | captcha.chaoxing.com 三端点 + stuSignajax 的 validate 参数 | aqua（B） | B |
| 要求补 enc | 回执 fail-need-qrcode | cxsign/signer/base.py；aqua:ChaoxingSigner.kt:428-430 | B |
| 已签到 | 回执「您已经签到过了」 | cxsign/signer/base.py | B |
| 迟到/已结束 | 回执「下次早点哦」；或 success2 | aqua:ChaoxingSigner.kt:212, :426-427 | B |
| 位置越界 | 回执「距离签到位置 N 米」 | cxsign/README + signer/location.py | B+A |
| 不在班级 | 异常「此用户不在班级」 | aqua:ChaoxingSigner.kt:163-164 | B |
| 人脸拦截 | 回执以 [face] 前缀开头 | aqua:ChaoxingSigner.kt:424-425 | B |
| 登录态硬门槛 vc3 | 无 vc3 时：activelist 302、getPPTActiveInfo result:0、pan token code:-4、i.chaoxing.com/base 302；vc3 为 HttpOnly | 本项目实测 | A |
| 限流退避（工程值，非服务端） | global_rate=8.0、global_burst=16、backoff_base=30、backoff_max=600、min_interval=0.4 | cxsign/config.py | B |

**成功回执**：success 与 success2（cxsign/config.py SUCCESS_TOKENS；clansty/requests/checkin.ts 返回原文；cxOrz 判 success）。注意：success2 在 aqua 被解释为「迟到/已结束」，与 cxsign 的「成功字面量」**语义相反** —— 该歧义**未取得权威解释（C）**。

---

## 5. 各仓库实现差异对照

| 维度 | lihe-he/xuexitong (cxsign) | cxOrz/chaoxing-signin | yuban10703/chaoxingsign | clansty/superstar-checkin | aquamarine5/ChaoxingSignFaker | coursehub-web |
|---|---|---|---|---|---|---|
| 语言/形态 | Python 库+CLI | TS monorepo（server/web/mobile） | Python 单文件 | TS + 环信 SDK | Android Kotlin + Compose | Rust + Web |
| 登录 | fanyalogin，AES 后退回 DES | fanyalogin（user.ts 未取得） | v11/loginregister 明文 | v11/loginregister 明文 | 三入口：chaoxing.com/fanyalogin、passport2/fanyalogin、sso userLogin4Uname.do | fanyalogin ★ |
| 签到提交方法 | **GET**（base.submit 默认；POST 仅带 data/位置） | **GET**（api.ts METHOD GET） | **POST**（form data） | **GET**（axios.get + params） | GET（OkHttp 拼 query） | 未实现 |
| 活动列表 | v2/apis/active/student/activelist | 同 | **ppt/activeAPI/taskactivelist（旧）** | 无（getActivitiesPC.ts 为空文件） | v2/apis + type 2/74 | 未实现 |
| uid 来源 | session.uid（来自 _uid） | cookies._uid | cook 的 UID | account.uid（UID 转 int） | client.puid | — |
| tid 处理 | preSign 带 tid=（空串） | preSign 带 tid=（空串） | 无 | 无 | preSign **无 tid**；群聊 tid="null" | — |
| fid | session 取 | 上下文取 | 无 | **硬编码 200** | client.puid 当 fid | — |
| preSign 主机 | mobilelearn | mobilelearn | 无 preSign | mobilelearn | **data-xxt.aichaoxing.com** + toOriginSignHost() | 未实现 |
| enc 解码 | 本地 opencv | 腾讯云 OCR（tencent.qrcode.ts，未逐行核对） | 无 | 腾讯云 OCR（QrcodeOCR） | ML Kit Barcode | 未实现 |
| IM 监听 | **不做**（monitor.py 明说不走 WebSocket，改轮询 15~25s） | **无**（functions 目录只有 activity/cq/general/location/photo/qrcode/tencent.qrcode/user；monitor.ts 不存在，jsdelivr 404） | 不涉及 | **做**：Easemob-chat-3.6.3 + onTextMessage | **做**：easemob token + joined_chatgroups + messageroaming | 未实现 |
| 多账号去重 | SQLite sign_logs + 内存 set | 未见 | activates 列表 | 数据库 | DataStore | — |
| 重试策略 | retries=1（不重试，保 enc 时效） | 未见 | 无 | 随机延迟 20~35 秒再签 | 未见 | — |
| UA | Android 13 Pixel 7 wv Chrome/129 Mobile | PC UA | Windows Chrome/74 | PC/MOBILE 两套 | Easemob-SDK(Android) 4.9.0.1（仅 IM） | — |

**只取得 README、源码未逐文件核对（避免过度断言）**：
- CofbroTeam/Doraemon：README 为安卓「学习通智能签到助手」，含登录/课程列表/签到列表/定位签到页截图；源码主体 Android（307 个文件中仅 wait.json、README 命中文本筛选），**接口细节未取得**。
- AneryCoft/course_helper：README 列出「签到（五种任意设置，含验证码、人脸识别）」「群聊签到（查看参与列表）」「IM 协议」「选人/主题讨论/评分/投票/问卷/随堂练习」；**作业一项是未勾选的空框**。源码为 Flutter，**本次未逐文件核对**。
- eric-gitta-moore/chaoxing-sign-app：uni-app 前端，已核对 api/user.js（登录/课程/验证码），**签到与扫码登录实现未取得**。

---

## 6. 与本项目功能的对齐结论

### 6.1 已有且与公开侧一致的（A+B 双证）
- fanyalogin 登录、courselistdata 课程列表、getPPTActiveInfo、activelist —— 端点/方法/参数与 cxsign、cxOrz 完全一致（rust/coursehub/src/platform/chaoxing.rs:181, 27, 30）。
- 登录态判定与 cookie 依赖（_uid/UID/fid/_d/vc3）。

### 6.2 本项目独有、公开侧无对照
- **二维码登录（qrlogin）**：8 个仓库零实现，本项目为唯一来源（A）。
- **ananas 视频/文档/阅读进度**（chaoxing.rs:818, 825, 908, 980, 1034）：公开仓库全未涉及。

### 6.3 本项目缺失、公开侧已成熟（可直接照抄协议层）
1. **签到全套**：参数表见 3.1–3.3；建议以 cxsign 的 presign.py + signer/base.py 为蓝本（结构最清晰，自带未登录/回执判定）。
2. **IM 监听**：**必须用新通道** —— im.chaoxing.com 已下线（aqua 显式 @Deprecated 并指向 issue #188），新通道 easemob：token a1-vip6.easemob.com/cx-dev/cxstudy/token + joined_chatgroups + messageroaming + WS im-api-vip6-v2.easecdn.com/ws（appkey cx-dev#cxstudy）。clansty 的老实现（im.chaoxing.com/webim/me + Easemob-chat-3.6.3）**今天不可用**，只能作消息结构参考：ext.attachment.attachmentType==15 即签到消息；取 ext.attachment.att_chat_course.aid / atype / courseInfo.courseid，atype 0 需再用 pcUrl/url/logo(qd3.png)/title 是否含 sign/checkin/签到 判定（handlers/handleEasemobMessage.ts:44-93）。
3. **作业**：**公开仓库普遍未覆盖**。AneryCoft README 把作业列为未实现；其余仓库无作业模块。本项目 docs/chaoxing-site/README.md 记录的 https://mooc1.chaoxing.com/mooc2/work/list 是唯一线索（A 级，仅菜单路径；**列表/详情/提交接口未取得**）。
4. **验证码/滑块**：只有 aqua 给出 captcha.chaoxing.com 三端点与 8 个参数。

### 6.4 工程结论（均有来源）
- 签到对**时序**敏感：preSign→analysis→analysis2 与提交间隔约 500ms；提交**不要重试**（cxsign retries=1，明确「重试会把有效 enc 拖到过期」）。
- 编码细节：cxOrz 的 qrcode.ts 用 encodeURI(urlParams)（整串编码，非 encodeURIComponent），位置 JSON 内联在 query —— 可直接跑，但脆弱（B）。
- 位置签到坐标必须 BD-09，否则回执只有「距离 N 米」，无法区分是坐标系错还是抖动不够（A+B）。

---

## 7. 未取得清单（明确留白，不编造）

1. cxOrz 登录实现细节（apps/server/src/functions/user.ts 正文）。
2. cxOrz 的 IM 监听实现 —— functions 目录中不存在 monitor.ts（jsdelivr 明确 404）；该仓库无 IM 监听。
3. 签退（signInId/signOutId）的**提交**接口与方法。
4. 「作业」的任何接口。
5. 登录二维码（qrlogin）的公开实现。
6. enc 的服务端 TTL 常量（只有工程值 120s）。
7. fid 的真实语义。
8. success2 的确切语义（成功 vs 迟到/已结束）—— 两家矛盾。
9. CofbroTeam/Doraemon 与 AneryCoft/course_helper 的源码级接口（仅 README）。
10. 各仓库 commit 时间/发布年份（jsdelivr 不返回时间，GitHub API 不可达）。唯一年份线索：aqua 文件头 Copyright 2025-2026；cxsign README 自述 2026-11 实测。

---

## 8. 引用索引（镜像 URL）

- cxsign endpoints: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/endpoints.py
- cxsign presign: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/presign.py
- cxsign auth: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/auth.py
- cxsign crypto: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/crypto.py
- cxsign activity: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/activity.py
- cxsign chat: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/chat.py
- cxsign monitor: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/monitor.py
- cxsign qrdecode: https://gcore.jsdelivr.net/gh/lihe-he/xuexitong@master/cxsign/qrdecode.py
- cxOrz api.ts: https://gcore.jsdelivr.net/gh/cxOrz/chaoxing-signin@master/apps/server/src/configs/api.ts
- cxOrz activity.ts: https://gcore.jsdelivr.net/gh/cxOrz/chaoxing-signin@master/apps/server/src/functions/activity.ts
- cxOrz qrcode.ts: https://gcore.jsdelivr.net/gh/cxOrz/chaoxing-signin@master/apps/server/src/functions/qrcode.ts
- cxOrz photo.ts: https://gcore.jsdelivr.net/gh/cxOrz/chaoxing-signin@master/apps/server/src/functions/photo.ts
- cxOrz location.ts: https://gcore.jsdelivr.net/gh/cxOrz/chaoxing-signin@master/apps/server/src/functions/location.ts
- yuban: https://gcore.jsdelivr.net/gh/yuban10703/chaoxingsign@master/chaoxingsign.py
- clansty easemob: https://gcore.jsdelivr.net/gh/clansty/superstar-checkin@master/providers/easemob.ts
- clansty IM 处理: https://gcore.jsdelivr.net/gh/clansty/superstar-checkin@master/handlers/handleEasemobMessage.ts
- clansty 参数: https://gcore.jsdelivr.net/gh/clansty/superstar-checkin@master/utils/genCheckinParams.ts
- clansty checkin: https://gcore.jsdelivr.net/gh/clansty/superstar-checkin@master/requests/checkin.ts
- aqua Signer 基类: https://gcore.jsdelivr.net/gh/aquamarine5/ChaoxingSignFaker@master/app/src/main/java/org/aquamarine5/brainspark/chaoxingsignfaker/signer/ChaoxingSigner.kt
- aqua PasswordSigner: https://gcore.jsdelivr.net/gh/aquamarine5/ChaoxingSignFaker@master/app/src/main/java/org/aquamarine5/brainspark/chaoxingsignfaker/signer/ChaoxingPasswordSigner.kt
- aqua IMHelper: https://gcore.jsdelivr.net/gh/aquamarine5/ChaoxingSignFaker@master/app/src/main/java/org/aquamarine5/brainspark/chaoxingsignfaker/api/ChaoxingIMHelper.kt
- aqua ActivityHelper: https://gcore.jsdelivr.net/gh/aquamarine5/ChaoxingSignFaker@master/app/src/main/java/org/aquamarine5/brainspark/chaoxingsignfaker/api/ChaoxingActivityHelper.kt
- eric user.js: https://gcore.jsdelivr.net/gh/eric-gitta-moore/chaoxing-sign-app@master/api/user.js
