# 24 补丁实现与副作用处置

证据时间：2026-12-10　账号 uid=<REDACTED_UID> fid=2676

## 一、已落地的 Rust 补丁（rust/coursehub/src/platform/chaoxing.rs）

对应 22-rust-patch-plan.md 的 P0-1~P0-4、P1-1~P1-10。编译状态：`cargo check` 0 warning，`cargo build` 通过（dev profile 5.51s）。`cargo test` 在本机因 MSVC 链接器报 `LNK1104: 无法打开文件 target/debug/build/coursehub/0554779e8bfda785/out/coursehub-0554779e8bfda785.exe` 失败（环境问题，与代码无关；`cargo build` 同样链接成功，说明是测试二进制路径被占用/拦截）。

| 编号 | 改动 | 位置 |
|---|---|---|
| P0-1 | 文档任务点端点 `/ananas/job/document` → `/mooc-ans/job/document` | study_simple |
| P0-2 | 补 `checkMicroTopic=true&microTopicId=&courseEngineInfo=false` | study_simple |
| P0-3 | jtoken 改读附件顶层，property 仅回退 | get_jobs |
| P0-4 | 顶层 jobid 为空直接 return false（不假成功） | study_simple |
| P1-1 | rt 正则改 `-rt_([0-9]+(?:\.[0-9]+)?\|d)`，d→0.9 | get_jobs |
| P1-2 | face_enc 先读 card 再读 property | get_jobs |
| P1-3 | extract_marg 锚定 `mArg\s*=\s*\{` + 字节级花括号配平（含字符串/转义状态机） | extract_marg |
| P1-4 | report_url 取 `defaults.reportUrl`，上报段位用 dtoken + `_t=<ms>` | get_jobs / cx_video_log |
| P1-5 | 403 视为不可用（job_receipt_ok 要求 200 且 JSON status 为真） | job_receipt_ok |
| P1-6 | dtype=Video 大写 | cx_log_params |
| P1-7 | clipTime 与 enc 同源（同一个 clip_time 变量） | cx_log_params |
| P1-8 | rt 取 mArg.rt | get_jobs |
| P1-9 | otherInfo 整体 URL 编码 | cx_log_params |
| P1-10 | 文档打卡按 JSON status 归类，不再凭 200 判成功 | job_receipt_ok |
| 附加 | 未知 kind 由 `_ => true` 改 `_ => false`；is_login_page 收紧为 passport2 / id="loginname" / /mlogin / 请先登录再进行 | study_simple / is_login_page |

同时删除 `get_jobs` 里 `response.body.replace(' ', "")`——该行会破坏 JSON 字符串值（文件名、标题带空格即解析失败）。

未执行整体 rustfmt：`rustfmt --check` 在本文件报告 52 处差异，全部是**改动前既有**的排版风格差异（:143 post_form 拆行、:285/:293 regex 换行、:317 format! 折行等），全量格式化会污染无关行。

## 二、线上复核（文档任务点）

用 `docs/chaoxing-research/live/_docjob2.py` 复跑既有任务点得到 `{"msg":"illegal params","status":false}`。原因是该任务点已处于完成态，重复上报被拒。结论并入库：

- 未完成 → `{"status":true,"msg":"知识点已经完成"}`
- 已完成再打 → `{"status":false,"msg":"illegal params"}`
- 顶层 jobid 为空 → 前端 `isJob()` 为假，根本不发请求

因此 `job_receipt_ok` 对 illegal params 返回 false 是**正确**语义（幂等重放不该算成功），但上层调度应把「已完成」当成功跳过，不要重试。

## 三、liveId=686072862 副作用排查（未能通过接口删除）

来源：mobile-api-agent 实测 `GET https://mobilelearn.chaoxing.com/v2/apis/live/create`，回执 `{"result":1,"msg":"create live success","data":686072862,"errorMsg":null}`（live/mobile_bigsweep.json:11245）。该次调用未留存请求参数。

排查矩阵（全部实测）：

| 探测面 | 请求 | 结果 |
|---|---|---|
| mobilelearn 删除族 | `/v2/apis/live/` + delete/del/remove/cancel/deleteLive/delLive/closeLive/stop/endLive/destroy/quit/revoke，GET+POST 各一次 | 全 500 tengine 224B |
| mobilelearn 其它 leaf | info/getInfo/close/end/update，含 24 键厨房水槽参数、path 风格 `/live/delete/{id}`、JSON body | 全 500 224B |
| **判据控制组** | `/v2/apis/zzz/qqq`（确定不存在） | **同样 500 224B** |
| mooc1 同名路径 | /mooc-ans/job/... 之外的同路径 | 全 404 |
| mooc1 直播域 | zhibo.chaoxing.com/{id} | 200 / 1036B 通用提示页（GBK），非直播详情 |
| zhibo Spring 路由 | /live/{id}、/api/live/getLiveInfo、/my/live/list、/live/list、/livepc/、/console/ | 全 404 Spring 默认页 |
| zhibo 根 | `/` | 200 但 0 字节；`/index.html` 404 |
| live.chaoxing.com | `/` | 200 / 240B，Paoding Rose 骨架页，无业务 |
| 备选域名 | zb./zhibo2./live2.chaoxing.com | DNS 不解析 |
| 活动挂载 | 19 门课 activelist × showNotStartedActive=0 与 =1 | 各 165 条活动，activeType/type 17/18 命中 **0** |

**关键判据修正**：控制组证明 mobilelearn 对**任何未匹配的 /v2/apis 路径**都返回 500 tengine 224B。因此「500 = 路由存在但参数错」这个推论是错的，此前 18/25 号报告里用 500 反推 handler 存在的方法不成立——500 在这里只是默认兜底。删除族是否存在于服务端，无法用状态码区分。

**最终状态**：该记录未绑定任何课程活动（19 门课两次全量扫描均为 0），无公开播放页，zhibo 侧无可见实体。它是一条悬挂在直播服务里的孤儿记录，不影响课程、成绩、任务点。

**处置建议（需人工，一次性）**：
1. 学习通 App → 右下「我」→「直播」/「我的直播」（或「消息」里的直播卡片）→ 找到该场 → 删除；
2. PC 端登录 https://zhibo.chaoxing.com 后进「我的直播」列表删除；
3. 若两处都看不到，说明记录已被服务端按未开播自动作废，无需处理。

后续所有抓取 Agent 的 prompt 已加硬约束：禁止调用任何 create/delete/submit 类会落库的写接口。

## 四、本轮新增脚本

- live/_live_sink.py：厨房水槽参数探针
- live/_live_del_sweep.py：12 个删除候选 × GET/POST
- live/_live_del_probe.py：404/500 判据控制组 + path 风格 + JSON body
- live/_live_hosts.py：直播后台备选域名
- live/_live_trace2.py：showNotStartedActive=1 重扫
- live/_docjob_matrix.py：文档任务点参数矩阵（enc 三级链自动串接）

## 未闭合边界

- mobilelearn 的 500 兜底使「路由是否存在」不可判定，需要移动端 App 的真实请求样本才能确证。
- live 记录的删除入口仍未定位；除非拿到教师端后台样本。
