# 00 · 证据库总索引（chaoxing-research + chaoxing-site）

> 生成时间：2026-12-10 22:5x（UTC+8）｜生成者：evidence-index-agent｜性质：只读检索索引，不新增任何线上请求。
> 索引范围：docs/chaoxing-research/（含 live/）与 docs/chaoxing-site/ 全部产物。
> 本次全程零写操作：未提交作业/考试/签到、未播放视频、未新建直播、未改账号数据、未改 rust/ 源码。

## 0. 怎么用这份索引

1. 要「先读哪篇」→ 看 §1 的 23 号、37 号；要「某条回执是什么」→ 看 21 号 + §2 数据集；要「缺什么」→ 看 §4、§5。
2. 检索建议：按文件名前缀定位主题（07 课程 / 14 与 34 任务点 / 30 考试 / 35 作业 / 36 签到六姿态 / 12 风控）。
3. 机器可读版本：docs/chaoxing-research/live/evidence_index.json（同一批条目的结构化形式）。

## 1. 证据级别定义（沿用 01 号，A 再细分）

| 级别 | 含义 |
|---|---|
| A | 本账号认证态实测，且有原始报文落盘（live/raw*/）；或仓库内代码事实（可按行号复核） |
| A-流量 / A-文档 / A-代码 | 05 号定义的 A 子类：真实响应 / 本轮写下的实测记录 / 仅证明代码会这样发 |
| B | 公开项目源码或官方文档快照；本次外网受限，B 级来源多数标注「未取得」 |
| C | 仅按页面行为/字段命名推断，无真实响应校验；空文件与占位产物亦记 C |

## 2. 文件清单

### 2.1 一级报告（33 篇 + README，均位于 docs/chaoxing-research/）

| 路径 | 类型 | 覆盖主题 | 证据级别 | 最后修改 | 备注 |
|---|---|---|---|---|---|
| docs/chaoxing-research/01-workspace-protocol-inventory.md | 报告 | 协议盘点：域名/端点/票据；A/B/C 定义出处 | A | 2026-12-10 21:15 | 仓库内实测记录 + 代码 + 公开源 |
| docs/chaoxing-research/02-rust-implementation-map.md | 报告 | rust/coursehub 能力矩阵与缺口（行号级） | A | 2026-12-10 21:09 | 代码事实 |
| docs/chaoxing-research/03-public-protocols.md | 报告 | 公开仓库协议对齐 | B | 2026-12-10 21:15 | 外网受限，多处未取得 |
| docs/chaoxing-research/04-frontend-sdk-extraction.md | 报告 | 前端 SDK 提取、鉴权与签名（AES/MD5） | A | 2026-12-10 21:15 | 静态提取，A/B 混合 |
| docs/chaoxing-research/05-traffic-evidence-and-capture.md | 报告 | 流量证据与抓包方法（A-流量/文档/代码） | A | 2026-12-10 21:09 | 采集口径权威 |
| docs/chaoxing-research/06-frontend-assets-and-entrypoints.md | 报告 | 域名角色表与页面入口矩阵 | A | 2026-12-10 21:28 | raw/*.js 原文 |
| docs/chaoxing-research/07-course-and-content.md | 报告 | 课程域、七菜单、章节任务点入口 | A | 2026-12-10 21:13 | A-流量/代码 |
| docs/chaoxing-research/08-signin-deep.md | 报告 | 签到域全链路（旧版，部分被 17/31/36 修正） | A | 2026-12-10 21:17 | 见 17 号冲突清单 |
| docs/chaoxing-research/09-auth-and-course-flow.md | 报告 | 登录态建立与课程流转（认证态） | A | 2026-12-10 21:34 | 本会话实测 |
| docs/chaoxing-research/10-parameter-and-signature-matrix.md | 报告 | 三层票据（vc3/route/enc）与参数矩阵 | A | 2026-12-10 21:36 | 实测 |
| docs/chaoxing-research/11-crypto-and-signing.md | 报告 | 加密签名全景：enc/stuenc/code/dtoken | A | 2026-12-10 21:22 | 含 B/C 推断标注 |
| docs/chaoxing-research/12-risk-and-throttling.md | 报告 | 未登录/掉线/限流/风控指纹 | A | 2026-12-10 21:17 | 现场直连回执 |
| docs/chaoxing-research/13-field-dictionary.md | 报告 | 字段字典：165 条活动样本、18 字段 | A | 2026-12-10 21:28 | 统计自 activelist 回包 |
| docs/chaoxing-research/14-taskpoint-rendering.md | 报告 | 任务点渲染链（mArg 内联变量溯源） | A | 2026-12-10 21:42 | 实跑 522 行 |
| docs/chaoxing-research/15-homework-and-exam.md | 报告 | 作业与考试全链路 | A | 2026-12-10 21:45 | 含 B 边界响应 |
| docs/chaoxing-research/16-message-and-discussion.md | 报告 | 通知/讨论/答疑/班级活动 | A | 2026-12-10 21:47 | 含代码证据 |
| docs/chaoxing-research/17-live-signin.md | 报告 | 签到实时链路实测（轮询/四步链/五类文案） | A | 2026-12-10 21:37 | 含 B 推断 |
| docs/chaoxing-research/18-mobilelearn-api.md | 报告 | mobilelearn v2 API 全集 | A | 2026-12-10 21:44 | 含 [B] 转引 |
| docs/chaoxing-research/19-resource-and-download.md | 报告 | 资料/云盘/文档预览/附件 | A | 2026-12-10 21:39 | raw_res 落地 |
| docs/chaoxing-research/20-video-and-live.md | 报告 | 视频/文档/音频/直播播放与上报 | A | 2026-12-10 21:46 | 含 B |
| docs/chaoxing-research/21-verified-receipts.md | 报告 | 逐字回执与错误码字典、体积指纹 | A | 2026-12-10 22:09 | 判据母本 |
| docs/chaoxing-research/22-rust-patch-plan.md | 报告 | Rust 落地补丁清单 P0~P3 | A | 2026-12-10 21:47 | 行号对应 chaoxing.rs |
| docs/chaoxing-research/23-synthesis.md | 报告 | 总览与交叉索引（先读） | A | 2026-12-10 22:16 | 收敛结论 |
| docs/chaoxing-research/24-patch-and-cleanup.md | 报告 | 补丁实现与副作用处置（编译状态） | A | 2026-12-10 21:59 | cargo check 0 warning |
| docs/chaoxing-research/25-mobile-api-surface.md | 报告 | 移动端 API 面全量测绘（四态 oracle） | A | 2026-12-10 22:13 | 15 族/99 请求 |
| docs/chaoxing-research/30-exam-chain.md | 报告 | 考试全链路（openc 网关票） | A | 2026-12-10 22:05 | 只读，未交卷 |
| docs/chaoxing-research/31-signin-live.md | 报告 | 签到全链实战复核（四类不存在回执） | A | 2026-12-10 22:11 | 实测 |
| docs/chaoxing-research/33-video-brush-chain.md | 报告 | 视频链 9011 端点级归因 | A | 2026-12-10 22:12 | 播放器 JS 源码确证 |
| docs/chaoxing-research/34-document-taskpoint.md | 报告 | 文档/阅读/微课任务点（45B vs 39B） | A | 2026-12-10 22:15 | 幂等实测 |
| docs/chaoxing-research/35-homework-solve.md | 报告 | 做题全链：三级票 + DOM 拉题 + validate | A | 2026-12-10 22:07 | 实测 |
| docs/chaoxing-research/36-signin-matrix.md | 报告 | 签到六姿态参数矩阵 | A | 2026-12-10 22:09 | 五类真实回执 |
| docs/chaoxing-research/37-brush-playbook.md | 报告 | 四件事总纲：刷课/考试/做题/签到执行表 | A | 2026-12-10 22:16 | 执行入口 |
| docs/chaoxing-research/README.md | 索引 | 目录与方法、三条坑、覆盖实况 | A | 2026-12-10 22:16 | 本轮已更新 |

### 2.2 live/ 顶层数据集（38 个 JSON）

| 路径 | 类型 | 覆盖主题 | 证据级别 | 最后修改 |
|---|---|---|---|---|
| docs/chaoxing-research/live/index.json | JSON 数据集 | 首轮抓取总索引（域名/页面/响应计数） | A | 2026-12-10 21:11 |
| docs/chaoxing-research/live/auth_index.json | JSON 数据集 | 登录与会话索引（扫码态、Cookie 落地） | A | 2026-12-10 21:19 |
| docs/chaoxing-research/live/qr_state.json | JSON 数据集 | 扫码登录状态机快照 | A | 2026-12-10 21:18 |
| docs/chaoxing-research/live/deep_index.json | JSON 数据集 | 课程/章节首轮深挖（19 门课） | A | 2026-12-10 21:21 |
| docs/chaoxing-research/live/deep_index2.json | JSON 数据集 | 章节深挖第二版 | A | 2026-12-10 21:28 |
| docs/chaoxing-research/live/deep_index3.json | JSON 数据集 | enc 三级修正版（enc/enc_stu/enc_chapter/chapters[]/tasks[]） | A | 2026-12-10 21:29 |
| docs/chaoxing-research/live/taskpoint_matrix.json | JSON 数据集 | 任务点矩阵 v1 | A | 2026-12-10 21:37 |
| docs/chaoxing-research/live/taskpoint_matrix2.json | JSON 数据集 | 任务点矩阵 v2 | A | 2026-12-10 21:38 |
| docs/chaoxing-research/live/tp_doc_survey.json | JSON 数据集 | 文档任务点普查（jobid 有无分布） | A | 2026-12-10 22:10 |
| docs/chaoxing-research/live/tp_doc_offline.json | JSON 数据集 | 文档任务点离线判据对照 | A | 2026-12-10 22:11 |
| docs/chaoxing-research/live/tp34_matrix.json | JSON 数据集 | 34 号文档/阅读/微课矩阵 | A | 2026-12-10 22:13 |
| docs/chaoxing-research/live/tp34_probe2.json | JSON 数据集 | 34 号二次探针回执 | A | 2026-12-10 22:13 |
| docs/chaoxing-research/live/hw_exam_scan.json | JSON 数据集 | 作业/考试列表扫描 | A | 2026-12-10 21:27 |
| docs/chaoxing-research/live/hw_exam_evidence.json | JSON 数据集 | 作业考试合并证据 | A | 2026-12-10 21:36 |
| docs/chaoxing-research/live/hw_exam_evidence_work.json | JSON 数据集 | 作业链结构化证据 | A | 2026-12-10 21:39 |
| docs/chaoxing-research/live/hw_exam_evidence_exam.json | JSON 数据集 | 考试链结构化证据 | A | 2026-12-10 21:39 |
| docs/chaoxing-research/live/mobile_actives_all.json | JSON 数据集 | 165 条活动全量样本 | A | 2026-12-10 21:32 |
| docs/chaoxing-research/live/mobile_activelist_meta.json | JSON 数据集 | activelist 元数据与 ext._from_ 样本 | A | 2026-12-10 21:32 |
| docs/chaoxing-research/live/mobile_auth_variants.json | JSON 数据集 | 认证变体对照（uid/空 uid） | A | 2026-12-10 21:42 |
| docs/chaoxing-research/live/mobile_calls_context.json | JSON 数据集 | 前端 JS 调用点上下文（34 处） | A | 2026-12-10 21:35 |
| docs/chaoxing-research/live/mobile_open_pages.json | JSON 数据集 | 页面级端点清单 | A | 2026-12-10 21:34 |
| docs/chaoxing-research/live/mobile_nocookie.json | JSON 数据集 | 未登录对照回执 | A | 2026-12-10 21:40 |
| docs/chaoxing-research/live/mobile_js_paths.json | JSON 数据集 | 空文件（2 B），无有效内容 | C | 2026-12-10 21:34 |
| docs/chaoxing-research/live/mobile_probe_precise.json | JSON 数据集 | v2 精测 44 份汇总 | A | 2026-12-10 21:36 |
| docs/chaoxing-research/live/mobile_rootsweep.json | JSON 数据集 | v2 根路径穷举 22 份 | A | 2026-12-10 21:40 |
| docs/chaoxing-research/live/mobile_bigsweep.json | JSON 数据集 | v2 大扫 10 份（500 漂移样本） | A | 2026-12-10 21:39 |
| docs/chaoxing-research/live/mobile_probe_sink.json | JSON 数据集 | v2 汇点扫描 272 份 | A | 2026-12-10 21:37 |
| docs/chaoxing-research/live/mobile_sweep.json | JSON 数据集 | v2 扫描中表 | A | 2026-12-10 21:35 |
| docs/chaoxing-research/live/mobile_surface_matrix.json | JSON 数据集 | 15 族/99 请求四态矩阵（405 铁证） | A | 2026-12-10 22:10 |
| docs/chaoxing-research/live/mobile_responses_decoded.json | JSON 数据集 | 响应解码样本 | A | 2026-12-10 21:40 |
| docs/chaoxing-research/live/portal_api_index.json | JSON 数据集 | 公开课程门户 API 索引 | A | 2026-12-10 21:13 |
| docs/chaoxing-research/live/probe-risk.json | JSON 数据集 | 未登录/限速首轮回执 | A | 2026-12-10 21:13 |
| docs/chaoxing-research/live/probe-risk2.json | JSON 数据集 | 限速二轮（0B/403 指纹） | A | 2026-12-10 21:14 |
| docs/chaoxing-research/live/probe-risk3.json | JSON 数据集 | 限速三轮 | A | 2026-12-10 21:14 |
| docs/chaoxing-research/live/probe-risk4.json | JSON 数据集 | 限速四轮（突发对照） | A | 2026-12-10 21:15 |
| docs/chaoxing-research/live/_topic_scan.json | JSON 数据集 | 章节/讨论页主题扫描 1 | A | 2026-12-10 21:32 |
| docs/chaoxing-research/live/_topic_scan2.json | JSON 数据集 | 主题扫描 2 | A | 2026-12-10 21:33 |
| docs/chaoxing-research/live/_topic_scan3.json | JSON 数据集 | 主题扫描 3 | A | 2026-12-10 21:35 |

### 2.3 live/ 抓包与脚本目录（聚合行，单文件不逐一列出）

| 路径 | 规模 | 内容 | 证据级别 | 时间范围 |
|---|---|---|---|---|
| docs/chaoxing-research/live/raw/ | 564 个文件 | 主抓包仓：课程/章节 cards、活动、通知、讨论、作业、考试、签到链（含 raw/matrix 38 份、raw/live_chain 链式回执） | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw2/ | 40 个文件 | 第二轮补充抓取（认证态页面/JS） | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw3/ | 45 个文件 | 第三轮补充抓取 | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw30/ | 31 个文件 | 30 号考试链原始回执（r1~r12 探针） | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw31/ | 73 个文件 | 31 号签到实战复核回执 | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw_auth2/ | 6 个文件 | 登录二次抓取 | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw_mobile/ | 411 个文件 | mobilelearn v2 穷举（precise/rootsweep/bigsweep/sink + surface 5 份） | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw_res/ | 51 个文件 | 19 号资料/云盘/预览链路 | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/raw_video/ | 266 个文件 | 20/33 号视频元数据、播放器 JS、上报负结果 | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/probe35/ | 6 个文件 | 35 号作业链探针（_hw35a~f.py） | A | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/edge-profile/ | 162 个文件 | 浏览器配置缓存（非证据，索引时排除） | — | 2026-12-10 21:03–22:09 |
| docs/chaoxing-research/live/__pycache__/ | 2 个文件 | Python 字节码缓存（非证据） | — | 2026-12-10 21:03–22:09 |

- live/ 根目录另有 260 个 .py 探针脚本（_hw1~22、_msg_probe1~22、_ex30_probe1~12、_mobile_surface*、_live_* 等），均为 A 级复现入口，不属于证据本体。
- docs/chaoxing-research/ 去缓存后共 1838 个文件；含 edge-profile 与 __pycache__ 的全量为 2002 个。

### 2.4 docs/chaoxing-site/（14 个文件，站点侧独立采集）

| 路径 | 类型 | 覆盖主题 | 证据级别 | 最后修改 |
|---|---|---|---|---|
| docs/chaoxing-site/README.md | Markdown | 站点实测总述：七菜单、公开门户、来源复采 | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/ALL-PROTOCOLS.md | Markdown | 合并协议总表（登录/课程/菜单/门户/学习/签到/拍照） | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/all-protocols.json | JSON | 机器可读协议清单（字段/证据/状态） | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/course-views.json | JSON | 七菜单实际字段名与文档链（保留大小写） | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/signin-protocol.md | Markdown | 签到类型映射、预签到链、提交字段 | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/public-index.json | JSON | 第一方入口与公开文档抓取索引（含 TLS 失败记录） | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/public-course-traffic.json | JSON | 免登录公开门户 25 次响应 | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/evidence/activity-endpoint-traffic.json | JSON | 活动端点流量记录 | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/evidence/current-activities.json | JSON | 空文件（2 B） | C | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/sessions/20261210T120805543614Z.json | JSON | 登录窗口 76 次响应→29 组（脱敏） | A | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/sessions/20261210T124849001084Z.json | JSON | 空文件（2 B） | C | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/public/jsbridge.html | HTML 快照 | JSBridge 文档快照 | B | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/public/robot-auth.html | HTML 快照 | 智能体授权文档快照（相邻服务） | B | 2026-12-10 19:01–20:22 |
| docs/chaoxing-site/public/robot-course-sdk.html | HTML 快照 | AI 助教课程 SDK 文档快照 | B | 2026-12-10 19:01–20:22 |

> 注意：chaoxing-site 的会话记录只保留元数据（方法/主机/脱敏路径/查询键/状态码/MIME），不含 Cookie、请求头、查询值、POST 正文与响应正文。

## 3. 主题矩阵（21 项）

| 主题 | 状态 | 主要证据 | 缺口/边界 |
|---|---|---|---|
| 登录 | 已实测 | 09 · 10 · live/cookie.txt · auth_index.json · qr_state.json | 扫码与密码 AES-128-CBC 双路通；未覆盖短信/机构 SSO |
| 课程 | 已实测 | 07 · 09 · live/deep_index3.json | 19 门课；10 门为 17.7KB 空壳课（无章节节点） |
| 章节 | 已实测 | 07 · 14 · live/deep_index3.json | 372 节点 / 23 次实测；2 次 404 系无效 knowledgeId |
| 任务点-视频 | 已实测 | 14 · 33 · 20 · live/raw_video/ | 参数 100% 还原；上报端点 403【9011】/202【9010】端点级拒绝，成功回执未取得 |
| 任务点-文档 | 已实测 | 34 · 21 §8 · live/tp_doc_survey.json | 成功 200/45B status:true（幂等）；顶层 jobid 为空则前端不打卡 |
| 任务点-阅读 | 仅静态 | 37 §2 · 21 §3（readv2 契约） | 167 章 + 42 个 cards 页 0 例 read 型；无成败实测 |
| 签到-普通 | 已实测 | 31 · 36 · live/raw/live_chain/ | 18B『您已签到过了』；码/uid 语义已澄清 |
| 签到-手势 | 已实测 | 36 §2.2 · 17 | 参数与普通签到完全相同；校验在服务端 signType=3 分支 |
| 签到-位置 | 已实测 | 36 · 31 · 17 | latitude=-1 → locationAuthError_LCR007（24B）；address 与坐标须同时有效 |
| 签到-二维码 | 已实测 | 36 · 17 · 31 | enc 空 → 30B『签到失败，请重新扫描』；enc 值来源未闭合 |
| 签到-签到码 | 已实测 | 21 §9 · 36 · 31 | getPPTActiveInfo 回明文 signCode；78B 计错、5 次锁 1 小时、正确码→18B |
| 签到-拍照 | 仅静态 | 36 §2.2（objectId/ifphoto，B 级） | 无拍照活动样本，无真实回执；人脸开关仅见 openCheckFaceFlag |
| 作业 | 已实测 | 35 · 15 · live/hw_exam_evidence_work.json | 三级票 + DOM 拉题 + addStudentWorkNewWeb 保存成功；正式提交与查分只做只读 |
| 考试 | 已实测 | 30 · 15 · live/hw_exam_evidence_exam.json | openc 即网关票（无 openc → 869B [3004]）；交卷 saveUrl 未取得 |
| 讨论 | 已实测 | 16 · docs/chaoxing-site/sessions/ | groupweb getTopicList（bbsid 绑课程）；发帖/回复未做 |
| 通知 | 已实测 | 16 · 21 | 67KB/20 条 + 47 字段详情；uuid 作路径段须 %24 编码 |
| 消息/IM | 仅静态 | 16 · 18 · 25 §1.2 | 环信通道，token 运行期下发；v2 上 msg/* 全 404 |
| 直播 | 仅静态 | 20 · 25 §1.2（live/info）· 21 §6.1 | live/info 200 但 data:null；/ananas/job/live 回『这个任务点不存在』 |
| 云盘/资料 | 已实测 | 19 · live/raw_res/ | batchDownload 回 CDN 直链；预览免鉴权；pan-yz token 可用 |
| 成绩/学习记录 | 空白 | 25 §1.4（stu-datalist 200/158630B 仅页面级） | 无成绩接口穷举、无字段级解析 |
| 风控 | 已实测 | 12 · 33 · 21 §1 | 0B 限流、403/2382B 拦截页、202/4599B、9011、TCP RST 分级 |

### 3.1 统计

| 指标 | 数值 | 占比 |
|---|---|---|
| 主题总数 | 21 | 100% |
| 已实测 | 16 | 76.2% |
| 仅静态 | 4 | 19.0% |
| 空白 | 1 | 4.8% |

- 任务点三类：视频/文档已实测（2），阅读仅静态（1）。
- 签到六类：普通/手势/位置/二维码/签到码已实测（5），拍照仅静态（1）。
- 唯一空白项：成绩/学习记录（只有页面级 200，无字段级证据，无接口穷举）。

## 4. 缺口清单（按优先级）

| 优先级 | 缺口 | 现状证据 | 下一动作 |
|---|---|---|---|
| P0-1 | 视频任务点成功回执（刷课闭环唯一断点） | 端点级 403【9011】/202【9010】，四种参数组合只差 3 字节；TCP RST 升级 | 换账号或走客户端上报口，验证 200 + isPassed 写回；本账号停止重试 |
| P0-2 | 考试交卷 saveUrl 与交卷回执 | reVersionSubmitTestNew 仅 POST，全 0 → 57B『课程不存在』，合法 courseId → 60B『无权限访问』 | 需未交卷考试样本；先 GET 试卷页取 saveUrl 隐藏域 |
| P0-3 | 阅读任务点 0 样本 | readv2 契约存在，但 167 章 0 例 read 型 | 先用 cards 页 mArg 找 type=read 附件，再按 readv2 打卡 |
| P0-4 | 签到成功报文（普通/手势/位置/二维码/拍照五类） | 86 个签到活动全 status=2 已结束，userStatus 全 1，无法构造成功场景 | 需 status=1 进行中活动；成功文案与 18B『已签』必须逐字区分 |
| P1-1 | 人脸签到链路（openCheckFaceFlag） | 仅见开关字段；v2 face/* 三路径全 404 | 抓 getPPTActiveInfo 中 openCheckFaceFlag=1 的活动，观察 stuSignajax 是否新增字段 |
| P1-2 | 拍照签到 objectId/ifphoto 实测 | 参数槽 B 级（36 §2.2），无真实回执 | 同上，需 signType=1 活动 |
| P1-3 | 直播任务点与直播详情 | /ananas/job/live 回『这个任务点不存在』；live/info 恒 data:null | 找含直播任务点的课程（cards 内 type=live），再取 ananas/status |
| P1-4 | IM 消息列表 | 环信 token 运行期下发，4 个静态配置候选全 404 | 从已登录页面的环信握手流量取 org/app/userToken（需浏览器侧观察） |
| P1-5 | 成绩/学情字段化 | stu-datalist 200/158630B 仅页面级；stat2-ans 未探 | 解析 stu-datalist 结构 + stat2-ans/study-data/index 字段 |
| P1-6 | 文档 jobid 为空的任务点第二条路径 | 前端 window.open(webUrl)，property._jobid 顶替必得 39B | 走附件预览/下载链路取得 downloadEnc 后再回打卡 |
| P2-1 | v2 端点存在性判据漂移 | 同一路径 21:59 404/120B、22:07 起 500/224B；仅 200/405 可证存在 | 以 405 为铁证，404/500 只记『当窗口未命中』 |
| P2-2 | 云盘批量下载 8MB 截断 | http.rs:9 上限 8MB | 分片或流式落盘，校验 CDN Content-Length |
| P2-3 | 讨论发帖/回复、通知回复点赞 | 本轮红线内未做（写操作） | 读取侧已通；写侧需另行授权口径 |
| P2-4 | 微课 microTopicId 服务端不校验 | 缺参数位 → 202/4599B 风控页 | 保持参数位存在，值按 _mid == property.mid 匹配 |

## 5. 下一轮最值得抓的 10 个 URL（全部只读 GET）

| # | URL | 目的 | 判定判据 |
|---|---|---|---|
| 1 | GET https://mooc2-ans.chaoxing.com/mooc2-ans/coursedata/stu-datalist?courseid=266935526&clazzid=154264698&enc=<enc_B> | 成绩/学情页字段化（已知 200/158630B） | 出现分数、学时、进度等字段名 |
| 2 | GET https://stat2-ans.chaoxing.com/study-data/index?courseId=266935526&classId=154264698 | 学习记录/成绩趋势入口（仅菜单级证据） | 200 HTML 且含成绩表容器 |
| 3 | GET https://mooc1.chaoxing.com/mooc2-ans/mycourse/studentcourse?courseid=266935526&clazzid=154264698&enc=<enc_A>&cpi=567514089 | 找 read 型章节（候选课程池） | 返回章节节点数 > 0 |
| 4 | GET https://mooc1.chaoxing.com/mooc-ans/knowledge/cards?clazzid=&courseid=&knowledgeid=<kid>&num=0&ut=s&cpi=567514089&v=2025-0424-1038-4&mooc2=1 | 取 mArg.attachments 找 type=read | attachments 中出现 type=read |
| 5 | GET https://mooc1.chaoxing.com/mooc-ans/job/readv2?jobid=&knowledgeid=&courseid=&clazzid=&jtoken=&checkMicroTopic=true | 阅读任务点打卡（契约验证） | 200/45B status:true = 通则成立；39B = 类型层拒绝 |
| 6 | GET https://mooc1.chaoxing.com/ananas/status/<liveObjectId>?k=2676&flag=normal | 直播任务点元数据 | 200/978B 级结构；假 objectId → 404/776B |
| 7 | GET https://mooc1.chaoxing.com/ananas/job/live?jobid=&knowledgeid=&courseid=&clazzid= | 直播任务点打卡存在性 | 『这个任务点不存在』→ 换真实点；200 JSON 即通 |
| 8 | GET https://mobilelearn.chaoxing.com/v2/apis/live/info?liveId=<真实liveId> | 直播详情（当前恒 data:null） | result:1 且 data 非 null |
| 9 | GET https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId=<进行中aid> | 找 status=1 与 openCheckFaceFlag=1 的签到活动 | status=1 且 signCode/openCheckFaceFlag 有值 |
| 10 | GET https://mooc1.chaoxing.com/mooc-ans/mooc2/work/task?courseId=266935526&classId=154264698&workId=&workAnswerId=&enc=<per-work_enc>&cpi=567514089 | 未交作业题面 → 取 #enc_work 与 workAnswerId | 200 且含 div.questionLi 与 #enc_work |

抓取纪律：单会话 ≤ 200 次请求、间隔 ≥ 1.7s、命中 202/403/0B 立即退避 60s；不得对进行中签到活动做任何提交以外的尝试；遇到 9011 直接停手。

## 6. 约束与红线（本轮复核）

- 只允许 GET；未发生 POST/PUT/DELETE（历史文档中的提交均为既有产物，本轮未复现）。
- 未提交作业/考试/签到，未播放视频超过 0 秒，未新建直播，未修改账号任何数据。
- rust/ 下源码零改动；本索引只写入 docs/chaoxing-research/00-evidence-index.md 与 live/evidence_index.json。
- Cookie 仅用于读取；cookie.txt 为单行 k=v，含 vc3/route，缺 route 会被判未登录。

## 7. 变更记录

| 时间 | 变更 |
|---|---|
| 2026-12-10 22:5x | 首版：33 篇报告 + 38 个数据集 + 10 个抓包目录 + 14 个站点文件入索引；主题矩阵 21 项；缺口 14 条；候选 URL 10 条 |
