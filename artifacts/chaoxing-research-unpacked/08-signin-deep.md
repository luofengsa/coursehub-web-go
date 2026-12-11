# 08 · 签到域最深度梳理

> 只读研究产物。时间基准：2026-12-10。范围：超星/学习通「课程签到」与「群签到」全链路；不含作业、考试、视频进度。
> 本文不新增任何写操作，不提交签到，不调用 `stuSignajax` 系列接口做真实提交。

## 0. 证据分级与本文的方法边界

沿用仓库既有三级（原文见 `docs/chaoxing-site/signin-protocol.md:5-11`：**A 本账号观察 / B 公开项目实测 / C 待复核推断**），本文把 A 再细分为三个子类，便于区分"真实报文"与"本仓库自己的代码"：

| 级别 | 含义 | 本文用法 |
|---|---|---|
| **A-流量** | 本仓库落盘的真实报文/实测记录 | `docs/chaoxing-research/live/raw/*`、`live/index.json`、`live/probe-risk.json` |
| **A-代码** | 本仓库自己的实现代码与自测 | `analysis-temp/*.py`、`analysis-temp/test_*.py` |
| **A-文档** | 本仓库此前的实测结论（二手，但出自本仓库实测） | `docs/chaoxing-site/signin-protocol.md`、`docs/chaoxing-research/05-*.md` |
| **B** | 公开项目源码/文档（独立复现，非第一方） | `analysis-temp/upstream-protocol.md`（lihe-he/xuexitong 快照） |
| **C** | 推断（无直接证据，本文一律显式标注） | 仅用于解释性说明 |

三条硬边界（写报告时严格遵守）：

1. **本仓库没有任何一次真实签到提交报文**。`docs/chaoxing-research/05-traffic-evidence-and-capture.md:139` 明确记录；`docs/chaoxing-site/all-protocols.json:340` 对 `pptSign/stuSignajax` 标 `state: "not executed; no private active sign-in and no successful variant validation"`。
2. **没有任何 `status==1`（进行中）的活动样本**，因此 `ifphoto`/`activeSort` 的真实取值分布只能靠 B 级映射，`05-traffic-evidence-and-capture.md:283` 已如此声明。
3. **本次联网核对上游失败**（详见附录 D）：`github.com` 被 fake-IP DNS 解析到 `127.0.0.1`，`web_fetch`/`read_page`/jsdelivr/kkgithub/bgithub/gitclone 全部失败；Gitee 搜索空；npm 无 `chaoxing-signin` 包。因此 **cxOrz/chaoxing-signin 的实际实现：未取得**；lihe-he/xuexitong 只能引用本仓库已有的快照 `analysis-temp/upstream-protocol.md`（B）。

---

## 1. 完整时序：activelist → 详情 → preSign → analysis → analysis2 → stuSignajax

### 1.1 时序图（带每步实测状态）

```
[0] 前置：登录 + Cookie（_uid/fid/_d/vc3，vc3 为 HttpOnly 硬门槛）
      POST passport2.chaoxing.com/fanyalogin                    A-代码 rust/coursehub/src/platform/chaoxing.rs:159-202
   ↓
[页面] GET mobilelearn.chaoxing.com/page/active/stuActiveList?courseId=0
      实测：403（未登录）                                        A-流量 live/probe-risk.json:35-42
   ↓ XHR
[1] 列表  GET /v2/apis/active/student/activelist
          ?fid&courseId&classId&showNotStartedActive=0&_=<ms>     A-文档 signin-protocol.md:38-47
      实测（参数全 0）：500 tengine                              A-流量 live/probe-risk.json:26-33
      实测（真实课 20 门）：200 JSON                              A-文档 signin-protocol.md:17-30
      响应：{"result":1,"data":{"activeList":[{id,nameOne,otherId,status,startTime,endTime,activeSort?,ifphoto?}]}}
   ↓ 过滤 status==1 && 0<=otherId<=5                             A-代码 analysis-temp/activity.py:192
[2] 详情  GET /v2/apis/active/getPPTActiveInfo?activeId=<id>
      实测（未登录）：200 {"result":0,"msg":null,"data":null,"errorMsg":"请登录后再试"}   A-流量 live/raw/activeinfo.json:1
      实测（activeId=1，无 Cookie）：同上（probe-risk.json:3-11）  A-流量
   ↓ 类型判定（见 §2）；提交前预检三步，代码强制顺序
[3] preSign  GET /newsign/preSign?courseId&classId&activePrimaryId=<id>
             &general=1&sys=1&ls=1&appType=15&tid=&uid=<uid>&ut=s    A-代码 analysis-temp/presign.py:37-48
      实测（参数全 0）：500 tengine                               A-流量 live/index.json:231-236
      实测（参数为 1）：302 → /widget/mobileError?errormsg=请登录后重试  A-流量 live/probe-risk.json:68-78
   ↓
[4] analysis GET /pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid=<id>   A-代码 analysis-temp/presign.py:55-58
      实测：200，130 字节，正文（A-流量 live/raw/analysis.html:1）：
        $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDOM&code='+'a739c0d230f97395c474edc5ee55762e',success:function(res){}});
      取 code 正则：code\s*=\s*'\+?'([0-9A-Za-z]+)'                A-代码 presign.py:22
   ↓
[5] analysis2 GET /pptSign/analysis2?DB_STRATEGY=RANDOM&code=<code>    A-代码 presign.py:75-78
      实测（真 code）：200，7 字节，正文 "success"                A-流量 live/raw/analysis2.html:1
      实测（code=全 0）：200，正文 "success"（同上语义）           A-流量 live/probe-risk.json:56-65
   ↓ sleep 500ms（对齐 H5 行为）                                   A-代码 presign.py:25,99-101
[6] 提交  GET（或 POST）/pptSign/stuSignajax                        A-代码 analysis-temp/base.py:97-100
      实测（未登录，activeId=1&uid=0&fid=0&courseId=0&classId=0&name=x）：
        200，27 字节，正文 "请先登录再进行签到"                    A-流量 live/raw/signajax.html:1 + live/index.json:263-275
      成功回执：success / success2（其余见 §5）                    A-代码 base.py:65-85
```

### 1.2 每步字段（提交侧全量）

公共参数（所有类型必需），实现见 `analysis-temp/base.py:110-129`：

| 字段 | 值来源 | 备注 |
|---|---|---|
| `activeId` | `activity.active_id` | 活动主键，列表 `id` 字段 |
| `uid` | 会话 `session.uid` | 来自 Cookie `_uid` |
| `fid` | 会话 `session.fid` | B 级称可传 0（upstream-protocol.md:191-200） |
| `courseId` | 课程 id | |
| `classId` | 班级 id | |
| `clientip` | 固定空串 | 本仓库实现固定 `""` |
| `appType` | 固定 `"15"` | 移动端标识 |
| `name` | 真实姓名（`opts.name`） | 为空时取账号 real_name（engine.py:260） |
| `useragent` | 固定空串 | GET 携带；B 称 POST(H5) 不带（upstream-protocol.md:191-200，C 待验） |
| `deviceCode` | 账号绑定设备码（可选） | base.py:127-128；engine.py:262 强调必须与账号固定值一致 |

实测报文（A-流量 `live/index.json:266`）确认了公共参数的子集真实形态：
`pptSign/stuSignajax?activeId=1&uid=0&fid=0&courseId=0&classId=0&name=x`。

### 1.3 时序中的"软依赖"

- **预检链不是硬门禁（A-代码）**：`presign.py:82-102` 的 `run_chain` 对每一步 `try/except`，任何一步失败只记录、不阻断提交；`engine.py:288-290` 在重登重试时直接 `skip_presign=True`。
- **未登录时 analysis/analysis2 仍返回 200（A-流量 + A-文档）**：因此这两个接口的响应**不能**用于判定登录态（`signin-protocol.md:49`；实测 `live/probe-risk.json:44-65` 无 Cookie 依旧 200）。判定登录态只能用 `activelist`(302/500)、`preSign`(302 mobileError)、`stuSignajax`(纯文本"请先登录再进行签到")、`getPPTActiveInfo`(result:0)。
- **analysis2 对 code 有效性无区分（A-流量，重要）**：真 code `a739c0d2…` 与全 0 code 都回 `success`（`live/raw/analysis2.html`、`live/probe-risk.json:56-65`）。这说明该接口在未登录/无效 code 下不返回否定语义；**服务端是否在提交时校验 code 未取得**（B 声称必需，本仓库未验证）。

---

## 2. 类型判定：otherId / ifphoto / activeSort

### 2.1 三级判定顺序（A-代码）

`analysis-temp/activity.py:134-156` 的 `classify()` 是唯一判定实现，顺序固定：

```
1) otherId -> _OTHER_ID_MAP（activity.py:55-61）
2) 若 otherId == 0：用 ifphoto 覆写（activity.py:142-147）
     ifphoto == 1 -> PHOTO，否则 PLAIN
3) 若仍 UNKNOWN：退回 activeSort（activity.py:149-154，映射 activity.py:63-69）
```

关键细节（易错点）：

- `otherId` 解析失败/缺失 → `-1` → UNKNOWN → 才会走 `activeSort` 兜底（activity.py:136-139）。
- `otherId == 0` 的覆写是**无条件覆盖**，即使 `_OTHER_ID_MAP[0]` 已给 PLAIN（activity.py:142-147）。
- `activeSort` 兜底只在 `kind is UNKNOWN` 时触发，**不会**纠正 `otherId` 已命中的类型（activity.py:149）。

### 2.2 映射表

| otherId | 语义 | 判定 | 证据 |
|---|---|---|---|
| 0 | 普通签到（`ifphoto=1` 时实为拍照） | PLAIN / PHOTO | activity.py:55-61,142-147；A-文档 signin-protocol.md:21-28 记为"0 普通/签退" |
| 1 | **未出现在映射中** → UNKNOWN → 走 activeSort | — | activity.py:55-61 无键 1（C：可能与签退/旧版有关，未取得） |
| 2 | 二维码签到 | QRCODE | activity.py:57 |
| 3 | 手势签到 | GESTURE | activity.py:58 |
| 4 | 位置签到 | LOCATION | activity.py:59 |
| 5 | 签到码/口令签到 | SIGNCODE | activity.py:60 |
| null/缺失 | 非签到活动 | 列表阶段被过滤 | 列表过滤 `0<=otherId<=5`，activity.py:192 |
| ≥6 | 未命中映射 → activeSort 兜底 | 见 2.3 | activity.py:149-154 |

| activeSort | 语义 | 判定 | 证据 |
|---|---|---|---|
| 5 | 人脸签到 | FACE | activity.py:64；A-文档 ALL-PROTOCOLS.md:82-90（推断项） |
| 6 / 7 / 8 | 二维码签到（7 约 30 秒轮换） | QRCODE | activity.py:65-67；B upstream-protocol.md:141 |
| 9 | 签到码签到 | SIGNCODE | activity.py:68 |
| 其它 | UNKNOWN → 跳过 | UNKNOWN | activity.py:154 + `__init__.py:72-73` "未知签到类型，跳过" |

> 注意 `ifphoto` 与 `activeSort` **在列表样例中未出现**（`signin-protocol.md:17-30`，A-文档），因此列表阶段的判定只靠 `otherId`；详情接口是补全 `ifphoto/activeSort` 的唯一可信来源（B，upstream-protocol.md:123-141）。本仓库 `engine.py:272-280` 在"列表判为 PLAIN"时**额外拉一次详情**来纠类型，正是为覆盖这一缺口。

### 2.3 各类型参数差异矩阵

以 `base_params`（base.py:110-129）为基线，各类型增量如下：

| 类型 | 增量参数 | 方法 | 代码位置 |
|---|---|---|---|
| 普通 PLAIN | `latitude=-1&longitude=-1` | GET | general.py:43-44 |
| 手势 GESTURE | 同普通（`latitude=-1&longitude=-1`，无 `signCode`） | GET | general.py:43-49（`kind=GESTURE` 仅用于标记） |
| 签到码 SIGNCODE | `latitude=-1&longitude=-1` + `signCode=<口令>` | GET | general.py:45-46,52-56 |
| 位置 LOCATION | `latitude`,`longitude`（BD-09，6 位小数，默认 8 m 抖动）、`address`、`ifTiJiao=1` | GET | location.py:32-42,58-66 |
| 拍照 PHOTO | `objectId=<云盘对象>` + `latitude=-1&longitude=-1` | GET | photo.py:126-134 |
| 二维码 QRCODE | `enc=<码串>` + `latitude=-1&longitude=-1`；可选 `location={"result":"1","address","latitude","longitude","altitude"}` | GET | qrcode.py:48-55,25-37 |
| 人脸 FACE | 未实现（本仓库上游直接返回不支持） | — | `__init__.py:66-71` |

坐标与地址的取值规则（A-代码）：

- 位置签到缺经纬度（空或 `-1`）→ 直接拒绝，提示填 `default_lat/default_lon`（location.py:46-51）。
- 抖动：`jitter()` 半径默认 8 m，经度按 `cos(纬度)` 收缩，输出 6 位小数（location.py:32-42）。
- 二维码签到的 `location` 只在经纬度都有效时附加（qrcode.py:50-51），但**同时**把 `latitude/longitude` 置 `-1`（qrcode.py:52）——即位置信息走 `location` JSON，不走顶层字段。
- `ifTiJiao=1`：位置签到必需（location.py:64）；B 称缺省则"只回距离、不落库"（upstream-protocol.md:213，C 未验证）。

---

## 3. 群签到 vs 课程签到

### 3.1 差异对照

| 维度 | 课程签到 | 群签到 | 证据 |
|---|---|---|---|
| 准备接口 | `GET /newsign/preSign` | `GET /sign/preStuSign` | endpoints.py:35,45 |
| 提交接口 | `/pptSign/stuSignajax` | `/sign/stuSignajax` | endpoints.py:38,46；all-protocols.json:332-362 |
| `general` | `1` | `0` | presign.py:41；upstream-protocol.md:248-257 |
| `sys` | `1` | `0` | presign.py:42；同上 |
| `appType` | `15` | `0` | presign.py:44；同上 |
| `courseId/classId` | 真实值 | `courseId=null&classId=0` | 同上 |
| `chatId` | 不传 | 必需（来自群消息） | all-protocols.json:349；upstream-protocol.md:248-257 |
| `tid` | 空串 | 群会话 tid | 同上 |
| `atype` | 不传 | `null` | 同上 |
| `ut` | `s` | 不传 | presign.py:47；upstream-protocol.md:248-257 |
| 未登录回执 | `请先登录再进行签到` | `用户未登录` / `未登陆或其他` | endpoints.py:45-46（[验]） |

### 3.2 说明

- 两条链**共享同一套类型判定与提交参数语义**，差异集中在"活动上下文从哪来"：课程链用 `courseId/classId`，群链用 `chatId/tid`，且以 `courseId=null` 表示无课程绑定（upstream-protocol.md:248-257）。
- 群签到的 `preStuSign` 未登录回执是"200 + 用户未登录"，**不是 302**（endpoints.py:45），与课程 `preSign` 的 302 完全不同 —— 判定代码必须分开处理，否则会把群链的未登录误判成"接口正常"。
- 本仓库 A 级实测**完全没有覆盖群链**：`live/probe-risk.json` 的 8 条 URL 里无 `/sign/preStuSign`；`all-protocols.json:343-362` 两条均 `state: "not exercised"`。故本节除端点与字段外，服务端行为全部来自 B。
- 代码层缺口：`analysis-temp/__init__.py` 的 `do_sign` 分派（`__init__.py:55-73`）只走课程链，无群签到分支。

---

## 4. 签退、人脸、二维码 enc

### 4.1 签退

**结论：本仓库未取得任何签退端点。** 证据链：

- 类型枚举无签退（`activity.py:40-45`：LOCATION/PHOTO/QRCODE/SIGNCODE/FACE/UNKNOWN，无 SIGNOUT）。
- `all-protocols.json` 的 attendance 分类只有列表/详情/preSign/analysis/analysis2/stuSignajax/preStuSign/stuSignajax（`:277-363`），无签退项。
- `signin-protocol.md:21-28` 把 `otherId=0` 记作"普通/签退"，这是**唯一**与签退相关的线索（C：可能同一 `otherId` 由活动状态区分出/入）。
- 全仓库检索 `签退|signOut|signBack` 仅命中与本主题无关的浏览器配置文件（`analysis-temp/edge-capture-profile/Ad Blocking/blocklist:1` 等）。

处理建议：签退不就 `stuSignajax` 做猜测性实现；需要真实样本（进行中的 `otherId=0` 活动 + 一次真实签退）才能定字段。

### 4.2 人脸签到

- 判定：`activeSort=5 → FACE`（activity.py:63-64）。
- 实现态度：上游明确不自动化 —— `__init__.py:66-71` 返回"人脸签到需要已采集人脸并通过活体协议，本项目不在自动流程内处理"；`activity.py:52` 把 `face` 列入"需外部输入"。
- 端点：**未取得**。全仓库无人脸采集/活体相关 URL；`signin-protocol.md:55-63` 的类型表也未给人脸参数。

### 4.3 二维码 enc：来源、格式、时效

**来源（三条）**

1. **二维码文本解析**（主路径）：`extract_enc()`（qrcode.py:58-76）支持三种形态 —— `…?enc=XXXX&…`、`enc=XXXX&…`、纯 enc 串；遇到 `/` 且无 `enc=` 判为无效返回空。
2. **preSign 页面顺带**：B 称部分活动页里带 `enc`（upstream-protocol.md:167，C 未验证）。
3. **凭 activeId 反查**：B 记录 10 条候选路径全部 `tengine 500`（upstream-protocol.md:371-381），**不可由 activeId 推导**。

**格式与语义（B）**：28 位字母数字、服务端查表、不绑学生（全班通用）、过期回"签到失败，请重新扫描"（upstream-protocol.md:383-392）。

**时效与缓存策略（A-代码）**

- 缓存键 `enc:<activeId>`，默认 `enc_ttl=120` 秒（upstream-protocol.md:425-436）。这是**保守值**，不是服务端真实 TTL。
- 提交时若未显式给 enc，先查缓存（engine.py:264-269）。
- 抢码时序（B 实测记录，upstream-protocol.md:394-423）：opencv 解码 13–14 ms、缓存命中 0 ms、未命中全量扫约 10000 ms、提交 300–1500 ms；因此**提交不重试**（base.py:88-107 注释：重试会拖过期）。
- 缺失 enc 直接拒绝并提示（qrcode.py:41-46）。

**本仓库 A 级实测覆盖**：`live/probe-risk.json` 未测任何 enc 相关路径；`all-protocols.json` 无 enc 条目。故 enc 的**真实 TTL 未取得**。

---

## 5. 成功 / 失败 / 未登录 / 限流 的响应文本与判定

### 5.1 判定总表

| 场景 | 接口 | 响应原文 | 判定 | 证据 |
|---|---|---|---|---|
| 成功 | `pptSign/stuSignajax` | `success` | 成功 | base.py:69-70（`SUCCESS_TOKENS`） |
| 成功（变体） | 同上 | `success2` | 成功 | 同上（A-代码） |
| 失败 | 同上 | `fail` | 失败 | base.py:74 |
| 需二维码 | 同上 | `fail-need-qrcode` | 失败，需 enc | base.py:75 |
| 需滑块 | 同上 | `validate` | 失败，风控 | base.py:76 |
| enc 过期 | 同上 | `签到失败，请重新扫描` | 失败 | base.py:77；B upstream-protocol.md:179-187 |
| 重复签到 | 同上 | `您已经签到过了` | 失败（幂等） | base.py:78 |
| 位置超范围 | 同上 | `距离签到位置 N 米` | 失败 + 距离 | base.py:83-84；location.py:76-79 |
| 未登录 | `pptSign/stuSignajax` | `请先登录再进行签到`（200，27B） | 未登录 → 重登 | **A-流量** live/raw/signajax.html:1；base.py:102-103 抛 AuthExpired |
| 未登录 | `pptSign/stuSignajax`（群） | `用户未登录` / `未登陆或其他` | 未登录 | endpoints.py:46 |
| 未登录 | `getPPTActiveInfo` | 200 `{"result":0,"msg":null,"data":null,"errorMsg":"请登录后再试"}` | 未登录 | **A-流量** live/raw/activeinfo.json:1 |
| 未登录 | `activelist` | 302 → `passport2.chaoxing.com/mlogin` | 未登录 | A-文档 signin-protocol.md:38-47 |
| 未登录 | `newsign/preSign` | 302 → `/widget/mobileError?errormsg=请登录后重试` | 未登录 | **A-流量** live/probe-risk.json:68-78 |
| 未登录 | `preStuSign` | 200 + `用户未登录` | 未登录 | endpoints.py:45 |
| 登录态失效（cookie） | 任意 | 302 到 passport2 / 200 登录页 HTML | 未登录 | `is_login_page()` chaoxing.rs:249-251 |
| 参数非法 | `activelist` | 500 `tengine` HTML | **非未登录**，参数错误 | **A-流量** live/probe-risk.json:26-33 |
| 参数非法 | `preSign` | 500 `tengine` HTML | **非未登录** | **A-流量** live/index.json:231-236 |
| 无活动 | `activelist` | `{"result":1,"data":{"activeList":[]}}` | 正常空集（≠ null） | A-文档 upstream-protocol.md:360 |
| 限流（疑似） | `activelist`/`getPPTActiveInfo` | 200 + `{"result":1,"data":null}` | 限流（result 仍为 1） | B upstream-protocol.md:38；A-代码 activity.py:75-93 的 `is_logged_out_payload` 做区分 |
| 限流（疑似） | `stuSignajax` | 空文本 | 疑似限流 | base.py:71-72 |
| 风控挑战 | 站点 | `/antispiderShowVerify.ac` 202 | 被切挑战页 | A-流量 docs/chaoxing-research/05-*.md:33 |
| 风控文案 | 任意页面 | 含 `验证码`/`validate`/`访问频繁`/`操作频繁` | 停止 | chaoxing.rs:451-457（`blocked_body`） |

### 5.2 判定实现要点（可直接移植）

- **不要用整串相等**判定未登录。同一接口在 B 文档里是 `未登录或其他`，A 实测是 `请登录后再试`（`live/raw/activeinfo.json`）——二者都是 `result:0`。正确做法：先看 `result != 1`，再用关键词集合 `("未登录","未登陆","请登录","登录")`（activity.py:71-72）。
- **区分"未登录"与"限流"**：`result:1 + data:null` 是限流，`result:0` 才是未登录（B upstream-protocol.md:38；A-代码 activity.py:75-93）。
- **区分"500 tengine"与登录态**：500 是参数问题（A 实测两组），遇到 500 应当修正参数重试，**不可**当成掉登录去重登。
- **提交不重试**：`retries=1`（base.py:98-100），因为重试会消耗 enc 有效期（base.py:88-107 注释）。
- **HTTP ≥400 一律记失败**并带回原文（base.py:104-105）。

---

## 6. 本仓库 Rust 实现的覆盖与缺口（带行号）

### 6.1 结论

**`rust/coursehub/src/platform/chaoxing.rs`（1564 行）中签到实现为零。** 依据：

- 该文件内检索 `sign|签到|activelist|pptSign|preSign|activeSort|ifphoto|otherId` 结果为空数组（本次实跑）。
- 既有报告已给出同一结论：`docs/chaoxing-research/02-rust-implementation-map.md:13`（"完全没有签到（checkin/sign）能力"）、`:211-226`（类型分派为"未实现"，逐项列 `activeSort/ifphoto/otherId/经纬度/sign` 等未取得）、`:305`、`:341-342`。
- 全 rust 目录唯一的中文"签到"字面量在 `rust/coursehub/src/platform/icve.rs:360`，属职教平台（另一平台）的作业类型过滤。
- Web 层只有一条与提交相关的 501 门禁（`rust/coursehub/src/web/app.rs:721-729`，仅 `brush|doHomework`），无签到路由。

### 6.2 已具备、可直接复用的积木

| 能力 | 位置 | 对签到的用途 |
|---|---|---|
| HTTP 客户端 + Cookie 容器 | `chaoxing.rs:178-192`（`HttpClient` 用法） | 全部签到请求 |
| 登录（`fanyalogin`，AES 加密） | `chaoxing.rs:159-202`；`AES_KEY` `:26`；`aes_encrypt` `:223-231` | 掉登录后自动重登 |
| Cookie 持久化 | `chaoxing.rs:204-221` | 会话复用（vc3 HttpOnly 由客户端 Cookie 罐保存） |
| 登录页判定 | `chaoxing.rs:249-251` `is_login_page` | 302/登录页 → 未登录 |
| 风控文案判定 | `chaoxing.rs:451-457` `blocked_body` | 验证码/访问频繁/操作频繁 → 停 |
| 课程列表（含 `course_id/clazz_id/cpi`） | `chaoxing.rs:551+` `courses()` | 构造 `courseId/classId` |
| 学习通域名常量区 | `chaoxing.rs:25-36` | 新增签到域常量应紧随其后 |
| 账号/档案与设备身份 | `login_password_root` `:159-202`、`save_cookies_root` `:204-207` | `deviceCode` 绑定与多账号隔离 |
| 扫码登录会话 | `chaoxing.rs:1360-1365` `CxQrSession`、`:1495-1506` | 与二维码签到无关，勿混用 |

### 6.3 缺口清单（按实现顺序）

| # | 缺口 | 现状 | 建议落点 |
|---|---|---|---|
| 1 | 活动列表 `activelist` | 无 | 常量区 `chaoxing.rs:32` 后新增 `ACTIVE_LIST_URL`；新增 `sign.rs` |
| 2 | 活动详情 `getPPTActiveInfo` | 无 | 同上 |
| 3 | 类型判定（otherId/ifphoto/activeSort） | 无 | 移植 `activity.py:55-69,134-156` 为 `enum SignKind` + `classify()` |
| 4 | 预检链 preSign/analysis/analysis2 | 无 | 移植 `presign.py:22-102`（含 500 ms 延迟、code 正则、失败不阻断） |
| 5 | 提交 `pptSign/stuSignajax` | 无 | 移植 `base.py:110-129` 公共参数 + `:65-107` 判定 |
| 6 | 位置签到（BD-09 + 抖动 + `ifTiJiao`） | 无 | 移植 `location.py:32-79` |
| 7 | 签到码 `signCode` | 无 | 移植 `general.py:36-56`（注意 `checkSignCode` 已 500，勿实现） |
| 8 | 拍照 `objectId`（云盘 token/listres/upload） | 无 | 移植 `photo.py:23-135` |
| 9 | 二维码 `enc`（解析 + 缓存 + `location` JSON） | 无 | 移植 `qrcode.py:25-76` + 缓存 `enc:<activeId>`（TTL 120 s） |
| 10 | 群签到 `preStuSign`/`sign/stuSignajax` | 无 | 新增分支，注意 `general=0&appType=0&chatId` |
| 11 | 未登录/限流/500 三态判定 | 无（仅 `blocked_body`） | 扩 `chaoxing.rs:451-457` 语义，勿与 500 混淆 |
| 12 | 掉登录重试一次（`skip_presign`） | 无 | 参照 `engine.py:284-290` |
| 13 | 签退、人脸 | 无 | **不实现**（端点与协议未取得，见 §4.1/§4.2） |

### 6.4 一处风险提示（A-代码）

`chaoxing.rs:233-247` 的 `cx_enc` 是**视频播放**的 MD5 签名（`[{clazz_id}][{userid}][{job_id}][{object_id}][ms][d_yHJ!$pdA~5][ms][0_duration]`），与签到二维码 `enc` **不是同一个东西**。实现签到域时若误复用，会得到"签到失败，请重新扫描"（B upstream-protocol.md:383-392 对应文案）。

---

## 附录 A · 未取得清单（据实登记）

| 项 | 状态 | 依据 |
|---|---|---|
| 任何一次真实签到成功回执 | 未取得 | 05-*.md:139；all-protocols.json:340 |
| `status==1` 活动样本（`ifphoto/activeSort` 真值） | 未取得 | 05-*.md:283；signin-protocol.md:17-30 |
| 签退端点/字段 | 未取得 | §4.1 证据链 |
| 人脸签到端点/活体参数 | 未取得 | §4.2 |
| 二维码 `enc` 服务端真实 TTL | 未取得（仅 120 s 保守缓存） | upstream-protocol.md:425-436 |
| `analysis2` 与 `activeId`/时间的绑定关系 | 未取得 | 05-*.md:170；实测任意 code 都 success（live/probe-risk.json:56-65） |
| 跳过预检链后服务端是否计数 | 未取得 | 05-*.md:171 |
| `ifTiJiao` 缺失时的服务端行为 | 未取得 | 05-*.md:172（B 声称只回距离） |
| 群签到服务端行为（回执/时效） | 未取得 | all-protocols.json:343-362 `not exercised` |
| `checkSignCode` 可用路径 | 未取得（两路径 tengine 500） | endpoints.py:39-42；upstream-protocol.md:215-228 |
| cxOrz/chaoxing-signin 实际实现 | 未取得（网络不可达） | 附录 D |
| `otherId=1` 语义 | 未取得（映射表无此键） | activity.py:55-61 |

## 附录 B · 复现与复核命令

```bash
# 未登录态端点实测（只读，含 8 条签到相关 URL）
uv run python docs/chaoxing-research/live/_probe_risk.py     # 输出 live/probe-risk.json

# 协议自测（本地 fake 服务端，不发真实请求）
uv run pytest analysis-temp/test_e2e_sign.py -q
uv run pytest analysis-temp/test_live_payloads.py -q

# Rust 侧确认签到域为空
grep -rniE "sign|签到|activelist|pptSign|preSign|activeSort|ifphoto|otherId" \
  rust/coursehub/src/platform/chaoxing.rs      # 期望：无输出
```

## 附录 C · 证据索引

| 主题 | 文件:行号 | 级别 |
|---|---|---|
| 端点常量与登录态标注 | `analysis-temp/endpoints.py:33-52` | A-代码 |
| 预检链三步 + code 正则 + 500 ms | `analysis-temp/presign.py:22-102` | A-代码 |
| 类型映射与判定 | `analysis-temp/activity.py:49-69,134-156` | A-代码 |
| 列表过滤（status/otherId） | `analysis-temp/activity.py:159-208`（192 行） | A-代码 |
| 公共参数与 deviceCode | `analysis-temp/base.py:110-129` | A-代码 |
| 回执解析 + 未登录 + 不重试 | `analysis-temp/base.py:65-107` | A-代码 |
| 位置签到（抖动/ifTiJiao/距离） | `analysis-temp/location.py:32-79` | A-代码 |
| 签到码 / 手势 | `analysis-temp/general.py:36-56` | A-代码 |
| 拍照云盘四步 | `analysis-temp/photo.py:23-135` | A-代码 |
| 二维码 enc 解析/提交/location | `analysis-temp/qrcode.py:25-76` | A-代码 |
| 引擎重试与 enc 缓存复用 | `analysis-temp/engine.py:248-302` | A-代码 |
| 未登录四种表现表 | `analysis-temp/upstream-protocol.md:21-32` | B |
| 限流特征（result:1 + data:null） | `analysis-temp/upstream-protocol.md:38` | B |
| activelist/详情/preSign/analysis 字段 | `analysis-temp/upstream-protocol.md:99-167` | B |
| 提交回执与各类型参数 | `analysis-temp/upstream-protocol.md:171-228` | B |
| 拍照云盘流程 | `analysis-temp/upstream-protocol.md:232-245` | B |
| 群签到参数 | `analysis-temp/upstream-protocol.md:248-257` | B |
| enc 结论与 10 条无效路径 | `analysis-temp/upstream-protocol.md:367-392` | B |
| enc 缓存 TTL 120 s | `analysis-temp/upstream-protocol.md:425-436` | B |
| 扫描结果（38 入口/20 课/0 进行中） | `docs/chaoxing-site/signin-protocol.md:17-30` | A-文档 |
| 接口矩阵 | `docs/chaoxing-site/signin-protocol.md:38-47` | A-文档 |
| 类型表 | `docs/chaoxing-site/signin-protocol.md:55-63` | A-文档 |
| 公共字段 | `docs/chaoxing-site/signin-protocol.md:65` | A-文档 |
| 签到节汇总 | `docs/chaoxing-site/ALL-PROTOCOLS.md:65-92` | A-文档 |
| 协议清单签到条目 | `docs/chaoxing-site/all-protocols.json:277-363` | A-文档 |
| 未登录实测（详情/提交/列表/analysis） | `docs/chaoxing-research/live/probe-risk.json:1-91` | A-流量 |
| analysis 原文 | `docs/chaoxing-research/live/raw/analysis.html:1` | A-流量 |
| analysis2 原文 | `docs/chaoxing-research/live/raw/analysis2.html:1` | A-流量 |
| 未登录提交原文 | `docs/chaoxing-research/live/raw/signajax.html:1` | A-流量 |
| 详情未登录原文 | `docs/chaoxing-research/live/raw/activeinfo.json:1` | A-流量 |
| 云盘 token 未登录原文 | `docs/chaoxing-research/live/raw/panyz_token.html:1` | A-流量 |
| 实测索引（status/bytes/ms/sha256） | `docs/chaoxing-research/live/index.json:230-275,341-366` | A-流量 |
| 签到链无流量声明 / 时序还原 | `docs/chaoxing-research/05-traffic-evidence-and-capture.md:137-172` | A-文档 |
| 风控 202 证据 | `docs/chaoxing-research/05-traffic-evidence-and-capture.md:33` | A-流量 |
| Rust 无签到结论 | `docs/chaoxing-research/02-rust-implementation-map.md:13,207-226,305,341-342` | A-代码审计 |
| Rust 登录/加密/Cookie | `rust/coursehub/src/platform/chaoxing.rs:25-36,159-231` | A-代码 |
| Rust 登录页与风控判定 | `rust/coursehub/src/platform/chaoxing.rs:249-251,451-457` | A-代码 |
| Rust 课程列表/刷课/作业/扫码锚点 | `rust/coursehub/src/platform/chaoxing.rs:551,1166,1288,1360` | A-代码 |
| Web 501 门禁 | `rust/coursehub/src/web/app.rs:721-729` | A-代码 |

## 附录 D · 联网核对记录（cxOrz / lihe-he）

| 目标 | 尝试 | 结果 |
|---|---|---|
| `github.com/cxOrz/chaoxing-signin` | `web_fetch` 仓库页/raw/README | fetch failed（DNS 解析为 127.0.0.1） |
| 同上 | `read_page`（modsearch） | 报 "does not fetch the private or reserved target github.com -> 127.0.0.1" |
| 同上 | `api.github.com` tree、`raw.githubusercontent.com`、`cdn.jsdelivr.net`、`raw.gitmirror.com`、`raw.kkgithub.com`、`bgithub.xyz`、`gitclone.com` | 全部 fetch failed / 502 |
| 同上 | Gitee `/api/v5/search`（`chaoxing-signin`、`学习通签到`） | 返回 `[]` |
| 同上 | npm 镜像 `registry.npmmirror.com` | 无 `chaoxing-signin` 包（404）；`/v1/search?text=签到` 仅无关包 |
| 同上 | search（web_search / Bing / 搜狗 / 博客园） | 搜索被降级或无关（Bing 返回无关结果、搜狗验证码、博客园 0 篇） |
| `github.com/lihe-he/xuexitong` | 同上 | 未取得；改用本仓库快照 `analysis-temp/upstream-protocol.md`（B） |
| 参考链接（本仓库既有引用） | `https://github.com/cxOrz/chaoxing-signin`（`analysis-temp/experience.md:19` 评为"参考价值最高"）、`https://github.com/lihe-he/xuexitong`（`docs/chaoxing-site/signin-protocol.md:13`，快照提交 `d164be0`） | 仅作为待核对线索列出，内容未取得 |

> 结论：本次**未**取得 cxOrz 项目的任何源码内容；本文所有 B 级内容全部来自本仓库已固化的 lihe-he/xuexitong 快照。任何把 cxOrz 的具体实现细节写进结论的做法都属于编造，本文不采用。
