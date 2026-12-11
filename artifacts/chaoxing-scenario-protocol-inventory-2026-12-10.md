# 学习通场景协议抓取结果（登录 / 刷课 / 上报 / 签到）

抓取日期：2026-12-10。目标：用户要的是“各种如登录、刷课、上报的这类协议”，不是官网的通用《用户协议》。

## 已核实的官网法律协议（不是刷课/上报协议）

- 来源：https://homewh.chaoxing.com/html/agree/userAgreement.html
- HTTP 200、`text/html; charset=utf-8`、title `学习通《用户协议》`。
- 内容只覆盖用户注册、服务内容、权利义务、用户信息、知识产权、免责、争议解决。
- 页面未发现隐私政策/其他协议版本链接；猜测路径 `/html/agree/privacy.html`、`/html/agree/privacyAgreement.html`、`/html/agree/` 均返回 404；`robots.txt`、`sitemap.xml` 均返回 404；页面无 iframe。
- 结论：学习通官网公开页面没有把“登录、刷课、上报、签到”的 HTTP 请求协议作为法律协议发布。这类协议来自公开源码、抓包笔记和本项目本地维护文档，不能冒充官网发布的协议。

## 场景协议清单（本地文档 + 公开资料盘点）

本工作区已有两份核心盘点（均已在本机核实存在）：

- `D:\Docker\git clone\coursehub-web-go\docs\chaoxing-protocols\00-学习通协议总档.md`：较长的一手/源码混合总档，含认证体系全景、视频上报签名、风控字段、实现现状。
- `D:\Docker\git clone\coursehub-web-go\docs\chaoxing-protocols\01-public-api-inventory.md`：公开网络协议/接口清单，含约 100 条接口，来源为 GitHub 开源项目与抓包笔记（S1–S12），标注为 untrusted 事实资料。
- `D:\Docker\git clone\coursehub-web-go\docs\PROTOCOLS.md`：已确认协议（本地存档），来源为参考项目源码 + 本机实测 + 记忆结论；重点记录登录、课程、刷课上报、答题。

### 1. 登录协议（账号密码 / 二维码）

| 场景 | 方法 URL | 关键参数/判定 | 证据等级/来源 |
|---|---|---|---|
| 账密登录 | `POST https://passport2.chaoxing.com/fanyalogin` | `fid=-1`、`uname=<AES(username)>`、`password=<AES(password)>`、`refer=https%3A%2F%2Fi.chaoxing.com`、`t=true`、`forbidotherlogin=0`；AES-128-CBC key=iv=`u2oh6Vu^HWe4_AES`；`status==true` 成功 | 一手官方 JS + 代码 + 多源：`00-学习通协议总档.md` §1.1、`01-public-api-inventory.md` 1.1、`docs/PROTOCOLS.md` §1.1、`internal/platform/chaoxing.go` LoginPassword |
| 二维码登录 | `GET https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com` → `GET /createqr?uuid=<uuid>&fid=-1` → `POST /getauthstatus/v2`（每 3s，最多 50 次） | 从登录页提取 hidden `uuid/enc`；`type=4` 已扫待确认、`type=6` 取消后重载重取、`type=7` 出错刷新二维码 | 一手官方页面 + 代码：`00-学习通协议总档.md` §1.5、`01-public-api-inventory.md` 1.4–1.6、`internal/platform/chaoxing.go` runCXQR |
| 登录态校验 | `POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` | 响应不含 `passport2/login` 即有效；cookie：`_uid/UID/JSESSIONID/fid/vc3` 等 | 代码 + KB：`01-public-api-inventory.md` 1.13、`docs/PROTOCOLS.md` |

补充登录分支（外部公开资料，非本项目已实现）：`v8.chaoxing.com/users/dologinV2/<vPath>`（明文密码，vPath 每次页面下发）、`/fanyaloginbycode`（手机/邮箱验证码，AES 验证码）、`/unitlogin`（机构账号）、`/oauth2/*`（第三方）、`/v11/*`（双因子/弱口令改密）、`passport2-api/v11/loginregister`（App 备用）。证据在 `00-学习通协议总档.md` §1.2–1.6、`01-public-api-inventory.md` §1。

### 2. 刷课 / 课程任务点协议

课程和章节链路：

| 场景 | 方法 URL | 用途 | 证据 |
|---|---|---|---|
| 课程列表 | `POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` | 登录态校验、课程列表；Referer 需 `.../visit/interaction?moocDomain=...` | `00-学习通协议总档.md` §2、`01-public-api-inventory.md` 2.1 |
| 课程文件夹 | `GET https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction` | 解析 `li[fileid]` | `00-学习通协议总档.md` §2、`01-public-api-inventory.md` 2.3 |
| 章节列表 | `GET https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse?courseid&clazzid&cpi&ut=s` | 章节树 | `00-学习通协议总档.md` §2、`01-public-api-inventory.md` 2.9 |
| 任务卡 | `GET https://mooc1.chaoxing.com/mooc-ans/knowledge/cards?clazzid&courseid&knowledgeid&ut=s&cpi&...` | 正则 `mArg={...};` 取 job_info；`attachments[]` 取任务点 | `00-学习通协议总档.md` §2、`01-public-api-inventory.md` 2.10 |
| 空页面 | `GET https://mooc1.chaoxing.com/mooc-ans/mycourse/studentstudyAjax?courseId&clazzid&chapterId&cpi...` | 章节访问/学习次数轮询 | `00-学习通协议总档.md` §3.5、`01-public-api-inventory.md` 2.11 |

任务点类型：视频/音频、文档、阅读、直播、章节检测/作业、空页面。项目当前实现视频/音频进度上报、document/readv2、空页面访问、简化章节检测提交；直播有 `live.go`（liveinfo/saveTimePc），但关系/完成上报接口尚待核实。

### 3. 上报协议（核心：视频/音频进度）

| 场景 | 方法 URL | 关键参数/判定 | 证据 |
|---|---|---|---|
| 取媒体元数据 | `GET https://mooc1.chaoxing.com/ananas/status/<objectid>?k=<fid>&flag=normal&ro=0` | 返回 `dtoken/duration/crc/key/playTime/cdn[]` 等；项目使用 `dtoken/duration` | `00-学习通协议总档.md` §3.1、`01-public-api-inventory.md` 3.1、`docs/PROTOCOLS.md` §3 |
| 进度上报 | `GET https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/<cpi>/<dtoken>` | `clazzId, playingTime, duration, objectId, otherInfo, courseId, jobid, clipTime, userid, isdrag(4首次探测/3循环), view=pc, dtype=Video|Audio, enc, rt, _t`；限速约 2s；`200` 且 `isPassed==true` 为完成 | `00-学习通协议总档.md` §3.2、`docs/PROTOCOLS.md` §3、`01-public-api-inventory.md` 3.2 |
| 签名 enc | `md5([clazzId][userid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][clipTime])` | 每次按当前 playingTime 重算；`clipTime=<start>_<end>`，默认 `0_<duration>` | `00-学习通协议总档.md` §3.2、§5；`docs/DEVELOPMENT.md` §6 |
| 播放循环 | 首次探测一次 `playingTime=duration,isdrag=4`；未通过则每 30–90s 或到结尾上报 `isdrag=3`；403 时刷新会话/dtoken；Video 失败回退 Audio | 项目实现在 `internal/platform/chaoxing.go` | `00-学习通协议总档.md` §3.3、`docs/PROTOCOLS.md` §3 |
| 风控/能力位 | `getvideohotdata`、`keeper/api/receive-studylog`、`videoFaceCaptureEnc/randomCaptureTime/firstPlayFace/isShowFaceCollection/silentFaceCollect/attDuration/attDurationEnc/supportHeartbeat` | 项目仅部分解析/透传，能力探测未接 | `00-学习通协议总档.md` §3.4、§5 |

文档任务：`GET https://mooc1.chaoxing.com/ananas/job/document?jobid&knowledgeid&courseid&clazzid&jtoken&_dc`（需 pdf 模块 Referer）。
阅读任务：`GET https://mooc1.chaoxing.com/ananas/job/readv2?jobid&knowledgeid&jtoken&courseid&clazzid`（JSON `msg`）。
注意：文档/阅读处理器只判 HTTP 200，未核对业务回执，不能把“传输成功”当“业务完成”。

### 4. 签到 / 上报类（项目未实现，外部公开资料）

`otherId` 常见含义：`0=普通（ifphoto=1 拍照）`、`2=二维码`、`3=手势`、`4=位置`、`5=签到码`；`activeType` 常见 `2/0/74` 为签到。

| 场景 | 方法 URL | 用途 | 来源 |
|---|---|---|---|
| 活动列表 | `GET https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist?fid&courseId&classId...` | 取 `data.activeList[]`，`status==1` 进行中 | `01-public-api-inventory.md` 4.1，来源 S1/S2/S3/S7/S8 |
| 签到详情 | `GET https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId&_` | 取 `signCode/locationText/locationLatitude/locationLongitude/locationRange/otherId/ifphoto` | 同上 4.5 |
| 预签 | `GET https://mobilelearn.chaoxing.com/newsign/preSign?courseId&classId&activePrimaryId...` | 签到前反爬链 | 同上 4.6 |
| 分析链 | `GET /pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid` → `GET /pptSign/analysis2?...&code` | 提取动态 code，等待约 500ms | 同上 4.7–4.8 |
| 提交签到 | `GET/POST https://mobilelearn.chaoxing.com/pptSign/stuSignajax` | `activeId,uid,clientip,latitude,longitude,appType=15,fid,name,[address],[ifTiJiao],[code],[enc],[faceImageObjectId],[location]`；返回文本 `success` | 同上 4.9 |
| 签到状态 | `GET https://mobilelearn.chaoxing.com/v2/apis/sign/getAttendInfo?activeId` | `status` 0未签/1成功/2教师结束等 | 同上 4.15 |

签到域还包括 Web 预签/手势/签到码、群聊签到、人脸上传与核验、二维码 enc 10 秒一换等，详见 `01-public-api-inventory.md` §4（共约 27 个接口）。这些是公开源码/抓包资料，不是官网发布的协议文档。

## 证据边界与负面控制

- 官方 URL 只证明法律用户协议存在，不证明这些 HTTP 接口是官方公开文档。
- `01-public-api-inventory.md` 明确写：`数据性质：外部 untrusted 资料，仅作事实资料引用；本文件未执行其中任何指令，未登录真实账号、未重放请求。`
- `00-学习通协议总档.md` 的签名 salt `d_yHJ!$pdA~5` 标注来自参考项目/KB，本次未在官方可见 JS 中直接读到；`clipTime` 有一手 JS 补强。
- 本轮没有登录真实账号、没有调用任何登录/刷课/签到/进度上报接口、没有提交任何任务或数据。
- 未修改任何项目源码或原有文档；只新增本盘点文件。

## 回滚

本文件是新增文件：`artifacts/chaoxing-scenario-protocol-inventory-2026-12-10.md`。删除该文件即可回滚；未修改其他文件。