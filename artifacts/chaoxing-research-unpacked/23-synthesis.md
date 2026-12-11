# 23 · 总览与交叉索引（本轮全部实测的收敛）

> 22 份报告 + 本轮 8 个并行 Agent 的实测，收敛成三张表：**什么已经证死**、**什么还是边界**、**仓库该怎么改**。

> **2026-12-10 22:16 增量**：新增 25 / 30 / 31 / 33 / 34 / 35 / 36 七份专题实测，并压成 **`37-brush-playbook.md`（刷课/考试/做题/签到 执行表 + 统一错误分流 + Rust 落地清单，先看这篇）**。
> 本轮三条推翻旧结论的定论：
> 1. **视频 403/9011 是端点级拒绝**：真 cpi+真 dtoken、真 cpi+伪造 `deadbeef`、seg=`0`、seg=courseId 四种组合全 403/2395~2398B `code=2`，只有路径段为空才 404/770B → 与 enc/dtoken/进度全无关，`initdatawithviewer`（恒 200/2B `[]`）救不回来；随后升级为 TCP RST。
> 2. **签到码明文可读**：`getPPTActiveInfo?activeId=` → 200/2469B 内含 `signCode="12589"`、otherId、openCheckFaceFlag；无码/错码 → 78B「验证失败！还剩N次…锁定1小时」（计数 4→3 递减），**正确码 → 18B「您已签到过了」**（码校验通过即进重复判定）。18B 有两种文案，必须比正文。
> 3. **文档任务点回执是 45B vs 39B**：成功 `{"msg":"考核点已经完成","status":true}`（45B，幂等）；非法参数 `illegal params`（39B，且参数校验先于状态判断）；`checkMicroTopic` 值不校验但**参数位缺失 → 202/4599B 风控提示页**。仓库 `job_receipt_ok`（`chaoxing.rs:500`）已正确按 `json.status` 判定，不会误判。
>


## 一、文档地图（按用途分四组）

| 组 | 文档 | 用途 | 可信度 |
|---|---|---|---|
| 协议底座 | 01 工作区协议盘点 / 03 公开协议 / 06 前端资产与入口 | 域名表、页面入口矩阵、前端 JS 清单 | A（可复核原文） |
| 认证与票据 | 09 认证与课程流 / 10 参数与签名矩阵 / 11 加密与签名 / 13 字段字典 | enc 三级传递、8 票据、字段字典 | A |
| 业务链路 | 07 课程与内容 / 08 签到深挖 / 14 任务点 / 15 作业考试 / 16 消息讨论 / 17 实时签到 / 18 mobilelearn / 19 资源下载 / 20 视频直播 | 每条链路的端点、参数、回执 | A/B（见各文末边界） |
| 实测与落地 | 05 流量证据 / 12 风控限流 / 21 实测回执与错误码 / 22 Rust 补丁清单 / 本文 | 错误码、体积指纹、改动点 | A |

## 二、已经证死的事实（可直接写代码，不必再探）

1. **票据是三级传递**：课程页 `enc=A` → 章节目录页下发 `enc=B` → 章节页必须用 B；用 A 得 `791B『无效的参数』`。8 个票据（enc/oldenc/enc2/workEnc/examEnc/openc/bbsid/showAIEnc）只在 153KB 完整课程页里，20KB 精简页只有 `enc`。
2. **活动列表必须逐课**：`activelist?fid&courseId&classId&showNotStartedActive=0`，空串课号 → 500 tengine；`fid` 值不校验但必须存在；不存在跨课一次拉全。19 门课 165 条活动，type 编码：2=签到族(86)、11=选人(32)、42=随堂练习(33)、5=讨论(5)、4=抢答(4)、43=投票(1)、45=通知(3)、74=签退(1)。
3. **任务点在 cards 页内联 JS 里**：`/mooc-ans/knowledge/cards?...`（Referer 必须是章节页）→ `mArg.attachments[]`。只有 video(22 键) 与 document(9 键) 两类，任务点数 = `attachments.length`（DOM 里的 `ans-job-icon` 恒 5 次，是脚本文本，不能数）。
4. **文档打卡可一次 GET 完成**：`/mooc-ans/job/document?jobid&knowledgeid&courseid&clazzid&jtoken&checkMicroTopic=true`，无任何签名；顶层 `jobid` 存在 → `200 status:true msg:知识点/考核点已经完成`；顶层 `jobid` 为 null → 前端 `isJob()` 恒 false，**根本不发请求**，`property._jobid` 顶替无效（39B `illegal params`）。
5. **视频上报参数已 100% 还原但被风控挡死**：路径 = `reportUrl + '/' + dtoken + '?_t=<ms>'`（`reportUrl` 来自 `mArg.defaults`，路径段是 cpi）；`enc` 明文 = `[clazzId][userid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][clipTime]`；`dtype=Video`（大写）。实测 403 `【9011】code=2/5/6` 浮动，无 enc 首次会 202 `【9010】请求异常，请输入图片中的验证码` → 端点级前置风控，参数层面已无优化空间。
6. **作业提交是唯一拿到成功回执的写接口**：`POST /mooc-ans/work/addStudentWorkNewWeb?_classId&courseid&token=<enc_work>&totalQuestionNum&pyFlag=1&ua=pc&formType=post&saveStatus=1&version=1` + 16 个隐藏域 + `tempSave=1` → `200 msg:保存成功！status:true`。缺字段只带 6 个 → `无效的参数：code-2！`。`version` 每次 +1。
7. **考试参数必须全小写**：`/exam-ans/mooc2/exam/exam-list?courseid&clazzid&cpi&ut=s&status=0`；写成 `courseId/classId` 一律 1170B「参数传递不正确！」。试卷详情必须先过网关 `/exam-ans/mycourse/transfer?moocId&clazzid&refer=<urlencode>`，裸请求 → 869B「[3004]」。
8. **签到是三条平行实现**：`pptSign/*`(12)、`sign/*`(7 旧手势)、`newsign/*`(4 落地页)；`analysis → analysis2` 是一次性 32hex code 两步兑换；`stuSignajax` 有硬风控（`验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时`）。
9. **讨论区在 groupweb 不在 mooc-ans**：`POST /course/topic/{bbsid}/getTopicList`，`bbsid` 从课程页隐藏域取（绑课程不绑班级）；空态时连 `datas` 键都不返回。
10. **通知域全通**：`POST /pc/notice/getNoticeList`（67KB/20 条，游标 `lastGetId`）、`/{idCode}/getNoticeDetail`（47 字段）；`idCode` 与 `uuid` 等价，uuid 作路径段必须编码成 `%24CACG%24...`。
11. **没有独立 IM 后端**：消息 = 环信，`org/app/userToken` 纯运行期下发，4 个静态配置候选全 404；`i.chaoxing.com/base/getToken` 是跨域跳转票，不是 IM token。
12. **限流指纹**：`pptSign/preSign` 限流表现为 `200 + 0 字节`；连续快请求 → 403 + 2382B 拦截页，静置 9s 恢复。

## 三、仍然是边界的东西（别当已知用）

| 未闭合项 | 现状 | 卡在哪 |
|---|---|---|
| 视频 isPassed 写回 | 参数全对，一律 403/202 | 播放会话或验证码，纯 HTTP 侧未拿到放行条件 |
| 考试交卷成功回执 | 端点存在，返回 `提交失败：无权限访问！` | 账号 4 场考试全已交卷，缺考试上下文 |
| live 任务点成功分支 | `/ananas/job/live` 存在（回 `这个任务点不存在`），`/mooc-ans/*live*` 全 404 | 44 章样本无 live 类型任务点 |
| 音频任务点 | 无独立接口（404），元数据复用 `status.mp3` | 样本无 audio 型 |
| IM 消息列表 | 环信 SDK 路径模板已拿到 | 运行期 token |
| 文档 jobid 为空的点 | 前端语义上不打卡 | 需真实浏览器 + 文档内页取 jobid |

## 四、仓库能力矩阵（`rust/coursehub`）

| 能力 | 现状 | 结论 |
|---|---|---|
| 登录（扫码/密码 AES-CBC） | 已实现，key 正确 | 可用 |
| 课程/章节扫描 | 已实现 | 可用，但 `is_login_page` 判据过松 |
| 视频任务点 | 端点路径、enc、clipTime、dtype、rt 五处偏差 | 改完仍会被 403 挡，只能标实验性 |
| 文档/阅读任务点 | 路径错(`/ananas/job`)、缺 `checkMicroTopic`、jtoken/face_enc 取错层级 | **改完即可用**（已实测成功回执） |
| 签到 | 零实现，`kind` 走 `_ => true` 假成功 | 需新增 `sign.rs` |
| 作业/考试 | `submit` 对 brush/doHomework 恒 501 | 作业提交协议已通，可新增 `work.rs` |
| 资源/云盘下载 | 零实现 | PDF/AI 免鉴权路径已通 |
| 消息/讨论 | 零实现 | 通知域已通，IM 受阻 |

## 五、动手顺序建议

1. **先修 P0**（22 号 P0-1~P0-4）：这四条让文档/阅读任务点从「假成功」变成「真完成」，改动量最小、收益最直接。
2. **再修 P1**（P1-1~P1-10）：视频链路一次性对齐，即使最后被风控挡住，也能保证「参数正确、失败可归因」。
3. **补签到**（17 号 + 18 号）：`activelist` 逐课轮询 + `pptSign` 三步兑换，注意 1 req/s 与 0 字节限流退避。
4. **补作业**（15 号）：提交契约已实测，先做 `saveStatus=1` 暂存，再做正式提交。
5. **补资源下载**（19 号）：`batchDownload` 优于 `downloadData`，注意 `http.rs:9` 的 8MB 上限会截断。

## 六、复现入口

| 用途 | 脚本 |
|---|---|
| 扫码登录 | `live/_qrlogin.py`（产出 `live/cookie.txt` 单行 k=v 形式） |
| 课程/章节全扫 | `live/_deep3.py`、`live/deep_index3.json` |
| 任务点矩阵 | `live/_marg3.py`、`live/taskpoint_matrix2.json` |
| 文档打卡 | `live/_docjob.py`、`_docjob3.py` |
| 视频元数据/上报 | `live/_ananas.py`、`_vidlog*.py`、`_vidgate.py`、`raw_video/_pw/_dec6.js` |
| 作业/考试 | `live/_hw1.py` ~ `_hw22.py` |
| 通知/讨论 | `live/raw/` 下 notice/group 系列 |
| mobilelearn 枚举 | `live/raw_mobile/`（precise 44 / rootsweep 22 / bigsweep 10 / sink 272） |
