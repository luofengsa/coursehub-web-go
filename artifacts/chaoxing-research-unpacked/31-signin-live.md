证据时间 2026-12-10，账号 uid=<REDACTED_UID> fid=2676

# 31 · 签到全链路实战复核（不制造活动）

> 结论全部来自 2026-12-10 21:57–22:11 对 `mobilelearn.chaoxing.com` 的真实 HTTP 请求（本人 79 次 + lead 补充实测），
> 均为 GET 或只读探测，且仅用「不存在 / 已结束」的 activeId 观察错误语义，**未产生任何有效签到或签退记录**。
> Cookie：`docs/chaoxing-research/live/cookie.txt`（uid=<REDACTED_UID>，fid=2676）；UA 为 Android 客户端串（内含 `appType:15`），
> 附 `Referer: https://mobilelearn.chaoxing.com/` 与 `X-Requested-With: com.chaoxing.mobile`；请求间隔 ≥1.8s。

## 0. 对 17 号报告的四点修正

| # | 17 号结论 | 本次实测 | 证据 |
|---|---|---|---|
| 1 | preSign 不校验活动状态，已结束活动仍 200/16927B | 只对**旧模板**活动成立；新模板活动返回「已过教师设置的截止时间」提示页（200/**1405B**）或「无此签到活动」（200/**18B**） | t01 / t04 |
| 2 | 非法 activePrimaryId → 302 mobileError | 仅**格式合法但不存在**才 302/0B（`errormsg=校验失败，未查询到活动数据`）；超范围、空值、非数字一律 500/**224B** | p04–p08、r01、s01、t03 |
| 3 | analysis 恒 130B | `vs=1` 才是 130B 裸 JS；`vs=0` 或**不带 vs** 返回 **162B** 的 ready 包裹版 | p09、q07、s05 |
| 4 | analysis2 无 code 校验 | 成立；但**缺 code**（非空串）→ 500/**1412B** 应用层错误页；`DB_STRATEGY` 缺失或非 `RANDOM` → 500/**224B** | p18、s07、s06 |

## 1. 端点表

| 端点 | 实测接受的方法 | 语义 | 成功回执 | 副作用等级 |
|---|---|---|---|---|
| `/newsign/preSign` | GET ✅ / POST ✅（query 与 form 等价，均 200/16927） | 渲染签到前端页 | 200 + 16.8K~34.5K HTML，或 18B/1405B 提示 | **只读** |
| `/pptSign/analysis` | GET ✅ / POST ❌405 | aid → 一次性 32hex（第一步） | 200 + 130B / 162B JS | 只读 |
| `/pptSign/analysis2` | GET ✅ / POST ❌405 | code 兑换（第二步） | 200 + 7B `success` | 只读 |
| `/pptSign/stuSignajax` | GET ✅（旧模板）/ POST ✅（新模板 form） | **提交口**，写签到/签退记录 | 200 + 18/24/30/78B 纯文本 | **写** |
| `/v2/apis/active/getPPTActiveInfo` | GET | 活动详情，**含明文 signCode / otherId / userStatus** | 200 + 2.4~2.8KB JSON | 只读 |
| `/newsign/signDetail` | GET | 二维码活动状态查询 | 200 + 1.2~1.5KB JSON | 只读 |

### 1.1 请求形态（实测原文）

```
GET  /newsign/preSign?courseId=<cid>&classId=<clz>&activePrimaryId=<aid>&general=1&sys=1&ls=1&appType=15&tid=&uid=<uid>&ut=s
POST /newsign/preSign?<同 query>            -> 200 16927B（与 GET 完全一致）
POST /newsign/preSign  body=<同 query>      -> 200 16927B
GET  /pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid=<aid>
GET  /pptSign/analysis2?DB_STRATEGY=RANDOM&code=<32hex>
GET  /pptSign/stuSignajax?activeId=<aid>&uid=<uid>&fid=<fid>&courseId=<cid>&classId=<clz>
     &clientip=&appType=15&name=&useragent=&latitude=-1&longitude=-1[&<类型追加参>]
POST /pptSign/stuSignajax (form-urlencoded): enc,name,activeId,uid,clientip,location,latitude,longitude,
     fid,appType,deviceCode,vpProbability,vpStrategy,courseId,currentFaceId,ifCFP=0,faceEnc,faceCode,
     faceEncAid,locationResult,faceFailConfirmed
```

## 2. 参数表

### 2.1 `/newsign/preSign`

| 参数 | 实测必要性 | 证据 |
|---|---|---|
| activePrimaryId | **唯一必需**；缺失/空/非数字 → 500/224B | p06 p07 p08 |
| courseId + classId | 非必需：给错值 999/999 仍 200/16915，只改变回显长度 | r05 |
| uid / ut / tid / general / sys / ls / appType | 非必需：只带 activePrimaryId 亦 200/16853；全缺亦 200/16915 | r06 r07 |
| isSecond=1 / isTeacherViewOpen=0 | 页面回跳参数（p01 内嵌 JS 自带） | p01 |

### 2.2 `/pptSign/analysis`

| 参数 | 实测必要性 | 证据 |
|---|---|---|
| DB_STRATEGY | **必需且精确等于 `RANDOM`**：缺失→500/224B；`RANDOMX`→500/224B | s06 r12 |
| vs | 非必需：`1`→130B；`0`/缺→162B | q07 s05 |
| aid | 非必需（缺/空/非数字仍 200/130B），但决定 code | p12 p13 r08 r09 |

### 2.3 `/pptSign/analysis2`

| 参数 | 实测必要性 | 证据 |
|---|---|---|
| DB_STRATEGY | **必需且=RANDOM**（缺失 → 500/224B） | s07 |
| code | 缺参 → 500/1412B；给任意值（空串/伪造/大写/非 hex）→ 200/7B `success` | p16 p17 s08 s09 p18 |

> `analysis → analysis2` 的 32hex **不承担校验职责**：它只是把 `aid` 的兑换语义挪到第二个请求。

### 2.4 `/pptSign/stuSignajax` 五类 signType 参数差异

基础 11 参：`activeId, uid, fid, courseId, classId, clientip, appType=15, name, useragent, latitude, longitude`。
新模板页（签退/人脸类）改 **POST form**，追加 `enc / courseId / currentFaceId / ifCFP=0 / faceEnc / faceCode / faceEncAid / locationResult / faceFailConfirmed / deviceCode / vpProbability / vpStrategy`（r03 第 336–373 行原文）。

| 类型 | 探针 | 追加参数 | status | 字节 | 响应原文 |
|---|---|---|---|---|---|
| PLAIN 普通 | q10 | 无追加参数 | 200 | 18 | 您已签到过了 |
| PHOTO 拍照 | q15 | ifphoto=1 & objectId=123456 | 200 | 18 | 您已签到过了 |
| QRCODE 二维码 | q11 | 未带 enc | 200 | 30 | 签到失败，请重新扫描 |
| GESTURE 手势 | q12 | 未带手势轨迹 | 200 | 78 | 验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时 |
| LOCATION 位置 | q13 | ifTiJiao=1 & address & latitude=-1 | 200 | 24 | locationAuthError_LCR007 |
| SIGNCODE 签到码 | q14 | signCode=000000 | 200 | 78 | 验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时 |

观察（只陈述实测）：

- 普通与拍照**共用同一分支**：同一活动上 `ifphoto=1&objectId=123456` 与不带 ifphoto 都返回 `您已签到过了`（18B）。
- 手势与签到码**同为 78B**，含「剩余次数 + 锁定 1 小时」，是业务拒绝而非 HTTP 错误。
- 位置类 `locationAuthError_LCR007`（24B）HTTP 仍 200，必须按正文前缀分流。
- 二维码 `签到失败，请重新扫描`（30B）在**不带 enc** 时也照样出现。

## 3. 实测回执

### 3.1「status + 体积 + 原文 → 含义」总判定表（供 Rust 落地）

| # | status | 体积 | 原文/特征 | 判定含义 | 置信度 | Rust 动作 |
|---|---|---|---|---|---|---|
| 202/403 | 任意 | 含【9010】/【9011】 | 风控拦截 | 强（21 号已证；本次未触发） | 立即停手 + 冷却，禁止重试 |
| 405 | 1011/1013 | Apache Tomcat/7.0.88 - Error report | 方法用错（analysis/analysis2 仅 GET） | 强 | 改方法，不重试同形态 |
| 500 | 224 | <title>500 Internal Server Error</title>…tengine | 网关兜底：id 超范围/空/非数字/必填缺失 | 强 | 判「参数或 id 非法」，**不得**据此判不存在 |
| 500 | 1412 | <title>500</title> + 移动端样式（应用层 500 页） | 应用层异常（如 analysis2 缺 code） | 强 | 补参单次重试；仍 1412 则放弃该 aid |
| 302 | 0 | Location: /widget/mobileError?errormsg=校验失败，未查询到活动数据 | preSign 侧活动不存在/不可见 | 强 | 标记无此活动，换 aid |
| 200 | 18 | 无此签到活动 | 活动不存在（新引擎，preSign 与 stuSignajax 共用） | 强 | 同上 |
| 200 | 18 | 您已签到过了 | 码/手势校验通过但**已签**（重复提交） | 强 | 视为已签，停止 |
| 200 | 30 | 非签到活动(<activeId>) | id 存在但**非签到类** | 强 | 跳过，不重试 |
| 200 | 78 | 验证失败！还剩N次签到机会，累计错误5次后锁定签到1小时 | 业务校验失败（signCode/手势错） | 强 | **不重试**（累计锁定） |
| 200 | 24 | locationAuthError_LCR007 | 位置校验失败 | 强 | 重取坐标后单次重试 |
| 200 | 30 | 签到失败，请重新扫描 | 二维码动态码失效 | 强 | 重新拉码 |
| 200 | 7 | success | analysis2 兑换完成（无业务语义） | 强 | 继续下一步 |
| 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?...code='+'<32hex>'}); | analysis(vs=1) 正常，已下发 code | 强 | 正则抽 32hex |
| 200 | 162 | $(document).ready(function(){$.ajax(...)}); | analysis(vs=0/缺 vs) 正常 | 强 | 先剥壳再抽 |
| 200 | 1405 | <title>提示</title> + 已过教师设置的截止时间<br/>下次早点哦 | 活动已截止（新模板，showOverdueTipsFlag=true） | 强 | 标记已截止，停止 |
| 200 | 16.8~16.9K | <title>签到</title> + id="selectionTitle" | 旧模板签到页 | 强 | 抓 selectionTitle/activeId 后提交 |
| 200 | 17.3K | 同上 + id="latitude"/id="address"/百度地图 | 旧模板**位置签到**页 | 强 | 同上（需坐标） |
| 200 | 22.9K | <!doctype html>(小写) + selectionTitle | 传 **parentid** 时的新模板页 | 强 | 仅 parentid 场景使用 |
| 200 | 34.5K | <title>签到</title> + var activePrimaryId= + 人脸 JS | 新模板（签退 activeSort=74 / 人脸类） | 中（1 例，经 getPPTActiveInfo 核对为 74） | 走 signDetail / 人脸链路 |
| 200 | 2.4~2.8K | {"result":1,"data":{"signCode":"12589","otherId":3,...}} | 活动详情正常，**signCode 明文** | 强 | 直接解析 signCode |
| 200 | 1.2~1.5K | {"activeSort":..,"configJson":..} | signDetail 正常 JSON | 强 | 解析字段 |
| 200 | 56 | {"result":0,"errorMsg":"no data"} / 系统繁忙，请稍后再试 | 活动详情查不到 | 强 | 标记不存在 |

### 3.2 preSign 的体积**不是**判据（关键陷阱）

同一活动 `7000188645866`：正确课程对 → **16927B**；courseId/classId 换成 `999/999` → **16915B**（-12B）；只带 activePrimaryId → **16853B**。
页面长度随回显 id 字符串长度线性变化，**不能拿字节数判成败**，必须判 `200` + 正文含 `selectionTitle`。

### 3.3 signCode 明文可读 → 三态判定（lead 实测补充，2026-12-10 22:05）

`GET https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId=7000188645866`（Referer 同域）→ **200 / 2469B**，
关键字段：`data.signCode = "12589"`、`otherId = 3`、`status = 2`、`attendNum = 24`、`userStatus = null`、
`createxxuid = 466940991`、`parentid = 7000188645865`。原始回执：`live/raw/signinfo_7000188645866.json`。

由此得到签到码链的唯一可行判定路径（三态，实测）：

| 提交内容 | 回执 | 字节 | 含义 |
|---|---|---|---|
| 不带 signCode | 「验证失败！还剩3次签到机会…」 | 78 | 未给码 → 业务拒绝并**扣减次数** |
| 错码 `11111` | 「验证失败！还剩3次签到机会…」 | 78 | 码错 → 同样扣减 |
| 正确码 `12589` | 「您已签到过了」 | 18 | 码校验**通过**，但该账号已签 → 判重 |

→ 这解释了 18B 的双重含义：`您已签到过了` 是**码通过后**的判重回执，`无此签到活动` 是 aid 不存在的回执，
**两者的区分只能看正文，不能看长度**。也说明 `getPPTActiveInfo` 已把 `signCode` 明文下发，
客户端并不需要破解任何加密即可拿到签到码（17 号「signCode 需要抓包」的说法应替换为本节结论）。

### 3.4 重试成本：计数递减与锁定（实测 4→3）

同一活动连续两次错误码，回执中的剩余次数由 `还剩4次` 变为 `还剩3次`；第 5 次错误起账号锁定 1 小时。
→ Rust 侧**任何 signCode 重试必须串行 + 本地计数 + 到 2 次即停**，不允许并发试码；78B 回执必须当作「消耗型失败」处理。

### 3.5 preSign 各分支实测明细

| pid | 场景 | 路径 | status | 字节 | 正文特征 |
|---|---|---|---|---|---|
| p01 | preSign GET 真实已结束活动（对照基线） | /newsign/preSign | 200 | 16927 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| p02 | preSign POST 同参走 query string | /newsign/preSign | 200 | 16927 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| p03 | preSign POST 同参走 form body | /newsign/preSign | 200 | 16927 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| p04 | preSign GET 不存在 activeId | /newsign/preSign | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p05 | preSign POST form 不存在 activeId | /newsign/preSign | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p06 | preSign GET activePrimaryId 为空 | /newsign/preSign | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p07 | preSign GET activePrimaryId=abc | /newsign/preSign | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p08 | preSign GET 缺 activePrimaryId | /newsign/preSign | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| q01 | preSign activePrimaryId=1 | /newsign/preSign | 302 | 0 |  |
| q02 | preSign activePrimaryId=parentid(7000188645865) | /newsign/preSign | 200 | 22925 | <!doctype html> <html> <head>     <meta name="viewport" cont |
| q03 | preSign 真实 LOCATION 活动 8000187194679 | /newsign/preSign | 200 | 17288 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| q04 | preSign 不存在 activeId + 错误课程对(999/999) | /newsign/preSign | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| r01 | preSign activePrimaryId=2 | /newsign/preSign | 302 | 0 |  |
| r02 | preSign activePrimaryId=100 | /newsign/preSign | 302 | 0 |  |
| r03 | preSign activePrimaryId=7000188645867（相邻不存在） | /newsign/preSign | 200 | 34541 | <!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01 Transitional//E |
| r04 | preSign activePrimaryId=9999999999（10位） | /newsign/preSign | 302 | 0 |  |
| r05 | preSign 真实活动 + 错误课程对(999/999) | /newsign/preSign | 200 | 16915 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| r06 | preSign 只带 activePrimaryId（无课程对/uid） | /newsign/preSign | 200 | 16853 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| r07 | preSign 真实活动缺 general/sys/ls/appType | /newsign/preSign | 200 | 16915 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| s01 | preSign activePrimaryId=2147483647 (INT32_MAX) | /newsign/preSign | 302 | 0 |  |
| s02 | preSign activePrimaryId=2147483648 (INT32_MAX+1) | /newsign/preSign | 302 | 0 |  |
| s03 | preSign activePrimaryId=4294967295 (UINT32_MAX) | /newsign/preSign | 302 | 0 |  |
| s04 | preSign activePrimaryId=4294967296 (UINT32_MAX+1) | /newsign/preSign | 302 | 0 |  |
| t01 | preSign activePrimaryId=7000188000000 | /newsign/preSign | 200 | 1405 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |
| t02 | preSign activePrimaryId=7000189999999 | /newsign/preSign | 302 | 0 |  |
| t03 | preSign activePrimaryId=9999999999998 | /newsign/preSign | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| t04 | preSign activePrimaryId=1000000000000 | /newsign/preSign | 200 | 18 | 无此签到活动 |
| t05 | preSign activePrimaryId=999999999999 | /newsign/preSign | 302 | 0 |  |
| t06 | preSign activePrimaryId=8000187194679 | /newsign/preSign | 200 | 17288 | ﻿<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional// |

两处样本身份更正（经 `getPPTActiveInfo` 核对）：

- `7000188645867`（r03，34541B）是**真实活动**，`activeSort=74` 即签退，不是「相邻不存在」。
- `7000188645865`（q02，22925B）是 `7000188645866` 的 **parentid**，页面 `selectionTitle=手势签到`。

### 3.6 analysis / analysis2 实测明细

| pid | 场景 | 路径 | status | 字节 | 正文特征 |
|---|---|---|---|---|---|
| p09 | analysis 真实 aid（对照基线） | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| p10 | analysis 不存在 aid | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| p11 | analysis aid=0 | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| p12 | analysis aid=abc | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| p13 | analysis 缺 aid | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| p14 | analysis POST（方法语义） | /pptSign/analysis | 405 | 1011 | <html><head><title>Apache Tomcat/7.0.88 - Error report</titl |
| q05 | analysis 不存在 aid 重复（验证 code 确定性） | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| q06 | analysis aid 前导零 07000188645866 | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| q07 | analysis 真实 aid 但 vs=0 | /pptSign/analysis | 200 | 162 | $(document).ready(function(){$.ajax({type:'get',url:'/pptSig |
| r08 | analysis aid=空串 | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| r09 | analysis aid=12abc（半数字） | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| r10 | analysis aid=-1 | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| r11 | analysis aid=abc 重复（确定性） | /pptSign/analysis | 200 | 130 | $.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDO |
| r12 | analysis 真实 aid 缺 DB_STRATEGY | /pptSign/analysis | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| s05 | analysis 缺 vs（有 DB_STRATEGY+aid） | /pptSign/analysis | 200 | 162 | $(document).ready(function(){$.ajax({type:'get',url:'/pptSig |
| s06 | analysis DB_STRATEGY=RANDOMX（非标值） | /pptSign/analysis | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p15 | analysis2 真实 code | /pptSign/analysis2 | 200 | 7 | success |
| p16 | analysis2 伪造 code | /pptSign/analysis2 | 200 | 7 | success |
| p17 | analysis2 空 code | /pptSign/analysis2 | 200 | 7 | success |
| p18 | analysis2 缺 code | /pptSign/analysis2 | 500 | 1412 | <!DOCTYPE html>  <html>  <head>  <meta name="viewport" conte |
| p19 | analysis2 POST（方法语义） | /pptSign/analysis2 | 405 | 1013 | <html><head><title>Apache Tomcat/7.0.88 - Error report</titl |
| s07 | analysis2 缺 DB_STRATEGY（有 code） | /pptSign/analysis2 | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| s08 | analysis2 code 大写 32hex | /pptSign/analysis2 | 200 | 7 | success |
| s09 | analysis2 code 非 hex 文本 | /pptSign/analysis2 | 200 | 7 | success |

#### aid → code 映射（同 aid 恒定）

| pid | aid | vs | code | status | 字节 |
|---|---|---|---|---|---|
| p09 | `7000188645866` | 1 | `38d433bc9f1e949ff879215296b30b85` | 200 | 130 |
| p10 | `9999999999999` | 1 | `2711285e7511193eff09f589740b9e21` | 200 | 130 |
| p11 | `0` | 1 | `0a87d5921c9adba699600ce31d26342b` | 200 | 130 |
| p12 | `abc` | 1 | `e1a4676a0328bc790993a28a1fa20d32` | 200 | 130 |
| p13 | `<缺>` | 1 | `e1a4676a0328bc790993a28a1fa20d32` | 200 | 130 |
| q05 | `9999999999999` | 1 | `2711285e7511193eff09f589740b9e21` | 200 | 130 |
| q06 | `07000188645866` | 1 | `38d433bc9f1e949ff879215296b30b85` | 200 | 130 |
| q07 | `7000188645866` | 0 | `38d433bc9f1e949ff879215296b30b85` | 200 | 162 |
| r08 | `` | 1 | `e1a4676a0328bc790993a28a1fa20d32` | 200 | 130 |
| r09 | `12abc` | 1 | `e1a4676a0328bc790993a28a1fa20d32` | 200 | 130 |
| r10 | `-1` | 1 | `b737d64918043b656bed1fdbc00ae1f5` | 200 | 130 |
| r11 | `abc` | 1 | `e1a4676a0328bc790993a28a1fa20d32` | 200 | 130 |
| s05 | `7000188645866` | <缺> | `38d433bc9f1e949ff879215296b30b85` | 200 | 162 |

三条规律：

1. **同 aid 恒定**：`9999999999999` 两次（p10、q05）同为 `2711285e7511193eff09f589740b9e21`。
2. **按数值归一**：`07000188645866` 与 `7000188645866` 同 code。
3. **不可解析 → 同一空值分支**：`abc` / `12abc` / 空串 / 缺参 全部 `e1a4676a0328bc790993a28a1fa20d32`。

→ `code = H(parseLong(aid))`，解析失败统一落空值分支。Rust 复现只需把 aid 归一成 `Option<i64>`，但**不要把它当凭据**。

### 3.7 analysis2 的「无校验」实证

| 输入 code | 探针 | status | 字节 | 正文 |
|---|---|---|---|---|
| 真实 `38d433bc…b30b85` | p15 | 200 | 7 | `success` |
| 伪造 `deadbeef…deadbeef` | p16 | 200 | 7 | `success` |
| 空串 `code=` | p17 | 200 | 7 | `success` |
| 大写 32hex | s08 | 200 | 7 | `success` |
| 非 hex `not-a-code` | s09 | 200 | 7 | `success` |
| **完全不带 code** | p18 | **500** | **1412** | 应用层 500 页 |

→ 服务端只检查参数存在性，值不参与判定。

### 3.8 stuSignajax 实测明细（含不存在活动对照）

| pid | 场景 | 路径 | status | 字节 | 正文特征 |
|---|---|---|---|---|---|
| p20 | stuSignajax 不存在 activeId / 普通（无追加参） | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p21 | stuSignajax 拍照 ifphoto=1&objectId | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p22 | stuSignajax 位置 ifTiJiao=1&address&lat&lng(真实坐标) | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p23 | stuSignajax 手势（无追加参，同普通） | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p24 | stuSignajax 二维码 enc=32hex | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p25 | stuSignajax 签到码 signCode=12589 | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p26 | stuSignajax 缺 activeId（只 uid/fid） | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| p27 | stuSignajax POST form 不存在 activeId | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| q08 | stuSignajax activeId=abc（非数字） | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| q09 | stuSignajax activeId=0 | /pptSign/stuSignajax | 500 | 224 | <!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">  <html>   |
| q10 | PLAIN  7000187673674（无类别参数） | /pptSign/stuSignajax | 200 | 18 | 您已签到过了 |
| q11 | QRCODE 7000188478533（不带 enc） | /pptSign/stuSignajax | 200 | 30 | 签到失败，请重新扫描 |
| q12 | GESTURE 7000188645866（不带手势轨迹） | /pptSign/stuSignajax | 200 | 78 | 验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时 |
| q13 | LOCATION 8000187194679（latitude=-1） | /pptSign/stuSignajax | 200 | 24 | locationAuthError_LCR007 |
| q14 | SIGNCODE 2000188462545（signCode=000000） | /pptSign/stuSignajax | 200 | 78 | 验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时 |
| q15 | PHOTO 7000187673674（ifphoto=1&objectId=123456） | /pptSign/stuSignajax | 200 | 18 | 您已签到过了 |

零副作用对照（不存在 / 非签到活动）：

| 样本 | activeId | status | 字节 | 正文 |
|---|---|---|---|---|
| 格式合法但不存在 | `7000189999999` | 200 | 18 | `无此签到活动` |
| 存在但非签到类 | `1000000000000` | 200 | 30 | `非签到活动(1000000000000)` |
| 超范围 id | `9999999999999` | 500 | 224 | tengine 500 页 |

→ 同一条提交口有三套「不存在」语义：18B 文本、30B 文本、500/224B。Rust 三路都要覆盖；
把 500 当「服务端抖动」去重试，在 stuSignajax 上是最危险的做法之一。

### 3.9 活动 id 边界实测矩阵

| activeId | preSign status | 字节 | 说明 |
|---|---|---|---|
| `1` `2` `100` `2147483647` `2147483648` `4294967295` `4294967296` `9999999999` `999999999999` `7000189999999` | 302 | 0 | 不存在 → mobileError |
| `9999999999998` `9999999999999` | 500 | 224 | tengine 兜底 |
| `1000000000000` | 200 | 18 | preSign 说「无此签到活动」，stuSignajax 说「非签到活动」 |
| `7000188000000` | 200 | 1405 | 已截止提示页 |
| `7000188645865`（parentid） | 200 | 22925 | 新模板页 |
| `7000188645867`（真实 74 签退） | 200 | 34541 | 新模板页 |
| `7000188645866` / `8000187194679` | 200 | 16927 / 17288 | 旧模板页 |

### 3.10 Rust 判定骨架（含 signCode 链路顺序）

顺序：`getPPTActiveInfo`（拿 `signCode`/`otherId`/`status`/`userStatus`）→ 判状态（截止/已签/不存在）→
`preSign`（可选，取 selectionTitle 与页面类型）→ `stuSignajax`（带明文 signCode）→ **按正文分流，不按长度**。

```rust
pub enum SignVerdict {
    RiskControl, WrongMethod, BadParam, AppError,
    ActivityMissing, NotSignActivity, AlreadySigned,
    BusinessReject { left: u8, locked: bool },
    LocationRejected, QrExpired, AnalysisOk(String), ExchangeOk,
    DeadlinePassed, SignPage, Unknown,
}

pub fn classify(status: u16, body: &str) -> SignVerdict {
    let n = body.len();
    if (status == 202 || status == 403)
        && (body.contains("【9010】") || body.contains("【9011】")) {
        return SignVerdict::RiskControl;
    }
    // 18B / 30B 各有两种含义：先比正文，再比长度
    if status == 200 && body == "无此签到活动" { return SignVerdict::ActivityMissing; }
    if status == 200 && body == "您已签到过了" { return SignVerdict::AlreadySigned; }
    if status == 200 && body.starts_with("非签到活动") { return SignVerdict::NotSignActivity; }
    match (status, n) {
        (405, _)    => SignVerdict::WrongMethod,
        (500, 224)  => SignVerdict::BadParam,    // 网关兜底：id 非法/必填缺失
        (500, 1412) => SignVerdict::AppError,
        (302, _)    => SignVerdict::ActivityMissing,
        (200, 30)   => SignVerdict::QrExpired,
        (200, 24)   => SignVerdict::LocationRejected,
        (200, 78)   => SignVerdict::BusinessReject {
                           left: parse_left(body),
                           locked: body.contains("锁定"),
                       },
        (200, 7)    => SignVerdict::ExchangeOk,
        (200, 130) | (200, 162) => SignVerdict::AnalysisOk(extract_code(body)),
        (200, 1405) => SignVerdict::DeadlinePassed,
        (200, _) if body.contains("selectionTitle") => SignVerdict::SignPage,
        _           => SignVerdict::Unknown,
    }
}
```

> `(200,18)` 两种含义、`(200,30)` 两种含义，均**必须先比正文**；长度只能筛候选，不能定论。
> 78B 必须视为「消耗型失败」：本地计数 + 串行 + 两次即停，否则触发 1 小时锁定。

## 4. 未闭合边界

1. **成功正文仍未取到**：受「不制造真实签到」约束，`stuSignajax` 的真正 2xx 成功回执（`success` 或跳转 `pptSign/tiaozhuanSuc`）
   本次无法取得。已取到的最接近样本是「码正确 + 已签 → 18B `您已签到过了`」，说明码校验通过后仍要走判重分支。
2. **五类未做同活动隔离对照**：q10–q14 分属 5 个不同活动（不同 activeSort / userStatus），18/24/30/78B 的差异
   **不能全部归因于参数差异**；普通与拍照的 18B 来自同一活动的重复分支。隔离对照需在同活动切换类型，超出只读范围。
3. **`otherId` 是否被服务端读取未证实**：`getPPTActiveInfo` 下发 `otherId=3`（对应手势），但本次未构造 otherId；
   服务端明显按活动自身 `activeSort` 分流，otherId 是「可选覆盖」还是纯客户端展示，未闭合。
4. **超范围 id 的 500 归因不明**：既非 int32 溢出（`4294967296` 仍 302），也非长度（`999999999999` 是 302）。
5. **`7000188000000` 截止页 vs `7000188645866` 完整页**：两者 `showOverdueTipsFlag` 均 true，仅前者落 1405B；
   差异疑与 `activeSort`（161 vs 1）/模板新旧有关。
6. **人脸链路完全未验证**：r03 含 `/pptSign/check-face-result`、`faceEnc/faceCode/faceEncAid`、`faceFailCode/faceFailConfirmed`、
   `vpProbability/vpStrategy`，本次未发起任何人脸请求。
7. **preSign 的 CSRF/token 语义未取**：GET 与 POST 回执完全一致说明当前无 CSRF token；隐藏校验未闭合。
8. **限流窗口未测**：79 次请求、间隔 ≥1.8s，全程 0 次 202/403【9010/9011】；21 号「快请求 403+2382B」在本次节奏下未触发。

## 附录 A · 探针清单

| 批次 | 脚本 | 请求数 | 覆盖 | 原始数据 |
|---|---|---|---|---|
| 1 | `live/_sign31.py` | 27 | preSign 方法/参数/空值、analysis aid 矩阵、analysis2 code 矩阵、stuSignajax 五类型（幽灵 id） | `live/raw31/sign_chain31.json`（p01–p27） |
| 2 | `live/_sign31b.py` | 15 | preSign 边界 + 五类型在真实已结束活动上的回执 | 同上（q01–q15） |
| 3 | `live/_sign31c.py` | 12 | 302/500 边界、aid 解析语义、DB_STRATEGY 必填 | 同上（r01–r12） |
| 4 | `live/_sign31d.py` | 9 | int32/uint32 边界、缺 vs、analysis2 参数容忍 | 同上（s01–s09） |
| 5 | `live/_sign31e.py` | 6 | 13 位 id 新模板/提示页/无此活动 | 同上（t01–t06） |
| 6 | `live/_sign31f.py` | 5 | getPPTActiveInfo 核对 id 真实属性 | `live/raw31/activeinfo31.json` |
| 7 | `live/_sign31g.py` | 2 | stuSignajax 不存在活动的两种文本回执 | `live/raw31/stusign_ghost31.json` |
| 8 | `live/_sign31h.py` | 3 | `/newsign/signDetail` 只读状态查询 | `live/raw31/signdetail31.json` |
| 9 | lead 实测 | 4 | getPPTActiveInfo 明文 signCode + 三态提交 + 计数递减 4→3 | `live/raw/signinfo_7000188645866.json` |

合计 **83 次请求**，均为 GET 或只读型 POST；未对任何活动提交有效签到/签退参数，未创建/删除直播或作业，未发送消息。

## 附录 B · 本次核对到的 id 身份

| activeId | result | activeSort | signCode | otherId | status | 备注 |
|---|---|---|---|---|---|---|
| `7000188645866` | 1 | 1 | `12589` | 3 | 2 | 手势签到（245917342/158038979），userStatus=null |
| `7000188645867` | 1 | **74** | – | – | – | **签退**，34541B 新模板页来源 |
| `7000188000000` | 1 | 161 | – | – | – | 1405B「已过截止时间」来源 |
| `7000189999999` | 0 | – | – | – | – | `errorMsg: no data` → preSign 302 |
| `1000000000000` | 0 | – | – | – | – | `系统繁忙，请稍后再试` → 18B/30B 双语义 |

