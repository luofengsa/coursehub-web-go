# 13 字段字典与数据模型（165 条真实活动样本）

> 统计来源：`docs/chaoxing-research/live/raw/a2_activelist_*.json`（19 门课逐一调用 activelist 得到的回包），共 **165** 条活动记录、**18** 个字段。

## 1. activelist 回包外壳

```json
{
  "result": 1,                 // 1 成功；0 失败（见 errorMsg）
  "msg": null,
  "data": {
    "ext": { "_from_": "245917342_159524703_466941384_8f4877e7f0a5ac54af0a33cd5875258b" },
    "readingDuration": 1,
    "activeList": [ /* 活动数组 */ ]
  },
  "errorMsg": null
}
```

- `data.ext._from_` = `{courseid}_{classid}_{uid}_{oldenc}`：**可用于把一个活动反查到所属课程**，并顺带拿到该课的 `oldenc`。
- `data.readingDuration`：本次请求的服务端耗时（秒），可作限流观测指标。

## 2. 活动对象字段（按出现频次）

| 字段 | 类型 | 出现次数 | 样例 | 语义与用法 |
|---|---|---|---|---|
| `id` | int | 165 | `7000188645866` | **activeId / activePrimaryId**，签到等后续接口的主键 |
| `nameOne` | str | 165 | `手势签到` | 活动类型短名，UI 主标签 |
| `nameTwo` | str | 162 | (空) | 副标题，多数为空 |
| `nameFour` | str | 165 | `12-10 19:15` | 时间展示串（`MM-DD HH:mm`），**不是**可解析时间，真值看 `startTime` |
| `type` | int | 165 | `2` | 活动类型码（见 §3） |
| `activeType` | int | 165 | `2` | 与 `type` 在全部 165 条中**完全一致**，可视为冗余 |
| `status` | int | 165 | `2` | `2`=已结束；进行中为非 2（本次样本全为 2，因抓取在课后） |
| `startTime` | int | 165 | `1796898913000` | 13 位毫秒时间戳 |
| `endTime` | int | 165 | `1796901300000` | 13 位毫秒；`endTime-startTime` 多为 1200s~3600s |
| `attendNum` | int | 165 | `23` | **已参与人数**（签到类即已签人数），抢答/选人类恒为 0 |
| `userStatus` | int | 165 | `1` | 当前用户对该活动的状态；`1`=未参与/正常 |
| `isLook` | int | 165 | `1` | 是否已查看 |
| `releaseNum` | int | 165 | `0` | 发布序号 |
| `groupId` | int | 165 | `2` | 分组 id |
| `source` | int | 120 | `15` | 来源渠道码（15 出现最多，疑似「教师端发起」） |
| `otherId` | str | 87 | `3` | **签到类专属**：签到方式码（手势/二维码/位置/拍照等），签到链必带 |
| `logo` | str | 165 | `https://mobilelearn.chaoxing.com/front/mobile/co…` | 类型图标 |
| `flagLogo` | bool | 165 | `false` | 角标开关 |
| `extraInfo` | dict | 8 | `{"topicId":"728192015","groupId":"85339474"}` | 讨论类专属，带 `topicId` 可直接进话题页 |
| `content` | str | 3 | `{"creatorRealName":"王慧霞","idCode":"E6432AC271818…"}` | **JSON 字符串**（需二次 parse），含发布者实名与 idCode |

### 2.1 观测到的活动类型分布（165 条）

| `type` | 条数 | 实测含义 | 备注 |
|---|---|---|---|
| `2` | 86 | 签到 | `otherId` 必出现，`attendNum` 有意义 |
| `42` | 33 | 随堂练习 / 测验 | 有 `attendNum`（提交人数） |
| `11` | 32 | 选人（随机点名） | `attendNum` 恒 0 |
| `5` | 5 | 主题讨论 | 带 `extraInfo.topicId` |
| `4` | 4 | 抢答 | `attendNum` 恒 0 |
| `45` / `43` / `74` | 各 1~3 | 非标准类型，`nameOne` 直接显示教师自定义标题 | 说明 `type` 存在未文档化取值，判定逻辑不能穷举白名单 |

> 结论：**签到判定应同时看 `type==2` 与 `otherId` 是否存在**，不能只看 `nameOne` 文案（`nameOne` 会被教师自定义标题覆盖，例如 `签到第五次，11.25……`）。

## 3. 建议的数据模型（Rust 侧）

```rust
pub struct ActiveItem {
    pub id: i64,            // activeId / activePrimaryId
    pub ty: i32,            // type
    pub status: i32,        // 2 = 已结束
    pub start_ms: i64,
    pub end_ms: i64,
    pub attend_num: i32,
    pub other_id: Option<String>, // 签到方式
    pub name: String,       // nameOne
    pub group_id: i64,
    pub course_id: i64,     // 由 ext._from_ 拆出
    pub class_id: i64,
    pub oldenc: String,     // 由 ext._from_ 拆出，可直接用于章节页
}

pub struct ActiveListResp {
    pub result: i32,
    pub reading_duration: i64,
    pub items: Vec<ActiveItem>,
}
```

解析要点：

1. `ext._from_` 用 `_` 分割，**必须按 4 段解析且第 4 段含 `_` 的情况要拼回**（`oldenc` 为 32 位 hex，实测无下划线，可直接 4 段）。
2. `id` 是 13~14 位整数，**超过 i32**，必须 i64 / u64。
3. `content` 是字符串包 JSON，按需惰性解析，不要在主流程解析（有 3/165 出现，且内含实名信息）。
4. `status != 2` 才可能是进行中，但**仍需用 `startTime/endTime` 与当前时间二次校验**（存在教师提前结束但 status 未刷新的情况）。

## 4. 章节与任务点侧的数据结构（已取证部分）

| 结构 | 来源 | 字段 |
|---|---|---|
| 课程三元组 | `stucoursemiddle?courseid=&clazzid=&cpi=` | courseid / clazzid / cpi |
| 课程票据 | 课程页隐藏 input | enc / oldenc / enc2 / workEnc / examEnc / openc / bbsid |
| 章节节点 | `studentcourse` HTML 的 `toOld(a,b,c,d)` | courseid / knowledgeId / clazzid / hidetype |
| 任务点 | 章节页 `ans-job-icon` 元素与 iframe `jobid`/`objectid` 属性 | jobid / objectid / finished 状态 |

章节页可用正则直接统计任务点：

```python
ans_total    = html.count('ans-job-icon')      # 任务点总数
ans_finished = html.count('ans-job-finished')  # 已完成数
```

## 5. 未取得 / 待补字段

| 目标 | 阻塞点 | 负责 Agent |
|---|---|---|
| `jobid`/`objectid` 来源接口 | 直连 `/mooc-ans/knowledge/cards` 返回 24118B 且无这两个字段，需 iframe 内二次请求 | taskpoint-agent（14 号报告） |
| 视频 `pt`/`dur` | 视频元数据接口未取到 | live-video-agent（20 号报告） |
| 作业/考试字段 | work/list 已通（9035B），字段未逐条提取 | exam-work-agent（15 号报告） |
| 通知/讨论字段 | 域与路径未定 | im-qa-agent（16 号报告） |