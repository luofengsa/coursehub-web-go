# 21 · 实测回执与错误码字典（认证态）

> 本文件只记「我发了什么 → 服务端回了什么」的**逐字回执**。凡是猜测都标 ⚠。
> 抓取环境：2026-12-10，账号 uid=<REDACTED_UID> / fid=2676，出口 <REDACTED_IP>（服务端 403 页脚自己回显的）。

## 1. 错误码 / 提示语总表

| 回执（逐字） | HTTP | 体积 | 触发条件 | 结论 |
|---|---|---|---|---|
| `【9011】很抱歉，您没有权限访问这个页面！code=2` | 403 | 2343~2346B | 直连 `/mooc-ans/multimedia/log/a/<cpi>/<jobid>`，无播放会话 | **不是 enc 错**（6 种 enc 变体全 403）；缺 initdata 会话 |
| `405 Method Not Allowed` | 405 | 740B | 对 video log 端点发 POST | 该端点**只接受 GET** |
| `{"msg":"illegal params","status":false}` | 200 | 39B | `/mooc-ans/job/document` 缺 `jtoken` 或 `checkMicroTopic=false` | 参数契约硬校验 |
| `{"msg":"考核点已经完成","status":true}` | 200 | 38B | 文档任务点参数正确（幂等） | **文档任务点完成无需 enc 签名** |
| `无效的参数` | 200 | 791B | 章节页用 A 版 enc（应用 B 版） | enc 三级传递的第 3 跳 |
| `无权限的操作！` | 200 | ~1.1KB | `work/list` 缺 enc | 作业列表强校验 |
| `参数传递不正确！` | 200 | ~1.2KB | `exam-list` 参数不全 | 考试列表强校验 |
| `{"result":0,"errorMsg":"param is null"}` | 200 | 62B | `activelist` 缺 `fid` | fid 必须出现 |
| `500 Internal Server Error`（tengine） | 500 | 224B | `activelist` 的 `courseId`/`classId` 为空串，或 POST 同参 | 必须逐课 GET |
| `您已签到过了` | 200 | ~ | `stuSignajax` 重复提交（QUOTE 类） | 注意不是「您**已经**签到过了」 |
| `验证失败！还剩4次签到机会，累计错误5次后锁定签到1小时` | 200 | 78B | 签到码/手势活动未带正确 signCode | **每错一次真扣服务端额度** |
| `签到失败，请重新扫描` | 200 | ~ | 二维码活动未带 enc | enc 不可反查 |
| `locationAuthError_LCR007` | 200 | ~ | 位置签到且 `latitude=-1` | 必现，需真实坐标 |
| `请先登录再进行签到` | 200 | 文本 | `getPPTActiveInfo` 未登录 | 未登录探测点 |
| `{"result":0,"msg":null,"data":null,"errorMsg":"请登录后再试"}` | 200 | 78B | `pptSign/stuSignajax` 未登录 | 未登录探测点 |
| 302 → `/widget/mobileError?errormsg=校验失败，未查询到活动数据` | 302 | — | `preSign` 传非法 `activePrimaryId` | 活动不存在 |
| 302 → `passport2` | 302 | — | 未登录访问 i.chaoxing.com | 登录态失效 |

## 2. 登录态判定（最可靠的三个探针）

| 探针 | 已登录 | 未登录 |
|---|---|---|
| `GET https://i.chaoxing.com/base` | 200 / 92199B，final_url 不含 passport2 | 302 passport2 |
| `GET /v2/apis/active/getPPTActiveInfo?activeId=1` | `result=0,data=null,errorMsg="no data"` | 200 文本『请先登录再进行签到』 |
| `GET /pan-yz.chaoxing.com/api/token/uservalid` | `{"result":true,"_token":"<32hex>"}` | 拒绝 |

## 3. 已实测 200 的关键端点（可直接抄）

```
# 课程列表
POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata
     courseType=1&courseFolderId=0&query=&superstarClass=0              → 200 51242B

# 活动列表（必须逐课）
GET  https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist
     ?fid=<任意非空>&courseId=<cid>&classId=<clz>&showNotStartedActive=0&_=<ms>
     → 200 548~556B, result=1, data.ext._from_="<cid>_<clz>_<uid>_<oldenc>"

# 文档任务点完成（无签名）
GET  https://mooc1.chaoxing.com/mooc-ans/job/document
     ?jobid=&knowledgeid=&courseid=&clazzid=&jtoken=<attachment.jtoken>
     &checkMicroTopic=true&microTopicId=&courseEngineInfo=false
     (Referer=章节页) → 200 {"msg":"考核点已经完成","status":true}

# 阅读任务点（与 document 同构，本账号无此类型，契约来自 read/indexV2.html）
GET  /mooc-ans/job/readv2?jobid={0}&knowledgeid={1}&courseid={2}&clazzid={3}
     &jtoken={4}&checkMicroTopic={5}&microTopicId={6}&courseEngineInfo=

# 视频播放体（上报授权的前置）
GET  https://mooc1.chaoxing.com/mooc-ans/richvideo/initdatawithviewer
GET  https://mooc1.chaoxing.com/ananas/status/{objectid}?k=&flag=normal   → duration/mp4/httphost

# 视频上报（必须先有播放会话，否则 403 9011）
GET  {defaults.reportUrl}/{jobid}?objectId=&ut=s&dtype=Video&playTime=&duration=
     &clazzId=&userid=&isdrag=&view=&enc=<md5>
     其中 reportUrl = https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/<cpi>

# 任务点卡片（mArg 来源）
GET  https://mooc1.chaoxing.com/mooc-ans/knowledge/cards
     ?clazzid=&courseid=&knowledgeid=<kid>&num=<0基>&ut=s&cpi=&v=2025-0424-1038-4
     &mooc2=1&isMicroCourse=false&editorPreview=0&crossId=   (Referer=章节页)
```

## 4. 响应体积指纹（判别页面类型的快捷键）

| 体积 | 归属 |
|---|---|
| 38B | `{"msg":"考核点已经完成","status":true}` |
| 39B | `{"msg":"illegal params","status":false}` |
| 62B | activelist 缺 fid |
| 78B | stuSignajax 未登录 |
| 130B | `pptSign/analysis` 的 `$.ajax(...code='<32hex>')` |
| 224B | tengine 500 |
| 548~556B | activelist 成功（单课无活动时也这个量级） |
| 791B | `无效的参数` |
| 2343B / 2346B | 403 9011（差异 3 字节来自查询串回显） |
| 7B | `pptSign/analysis2` 的 `success` |
| 17.7KB | 无章节空壳课程页 |
| ~21KB | 有章节课程页 |
| 26.9~27.1KB | 有内容的 cards 页 |
| 24KB | 空章节 cards（`attachments=[]`） |
| 136~152KB | 章节页 studentstudy（用对 enc） |
| 153KB | `stucoursemiddle` 落地的完整课程页（8 个票据全在这） |

## 5. 服务端自曝信息

403 页面页脚会回显：`>_ <uid> <出口IP> <节点名> <时间戳>`，例如
`>_ <REDACTED_UID> <REDACTED_IP> mooc-2720956908-tfnjt 2026-12-10 21:38:53`
用途：排障时能确认请求真正打到了哪台前端节点、走的是哪个出口 IP。

## 6. 视频上报负结果（见 §7）

## 6.1 未取得（据实登记）

1. `stuSignajax` **成功**报文原文 —— 86 个签到活动 `userStatus` 全为 1，构造不出成功场景。
2. `status=1`（进行中）的活动样本 —— 4 轮 × 76 次课程查询，165 条活动全 `status=2`。
3. 视频上报的 200 回执 —— 需先由 initdatawithviewer 建立播放会话；live-video-agent 在跟进。
4. 人脸签到报文、进行中的 `signCode`、`enc` 明文。

## 7. 视频上报端点：已排除的解释（负结果，供后来者省时）

| 尝试 | 结果 | 排除的可能 |
|---|---|---|
| `/mooc-ans/multimedia/log/zzz`（垃圾路径，无 Cookie） | **404** 740B | 路径本身未被封，403 是「路径存在 + 校验失败」 |
| `.../log/a/<cpi>/<jobid>?objectId=...` 无 enc | 403 9011 code=2 | 不是缺 objectId |
| 同上 + `jtoken`（defaults.ktoken） | 403 | 不是缺 jtoken |
| 同上，路径段换成 `<clazzid>` | 403 | 路径段是 **cpi**，不是 clazzid |
| 同上，路径段换成 `<dtoken>`（`/ananas/status/{objectid}` 下发） | 403 | dtoken 是**正确**路径段（前端 `tp_videojs_ext.js` 原文 `[reportUrl,'/',dtoken,'?clazzId=',…]`），但仍 403 |
| 4 组 enc 公式（`[clz][uid][jobid][obj][pt*1000][d_yHJ!$pdA~5][dur*1000][0_0 \| 0_341 \| 无 bt]`）+ videoFaceCaptureEnc + rt=0.5 | 全 403 | 不是这几种 enc 写法 |
| Referer 换 `/ananas/modules/video/index.html`、`https://v.chaoxing.com/` | 403 | 不是 Referer 域限制 |
| POST 同 URL | 405 | 只接受 GET |

**结论（与 taskpoint-agent 交叉复核后确认）**：

1. 路径段必须是 **`dtoken`**（不是 `jobid`、不是 cpi 之外的 clazzid）；前端原文 `[reportUrl, '/', dtoken, '?clazzId=', …, '&jobid=', …]`。
2. 该端点**前置风控拦截**，发生在业务校验之前：enc 对错、dtoken/jobid 都不改变响应。
   - 某一时刻无 enc 首次请求 → **202 `【9010】请求异常，请输入图片中的验证码`**（验证码分支）
   - 未过验后同一端点统一降级 → **403 `【9011】…code=2`**
   - 同时刻 `cards` 仍 200/27015B → **端点级封禁**，Cookie 未坏、账号未受影响
3. URL 还需带 **`_t=<毫秒时间戳>`**（字符串表里确有 `&_t=`）。
4. `initdatawithviewer` 实测三组参数全部 **200 且正文 `[]`**（2 字节）——该类视频的播放源直接取 `/ananas/status` 的 `http`/`public_cdn_prefix`，**不经 initdata**，所以「必须先取 initdata 才有会话」无证据。

已确认可用的前置材料：

```
GET https://mooc1.chaoxing.com/ananas/status/{objectid}?k=2676&flag=normal   → 200 / 978B
{ length:156172420, duration:341, dtoken:"b2665a2a83667a2693a3042dda01ae7d", filename:"1.1.mp4", crc,
  thumbnailsEnc, screenshot, mp3,
  http:"https://s2.cldisk.com/sv-w7/video/…/sd.mp4?at_&ak_&ad_",
  download:"http://d0.cldisk.com/download/{oid}?at_&ak_&ad_", public_cdn_prefix:["s2","s1"] }
```

→ 播放体（sd.mp4 签名直链）与 `dtoken` 都能拿到；**卡点只剩上报授权本身**。

## 8. 文档任务点：可直接打卡 vs 必须走预览页（实测判据）

| 样本 | 顶层 `jobid` | `property._jobid` | 调 `/mooc-ans/job/document` 结果 |
|---|---|---|---|
| `266910213` / kid `1241505377` | `1602382379304255` | `1602382379…` | **200 `{"msg":"考核点已经完成","status":true}`** |
| `224451327` / kid `556027363` | `null` | `1648705627160452` | 200 `{"msg":"illegal params","status":false}`（39B） |
| `224451327` / 另 4 个文档点 | `null` | 有 | 同上，全 illegal params |
| `266910213` / kid `1241505378` | `null` | 有 | 同上 |

补充穷举（同一个 null-jobid 样本）：把 `jobid` 依次替换为 `property.jobid`、`property._jobid`、`mid`，且 `checkMicroTopic` 取 `true`/`false` 全组合 → **6 种全部 illegal params**。

**真因（taskpoint-agent 复核前端原文后确认）**：`tp_documentJob.js` 的 `isJob()` 只在「`attachment.jobid`（顶层）非空且等于 iframe 的 jobid」时返回 true；
`document` 类型附件的顶层键集只有 9 个（`aid/begins/enc/ends/jtoken/mid/otherInfo/property/type`），**根本没有 jobid**，所以 `isJob()` 恒 false → 前端 `if (webUrl && !isJob()) { window.open(webUrl); return; }` **压根不发打卡请求**。
`property._jobid` 只用于文档内页匹配 `downloadEnc`，不能当 jobid 用。

**判据**：顶层 `jobid` 为空 → 该文档任务点**无法用 `/mooc-ans/job/document` 打卡**（接口语义如此，不是参数姿势问题）；只有顶层 jobid 存在的点才可一次 GET 完成。

实现建议（Rust）：文档任务点若 `jobid` 为空，先落地到附件预览/下载链路（见 `19-resource-and-download.md`），再回打卡；不要用 `property._jobid` 硬顶，只会拿到 39B 的 illegal params。

## 9. 签到码（signCode）明文可读，且"码对"即越过唯一的 78B 门禁（2026-12-10 22:08 实测，A 级）

**活动详情接口会回明文签到码**（此前 08/31/36 号均记为"拿不到"，本节点已推翻）：

```
GET https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId=<真实aid>
Referer: https://mobilelearn.chaoxing.com/
```

| activeId | 状态码/体积 | signCode | otherId | status | attendNum | 其他 |
|---|---|---|---|---|---|---|
| `7000188645866` | 200 / 2469B | **`12589`** | 3 | 2 | 24 | openCheckFaceFlag=0、openPreventCheatFlag=0、createxxuid=466940991、parentid=7000188645865、userStatus=null |
| `4000179481776` | 200 / 4017B | `""`（空） | 4 | 2 | 0 | locationText="丽水职业技术学院操场"、validity_endtime 存在 |

原始报文：`live/raw/signinfo_7000188645866.json`、`live/raw/signinfo_4000179481776.json`。

**stuSignajax 的签到码语义（同一 activeId，同 Cookie，同 5 个公共字段）**

| 变体 | 状态/体积 | 回执全文（UTF-8） |
|---|---|---|
| 不带 signCode | 200 / 78B | `验证失败！还剩3次签到机会，累计错误5次后锁定签到1小时` |
| `signCode=11111`（错码） | 200 / 78B | 同上（`还剩3次`） |
| `signCode=12589`（**正确码**） | 200 / 18B | `您已签到过了` |

十六进制留证：78B = `e9aa8ce8af81e5a4b1e8b4a5efbc81e8bf98e589a933…`（`live/raw/sign_fail_hex.json`）；18B = `e682a8e5b7b2e7adbee588b0e8bf87e4ba86`（`live/raw/sign_receipts2.json`）。

**三条可落地结论**

1. **签到码校验是签到链唯一"内容型"门禁**：缺失或错误都只回 78B 计错提示，且**每次递减计数**（实测从"还剩4次"走到"还剩3次"）；码正确即不再计错，直接进入下一关（本例是重复签到判定 `您已签到过了`）。
2. **18B 有两种文案，禁止按长度判定**：`无此签到活动`（activeId 不存在）与 `您已签到过了`（码通过但已签）都是 18B、都是 UTF-8 六字。必须比对正文。
3. **账号侧无 userStatus 也照样"已签到"**：该活动 `userStatus=null`、`attendNum=24`，服务端仍判重复——说明已签判定读的是独立签到记录（uid+activeId），不是活动详情里的 userStatus 字段。轮询判"我签没签"不能只看 userStatus。

**对实现的直接意义（Rust）**：`getPPTActiveInfo` 应作为签到前置查询（拿 signCode/otherId/openCheckFaceFlag/locationText/parentid）；签到失败重试必须做**节流**：5 次错误后账号级锁 1 小时。

脚本：`live/_signinfo.py`、`live/_stusign_probe.py`、`live/_stusign_decode2.py`、`live/_stusign_hex.py`。



