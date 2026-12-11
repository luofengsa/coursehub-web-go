# 10 参数与签名矩阵（认证态实测）

> 全部结论来自 2026-12-10 的真实抓取，证据文件在 `docs/chaoxing-research/live/` 与 `live/raw*/`。凡标 ✅ 的为实测通过，标 ❌ 的为实测失败并给出失败原文。

## 1. 学习通的三层票据体系

| 层 | 载体 | 生命周期 | 作用 | 实测证据 |
|---|---|---|---|---|
| L1 账号票据 | Cookie `vc3`（109 字节自定义编码）/ `_uid` / `UID` / `fid` | 长期，可跨进程复用 | 身份根，服务端解出 uid | `live/cookie.txt`；crypto 报告 4.4 节：vc3 用 `u2oh6Vu^HWe4_AES` 解密报 `DATA_NOT_MULTIPLE_OF_BLOCK_LENGTH`，非 AES 可解 |
| L2 网关票 | Cookie `route` / `JSESSIONID` | 会话级，换会话即失效 | 网关路由粘连（同 `route` 必须落到同一后端） | 缺 `route` 时 `mooc2-ans` 返回 302 到 passport2 |
| L3 资源票 | URL 参数 `enc` / `oldenc` / `enc2` / `workEnc` / `examEnc` / `cpi` / `ut` | 每门课一份，随课程页下发 | 课程维度授权，服务端用它校验「这门课对当前 uid 可见」 | 见 §2 |

`_d=1796908720501` 只是抓取时刻的 13 位毫秒时间戳，**不参与签名**（crypto 报告已确认）。

## 2. 课程维度参数（同一门课示例：courseid=245917342 clazzid=159524703 cpi=567514089）

| 参数 | 实测值 | 来源 | 使用位置 | 缺失后果 |
|---|---|---|---|---|
| `cpi` | `567514089` | 课程列表链接 `stucoursemiddle?cpi=` | 几乎所有课程域请求 | 404 / 参数错误 |
| `enc` | `33045658f329007b9bf06896675e4e3b` | 课程页 `a3_coursepage.html` 隐藏域 `id="enc"` | `studentcourse`（章节目录）、`work/list` 系列的部分入口 | `mycourse/stu` 返回 200 791B **『无效的参数』** |
| `oldenc` | `8f4877e7f0a5ac54af0a33cd5875258b` | 同页隐藏域 `id="oldenc"` | **章节页 `mycourse/studentstudy` 必须用它**；activelist 回包 `ext._from_` 末尾 | 用 `enc` 请求章节页 → 200 791B『无效的参数』；用 `oldenc` → 200 151512B 真实章节页 |
| `enc2` | `bcc60727cce70d869ee5efc77d25dea3` | 隐藏域 `id="enc2"` | `mooc2/work/list` 的第二个校验参数 | 作业列表『无权限的操作！』 |
| `workEnc` | `0e5ea34ec2dc64ea70aed4e0f273f0fe` | 隐藏域 `id="workEnc"` | `mooc2/work/list` | 同上 |
| `examEnc` | `332629f350e7247b6828dfaab69d252f` | 隐藏域 `id="examEnc"` | 考试列表/详情 | 『参数传递不正确！』 |
| `ut` | 恒为 `s` | 固定字面量 | 学生视角所有请求 | 部分接口 302 到登录 |
| `hidetype` | `0` | 章节目录 `toOld` 第 4 参数 | 章节页 | 无影响（实测 0 与省略同效） |
| `num` | `0..N` | 章节内卡片序号 | `/mooc-ans/knowledge/cards` | 无影响（实测 num=0/1/2 返回同 24118B） |
| `mooc2` | `1` | 固定 | 章节页/课程页 | 走旧版渲染 |

### 2.1 enc 是**三级传递**，不是「enc / oldenc 二选一」

19 门课实测后修正了此前的命名误解。真实模型是：每个页面下发**下一跳**用的 enc。

```
① 课程主页（约 20KB）
   GET https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu
       ?courseid=245917342&clazzid=159524703&cpi=567514089&enc=<A>&t=<ms>&pageHeader=-1&v=2&hideHead=0
   页面隐藏域 id="enc" 的值 = A

② 章节目录（21KB）—— 关键：这一页会下发**新的** enc
   GET https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse
       ?courseid=245917342&clazzid=159524703&cpi=567514089&enc=<A>&ut=s
   页面隐藏域 id="enc" 的值 = B（这就是此前被叫作 oldenc 的 8f4877e7f0a5ac54af0a33cd5875258b）

③ 章节页 —— 只能用 B
   GET https://mooc1.chaoxing.com/mycourse/studentstudy
       ?chapterId=1050991327&courseId=245917342&clazzid=159524703&cpi=567514089&enc=<B>&mooc2=1&hidetype=0&ut=s
   ✅ 200 / 151512B，含 5 个 ans-job-icon 任务点
   ❌ 用 A（或课程页的 33045658…）→ 200 / 791B，正文『无效的参数』
```

实测输出（`live/_deep3.py` 首门课）：

```
C00 245917342 A=- B=8f4877 ch=1 [(200, 151512, 5)]
                                    ↑状态 ↑字节  ↑ans-job 任务点数
```

### 2.2 8 个票据来自哪一个页面 —— 别在 20KB 精简页上找

| 页面 | 大小 | 含有的隐藏域 |
|---|---|---|
| `stucoursemiddle` 302 后的完整课程页（`live/raw/a3_coursepage.html`） | 153275B | `enc` `oldenc` `enc2` `workEnc` `examEnc` `openc` `bbsid` `showAIEnc` **全部 8 个** |
| `mooc2-ans/mycourse/stu`（同一门课的精简页） | ~20KB | **只有 `enc` 一个** |
| `mooc2-ans/mycourse/studentcourse` | 21KB | 只有 `enc`（值 = B） |

所以：**要 `workEnc`/`examEnc`/`enc2` 必须回到 153KB 的完整课程页**，在 20KB 页上怎么找都找不到。


## 3. mobilelearn 活动接口：参数是强校验，不是可选

实测矩阵（`live/_act.py`、`live/_act2.py`，2026-12-10 21:26）：

| 请求 | 状态 | 字节 | 返回 | 判定 |
|---|---|---|---|---|
| `GET /v2/apis/active/student/activelist?fid=2676&_=ms` | 500 | 224 | tengine 默认错误页 | ❌ |
| `…?fid=2676&courseId=&classId=&showNotStartedActive=0&_=ms` | 500 | 224 | tengine | ❌ **空串课号触发后端异常** |
| `POST` 同参数表单 | 500 | 224 | tengine | ❌ 不支持 POST |
| `…?courseId=245917342&classId=159524703&showNotStartedActive=0&_=ms`（**无 fid**） | 200 | 62 | `{"result":0,"errorMsg":"param is null"}` | ❌ 缺 fid 判定为参数空 |
| `…?fid=9999&courseId=245917342&classId=159524703&showNotStartedActive=0&_=ms` | 200 | 548 | `result=1` + 真实 activeList | ✅ **fid 值不参与鉴权**（随便填也通） |
| `…?fid=2676&courseId=245917342&classId=159524703&showNotStartedActive=0&_=ms` | 200 | 548 | `result=1` + 真实 activeList | ✅ 正确调用 |

结论（**修正此前文档中「空课号可查全部活动」的写法**）：

1. `courseId` 与 `classId` **必填且不能为空串**；为空串时后端 500（tengine），既不是 400 也不是 `result=0`。
2. `fid` 必须**存在**（缺失 → `param is null`），但其**取值不参与校验**（`fid=9999` 与 `fid=2676` 结果完全相同）。
3. 「一次拿全部课程活动」不存在，只能按 19 门课逐一调用；建议课程间轮转、间隔 ≥2s。
4. 回包 `data.ext._from_` = `{courseid}_{classid}_{uid}_{oldenc}` —— 可直接用它反查该活动属于哪门课，并作为 `oldenc` 的二次确认。

## 4. 任务点与上报签名

仓库实现（`rust/coursehub/src/platform/chaoxing.rs:223-247`）的视频任务点 `enc`：

```
enc = md5( clazz ++ uid ++ jobid ++ objectid ++ (pt*1000) ++ "d_yHJ!$pdA~5" ++ (dur*1000) ++ "0_dur" )
```

**六元组来源已攻破**：不在任何独立接口，而在章节内层 iframe 页 `/mooc-ans/knowledge/cards?...&knowledgeid=<kid>` 的**内联 JS 变量 `mArg`** 里。

```javascript
mArg = "";
try{ mArg = {"hiddenConfig":false,"isMirror":false,"coursename":"军事理论（同济大学版）",
               "knowledgename":"国防的内涵","mooc2":1,"ut":"s","defaults":{...},
               "attachments":[ /* 任务点数组 */ ]}; }catch(e){}
```

实测任务点对象（`course=267876145 / clazz=156718205 / kid=1261604281`，原文 `live/raw3/cards_big.html`）：

| 字段 | 值 | 用途 |
|---|---|---|
| `type` | `video` | 任务点类型（video / document / read / live） |
| `jobid` | `1630205215953644` | enc 计算的第 3 段 |
| `objectId` | `0dd2bf49443c19530cb7a010c8777293` | enc 计算的第 4 段 |
| `aid` | `2440397622` | 播放 aid |
| `mid` | `12552175630131727159477070` | 媒体 id |
| `otherInfo` | `nodeId_1261604281-cpi_567514089-rt_d-ds_0-ff_1-be_0_0-vt_1-v_6-enc_85cd3e33…&courseId=267876145` | 上报必带 |
| `attDuration` | `341`（秒） | `dur` 来源 |
| `attDurationEnc` | `b4792582566cf685842684db7f8473f7` | 时长校验 |
| `playTime` | `300000` | 已播放毫秒 |
| `headOffset` | `300000` | 断点续播 |
| `isPassed` | `true` | 该任务点是否已完成 |
| `videoFaceCaptureEnc` | `45ea9e2adfcb56dce2a24ba7f3f7aa6b` | 人脸抓拍校验 |
| `property` | `{jobid, mid, objectid, module:"insertvideo", size:156172420, hsize:"148.94 MB", fastforward:"true", switchwindow:"true", name:"1.1.mp4", type:".mp4"}` | 富媒体属性 |

外层 `mArg.defaults` 还下发**每请求令牌**：`ktoken=794129a83c9b57b1fdf465b7cd696f2c`、`defenc`、`mtEnc=a9f571928b3c4631047b975c6dbacc7f`、`outlinkEnc`、`reportTimeInterval=60`、`playingCapture=1`、`silentFaceCapture=0`、`videoAutoPlay=0`、`userid=466941384`。`reportTimeInterval=60` 即**上报心跳 60 秒**。

### 4.1 拿到 mArg 的三个前提（缺一个就是「暂无内容」空壳）

1. 必须用三级链拿到的 **B 版 enc** 进章节页；
2. `cards` 请求的 `Referer` 必须是该章节页 URL；
3. 选中**有内容**的 chapter（空章节的 cards 只有 24KB 且含 `nullpage`/『暂无内容』，`attachments` 为 `[]`）。有内容的约 27KB。

> ⚠ 反例警示：章节页里 `ans-job-icon` 恒出现 5 次（是脚本字符串），**不能当任务点计数**；任务点数量 = `mArg.attachments.length`。

## 5. 失败语义字典（统一识别未登录 / 越权 / 参数错）

| 现象 | 判定 | 处理 |
|---|---|---|
| 302 → `passport2.chaoxing.com/login` | 票据失效 | 重新扫码 |
| 200 文本『无效的参数』（791B） | 课程维度票据错（多为该用 `oldenc` 却用了 `enc`） | 换 `oldenc` 重试 |
| 200 文本『无权限的操作！』 | `workEnc`/`enc2` 缺失或过期 | 回课程页重新取隐藏域 |
| 200 文本『参数传递不正确！』 | 接口参数名/组合错 | 对照本表 |
| 200 `{"result":0,"errorMsg":"param is null"}` | 必填参数缺（如缺 `fid`） | 补参 |
| 200 `{"result":0,"errorMsg":"请登录后再试"}` | 活动接口未登录 | 重登 |
| 200 文本『请先登录再进行签到』 | 签到接口未登录 | 重登 |
| 500 tengine（224B 错误页） | 参数为空串触发后端异常（**不是限流**） | 换真实课号 |
| 200 空 JSON / `data:null`（限流时） | 风控限流 | 降速退避（见 12 号报告） |

## 6. 直接可用的调用模板

```bash
# 逐课活动（必填 courseId/classId，fid 不可缺但值随意）
curl -s -b cookie.txt -H 'Referer: https://mobilelearn.chaoxing.com/' \
  'https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist?fid=2676&courseId=245917342&classId=159524703&showNotStartedActive=0&_=1796908720501'

# 章节目录（用 enc）
curl -s -b cookie.txt 'https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse?courseid=245917342&clazzid=159524703&cpi=567514089&enc=33045658f329007b9bf06896675e4e3b&ut=s'

# 章节页（用 oldenc）
curl -s -b cookie.txt 'https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId=1050991327&courseId=245917342&clazzid=159524703&cpi=567514089&enc=8f4877e7f0a5ac54af0a33cd5875258b&mooc2=1&hidetype=0&ut=s'

# 作业列表（workEnc + enc2）
curl -s -b cookie.txt 'https://mooc1.chaoxing.com/mooc2/work/list?courseId=245917342&classId=159524703&cpi=567514089&ut=s&enc=0e5ea34ec2dc64ea70aed4e0f273f0fe&enc2=bcc60727cce70d869ee5efc77d25dea3'
```