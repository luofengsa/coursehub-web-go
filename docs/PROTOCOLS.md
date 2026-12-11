# 已确认协议（本地存档）

> 本协议清单是本机维护用的**事实记录**：来源 = 参考项目源码逐行核对 + 本机实测 + 记忆中已确认的结论。
> 每次改动协议实现，同步更新本文（标注日期/来源）。实现代码见 `internal/platform/*.go`。

---

## 0. 来源与可信度

| 来源 | 位置 | 用途 |
|---|---|---|
| chaoxing 参考源码 | `D:\Docker\git clone\coursehub\app\backend\platforms\chaoxing\api\{base,decode,cipher,config}.py` | 学习通协议**主依据**（base.py 1691 行，逐行核对） |
| chaoxing exe 字节码 | `D:\Docker\git clone\chaoxing\{main,bytecode,uid,decode*}_dump.txt` | 与源码交叉验证（ThreadPoolExecutor(5)、get_enc、video_progress_log） |
| 记忆（实测结论） | 知识库「大肥鱼的记忆」 | 「学习通不建议倍速但可多线程」「智慧树不建议多线程但可倍速」；学习通刷课实测 8/9 章节通过 |
| 本机实现 | `internal/platform/chaoxing.go` | Go 移植 |

---

## 1. 学习通（chaoxing）— 登录

### 1.1 账密登录
```
POST https://passport2.chaoxing.com/fanyalogin
Headers: gc.HEADERS（Chrome/118 UA + sec-ch-ua）
Body (form):
  fid=-1
  uname=<AES(username)>       # AES-128-CBC, key=iv="u2oh6Vu^HWe4_AES", PKCS7, Base64
  password=<AES(password)>
  refer=https%3A%2F%2Fi.chaoxing.com   # 已编码一次的固定串
  t=true
  forbidotherlogin=0
  validate=
  doubleFactorLogin=0
  independentId=0
判定: resp.json()["status"] == true；失败取 ["msg2"]
```
加密实现见 `cipher.py:AESCipher` == `chaoxing.go:aesEncrypt`。

### 1.2 二维码登录
```
1) GET  https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com
        → 从 HTML 取 hidden <input> 的 uuid、enc（value 在 id 前）
2) GET  https://passport2.chaoxing.com/createqr?uuid=<uuid>&fid=-1    → PNG 图片字节
3) POST https://passport2.chaoxing.com/getauthstatus/v2  每 3s，最多 50 次
        form: enc=<enc>&uuid=<uuid>&doubleFactorLogin=0&forbidotherlogin=0
        status=true / data.status=true → 成功（data.url 跳转，双因子含 twoFactorLoginPCUrl）
        type=4 已扫码待确认；type=6 取消；type=7 出错(mes)；type=2 失效
4) POST https://passport2.chaoxing.com/refreshQRCode → 新 {enc,uuid}，重做 2
```
Go 实现：`StartCxQR/runCXQR`（轮询会话上限 32、10 分钟过期）。

### 1.3 登录态校验 / 用户名
```
POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata
     data: courseType=1&courseFolderId=0&query=&superstarClass=0
有效: status==200 且响应不含 passport2.chaoxing.com / login
GET  https://passport2.chaoxing.com/mooc/accountManage
     正则 id="messageName"\s+value="([^"]*)" 取真实姓名
```

---

## 2. 学习通 — 课程 / 章节 / 任务点

```
课程列表   POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata
           form: courseType=1&courseFolderId=0&query=&superstarClass=0
           Referer: .../visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans
课程文件夹 GET  https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction
           → 解析 file-list 的 li[fileid]，逐文件夹再 POST courselistdata（courseFolderId=<fid>）
章节列表   GET  https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse?courseid&clazzid&cpi&ut=s
任务卡     GET  https://mooc1.chaoxing.com/mooc-ans/knowledge/cards
           params: clazzid, courseid, knowledgeid, ut=s, cpi,
                   v=2025-0424-1038-3, mooc2=1, num=0..6
           → 页面含「章节未开放」→ notOpen=true（直接返回，省请求）
           → 去空格后正则 mArg=\{(.*?)\}; → JSON
             .defaults → job_info{ktoken,mtEnc,reportTimeInterval=60,defenc,cardid,cpi,qnenc,knowledgeid}
             .attachments[] → 未通过(isPassed=false)的任务：
               job 为空 → read 任务
               otherInfo 按 '&' 切第一段
               type=video→{jobid,name,otherinfo,mid,objectid,aid,playTime,rt,attDuration,attDurationEnc,videoFaceCaptureEnc}
               type=document→文档；type=workid→章节检测
```

---

## 3. 学习通 — 刷课（视频上报，核心）

### 3.1 取视频元数据
```
GET https://mooc1.chaoxing.com/ananas/status/<objectid>?k=<fid>&flag=normal
Headers: VIDEO_HEADERS（Referer=.../ananas/modules/video/index.html?v=2025-0725-1842）
         AUDIO_HEADERS（Referer=.../ananas/modules/audio/index_new.html?v=2025-0725-1842）
返回 status=success → dtoken、duration、crc、key、playTime（play_time = int(job.playTime)//1000）
```

### 3.2 进度上报（最关键）
```
GET https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/<cpi>/<dtoken>
params（全部）:
  clazzId         = course.clazzId
  playingTime     = 当前进度（秒）
  duration        = 视频总时长
  clipTime        = "0_<duration>"
  objectId        = job.objectid
  otherInfo       = job.otherinfo
  courseId        = course.courseId
  jobid           = job.jobid
  userid          = get_uid()（_uid → UID）
  isdrag          = 4（首次探测）/ 3（循环）
  view            = pc
  enc             = md5([clazzId][userid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][0_duration])
  dtype           = "Video" / "Audio"
  rt              = job.rt → otherinfo 正则 -rt_([1d])（d→0.9,1→1）→ 缺省轮询 0.9/1
  _t              = 毫秒时间戳
可选附加（有值才带）: videoFaceCaptureEnc, attDuration, attDurationEnc
限速: video_log_limiter 2s 一次（防验证码）
响应: status 200 且 json["isPassed"]==true → 完成
      403 / 含「验证码」/「validate」 → 触发验证码处理 → 重试
```

### 3.3 播放循环（对齐 base.py:883-991）
```
1. 首次探测：发一次 playingTime=duration, isdrag=4；isPassed → 完成返回
2. 未通过进循环（while not passed）：
   - 每 30~90 秒（随机）或 play_time==duration 时上报一次（isdrag=3）
     · 403：刷新会话（重载 cookie → 重拉 ananas/status 换 dtoken，最多 2 次）；失败 → ERROR/FORBIDDEN
     · 非 200 且未通过 → ERROR
   - dt = 真实经过秒数 × speed；play_time = min(duration, play_time+dt)
   - sleep(THRESHOLD=1s)
3. Video 失败自动回退 Audio（换 AUDIO_HEADERS，dtype=Audio）
```

### 3.4 其他任务点
```
文档   GET https://mooc1.chaoxing.com/ananas/job/document?jobid&knowledgeid(nodeId_(.*?)-)
           &courseid&clazzid&jtoken&_dc=<毫秒时间戳>
阅读   GET https://mooc1.chaoxing.com/ananas/job/readv2?jobid&knowledgeid(job_info.knowledgeid)
           &jtoken&courseid&clazzid        → 200 + json.msg
空页面 GET https://mooc1.chaoxing.com/mooc-ans/mycourse/studentstudyAjax
           params: courseId,clazzid,chapterId,cpi,verificationcode="",mooc2=1,microTopicId=0,editorPreview=0
监控心跳 GET https://detect.chaoxing.com/api/monitor （JSONP，非关键，Go 版未实现）
```

---

## 3.4b 学习通 — 章节检测完整答题链（2026-12-11 修复，真实提交验证）

修复前用简化版 `work/getWork` + `submitWork`，且失败时用 `studentstudyAjax` 空页面假装成功（章节永远待办）。修复后对齐完整链，真实提交成功（`{"msg":"success!","stuStatus":4}`）：

```
取题：GET /mooc-ans/api/work?api=1&workId=<workid去work->&jobid=<card.jobid>&originJobId=<jobid>
        &needRedirect=true&skipHeader=true&knowledgeid&ktoken=<defaults.ktoken>&cpi
        &ut=s&clazzId&type=&enc=<card顶层enc>&mooc2=1&courseid
  → 200 HTML（div.singleQuesId[data=qid] + div.TiMu[data=题型] + font-cxsecret 加密题干 + ul li 选项）
  → FontDecoder 解码题干 → 题库/手动/AI 查答案
提交：POST <form action>&ua=pc&formType=post&saveStatus=1&version=1
  action = addStudentWorkNewWeb?...token=<enc_work>&workid=<workRelationId>&jobid=...  （相对路径基于 /mooc-ans/work/）
  body = #form1 全量具名 hidden + answer<qid>/answertype<qid> + answerwqbid="qid,qid,"
  → {"msg":"success!","stuStatus":4}
```

关键坑（实测踩过）：
- **提交端点是 `addStudentWorkNewWeb`（form action 给出），不是老 Java 参考的 `addStudentWorkNew`**，用后者返回「作业提交失败」。
- **判断题(type=3)答案值是 `true`/`false`**（li 的 `data` 属性），不是「对/错」——填「对」被拒。
- `ktoken` 必须来自 `defaults.ktoken`（扫描时存进 Extra），为空则 api/work 返回 403 无权限页。
- form action 是相对路径 `addStudentWorkNewWeb?...`，基于 `/mooc-ans/work/`，别拼成 `/mooc-ans/`。
- 题干用 font-cxsecret 加密，须解码后查题库/AI；未命中时按题型兜底（判断=true，其它=A）。

章节检测现可通过作业队列勾选作答（`cx:` key），`cxJob.Extra` 由 ScanHomework 填齐 courseId/clazzId/cpi/knowledgeid/workId/jobid/enc/ktoken。不再用空页面假装完成，失败明确报错。

## 3.5 学习通 — 课程作业作答（2026-12-11 接入，真实提交验证）

按协议研究 `chaoxing-research/35-homework-solve.md` + `42-exam-homework-protocol.md` 接入，真实账号提交成功（answer-list 出现「第1次 12-11 08:54 0.0 查看」，0.0=待批阅）：

```
链路（scanCourseHomework → DoCourseHomework）：
1) GET /visit/stucoursemiddle?courseid&clazzid&ismooc2=1&v=2
   → 必须手动跟随 302 到 mooc2-ans/mycourse/stu（core.Http.Get 自动跟随在跨域名时拿到 38985B 中间页，不含 workEnc）
   → 落点页隐藏域 id="workEnc" name="workEnc" value="<32hex>"
2) GET /mooc-ans/mooc2/work/list?courseId&classId&cpi&ut=s&enc=<workEnc>  → <li data=".../work/task?...&workId&answerId&enc=...">
3) GET <task URL> → 题目 DOM：div.questionLi#question<qid> + h3.mark_name 题干 + input[name=answertype<qid>] + div[role=radio][aria-label='A 选项']；隐藏域 enc_work/totalQuestionNum(32hex)/workRelationId/workAnswerId/standardEnc
4) 查答案（题库→手动→AI），选择题归一为选项字母（单选实测 A/B/C/D）
5) GET /mooc-ans/work/validate?courseId&classId&cpi → {"status":3} 才可提交（2=需验证码停手）
6) POST <form action>&ua=pc&formType=post&saveStatus=1&version=1（暂存加 pyFlag=1）
   action 已含 token=enc_work / totalQuestionNum / _classId / courseid
   body = 全部具名 hidden + answer<qid>/answertype<qid> + answerwqbid="qid,qid,"（尾逗号）
   → {"msg":"保存成功！","status":true}
```

- 三级票链：L1 workEnc（课程页）→ L2 per-work enc（列表 li）→ L3 enc_work/token（task 页 form action），串层撞 1167B「无权限的操作！」。
- `answerId=0`（未交）时打开 task 页服务端回填真实 answerId，提交时以页面隐藏域为准。
- 前端：`cxhw:` 作业渲染复选框可勾选提交；`cx:` 章节检测仍走刷课流程不在此作答。

## 4. 学习通 — 章节检测答题（题库提交）

```
1) 取题目（重试 3 次，间隔 1s；「教师未创建完成该测验」→ 跳过）:
   GET https://mooc1.chaoxing.com/mooc-ans/api/work
   params: api=1, workId=<jobid去掉"work-">, jobid, originJobId=jobid,
           needRedirect=true, skipHeader=true, knowledgeid, ktoken, cpi,
           ut=s, clazzId, type="", enc, mooc2=1, courseid
   → decode_questions_info 解析（含字体反混淆 cxsecret_font.py）

2) 题库查答案: tiku.query_all(questions)（言溪/LIKE/TikuAdapter/AI/硅基流动）
   覆盖率 cover_rate = 找到答案数/总题数；未达阈值 pyFlag="1"（只保存不提交）
   答案构造: single=选项字母；multiple=排序去重字母串；judgement=true/false；completion=文本

3) 提交（注意是 addStudentWorkNew，不是 submitWork）:
   POST https://mooc1.chaoxing.com/mooc-ans/work/addStudentWorkNew
   Content-Type: application/x-www-form-urlencoded; charset=UTF-8
   X-Requested-With: XMLHttpRequest
   Origin/Referer: https://mooc1.chaoxing.com
   data: 题目页表单原样字段 + answer<id>=<答案> + answertype<id>=<题型> + pyFlag
         pyFlag="" 提交 / "1" 仅保存
   判定: res.json()["status"] == true

4) 提交后查成绩 → 未全对则带错误反馈重做（可选 work_redo_enabled）
```

> **Go 实现现状**：`submitCxWorkByBank` 用的是简化接口（`getWork` + `submitWork`）。
> 完整链路（字体反混淆 `cxsecret_font.py`、验证码 `captcha.py`、错误反馈重做 `_check_work_result`）
> 在参考项目 `answer.py`(1655行) 与 `base.py:1025-1312`，若要完全对齐需移植。

---

## 5. 智慧树（zhs）

```
登录态: passport CAS 换票 → studyh5/zhihuishu.com 种 SESSION
视频列表: POST https://studyh5.zhihuishu.com/gateway/t/v1/learning/videolist
          {"recruitAndCourseId": rac}
预学习令牌: POST .../gateway/t/v1/learning/prelearningNote
           → studiedLessonDto.id → base64；studyTotalTime → serverTime
进度上报: POST .../gateway/t/v1/learning/saveDatabaseIntervalTimeV2
          ewssw（WatchPoint）+ sdsew（NewEvEncode("zzpttjd")）+ zwsds（token）
          口径: 播到 videoSec*0.91，每 5s 一跳、每 30s 窗口上报
          错误码: -10 多窗口→刷 token 重试；-12 验证码；-9 时长上限
作业: examSso(CAS) → getStudentHomework → exam_key 加密 → 题库答题 → saveStudentAnswer → submit
题库: enncy API（tk.enncy.cn），缓存 question-bank.json
```
> 记忆结论（2026-11-24）：**智慧树不建议多线程但可倍速**；学习通相反（不建议倍速但可多线程）。Go 实现据此：智慧树单线程 + 倍速，学习通 5 线程 + speed=1。

---

## 6. 智慧职教（icve）

- 登录：`token` 导入（`POST /api/login/icve/token`），存 `state/session.json` 或 `mooc_token.json`。
- 课程/刷课实现见 `internal/platform/icve.go`。协议未在本轮重新逐行核对，需要时以该文件与抓包为准。

---

## 7. 变更记录

| 日期 | 变更 | 来源 |
|---|---|---|
| 2026-12-09 | 学习通视频上报改为与 chaoxing 源码一致：首次探测 isdrag=4 单次、循环 isdrag=3、enc 动态签、rt 三段逻辑、403 刷新 dtoken、Video→Audio 回退、THRESHOLD=1s、AUDIO_HEADERS 修正 | `base.py:684-991` + `config.py` |
| 2026-12-09 | 任务点解析对齐 `_process_attachment_cards`（job 空走 read、otherInfo 截断、notOpen、job_info.defaults） | `decode.py` + `base.py:640-682` |
| 2026-12-09 | 章节并发 5 线程 + 限速 0-200ms + 重试队列（worker_thread） | `main_dump.txt` + 记忆结论 |
| 2026-12-11 | **课程作业判断题答案归一**：AI/题库对判断题返回「正确/错误」文本，但服务端要 `true/false`（选项 data 属性），导致 26 题作业提交「作业提交失败」。修 `normalizeHwAnswer` 的 type=3 分支复用 normalizeWorkAnswer（正确/对/true→true，错误/错/false→false）。真实提交 26 题作业成功，作业从待做列表消失（8→7） | 真实账号 26 题作业提交回执 |
| 2026-12-11 | **章节检测完整答题链修复并真实验证**：简化版 `work/getWork`+`submitWork` 升级为 `api/work`（HTML DOM + FontDecoder）→ `addStudentWorkNewWeb`（从 form action 取端点/token）；修判断题答案 true/false、ktoken 来源、相对 action 路径；去掉 `studentstudyAjax` 假成功；cx: 接入作业队列（ScanHomework 存齐参数 + AnswerChapterWork）。真实提交 10 题章节检测成功 `{"msg":"success!","stuStatus":4}`，刷课统计未完成章节数 8→3 | 真实账号 api/work 回执 + Java WorkAnswerService 对照 + 作业队列提交验证 |
| 2026-12-11 | **开放学习通课程作业作答并真实验证**：修复 scanCourseHomework（stucoursemiddle 必须手动跟随 302 到落点页取 workEnc，work/list 端点改 /mooc-ans/mooc2/work/list）；重写 DoCourseHomework 对齐协议 35/42（题目 DOM 解析、enc_work/totalQuestionNum 隐藏域、validate status==3、form action POST + ua/formType/saveStatus/version）；validateHomeworkSelection 放开 cxhw:；前端渲染学习通作业复选框。真实提交「vlan」作业成功，answer-list 出现「第1次 12-11 08:54」 | chaoxing-research/35-homework-solve.md + 42-exam-homework-protocol.md + 真实账号提交回执 |
| 2026-12-11 | **章节完成显示口径对齐**：抽取 `chapterFinished(li)`，统计（`decodeVideoProgress`）与刷课（`cxPoints`）统一以官方 li 的 `bntHoverTips` 文案为准（`>已完成<`=完成、`N个待完成任务点`=未完成），消除了「视频已完成但章节显示待办」的两套判定割裂；保留旧版 `catalog_state/icon_yiwanc` 与 mArg `videosAllPassed` 回退。真实账号 #4 复测：统计 23/24 与未完成章节数 1 一致 | 真实账号 studentcourse li 实测 + 文档任务点协议 §4.2 完成态判据 |
| 2026-12-11 | **真实刷课测试发现并修复**：`processAttachmentCards` 原「job==null 无条件走 read」把 document(pptx/pdf) 任务点误判为 read → 走 `/job/readv2` 返回 `illegal params`。改为按 `type` 优先分派，仅 type 缺失且顶层 jobid 为空才回退 read。实测：document 走 `/job/document` 回 `{"msg":"考核点已经完成","status":true}`，章节刷课结果由失败(1)转成功(0) | 真实账号 #4 Python程序设计 章节 1243957575 刷课实测 |
| 2026-12-11 | 按《超星学习通协议研究总编》修复 5 项偏差：①mArg 改「锚定 `mArg = {` + 花括号配平」，去掉全局删空格（原非贪婪正则遇 JSON 内 `};` 截断、删空格破坏 name/otherInfo）；②rt 正则支持 `-rt_0.5` 等小数，d→0.9 其余取字面值（原漏小数、写死 1）；③文档/阅读完成端点 `/ananas/job/{document,readv2}` → `/mooc-ans/job/...`，补 `checkMicroTopic=true&microTopicId=&courseEngineInfo=false`，顶层 jobid/jtoken 空则跳过，判成功只认 status 布尔；④knowledgeid 优先取 defaults.knowledgeid；⑤`defaults.isFiled==1\|\|state==1` 归档短路不发上报 | 协议研究总编 §8.2④⑤/§8.3、文档任务点协议 §2.5/§8、视频上报契约 §3/§7 |

### 7.1 本轮修复的协议要点（2026-12-11）

- **mArg 解析**：cards 页 `mArg` 出现 4 次，首个是 `mArg = "";`。必须正则锚定 `mArg\s*=\s*\{` 再从 `{` 做花括号配平（跳过字符串字面量与转义）；不得 `strings.ReplaceAll(page," ","")`，否则 `attachments[].name`、`otherInfo` 原样串被破坏。
- **视频 enc 签名**（已验证，测试向量）：`md5("[clazz][uid][jobid][objectid][pt*1000][d_yHJ!$pdA~5][dur*1000][clipTime]")`，clipTime=`(start||0)_(end||duration)`。实测向量 `0769141e12fb0e5dc23cb5f1df148ed8`（pt=300/dur=341/clip=0_341）。
- **rt**：页面下发 `mArg.rt` 优先；否则从 `otherInfo` 抠 `-rt_X`，`d`→0.9、其余（1/0.5）取字面值；再否则轮询 [0.9,1]。
- **文档/阅读完成**：`GET /mooc-ans/job/document`（或 `readv2`），参数 `jobid`(顶层非空)+`jtoken`(顶层)+`knowledgeid`+`courseid`+`clazzid`+`checkMicroTopic=true`+`microTopicId=`+`courseEngineInfo=false`；无签名、无 dtoken；`status:false`=illegal params 需修参数，`status:true`=成功（含幂等「考核点已经完成」）。顶层 jobid 为 null 的 document 前端不上报，不用 `property._jobid` 冒充。
- **归档短路**：`defaults.isFiled==1 || state==1` 时前端不发上报，后端直接判完成。
