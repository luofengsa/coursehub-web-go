# 超星学习通 API / 协议研究（认证态实测）

本目录是一套**真实抓取 + 实测验证**的协议档案，配套 `rust/coursehub` 实现落地。所有结论都可在 `live/` 下的脚本与原始响应中复现。

## 总编（单文件交付）

| 产物 | 说明 |
|---|---|
| `../超星学习通协议研究总编.docx` | 42 份报告按九大部分重编成一册：封面 + 摘要 + Word 目录域 + 正文 + 附录 A 源文件清单 + 附录 B 关键接口速查表 |
| `../超星学习通协议研究总编.pdf` | 同一文档的 PDF 快照（用于快速翻阅，目录页码已随 Word 更新） |
| `tools/md2docx.py` | 总编生成器：解析本目录全部 md，按 `PARTS` 章节规划产出 docx（改章节顺序只需改这一个表） |


## 报告索引

| 编号 | 主题 | 文件 |
|---|---|---|
| 01 | 工作区既有协议资产盘点 | `01-workspace-protocol-inventory.md` |
| 02 | Rust 实现映射（能力/缺口） | `02-rust-implementation-map.md` |
| 03 | 公开仓库协议汇总 | `03-public-protocols.md` |
| 04 | 前端 SDK 与页面脚本提取 | `04-frontend-sdk-extraction.md` |
| 05 | 流量证据与抓包方法 | `05-traffic-evidence-and-capture.md` |
| 06 | 前端资产与入口矩阵 | `06-frontend-assets-and-entrypoints.md` |
| 07 | 课程与内容链路 | `07-course-and-content.md` |
| 08 | 签到深挖 | `08-signin-deep.md` |
| 09 | 认证与课程流转（认证态） | `09-auth-and-course-flow.md` |
| 10 | 参数与签名矩阵（认证态实测） | `10-parameter-and-signature-matrix.md` |
| 11 | 加密与签名算法 | `11-crypto-and-signing.md` |
| 12 | 风控与限流 | `12-risk-and-throttling.md` |
| 13 | 字段字典（165 条活动样本） | `13-field-dictionary.md` |
| 14 | 任务点渲染链（**已实跑**，522 行） | `14-taskpoint-rendering.md` |
| 15 | 作业与考试 | `15-homework-and-exam.md`（exam-work-agent 产出） |
| 16 | 消息与讨论 | `16-message-and-discussion.md`（im-qa-agent 产出） |
| 17 | 实时签到（**已实跑**，460 行） | `17-live-signin.md` |
| 40 | 视频上报实抓（零影响 + 成功回执） | `40-video-report-live-capture.md` |
| 41 | 视频上报协议契约（含仓库差异表） | `41-video-report-contract.md` |
| 42 | 作业/考试保存与交卷端点（含 §9 saveUrl 构造链） | `42-exam-homework-protocol.md` |
| 43 | 静态端点采集（208 个去重端点） | `43-endpoint-harvest.md` |
| 44 | 签到四级链（stuSignajax 全程拦截） | `44-signin-protocol.md` |
| 45 | 试卷加载与保存答案三段 | `45-exam-paper-load.md` |
| 18 | mobilelearn 全量 API | `18-mobilelearn-api.md`（mobile-api-agent 产出） |
| 19 | 资源与下载 | `19-resource-and-download.md`（resource-agent 产出） |
| 20 | 视频与直播 | `20-video-and-live.md`（live-video-agent 产出） |
| 21 | **实测回执与错误码字典** | `21-verified-receipts.md` |
| 22 | **Rust 落地补丁清单（P0~P3）** | `22-rust-patch-plan.md` |
| 23 | **总览与交叉索引（先读这篇）** | `23-synthesis.md` |
| 25 | mobilelearn `/v2/apis` 接口面（405 才是存在性证据） | `25-mobile-api-surface.md` |
| 30 | 考试链路（openc 即网关凭证） | `30-exam-chain.md` |
| 31 | 签到全链实战复核（四类"不存在"回执） | `31-signin-live.md` |
| 33 | 刷课视频链（9011 端点级归因） | `33-video-brush-chain.md` |
| 34 | 文档/阅读/微课任务点（45B vs 39B 判据） | `34-document-taskpoint.md` |
| 35 | 做题（作业）全链：三级票 + DOM 拉题 + validate | `35-homework-solve.md` |
| 36 | 签到六姿态参数矩阵 | `36-signin-matrix.md` |
| 37 | **四件事总纲（刷课/考试/做题/签到 执行表）** | `37-brush-playbook.md` |


## 本轮抓取覆盖实况（2026-12-10，认证态）

| 指标 | 数值 | 说明 |
|---|---|---|
| 课程总数 | 19 | 来自 `POST /mooc2-ans/visit/courselistdata` |
| 可取得章节目录的课程 | 9 | 其余 10 门为「空壳课」（页面 17.7KB，正文『暂无』），无章节节点 |
| 章节节点总数 | 372 | 最多一门 133 章（`267876145`） |
| 章节页实测 | 23 次 | 21 次 200（136KB~152KB），2 次 404（无效 `knowledgeId`） |
| 活动样本 | 165 条 | 19 门课逐一 activelist，全为 `status=2`（已结束） |
| 已落盘原始响应 | 130+ 文件 | `live/raw*/` 下，含 HTML/JSON/JS |

产物：`live/deep_index.json`（首轮）、`live/deep_index3.json`（enc 三级修正版，含 `enc_stu`/`enc_chapter`/`chapters[]`/`tasks[]`）。

### 两类课程页变体（实测）

| 变体 | 字节 | 特征 | 章节获取方式 |
|---|---|---|---|
| 服务端渲染型 | ~21KB | 页面直接含 `toOld(...)` 节点 | 正则提取即可 |
| AJAX 空壳型 | 17.7KB | `<html class="fanya4-embedded-chapter">`，正文『暂无』 | 无节点可提，需跳 `studentcourse?fanya4Chapter=1` 才可能出目录 |

## 快速上手

```bash
# 1) 扫码登录，落 cookie（每次会话开头）
python docs/chaoxing-research/live/_qrlogin.py     # 产出 live/qrcode_login.png + live/cookie.txt
# 2) 课程/章节深挖
python docs/chaoxing-research/live/_deep.py         # 产出 live/deep_index.json
# 3) 参数探测与归因
python docs/chaoxing-research/live/_act.py
```

## 三条最容易踩的坑（实测）

1. **enc 是三级传递**：`mycourse/stu` 出 A → `mycourse/studentcourse` 出 B（即旧称 `oldenc`）→ 章节页必须用 B，用 A 只回 200 791B『无效的参数』。
2. **任务点不在任何 JSON 接口里**，而在 `knowledge/cards` 页的**内联 JS 变量 `mArg`** 中（页面出现 4 次，必须用 `mArg\s*=\s*\{` 锚定再配平取 JSON）；空章节的 cards 只有 24KB 且 `attachments=[]`，有内容的约 27KB。
3. **文档任务点完成不需要任何签名，但要按字节数判结果**：`GET /mooc-ans/job/document?...&jtoken=<attachment.jtoken>&checkMicroTopic=true` 成功是 **200 / 45B** `{"msg":"考核点已经完成","status":true}`（幂等，重复请求同样回这个）；失败是 **200 / 39B** `{"msg":"illegal params","status":false}`。`checkMicroTopic` 服务端**不校验值**（false 也成功），但**参数位缺失**会回 202/4599B 提示页（疑似风控）。顶层 `jobid` 为空的文档前端本就不上报，`property._jobid` 顶替必得 39B。
4. **视频上报的 403/9011 是端点级拒绝，与参数无关（本条已修正旧说法）**：真 cpi + 真 dtoken、真 cpi + 伪造 `deadbeef`、seg 写 `0`、seg 写 courseId —— 四种组合全是 403/2395~2398B `【9011】…code=2`，只有「路径段为空」才 404/770B。所以 9011 不是 enc 错、不是 dtoken 错、不是进度错，`initdatawithviewer`（实测恒 200/2B `[]`）也救不回来；正确处置是立即停手并换入口/换账号。202 与 TCP RST 是同一梯度的升级形态。
5. **activelist 的 `courseId`/`classId` 不能为空串**（空串 → 500 tengine），且 `fid` 必须存在但值不校验；没有「一次查全部课程」的调用。
6. **登录后 Cookie 要用 `vc3`+`route` 一起带**；只带 `_uid`/`UID` 会被判未登录。Cookie 是单行 `k=v; k=v` 形式，不是 Netscape 格式。

## 证据索引与治理（00 号）

全部产物的可检索索引见 `00-evidence-index.md`（机器可读版 `live/evidence_index.json`），包含：文件清单（路径/类型/覆盖主题/证据级别 A-B-C/最后修改时间）、21 项主题矩阵、14 条缺口清单与下一轮 10 个只读 GET 候选 URL。

| 主题矩阵统计（2026-12-10） | 数量 |
|---|---|
| 已实测 | 16 / 21（76.2%） |
| 仅静态 | 4 / 21（19.0%） |
| 空白 | 1 / 21（4.8%，成绩/学习记录） |

索引口径：只统计 docs/chaoxing-research/ 与 docs/chaoxing-site/ 下的产物；`live/edge-profile/`（162 个浏览器缓存文件）与 `live/__pycache__/` 为非证据，已在索引中排除。
