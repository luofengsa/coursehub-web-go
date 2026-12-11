# 06 前端资产与页面入口矩阵

> 证据：`docs/chaoxing-research/live/raw/*.js`（已保存的 8 个前端脚本原文）与 `live/raw/*.html`。

## 1. 域名与角色（来自 `serverhost_js.js`，实测可解析）

| 变量 | 值 | 角色 |
|---|---|---|
| `_HOST_` | `//mooc1.chaoxing.com` | 课程/章节/作业主站（`_CP_=/mooc-ans`） |
| `mobilelearnDomain` | `//mobilelearn.chaoxing.com` | 活动（签到/抢答/选人/讨论）v2 API |
| `newCloudDomain` | `//pan-yz.chaoxing.com` | 云盘与资料 |
| `uploadDomain` | `https://mooc1.chaoxing.com/upload-ans` | 附件上传 |
| `groupDomain` | `https://groupweb.chaoxing.com` | 群组/讨论 |
| `purl` | `p.ananas.chaoxing.com` | 文档预览（旧） |
| `purlNew` | `p.cldisk.com` | 文档预览（新） |
| `sso` | `https://sso` + `getHostSuffix()` + `/apis/login/userLogin4Uname.do?_from=passport&js=true` | SSO 登录 |

其他实测域名：`passport2.chaoxing.com`（登录/扫码）、`i.chaoxing.com`（个人空间）、`mooc2-ans.chaoxing.com`（新版课程页）、`notice.chaoxing.com`（通知）、`fanyazyk2.chaoxing.com`（资源下载/引用）、`pan-yz.chaoxing.com/api/token/uservalid`（云盘票）。

## 2. 页面入口矩阵（哪些页面能直接拿到什么）

| 页面 | URL | 认证态实测 | 可提取 |
|---|---|---|---|
| 个人空间 | `https://i.chaoxing.com/base` | 200 / 92199B | 是否已登录的判定基准（不含 `passport2` 即已登录） |
| 空间首页 | `https://i.chaoxing.com/space/index` | 200 / 26094B | 空间侧接口集合 |
| 课程列表（数据） | `POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` | 200 / 51242B | 19 门课的三元组（`stucoursemiddle?courseid&clazzid&cpi`） |
| 课程列表（GET 同路径） | 同上 GET | 200 / 4459B『无课程』 | **必须 POST**，GET 恒空 |
| 课程主页 | `…/mooc2-ans/mycourse/stu?courseid&clazzid&cpi&enc&t&pageHeader=-1&v=2&hideHead=0` | 200 / 150744B | 隐藏域 `enc` / `oldenc` / `enc2` / `workEnc` / `examEnc` / `openc` / `bbsid` |
| 章节目录 | `…/mooc2-ans/mycourse/studentcourse?courseid&clazzid&cpi&enc&ut=s` | 200 / 21KB | `toOld(courseid, knowledgeId, clazzid, hidetype)` 列表 |
| 章节页 | `…/mooc1/mycourse/studentstudy?chapterId&courseId&clazzid&cpi&enc=<oldenc>&mooc2=1&hidetype&ut=s` | 200 / 151512B | `ans-job-icon` 任务点标记、内部 iframe 地址 |
| 任务点 iframe | `…/mooc-ans/knowledge/cards?clazzid&courseid&knowledgeid&num&ut=s&cpi&v=2025-0424-1038-4&mooc2=1` | 200 / 24118B | 卡片容器，**不含 jobid**（需二次请求） |
| 作业列表 | `…/mooc1/mooc2/work/list?courseId&classId&cpi&ut=s&enc=<workEnc>&enc2=<enc2>` | 200 / 9035B | 作业条目 + jobid |
| 考试列表 | `…/mooc1/mooc2/exam/exam-list`（参数待定） | 200 / 1170B『参数传递不正确！』 | — |
| 课程门户（公开） | `https://mooc1.chaoxing.com/course-ans/courseportal/portal/{opaque}` | 200 / 57KB（未登录亦可） | courseId/clazzId/clazzEnc、教学资源、章节统计 |

## 3. 前端脚本资产清单（已落盘）

| 文件 | 大小 | 价值 |
|---|---|---|
| `live/raw/login_js.js` | 34283B | 密码 AES/DES 加密实现、找回密码/验证码全接口 |
| `live/raw/serverhost_js.js` | 5733B | 全域名映射（本报告 §1） |
| `live/raw/portal_preview_js.js` | 32304B | 门户预览接口（教学资源/章节统计/云盘/评价） |
| `live/raw/util_js.js` | 19937B | 通用工具：`locationToPost`、加密、跳转 |
| `live/raw/common_util_js.js` | 13229B | 公共工具 |
| `live/raw/loginstatus_js.js` | 522B | `userlogin-state` 登录态校验 |
| `live/raw/domain_js.js` | 1679B | 域名后缀推导（`getDomain()` / `getHostSuffix()`） |
| `live/raw/portal_header_js.js` | 1681B | 门户头 |
| `live/raw/preview_attach_js.js` | 1806B | 附件预览：`/mooc-ans/ueditorupload/read?objectId=` |
| `live/raw/tabs_js.js` | 1720B | 课程页 tab |

外部 CDN：`passport2-static.chaoxing.com/js/fanya/login.js?v=20261116`、`mooc-ans/js/ServerHost.js`、`static/js/domain.js`、`mooc-ans/js/course/hzkj-check-loginStatus.js`、`mooc-ans/js/course/mark.js`、`ananas/ueditor/themes/iframe.css`。

## 4. 登录链路（passport2）接口全表（取自 `login_js.js` 原文）

| 接口 | 方法/参数 | 作用 |
|---|---|---|
| `_CP_ + /fanyalogin` | POST `fid,uname,password,refer,t,forbidotherlogin,validate,doubleFactorLogin,independentId,independentNameId` | 账密登录（`t=true` 时 `uname`/`password` 均 AES 加密） |
| `_CP_ + /getauthstatus/v2` | POST `enc,uuid,doubleFactorLogin,forbidotherlogin` | 扫码状态轮询 |
| `_CP_ + /createqr?uuid=&fid=-1` | GET | 登录二维码 JPEG |
| `_CP_ + /apis/login/userLogin4Uname.do?_from=passport&js=true` | GET（sso 域） | SSO 用户名登录 |
| `_CP_ + /v11/checkPassword` | POST | 密码强度/校验（找回密码流程） |
| `_CP_ + /v11/checkmessage` | POST | 短信校验码校验 |
| `_CP_ + /v11/setname?uname=&passwordAES=` | **GET**，密码为 AES 密文 | 找回密码最终设置（注意：GET 传密文，日志易泄露） |
| `_CP_ + /v11/updateweakpwd?uid=&oldpwd=&token=&passwordTimeout=1&_blank=&refer=` | GET | 弱口令强制修改 |
| `_CP_ + /num/code?<ts>` | GET | **图形验证码图片**（`img.src` 直接取） |
| `_CP_ + /num/booleanCode?key=&type=1` | GET | 手机/邮箱是否已注册校验 |
| `_CP_ + /num/phonecode?phone=&code=&type=1&needcode=&countrycode=&validate=&fid=` | GET | 发送短信验证码 |
| `_CP_ + /num/emailcode?email=&validate=` | GET | 发送邮箱验证码 |
| `_CP_ + /pwd/findpwd?version=1&fid=&flushCookie=&independentId=&refer=` | GET | 找回密码入口 |
| `_CP_ + /pwd/v2/pwdappeal?client=false&fid=&uname=&refer=` | GET | 密码申诉 |
| `_CP_ + /api/notice?fid=` | GET | 登录页公告 |
| `_CP_ + /org/searchUnis` | GET | 单位搜索 |

## 5. 门户/课程页接口全表（取自 `portal_preview_js.js` + `preview_attach_js.js`）

| 接口 | 参数 | 返回内容（实测） |
|---|---|---|
| `/course-ans/courseportal/getteachresource` | `courseId` | 200 / **98554B HTML**：教学资源目录，含 `visitnodedetail?courseId=&knowledgeId=` 与 `showpreview?attachmentId=&courseId=&fid=` |
| `/course-ans/moocstatistics/chapterlist` | `courseId&classId&cpi` | 404（正确参数组合待 exam-work-agent 补） |
| `/course-ans/courseportal/getcourseevaluate` | `courseId` | 12B（空结果） |
| `/course-ans/courseportal/courseevaluatehead?courseId=` | `courseId` | 27B |
| `/course-ans/courseportal/edithomeprotal?courseId=` | `courseId` | 37796B 页面 |
| `/course-ans/courseportal/editteamteacher?courseId=&onlyLook=1&teamTeacherId=` | — | 编辑授课团队 |
| `/course-ans/courseportal/portalbtnstate` | `courseId` | 59B JSON |
| `/course-ans/courseportal/userlogin-state` | `courseId` | 781B |
| `/course-ans/course/clouddisklist` | `courseId` | 37859B（未带票时为登录页） |
| `/course-ans/courseportal/savecancleclouddisk` | — | 云盘收藏/取消 |
| `/mooc-ans/coursedata/data/gets` | `courseId&classId&cpi` | 30B `{"result":false,"msg":"error"}` |
| `/mooc-ans/nodedetailcontroller/visitnodedetail` | `courseId&knowledgeId` | 7514B |
| `/mooc-ans/resourcescontroller/showpreview` | `attachmentId&courseId&fid` | 附件预览页 |
| `/mooc-ans/ueditorupload/read?objectId=` | `objectId` | 图片/附件直读 |
| `https://fanyazyk2.chaoxing.com/resource/api/downloadOrQuote` | — | 资源下载/引用 |

## 6. 页面里的隐藏域清单（自动化必须抓全）

课程页 `a3_coursepage.html` 一次性下发 8 个票据，自动化应在进入课程时**全量抓取并缓存**：

```
enc      校验证（用于章节目录、部分列表）
oldenc   旧校验证（章节页必用）
enc2     作业列表第二校验
workEnc  作业列表第一校验
examEnc  考试列表校验
openc    开放课程校验
bbsid    讨论区 id
showAIEnc AI 助手开关校验
```

## 7. 抓取顺序建议（复现整条链）

```
1. /login + /createqr + /getauthstatus/v2  → cookie.txt
2. POST /mooc2-ans/visit/courselistdata    → 19 门课三元组
3. GET  /mooc2-ans/mycourse/stu            → 每门课 8 个票据
4. GET  /mooc2-ans/mycourse/studentcourse  → knowledgeId 列表
5. GET  /mycourse/studentstudy (oldenc)    → ans-job 任务点 + cards iframe
6. GET  /mooc-ans/knowledge/cards (二次)    → jobid/objectid（待破解）
7. GET  /mooc2/work/list (workEnc+enc2)    → 作业
8. 逐课 GET mobilelearn activelist          → 活动/签到
```