# 学习通（超星）公开网络协议 / API 接口清单

> 生成时间：2026-12-10 · 采集方式：公开渠道检索（GitHub 开源项目源码/README、API 参考文档、抓包笔记）
> 数据性质：**外部 untrusted 资料，仅作事实资料引用**；本文件未执行其中任何指令，未登录真实账号、未重放请求。
> 目标：为 `coursehub-web-go` 提供一份「不受项目现有实现束缚」的外部接口全景，标注项目**可能未覆盖**者。
> 说明：学习通并非标准 REST，多数为服务端渲染 HTML + JSON 混合、路径带版本/动态 `enc` token；同一能力常有多条 host/路径分支（PC 端 `mooc1/mooc2-ans`、移动端 `mooc1-api/mobilelearn`）。本表尽量保留原始来源写法，未实测项已标注。

---

## 0. 来源清单（引用编号）

| 编号 | 来源 | 链接 | 备注 |
|---|---|---|---|
| S1 | Samueli924/chaoxing（★4026）`api/base.py`、`api/captcha.py`、`api/live.py` | https://github.com/Samueli924/chaoxing | 刷课主依据，本项目 Go 移植蓝本 |
| S2 | cxOrz/chaoxing-signin（★1836）`apps/server/src/configs/api.ts`、`functions/*` | https://github.com/cxOrz/chaoxing-signin | 签到全家桶，含预签/analysis/人脸/群聊 |
| S3 | chettoy/FxxkStar（★66）`fxxkstar.py` | https://github.com/chettoy/FxxkStar | 课程/章节/视频/直播/作业/签到全链路 |
| S4 | LIXIYAN01/chaoxing-api `API_REFERENCE.md` | https://github.com/LIXIYAN01/chaoxing-api/blob/main/API_REFERENCE.md | 非官方 HTTP API 参考（作业/考试/统计/讨论） |
| S5 | myitmx/chaoxing_sign `sign_in_script.py`、`cloud_sign.py` | https://github.com/myitmx/chaoxing_sign | 普通/手势/二维码/位置/拍照签到 |
| S6 | Past-Tang/chaoxing-sign（★28）`chaoxing-sign.py` | https://github.com/Past-Tang/chaoxing-sign | App/Web 双活动列表接口 |
| S7 | tong174/xxt-signin-helper `docs/PROTOCOL.md` | https://github.com/tong174/xxt-signin-helper/blob/main/docs/PROTOCOL.md | 详尽的签到/人脸/二维码/IM 协议笔记 |
| S8 | Qiuizi/CourseDesk `docs/协议依据.md` | https://github.com/Qiuizi/CourseDesk/blob/main/docs/协议依据.md | 学习通+雨课堂端点对照，带来源溯源 |
| S9 | alanmacX/Chaoxing-Assignment-API `src/chaoxing/client.js` | https://github.com/alanmacX/Chaoxing-Assignment-API | 扫码登录+SSO+课程+作业列表（移动 API） |
| S10 | smallwhiteman/xuexitong-homework-submit-skill `scripts/*` | https://github.com/smallwhiteman/xuexitong-homework-submit-skill | 移动端作业提交链路 + 图床上传 |
| S11 | Closty/cx_seat（★45）`README.md` | https://github.com/Closty/cx_seat | 图书馆座位 API（第三方封装） |
| S12 | LIXIYAN01 其他：`chaoxing_check.py` / `chaoxing_extract.py` | 同 S4 | 课程列表分页、作业解析 |
| L0 | 本项目 `docs/PROTOCOLS.md` | 本地 | 已实现接口基线（对照用） |

> 认证通则：绝大多数接口靠 `Cookie` 会话（`_uid`/`UID`/`JSESSIONID`/`fid`/`vc3`）；移动 API 常需 `X-Requested-With: com.chaoxing.mobile` 或 `X-Requested-With: XMLHttpRequest`；部分接口依赖从课程主页解析出的动态 `enc`（`workEnc`/`examEnc`/`openc`/`ktoken`），不可跨模块复用。

---

## 1. 登录 / 认证（含二维码、SSO、第三方、备用登录）

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 1.1 | POST | `https://passport2.chaoxing.com/fanyalogin` | form `fid=-1`、`uname=<AES>`、`password=<AES>`、`refer=https%3A%2F%2Fi.chaoxing.com`、`t=true`、`forbidotherlogin=0`、`validate=`、`doubleFactorLogin=0`、`independentId=0` | AES-128-CBC key=iv=`u2oh6Vu^HWe4_AES` PKCS7+Base64；`status==true` 成功 | 账密登录 | S1,S2,S3,S4,S7 |
| 1.2 | GET | `https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com` | — | 取初始 cookie；另有 `loginType=1` 变体 | 登录前置 | S1,S4,L0 |
| 1.3 | GET | `https://passport2.chaoxing.com/mlogin?fid=&newversion=true&refer=http%3A%2F%2Fi.chaoxing.com` | — | 移动端登录页 | 登录前置 | S2 |
| 1.4 | GET | `https://passport2.chaoxing.com/createqr?uuid=<uuid>&fid=-1` | uuid、fid | PNG 图片字节 | 二维码登录-取码 | L0,S9 |
| 1.5 | POST | `https://passport2.chaoxing.com/getauthstatus/v2` | form `enc`、`uuid`、`doubleFactorLogin=0`、`forbidotherlogin=0` | 轮询；`type` 4已扫/6取消/7出错/2失效 | 二维码登录-轮询 | L0,S9 |
| 1.6 | POST | `https://passport2.chaoxing.com/refreshQRCode` | — | 返回新 `{enc,uuid}` | 二维码刷新 | L0,S9 |
| 1.7 | GET | `https://sso.chaoxing.com/apis/login/userLogin4Uname.do` | — | JSON `result`/`msg.name`/`msg.puid`/`msg.accountInfo.imAccount` | SSO 会话校验/取 UID/IM 账号 | S7,S9 |
| 1.8 | GET | `http://i.mooc.chaoxing.com/space/index` | — | 扫码成功后跳转种 cookie | 登录落地 | S9 |
| 1.9 | POST | `https://passport2-api.chaoxing.com/v11/loginregister` | `code`=DES/ECB/PKCS7 加密密码（iv=`u2oh6Vu^HWe40fj`），另有 uname/pwd | App 备用登录，较稳 | 账密登录(备用) | S6,S7 |
| 1.10 | GET | `https://passport2.chaoxing.com/api/login?name=<u>&pwd=<pwd>&schoolid=<id>&verify=0` | 明文 | 老接口 | 账密登录(旧) | S5 |
| 1.11 | GET | `https://passport2.chaoxing.com/mooc/accountManage` | — | 正则 `id="messageName" value="..."` 取真实姓名 | 用户信息 | S1,S3,L0 |
| 1.12 | GET | `https://passport2.chaoxing.com/mooc/account` | — | HTML 用户信息（姓名/学号/学校） | 用户信息 | S4 |
| 1.13 | POST | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` | `courseType=1&courseFolderId=0&query=&superstarClass=0` | 响应不含 passport2/login 即有效 | 登录态校验 / 课程列表 | S1,L0 |

---

## 2. 课程 / 章节 / 任务点

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 2.1 | POST | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` | `courseType=1&courseFolderId=0&query=&superstarClass=0`；Referer=`.../visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans` | HTML | 课程列表 | S1,L0 |
| 2.2 | GET | `https://mooc2-ans.chaoxing.com/visit/courses/list?v=<ms>&rss=1&start=0&size=500` | v=毫秒时间戳、start、size | HTML | 课程列表(分页) | S3,S4,S12 |
| 2.3 | GET | `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction` | — | 解析 file-list 的 `li[fileid]` | 课程文件夹/分类 | S1,L0 |
| 2.4 | GET | `http://mooc1-2.chaoxing.com/visit/interaction` / `https://mooc1-api.chaoxing.com/mycourse/backclazzdata?view=json&mcode=&rss=1` | — | 后者返回 JSON，`channelList[].content` | 课程列表(另一分支) | S5,S6,S8,S9 |
| 2.5 | GET | `https://mooc1.chaoxing.com/mycourse/backclazzdata?view=json&rss=1` | — | 主源课程列表 | 课程列表 | S7 |
| 2.6 | GET | `https://mobile3.chaoxing.com/mobile/mirrorcourseList?fid=<fid>&uid=<uid>` | fid、uid | 移动端隐藏课，`data[].clazz.data[]` | 镜像课程列表 | S7 |
| 2.7 | GET | `https://k.chaoxing.com/pc/meet/index_mymeet_v2?pageSize=999&page=1` | pageSize、page | 会议课程 | 会议课程列表 | S7 |
| 2.8 | GET | `https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid=<id>&clazzid=<id>&ismooc2=1` | courseid、clazzid | HTML 隐藏字段（enc/workEnc/examEnc/openc/cpi/bbsid/fid...） | 课程主页 | S4,L0 |
| 2.9 | GET | `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse?courseid&clazzid&cpi&ut=s` | courseid/clazzid/cpi/ut | 章节树 | 章节列表 | S1,L0 |
| 2.10 | GET | `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards` | clazzid,courseid,knowledgeid,ut=s,cpi,v=2025-0424-1038-3,mooc2=1,num=0..6 | 去空格正则 `mArg={...};` 提取 job_info | 任务卡/任务点 | S1,S3,L0 |
| 2.11 | GET | `https://mooc1.chaoxing.com/mooc-ans/mycourse/studentstudyAjax` | courseId,clazzid,chapterId,cpi,verificationcode="",mooc2=1,microTopicId=0,editorPreview=0 | 学习次数轮询 | 章节访问/空页面 | S1,S3,L0 |
| 2.12 | GET | `https://mooc1.chaoxing.com/mycourse/transfer?...` | moocId,clazzid,ut=s,refer=studentstudy... | 跳转中转 | 章节跳转 | S3 |
| 2.13 | GET | `https://mooc1.chaoxing.com/mooc-ans/ztnodedetailcontroller/visitnodedetail` | — | 阅读类型页面 | 章节详情(阅读) | S8(IrisBud) |
| 2.14 | GET | `https://mobilelearn.chaoxing.com/v2/apis/class/getClassDetail?fid&courseId&classId` | fid,courseId,classId | JSON `data` | 班级详情 | S3 |
| 2.15 | GET | `https://mobilelearn.chaoxing.com/v2/apis/class/getTopicAndWorkUrl?DB_STRATEGY=DEFAULT&fid&courseId&classId&cpi` | 同上 | JSON `data.topicUrl/workUrl` | 讨论/作业入口 URL | S3 |
| 2.16 | GET | `https://mobilelearn.chaoxing.com/ppt/taskAPI/updateIsLook?activeId&uid` | activeId、uid | 标记已看 | 活动已读标记 | S3 |

---

## 3. 视频 / 音频 / 文档 / 直播任务点（进度上报）

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 3.1 | GET | `https://mooc1.chaoxing.com/ananas/status/<objectid>?k=<fid>&flag=normal` | k=fid、flag=normal、`_dc` | JSON `dtoken/duration/crc/key/playTime`；视频/音频共用 | 媒体元数据 | S1,S3,L0 |
| 3.2 | GET | `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/<cpi>/<dtoken>` | clazzId,playingTime,duration,clipTime=`0_<duration>`,objectId,otherInfo,courseId,jobid,userid,isdrag(4探测/3循环),view=pc,enc,dtype=Video/Audio,rt,_t,videoFaceCaptureEnc/attDuration/attDurationEnc | `enc=md5([clazzId][userid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][0_duration])`；限速2s；403 触发验证码/刷新 dtoken | 视频/音频进度上报（核心） | S1,S3,L0 |
| 3.3 | GET | `https://mooc1.chaoxing.com/ananas/job/document?jobid&knowledgeid&courseid&clazzid&jtoken&_dc` | jobid,knowledgeid(从 otherinfo `nodeId_(.*?)-`),courseid,clazzid,jtoken,_dc | Referer=pdf 模块 | 文档任务点完成 | S1,S3,L0 |
| 3.4 | GET | `https://mooc1.chaoxing.com/ananas/job/readv2?jobid&knowledgeid&jtoken&courseid&clazzid` | jobid,knowledgeid,jtoken,... | JSON `msg` | 阅读任务点完成 | L0 |
| 3.5 | GET | `https://mooc1.chaoxing.com/ananas/live/liveinfo?liveid&userid&clazzid&knowledgeid&courseid&jobid&ut=s` | 见 URL | JSON `temp.data.liveStatus/mp4Url` | 直播信息 | S1,S3 |
| 3.6 | GET | `https://mooc1.chaoxing.com/ananas/live/relation?courseid&knowledgeid&ut=s&jobid&aid` | 见 URL | 建立直播与课程关系 | 直播关系 | S3 |
| 3.7 | GET | `https://live.chaoxing.com/courseLive/newpclive?streamName&vdoid&width&height&jobid&userId&knowledgeid&ut=s&clazzid&courseid` | 见 URL | HTML 内 iframe 取 token | 直播播放页 | S3 |
| 3.8 | GET | `https://zhibo.chaoxing.com/live/saveCourseJob?courseId&knowledgeId&classId&userId&jobId&token` | 见 URL | 带 token 完成直播任务 | 直播完成上报 | S3 |
| 3.9 | GET | `https://zhibo.chaoxing.com/saveTimePc?streamName&vdoid&userId&isStart=0&t&courseId` | 见 URL | Referer=live 模块 | 直播心跳计时 | S1 |
| 3.10 | GET | `https://mooc1.chaoxing.com/ananas/modules/video/index.html?v=...` / `.../audio/index_new.html?v=...` / `.../pdf/index.html?v=...` | v | Referer 头来源 | 播放器 Referer 页 | S1,S3 |

---

## 4. 签到（普通/手势/位置/二维码/拍照/签到码 + 预签反爬链）

> `otherId`：0=普通（ifphoto=1 为拍照）、2=二维码、3=手势、4=位置、5=签到码；`activeType` 2/0/74 常为签到。

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 4.1 | GET | `https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist?fid&courseId&classId&showNotStartedActive=0&_` | fid,courseId,classId,showNotStartedActive,_ | JSON `data.activeList[]`；`status==1` 进行中 | 活动(签到)列表 | S1,S2,S3,S7,S8 |
| 4.2 | GET | `https://mobilelearn.chaoxing.com/ppt/activeAPI/taskactivelist?courseId&classId` | courseId,classId | App 活动列表，有频率限制 | 活动列表(备用) | S6 |
| 4.3 | GET | `https://mobilelearn.chaoxing.com/widget/pcpick/stu/index?courseId&jclassId` | courseId,jclassId | HTML 解析 `onclick` 提取 activeId | 活动列表(Web 备用) | S5,S6 |
| 4.4 | GET | `https://mobilelearn.chaoxing.com/page/active/stuActiveList?courseid&clazzid&cpi&ut=s&fid` | 见 URL | HTML | 活动列表(页面) | S3,S4 |
| 4.5 | GET | `https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId&_` | activeId | JSON `signCode/locationText/locationLatitude/locationLongitude/locationRange/attendNum/otherId/ifphoto` | 签到详情(取码/坐标) | S2,S3,S7,S8 |
| 4.6 | GET | `https://mobilelearn.chaoxing.com/newsign/preSign?courseId&classId&activePrimaryId&general=1&sys=1&ls=1&appType=15&tid=&uid&ut=s` | 见 URL | **反爬必备：签到前先预签** | 预签到 | S1,S2,S7,S8 |
| 4.7 | GET | `https://mobilelearn.chaoxing.com/pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid` | aid | HTML 中截取动态 `code='...'` | 预签链 analysis | S2,S7 |
| 4.8 | GET | `https://mobilelearn.chaoxing.com/pptSign/analysis2?DB_STRATEGY=RANDOM&code` | code | 返回后等 ~500ms | 预签链 analysis2 | S2,S7 |
| 4.9 | GET/POST | `https://mobilelearn.chaoxing.com/pptSign/stuSignajax` | activeId,uid,clientip,latitude,longitude,appType=15,fid,name,[address],[ifTiJiao=1],[code],[enc],[faceImageObjectId],[location={...}] | 返回文本 `success` 即成功；按类型拼参数 | 签到提交(通用端点) | S1,S2,S5,S6,S7,S8 |
| 4.10 | GET | `https://mobilelearn.chaoxing.com/widget/sign/pcStuSignController/preSign?activeId&classId&fid=&courseId` | activeId,classId,courseId | HTML 取签到类型 | 预签(Web) | S5 |
| 4.11 | GET | `https://mobilelearn.chaoxing.com/widget/sign/pcStuSignController/signIn?courseId&classId&activeId` | 见 URL | 手势签到提交 | 手势签到(Web) | S5 |
| 4.12 | GET | `https://mobilelearn.chaoxing.com/widget/sign/pcStuSignController/checkSignCode?activeId&signCode` | activeId,signCode | `{"result":1}` 有效；连错锁定 | 签到码校验 | S7 |
| 4.13 | GET | `https://mobilelearn.chaoxing.com/sign/preStuSign?activeId&code=&uid&courseId=null&classId=0&general=0&chatId&appType=0&tid&atype=null&sys=0` | 见 URL | 无课程群聊预签 | 群聊签到-预签 | S2 |
| 4.14 | GET/POST | `https://mobilelearn.chaoxing.com/sign/stuSignajax` | 同上群聊参数 | 群聊签到提交 | 群聊签到 | S2 |
| 4.15 | GET | `https://mobilelearn.chaoxing.com/v2/apis/sign/getAttendInfo?activeId` | activeId | JSON `status`（0未签/1成功/2教师结束/...） | 签到状态查询 | S3 |
| 4.16 | GET | `https://mobilelearn.chaoxing.com/v2/apis/sign/signIn?activeId` | activeId | 普通签到(简版) | 普通签到 | S3 |
| 4.17 | GET | `https://sso.chaoxing.com/apis/login/userLogin4Uname.do` | — | `msg.puid` | 人脸取 puid | S7 |
| 4.18 | GET | `https://pan-yz.chaoxing.com/api/token/uservalid` | — | `_token` | 图床上传 token | S2,S7 |
| 4.19 | POST | `https://pan-yz.chaoxing.com/upload?_from=mobilelearn` | multipart `_token/puid/file` | 返回 `objectId` | 人脸图片上传 | S2,S7 |
| 4.20 | GET | `https://pan-yz.chaoxing.com/opt/listres` | — | 列出 pan 根目录文件 | 图床文件列表 | S2 |
| 4.21 | GET | `https://mobilelearn.chaoxing.com/v2/apis/sign/collectionfilephotoEnc?DB_STRATEGY=DEFAULT` | — | `data.oldObjectId/objectId` | 学籍照 | S7 |
| 4.22 | GET | `https://mobilelearn.chaoxing.com/pptSign/check-face-result?DB_STRATEGY=PRIMARY_KEY&STRATEGY_PARA=activeId&activeId&faceResult={...}` | activeId,faceResult JSON | 人脸换 enc | 人脸验证 | S7 |
| 4.23 | GET | `https://im.chaoxing.com/webim/me` | — | 环信 IM 页面，取 chatId | 群聊签到入口 | S2 |
| 4.24 | POST | `https://a1-vip6.easemob.com/cx-dev/cxstudy/token` | grant_type=password&username&password（DES 解密的 IM 密码） | 环信 IM token | IM 登录 | S7 |
| 4.25 | GET | `https://a1-vip6.easemob.com/cx-dev/cxstudy/users/<u>/joined_chatgroups?detail=true&version=v3&pagenum=1&pagesize=200` | — | 群列表 | IM 群列表 | S7 |
| 4.26 | POST | `https://a1-vip6.easecdn.com/cx-dev/cxstudy/users/<u>/messageroaming` | JSON `{"end":"-1","queue":"<gid>@conference.easemob.com","start":"-1"}` | 消息漫游，base64 protobuf | IM 签到卡片 | S7 |
| 4.27 | GET | `https://mobilelearn.chaoxing.com/v2/apis/sign/getAttendInfo?activeId` / 二维码 enc `SIGNIN:activeId=...&enc=<ENC>-<sfx>` | enc 10 秒一换，与账号无关可共享 | 二维码签到 | 二维码 enc | S7 |

---

## 5. 作业

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 5.1 | GET | `https://mooc1.chaoxing.com/mooc2/work/list?courseId&classId&enc=<workEnc>` | courseId,classId,enc | `X-Requested-With: XMLHttpRequest`，HTML 片段 | 作业列表 | S4,L0 |
| 5.2 | GET | `https://mooc1-api.chaoxing.com/work/task-list?courseId&classId&cpi` | courseId,classId,cpi | 移动 UA，HTML | 作业列表(移动) | S8,S9 |
| 5.3 | GET | `https://mooc1.chaoxing.com/mooc-ans/mooc2/work/task?courseId&classId&cpi&workId&answerId&enc` | 见 URL（从列表 `li[data]` 取全） | HTML 题目详情 | 作业详情 | S4 |
| 5.4 | GET | `https://mooc1.chaoxing.com/mooc-ans/mooc2/work/answer-list?courseId&classId&cpi&workId&answerId&enc` | 见 URL | HTML 历次提交记录 | 答题记录 | S4 |
| 5.5 | GET | `https://mooc1-api.chaoxing.com/work/stu-work` | — | HTML，提取 `mtaskmsgspecial?...type=work&taskrefId=` | 作业任务列表(移动) | S10 |
| 5.6 | GET | `https://mooc1-api.chaoxing.com/android/mtaskmsgspecial?...` | type=work,taskrefId | HTML 内取 `/work/phone/doHomeWork?...` | 作业任务解析 | S10 |
| 5.7 | GET | `https://mooc1-api.chaoxing.com/mooc-ans/work/phone/doHomeWork?courseId&workId&index&knowledgeid` | index=0..,knowledgeid | 逐题 HTML（含隐藏字段 type/score） | 作业逐题获取 | S10 |
| 5.8 | POST | `https://mooc1-api.chaoxing.com/mooc-ans/work/phone/doNormalHomeWorkSubmit?tempSave=true|false` | form 隐藏字段 + `answer<id>` + `tempSave` | `X-Requested-With: XMLHttpRequest` | 移动端作业提交/暂存 | S10 |
| 5.9 | POST | `https://mooc1.chaoxing.com/mooc-ans/work/addStudentWorkNew` | 表单原样字段 + `answer<id>`/`answertype<id>` + `pyFlag`(空提交/1保存) | X-Requested-With，JSON `status` | 章节检测/作业提交 | S1,S3,L0 |
| 5.10 | GET | `https://mooc1.chaoxing.com/mooc-ans/work/addStudentWorkNew?_classId&courseid&token=<enc_work>&totalQuestionNum&pyFlag&ua&formType&saveStatus=1&version=1` | 见 URL | 与 5.9 配套（FxxkStar 用 GET） | 作业提交(变体) | S3 |
| 5.11 | POST | `https://mooc1.chaoxing.com/mooc-ans/work/getWork?workId` | workId | 简化 getWork | 作业题目(简版) | L0 |
| 5.12 | POST | `https://mooc1.chaoxing.com/mooc-ans/work/submitWork` | workid + answers + cpi + clipTime | 简化 submitWork | 作业提交(简版) | L0 |
| 5.13 | GET | `https://mooc1.chaoxing.com/work/validate?courseId&classId&cpi` | courseId,classId,cpi | JSON `status`（1失败/2验证码/3正常） | 提交前校验 | S3 |
| 5.14 | GET | `https://mooc1.chaoxing.com/castscreen/chapterwork-look?...` | 同 5.9 章节检测参数 | 投屏分支 | 章节检测(投屏) | S3 |
| 5.15 | GET | `http://notice.chaoxing.com/pc/files/uploadNoticeFile` | 文件 multipart | 通知附件上传 | 作业附件上传 | S10 |

---

## 6. 章节检测 / 答题 / 题库（外部）

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 6.1 | GET | `https://mooc1.chaoxing.com/mooc-ans/api/work` | api=1,workId(去 `work-`),jobid,originJobId,needRedirect=true,skipHeader=true,knowledgeid,ktoken,cpi,ut=s,clazzId,type,enc,mooc2=1,courseid | HTML 题目页；字体反混淆 cxsecret | 章节检测取题 | S1,S3,L0 |
| 6.2 | GET | `https://mooc1.chaoxing.com/api/work?api=1&workId&jobid&needRedirect=true&type=live&isphone=fasle` | 见 URL | 直播/章节检测入口 | 取题(变体) | S3 |
| 6.3 | GET | `https://tk.enncy.cn/query?title=<q>&token=<t>&type=<type>` | title,token,type | 言溪题库 | 题库查询 | S1,L0 |
| 6.4 | GET | `https://q.icodef.com/wyn-nb?v=4` | question | 题库 | 题库查询 | S1 |
| 6.5 | POST | `https://api.siliconflow.cn/v1/chat/completions` | OpenAI 兼容 | AI 答题 | AI 兜底 | S1 |
| 6.6 | GET | `https://robot.chaoxing.com/chat?unitId&robotId&referUrl` | unitId,robotId,referUrl | 超星 AI 机器人页面 | AI 问答 | S4 |

---

## 7. 考试 / 成绩 / 统计

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 7.1 | GET | `http://mooc1.chaoxing.com/exam-ans/mooc2/exam/exam-list?courseId&classId&enc=<examEnc>` | courseId,classId,enc | X-Requested-With | 考试列表 | S4 |
| 7.2 | GET | `http://stat2-ans.chaoxing.com/stat2/overall-score/stu-score?courseid&clazzid&cpi&ut=s` | courseid,clazzid,cpi,ut | HTML 综合成绩 | 综合成绩 | S4 |
| 7.3 | GET | `http://stat2-ans.chaoxing.com/study-data/index?courseId&classId&cpi` | 见 URL | 常返回 403，需特定 Referer | 学习数据统计 | S4 |
| 7.4 | GET | `http://stat2-ans.chaoxing.com/study-knowledge/index?courseId&classId&cpi` | 见 URL | 常返回 403 | 知识点图谱 | S4 |
| 7.5 | GET | `http://mooc1.chaoxing.com/course-ans/ai/getStuAiWorkBench?courseId&clazzId&cpi&ut=s` | 见 URL | AI 工作台 | AI 学习助手 | S4 |
| 7.6 | GET | `https://mobilelearn.chaoxing.com/v2/apis/class/getTopicAndWorkUrl...` | — | 见 §2.15 | 考试/讨论入口 | S3 |

---

## 8. 讨论 / 投票 / 群组 / 消息通知

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 8.1 | GET | `http://groupweb.chaoxing.com/course/topic/topicList?courseId&clazzid&bbsid&cpi&enc` | courseId,clazzid,bbsid,cpi,enc | HTML 话题列表 | 讨论区列表 | S4 |
| 8.2 | GET | `https://groupweb.chaoxing.com/course/topic/<board>/<kind>` | — | 讨论板 | 讨论详情 | S8(IrisBud) |
| 8.3 | GET | `https://mooc1.chaoxing.com/mooc-ans/bbscircle/chapter` | — | 章节讨论 | 章节讨论 | S8 |
| 8.4 | GET | `https://i.chaoxing.com/base/getNoticeCount?_t=<ts>` | _t | POST+Origin，`status/count` | 消息数 | S3 |
| 8.5 | GET | `https://i.chaoxing.com/base` / `https://i.chaoxing.com/base/settings` | — | 个人空间/设置 | 个人空间 | S3,S4 |
| 8.6 | GET | `http://i.mooc.chaoxing.com/app/myapps.shtml` | — | 状态码 200 校验 cookie | Cookie 有效性校验 | S5 |
| 8.7 | GET | `https://i.chaoxing.com/base?t=<ms>` | t | 302 到落地页取 uid | 首页落地 | S3 |
| 8.8 | GET | `https://mooc1.chaoxing.com/processVerifyPng.ac?t=<rand>` | t | PNG 验证码图 | 验证码图片 | S1,L0 |
| 8.9 | GET | `https://mooc1.chaoxing.com/html/processVerify.ac?ucode=<code>&app=0` | ucode,app | 302 成功 | 验证码提交 | S1,L0 |
| 8.10 | GET | `https://mooc1.chaoxing.com/antispiderShowVerify.ac` | — | 反蜘蛛验证跳转 | 反爬拦截 | S3 |

---

## 9. 资料下载 / 云盘

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 9.1 | GET | `/mooc2-ans/coursedata/stu-datalist` | courseId | 课程资料列表 | 资料下载 | S4 |
| 9.2 | GET | `https://pan-yz.chaoxing.com/opt/listres` | — | POST | 云盘文件列表 | S2 |
| 9.3 | GET | `https://p.ananas.chaoxing.com/star3/270_160c/<objectId>.png` | — | 图片 CDN | 人脸/资源预览 | S7 |
| 9.4 | GET | `https://pan-yz.chaoxing.com/screen/v2/file_...` | — | PDF 阅读器嵌套 | 文档阅读 | S8(IrisBud) |

---

## 10. 图书馆座位（第三方封装 API）

| # | Method | 完整 URL / 路径 | 关键参数 | 认证/说明 | 用途 | 来源 |
|---|---|---|---|---|---|---|
| 10.1 | GET | `https://cx_api.ssss.men/cxapi?active_id=<cmd>&username&passwd` | active_id=sign/signback/leave/cancel/rob/rob1 | 第三方封装（非官方 chaoxing.com 域） | 落座/退座/暂离/预约 | S11 |

---

## 11. 与当前项目对照：疑似「项目未实现」的接口

> 对照基线：`docs/PROTOCOLS.md` + `internal/platform/chaoxing.go`、`qrlogin.go`、`live.go`、`captcha.go`、`coursehomework.go`。
> 下表为外部资料中出现、但项目源码/协议文档中**未见明确实现或仅部分实现**的候选（需 lead 复核）。

| 类别 | 疑似缺失接口 | 说明 |
|---|---|---|
| 登录 | `mlogin` 登录页、`passport2-api/v11/loginregister`(1.9)、`passport2/api/login`(1.10)、`sso userLogin4Uname.do`(1.7) | 项目有 fanyalogin + 二维码，但 SSO 校验/备用登录未见 |
| 课程 | `backclazzdata`(2.4/2.5)、`mirrorcourseList` 镜像课(2.6)、`k.chaoxing` 会议课(2.7) | 项目走 mooc2-ans，移动 API 分支未覆盖 |
| 章节 | `studentstudyAjax` 学习次数轮询(2.11) 仅空页面用、`getClassDetail`/`getTopicAndWorkUrl`(2.14/2.15)、`updateIsLook`(2.16) | 活动维度接口缺失 |
| 签到 | **整个签到域**（§4 共 ~27 个）：activelist/getPPTActiveInfo/preSign/pptSign/analysis/analysis2/stuSignajax/各签到类型/人脸/IM 群聊 | 项目**完全没有签到实现**，这是最大空白 |
| 作业 | `work/task-list`(5.2)、`stu-work`/`mtaskmsgspecial`/`doHomeWork`/`doNormalHomeWorkSubmit`(5.5-5.8) 移动提交链；`answer-list`(5.4)、`work/validate`(5.13) | 项目仅有章节检测提交 + 简版 getWork/submitWork |
| 考试 | exam-list(7.1) | 项目无考试入口 |
| 统计 | overall-score/stu-score、study-data、study-knowledge(7.2-7.4) | 项目无成绩/统计 |
| 讨论 | topicList(8.1)、bbscircle(8.3) | 项目无讨论域 |
| 消息 | getNoticeCount(8.4)、myapps.shtml cookie 校验(8.6) | 项目无消息通知 |
| 图床/人脸 | pan-yz token/upload/listres、collectionfilephotoEnc、check-face-result(4.17-4.22) | 项目无 |
| 直播 | relation/saveCourseJob/saveTimePc(3.6-3.9) 部分 | 项目 live.go 有 liveinfo/saveTimePc，relation/saveCourseJob 待核 |
| 座位 | §10 全组 | 非课程核心，视需求 |

---

## 12. 统计摘要

- **去重后接口总数：约 100 条**（编号 1.1–10.1，含变体/分支）。
- **覆盖类别**：登录/认证、课程列表、章节与任务点、视频/音频/文档/直播进度、签到（普通/手势/位置/二维码/拍照/签到码/群聊/人脸）、作业（PC+移动提交链）、章节检测与题库、考试、成绩统计、讨论/投票、消息通知、资料下载/云盘、验证码/反爬、图书馆座位。
- **最大空白**：签到域（约 27 个接口，项目 0 覆盖）、考试/成绩统计、讨论、消息通知、移动作业提交链、镜像课程/会议课程、SSO/备用登录。
- **数据可信度**：✦高（多源交叉：S1/S2/S3/L0）= 登录/课程/章节/视频/签到/章节检测；✦中（单源或文档）= 考试/统计/讨论/座位/IM；部分路径为 HTTP（来源原文如此，实际多支持 HTTPS），host 与参数可能随学校租户/版本漂移，**未实测**。
