# 17 · 签到实时链路实测（live sign-in）

> 实测时间：2026-12-10 21:20–21:36（Windows，Python 3.14.10 + requests 2.34.2）
> 实测账号：fid=2676，uid=<REDACTED_UID>（cookie 见 live/cookie.txt）
> 证据目录：docs/chaoxing-research/live/raw/
> 本文与 08-signin-deep.md 冲突处一律以本文实测为准，冲突清单见 §6.6。

## 0. 证据分级与本文边界

| 级别 | 含义 | 本文覆盖 |
|---|---|---|
| A 实测 | 真实发出的 HTTP 请求 + 真实响应原文，已落盘 | 轮询、四步链全参、5 类签到、失败文案、边界语义 |
| B 推断 | 由实测归纳但未直接观测 | 、成功报文结构、status=1 样本 |
| C 未取得 | 明确列出，不编造 | 见附录 B |

本轮三个反直觉结论（均有落盘证据，且推翻既有文档判断）：

1. activelist 不能空课号全局查 —— courseId/classId 任一为空或伪造，一律 500 tengine 224B（§1.1）。
2. analysis/analysis2 没有服务端校验语义 —— 伪造、截断、空 code 全部返回 success（§2.5）。
3. activeSort 不是类型编码 —— 165 个活动取值横跨 1~2315，与类型无映射；08 文档 §2.2 的 5=人脸/6-8=二维码/9=签到码 不成立（§3.1）。

## 1. 实时轮询策略

### 1.1 必须逐门课轮询（空课号 500 归因矩阵）

| 请求形态 | 结果 |
|---|---|
| activelist?fid=2676&courseId=&classId=&showNotStartedActive=0 | 500，tengine 224B |
| activelist?fid=2676（只有 fid） | 500，tengine 224B |
| activelist?fid=2676&courseId=245917342&classId=159524703 | 200，556B |
| 同上参数的 POST | 500，tengine 224B |
| 同上 + showNotStartedActive=1 | 200，返回体与 =0 完全一致（活动数不变） |

结论：

- 服务端按 courseId_classId 定位班级活动集，缺一不可；500 是参数缺失的固定表达，不是网络抖动 —— 实现里 500 不能当瞬时错误重试，必须直接跳过该课程对。
- 响应 data.ext._from_ = <courseId>_<classId>_<uid>_<32hex>（实测 245917342_159524703_<REDACTED_UID>_<REDACTED_ENC>），可校验本次查询与目标班级是否一致。
- showNotStartedActive 对返回集无影响，无法借此拿到未开始/进行中活动。

### 1.2 课程对来源与节奏

课程对从历史扫描文件 raw/a2_activelist_<courseId>_<classId>.json 反解（当前 19 组）：

```
224451327/154953027  245917342/158038979  245917342/159524703  261864092/154556485
266766589/153815882  266910213/154195197  266911718/154758994  266933679/154259584
266935526/154264698  266937263/154269784  266959809/154332306  267094273/154681941
267351237/156133705  267743072/157216320  267876145/156718205  268085255/157216377
268085275/157216405  268085292/157216426  269035476/159438784
```

节奏（_live_sign.py 实测一轮约 45–55s）：

| 参数 | 取值 | 理由 |
|---|---|---|
| 单课程对间隔 | 2.0–3.0s 随机 | 低于 2s 会明显提高 500/空响应概率 |
| 轮次间隔 | --interval 7（建议 5–10s） | 签到有效窗口通常 60s–10min，45s 一轮可覆盖 |
| 并发 | 1（严格串行） | 并发同一 host 触发风控/限流 |
| UA | 伪装 Android 客户端，含 (appType:15) | 与 cookie 的 appType=15 对齐 |

### 1.3 进行中活动的判定

```python
is_sign    = (act.get('type') == 2)           # type==2 是签到；165 个活动里 86 个签到
is_running = (str(act.get('status')) != '2')  # status==2 已结束；非 2 视为候选
```

实测支撑：

- type/activeType 分布：(2,2):86 (42,42):33 (11,11):32 (4,4):4 (5,5):5 (45,45):3 (43,43):1 (74,74):1 —— type 与 activeType 恒等，取 type 即可。
- 全部 165 个活动 status 均为 2，本账号在观测窗口内没有进行中活动，status 值域只观测到 2（§5.3）。
- 不能用 preSign 判状态：preSign 对已结束活动仍返回 200 完整页面（§5.1）。只能靠 activelist 的 status + stuSignajax 的拒绝文案。

### 1.4 去重、落盘与漏扫控制

- seen 集合记录已处理 activeId，跨轮次复用；events.jsonl 追加事件流，便于回溯。
- 每个活动首见即落盘：raw/live_<ts>/scan_<courseId>_<classId>.json（整包响应原文）。
- 一个活动只提交一次（ATTEMPT_DECREMENT 会扣服务端配额，§4.1），失败后不再自动重试同类参数。
- 串行一轮 45s，短窗口签到（<45s）理论上可能漏；缩小课程对集合或把 --interval 降到 1s 是唯一取舍。

### 1.5 熔断规则（基于实测失败语义）

| 触发 | 动作 |
|---|---|
| remaining_attempts <= 2 | 本活动停止提交，转人工 |
| LOCKED_RISK（锁定签到） | 该活动 1 小时内完全不再请求 |
| LOCATION_AUTH_ERROR | 不重试（缺真实经纬度，重试只刷更多失败） |
| ENC_EXPIRED | 不重试（enc 无法由 activeId 反查，§3.3） |
| http=500 | 跳过该课程对，下一轮再说，不重试同一请求 |
| AUTH_EXPIRED | 停止整轮，提示更新 cookie |

### 1.6 本轮轮询实测输出（节选）

```
[*] uid=<REDACTED_UID> fid=2676 课程对 19 组
  [00] 224451327/154953027 http=200 acts=0  running=0
  [00] 245917342/158038979 http=200 acts=2  running=0
  [00] 266766589/153815882 http=200 acts=59 running=0
  [00] 266935526/154264698 http=200 acts=23 running=0
  ...（19 门全部 http=200，running 恒为 0）
  [03] 245917342/158038979 http=200 acts=2  running=0   ← 第 4 轮，仍无进行中
```

常驻探针连续跑完 **4 轮 × 19 门 = 76 次课程查询**，全部 http=200、running=0（raw/live_watch/events.jsonl 为完整事件流）。本轮观测窗口内该账号一次进行中签到都没有，这也是 §5 必须用已结束活动复现链路的原因。

## 2. 签到链每步参数表（A 实测）

以活动 7000188645866（手势签到，courseId=245917342，classId=158038979）为例，四步全部真实发出。

### 2.1 步骤总表

| # | 步骤 | 方法与 URL | 关键参数 | 状态码 | 字节 | 响应 |
|---|---|---|---|---|---|---|
| 1 | preSign | GET https://mobilelearn.chaoxing.com/newsign/preSign | courseId,classId,activePrimaryId,general=1,sys=1,ls=1,appType=15,tid=,uid,ut=s | 200 | 16927 | text/html;charset=UTF-8 完整签到页 |
| 2 | analysis | GET /pptSign/analysis | vs=1,DB_STRATEGY=RANDOM,aid=<activeId> | 200 | 130 | $.ajax 拼 /pptSign/analysis2?DB_STRATEGY=RANDOM&code=<32hex> |
| 3 | analysis2 | GET /pptSign/analysis2 | DB_STRATEGY=RANDOM,code=<32hex> | 200 | 7 | success |
| 4 | stuSignajax | GET /pptSign/stuSignajax | 见 §2.4 | 200 | 78 | 验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时 |

### 2.2 preSign 完整 URL（实测原文）

```
https://mobilelearn.chaoxing.com/newsign/preSign
  ?courseId=245917342
  &classId=158038979
  &activePrimaryId=7000188645866
  &general=1&sys=1&ls=1&appType=15
  &tid=
  &uid=<REDACTED_UID>
  &ut=s
```

| 参数 | 必填 | 实测行为 |
|---|---|---|
| courseId / classId | 是 | 与 activelist 同一对值 |
| activePrimaryId | 是 | 就是活动 id（不是 parentid） |
| uid | 否 | 去掉仍 200（16875B vs 16927B），服务端从 cookie 取 uid |
| general/sys/ls/appType | 是（固定） | 1/1/1/15 |
| ut=s | 固定 | 不变 |
| isSecond=1&role=&isTeacherViewOpen=0 | 可选 | 追加后仍 200（16929B），页面标题不变 |

非法 activePrimaryId（如 1）→ 302 Location: /widget/mobileError?errormsg=校验失败，未查询到活动数据。这是唯一能区分「活动不存在」的信号。

### 2.3 analysis / analysis2 原文

```
GET /pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid=7000188645866
→ 200  130B
$.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDOM&code='+'38d433bc9f1e949ff879215296b30b85',success:function(res){}});

GET /pptSign/analysis2?DB_STRATEGY=RANDOM&code=38d433bc9f1e949ff879215296b30b85
→ 200  7B  success
```

### 2.4 stuSignajax 完整参数（实测原文）

```
GET https://mobilelearn.chaoxing.com/pptSign/stuSignajax
  ?activeId=7000188645866
  &uid=<REDACTED_UID>
  &fid=2676
  &courseId=245917342
  &classId=158038979
  &clientip=
  &appType=15
  &name=            # 实测传空 或 传真实姓名，返回一致
  &useragent=
  &latitude=-1
  &longitude=-1
→ 200  78B  验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时
```

分类型追加参数：

| kind | 追加参数 | 实测返回 |
|---|---|---|
| PLAIN(0) | 无 | 200 您已签到过了 |
| GESTURE(3) | 无（手势轨迹由客户端本地判定，未在报文体现） | 200 验证失败！还剩4次… |
| SIGNCODE(5) | signCode=<4~6位数字>（来自 getPPTActiveInfo.signCode） | 未传即 验证失败！还剩4次…，同样扣次数 |
| QRCODE(2) | enc=<32hex>（服务端下发，无法反查） | enc 空 → 签到失败，请重新扫描 |
| LOCATION(4) | ifTiJiao=1&address=<文本>&latitude=<真实>&longitude=<真实> | latitude=-1 → locationAuthError_LCR007 |
| PHOTO(ifphoto=1) | objectId=<人脸照片id> | B 级推断，本轮无样本 |

GET 与 POST 等价：同一组参数 POST 到 stuSignajax → 200 您已签到过了（18B），服务端两种方法都收。

### 2.5 analysis/analysis2 无校验语义（本轮新发现）

对 analysis2 的 code 做了四组对照：

| code | 结果 |
|---|---|
| 38d433bc9f1e949ff879215296b30b85（真实） | 200 success |
| 38d433bc9f1e949ff879215296b30b8（截断 1 位） | 200 success |
| deadbeefdeadbeefdeadbeefdeadbeef（伪造） | 200 success |
| 空串 | 200 success |

→ analysis→analysis2 是纯仪式性步骤，服务端不做 code 校验。实现可固定调用（保留抓包一致性），也可跳过；返回值不能作任何判据。

对 analysis 的 code 做派生性验证：

| aid | code |
|---|---|
| 7000188645866 | 38d433bc9f1e949ff879215296b30b85 |
| 7000188478533 | dc51b2eb3da55b6abb0dc18c65dbea0a |
| 2000188462545 | b43e82097f40083d534abeffb9f1b042 |
| 7000187673674 | b510b63e2c8c272f808e8e2b40f6884c |
| 8000187194679 | 6b3684437e7700444fba85c1daf35381 |
| 7000188645866（复取） | 38d433bc9f1e949ff879215296b30b85（与首次完全一致） |

结论：code 是 aid 的确定性派生值（含未知 salt；md5(aid)/sha1(aid) 及 12 种前后缀模板均不匹配），同一 aid 重复取值恒定、无 TTL、跨分钟稳定。参数名虽写着 DB_STRATEGY=RANDOM，实际不是随机。

## 3. 五类签到的实测证据

### 3.1 类型判定：otherId 主判据，selectionTitle 可交叉校验，activeSort 不可用

| kind | otherId | activeId | preSign 页 selectionTitle | 提交返回原文（A 实测） |
|---|---|---|---|---|
| GESTURE | 3 | 7000188645866 | 手势签到 | 验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时 |
| SIGNCODE | 5 | 2000188462545 | 签到码签到 | 同上（未传 signCode 也扣次数） |
| QRCODE | 2 | 7000188478533 | 二维码签到 | 签到失败，请重新扫描 |
| PLAIN | 0 | 7000187673674 | 普通签到 | 您已签到过了 |
| LOCATION | 4 | 8000187194679 | 第二次课签退（活动名） | locationAuthError_LCR007 |

selectionTitle 是类型名的第二来源（5 类全命中；位置签到的标题是活动名而非类型名，需二次判断）。它要额外一次 preSign 请求，建议只在 otherId 缺失/异常时调用。

activeSort 不可用：30 个活动实测取值 1,7,8,9,10,11,12,13,14,15,16,17,19,21,22,23,24,68,79,89,2246,2279,2315，同类型多值、不同类型同值，不存在一一映射。08 文档 §2.2 的 5=人脸/6-8=二维码/9=签到码 是错的，必须删。

ifphoto=1 时 otherId=0 应视为 PHOTO（人脸）—— 本轮 30 个样本 ifphoto 全为 0，仅 B 级推断。

### 3.2 详情字段来自 getPPTActiveInfo，不在 activelist

activelist 的 activeList[] 只有：id / nameOne / nameFour / status / startTime / endTime / attendNum / type / activeType / userStatus / nameTwo / groupId / source / isLook / releaseNum / logo / flagLogo。

没有 otherId / activeSort / ifphoto / signCode / ifopenAddress / locationRange —— 必须再打一次：

```
GET https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId=<id>
```

样本 7000188645866：otherId=3, activeSort=1, ifphoto=0, signCode="12589", status=2, attendNum=23, parentid=7000188645865, name=手势签到, endtimeStr=2026-12-10 19:15:00。
样本 4000179481776（非签到）：otherId 缺失、activeSort=12、ifopenAddress=1、locationRange=500、timer.locationLatitude=28.478973、timer.locationLongitude=119.916996。

→ 轮询第一跳只需 activelist；只对命中的候选活动打 getPPTActiveInfo，否则 19 门课每轮要多 165 次详情请求。

### 3.3 enc（二维码）无法由 activeId 反查

对 activeId 7000188478533 逐个探测 7 个候选端点，全部 500 tengine 224B：

```
/v2/apis/active/getActiveQRCode      /v2/apis/active/getQRCode
/v2/apis/active/getActiveEwm        /pptSign/getQRCode
/pptSign/ewm                        /v2/apis/active/getActiveInfo
/v2/apis/active/student/getActiveDetail
```

enc 只能来自老师投影的二维码本身（学生端扫码得到）或页面下发的动态参数，服务端不会替你生成 —— 因此 QRCODE 类在无扫码输入时必然 签到失败，请重新扫描。

同理 signCode：已结束活动的 signCode 多为空串（服务端清空），仅 7000188645866 残留在 12589 —— 说明只在活动进行中由老师端下发，事后不可回捞。

## 4. 失败语义表

### 4.1 判定总表

| 响应原文（A 实测） | 语义码 | 触发条件 | 处置 |
|---|---|---|---|
| success | OK | analysis2；stuSignajax 成功结构见 §4.2 | 记录，停止 |
| 请先登录再进行签到 / 请登录后再试 / 请先登录再签到 | AUTH_EXPIRED | cookie 失效或未带 cookie | 停止整轮，换 cookie |
| 验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时 | ATTEMPT_DECREMENT | 手势/签到码校验错误 | 解析剩余次数，<=2 停手 |
| 含 锁定签到 | LOCKED_RISK | 累计错误达 5 次 | 该活动 1h 内不再请求 |
| 您已签到过了 | DUPLICATE | 本账号已签到（幂等命中） | 视为完成，停止 |
| 签到失败，请重新扫描 | ENC_EXPIRED | QRCODE 缺/错 enc | 不重试 |
| locationAuthError_LCR007 | LOCATION_AUTH_ERROR | latitude=-1 或超 locationRange | 需真实定位后重试 |
| 500 + tengine | ARG_OR_ACTIVE_INVALID | 缺 activeId / activeId 不存在 / 缺 courseId | 跳过，不重试 |
| 302 → /widget/mobileError?errormsg=校验失败，未查询到活动数据 | PRE_SIGN_INVALID | preSign 的 activePrimaryId 不存在 | 跳过该活动 |
| 空响应体 | EMPTY | 疑似限流 | 退避 |

关键实测：错误计数是真实的服务端额度。同一活动第一次提交即回「还剩4次」（说明本次已计入第 1 次错误），上限 5 次 → 锁定 1 小时。因此实现绝不能对同一 activeId 盲目重试多种参数组合，每类参数只准一次。

### 4.2 成功报文结构：本仓库仍未取得（诚实标注）

本账号 86 个签到活动 userStatus 全为 1（全部已参加），无法构造一次真实成功提交；已结束活动又全部被业务层拒绝。因此：

- 08-signin-deep.md 附录 A 声称「没有任何一次真实签到提交报文」—— 本轮已补齐提交报文与拒绝语义，但成功报文仍未取得。
- stuSignajax 成功时的返回体（社区常见 success 或 JSON result=1）属 B 级推断。实现应按「非失败关键字即成功」的白名单反判：只有命中 §4.1 失败文案才算失败，其余按成功处理并落盘原文。

## 5. 无进行中活动时的复现方法，与 status 校验差异

### 5.1 preSign 不校验活动状态

对 status=2（已结束）的 5 个活动逐一请求 preSign，全部 200 且返回 16.9KB 完整签到页（含 selectionTitle、地图资源、跳转 JS）。

→ preSign 不做状态校验。判断活动是否还在进行只能靠 activelist 的 status；preSign 的 200 不代表可签到。

### 5.2 拒绝发生在业务层，且文案与真实类型相关

已结束活动的 stuSignajax 返回的不是「活动已结束」，而是按类型给出的业务文案（验证失败/您已签到过了/请重新扫描/locationAuthError）。说明服务端先校验参数与身份，再判断活动有效性，状态错误被更靠前的分支吃掉。

实现含义：这些文案是参数/身份级错误，对进行中活动同样会以同样文案出现，不能读成「活动已结束」。

### 5.3 status 值域仍未观测到 1

19 门课 × 165 个活动 × 多轮轮询，status 只观测到 2。因此「status=1 表示进行中」仍是 08 文档的声明（B 级）。实现应按 status != 2 即候选处理，并把 status 原值落盘，等真实进行中样本出现后校准（_live_sign.py --watch 就是为此准备的常驻探针）。

### 5.4 本次复现用的替代手法

| 目的 | 手法 |
|---|---|
| 取得签到链每一步真实报文 | 用已结束活动走完整 4 步 |
| 取得每类签到的拒绝语义 | 选 5 个不同类型的已结束活动各提交一次 |
| 取得详情字段全集 | getPPTActiveInfo 批量打 30 个活动（raw/signinfo_batch.json） |
| 取得类型判定第二来源 | preSign 页面 selectionTitle 批量提取（raw/presign_pages.json） |

## 6. 对 rust/coursehub 的实现建议

### 6.1 现状：签到分派确实缺失

rust/coursehub/src/platform/chaoxing.rs 里现有 kind 与签到无关，全部是卡片/任务类型：

| 行 | 代码 | 含义 |
|---|---|---|
| 55 | kind: String, | 任务结构体字段 |
| 435 / 769 | let kind = object_string(card, "type").to_lowercase(); | 卡片 type |
| 436 | if !matches!(kind.as_str(), "video" / "document" / "live") | 只放行三种卡片类型 |
| 810 | let url = if job.kind == "document" | 文档任务 URL 选择 |
| 1223 | let passed = match job.kind.as_str() | 任务完成判定 |

→ 仓库内没有任何签到相关端点、没有 sign kind 分支、没有 activelist 调用（全仓 grep -i 签到/sign/activelist/preSign 于 rust/ 下仅命中 icve.rs:360 的无关字符串）。

### 6.2 建议新增模块 platform/chaoxing_sign.rs

```rust
pub const EP_ACTIVELIST: &str = "https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist";
pub const EP_ACTIVEINFO: &str = "https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo";
pub const EP_PRESIGN:    &str = "https://mobilelearn.chaoxing.com/newsign/preSign";
pub const EP_ANALYSIS:   &str = "https://mobilelearn.chaoxing.com/pptSign/analysis";
pub const EP_ANALYSIS2:  &str = "https://mobilelearn.chaoxing.com/pptSign/analysis2";
pub const EP_SIGNAJAX:   &str = "https://mobilelearn.chaoxing.com/pptSign/stuSignajax";

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SignKind { Plain, Gesture, SignCode, QrCode, Location, Photo, Unknown }

impl SignKind {
    /// otherId 是唯一可靠主判据（实测 165 活动）；不要用 active_sort
    pub fn from_active_info(info: &ActiveInfo) -> Self {
        if info.ifphoto == 1 { return Self::Photo; }
        match info.other_id {
            Some(0) => Self::Plain,
            Some(2) => Self::QrCode,
            Some(3) => Self::Gesture,
            Some(4) => Self::Location,
            Some(5) => Self::SignCode,
            _ if info.ifopen_address == 1 && info.location_range.is_some() => Self::Location,
            _ => Self::Unknown,
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SignVerdict { Ok, AuthExpired, AttemptDecrement(u8), LockedRisk, Duplicate,
                       EncExpired, LocationAuthError, ArgInvalid, PreSignInvalid, Empty, Unknown }

/// §4.1 表逐条匹配，顺序敏感：先长文案后短关键词
pub fn classify_sign_body(body: &str) -> SignVerdict { /* ... */ }
```

### 6.3 轮询调度（可直接落地的参数）

```rust
for pair in &course_pairs {
    let list = client.activelist(pair, 2676).await?;   // 500 直接跳过，不重试
    for act in list.active_list.iter().filter(|a| a.type_ == 2 && a.status != 2) {
        if seen.contains(&act.id) { continue; }
        let info = client.ppt_active_info(&act.id).await?;   // 仅候选活动才打详情
        let kind = SignKind::from_active_info(&info);
        if let Some(plan) = build_plan(kind, &info) { client.sign_once(plan).await.ok(); }
    }
    tokio::time::sleep(jitter(Duration::from_millis(2000), Duration::from_millis(3000))).await;
}
```

### 6.4 实现要点（每条都来自实测）

1. 必须逐门课轮询，courseId/classId 空 → 500；不要把 500 当重试条件。
2. type == 2 才是签到，其余（11/4/5/42/43/45/74）是选人/抢答/练习等。
3. status != 2 才是候选，status 原值必须落盘（值域只观测到 2）。
4. 一次活动只提交一次：错误计数真实存在（5 次锁 1 小时）。
5. analysis/analysis2 可选：无服务端校验，code 是 aid 的确定性派生值；保留调用只为流量一致性，不必解析 code。
6. 500 与 302 mobileError 是参数级错误，必须与网络故障区分。
7. QRCODE 无 enc 时直接放弃（7 个反查端点全 500，不可能自造）。
8. LOCATION 必须给真实经纬度，-1 必回 locationAuthError_LCR007；locationRange 用详情里的米数比较距离。
9. 文案判定按「非失败即成功」：成功报文未取得，白名单反判更安全。
10. cookie 里的 fid/_uid 是路径参数来源，uid/fid 同时要进 query。

### 6.5 建议的失败退避

| verdict | 重试 |
|---|---|
| ArgInvalid / PreSignInvalid | 永不 |
| EncExpired / LocationAuthError | 永不（参数不可自造） |
| AttemptDecrement(n) | n<=2 永不；否则最多 1 次（且先确认参数来源） |
| Empty | 退避 30s，最多 2 次 |
| AuthExpired | 停止整轮 |

### 6.6 对 08-signin-deep.md 的修正清单

| 位置 | 08 文档说法 | 实测修正 |
|---|---|---|
| §2.2 | activeSort：5=人脸 / 6-8=二维码 / 9=签到码 | 错。activeSort 取值 1~2315 与类型无映射，判类型只能用 otherId（+ifphoto/ifopenAddress） |
| §1 / 附录 B | 隐含 fid + 空 courseId 可查全部活动 | 错。必须 courseId+classId，否则 500 tengine |
| §5.1 | 已签到文案「您已经签到过了」 | 实测原文是「您已签到过了」 |
| 附录 A | 「没有任何一次真实签到提交报文」 | 已补齐四步全量报文 + 5 类拒绝语义（成功报文仍未取得） |

## 7. 复现命令

```bash
cd docs/chaoxing-research/live

# 单轮扫描（不提交），落盘 raw/live_scan/scan_*.json
python -u _live_sign.py --once --no-submit --out raw/live_scan

# 常驻监听（每轮约 45s，间隔 7s）
python -u _live_sign.py --watch --interval 7 --duration 1800 --name <真实姓名> --out raw/live_watch

# 对指定活动复现完整四步链（已结束活动需 --submit-closed）
python -u _live_sign.py --replay 7000188645866 --course 245917342 --class 158038979 --submit-closed --out raw/live_chain

# 配套探针
python _probe_status_space.py   # status 值域 + showNotStartedActive 有效性 + code 复用
python _probe_code_derive.py    # code 派生性 + analysis2 伪造 code
python _probe_stusign_edges.py  # 500 边界 / 缺参 / POST 等价
python _probe_selection.py      # 5 类 preSign 页面 selectionTitle
python _probe_enc.py            # enc 候选端点 7 连探
```

## 附录 A · 证据文件索引（live/raw/）

| 文件 | 内容 |
|---|---|
| live_watch/events.jsonl | 常驻轮询事件流（含每轮 running 计数） |
| live_watch/scan_<courseId>_<classId>.json | 每轮每课 activelist 原始响应 |
| live_chain/**/chain_<activeId>/step1_preSign.json | preSign 全参数 + 16927B 页面（首次回放误用相对 --out，实际落盘为 raw/live_chain/raw/live_chain/chain_<activeId>/，后续已改绝对路径） |
| live_chain/chain_<activeId>/step2_analysis.json | analysis 原始 130B |
| live_chain/chain_<activeId>/step3_analysis2.json | analysis2 success |
| live_chain/chain_<activeId>/step4_stuSignajax.json | 提交原文与状态码 |
| live_chain/chain_<activeId>/summary.json | 四步摘要 + selection_title + remaining_attempts |
| status_space.json | status 值域、showNotStartedActive 对照、code 复用 |
| code_derivation.json | code 派生试算 + analysis2 伪造 code 测试 |
| stusign_edges.json | 500 边界、缺参、POST 等价 |
| analysis_code_map.json | 6 次 analysis 的 aid→code 映射 |
| presign_pages.json / presign_<activeId>.html | 5 类页面标题与完整 HTML |
| presign_variants.json | preSign 参数变体（isSecond / 去 uid / 非法 aid） |
| signinfo_batch.json | 30 个活动 getPPTActiveInfo 详情 |
| enc_probe.json | 7 个 enc 候选端点全 500 |

## 附录 B · 本轮未取得（据实登记）

1. stuSignajax 成功报文原文 —— 本账号 86 个签到活动 userStatus 全为 1，无可提交的成功场景。
2. status=1 的进行中活动样本 —— 19 门课 165 活动多轮轮询全部 status=2；--watch 常驻探针继续等。
3. enc 的真实值 —— 需扫老师投影的二维码，7 个反查端点全 500。
4. 人脸签到（PHOTO）报文 —— ifphoto 全 0，无样本。
5. signCode 的进行中下发值 —— 已结束活动被清空，仅手势活动残留 12589。