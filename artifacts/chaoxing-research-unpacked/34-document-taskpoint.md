证据时间 2026-12-10，uid=<REDACTED_UID> fid=2676

# 34 文档 / 阅读 / 微课任务点完成链路（真实 HTTP 实测）

> 取证口径：只读语义。所有上报请求都打在**已完成**的任务点上（重复请求幂等），不伪造进度、不提交作业、不发帖、不新建直播。限速 1.7–1.8s。全程未出现 403。

## 0. 样本与基数

| 项 | 值 |
| --- | --- |
| 样本 A（文档任务点，正向） | cid=266910213，clazzid=154195197，cpi=567514089，kid=1241505377 |
| A 的附件 JSON | type=document，jobid=1602382379304255，jtoken=32 位 hex，mid=5982872654041602382379005 |
| A 的 property | module=insertdoc，type=.ppt，pagenum=45，size=11578368，hsize=11.04 MB，objectid=a6551d568174e8d870aee7b7d9fe99d3，_jobid=1602382379304255 |
| 样本 B（文档但非任务点，反向） | cid=266910213，kid=1241505378，**顶层 jobid=null**，jtoken=32 位 hex，property._jobid=1602382394943291 |
| cards 扫描 | 167 次请求覆盖 167 章（docs/chaoxing-research/live/tp_doc_survey.json） |
| 历史页离线复核 | 42 个含 mArg 的 cards 页（docs/chaoxing-research/live/tp_doc_offline.json） |
| 附件类型分布 | video 23 / document 8 / workid 8 / null 2；**microTopicId 非空 0 例，read 0 例** |

mArg 抽取器要点（踩过的坑）：页面里先出现 `mArg = "";`，真正的对象在其后。必须逐字符找 “mArg … = … {” 再花括号配平，不能用 `page.find('mArg')` 直接取，也不能用含反斜杠的正则（写文件时转义会被吞掉）。

## 1. 端点表

| # | 端点 | 方法 | 作用 | 本次实测（status / 字节） |
| --- | --- | --- | --- | --- |
| 1 | https://mooc1.chaoxing.com/mooc-ans/knowledge/cards | GET | 拿 mArg.attachments（任务点清单） | 200 / 26489B（样本 A 章）；200 / 26901B（isMicroCourse=true 同章） |
| 2 | https://mooc1.chaoxing.com/mooc-ans/job/document | GET | **文档任务点上报** | 200 / 45B（已完成幂等）；200 / 39B（illegal params） |
| 3 | https://mooc1.chaoxing.com/mooc-ans/job/document | POST | 同上 | **405** / 779B（只收 GET） |
| 4 | https://mooc1.chaoxing.com/mooc-ans/job/readv2 | GET | **阅读（read）任务点上报** | 200 / 39B（用 document 的 jobid 一律拒绝） |
| 5 | https://mooc1.chaoxing.com/mooc-ans/readv2job/preview | GET | 阅读器预览骨架 | 200 / 880B（HTML 骨架，未含正文） |
| 6 | https://mooc1.chaoxing.com/mooc-ans/job/document（缺 checkMicroTopic 参数位） | GET | — | **202 / 4599B「提示页面」→ 疑似风控，见 §4** |

视频侧（video）本轮未重打，沿用 21 号报告实测：上报 403【9011】code=2、首次无 enc 202【9010】（见 §附录 A 与 21-verified-receipts.md）。

## 2. 参数表（/mooc-ans/job/document 与 /mooc-ans/job/readv2 同构）

| 参数 | 取值来源 | 必填性（实测） | 校验行为与证据 |
| --- | --- | --- | --- |
| jobid | attachments[i].jobid（**顶层**字段） | **必填** | 顶层为 null 时用 property._jobid 顶替 → 200/39B illegal params（E8）。空/0 亦拒绝（P6 readv2 jobid=0） |
| knowledgeid | cards 请求的 knowledgeid | **必填且需与 jobid 归属一致** | jobid 属于 1241505377、却发 knowledgeid=1241505378 → 200/39B illegal params（P3） |
| courseid | mArg/setting.defaults.courseid | 必填 | 缺则 illegal params（21 号） |
| clazzid | setting.defaults.clazzId | 必填 | 同上 |
| jtoken | attachments[i].jtoken（32 位 hex，按 jobid 匹配） | **必填且强校验** | 空 → 39B（E3）；改末位 1 字符 → 39B（E4）；拿 B 的 jtoken 配 A 的 jobid → 39B（E9）。即 jtoken 与 jobid 必须配对 |
| checkMicroTopic | 前端**恒传 true**（tp_documentJob.js 第 186 行实参写死 true；readv2 第 181 行同样写死 true） | 参数位需要，**值不校验** | checkMicroTopic=false 仍 200/45B 完成回执（E5）；**整个参数位缺失 → 202/4599B 提示页**（P5） |
| microTopicId | attachments[i].microTopicId，无微课时为 null，前端回落 0（readv2 初值 0） | 不必填、**值不校验** | microTopicId=99999 → 200/45B（E6）；microTopicId=（空串）→ 200/45B（P4） |
| courseEngineInfo | 前端固定拼 “false/true”（同源父窗 isEngineNode=='1' 才 true） | **可省略** | 去掉整个参数 → 200/45B（E7） |

前端调用条件（原文，tp_documentJob.js）：

- 第 64–81 行 isJob()：`jobid.length == 0` 直接 false；再遍历 setting.attachments，要求存在 `item.jobid == jobid` 才 true。
- 第 83–95 行 jobToken()：同条件匹配才返回 `item.jtoken`。
- 第 97–115 行 getMicroTopicId()：同条件匹配才返回 `item.microTopicId`，否则返回空串。
- 第 158–161 行：`isFiled == 1 || state == 1` 直接 return（已完成不再上报）。
- 第 169 行：`setting.control && ut == 's' && isJob()` 才发请求（学生 + 是任务点）。
- 第 179/186 行：`/mooc-ans/job/document?jobid={0}&knowledgeid={1}&courseid={2}&clazzid={3}&jtoken={4}&checkMicroTopic={5}&microTopicId={6}&courseEngineInfo=` + courseEngineInfo，实参 `jobid, o.knowledgeid, o.courseid, o.clazzId, jtoken, true, microTopicId`。

**结论（问题 1）**：文档请求的硬门槛只有三样——顶层 jobid 非空、jtoken 与 jobid 配对、knowledgeid 与 jobid 归属一致。checkMicroTopic 是前端写死的装饰参数（值不校验），microTopicId 只在微课里才有值、平时是 0/空，服务端同样不校验其值。jobid=null 的文档（样本 B）**前端根本不会发请求**（isJob() 为 false），所以任何“把 _jobid 塞进 jobid”的尝试都必然 illegal params——它本来就不是任务点。

**结论（问题 3）**：已完成后重复请求的精确响应是 **200 / 45 字节 / `{"msg":"考核点已经完成","status":true}`**，每次重复都完全一致（E1、E2、P0 三次字节数相同），不存在第二种文案。21 号报告里写的 38B 是字节数记错（7 个汉字 UTF-8 为 21B，8+21+16=45）；文案是「考核点已经完成」，不是「知识点已经完成」。**参数不合法时的 39B `{"msg":"illegal params","status":false}` 与已完成的 45B 是两个明确可区分的分支，参数校验发生在状态判断之前**（E3/E4/E8/E9/P3 在已完成任务点上依然返回 illegal params）。

## 3. 实测回执（原文逐条）

请求头统一：UA Chrome/120、Cookie 取 docs/chaoxing-research/live/cookie.txt、`X-Requested-With: XMLHttpRequest`、Referer 为同章 studentstudy（enc=0f89a69a9f5eea56bd40bb5b0a303289）。原始 JSON 全量见 tp34_matrix.json / tp34_probe2.json。

| 编号 | 请求差异 | status | 字节 | 响应原文 |
| --- | --- | --- | --- | --- |
| E1 | 全参数（jobid 1602382379304255 + 真 jtoken + checkMicroTopic=true + microTopicId=0 + courseEngineInfo=false） | 200 | 45 | `{"msg":"考核点已经完成","status":true}` |
| E2 | 与 E1 完全相同，紧接重复 | 200 | 45 | `{"msg":"考核点已经完成","status":true}` |
| E3 | jtoken 置空 | 200 | 39 | `{"msg":"illegal params","status":false}` |
| E4 | jtoken 末位改 1 字符 | 200 | 39 | `{"msg":"illegal params","status":false}` |
| E5 | checkMicroTopic=false | 200 | 45 | `{"msg":"考核点已经完成","status":true}` |
| E6 | microTopicId=99999 | 200 | 45 | `{"msg":"考核点已经完成","status":true}` |
| E7 | 去掉 courseEngineInfo | 200 | 45 | `{"msg":"考核点已经完成","status":true}` |
| E8 | jobid 换成样本 B 的 property._jobid（1602382394943291）+ B 的 jtoken | 200 | 39 | `{"msg":"illegal params","status":false}` |
| E9 | A 的 jobid + B 的 jtoken（错配） | 200 | 39 | `{"msg":"illegal params","status":false}` |
| E10 | readv2 + A 的 jobid + A 的 jtoken | 200 | 39 | `{"msg":"illegal params","status":false}` |
| E11 | readv2 + A 的 jobid + 空 jtoken | 200 | 39 | `{"msg":"illegal params","status":false}` |
| E12 | readv2 + A 的 jobid + A 的 jtoken + checkMicroTopic=false | 200 | 39 | `{"msg":"illegal params","status":false}` |
| E13 | document 改 POST（参数同 E1） | 405 | 779 | HTML 错误页（`<title>405</title>`，`.main{height:255px…`） |
| P0 | E1 的逐字节复测（第二次会话内） | 200 | 45 | `{"msg":"考核点已经完成","status":true}` |
| P1 | cards 同章 `isMicroCourse=true` | 200 | 26901 | 与 isMicroCourse=false 同页；全文 `microTopicId` 出现 **0** 次，`mArg` 出现 4 次 |
| P2 | /mooc-ans/readv2job/preview?jobid=1602382379304255&djobid=1602382379304255&type=read | 200 | 880 | HTML 骨架：`\n    _HOST_ = "//mooc1.chaoxing.com";\n    _CP_ = "/mooc-ans";…` |
| P3 | knowledgeid 改 1241505378（与 jobid 归属不符） | 200 | 39 | `{"msg":"illegal params","status":false}` |
| P4 | microTopicId=（空串） | 200 | 45 | `{"msg":"考核点已经完成","status":true}` |
| P5 | **去掉 checkMicroTopic 参数位** | **202** | **4599** | HTML `<title>提示页面</title>`（含 viewport/meta 校验页骨架）→ 疑似风控，立即停测 |
| P6 | readv2 + jobid=0 | 200 | 39 | `{"msg":"illegal params","status":false}` |

readv2 只能吃 read 类型任务点的 jobid：拿文档任务点（jobid 与 jtoken 都正确）去打 readv2，无论 checkMicroTopic true/false、jtoken 有无，一律 39B illegal params（E10–E12），说明服务端在“任务点类型”这一层就做了拒绝，而不是参数缺失。

## 4. 未闭合边界

1. **P5 的 202/4599B 未定性**：保存的前 800 字节里没有出现 9010/9011 字样，标题是「提示页面」，形态与 21 号记录的 202【9010】一致。按规则遇到 202 即停，未做二次请求确认，因此只能记为“疑似风控（参数位缺失触发拦截层）”，不能断言就是 9010。
2. **read 类型零 fixture**：167 章扫描 + 42 个历史 cards 页复核，attachments 里从未出现 `type="read"`（只有 video/document/workid/null）。因此 /mooc-ans/job/readv2 的**正向回执（成功时的 JSON 文案与字节数）未取得**，目前只有 4 组反证（illegal params）。readv2 成功分支是否也回「考核点已经完成」、是否返回 allowSendStuJobInfoMsg/stuJobInfo（前端第 192–193 行有此分支），仍待有 read 任务点的账号验证。
3. **微课 microTopicId 路径未走通**：全量样本 microTopicId 均为 null，cards 页 isMicroCourse=true 与 false 返回同一页（26901B、microTopicId 出现 0 次）；微课页隐藏域实测为 `microTopicId=0`、`taskEngine=false`、`topicModelId=0`（raw/tp_mid_224451327_154953027.html、raw/tp_mid_267876145_156718205.html）。因此“微课/视频内嵌文档”的真实取值链路只能给出前端逻辑：文档侧按 jobid 匹配取 `item.microTopicId`（tp_documentJob.js 第 97–115 行），阅读侧按 `_mid == m.property.mid` 取 `m.microTopicId`（tp_module_readv2.html 第 150–167 行），**服务端对 microTopicId 的值不做校验**（E6/P4）。真正的微课账号里 microTopicId 非空时是否改变考核判定，未验证。
4. **未完成任务点的校验强度未知**：出于不伪造进度的约束，所有上报都打在已完成任务点上。已完成状态下 checkMicroTopic/microTopicId 的值不校验；但在“未完成→首次完成”分支上，这两个参数是否参与判定（例如微课考核点是否要求 microTopicId 非 0）无法测——因为一旦参数正确就会真的写入完成记录。
5. **live / audio 无任何实测**：本账号 attachments 中不存在这两类任务点，端点只能按同族推断（见附录 A），未经 HTTP 验证。
6. **video 上报未重打**：为避免【9011】，本轮未复测视频端点，403 结论沿用 21 号报告。

## 附录 A：附件 JSON → 该发哪个端点 → 必填字段（决策表）

判定顺序：先看 `attachments[i].type`，再看 `jobid` 是否非空，最后看 `jtoken` 是否 32 位 hex。

| 类型 | 附件 JSON 判别特征 | 端点 | 必填字段 | 证据等级 |
| --- | --- | --- | --- | --- |
| **document** | `type="document"`；含 aid/enc/jtoken/mid/property；`property.module=insertdoc` | GET /mooc-ans/job/document | jobid（顶层，非空）、knowledgeid、courseid、clazzid、jtoken；checkMicroTopic/microTopicId/courseEngineInfo 前端会带但服务端对已完成不校验 | **实测**：200/45B 完成回执；39B 全部非法分支 |
| **video** | `type="video"`；含 objectId / attDuration / attDurationEnc / playTime / headOffset / jumpTimePointList / randomCaptureTime / videoFaceCaptureEnc / isPassed；`jtoken` 常为 null | GET /mooc-ans/multimedia/log/a/{cpi}/{jobid}（视频进度上报族） | cpi、jobid、objectid、clazzid、courseid、knowledgeid、播放时长/时间点 | **仅 21 号实测**：403【9011】code=2；首次无 enc 202【9010】。本轮未重打 |
| **read** | `type="read"`；同样带 jobid + jtoken（本账号 0 例） | GET /mooc-ans/job/readv2 | jobid（read 任务点）、knowledgeid、courseid、clazzid、jtoken；checkMicroTopic 前端写死 true、microTopicId 取页面隐藏域 | **反证实测**：document 的 jobid 打 readv2 恒 39B |
| **live** | 直播/回放任务点（本账号 0 例）；判据应看 type 或 objectId 指向直播对象 | 直播上报端点（未取得），前端另有独立脚本 | jobid、courseid、clazzid、cpi、直播对象 id | **未验证** |
| **audio** | 音频任务点（本账号 0 例）；字段与 video 同族（objectId/时长） | 与 video 同族的上报端点 | 同 video | **未验证** |
| **非任务点占位** | `jobid=null` 或字段只有 aid/begins/ends/mid/otherInfo/property（type 为空串） | **不发任何上报** | — | **实测**：前端 isJob() 为 false；强行用 property._jobid 发送 → 39B illegal params |

## 附录 B：复现脚本与数据

| 文件 | 作用 |
| --- | --- |
| docs/chaoxing-research/live/_tp34_survey.py | 167 次 cards 扫描，统计附件 type/键集/microTopicId → tp_doc_survey.json |
| docs/chaoxing-research/live/_tp34_offline.py | 离线复核 72 个历史 cards 页（42 页含 mArg）→ tp_doc_offline.json |
| docs/chaoxing-research/live/_tp34_matrix.py | 12 组 document/readv2 端点矩阵 → tp34_matrix.json |
| docs/chaoxing-research/live/_tp34_probe2.py | 7 组补充探针（微课 cards / preview / kid 错配 / 空 microTopicId / 202）→ tp34_probe2.json |
| docs/chaoxing-research/live/_tp34_check.py | 单章 mArg 解析自检 |

最小复现（只打在已完成任务点上）：

    import json, requests
    CK = open('docs/chaoxing-research/live/cookie.txt', encoding='utf-8').read().strip()
    S = requests.Session()
    S.headers.update({'User-Agent': 'Mozilla/5.0 Chrome/120.0', 'Cookie': CK, 'X-Requested-With': 'XMLHttpRequest'})
    url = ('https://mooc1.chaoxing.com/mooc-ans/job/document?jobid=JOBID&knowledgeid=KID'
           '&courseid=CID&clazzid=CLAZZID&jtoken=JTOKEN&checkMicroTopic=true&microTopicId=0&courseEngineInfo=false')
    r = S.get(url, headers={'Referer': REF_STUDY}, timeout=25)
    print(r.status_code, len(r.content), r.content.decode('utf-8'))

预期：已完成 → `200 45 {"msg":"考核点已经完成","status":true}`；jtoken 不配对 → `200 39 {"msg":"illegal params","status":false}`。
