# 37 · 刷课 / 考试 / 做题 / 签到 四件事的可落地协议总纲

> 证据时间 2026-12-10，账号 uid=<REDACTED_UID> fid=2676，Cookie 见 `live/cookie.txt`。
> 本文是把 25 / 30 / 31 / 33 / 34 / 35 / 36 七份报告的结论压成"能直接写进 Rust"的一张执行表；
> 所有数字与回执均来自本轮真实 HTTP 请求，未伪造任何进度、未提交任何答案、未产生有效签到。

## 0. 一句话结论

| 能力 | 可自动化度 | 卡点 | 判据（唯一可信） |
|---|---|---|---|
| 视频任务点 | **端点级被封**（本账号 403 9011，伪造参数同样 403） | `/mooc-ans/multimedia/log/a/<seg>/<tok>` 整端点拒绝 | 空路径 404 / 非空一律 403 `code=2` |
| 文档任务点 | **可**（顶层 jobid 存在时一次 GET 完成） | 顶层 `jobid` 为空则前端本就不上报 | 200/**45B** `{"msg":"考核点已经完成","status":true}` |
| 阅读任务点 | 链路存在但本账号 0 样本 | `/mooc-ans/job/readv2` 只吃 read 类型 jobid | 39B `illegal params` = 类型层拒绝 |
| 微课任务点 | 仅前端约定，服务端不校验 | `microTopicId` 无服务端校验 | 参数位缺失 → 202/4599B 提示页 |
| 考试 | **可只读**（拿卷、看题、看剩余时间） | 交卷需 `saveUrl` 隐藏域（未取到） | 缺 `openc` → 200/869B「[3004]」 |
| 做题（作业） | **可**（拉题→作答→提交→查分） | 提交需 `#enc_work` token + `workAnswerId` | `/work/validate` 回 `{"status":3}` |
| 签到 | **可**（signCode 明文可得） | 5 次错码 → 账号锁 1 小时 | 78B=失败计数 / 18B=已签 / 30B=二维码失效 / 24B=定位失败 |

---

## 1. 刷课 · 视频（详证见 33 号）

**链路五步**（缺一步都不成立）

1. `mycourse/stu` 拿 enc A → `mycourse/studentcourse` 拿 enc B（A≠B，A 只能进课程页）
2. `studentstudy?chapterId&...&enc=B` → 200/136~152KB 真实章节页（iframe 占位，不含附件）
3. `mooc-ans/knowledge/cards?...&knowledgeid=<kid>`（Referer 必须是对应 studentstudy 页）→ 从内联 `mArg` 取 `attachments`
4. `ananas/status/{objectId}?k=&flag=normal`（Referer 必须是视频模块页）→ `dtoken` + `duration`（200/978B；假 objectId → 404/776B）
5. `GET {reportUrl}/{dtoken}?clazzId&courseId&jobid&objectId&playingTime&duration&clipTime&enc&rt&dtype=Video&otherInfo&_t`
   - `enc = md5(clz + uid + jobid + objectid + pt*1000 + "d_yHJ!$pdA~5" + dur*1000 + clipTime)`
   - `clipTime = begins_ends`（ends=0 回退 duration）；`rt` 取 `otherInfo` 里的 `-rt_d`→0.9

**本轮定论（A 级，四种组合只差 3 字节）**

| seg | tok | 结果 |
|---|---|---|
| 真 cpi `567514089` | 真 dtoken | 403 / 2398B / `code=2` |
| 真 cpi | `deadbeef` | 403 / 2395B / `code=2` |
| `0` | `deadbeef` | 403 / 2398B / `code=2` |
| courseId 当 seg | `deadbeef` | 403 / 2395B / `code=2` |
| 空 seg 或空 tok | — | 404 / 767~770B |

→ 9011 **不是** enc 错、**不是** dtoken 错、**不是** 进度错、**不是** cpi 写错；是端点对该身份的授权拒绝。
→ 22:11 起该端点对本出口出现 `RemoteDisconnected`（无 HTTP 响应直接断连），同刻 `cards` 仍 200 → 封禁形态升级为 RST。
→ **禁止在 9011 上继续换参数**；要验证只能换账号或走学习通客户端上报口。

**Rust 现状**：`chaoxing.rs:958-980` 已按 dtoken 拼 URL（P0-1/P1-4 已生效）；`chaoxing.rs:1052/1106` 取 status；`chaoxing.rs:244` 的 enc 公式正确。缺的是"9011 直接判定为不可用并停止重试"，以及 202/403 的停手分支。

---

## 2. 刷课 · 文档 / 阅读 / 微课（详证见 34 号）

**文档打卡三门槛**：`attachments[i].jobid`（顶层）非空、`jtoken` 32hex 与 jobid 配对、`knowledgeid` 与 jobid 归属一致。
`checkMicroTopic` **服务端不校验值**（false 仍 200/45B），但**参数位必须存在**——缺位返回 202/4599B 提示页（疑似风控前兆）。

```
GET https://mooc1.chaoxing.com/mooc-ans/job/document?jobid=&knowledgeid=&courseid=&clazzid=&jtoken=&checkMicroTopic=true
```

| 回执 | 含义 |
|---|---|
| 200 / **45B** `{"msg":"考核点已经完成","status":true}` | 成功（重复请求也回这个，幂等） |
| 200 / **39B** `{"msg":"illegal params","status":false}` | 参数非法（**优先于状态判断**：已完成点上发错 jtoken 仍回 39B） |
| 202 / 4599B | 提示页 = 疑似风控，立即停 |
| POST 同路径 | 405 / 779B（只 GET） |

**jobid 为空的文档不可打卡**：`tp_documentJob.js` 的 `isJob()` 只认顶层 `attachment.jobid`；document 附件只有 9 个键（`aid/begins/enc/ends/jtoken/mid/otherInfo/property/type`），无 jobid → 前端 `window.open` 完事，压根不发请求。`property._jobid` 顶替必得 39B。

**阅读（readv2）**：只吃 read 类型 jobid，拿文档任务点去打 4 种组合全 39B——拒绝发生在"任务点类型"层。本账号 167 章 + 42 个历史 cards 页 **0 例 read 类型**，链路只能按前端契约给：`microTopicId` 按 `_mid == m.property.mid` 匹配。

**Rust 现状（已复核，比预期好）**：`chaoxing.rs:882` 文档打卡 / `:889` readv2，成败由 `job_receipt_ok`（`:500`）判定——它要求 `status==200` **且** JSON 字段 `status==true`，所以 39B `{"status":false}` 会正确判失败，不会误当成功。**缺口只有两点**：① 202/4599B 风控提示页没有单独归类（现在只当普通失败继续跑）；② readv2 未限定 `kind=="read"`，文档任务点误走会拿到 39B 却仍计入重试。

---

## 3. 考试（详证见 30 号）

**`openc` 就是网关凭证**，等于跳过 `mycourse/transfer`：

```
GET /mooc-ans/exam/test/reVersionPaperMarkContentNew?courseId=&classId=&examId=&openc=<32hex>
```

- 带 openc → 200 / **127842B** 完整试卷（实测 23 题 / 54.0 分）
- 裸拼（无 openc）→ 200 / **869B**「温馨提示…[3004]」
- `answerlist` 同构：带 openc 200/2675B，裸 200/869B

**没有心跳、没有题目 JSON、没有 saveOrUpdate 系列**：`heartbeat`/`remainTime`/`getQuestionList`/`saveOrUpdate*` 用「GET 打仅 POST 路由→405/781B、打不存在路由→404/772B」的方法学对照，全部 404。剩余时间靠 `remainTimeParam + relationAnswerLastUpdateTime + enc` 三值 URL 传递 + 前端 `setInterval` 递减；题面是服务端渲染 HTML（`#question<qid>` / `#answerSheet<qid>` 契约）。

**保存草稿与交卷共用一个端点，只靠 `tempSave` 区分**：`reVersionSubmitTestNew` 仅 POST（GET→405/781B）。全 0 参数 → `{"msg":"提交失败：课程不存在"}`（57B，证明先校验 courseId）；courseId 合法 → `{"msg":"提交失败：无权限访问！"}`（60B）。`saveUrl` 隐藏域原值仍未取到（作答页不可达，见 30 号 U1）。

---

## 4. 做题（作业，详证见 35 号）

**票是三级链，串层立刻 200/1167B「无权限的操作！」**

1. 课程页隐藏域 `#workEnc` → 只够 `work/list`
2. `work/list` 每条 `data` 自带 per-work `enc` → 够 `task / dowork / answer-list / view`
3. 页内 `#enc_work`（=form action 的 token）→ 才是**提交 token**

**题目不在任何 JSON 里**：`doHomeWorkNew` 被 [3004] 门禁挡死（4 组变体全 200/886B，POST 405/779B）。实际拉题走 `/mooc-ans/mooc2/work/task`，题目全在 DOM：`div.questionLi[typeName][data=qid]` + `input#answertype<qid>` + `#answer<qid>`。16 个隐藏域里 `totalQuestionNum` 是 32 位十六进制校验串（不是题量），`pyFlag` 空=提交 / 1=暂存。

**提交前置**：`GET /work/validate` 必须回 `{"status":3}`；`workAnswerId` 必须是 task 页回填的真实 id（列表里的未交作业给 0 → 失败）。非法参数只回 200/52B `{"msg":"无效的参数：code-2！"}`。

**查分两条等价路径**：`/mooc-ans/mooc2/work/answer-list`（200/981B，已完成 100.0）与 `/mooc2/work/view?...&selectTimes=N`（200/46364B，`div.mark_score`）。

---

## 5. 签到（详证见 31 / 36 号）

**码签到可自动完成**——signCode 明文就在活动详情里：

```
GET /v2/apis/active/getPPTActiveInfo?activeId=<aid>      # 200/2469B
  → data.signCode="12589"、otherId=3、status=2、attendNum=24、userStatus=null
```

| 提交变体 | 回执 | 含义 |
|---|---|---|
| 不带 signCode | 200 / 78B `验证失败！还剩3次签到机会，累计错误5次后锁定签到1小时` | 计错（4→3 递减实测） |
| 错码 `11111` | 同上 78B | 计错 |
| 正确码 `12589` | 200 / **18B** `您已签到过了` | 码通过，进入重复判定 |

- **18B 有两种文案**：`无此签到活动`（aid 不存在）与 `您已签到过了`（码对但已签）。禁止按长度判，必须比正文。
- **`userStatus=null` 也会判"已签到"** → 已签记录独立于活动详情，轮询不能只看 userStatus。
- 其它三类的固定失败串：定位 `24B locationAuthError_LCR007`（根因是 `latitude=-1&longitude=-1`，不是地址）、二维码 `30B 签到失败，请重新扫描`（enc 只能来自投影）、拍照 18B。
- `uid` 不参与鉴权（伪造 / 缺失都同样结果）；`signType` 不被采信，类型权威在服务端活动记录（preSign 注入 JS 字面量）。

**节流红线**：5 次错码锁 1 小时（账号级）；`analysis` 的 32hex 完全不校验，但 `DB_STRATEGY` 必须精确为 `RANDOM`。

---

## 6. 统一错误分流表（照这个写 classify）

| 触发 | 状态/体积 | 处置 |
|---|---|---|
| 301/302 → passport2 | 任意 | 登录失效，重扫 |
| 200 / 791B「无效的参数」 | enc 串层 | 重取 enc（A→B） |
| 200 / 869B「[3004]」 | 缺 openc | 走 transfer 换 openc |
| 200 / 1167B「无权限的操作！」 | 票串层 / workEnc 用错 | 回到该层重取 |
| 200 / 39B `illegal params` | 参数非法 | 不重试，修参数 |
| 200 / 45B `考核点已经完成` | 成功 | 幂等，跳过 |
| 200 / 52B `无效的参数：code-2！` | 作业参数非法 | 不重试 |
| 200 / 57B / 60B `提交失败：…` | 交卷前置缺失 | 补 courseId / 权限 |
| 200 / 78B `验证失败！还剩N次` | 签到码错 | 计数型，两次即停 |
| 200 / 18B | 二义 | 比正文 |
| 200 / 24B / 30B | 定位 / 二维码失败 | 换姿态参数 |
| 202 / 4599B | 提示页 = 疑似风控 | 立即停 |
| 403 2395~2398B `【9011】code=2` | 端点级拒绝 | 立即停，换入口 |
| TCP RST（无响应） | 封禁升级 | 停整轮 |
| 500 / 224B tengine | 路由不存在**或**参数崩溃 | 不可作为存在性判据 |
| 405 / 779~1013B Spring | 路由存在且方法不对 | **唯一可靠的存在性证据** |
| 404 / 767~776B | 路由未注册 | — |

---

## 7. Rust 落地清单（对照 `rust/coursehub/src/platform/chaoxing.rs`）

| 优先级 | 位置 | 要做的事 |
|---|---|---|
| P0 | `:882` 文档打卡 / `:500` `job_receipt_ok` | 判定已正确（`status==200 && json.status==true`）；补：202/4599B 视为风控并**立即停**，39B `illegal params` 记「参数不可修」不重试 |
| P0 | `:978-980` 视频上报 | 403 正文含 `9011` → 标记该课程视频不可用并停止重试；202 同样停 |
| P0 | `:889` readv2 | 只在 `type==read` 时调用；39B 不再重试 |
| P1 | `:251` `is_login_page` | 现在只要 body 含小写 `login` 就判过期（误伤），改判 30x→passport2 或 200/791B |
| P1 | `:244` enc | 已正确（pt/dur 毫秒、clipTime 秒），补 `dtype=Video` 大写与 `_t` |
| P1 | 新增 | `getPPTActiveInfo` 作为签到前置，取 signCode/otherId/openCheckFaceFlag；按正文分流 |
| P2 | 新增 | 作业三级票 + `/work/validate` status=3 + `#enc_work` token |
| P2 | 新增 | 考试 openc 只读拉卷（127KB 试卷），交卷待 `saveUrl` 补齐 |

---

## 8. 风控红线（本轮实测）

1. **202 与 403 都不是抖动**：202 是提示页前置风控，403 9011 是端点级拒绝，RST 是升级形态。三者都立即停。
2. **签到错码是计数型**：4→3 递减，第 5 次锁 1 小时；两次失败即停。
3. **课程间轮转 ≥2s**，同端点 ≥1.5s；本轮约 700 次请求未触发账号级封禁，但视频端点已被 RST。
4. **`mobilelearn` 曾出现 403/251B 瞬时拒绝**，重试即恢复 → 判定为瞬时，不要当成永久封禁。

---

## 9. 仍未闭合（据实登记）

1. 视频上报 **200 回执**：本账号该端点恒 403/9011，除非换账号或在客户端内触发，否则拿不到正样本。
2. 考试 **`saveUrl` 隐藏域**：作答页不可达（preview / reVersionTestStartNew 均 200/1164B「无权限访问！」）。
3. 签到 **进行中（status=1）活动**：4 轮 × 76 次课程查询，165 条活动全 `status=2`，构造不出成功场景。
4. 阅读/微课任务点：本账号 0 样本，只能给前端契约。
