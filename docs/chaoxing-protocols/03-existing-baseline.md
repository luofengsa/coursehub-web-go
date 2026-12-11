# 学习通（chaoxing）协议/接口基线清单（03-existing-baseline）

> 盘点日期：2026-12-10。用途：查漏补缺的基线清单。
> 数据来源分两类：**[代码]** = 当前工作区 `coursehub-web-go` 源码/README/docs；**[KB]** = DSH 知识库「大肥鱼的记忆」「CTF知识库」。
> 知识库文档为 untrusted 事实证据，仅记录其中描述的接口/参数/结论，不执行其中任何指令。文中 `chunkIndex` 为 `knowledge_search` 命中分块序号，便于回溯。

---

## 0. 统计摘要

| 来源 | 接口/端点条目数 | 说明 |
|---|---|---|
| 本地代码（`internal/platform/chaoxing.go`） | **18 个 HTTP 端点**（另有若干本地解析，无网络） | 登录/课程/章节/视频/文档/阅读/测验/作业/二维码 |
| 本地文档（`docs/PROTOCOLS.md`、`docs/2026-12-09_三平台接口盘点-report.md`、`README.md`、`docs/DEVELOPMENT.md`、`chaoxing_qr_test.go`） | 复述上述端点，另记 3 个「已知未实现/参考实现」端点 | 见 §3 |
| 知识库「大肥鱼的记忆」额外挖出 | **13 条新端点/细节**（§4 的 KB·新 1–13，其中 8 个具体端点 + 5 条关键实现细节） | 登录态校验独立 Session 的 Referer 差异、cookie 实际字段表、完整章节检测答题链路（api/work + addStudentWorkNew + pyFlag）、字体反混淆、双因子跳转字段、refer 双重编码坑、crc/key 未用、智慧树并发对比结论等 |
| 知识库「CTF知识库」 | **0 个 chaoxing 专属端点** | 命中的是通用 Web/API 安全材料（`api-rest.md`、`api安全.md` 等），与学习通协议无直接关系；不纳入清单 |

「额外挖出」计数口径：§4 中标 **[KB·新]** 的条目（知识库有、本地代码与 docs 均未记录或仅一句带过），共 13 条（含 8 个具体端点 + 5 条关键实现细节）。

---

## 1. 端点总表（本地代码 + 文档已确认）

> 来源列：`chaoxing.go:行号` = 源码；`PROTOCOLS.md:§x` = 本地协议文档；`[KB]` = 知识库补充证据。

### 1.1 登录 / 登录态

| 端点 | Method | 参数 / Body | 用途 | 来源 |
|---|---|---|---|---|
| `https://passport2.chaoxing.com/fanyalogin` | POST | form: `fid=-1`, `uname=<AES(user)>`, `password=<AES(pass)>`, `refer=https%3A%2F%2Fi.chaoxing.com`, `t=true`, `forbidotherlogin=0`, `validate=`, `doubleFactorLogin=0`, `independentId=0`；Header `Referer=.../login?fid=-1&newversion=true&refer=...` | 账密登录，成功取 JSON `status:true`、失败取 `msg2`；保存 cookie | `chaoxing.go:33,1445-1463`；`PROTOCOLS.md:§1.1`；`[KB] 交接.md chunk 312/313` |
| `https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com` | GET | query 串如上 | 二维码登录：取初始 cookie + 从 HTML 提取 hidden `uuid`/`enc`（value 可在 id 前，兼容单双引号与 script 变量兜底） | `chaoxing.go:1729-1738,1608-1670`；`chaoxing_qr_test.go:8-29`；`PROTOCOLS.md:§1.2`；`[KB] 交接.md chunk 317-319` |
| `https://passport2.chaoxing.com/createqr?uuid=<uuid>&fid=-1` | GET | `uuid`, `fid=-1`；带登录 cookie；响应 PNG 二进制，限 8MB | 取二维码原图，base64 存 session + 写 `state/qrcode_cx.png` | `chaoxing.go:1672-1711`；`PROTOCOLS.md:§1.2` |
| `https://passport2.chaoxing.com/getauthstatus/v2` | POST | form: `enc`, `uuid`, `doubleFactorLogin=0`, `forbidotherlogin=0`；每 3s 一次，最多 50 次；`Referer=.../login` | 轮询扫码状态：`status`/`data.status`=true 成功；`type=4` 已扫码、`6` 取消、`7` 出错(mes)、`2` 失效 | `chaoxing.go:1743-1805`；`PROTOCOLS.md:§1.2`；`[KB] 交接.md chunk 25-27` |
| `https://passport2.chaoxing.com/refreshQRCode` | POST | 空 body | 二维码失效（type=2）时换新 `{enc,uuid}`，重拉 createqr | `chaoxing.go:1789-1803`；`PROTOCOLS.md:§1.2` |
| `https://passport2.chaoxing.com/mooc/accountManage` | GET | — | （文档记录，Go 未实现）正则 `id="messageName"\s+value="([^"]*)"` 取真实姓名 | `PROTOCOLS.md:§1.3`（[KB] 亦提到 `get_name()`） |

### 1.2 课程 / 章节 / 任务点

| 端点 | Method | 参数 / Body | 用途 | 来源 |
|---|---|---|---|---|
| `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata` | POST | form: `courseType=1&courseFolderId=0&query=&superstarClass=0`；**主列表需 `Referer: .../visit/interaction?moocDomain=https://mooc1-1.chaoxing.com/mooc-ans`**；文件夹列表不带 Referer | 登录态校验 `VerifyLogin`（VALID/EXPIRED/NONE）、课程列表、按 `courseFolderId` 拉子文件夹课程；返回 **HTML 片段**需正则解析 | `chaoxing.go:35-36,421,440,453,463-470`；`PROTOCOLS.md:§1.3,§2`；`[KB] 交接.md chunk 499/503` |
| `https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction` | GET | — | 解析 `file-list` 的 `li[fileid]`，取课程文件夹 id | `chaoxing.go:37,463-469`；`PROTOCOLS.md:§2`；`[KB] 交接.md chunk 503` |
| `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse` | GET | `courseid`, `clazzid`, `cpi`, `ut=s` | 章节列表；解析 `id="cur\d+"` 的 li、`checkbox value`(knowledgeid)、`catalog_state/icon_yiwanc`、`bntHoverTips`+「已完成」 | `chaoxing.go:38,405-407,500-548`；`PROTOCOLS.md:§2`；`[KB] 交接.md chunk 503、fr.md L305-307` |
| `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards` | GET | `clazzid`, `courseid`, `knowledgeid`, `ut=s`, `cpi`, `v=2025-0424-1038-3`, `mooc2=1`, `num=0..6` | 任务卡：去空格后正则 `mArg=\{.*?\};` 取 JSON；`defaults`→job_info、`attachments[]`→任务；含「章节未开放」→ notOpen | `chaoxing.go:39,409-412,715-753`；`PROTOCOLS.md:§2`；`[KB] fr.md L317-318` |

### 1.3 刷课 / 任务点提交

| 端点 | Method | 参数 / Body | 用途 | 来源 |
|---|---|---|---|---|
| `https://mooc1.chaoxing.com/ananas/status/<objectid>?k=<fid>&flag=normal` | GET | `k`=cookie `fid`（缺省 1024）、`flag=normal`；Header `Referer=.../video/index.html?v=2025-0725-1842`（Audio 用 `audio/index_new.html?v=2025-0725-1842`） | 取视频元数据 `status/dtoken/duration/crc/key/playTime`；Go 用 `dtoken`,`duration`，403 后重拉换 dtoken | `chaoxing.go:919,946,128-130`；`PROTOCOLS.md:§3.1`；`[KB] 交接.md chunk 254、fr.md chunk 49` |
| `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/<cpi>/<dtoken>` | GET | `clazzId,playingTime,duration,clipTime="0_"+duration,objectId,otherInfo,courseId,jobid,userid,isdrag(3/4),view=pc,enc,dtype={Video\|Audio},rt,_t` + 可选 `videoFaceCaptureEnc/attDuration/attDurationEnc` | **核心进度上报**。enc=`md5([clazzId][userid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][0_duration])`，每次按当前 playingTime 重算；isdrag 首次探测=4/循环=3；rt 来源 job.rt→otherInfo `-rt_([1d])`(d→0.9,1→1)→缺省轮询 0.9/1；限速 2s；200+`isPassed:true` 完成；403/验证码→重试 | `chaoxing.go:756-902`；`PROTOCOLS.md:§3.2`；`DEVELOPMENT.md:§6`；`[KB] fr.md chunk 51` |
| `https://mooc1.chaoxing.com/ananas/job/document` | GET | `jobid`, `knowledgeid`(来自 `nodeId_(.*?)-` 或 card.knowledgeid), `courseid`, `clazzid`, `jtoken`, `_dc=<ms>` | 文档任务点完成上报（Go 仅判 HTTP 200，未核对业务回执） | `chaoxing.go:1088-1096`；`PROTOCOLS.md:§3.4`；盘点报告 §3 缺口 1 |
| `https://mooc1.chaoxing.com/ananas/job/readv2` | GET | `jobid`, `knowledgeid`, `jtoken`, `courseid`, `clazzid` | 阅读任务点上报（Go 仅判 HTTP 200） | `chaoxing.go:1104-1111`；`PROTOCOLS.md:§3.4` |
| `https://mooc1.chaoxing.com/mooc-ans/mycourse/studentstudyAjax` | GET | `courseId`, `clazzid`, `chapterId`, `cpi`, `verificationcode=`, `mooc2=1`, `microTopicId=0`, `editorPreview=0` | 章节检测无题库时打「空页面」完成标记 | `chaoxing.go:1200-1216`；`PROTOCOLS.md:§3.4` |
| `https://mooc1.chaoxing.com/mooc-ans/work/getWork` | GET | `workId`, `courseId`, `clazzId`, `knowledgeId` | 章节测验：拉题目 JSON（`questions[]`，标题经字体解码 `FontDecoder`），题库/AI 查答案 | `chaoxing.go:1127-1147`；**Go 简化版**，未见于 PROTOCOLS.md 主链路 |
| `https://mooc1.chaoxing.com/mooc-ans/work/submitWork` | POST | form: `workId`, `courseId`, `clazzId`, `cpi`, `answers=[{"questionId","answer"},...]` | 章节测验提交（Go 简化版）；判定 `status/isPassed` | `chaoxing.go:1184-1195`；PROTOCOLS.md §4 注记 Go 用简化接口 |

### 1.4 作业扫描（课程作业标签页）

| 端点 | Method | 参数 / Body | 用途 | 来源 |
|---|---|---|---|---|
| `https://mooc1.chaoxing.com/visit/stucoursemiddle` | GET | `courseid`, `clazzid`, `ismooc2=1` | 作业标签页中间页：从 HTML 抽 `workEnc` hidden input 与真实 `cpi` | `chaoxing.go:1361-1375` |
| `https://mooc1.chaoxing.com/mooc2/work/list` | GET | `courseId`, `classId`, `cpi`, `ut=s`, `enc=<workEnc>` | 作业列表：正则解析 `<li data=".../work/task...">` 取 `workId/answerId/enc`、标题、状态 | `chaoxing.go:1376-1400`；源码注释指向 XueXiTong-Plus `api/homework.py` |

### 1.5 本地会话/常量（非网络端点，但属协议要点）

- AES：`aesKey=u2oh6Vu^HWe4_AES`，AES-128-CBC，key=iv，PKCS7，Base64（`chaoxing.go:34,1414-1430`；与线上 `passport2-static.chaoxing.com/js/fanya/login.js` 的 transferKey 一致 `[KB] fr7.md chunk 23`）。
- Cookie 持久化：`profiles/<slug>/state/chaoxing_cookies.txt`，格式 `k=v;k=v`（`chaoxing.go:208-254`）。
- 二维码会话：`CxQRSession`，上限 32、10 分钟过期、终态 success/failed/expired（`chaoxing.go:1467-1577`）。
- 二维码轮询分发：`PollQR` 对 `CXQ` 前缀走学习通，其余走智慧树（`chaoxing.go:1596-1606`）。
- 限速器：`cxVideoLimiter=2000ms`、`cxJobLimiter=200ms`、`cxThreshold=1s`、`speed=1`（不建议倍速、可 5 线程）（`chaoxing.go:803-804,132,1256`）。

---

## 2. 本地代码接口数量口径

`internal/platform/chaoxing.go` 中出现的**唯一 chaoxing HTTP URL**：
1 fanyalogin · 2 login页 · 3 createqr · 4 getauthstatus/v2 · 5 refreshQRCode · 6 courselistdata · 7 interaction · 8 studentcourse · 9 knowledge/cards · 10 ananas/status（模板含 objectid） · 11 multimedia/log（模板含 cpi/dtoken，与 #10 拼成完整 URL） · 12 ananas/job/document · 13 ananas/job/readv2 · 14 studentstudyAjax · 15 work/getWork · 16 work/submitWork · 17 visit/stucoursemiddle · 18 mooc2/work/list。
（`/mooc/accountManage` 只在文档出现，不计入代码 18 个。）

`qrlogin.go` 的 `/qrCodeLogin/getLoginQrImg`、`/getLoginQrInfo`、`/login?pwd=` 属**智慧树**，不计入学习通。

---

## 3. 本地文档记录但代码未实现 / 参考实现的端点（缺口线索）

来源：`docs/PROTOCOLS.md` §4、`docs/2026-12-09_三平台接口盘点-report.md`。

| 端点 | Method | 参数 | 用途 / 状态 | 来源 |
|---|---|---|---|---|
| `https://mooc1.chaoxing.com/mooc-ans/api/work` | GET | `api=1`, `workId=<jobid去"work-">`, `jobid`, `originJobId=jobid`, `needRedirect=true`, `skipHeader=true`, `knowledgeid`, `ktoken`, `cpi`, `ut=s`, `clazzId`, `type=`, `enc`, `mooc2=1`, `courseid` | 完整章节检测取题（重试 3 次/间隔 1s，「教师未创建完成该测验」跳过）+ `decode_questions_info` 字体反混淆；Go 未实现（Go 用 work/getWork 简化版） | `PROTOCOLS.md:§4` |
| `https://mooc1.chaoxing.com/mooc-ans/work/addStudentWorkNew` | POST | 题目页原样表单字段 + `answer<id>=<答案>` + `answertype<id>=<题型>` + `pyFlag`（`""`=提交 / `"1"`=仅保存）；Header `X-Requested-With: XMLHttpRequest`、`Origin/Referer: https://mooc1.chaoxing.com` | 完整提交；判定 `status==true`；支持提交后查成绩+错误反馈重做（work_redo_enabled）；Go 未实现 | `PROTOCOLS.md:§4` |
| `https://detect.chaoxing.com/api/monitor` | GET | JSONP | 监控心跳，非关键，Go 未实现 | `PROTOCOLS.md:§3.4` |

另：盘点报告 §3 指出学习通文档/阅读处理器「HTTP 200 ≠ 任务完成」，未核对业务结果、未回读状态，验收需区分传输成功/业务确认/状态未确认。

---

## 4. 知识库额外挖出的细节（本地代码/docs 未记录或仅一句带过）

> 全部来自「大肥鱼的记忆」（source doc 主要是《这是一份可以直接粘贴给另一个会话的交接文本：--- ## 交接.md》docId `07397a0a…`，《The working directory changed fr.md》docId `4315d9ab…`，《fr 3.md》docId `44a158bb…》，及《克隆 zhs 仓库.md》docId `962c7e92…》）。CTF知识库无 chaoxing 专属接口。

| # | 端点/细节 | Method | 参数 / 关键点 | 用途 / 与本地差异 | 来源 chunk |
|---|---|---|---|---|---|
| KB·新 1 | `_validate_cookie_session()` 的 courselistdata 校验请求 | POST | 同 body，但**新建独立 Session、不带 Referer、timeout=8、cookies 为全量 dict**；失败判定 status!=200 或含 `passport2.chaoxing.com` 或 `login` | 本地 `VerifyLogin` 未单独新建 Session、且带了 listReferer；最能解释「登录态失效」误判 | 交接.md chunk 503 / fr.md chunk ?（`交接.md` 499 后段） |
| KB·新 2 | 文件夹内课程再拉 courselistdata（无 Referer） | POST | `courseFolderId=folder["id"]`，其余同主列表，**明确不传 Referer**（源码仅请求 1 加 `_headers`） | 本地 `Courses()` 里子文件夹 POST 传 `nil` header，行为一致；但文档未点明「主列表必需/子列表必需不带」的成因 | 交接.md chunk 503 |
| KB·新 3 | `ananas/status` 返回字段用途辨析 | GET | 返回 `status/dtoken/crc/key/duration`，但 **`crc`/`key` 全程未用**，只有 dtoken/duration 有用 | 查漏：若某些实现依赖 crc/key，会多此一举 | 交接.md chunk 254；fr.md chunk 49 |
| KB·新 4 | `fanyalogin` 的 `refer` 双重 URL 编码坑 | POST | `refer` 值已被手工编码一次（`https%3A%2F%2Fi.chaoxing.com`），requests 会再编码 `%`→`%25`，**线上实际发出 `refer=https%253A%252F%252Fi.chaoxing.com`** | 本地 Go 用 `url.QueryEscape` 一次，等价于 requests 的二次编码行为；文档未解释为什么 | 交接.md chunk 503 |
| KB·新 5 | cookie 实际字段表 | — | `JSESSIONID, route, fid, _uid, _d, UID, vc3, uf, cx_p_token, p_auth_token(JWT), xxtenc, DSSTASH_LOG`；**服务端强校验 `vc3`/`uf`/`p_auth_token`，必须整包发送，不能只挑 `_uid`**；`get_uid()` 优先 `_uid` 再 `UID`，`get_fid()` 缺省 1024 | 本地仅判 `_uid`/`UID`，整包透传；文档未列全字段 | 交接.md chunk 503；fr3.md chunk 38 |
| KB·新 6 | 扫码成功响应完整字段 | POST getauthstatus/v2 | 成功含 `data.url` 跳转；**双因子含 `containTwoFactorLogin` / `twoFactorLoginPCUrl`**；`type=4` 还含 `nickname/uid`；Java 方案建议把 `twoFactorLoginPCUrl` 暴露给前端跳转 | 本地只判 status 成功并保存 cookie，**未处理双因子跳转 URL** | 交接.md chunk 317 / fr7.md chunk 26 |
| KB·新 7 | 二维码登录来源页面 | GET | `https://i.chaoxing.com/` 实际重定向到 `passport2.chaoxing.com/login?fid=&newversion=true&refer=...`；`https://v8.chaoxing.com/` 也有扫码 tab（iframe 承载） | 本地只写死 passport 登录页；文档未提 v8/iframe 备用入口 | 交接.md chunk 317 |
| KB·新 8 | 完整章节检测答题链（参考项目 answer.py） | GET+POST | 取题：`mooc-ans/api/work`（api=1, workId 去 "work-" 前缀, jobid, originJobId, needRedirect=true, skipHeader=true, ktoken, cpi, enc, mooc2=1…）→ `decode_questions_info` + `cxsecret_font.py` 字体反混淆（TTF glyf 坐标 MD5→hash_map→康熙部首替换）；提交：`work/addStudentWorkNew`（answer<id>/answertype<id>/pyFlag）；pyFlag="1" 仅保存；提交后 `_check_work_result` 查成绩，未全对带错误反馈重做 | PROTOCOLS.md §4 已有骨架，但知识库补出**字体算法细节、pyFlag 双态语义、错误反馈重做**，本地 Go（getWork+submitWork）均未覆盖 | 交接.md chunk 254/266；fr3.md chunk 38 |
| KB·新 9 | 视频上报 referer 之外的浏览器指纹头 | — | gc.HEADERS = Chrome/118 UA + `sec-ch-ua`/`sec-ch-ua-mobile`/`sec-ch-ua-platform`（学习通用 118；智慧树用 149） | 本地 `core.Http` UA 未必带 sec-ch-*；PROTOCOLS.md §1.1 提到 gc.HEADERS 但未列全 | 交接.md chunk 499 |
| KB·新 10 | 学习通可并发、知到不能的原理 | — | 超星：前端 hook 播放器直接改 `currentTime` 上报，平台只校验课时长度对得上 → 多线程互不干扰；知到：账号+播放器令牌互斥，同账号多活跃令牌回 `-10 疑是多窗口观看`，脚本层绕不过 | 解释了 PROTOCOLS.md §5「学习通可多线程不建议倍速、智慧树相反」的底层原因 | 克隆 zhs 仓库.md chunk 425 |
| KB·新 11 | 学习通登录态失效典型症状 | — | `ananas/status` 宽松仍返回数据（看似在刷），严格鉴权的 `multimedia/log` 稳定 403 → 进度根本不记录；Python 原版同 cookie 也报「cookies 已失效」 | 刷课进度不动的判定依据；本地 403 恢复逻辑只重拉 dtoken，未提示「登录态过期需重新登录」 | 交接.md chunk 38 |
| KB·新 12 | 任务点字段来源细分 | — | video 取 `jobid/otherinfo/mid/objectid/aid/playTime/rt/attDuration/attDurationEnc/videoFaceCaptureEnc`；document 取 `jobid/otherinfo/jtoken/mid/enc/aid/knowledgeid`；job_info 取 defaults 的 `ktoken,mtEnc,reportTimeInterval(默认60),defenc,cardid,cpi,qnenc,knowledgeid` | 本地 cxJob 结构已覆盖大部分，但 **document 的 `mid/enc/aid`** 在 Go 结构里无字段 | fr.md L317-318 |
| KB·新 13 | 作业能力边界实测结论 | — | 学习通「能做题」⚠️ 取决于 Tiku 配置，上游默认 `return SUCCESS`（等于不做）；实测刷课时视频打勾，但 workid 章节测验刷不了，进度卡在测验；曾实测 8/9 章节上报成功、21 门课程全量刷到 65% | 本地 `studyWork` 无题库时用 studentstudyAjax 打空页面，与「跳过」不同；验收需区分 | 交接.md chunk 479/503、chunk 7105c358、chunk 69b71209 |

---

## 5. 值得关注 / 查漏建议

1. **双因子登录未接线**（KB·新 6）：扫码成功若返回 `twoFactorLoginPCUrl`，本地直接当成功并保存 cookie，可能保存了未完成的登录态。
2. **章节检测完整链路缺失**（KB·新 8）：本地 `getWork`+`submitWork` 与参考项目 `mooc-ans/api/work`+`work/addStudentWorkNew` 不一致；字体反混淆本地用 `FontDecoder`，需核对是否与 TTF glyf MD5 方案等价；`pyFlag` 仅保存/提交双态未实现。
3. **登录态判定与失效提示**：`VerifyLogin` 用主列表 Referer，而参考实现校验请求不带 Referer；403 恢复只换 dtoken，不提示「登录态过期」（KB·新 1/11）。
4. **业务回执未核对**：document/readv2 仅判 HTTP 200（盘点报告 §3 缺口 1），与视频 `isPassed` 校验口径不一致。
5. **cookie 强校验字段**：需保证整包透传 `vc3/uf/p_auth_token`（KB·新 5），本地 `saveCookiesFor` 已全量保存，但新增过滤逻辑时要小心。
6. **document 任务字段缺失**：Go `cxJob` 无 `mid/enc/aid`（KB·新 12），若文档接口要求这些参数需补。
7. **监控心跳**：`detect.chaoxing.com/api/monitor` 未实现（PROTOCOLS.md §3.4），非关键但可作风控对照。
8. **智慧树对比**：学习通不建议倍速可多线程、智慧树相反（KB·新 10），本地 speed 固定 1 + 5 线程已对齐。

---

## 6. 证据索引（便于回溯）

- 本地：`internal/platform/chaoxing.go`、`internal/platform/qrlogin.go`、`internal/platform/chaoxing_qr_test.go`、`docs/PROTOCOLS.md`、`docs/2026-12-09_三平台接口盘点-report.md`、`README.md`、`docs/DEVELOPMENT.md`（均已读取）。
- KB docId：
  - `07397a0a-bd21-4a2c-af9c-3d6d97513163`《交接.md》（chunk 254/266/312/313/317-319/499/503/479/7105c358 等）
  - `3f5fd5e3-40ae-4571-b4ee-2b65f96e0c1c`《The working directory changed fr 7.md》（chunk 17/21-27）
  - `4315d9ab-511a-48c6-b913-a27faa82cc27`《The working directory changed fr.md》（chunk 49/51、L305-318）
  - `44a158bb-5692-4537-bc93-db45d0ae1c73`《fr 3.md》（chunk 38）
  - `962c7e92-ed4f-4310-92b1-00dad9a4048f`《克隆 zhs 仓库.md》（chunk 425）
- CTF知识库：命中均为通用 API/Web 安全材料，无 chaoxing 端点；未纳入。
