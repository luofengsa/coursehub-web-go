# 14 课程章节树测绘（courseId=245917342）

> 只读取证报告。取证时间：2026-12-10 22:52（本地）。账号 uid=466941384，fid=2676。
> 全程仅 GET 请求：未提交作业/考试/签到，未播放视频（未做任何播放上报），未新建直播，未修改账号数据。
> 结构化数据见 [live/chapter_map.json](live/chapter_map.json)。

## 0. 结论速览

| 指标 | 结果 |
|---|---|
| 章节节点总数 | **1**（1 章 × 1 节） |
| 章节 knowledgeId / chapterId | `1050991327`（两者同值） |
| 章节名 | 新建课程目录（页面显示 1.1 新建课程目录） |
| 任务点（object）总数 | **0** |
| 视频型任务点数 | **0** |
| 本课程可用 chapterId+objectid 组合 | **无**（该节点 cards 为空） |
| 视频 `0dd2bf49443c19530cb7a010c8777293` 归属 | 不属于本课程；属 courseId=267876145 / clazzId=156718205 / knowledgeId=1261604281 |

**一句话结论**：courseId=245917342 是一门「新建课程」，学生视角的目录树只有一个占位节点「新建课程目录」，其 `knowledge/cards` 返回「暂无内容」，因此本课程不存在任何 objectid（更没有任何视频型任务点）。题目里已知的那个视频 objectid 属于另一门课「军事理论（同济大学版）」。

## 1. 目标与凭证

| 项 | 值 |
|---|---|
| courseId | `245917342` |
| classId（主） | `159524703`（同课程另一班 `158038979` 已对照） |
| cpi | `567514089` |
| uid / fid | `466941384` / `2676` |
| oldenc（章节页凭证） | `8f4877e7f0a5ac54af0a33cd5875258b` |
| enc（目录页凭证） | `33045658f329007b9bf06896675e4e3b`（当次有效） |

两类 enc 用途不同、不可互换：`enc` 由 mooc2-ans 课程页每次加载重新签发，用于目录页 `studentcourse`；`oldenc` 用于章节页 `studentstudy`。用错会得到 302 或「参数验证不通过」（见第 5 节）。

## 2. 有效链路的逐步证据

| # | 请求（只读 GET） | 状态码 / 字节 | 关键提取 |
|---|---|---|---|
| 1 | `https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse?courseid=245917342&clazzid=159524703&cpi=567514089&enc=33045658f329007b9bf06896675e4e3b&ut=s` | 200 / 21378 B | 章节树只有 1 个节点 |
| 2 | `https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId=1050991327&courseId=245917342&clazzid=159524703&cpi=567514089&enc=8f4877e7f0a5ac54af0a33cd5875258b&mooc2=1&hidetype=0&ut=s` | 200 / 151512 B | 页面内 `var stu_knowledgeId = "1050991327"` |
| 3 | `https://mooc1.chaoxing.com/mycourse/studentstudyAjax?courseId=245917342&clazzid=159524703&chapterId=1050991327&cpi=567514089&verificationcode=&mooc2=1&microTopicId=0&editorPreview=0&isPreviewVideo=false&videoWidth=0&videoHeight=0&targetVideoJobId=&cardIndex=0`（Referer=studentstudy 页，X-Requested-With: XMLHttpRequest） | 200 / 18229 B | 唯一 iframe → `/mooc-ans/knowledge/cards?...` |
| 4 | `https://mooc1.chaoxing.com/mooc-ans/knowledge/cards?clazzid=159524703&courseid=245917342&knowledgeid=1050991327&num=0&ut=s&cpi=567514089&v=2025-0424-1038-3&mooc2=1&isMicroCourse=false&editorPreview=0` | 200 / 24544 B | `nullImg.png` + 「暂无内容」；`mArg = ""` |
| 5 | `https://mooc1.chaoxing.com/ananas/status/0dd2bf49443c19530cb7a010c8777293?k=1&flag=normal`（Referer=ananas 视频模块页） | 200 / 978 B | `length=156172420`、`duration=341`、`dtoken=b2665a2a83667a2693a3042dda01ae7d` |

第 1 步返回的章节节点原文（节选）：

```html
<div class="chapter_item" id="cur1050991327" onclick="toOld('245917342', '1050991327', '159524703',0)"
     href="javascript:;" title="新建课程目录">
  <span class="catalog_sbar">1.1</span> 新建课程目录
  <span class="icon_yiwanc"></span>   <!-- 已完成；icon_weiwanc 计数为 0 -->
</div>
```

`toOld(courseid, knowledgeId, clazzid, hidetype)` 的四个实参把「课程 → 章节」的绑定关系直接写死在 HTML 里，是本章节树的权威来源：`245917342 → 1050991327 → 159524703`，且页面内不存在第二个 `chapter_item`（`toOld` 只匹配到 1 处业务调用，另 1 处是 JS 函数定义）。

第 3、4 步证明该章节下无内容：`studentstudyAjax` 只吐出一个 iframe，指向 `knowledgeid=1050991327`；该 cards 页面正文是占位图 `nullImg.png` 与「暂无内容」，内联脚本为 `mArg = ""; try{ mArg = $mArg; }catch(e){}`，**没有 objectid、没有 jobid、没有 cardcount**。

## 3. 章节树（course → chapter → object）

| 层 | 值 | 证据 |
|---|---|---|
| course | `245917342`（空壳课程，学生视角无课程名节点） | 第 1 步 200/21378 B |
| chapter | `1050991327` 「新建课程目录」，序号 1.1，UI 状态「已完成」 | 第 1、2 步 200/21378 B、200/151512 B |
| object | **（空）** | 第 4 步 200/24544 B，「暂无内容」 |

同课程另一个班 `clazzid=158038979` 的目录同样只有 `knowledgeId=1050991327`（既有取证 `live/deep_index.json`：chapter_status=200、chapter_bytes=21378、chapter_count=1），说明这不是单班级裁剪，而是课程本身只有这一个节点。

## 4. 任务点清单

| jobid | objectid | 类型 | 章节 | 证据 |
|---|---|---|---|---|
| — | — | — | — | 本课程 0 个任务点 |

已按 `video / document / read / live / work / exam` 六种类型逐一在 `mArg.attachments` 中检索，attachments 为空数组，故六类计数均为 0。唯一一个 status 可用的 objectid（`0dd2bf49…`）不是本课程的，见下节。

## 5. 视频 objectid 的归属交叉验证

题面给定的视频 `0dd2bf49443c19530cb7a010c8777293`，经两条独立证据确认**归属另一门课**：

| 项 | 值 | 来源 |
|---|---|---|
| objectid | `0dd2bf49443c19530cb7a010c8777293` | ananas/status 200 / 978 B |
| 文件大小 | 156172420 B（约 148.94 MB） | ananas `length`；mArg `property.size` |
| 时长 | 341 s | ananas `duration`；mArg `attDuration` |
| jobid | `1630205215953644` | mArg `attachments[0].jobid` |
| 附件名 | `1.1.mp4` | mArg `property.name` |
| mid / aid | `12552175630131727159477070` / `2440397622` | mArg |
| 课程 | courseId=`267876145`，clazzId=`156718205`，knowledgeId=`1261604281`，「军事理论（同济大学版）」 | mArg `otherInfo=nodeId_1261604281-...&courseId=267876145`、`coursename` |

证据文件：[live/raw/tp_big1261604281_marg.json](live/raw/tp_big1261604281_marg.json)（2958 B，完整 mArg 备份），其中 `topicList[0].name=国防的内涵`、`defaults.userid=466941384`，可确认是同一账号在另一门课里的任务点。

因此「ananas/status 带 Referer 返回 200/978B」只能证明**该 objectid 本身可读**，不能证明它属于 245917342。它真正可用的组合是：

```
courseId=267876145  clazzId=156718205  chapterId(knowledgeId)=1261604281
objectid=0dd2bf49443c19530cb7a010c8777293  jobid=1630205215953644  type=video
```

## 6. 失败与不可用路径（避免重复踩坑）

| 尝试 | 状态码 / 字节 | 结果 |
|---|---|---|
| mooc1 主机 `studentcourse` 带 `enc=33045658…` | 200 / 26105 B | 返回的是 `title=丽水职业技术学院` 的门户页，`chapter_item`=0、`toOld`=0 → mooc1 主机的该接口不能用于章节测绘 |
| mooc1 `studentcourse` 带 `enc=8f48…/7d67…` | 302 | 跳转 `http://i.mooc.chaoxing.com/space/index.shtml`（enc 无效/过期） |
| mooc2-ans `/mycourse/stu` 带 `enc=8f48…/7d67…` | 200 / 797 B | 正文「参数验证不通过」 |
| `studentstudy?chapterId=549860459`（猜测值） | 403 | 「没有权限访问这个页面」 |
| 复用 `live/raw/pc_chapterlist.html`（31187 B） | — | 内含 `jumpKnowledge(80011696/80012721/80012722…)` 与章名「珍惜大学生活 开拓新的境界」，属另一门课，**不可**用于本课程映射 |

关键教训：**目录页只在 mooc2-ans 域名下有效，且必须用该次会话新签发的 `enc`；章节页反过来要用 `oldenc`。** 两者混用会得到 302 或 797 B 的「参数验证不通过」。

## 7. 复现命令

```bash
CK=$(cat docs/chaoxing-research/live/cookie.txt)

# 1) 目录页（章节树）：注意用当次 enc
curl -sS -o /tmp/sc.html -w '%{http_code} %{size_download}\n' \
  -H "Cookie: $CK" -H 'User-Agent: Mozilla/5.0 Chrome/140.0' \
  'https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse?courseid=245917342&clazzid=159524703&cpi=567514089&enc=33045658f329007b9bf06896675e4e3b&ut=s'
grep -o "toOld('[^)]*)" /tmp/sc.html | sort -u

# 2) 章节外壳（oldenc 才有效）
curl -sS -o /tmp/study.html -w '%{http_code} %{size_download}\n' \
  -H "Cookie: $CK" \
  'https://mooc1.chaoxing.com/mycourse/studentstudy?chapterId=1050991327&courseId=245917342&clazzid=159524703&cpi=567514089&enc=8f4877e7f0a5ac54af0a33cd5875258b&mooc2=1&hidetype=0&ut=s'

# 3) cards：任务点全部在 mArg.attachments 里
curl -sS -o /tmp/cards.html -w '%{http_code} %{size_download}\n' \
  -H "Cookie: $CK" \
  'https://mooc1.chaoxing.com/mooc-ans/knowledge/cards?clazzid=159524703&courseid=245917342&knowledgeid=1050991327&num=0&ut=s&cpi=567514089&v=2025-0424-1038-3&mooc2=1&isMicroCourse=false&editorPreview=0'
grep -o 'objectId[^,]*' /tmp/cards.html   # 本课程为空
```

## 8. 限制与未知

1. 学生视角只暴露 1 个节点；教师端是否有更多隐藏章节本次未取证（约束禁止任何写操作，也未切换角色）。
2. `enc=33045658f329007b9bf06896675e4e3b` 为当次有效值，重放可能 302；复现前应先从课程页重新抓取隐藏域 enc。
3. 本课程章节树的「章」层级没有独立名称，页面只给出 1.1 与「新建课程目录」，章名与节名同源，无法再细分。
4. `chapterId` 与 `knowledgeId` 在本课程同值（1050991327），不能据此推断其他课程的映射规则。
5. 视频 objectid 与 `jobid` 的绑定只在 cards 的 mArg 中出现；缺失 mArg 时无法由 objectid 反查章节，这是本次无法把 `0dd2bf49…` 挂到 245917342 的根本原因。
