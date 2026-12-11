# 09 · 登录态建立与课程链路协议报告（超星 / coursehub-web）

> 只读研究产物。本报告的全部结论来自 **本会话真实扫码登录后的认证态抓取**（账号 fid=2676、_uid=466941384），
> 原始流量与脚本保存在 `docs/chaoxing-research/live/`，未改动 `rust/`。
> 凡是未跑通、未验证、未取到的，一律写 **未取得**，不做推测性补全。

## 0. 阅读说明

### 0.1 证据等级

| 等级 | 含义 | 本报告中的典型来源 |
|---|---|---|
| **A** | 本会话实测：认证态下真实发出的请求、状态码、响应字节与页面字段 | `live/auth_index.json`、`live/deep_index.json`、`live/raw/*`、`live/qr_state.json` |
| **B** | 本项目既有报告/快照中已固定的结论（本次未重新对照） | `03-public-protocols.md`、`07-course-and-content.md`、`08-signin-deep.md` |
| **C** | 推断：由页面结构、字段命名或服务端回填值反推，未做单变量对照 | 文中标“推断”的行 |

### 0.2 关键产物

| 产物 | 内容 |
|---|---|
| `live/_qrlogin.py` | 无 GUI 扫码登录：取 uuid/enc → 下载二维码 → 轮询 → 落 Cookie |
| `live/qr_state.json` | 扫码状态机最后一次快照（phase/polls/type/status） |
| `live/_auth_crawl.py` + `live/auth_index.json` | 课程列表 → 19 门课 activelist → 课程页/作业/考试/讨论/云盘/签到页探针 |
| `live/_deep.py` + `live/deep_index.json` | 19 门课：课程主页 enc → 章节目录 → 章节页任务点 |
| `live/_work.py` | 作业列表 enc/enc2 对照实验 |
| `live/raw/` | 原始 HTML/JSON（a3_coursepage.html、a4_worklist_get.html、a5_studentcourse.html、t_study_*.html、cards_*.html 等） |
| `live/cookie.txt` | 登录态 Cookie 头（20 个键） |

### 0.3 时间基准

所有时间为毫秒时间戳原值，不做时区换算。登录签发时刻 `loginTime=1796908720502`，
扫码状态快照 `ts=1796908668`；本会话抓取集中在同一小时内完成，因此“同日两次不同 enc”的结论成立（见 §4.3）。

---

## 1. 登录态建立：扫码登录逐态

### 1.1 总览

扫码登录是 **四段式**，任何一段缺失都拿不到可用 Cookie：

1. **取票据**：GET 登录页，从 HTML 隐藏域解析 `id="uuid"` 与 `id="enc"`；
2. **取二维码**：GET `/createqr`，服务端返回 PNG/JPEG 图片字节；
3. **轮询状态**：每 3 秒 POST `/getauthstatus/v2`，按 `type` 推进状态机，`status=true` 为成功；
4. **落 Cookie 并自检**：成功后访问 `i.chaoxing.com/base`，`final_url` 不含 `passport2` 即视为已登录，再把 CookieJar 摊平成一行写盘。

A 级实测实现：`live/_qrlogin.py:1-116`。

### 1.2 请求明细

| 步骤 | 方法 | URL | 关键参数 | 实测 |
|---|---|---|---|---|
| 1 取票据 | GET | `https://passport2.chaoxing.com/login` | `fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com` | 200，`login.html` 37147 B（`live/raw/login.html`） |
| 2 取二维码 | GET | `https://passport2.chaoxing.com/createqr` | `uuid=<uuid>&fid=-1` | 200，`image/jpeg`，1031 B（`live/qrcode_login.png`） |
| 3 轮询 | POST | `https://passport2.chaoxing.com/getauthstatus/v2` | form：`enc&uuid&doubleFactorLogin=0&forbidotherlogin=0` | `application/json`，见 §1.3 |
| 3b 刷新二维码 | POST | `https://passport2.chaoxing.com/refreshQRCode` | 空表单 | 返回新 `uuid`/`enc`（代码路径，本会话未触发） |
| 4 自检 | GET | `https://i.chaoxing.com/base` | — | 登录态 200；未登录 302 到 `passport2/login` |
| 5 落盘 | — | `live/cookie.txt` | 摊平为 `k=v; k=v` | 20 键 |

票据解析规则（`live/_qrlogin.py:44-56`）：在 `<input ...>` 标签集合里按 `id` 或 `name` 精确匹配 `uuid`/`enc`，再取 `value="..."`。
即 **uuid 与 enc 都来自登录页隐藏域**，不是从 Cookie 或 JS 变量里算出来的。

### 1.3 `getauthstatus/v2` 状态机

| `type` | 语义 | 处理 |
|---|---|---|
| `3` | 未登录（还没人扫码） | 继续轮询；实测 `mes="未登录"`、`status=false` |
| `4` | 已扫码，待确认 | 记录 `phase=scanned`，继续轮询（同一次会话只记一次） |
| `6` | 用户取消 | 终止，`phase=cancelled` |
| `2` | 二维码过期，需刷新 | 调 `/refreshQRCode` 换 `uuid`/`enc`，重新取图 |
| `7` | 报错 | 记录 `mes/msg`，继续下一轮 |
| 其他 | 未定义 | 只在轮询体里继续，不改变状态 |

成功判据有两条，必须同时满足：

1. 响应 JSON 的 `status` 为真（`true`）——此时 `url` 字段通常带一次性跳转地址，脚本会顺带 GET 一次；
2. 随后 `GET i.chaoxing.com/base` 的 `final_url` **不含** `passport2`（`live/_qrlogin.py:96-98`）。

本会话最后一次状态快照停在轮询中段（`live/qr_state.json`：`phase=polling, polls=14, type="3", status=false`），
但同目录 `cookie.txt` 已是登录成功后落盘的产物，且本报告所有认证态请求均以该 Cookie 200 通过（§2），
故 **登录成功以 Cookie 可用性为准**，状态快照只作为状态机字段取值的实测样本。

> 说明：`qr_state.json` 是每轮覆盖写的单文件，最终 `phase=success` 的快照没有留存下来。这是落盘策略问题，不是登录失败。

### 1.4 落盘与 Cookie 容器

- 摊平格式：`name=value; name=value`，只保留 `name → value`，丢弃 Domain/Path/HttpOnly/过期时间；
- 同时保存 Netscape 格式 `cookies_netscape.txt`（`http.cookiejar` 原生导出），供 curl/requests 复用；
- 后续脚本读取时兼容 `Cookie:` 前缀（`live/_auth_crawl.py:5-6`）。

---

## 2. Cookie 关键键与鉴权门槛

### 2.1 键表（本会话 `live/cookie.txt` 实测，共 20 键）

| 键 | 实测值（截断） | 作用 | 等级 |
|---|---|---|---|
| `JSESSIONID` | `6EEE83A025F358686FB486D05E7E4745` | 各子域会话主键；登录态校验的第一层 | A（存在）/C（作用） |
| `route` | `52ffa9af7a380e114204ed76732d509c` | 网关粘滞路由；缺它可能命中未持有会话的节点 | A（存在）/C（作用） |
| `fid` | `2676` | 学校/租户 ID；activelist 等接口的必填参数 | A |
| `_uid` | `466941384` | 用户 ID（字符串）；activelist 回填 `_from_` 的组成部分 | A |
| `UID` | `466941384` | 同上，另一套命名 | A |
| `_d` | `1796908720501` | 登录时间戳（与 `p_auth_token.loginTime` 同刻） | A（值一致）/C（用途） |
| `vc3` | `ecbgD3e%2BkDGGjsJQW...`（URL 编码） | **登录态硬门槛**：passport 签发的核心票据 | A（存在）/B（门槛，见 §2.2） |
| `uf` | `da0883eb5260...`（长十六进制） | 设备/指纹类票据 | A（存在）/C |
| `cx_p_token` | `f376e82589c94caecb5d88954b1bc3a3` | 超星 pass 侧令牌 | A/C |
| `p_auth_token` | `eyJhbGciOiJIUzI1NiIs...` | JWT；payload 明文为 `{"uid":"466941384","loginTime":1796908720502,"exp":1797513520}` | A |
| `xxtenc` | `59372db5bb434049358c5bcc0f9a5a59` | 学习通端票据 | A/C |
| `DSSTASH_LOG` | `C_38-UN_1462-US_466941384-T_1796908720502` | 埋点；内嵌 uid 与登录时刻 | A |
| `source` | `""` | 登录来源，空串 | A |
| `spaceFid` / `spaceFidEnc` | `2676` / `68CC7B74...` | 空间/机构标识（明文 + 加密） | A/C |
| `spaceRoleId` / `siteRole` / `roleEnc` | `3` / `3` / `161C92D4...` | 角色：3 = 学生视角（与“学生课程列表可读”一致） | A（值）/C（语义） |
| `space_version` | `0` | 空间版本 | A/C |
| `jrose` | `1126546BD07A22A746B0EF8774C29BDC.ans` | 未知用途票据 | A（存在）/未取得（用途） |

`p_auth_token` 可离线解码，是判断“Cookie 是否新鲜”的最快方式：`exp - loginTime = 604800` 秒（7 天）。

### 2.2 硬门槛

本项目既有实测记录（B 级）：**缺 `vc3` 时** `courselistdata` 302、`activelist` 302、`getPPTActiveInfo` 返回 `result:0`、云盘 token 返回 `code:-4`
（`03-public-protocols.md:256`；`01-workspace-protocol-inventory.md` §0.3）。

本会话做了 **整包缺失** 对照（A 级，无 Cookie，不跟随重定向）：

| 端点 | 无 Cookie 结果 | 有 Cookie 结果 |
|---|---|---|
| `activelist` | 302 → `passport2/login?newversion=true&refer=...` | 200 JSON |
| `getPPTActiveInfo?activeId=1` | 200 `{"result":0,...,"errorMsg":"请登录后再试"}` | 200 `errorMsg:"no data"` |
| `pan-yz/api/token/uservalid` | 200 `{"code":-4,"msg":"您没有权限","newCode":200007,"result":false}` | 200 `result:true` |
| `i.chaoxing.com/base` | 302 → `passport2/login?fid=12&...` | 200 |

结论：

- `fid` + `_uid` + `_d` + `vc3` 是“会话四件套”，本会话 20 键中真正决定权限的是 `vc3`（B 级记录）与 `JSESSIONID`/`route`（会话定位）；
- 单键剔除对照（逐个删 `vc3`/`route`/`uf` 看谁先 302）**本会话未做**，见 §11。

---

## 3. 课程列表：三元组的唯一来源

### 3.1 请求

```http
POST https://mooc2-ans.chaoxing.com/mooc2-ans/visit/courselistdata
Content-Type: application/x-www-form-urlencoded; charset=UTF-8
Referer: https://mooc2-ans.chaoxing.com/mooc2-ans/visit/interaction
Cookie: <登录态>

courseType=1&courseFolderId=0&query=&superstarClass=0
```

实测（A）：200，`text/html;charset=UTF-8`，**51242 B**，耗时 296 ms（`live/auth_index.json:1-8`，sha `89b80a41802f3c30`）。

### 3.2 解析规则

课程三元组 **只出现在 `<a>` 标签的 `href` 里**，形如：

```html
<a href="https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid=245917342&clazzid=159524703&cpi=567514089&ismooc2=1&v=2" ...>
```

正则（`live/_auth_crawl.py:47-53`）：

```python
re.finditer(r'stucoursemiddle\?courseid=(\d+)&clazzid=(\d+)&cpi=(\d+)', html)
```

- 全页 `input[^>]*courseid` 命中 **0 处**（A，实测 grep），所以“从表单隐藏域拿 courseid”这条路不存在；
- 解析结果去重键为 `(courseid, clazzid)`：同一门课可挂多个班级（`clazzid` 不同），本会话 19 门课里
  `courseid=245917342` 出现两次（`clazzid=159524703` 与 `158038979`）；
- 19 门课的 `cpi` 全部相同：`567514089`。`cpi` 是课程-人员关联 ID，**不能跨账号复用**。

实测输出：`live/auth_index.json` 中 `{"courses":[19 项],"count":19,"fid":"2676"}`。

---

## 4. 课程主页：302 链与 8 个隐藏域

### 4.1 导航链

```http
GET https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid=245917342&clazzid=159524703&cpi=567514089&ismooc2=1&v=2
  → 302
GET https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu?courseid=245917342&clazzid=159524703&cpi=567514089
      &enc=7d67fdd4444a3193c8d6ae2d4a655743&t=1796908877224&pageHeader=-1&v=2&hideHead=0
  → 200，text/html，153275 B
```

（A：`live/deep_index.json:5-7`；原始页 `live/raw/a3_coursepage.html`，153275 B）

- `enc` 与 `t` 由 302 的 `Location` 自带，**不是调用方构造**；
- `pageHeader=-1`、`v=2`、`hideHead=0` 是前端壳参数，可直接照抄（C：无对照实验）；
- 直接访问 `mycourse/stu` 而不带 `enc`：200 但只有 **791 B**，正文 `<p>无效的参数</p>`（A，`live/raw/a2_cards.html:14`，两次请求同结果）。

### 4.2 隐藏域清单（A，`live/raw/a3_coursepage.html:166-210`）

| 字段 | 实测值（课程 245917342 / 班级 159524703） | 后续用途 | 证据 |
|---|---|---|---|
| `enc` | `33045658f329007b9bf06896675e4e3b` | 请求 `studentcourse`（实测可用） | :201 |
| `oldenc` | `8f4877e7f0a5ac54af0a33cd5875258b` | **章节页 `studentstudy` 的真实凭证**（见 §6） | :202 |
| `workEnc` | `0e5ea34ec2dc64ea70aed4e0f273f0fe` | 作业列表必需 | :206 |
| `examEnc` | `332629f350e7247b6828dfaab69d252f` | 考试列表（实测仍失败，见 §8.2） | :207 |
| `enc2` | `bcc60727cce70d869ee5efc77d25dea3` | 作业列表可选；考试列表配合项 | :210 |
| `openc` | `a797778c60180bb5a9555847d8ab3275` | 未知（推断：开放课程凭证） | :200 |
| `bbsid` | `0f1d381a4ffea8457e82667e2e6418f1` | 讨论区（论坛）凭证 | :195 |
| `showAIEnc` | `569a1042c42197ca58621c9506246d6e` | AI 助手/知识图谱模块凭证 | :166 |

另有 `id="enc"` 与 `id="oldenc"` **同页共存** 且值不同，这是本报告最关键的一条：
**页面里叫 enc 的字段不止一个，用途不同，不能混用。**

### 4.3 enc 会轮换，workEnc/examEnc/enc2 稳定

同一天、同一课程（245917342 / 159524703）两次取课程主页：

| 字段 | 第一次（`a3_coursepage.html`） | 第二次（`deep_index.json`） | 结论 |
|---|---|---|---|
| `enc` | `33045658f329007b9bf06896675e4e3b` | `7d67fdd4444a3193c8d6ae2d4a655743` | **每次页面加载重新签发** |
| `oldenc` | `8f4877e7f0a5ac54af0a33cd5875258b` | 第二次未抓（deep.py 未解析该字段） | 当次页面取值 |
| `workEnc` | `0e5ea34ec2dc64ea70aed4e0f273f0fe` | `0e5ea34ec2dc64ea70aed4e0f273f0fe` | **课程级稳定** |
| `examEnc` | `332629f350e7247b6828dfaab69d252f` | `332629f350e7247b6828dfaab69d252f` | **课程级稳定** |

工程含义：

- `enc` 必须“当次取、当次用”，**不能硬编码、不能跨会话缓存**；
- `workEnc`/`examEnc`/`enc2` 可按课程缓存，但换账号要重取（它们是课程+人员维度的令牌，推断 C）。

## 5. 章节目录：studentcourse 与 toOld

### 5.1 请求

```http
GET https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/studentcourse
    ?courseid=245917342&clazzid=159524703&cpi=567514089&enc=33045658f329007b9bf06896675e4e3b&ut=s
Cookie: <登录态>
```

实测（A）：

| 课程/班级 | enc | 状态 | 字节 | 章节数 |
|---|---|---|---|---|
| 245917342 / 159524703 | `33045658…`（主页 enc） | 200 | 21378 | 1 |
| 245917342 / 159524703 | `7d67fdd4…`（另一次主页 enc） | 200 | 21378 | 1 |
| 267876145 / 156718205 | 主页 enc | 200 | 292893 | 133 |

两条结论：

1. `studentcourse` 对 `enc` 的校验是“存在即可”，同一课程两个不同 `enc` 都返回同样的 21378 B 正文（页面里不含用户私有差异的部分）；
2. 章节数是服务端渲染量，133 章的课程页接近 300 KB，抓取时要按课程分片落盘（`live/deep_index.json` 即按课程存 `chapter_count` 与 `chapters[]`）。

### 5.2 章节节点与 knowledgeId

章节节点不是 `<a href>`，而是 **`onclick`**（A，`live/raw/a5_studentcourse.html:139`）：

```html
<div class="chapter_item" onclick="toOld('245917342','1050991327','159524703',0)" ...>
```

正则按参数位取：

```python
re.finditer(r"toOld\('(\d+)'\s*,\s*'(\d+)'\s*,\s*'(\d+)'\s*,\s*(\d+)\)", html)
#   group1 = courseid, group2 = knowledgeId, group3 = clazzid, group4 = hidetype
```

- `knowledgeId`（如 `1050991327`）**只能从这一层页面取**，课程主页、activelist、卡片页都没有它；
- 第四个参数 `hidetype`（实测 `0`）会原样拼进后续 URL，实测非 0 取值未对照 → 未取得。

### 5.3 toOld 的 enc 常量（本节最关键）

`toOld` 定义在 `live/raw/a5_studentcourse.html:220-231`（A）：

```javascript
function toOld(courseid, knowledgeId, clazzid, hidetype) {
    var enc = "8f4877e7f0a5ac54af0a33cd5875258b";   // ← 硬编码常量
    var referUrl = mooc1Domain + "/mycourse/studentstudy?chapterId=" + knowledgeId
        + "&courseId=" + courseid + "&clazzid=" + clazzid + "&cpi=" + cpi
        + "&enc=" + enc + "&mooc2=1" + "&hidetype=" + hidetype
        + "&fanyaVersion=" + fanyaVersion;
    ...
}
```

这个常量 **等于课程主页的 `oldenc`**（`8f4877e7f0a5ac54af0a33cd5875258b`，§4.2），
**不等于** 同页的 `enc`（`33045658…`）。也就是说：

> 章节目录页把“进入章节”所需的令牌直接写死在前端 JS 里，
> 而这个令牌来自**上一级课程主页的 `oldenc`**。

工程含义：抓 `studentcourse` 之后必须再回退到主页取 `oldenc`（或从本页 JS 正则抠常量），
否则拿 `enc` 去请求章节页必然被拒（§6.1）。

---

## 6. 章节页与任务点：studentstudy → cards → mArg

### 6.1 studentstudy 的 enc 三对照（A，本会话单变量实验）

```http
GET https://mooc1.chaoxing.com/mycourse/studentstudy
    ?chapterId=1050991327&courseId=245917342&clazzid=159524703&cpi=567514089
    &enc=<见下表>&mooc2=1&hidetype=0
```

| `enc` 取值 | 来源 | 状态 | 字节 | 正文 |
|---|---|---|---|---|
| `33045658f329007b9bf06896675e4e3b` | 主页 `enc` | 200 | 791 | `enc校验失败`（`live/raw/t_study_enc.html`） |
| `7d67fdd4444a3193c8d6ae2d4a655743` | 主页 `enc`（另一时刻） | 200 | 791 | 同上（`live/deep_index.json` 全部 `chapter_tasks` 因此为空） |
| `8f4877e7f0a5ac54af0a33cd5875258b` | 主页 `oldenc` = toOld 常量 | 200 | **151509** | 正常章节页（`live/raw/t_study_oldenc.html`） |
| 同上 + `ut=s` | 追加参数 | 200 | 151512 | 内容一致（+3 B 为参数回显差异） |

这是本报告最重要的一组负对照：**用 `enc` 会“200 + 791 B 的伪成功”**，
状态码层面看不出来，只有比对响应体才知道失败。任何自动化都必须校验响应长度或关键字，不能只看 200。

`live/_deep.py` 正是因为沿用了主页 `enc`，导致 19 门课的 `chapter_tasks` 全为空 —— **工具链错误，不是接口错误**。

### 6.2 章节页结构：iframe → cards

章节页 `studentstudy` 本身是壳，真正的内容在 iframe（A，`live/raw/t_study_oldenc.html:598`）：

```text
/mooc-ans/knowledge/cards?clazzid=<clazzid>&courseid=<courseId>&knowledgeid=<chapterId>
  &num=<num>&ut=s&cpi=567514089&v=2025-0424-1038-4&mooc2=1
  &isMicroCourse=false&editorPreview=0&crossId=<crossid>
```

- 该 URL **由页面 JS 拼装后写入 iframe.src**，因此抓取方需要先渲染或正则取出模板再替换变量（C：本会话以正则还原模板后手工请求，实测 200 成功，见下）；
- `num` 是章节序号（实测 `0`），`crossId` 可空（实测空值 200）；
- `v=2025-0424-1038-4` 是前端资源版本号，照抄即可（C）。

实测（A）：

| 课程/班级 | knowledgeid | 状态 | 字节 | 原始文件 |
|---|---|---|---|---|
| 245917342 / 159524703 | 1050991327 | 200 | 24544 | `live/raw/cards_0.html`（`mArg` 为空） |
| 267876145 / 156718205 | 1261604471 | 200 | 26968 | — |
| 267876145 / 156718205 | 1261604472 | 200 | 26589 | — |

注意第一门课的 cards 页 **`mArg` 是空串**：该章没有可点任务点（或是纯文档章）。任务点解析必须容忍空 `mArg`。

### 6.3 mArg：任务点的唯一容器

cards 页把任务点清单以 **JSON 字面量** 内联在脚本里（A，`live/raw/cards_0.html:283-291`）：

```javascript
mArg = "";
try { mArg = $mArg } catch(e) {}
uParse(".ans-cc", null, mArg);
```

因此解析路径是：**取 `mArg\s*=\s*(\{.*?\})\s*;` 的 JSON 段 → `JSON.parse` → 读 `attachments[]`**。

顶层键（A，实测 1261604472）：`hiddenConfig, isMirror, attachments, coursename, cutUseNewVeision, mooc2, control,
chapterVideoTranslate, defaults, knowledgename, openShowHotMap, isErya, ut`；`attachments` 实测长度为 1。

单个任务点（`attachments[i]`）字段（A）：

| 字段 | 实测值 | 用途 / 说明 |
|---|---|---|
| `property.type` | `vote` | 任务点类型（投票）；同页其他类型未在同章出现 |
| `property.title` | 任务点标题 | 展示用 |
| `property.module` | 模块名 | 决定点击后跳到哪个 controller |
| `property.mid` | `3865794156831567496969608` | 任务点主 ID（**后续请求的核心 ID**） |
| `property._jobid` / `jobid` | `1567496969742739` | 作业/任务流水号 |
| `enc` | `fa9ba0ce7d10f6602345cf06e9e04843` | 该任务点专属 `enc` |
| `jtoken` | `d6c854116f9baf449e9fde5d5aefb955` | 任务点校验令牌 |
| `aid` | `2440398077` | 活动/内容 ID |
| `otherInfo` | `nodeId_1261604472-cpi_567514089` | 节点+cpi 绑定串 |
| `begins` / `ends` | 时间戳 | 任务点开放区间 |
| `mid` | `3865794156831567496969608` | 与 `property.mid` 同名冗余 |

要点：

- 这 6 个 ID（`mid`/`jobid`/`aid`/`enc`/`jtoken`/`otherInfo`）**全部只能从 cards 页的 mArg 里取**，
  课程列表、课程主页、章节目录、activelist 都不含它们（A：已对这四类页面做过字段检索）；
- `enc` 与 `jtoken` 是否一一对应、能否互换 → **未取得**（未做置换实验）；
- mArg 为空即“本章无任务点”，不是解析失败（A：`cards_0.html` 实测）。

---

## 7. activelist：活动流字段与 status 语义

### 7.1 请求

```http
GET https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist
    ?fid=2676&courseId=245917342&classId=159524703&showNotStartedActive=0&_=1796908800000
Referer: https://mobilelearn.chaoxing.com/page/active/index
Cookie: <登录态>
```

响应外壳（A）：`{"result":1,"msg":...,"data":{...},"errorMsg":...}`；
`data` = `{ ext: {...}, readingDuration: <num>, activeList: [...] }`，其中
`ext._from_ = "245917342_159524703_466941384_8f4877e7f0a5ac54af0a33cd5875258b"`
（= courseid_classid_uid_**oldenc**，与服务端认定为“该用户在该班的凭证”一致，A）。

### 7.2 活动字段

| 字段 | 含义（A 观测 + C 推断） |
|---|---|
| `id` | 活动 ID（如 `7000179669668`）；**签到等后续接口的 activeId** |
| `nameOne` | 活动主名（如 `手势签到`） |
| `nameTwo` / `nameFour` | 副名 / 时间展示串（如 `"11-10 19:13"`） |
| `activeType` | 活动类型码，实测出现 `2,4,5,11,42`（见 §7.3） |
| `status` | 活动状态，**实测 19 门课全部为 2**（见 §7.4） |
| `startTime` / `endTime` | 毫秒时间戳 |
| `attendNum` | 已参与人数（配合班级人数显示为 `0/23`） |
| `releaseNum` | 发放范围/份数 |
| `otherId` / `groupId` | 关联对象 / 分组 |
| `source` / `type` / `isLook` / `userStatus` | 来源、子类型、是否已读、本人参与状态 |
| `logo` / `flagLogo` | 图标资源名 |

### 7.3 activeType 分布（A，实测样本）

| 课程/班级 | 活动总数 | activeType 计数 |
|---|---|---|
| 266911718 / 154758994 | 13 | `2:7, 5:1, 11:5` |
| 266766589 / 153815882 | 59 | `2:8, 4:4, 5:2, 11:12, 42:33` |
| 空课程 | 0 | 响应仅 166 B |

类型码到业务名的映射 **未取得**（无服务端字典、无前端映射表对照）；本报告只记录码值分布，不猜名字。

### 7.4 status 语义

- 实测 19 门课的 `activeList` 中 `status` 全部为 `2`，**没有一条非 2**（`live/auth_index.json` 全量统计，A）；
- 结合 `endTime` 全部早于抓取时刻，可判定 `2 = 已结束`（C：由“全为 2 且全部已过期”反推，未取到进行中样本）；
- 因此“是否有正在进行的签到”**不能**靠 `status` 判断，需用 `startTime <= now <= endTime` 或走 `showNotStartedActive=1`（后者本会话未跑 → 未取得）。

### 7.5 参数与鉴权对照（A）

| 变体 | 结果 |
|---|---|
| 带 `fid` + Cookie | 200，完整 JSON（每门课 166 B ~ 若干 KB） |
| 去掉 `fid` | 200，62 B，`{"result":0,...,"errorMsg":"param is null"}` |
| `fid=0` | 200，556 B（与 `fid=2676` 结果相同，说明该字段在本接口近似可选但空值触发分支） |
| 无 Cookie | 302 → `passport2/login?newversion=true&refer=...` |

### 7.6 邻近接口

| 接口 | 登录态实测 | 未登录实测 |
|---|---|---|
| `GET mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId=1` | 200，56 B，`{"result":0,"msg":null,"data":null,"errorMsg":"no data"}` | 200，56 B，`errorMsg:"请登录后再试"` |
| `GET pan-yz.chaoxing.com/api/token/uservalid` | 200，59 B，`{"result":true,"_token":"d336d7f0bcffdfeffe7e2ee3a2275c23"}`（`Content-Type: text/html` 但体是 JSON） | 200，`{"code":-4,"msg":"您没有权限","newCode":200007,"result":false}` |

`getPPTActiveInfo` 的差别只体现在 `errorMsg` 文案上，**两者 `result` 都是 0**：
不能把 `result:0` 当鉴权失败信号，必须看 `errorMsg`。这一点与既有报告 `03-public-protocols.md:256` 的记录一致（B）。

---

## 8. 作业、考试、签到：enc 依赖与失败面

### 8.1 作业列表：workEnc 是硬门槛

```http
GET https://mooc1.chaoxing.com/mooc2/work/list
    ?courseId=245917342&classId=159524703&cpi=567514089&ut=s
    &enc=0e5ea34ec2dc64ea70aed4e0f273f0fe&enc2=bcc60727cce70d869ee5efc77d25dea3
```

单变量对照（A，`live/_work.py` + `live/raw/*`）：

| 携带参数 | 状态 | 字节 | 正文 |
|---|---|---|---|
| `enc=workEnc` + `enc2` | 200 | 9035 | 正常“作业列表”页 |
| 仅 `enc=workEnc` | 200 | 9035 | 同上（`enc2` 非必需） |
| 仅 `enc2` | 200 | 1167 | `无权限的操作！`（`live/raw/a2_worklist.html:31`） |
| 都不带 | 200 | 1167 | 同上 |

结论：**作业列表 = `workEnc` 单点门槛**；`enc2` 不带也行，带了也不加分。仍然是“200 + 短页”的伪成功形态。

### 8.2 作业条目与二级入口

作业条目里的跳转 URL 直接带好了下游全部参数（A，`live/raw/a4_worklist_get.html:112`）：

```text
https://mooc1.chaoxing.com/mooc-ans/mooc2/work/task
  ?courseId=245917342&classId=159524703&cpi=567514089
  &workId=58281375&answerId=55578823&enc=524d3d8ab441117777b43b94f50ed5d1
```

- `workId` / `answerId` / `enc`（**条目专属，长度 32 hex，与 workEnc 不同**）只能从列表页取；
- 页内还存在 `stat2-ans.chaoxing.com/study-knowledge/ans?...&relationId=58281375&type=2` 形式的统计入口，
  `relationId` 与 `workId` 同值（A 观测，是否恒等未验证 → 未取得）；
- `work/task` 本身的抓取 **本会话未跑**（只取到列表页），响应结构与字段 → 未取得。

### 8.3 考试列表：三种组合全部失败

| 组合 | 状态 | 字节 | 正文 |
|---|---|---|---|
| `mooc1.chaoxing.com/mooc2/exam/exam-list?courseId&classId&cpi&ut=s` | 200 | 1170 | `<p>参数传递不正确！</p>` |
| `exam-ans.chaoxing.com/mooc2/exam/exam-list?...&enc=examEnc` | 200 | 1170 | 同上 |
| 上者 + `enc2` | 200 | 1170 | 同上 |

（A：`live/raw/a2_examlist.html:31`、`a4_examlist.html:31`、`a4_examlist2.html:31`）

宿主域名、`enc=examEnc`、`enc2` 三个变量都试过仍报“参数传递不正确”，说明还缺 **第四类参数**
（可能是 `examId`/`relationId`/`type` 之类的条目级参数，或需要先从考试入口页取列表令牌）。
**正确参数组合：未取得。**

### 8.4 讨论区与数据接口

| 端点 | 状态 | 结果 |
|---|---|---|
| `topic-list`（讨论） | 404 | 770 B（`live/raw/a2_topiclist.html`） |
| `studydata/.../coursedata/data/gets?courseId&clazzId` | 200 | 30 B，`{"result":false,"msg":"error"}` |

讨论区凭证 `bbsid`（§4.2）已从主页取到，但对应 controller 路径 **未取得**（`topic-list` 404 说明猜的路径不存在）。

### 8.5 签到页：认证态仍 500

| 请求 | 状态 | 字节 | 说明 |
|---|---|---|---|
| `GET /widget/sign/pcSignController/pcSignIn?activeId=1` | 500 | 224 | `tengine` 错误页（`live/raw/a2_signpage.html`） |
| `GET ...?activeId=7000187673674&courseId=266911718&classId=154758994&fid=2676` | 500 | 224 | 用真实 activeId 仍 500 |
| `stuSignajax`（未登录） | 200 | 27 | `请先登录再进行签到`（B：`08-signin-deep.md:240`；本会话 `a2_signajax.html` 复现） |

关键点：`activeId=1` 与真实 `activeId` **都是 500 tengine**，说明失败原因不是“活动不存在”，
而是**该 controller 需要额外的 refer 链或已被下线**。既有报告记录 10 条 `activeId` 反查路径全部 500（B：`08-signin-deep.md:211`），
与本会话结果一致。**正确签到入口：未取得。**

## 9. 错误语义表（状态码不等于结果）

| 端点 | 触发条件 | 状态 | 体积 | 正文/JSON | 判读 |
|---|---|---|---|---|---|
| `mycourse/stu` | 缺 `enc` | 200 | 791 B | `<p>无效的参数</p>` | 参数缺失（非鉴权失败） |
| `studentstudy` | `enc` 用主页 `enc` | 200 | 791 B | `enc校验失败` | **令牌类型错**（应用 `oldenc`） |
| `studentstudy` | `enc` 用 `oldenc` | 200 | ~151 KB | 正常页面 | 正确 |
| `mooc2/work/list` | 无 `enc` / 仅 `enc2` | 200 | 1167 B | `无权限的操作！` | 缺 `workEnc` |
| `mooc2/work/list` | `enc=workEnc` | 200 | 9035 B | 作业列表 | 正确 |
| `exam-list`（三种组合） | 参数不全 | 200 | 1170 B | `<p>参数传递不正确！</p>` | 缺条目级参数（未知） |
| `activelist` | 无 `fid` | 200 | 62 B | `errorMsg:"param is null"` | 参数缺失 |
| `activelist` | 无 Cookie | 302 | — | `Location: passport2/login...` | 未登录 |
| `getPPTActiveInfo` | 未登录 | 200 | 56 B | `errorMsg:"请登录后再试"` | 未登录，但 `result` 仍 0 |
| `getPPTActiveInfo` | 已登录 + 无效 `activeId` | 200 | 56 B | `errorMsg:"no data"` | 活动不存在 |
| `pan token` | 未登录 | 200 | — | `code:-4, newCode:200007, "您没有权限"` | 未登录 |
| `pcSignIn` | 任意 `activeId`（含真实值） | **500** | 224 B | `tengine` 错误页 | 入口不可用/缺 refer |
| `i.chaoxing.com/base` | 未登录 | 302 | — | `passport2/login?fid=12` | 未登录 |
| `topic-list` | 路径不存在 | **404** | 770 B | 框架 404 | 路径错误 |
| `studydata/.../gets` | 参数不足 | 200 | 30 B | `{"result":false,"msg":"error"}` | 通用失败 |

三条工程规则（全部由上表推出）：

1. **不要用 HTTP 状态码判成功**：本表里 12 条有 10 条是 200；
2. **不要用 `result` 判鉴权**：`getPPTActiveInfo` 未登录与“无数据”都是 `result:0`，差别只在 `errorMsg`；
3. **体积是最稳的判据**：791 / 1167 / 1170 / 62 / 56 / 30 这几个基线长度，只要响应体小于对应阈值，即可判失败。

---

## 10. 参数溯源：哪些必须从上一级抓，哪些可以自造

### 10.1 三级链路总表

| 层级 | 端点 | 必需参数 | 来源 | 可否自造 |
|---|---|---|---|---|
| L0 会话 | 全站 | `JSESSIONID`, `route`, `fid`, `_uid`, `_d`, `vc3` | 扫码登录落盘 | 否 |
| L1 课程列表 | `mooc2-ans/.../courselistdata` | `courseType=1&courseFolderId=0&query=&superstarClass=0` | 固定表单 | **是**（常量） |
| L1→三元组 | 同上响应 | `courseid`, `clazzid`, `cpi` | `a[href*=stucoursemiddle]` | 否 |
| L2 课程主页 | `mycourse/stu` | `courseid/clazzid/cpi` + `enc`, `t` | 302 Location | 否（`enc`/`t` 服务端签发） |
| L2→隐藏域 | 同上响应 | `enc`, `oldenc`, `workEnc`, `examEnc`, `enc2`, `openc`, `bbsid`, `showAIEnc` | 页面 `<input type=hidden>` | 否 |
| L3 章节目录 | `studentcourse` | `courseid/clazzid/cpi` + `enc`（+ `ut=s`） | L2 `enc` | 否 |
| L3→章节节点 | 同上响应 | `knowledgeId`（+ `hidetype`） | `onclick="toOld(...)"` | 否 |
| L4 章节页 | `studentstudy` | `chapterId=knowledgeId` + `enc=oldenc` | L3 节点 + L2 `oldenc`（= toOld 常量） | 否 |
| L5 卡片页 | `knowledge/cards` | `clazzid/courseid/knowledgeid/num/ut/cpi/v/mooc2/isMicroCourse/editorPreview/crossId` | iframe 模板（L4 页面 JS） | 部分（`num`/`crossId` 可填默认，C） |
| L6 任务点 | `mArg.attachments[]` | `mid`, `jobid`, `aid`, `enc`, `jtoken`, `otherInfo`, `property.module/type` | L5 内联 JSON | 否 |
| 旁支 活动 | `activelist` | `fid`, `courseId`, `classId`, `showNotStartedActive=0`, `_=ms` | Cookie + L1 三元组 | `_=ms` 可自造 |
| 旁支 作业 | `mooc2/work/list` | `courseId/classId/cpi/ut=s/enc=workEnc[,enc2]` | L2 隐藏域 | 否 |
| 旁支 作业条目 | `mooc-ans/mooc2/work/task` | `courseId/classId/cpi/workId/answerId/enc` | 作业列表页 `data` 属性 | 否 |
| 旁支 考试 | `exam-list` | 至少 `enc=examEnc`（仍不足） | L2 隐藏域 | 未取得 |
| 旁支 签到 | `pcSignIn` | `activeId`（+ refer） | L7 `activelist.id` | 否 |

### 10.2 四条不可自造的“令牌类型”结论

1. **`enc` 与 `oldenc` 是两个东西**：`enc` 给 `studentcourse`，`oldenc` 给 `studentstudy`；
   同页共存、值不同，混用即 791 B 伪成功（§6.1，A 级三对照）。
2. **`enc` 每次页面加载重签，`workEnc`/`examEnc`/`enc2` 课程级稳定**（§4.3，A 级同日两次对照）：
   前者不可缓存，后者可缓存但换账号需重取（C）。
3. **任务点令牌三件套（`enc`/`jtoken`/`otherInfo`）不出现在任何上级页面**，只有 cards 的 mArg 有（§6.3）。
4. **`workEnc` 是列表的单点门槛，`enc2` 是冗余项**（§8.1，A 级四组合对照）。

### 10.3 activelist 的 `_from_` 是自检锚点

`data.ext._from_ = "<courseid>_<classid>_<uid>_<oldenc>"`，服务端会把“它认为的 oldenc”回显在这里。
抓取方可以拿它与主页 `oldenc` 对比：一致 → 会话与课程绑定正常；不一致 → 页面来自别的会话或已过期（C：本会话实测一致）。

---

## 11. 未取得清单（如实标注）

| # | 未取得项 | 现状 |
|---|---|---|
| 1 | `getauthstatus/v2` 成功态样本 | 状态文件最后覆盖成 `phase=polling`，`phase=success` 快照未留存；登录成功以 Cookie 可用为准 |
| 2 | 单键剔除实验（逐个删 `vc3`/`route`/`uf` 看谁先 302） | 只做了“整包无 Cookie”对照；“缺 `vc3`”为 B 级既有记录 |
| 3 | `openc` / `bbsid` / `showAIEnc` / `jrose` 的真实用途 | 只取到值，未找到对应 controller |
| 4 | `exchange`/`refreshQRCode` 实际触发路径 | 代码里有分支，本会话二维码未过期，未跑 |
| 5 | 考试列表的正确参数组合 | 三种组合全 1170 B “参数传递不正确！” |
| 6 | 讨论区（`bbsid`）入口路径 | 猜测的 `topic-list` 404 |
| 7 | 签到正确入口（`pcSignIn` 变体、`stuSignajax` 参数、`activeId` 反查） | 认证态一律 500 tengine；未登录 200 27 B |
| 8 | `work/task` 详情页结构与字段 | 只取到列表页，详情页未抓 |
| 9 | `activeType` 码到业务名的映射 | 只统计码值分布（2/4/5/11/42），无字典 |
| 10 | 进行中的活动（非 `status=2`）样本 | 19 门课全为 2；`showNotStartedActive=1` 未跑 |
| 11 | `enc` 与 `jtoken` 是否可互换 | 未做置换实验 |
| 12 | `enc` 轮换周期（按请求/按分钟/按会话） | 只知“同日两次不同”，无法定周期 |
| 13 | `hidetype` 非 0 取值的行为 | 实测只有 `0` |
| 14 | `num`/`crossId` 省略后的行为 | 只有“照抄可用”的记录 |
| 15 | 19 门课 `chapter_tasks` 全空 | 属工具链错误（用了 `enc` 而非 `oldenc`），需按 §6.1 重跑；本次未重跑 |

---

## 12. 复现步骤

### 12.1 登录（无 GUI）

```bash
python3 docs/chaoxing-research/live/_qrlogin.py     # 输出 live/qrcode_login.png 与 live/cookie.txt
```

脚本要点（`live/_qrlogin.py`）：

1. 取登录页 → 正则 `<input[^>]+id=["'](uuid|enc)["'][^>]*value=["']([^"']+)`
2. `GET /createqr?uuid=&fid=-1` 落 PNG；
3. 循环 `POST /getauthstatus/v2`（`enc&uuid&doubleFactorLogin=0&forbidotherlogin=0`），按 `type` 分派；
4. 成功后 `GET i.chaoxing.com/base`，`final_url` 不含 `passport2` 才算通过；
5. 摊平写 `cookie.txt` + Netscape 写 `cookies_netscape.txt`。

### 12.2 课程→章节→任务点（按本报告修正后的最短路径）

```text
1) POST courselistdata                      → 正则 stucoursemiddle 取三元组（courseid, clazzid, cpi）
2) GET  stucoursemiddle（不跟随跳转）        → 从 Location 取 enc、t
3) GET  mycourse/stu?...&enc=&t=&v=2         → 抽 8 个隐藏域（重点 oldenc、workEnc）
4) GET  studentcourse?...&enc=<L2.enc>&ut=s  → 正则 toOld 取 knowledgeId
5) GET  studentstudy?chapterId=&courseId=&clazzid=&cpi=&enc=<L2.oldenc>&mooc2=1&hidetype=0
                                             → 校验响应 > 10 KB（否则 enc 类型错）
6) 正则取 iframe src 模板 → GET knowledge/cards → 抽 mArg JSON
7) mArg.attachments[]                        → mid/jobid/aid/enc/jtoken/otherInfo
```

关键判据：第 5 步响应 **≤ 1 KB 即失败**（791 B），不要继续往下走。

### 12.3 旁支

```text
activelist: GET mobilelearn.../activelist?fid=<fid>&courseId&classId&showNotStartedActive=0&_=<ms>
作业列表:   GET mooc1.../mooc2/work/list?courseId&classId&cpi&ut=s&enc=<workEnc>&enc2=<enc2>
作业条目:   GET 列表页 data 属性里的 work/task?workId&answerId&enc
云盘令牌:   GET pan-yz.../api/token/uservalid  （看 result:true 与 _token 是否 32 hex）
```

---

## 13. 链路一图流

```text
[扫码登录 passport2]
   login → uuid/enc → createqr(PNG) → poll getauthstatus/v2(type 3/4/6/2/7)
        └─ status=true → GET i.chaoxing.com/base → final_url 无 passport2
                              └─ cookie.txt: JSESSIONID / route / fid / _uid / _d / vc3 / ...

[Cookie]
   ├─ POST mooc2-ans/.../courselistdata (51242 B)
   │     └─ a[href*=stucoursemiddle] → (courseid, clazzid, cpi) × 19
   │
   ├─ GET mooc1/visit/stucoursemiddle --302--> mooc2-ans/mycourse/stu (153275 B)
   │     ├─ enc        ──► studentcourse (21378 / 292893 B) ──► toOld → knowledgeId
   │     ├─ oldenc     ──► studentstudy (151509 B, 用 enc 则 791 B) ──► iframe cards
   │     │                                                   └─ mArg.attachments[] (mid/jobid/aid/enc/jtoken)
   │     ├─ workEnc    ──► mooc2/work/list (9035 B) ──► work/task?workId&answerId&enc
   │     ├─ examEnc    ──► exam-list (1170 B ✗ 参数传递不正确)
   │     ├─ enc2       ──► 冗余（单带时 1167 B ✗）
   │     ├─ bbsid      ──► 讨论区（路径未取得）
   │     └─ openc/showAIEnc ──► 用途未取得
   │
   ├─ GET mobilelearn/.../activelist?fid=&courseId=&classId= (status 全 2)
   │     ├─ id(activeId) ──► getPPTActiveInfo (result:0/"no data")
   │     └─ id(activeId) ──► pcSignIn (500 tengine ✗)
   │
   └─ GET pan-yz/api/token/uservalid ──► {"result":true,"_token":"<32hex>"}
```

---

## 附录 A：本会话 cookie.txt 的 20 个键（按字母序）

`_d`、`_uid`、`cx_p_token`、`DSSTASH_LOG`、`fid`、`JSESSIONID`、`jrose`、`p_auth_token`、`roleEnc`、`route`、
`siteRole`、`source`、`spaceFid`、`spaceFidEnc`、`spaceRoleId`、`space_version`、`uf`、`UID`、`vc3`、`xxtenc`。

## 附录 B：证据文件对照

| 结论 | 证据 |
|---|---|
| 课程三元组只来自 `<a href>` | `live/auth_index.json:1-8`、`live/_auth_crawl.py:47-53` |
| 302 链与 `enc`/`t` 服务端签发 | `live/deep_index.json:5-7`、`live/raw/a3_coursepage.html` |
| 8 个隐藏域 | `live/raw/a3_coursepage.html:166-210` |
| `enc` 重签、`workEnc`/`examEnc` 稳定 | `live/raw/a3_coursepage.html` vs `live/deep_index.json` |
| `toOld` 与 `oldenc` 常量 | `live/raw/a5_studentcourse.html:139,220-231` |
| `studentstudy` 三对照 | `live/raw/t_study_enc.html`（791 B）、`live/raw/t_study_oldenc.html`（151509 B） |
| iframe cards 模板 | `live/raw/t_study_oldenc.html:598` |
| mArg 与任务点字段 | `live/raw/cards_0.html:283-291` 及 1261604472 卡页 |
| 作业 enc 门槛 | `live/raw/a4_worklist_get.html:112`、`live/raw/a2_worklist.html:31` |
| 考试三种组合失败 | `live/raw/a2_examlist.html:31`、`a4_examlist.html:31`、`a4_examlist2.html:31` |
| 签到 500 | `live/raw/a2_signpage.html`（224 B） |
| activelist 字段与 status | `live/auth_index.json` 全量 |
| 二维码/状态机 | `live/_qrlogin.py`、`live/qr_state.json` |

> 报告结束。所有 A 级结论均可在 `docs/chaoxing-research/live/` 下按上表复现；B 级结论出处见各行标注；C 级为推断，已在表内标“推断/C”。

