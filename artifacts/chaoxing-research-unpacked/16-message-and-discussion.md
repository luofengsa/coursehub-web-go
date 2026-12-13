# 16 · 消息 / 通知 / 讨论 / 答疑 / 班级活动 接口实测

> 本文所有结论均来自 **带 Cookie 的实测**（账号 fid=2676 / _uid=<REDACTED_UID> / UID=<REDACTED_UID>），
> 响应原文逐字保存在 `docs/chaoxing-research/live/raw/`，脚本在 `docs/chaoxing-research/live/_msg_probe*.py`。
> 标注「实测」的行都可复现；标注「代码证据」的行来自前端 JS 反查，未产生写入流量。

---

## 0. 域-职责-鉴权总览

| 域 | 职责 | 鉴权要素（实测必需） | 实测状态 |
|---|---|---|---|
| `notice.chaoxing.com` | 收件箱 / 通知列表 / 通知详情 / 通知回复 / 点赞 / 文件夹 / 红点 | Cookie（JSESSIONID + _uid + fid）+ `Referer: https://notice.chaoxing.com/pc/notice/myNotice` | ✅ 全通 |
| `i.chaoxing.com` | 个人空间外壳（左侧菜单「消息 / 收件箱」）、未读红点数 | 同上 Cookie，Referer=`https://i.chaoxing.com/base` | ✅ 部分通 |
| `fe.chaoxing.com` | 消息中心前端 SPA（`/front/webim/index.html?s=<票据>`） | Cookie + URL 参数 `s`（会话票据，非加密串） | ✅ 页面通 / ❌ 配置接口 404 |
| `im.chaoxing.com` | 环信（Easemob）REST 代理，消息落库在此 | `Authorization: Bearer <userToken>`，路径含 org/app | ⚠️ 仅形态确证，未取到 org/app |
| `contactsyd.chaoxing.com` | 通讯录（IM 选人） | Cookie | ⚠️ 仅从前端常量确证 |
| `groupweb.chaoxing.com` | 讨论区 / 话题 / 回复 / 标签 / 章节讨论 / 回收站 | Cookie + `Referer: .../course/topic/topicList?...&ut=s` | ✅ 全通（数据为空） |
| `mobilelearn.chaoxing.com` | 班级活动（签到 / 抢答 / 投票…） | Cookie + `fid` + `Referer: https://mobilelearn.chaoxing.com/page/active/index` | ✅ 有真实数据 |

统一请求头（下面所有实测都带）：

```http
User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
X-Requested-With: XMLHttpRequest
Referer: <见各接口>
Cookie: fid=2676; _uid=<REDACTED_UID>; UID=<REDACTED_UID>; vc3=...; uf=...; JSESSIONID=<REDACTED_SESSION>
```

> 注意：**Referer 缺失或指向错误域时，notice/groupweb 一律返回登录页或「非法请求」**，这是这两个域最常见的失败原因。

---

## 1. 通知域（notice.chaoxing.com）

### 1.1 通知列表

```http
POST https://notice.chaoxing.com/pc/notice/getNoticeList
Content-Type: application/x-www-form-urlencoded
Referer: https://notice.chaoxing.com/pc/notice/myNotice

type=2&notice_type=&lastValue=&sort=1&pageSize=20
```

**实测**（`raw/notice_list_type3.json`，与 `type=2`、`type=4`、`type=5` 返回完全一致，67531 B）：

| 观测 | 值 |
|---|---|
| HTTP | 200 |
| 体积 | 67,531 B |
| 条数 | 20（`notices.list`） |
| 分页游标 | `notices.lastGetId = 13166CA6A2090F174227165B365A220B`，`notices.lastPage = 0` |
| 顶层键 | `notices`, `folders`, `status` |

**参数表**（来自 `raw/js_notice_13.js` = `/res/pc/template/notice/notice.util.js:4774`，代码证据）：

| 参数 | 含义 | 实测取值 |
|---|---|---|
| `type` | 信箱：`1`=我发出的 / `2`=我收到的 | 2 → 有数据；1 → `{"folders":[],"status":true}`（发件箱为空） |
| `notice_type` | 通知类型过滤；传 `1` 时实测报 `{"msg":"参数错误..","status":false}` | 留空 |
| `lastValue` | 翻页游标（上一页最后一条的 `insertTime` 或 `lastGetId`） | 留空 |
| `sort` | 排序，`1`=按时间倒序 | 1 |
| `folderUUID` | 只查某文件夹 | 留空 |
| `kw` | 标题/正文关键字 | 留空 |
| `startTime`/`endTime` | 时间区间 | 留空 |
| `tag` | 标签过滤（列表里形如 `courseId266910213`） | 留空 |
| `fidsCode` | 单位编码（多单位账号） | 留空 |
| `gKw`/`gName` | 分组关键字 / 分组名 | 留空 |
| `year` | 年度归档 | 留空 |
| `queryFolderNoticePrevYear` | 是否跨年查文件夹 | 留空 |
| `filterSenderPuids`/`filterTags` | 发件人、标签白名单（数组形式） | 留空 |

**`notices.list[]` 字段（实测 keys 全集，46 个）**：

`attachment, clickPraise, collect, completeTime, content, count_all, count_read, createrId, createrName, createrPuid, extendParam, grayReadTag, idCode, insertTime, isRtf, isread, logo, personStatus, receiverArray, recycle, redDot, reqSendParams, rtf_content, s_praisecount, sendDuration, sendTag, sendTime, send_sign, showPraise, source, sourceType, status, tag, title, toNames, toclazzs, top, uuid`

关键字段实测值：

| 字段 | 实测值 | 说明 |
|---|---|---|
| `idCode` | `4BB1DFC41E3DE10BC69ADA2FB71E444E` | 32 位 hex，**详情页与详情接口的合法主键之一** |
| `uuid` | `$CACG$443f4624-fbd7-40f6-a6df-c07a2d67b73e` | 带 `$CACG$` 前缀，作 URL 段时必须整体 URL 编码 |
| `insertTime` | `1796869519000` | 毫秒时间戳 |
| `sendTime` / `completeTime` | `2026-12-10 10:25:19` | 字符串时间 |
| `sourceType` | 20 条里 `14`=19 条、`0`=1 条 | 14=作业/考试提醒，0=系统通知（"课程学习行为异常通知"） |
| `source` | `2` | 来源端（2=PC/消息中心） |
| `tag` | `courseId266910213` | 课程维度标签，`courseId`+课程号；系统通知为 `null` |
| `isread` | 1 | 已读标记 |
| `count_read` / `count_all` | 1 / 1 | 已读人数 / 总人数 |
| `createrName` | `学习通知`（19 条）/ `王慧霞`（1 条） | 发件人展示名 |
| `top` | 0 | 是否置顶 |
| `isRtf` + `rtf_content` | 1 + HTML | 富文本通知，正文同时在 `content`（纯文本）与 `rtf_content`（HTML）各存一份 |

### 1.2 通知详情

```http
GET https://notice.chaoxing.com/pc/notice/{idCode 或 uuid}/getNoticeDetail?sendTag=0
Referer: https://notice.chaoxing.com/pc/notice/{idCode}/detail
```

**实测**（`raw/notice_detail_json.json` 用 idCode，`raw/notice_detail_json_uuid.json` 用 uuid）：

| 观测 | 值 |
|---|---|
| HTTP | 200，`application/json;charset=utf-8` |
| 体积 | 4,157 B（两种主键返回**逐字节一致**） |
| 顶层 | `{"msg":{...},"status":true}` |
| uuid 主键写法 | `/pc/notice/%24CACG%24 443f4624-.../getNoticeDetail`（`$CACG$` → `%24CACG%24`，不编码会 404） |
| `sendTag` | `0`/`1` 正常（内容一致）；`2` 返回 `{"msg":"参数错误!","status":false}` |

**`msg` 字段表（实测 47 个键）**：

| 字段 | 实测值 | 说明 |
|---|---|---|
| `idCode` / `uuid` | 同上 | 双主键 |
| `title` | `作业:《Python程序设计》求一个数的二进制表示中1的位数（至少两种方法）` | 标题 |
| `content` | `课程名称：Python程序设计\r作业名称：...\r开始时间：...` | 纯文本正文（`\r` 换行） |
| `rtf_content` | 富文本 HTML，含 `<div class="editor-iframe">` 内嵌卡片 | 富文本正文 |
| `sourceType` / `source` | 14 / 2 | 与列表一致 |
| `status` | 0 | 通知状态（0=正常，撤回后变化） |
| `isread` / `count_read` / `otherReadCount` | 1 / 1 / 0 | 已读与统计 |
| `createrName` / `createrId` / `createrPuid` / `createrPic` | `学习通知` / 115013135 / - / 头像 URL | 发件人 |
| `toNames` / `toCcNames` / `toclazzs` | `[]` / `[]` / - | 收件人 / 抄送 / 班级列表（范围通知为空数组） |
| `receiverArray` | - | 明细收件人（大范围通知不下发） |
| `sendTime` / `insertTime` / `ftime` | `2026-12-10 10:25:19` / 1796869519000 / 格式化串 | 时间三件套 |
| `isRtf` | 1 | 是否富文本 |
| `attachment` | **JSON 字符串**，见下 | 附件卡片（作业/考试跳转） |
| `extendParam` | 见下 | 扩展参数（可见范围、读回执、业务参数） |
| `showPraise` / `clickPraise` / `isPraise` / `s_praisecount` | true / true / - / `""` | 点赞开关与计数 |
| `allowComments` / `letterMode` | - / - | 是否允许评论 / 站内信模式 |
| `grayReadTag` / `personStatus` / `isSafeMode` | false / 0 / false | 灰度已读标签、个人状态、安全模式 |
| `top` / `recycle` / `tag` / `collect` / `shareUrl` / `shareLog` | 0 / - / `courseId266910213` / - / - / - | 置顶、回收站、标签、收藏、分享 |
| `reqSendParams` / `infoCardEnc` / `logo` / `sendDuration` / `send_sign` / `isReceive` | - | 发送参数、信息卡（可加密）、图标、发送耗时、签名、是否接收 |

`extendParam`（实测）：

```json
{
  "funNotice": 0,
  "visible": 0,
  "cparams": "{\"rawType\":3,\"funConfig\":{\"funTag\":3,\"content\":{\"courseType\":0,\"courseName\":\"Python程序设计\",\"startTime\":\"1796869505000\",\"endTime\":\"1797560715000\",\"title\":\"...\",\"courseId\":266910213,\"key\":\"59396205-154195197\"}}}",
  "includeFids": "2676",
  "showRead": 1,
  "showReceiver": 1
}
```

- `includeFids`：可见单位（这里是 2676，与 Cookie 的 fid 同源）
- `showRead`/`showReceiver`：是否显示已读回执 / 收件人明细
- `cparams`：**二次 JSON 字符串**，业务载荷（此处是作业提醒：`examOrWork`、`courseId`、`clazzId`）

`attachment`（同样是 **JSON 字符串**，实测）：

```json
[{"attachmentType":25,
  "att_web":{"examOrWorkId":59396205,"examOrWork":"work","clazzId":154195197,
             "title":"求一个数的二进制表示中1的位数（至少两种方法）",
             "courseId":266910213,"content":"12-10 10:25",
             "url":"https://mooc1-api.chaoxing.com/examApi/intoexamorwork?taskrefId=59396205&courseId=266910213&classId=154195197&workOrExam=work&enc=a654fce5f24f037c1e60252c2044bcab"},
  "examOrTextId":59396205,"cid":"292d71ce-12f0-4c02-b4e2-595f13072751"}]
```

> 解析要点：`attachment` 与 `extendParam.cparams` 都是**字符串化 JSON**，要先 `json.loads` 一次再取字段；`att_web.url` 可直接打开对应作业/考试页（enc 为该业务的准入签名）。

### 1.3 通知回复（评论）

```http
GET https://notice.chaoxing.com/pc/notice/{idCode}/getNoticeReplays?page=1&pageSize=20
```

**实测**（`raw/notice_getNoticeReplays.json`，200 / 129 B）：

```json
{"datas":[],"ph":{"lastPage":1,"needCount":false,"maxPageSize":1000,"pageSize":10,"offsetField":"id","sortType":1},"status":true}
```

- `datas[]`：回复列表（空即无评论）
- `ph`：分页对象，`offsetField` 指明游标字段（这里是 `id`），`sortType` 1=正序
- 写入接口 `POST /pc/notice/{id}/addReplys`（代码证据，未执行写入）

### 1.4 通知点赞列表

```http
GET https://notice.chaoxing.com/pc/notice/{idCode}/getNoticePraises
```

**实测**（`raw/notice_getNoticePraises.json`，200 / 166 B）：

```json
{"s_praisecount":"0","ph":{"lastPage":1,"needCount":true,"count":0,"maxPageSize":1000,"pageSize":20,"offsetField":"id","sortType":2},
 "page":2,"list":[],"status":true}
```

- `s_praisecount`：点赞总数（字符串）
- `list[]`：点赞人列表；`ph.count` 为总数（`needCount:true` 时返回）
- `sortType` 2=倒序

### 1.5 文件夹 / 红点 / 未读数

| 接口 | 方法 | 实测结果 | 说明 |
|---|---|---|---|
| `/pc/notice/getNoticeFolders` | GET | 200，`{"msg":[],"status":true}`（24 B） | 通知文件夹（自定义分组），空数组 |
| `/pc/notice/checkNoticeRedDot` | GET | 200，`{"msg":"没有未读消息","status":false}` | 收件箱红点 |
| `/pc/notice/clearNoticeRedDot` | GET | 代码证据 | 清红点（写） |
| `/pc/notice/setNoticeUnread` | GET | 代码证据 | 标记未读（写） |
| `i.chaoxing.com/base/getNoticeCount` | GET | 200，`{"status":true,"msg":false}`（27 B） | 个人空间「收件箱」角标；`msg` 为未读数，`false`=0 |
| `/pc/notice/getListByFoldIdAndNoticeId` | GET | 空参 → `{"msg":"参数不能为空!","status":false}` | 按文件夹+通知取上下文 |

### 1.6 其余通知接口（代码证据，`notice.util.js` / `notice_detailRtf.util.js`）

| 路径 | 作用 | 备注 |
|---|---|---|
| `/pc/notice/{id}/recallNotice` | 撤回通知 | 仅发件人，写 |
| `/pc/notice/{id}/topNotice` | 置顶 | 写 |
| `/pc/notice/delNoitce?noticeIds={id}&sendTag=` | 删除（注意官方拼写 Noitce） | 写 |
| `/pc/notice/moveNoticeToFolder` | 移动到文件夹 | 写 |
| `/pc/collect/notice/{id}/collectNotice?collect=` | 收藏/取消 | 写 |
| `/pc/notice/{id}/exportNoticePerson` | 导出已读/未读名单 | 实测 200 但 `{"msg":"用户信息异常!","status":false}`，需更高权限 |
| `/pc/notice/richtextNotice?type=reply\|replyAll\|share\|edit&sourceType=&noticeId=` | 富文本回复/转发/编辑页 | 页面路由 |
| `/pc/recycle/notice/resNoticeRecycle` / `delNoticeRecycle` | 回收站恢复/彻底删除 | 写 |
| `/pc/notice/getRecentSenders` `/getUnitList` `/getStructures` `/{fid}/{deptId}/getDeptMember` | 选人组件（最近发件人/单位/组织架构/部门成员） | 复合通知发送用 |
| `/pc/authUser/{uid}/getUserInfo?isFollower=1` `/addUserFollow` `/delUserFollow` | 发件人资料与关注 | 写 |

---

## 2. 消息中心（IM / 私信 / 系统通知）

### 2.1 入口结构（页面证据）

个人空间 `https://i.chaoxing.com/base`（实测 200 / 92,161 B，保存为 `raw/msg_i_base.html`）左侧菜单里，消息相关入口只有两条：

| 菜单 | 目标 | 证据行 |
|---|---|---|
| 消息 | `https://fe.chaoxing.com/front/webim/index.html?s=b78e400c85268bbdbc0f58e872a92657` | 第 801 行 |
| 收件箱 | `https://notice.chaoxing.com/pc/notice/myNotice?s=b78e400c85268bbdbc0f58e872a92657` | 第 820 行 |

- `s=` 是**会话票据**（32 位 hex），不是签名；两个入口共用同一张票，同一会话内固定，重新登录会变。
- 前端路由里「消息」映射为 `/webim/me`（`changeMenuName` 函数）。
- 「收件箱」角标走 `ajax /base/getNoticeCount`（第 1246 行）。

**结论**：学习通**没有独立的"消息列表"后端**——「消息」= 环信 IM，「收件箱」= 通知域。二者是两套系统，只在 UI 上并列。

### 2.2 未读数

```http
GET https://i.chaoxing.com/base/getNoticeCount
Referer: https://i.chaoxing.com/base
```

实测（`raw/i_getNoticeCount.json`，200 / 27 B）：

```json
{"status": true, "msg": false}
```

`msg` 是未读数，`false` 等价于 0（PHP 松散类型直接透出）。**只统计通知，不含 IM 未读。**

### 2.3 消息中心前端

`https://fe.chaoxing.com/front/webim/index.html?s=<票据>`（实测 200 / 10 KB，`raw/msg_webim_index.html`）：

```html
<script type="module" src="./assets/index-64c2af0a.js"></script>
<link rel="modulepreload" href="./assets/vue-....js">
<link rel="modulepreload" href="./assets/easemob-websdk-ac806a80....js">
<link rel="modulepreload" href="./assets/quill....js">
<script src="https://fe.chaoxing.com/vendor/attachment/1.1.0/attachment.js"></script>
```

- Vue 3 + **easemob-websdk**（环信 Web SDK）+ Quill（富文本输入）。
- 页面 HTML **不含** `orgName` / `appName` / `token` / 任何 IM 账号变量——全部由登录后接口在运行期下发。这是后面配置类接口全 404 的根因。

主 bundle = `raw/js_webim_1.js`（985 KB，即 `index-64c2af0a.js`）。

### 2.4 代码内的域常量（`js_webim_1.js`，代码证据）

```js
API_BASES = {
  im:        "https://im.chaoxing.com",
  learn:     "https://learn.chaoxing.com",
  specie:    "https://specie.chaoxing.com",
  noteyd:    "https://noteyd.chaoxing.com",
  fe:        "https://fe.chaoxing.com",
  groupweb:  "https://groupweb.chaoxing.com",
  shareWh:   "https://sharewh.chaoxing.com",
  contactsyd:"https://contactsyd.chaoxing.com",
  notice:    "https://notice.chaoxing.com"
}
```

另出现的第三方/环信域名：`a3-vip6.easemob.com`、`rs.easemob.com`、`rs.chat.rtnsvc.com`、`data-reporting.rtnsvc.com`、`realtimemesh.com`。

### 2.5 环信 REST 调用形态（代码证据）

SDK 里拼 URL 的原文模板：

```js
// 取 token 有效期
url = "".concat(this.apiUrl, "/").concat(orgName, "/").concat(appName,
      "/sdk/users/", this.user, "/token/expires");
// 消息漫游（历史消息）
"{apiUrl}/{org}/{app}/users/{user}/messages/search/get"   // POST
// 其它命中
"/{org}/{app}/blocks/users"        // 黑名单
"/{org}/{app}/contacts/users"      // 好友
"/{org}/{app}/metadata/user/get"   // 用户属性
"/{org}/{app}/sdk/chatfiles/part-upload"  // 文件分片上传
"/{org}/{app}/user_channel/pin"    // 会话置顶
"/front/webim"                     // 前端入口
```

鉴权头（唯一形态）：

```http
Authorization: Bearer <userToken>
```

即：**`im.chaoxing.com` 是环信多租户 REST 的统一反代**，路径第一段是 org、第二段是 app、第三段起才是环信 API。`{org}`/`{app}`/`{userToken}` 三者缺一不可。

### 2.6 配置类接口实测：全部 404

| 请求 | 结果 | 文件 |
|---|---|---|
| `GET https://fe.chaoxing.com/front/webim/api/config?s=<票>` | 404，1422 B 站内错误页 | `raw/im_cfg_a.json` |
| `GET https://fe.chaoxing.com/front/webim/config?s=<票>` | 404，1422 B | `raw/im_cfg_b.json` |
| `GET https://im.chaoxing.com/api/config?s=<票>` | 404，1422 B | `raw/im_cfg_c.json` |
| `GET https://im.chaoxing.com/token?s=<票>` | 404，1422 B | `raw/im_cfg_d.json` |
| `GET https://im.chaoxing.com/` | 200 但是站内错误页 1422 B | `raw/im_root.html` |
| `GET https://i.chaoxing.com/base/messageList` | 404（`/vBack` 错误页，581 B） | `raw/i_msg_list.json` |
| `GET https://i.chaoxing.com/base/getMsgCount` | 404，581 B | `raw/i_msgcount.json` |
| `GET .../base/getMessageCount` `/base/getUnreadCount` | 404，581 B | 同上 |

补充：`i.chaoxing.com/base/getToken` 存在但需要 `id` 参数（POST 时 405），是**跨域应用单点跳转用的 token**，与 IM 无关，别混淆。

### 2.7 结论：IM 三要素只能运行期取

| 要素 | 静态可得 | 运行期可得 | 取法 |
|---|---|---|---|
| `orgName` | ❌ | ✅ | webim 初始化时后端下发（`/front/webim/...` 之外的登录态接口） |
| `appName` | ❌ | ✅ | 同上 |
| `userToken` | ❌ | ✅ | 同上，随后作为 `Authorization: Bearer` 用 |
| 会话票据 `s` | ✅（页面里） | ✅ | 静态可读，但**不能**换 token |

**实操取法**（一次成功即可长期复用，直至票据过期）：用已登录浏览器打开消息中心，在 CDP 里断点/钩子抓初始化参数——

```js
// 页面已登录后，在控制台执行，抓 SDK 初始化入参
(() => {
  const hits = [];
  const of = window.fetch;
  window.fetch = function (u, i) {
    if (String(u).includes("easemob") || String(u).includes("im.chaoxing") || String(u).includes("webim")) {
      hits.push({ url: String(u), init: i });
    }
    return of.apply(this, arguments);
  };
  // 或直接从 SDK 实例取
  setTimeout(() => {
    const app = window.__EASEMOB_APP__ || window.conn || window.emClient;
    console.log(JSON.stringify({ app: app && app.context, hits }, null, 2));
  }, 5000);
})();
```

拿到 `{org, app, token}` 后，历史消息即：

```python
import requests
org, app, user, token = "ORG", "APP", "<REDACTED_UID>", "TOKEN"
r = requests.post(
    f"https://im.chaoxing.com/{org}/{app}/users/{user}/messages/search/get",
    headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
    json={"keywords": "", "limit": 20, "cursor": ""}, timeout=30)
print(r.status_code, r.text[:400])
```

> 实测到此为止（未取得 org/app/token，故无历史消息样本）。**这是本次 6 个方向里唯一没能拿到数据的一块**，原因是 IM 走环信私有反代且凭据纯运行期下发，静态抓包无法获得。

### 2.8 IM 侧旁证：通讯录

`contactsyd.chaoxing.com` 在前端常量里出现（选人/好友列表用），与 IM 强绑定。本次未展开，作为后续可挖点记录。

---

## 3. 讨论区 / 话题（groupweb.chaoxing.com）

### 3.1 关键前置：bbsid 的取法（本节的突破口）

讨论区所有接口都要求 `bbsid`（32 位 hex 的"版块 ID"），它**不在**任何课程列表接口里，只藏在课程学习页的隐藏域。取链（实测 4 步）：

```text
① GET https://mooc1.chaoxing.com/visit/stucoursemiddle?courseid={cid}&clazzid={cl}&cpi=567514089&ismooc2=1&v=2
   → 200 / 120,002 B，302 落到
② https://mooc2-ans.chaoxing.com/mooc2-ans/mycourse/stu?courseid=..&clazzid=..&cpi=..&enc=<新 32 位 hex>&t=..
   → 该页 HTML 内含  <input type="hidden" id="bbsid" value="...">
③ 正则取 bbsid：  id="bbsid"s+value="([0-9a-f]{32})"
④ 用 bbsid 访问 groupweb 接口
```

**实测映射表**：

| courseid | clazzid | enc（当次） | bbsid |
|---|---|---|---|
| 245917342 | 159524703 | `85843587610fe615ed00e9e3169093ac` | `0f1d381a4ffea8457e82667e2e6418f1` |
| 245917342 | 158038979 | — | `0f1d381a4ffea8457e82667e2e6418f1`（**同一课程不同班，bbsid 相同**） |
| 269035476 | 159438784 | — | `68bda0ad4877965b6fa3a1b2de13d585` |
| 268085292 | 157216426 | — | `92962208ced517b84037c029026de5fb` |

规律：**bbsid 绑课程，不绑班级**；`enc` 绑会话且会过期。

**踩坑（已记录，勿重走）**：
- 直接请求 `mooc2-ans/mycourse/stu?...&enc=<旧 enc>` → 只得 775 B「温馨提示」页；
- `mooc1.chaoxing.com/mycourse/studentstudy?...&enc=<旧 enc>` → 同样 775 B。
→ `enc` 必须**每次**经 `stucoursemiddle` 换新，不能跨会话复用。

### 3.2 话题列表（主接口）

```http
POST https://groupweb.chaoxing.com/course/topic/{bbsid}/getTopicList
     ?folder_uuid=&page=1&pageSize=20&kw=&courseId={cid}&isSetTop=&selectedStartTime=
     &selectedEndTime=&selectedType=&learnSilverStartTime=&learnSilverEndTime=&lastAuxValue=
Content-Type: application/x-www-form-urlencoded
Referer: https://groupweb.chaoxing.com/course/topic/topicList?bbsid={bbsid}&courseid={cid}&clazzid={cl}&cpi=567514089&ut=s

tags=classId0000001,classId{clazzid},courseId{cid}
```

**参数表**：

| 参数 | 位置 | 含义 | 实测 |
|---|---|---|---|
| `bbsid` | path | 版块 ID | 必需，缺 → 「非法请求,参数不能为空」 |
| `folder_uuid` | query | 话题文件夹过滤 | 空 |
| `page` / `pageSize` | query | 分页 | 1 / 20（最大 1000，见 `poff.maxPageSize`） |
| `kw` | query | 关键字搜索 | 空 |
| `courseId` | query | 课程号 | 必需 |
| `isSetTop` | query | 只看置顶 | 空 |
| `selectedStartTime`/`selectedEndTime` | query | 时间区间 | 空 |
| `selectedType` | query | 类型过滤 | 空 |
| `learnSilverStartTime`/`learnSilverEndTime` | query | 学习银币区间 | 空 |
| `lastAuxValue` | query | 游标（上一页最后一条 `last_reply_time`） | 空 |
| `last_reply_time` | query | 翻页时追加 | 按需 |
| `tags` | **body(form)** | 视角标签：班级 + 课程 | `classId0000001,classId{clazzid},courseId{cid}` |

`tags` 的拼法来自 `discuss.list.js:704` 的 `getTopicListQueryTags()`：固定前缀 `classId0000001`（`0000001` = 全班级视角哨兵值），再拼真实 `classId`，再拼 `courseId`。

**响应（实测 200 / 1,997 B，`raw/gw_getTopicList.json`）**：

```json
{
  "update_time": 1796909496857,
  "userAuth": {
    "groupAuth": { "addData": 1, "addMem": 1, "delData": 1, "groupChat": 1, "join": 1,
                   "quit": 1, "showRank": 1, "showRecycleBin": 1, "sendNotice": 0,
                   "examEnc": "da5d3afb9dd170df9e40f0f2a41c5854", "...": 0 },
    "operationAuth": { "add": 1, "delete": 1, "reply": 1, "update": 0, "topSet": 1,
                       "choiceSet": 1, "share": 1, "scoreSet": 1,
                       "canSeeReadCount": 1, "canClickReadCount": 1, "...": 0 }
  },
  "member": { "circleId": 57014233, "id": 375128784, "personId": 1416817052,
              "puid": <REDACTED_UID>, "personName": "<REDACTED_NAME>", "manager": 1,
              "isBanned": 0, "joinTime": 1792670018000,
              "lastGetTopicListTime": 1796909496865, "noUpdateSolr": 1,
              "deptId": 0, "folderId": 0 },
  "folder_list": [],
  "poff": { "lastPage": 1, "maxPageSize": 1000, "needCount": false,
            "offsetField": "last_reply_time", "pageSize": 20, "sortType": 2 },
  "circle": { "isPraise": 0, "praise_count": 0 },
  "status": true
}
```

> ⚠️ **最重要的判别点：没有话题时，响应里连 `datas` 键都不出现。**
> 判断"空"的逻辑必须是 `len(json.get("datas") or []) == 0`，不能靠 `status`，也不能假设 `datas: []`。
> 同理 `folder_list` 会返回空数组（这个键存在）。

**实测数据现状**：`_topic_scan3.py` 全量扫了 19 组 courseid/clazzid（`raw/gw_tl_*.json` 19 个文件）：

| 结果 | 数量 |
|---|---|
| 成功返回（`userAuth`+`member`） | 19 / 19 |
| 其中 `datas` 非空 | **0** |
| 返回 `{"msg":"你没有权限操作"}` | 若干（学生未加入该 circle） |

即：**所有课程都能拿到 bbsid 和权限位，但账号名下没有任何话题数据**。页面侧同证：`/course/topic/topicList?...` 200 / 117,804 B（title「智能网络应用创新社团」），第 282 行空态文案「本班还没有话题哦，快去发布一个吧～」。

### 3.3 置顶话题

```http
POST https://groupweb.chaoxing.com/course/topic/{bbsid}/getTopTopicList
     ?folder_uuid=&courseId={cid}&isSetTop=&learnSilverStartTime=&learnSilverEndTime=
```

实测（`raw/gw_getTopTopicList.json`，200 / 1,582 B）：键 `[update_time, userAuth, datas, status]`，`datas: []`（0 条置顶）。
注意：置顶接口**即使为空也返回 `datas` 键**，与主列表不同。

### 3.4 话题回复

```http
GET https://groupweb.chaoxing.com/course/topic/v3/bbs/{bbsid}/{uuid}/replysList
    ?courseId={cid}&classId={cl}&cpi=567514089&knowledgeEnc=
```

- 用假 uuid 实测 → 200 / 1,646 B，返回 HTML 错误页（说明路由存在，参数校验在服务端）。
- 需要真实话题 uuid 才能取数据；当前 0 话题，无法取得样本（`raw/gw_replys_empty.json`）。
- 写入：`POST /pc/topic/{bbsid}/addTopic?uuid=`（页面 `/pc/topic/{bbsid}/addTopic` 实测 200 / 37,822 B 但 title「用户登录」→ 写操作需要更强的登录态，Cookie 直连不够）。

### 3.5 话题对象字段（`discuss.list.js:976` `parseTopicHtml` 渲染逻辑反推，代码证据）

| 字段 | 含义 |
|---|---|
| `id` / `uuid` / `bbsid` | 主键三件套；详情页用 `/pc/topic/jumpToTopicDetail?bbsid=&uuid=` |
| `title` / `content` | 标题 / 正文 |
| `content_imgs[]` | 正文图片 |
| `createrName` / `create_puid` / `photo` | 发帖人与头像 |
| `attachment` | 附件（同通知，字符串化 JSON） |
| `label[]` / `topicLabelArray[]` | 标签；`labelType=0` 普通标签，`labelType=3` **知识点标签** |
| `top` | 1 = 置顶 |
| `choice` | 1 = 加精 |
| `tags` | 形如 `classId{id}` / `courseId{id}` |
| `folderId` | 所属话题文件夹 |
| `create_time` / `topicReadTime` / `topicReplyTime` | 时间三件套 |
| `isPraise` | 当前用户是否点赞 |
| `replyUnreadCount` | 未读回复数 |

### 3.6 权限位实测值（该账号在学生视角下）

`groupAuth`（社群级）：

| 位 | 值 | 位 | 值 |
|---|---|---|---|
| addData（发话题） | 1 | delData | 1 |
| addMem / delMem / join / quit | 1/1/1/1 | batchOperation | 1 |
| addTopicFolder / delTopicFolder / modifyTopicFolder | 1/1/1 | addDataFolder / delDataFolder / modifyDataFolder | 0/1/1 |
| addManager / dismiss | 0/0 | sendNotice | 0 |
| groupChat / showGroupChat | 1/1 | showActivityManage / showActivitySet / showCircleActivitySet | 1/1/1 |
| showRank / showRecycleBin / showCmem | 1/1/1 | addLebel（官方拼写） | 0 |
| anonymousAddTopic / anonymousAddReply | 0/0 | examEnc | `da5d3afb9dd170df9e40f0f2a41c5854` |

`operationAuth`（单条话题级）：`add:1, delete:1, reply:1, update:0, topSet:1, choiceSet:1, share:1, scoreSet:1, addTopicToFolder:1, delTopicFromFolder:1, canSeeReadCount:1, canClickReadCount:1, anonymousModelButton:0`。

> 说明：`update: 0` 表示**不能编辑自己的话题**（或该校开启了限制），而 `delete:1` 可删。前端应用这两个位决定按钮显隐。

### 3.7 标签 / 章节讨论 / 回收站 / 我的话题

| 接口 / 页面 | 方法 | 实测 | 说明 |
|---|---|---|---|
| `/pc/topic/topiclist/getLabelList?bbsid=` | GET | 200 / 50 B：`{"msg":"{\"data\":[],\"result\":1}","status":true}`（`raw/gw_getLabelList.json`） | 标签列表；**`msg` 是字符串化 JSON**，要二次 parse |
| `/course/topic/getTopicCountByTags` | POST(form `tags`) | 200 / 56 B：`{"msg":"非法请求,参数不能为空","status":false}`（`raw/gw_topicCountTags.json`） | 按标签统计话题数 |
| `/course/topic/chapter/chapterDiscussion?bbsid=&courseId=&classId=` | GET | 200 / **76,780 B**，title「章节讨论」（`raw/gw_chapter_discussion.html`） | **章节维度讨论**，是"逐节讨论/答疑"的载体 |
| `/pc/recycle/list?from=mooc2fy_discuss&bbsid=` | GET | 200 / 89,877 B，title「回收站」（`raw/gw_recycle_list.html`） | 已删话题回收站（需 `showRecycleBin`） |
| `/pc/topic/topiclist/LableIndex?bbsid=&classRoom=1` | GET | 200 / 9,897 B，title「讨论区管理」（`raw/gw_label_index.html`） | 标签管理台（教师视角） |
| `/course/topic/{bbsid}/myTopic` `/myReply` `/replyMe` | GET | 200，但返回 **HTML 页面**（78,202 / 75,498 / 75,750 B），不是 JSON（`raw/gw_myTopic.json` 等） | 「我的话题 / 我的回复 / 回复我的」是 SSR 页面，数据在模板里 |
| `/course/topic/{bbsid}/getTopicFolderList?courseId=` | GET | **404**（`raw/gw_topicFolderList.json`） | 路径不存在，话题文件夹列表并进 `getTopicList` 的 `folder_list` |

### 3.8 为什么 `topiclist` 之前 404

历史记录里 `topiclist` 走的是 `https://mooc1.chaoxing.com/mooc-ans/mycourse/topiclist` 一类路径 —— 原始证据 `raw/a2_topiclist.html` 只有 770 B，就是站内 404 页。正确形态有三条，全部实测可用：

| 场景 | 正确地址 |
|---|---|
| 数据接口 | `POST https://groupweb.chaoxing.com/course/topic/{bbsid}/getTopicList?...` + body `tags=` |
| 讨论区页面（旧版） | `GET https://groupweb.chaoxing.com/course/topic/topicList?bbsid=&courseid=&clazzid=&cpi=&ut=s` → 200 / 117,804 B |
| 讨论区页面（新版） | `GET https://groupweb.chaoxing.com/pc/topic/topiclist/index?bbsid=` → 200 / 114,842 B |

根因：**域名错了**。讨论区归属 `groupweb`，不是 `mooc1/mooc-ans`；且必须带 `bbsid`（`mooc-ans` 侧没有这个概念）。

### 3.9 可复现抓取脚本（本次实跑）

```python
# docs/chaoxing-research/live/_topic_scan3.py（节选）
import re, requests
s = requests.Session(); s.cookies.update(cookies); s.headers.update(H)

def get_bbsid(cid, cl):
    u = ("https://mooc1.chaoxing.com/visit/stucoursemiddle"
         f"?courseid={cid}&clazzid={cl}&cpi=567514089&ismooc2=1&v=2")
    r = s.get(u, allow_redirects=True, timeout=30)
    m = re.search(r'id="bbsid"\s+value="([0-9a-f]{32})"', r.text)
    return m.group(1) if m else None

def topics(bbsid, cid, cl):
    u = (f"https://groupweb.chaoxing.com/course/topic/{bbsid}/getTopicList"
         f"?folder_uuid=&page=1&pageSize=20&kw=&courseId={cid}&isSetTop="
         f"&selectedStartTime=&selectedEndTime=&selectedType="
         f"&learnSilverStartTime=&learnSilverEndTime=&lastAuxValue=")
    h = {"Referer": f"https://groupweb.chaoxing.com/course/topic/topicList"
                    f"?bbsid={bbsid}&courseid={cid}&clazzid={cl}&cpi=567514089&ut=s"}
    r = s.post(u, data={"tags": f"classId0000001,classId{cl},courseId{cid}"}, headers=h, timeout=30)
    j = r.json()
    return j.get("datas") or []          # 空态时 datas 键不存在
```

---

## 4. 答疑 / 提问

### 4.1 负结果（全部实测，逐条可复现）

| 请求 | 结果 | 文件 |
|---|---|---|
| `GET https://mooc1.chaoxing.com/mooc-ans/ans/index` | 404，767 B 站内 404 页 | `raw/ans_mooc-ans_ans_index.json` |
| `GET .../mooc-ans/ans/anslist` | 404，770 B | `raw/ans_mooc-ans_ans_anslist.json` |
| `GET .../mooc-ans/ans/getAnsList` | 404，770 B | `raw/ans_mooc-ans_ans_getAnsList.json` |
| `GET .../mooc-ans/ans/answerList` | 404，770 B | `raw/ans_mooc-ans_ans_answerList.json` |
| `GET .../mooc-ans/ansjob/list`、`/mooc-ans/question/list`、`/mooc-ans/ans/ansIndex`、`/mooc-ans/faq/list`、`/mooc-ans/ansJob/list`、`/mooc-ans/discussion/ans` | 均 404，767 B | `raw/ansprobe_a~f.json` |
| `GET https://mobilelearn.chaoxing.com/v2/apis/ans/list` | 500（tengine），224 B | `raw/ansprobe_g.json` |
| `GET https://mobilelearn.chaoxing.com/v2/apis/question/list` | 500，224 B | `raw/ansprobe_h.json` |

全量 `raw/` 目录对「答疑」二字 grep **零命中**（含 120 KB 课程页、117 KB 讨论页、209 KB 通知详情页）。

### 4.2 结论：网页端没有独立答疑模块

超星把"答疑"拆散到三个既有能力里：

| 承载方式 | 证据 | 形态 |
|---|---|---|
| **讨论区知识点标签** | `topicLabelArray[]`，`labelType=3`（`labelType=0` 为普通标签），见 3.5 | 提问贴打上知识点标签，即"按知识点答疑" |
| **章节讨论页** | `/course/topic/chapter/chapterDiscussion?bbsid=&courseId=&classId=` → 200 / 76,780 B，title「章节讨论」 | 逐章节挂讨论，最接近"课后答疑" |
| **通知触发** | `sourceType=14` 通知，`attachment.att_web.url` 直跳作业/考试 | 作业提醒即问答入口 |

另：`/mooc-ans/ans/*` 系列全部 404，说明该路径族即使历史上存在也已被下线或被网关屏蔽；`mobilelearn` 的 `/v2/apis/ans/list` 返回 500 而非 404，属于反向代理后端的内部错误（tengine 兜底），也不可用。

> 要给这个方向一个可执行结论：**「答疑」= 讨论区 + 知识点标签 + 章节讨论页，不需要（也不存在）独立接口。**

---

## 5. 班级活动（mobilelearn.chaoxing.com）

### 5.1 活动列表

```http
GET https://mobilelearn.chaoxing.com/v2/apis/active/student/activelist
    ?fid=2676&courseId={cid}&classId={cl}&showNotStartedActive=0&_t={ts}
Referer: https://mobilelearn.chaoxing.com/page/active/index
```

**参数表**：

| 参数 | 含义 | 实测 |
|---|---|---|
| `fid` | 单位号 | 2676（必需） |
| `courseId` | 课程号 | **必需**；置空 → 500（`raw/act_activelist_all.json`，224 B） |
| `classId` | 班级号 | **必需**；同上 |
| `showNotStartedActive` | 是否含未开始 | 0 |
| `_t` | 时间戳防缓存 | 任意 |

**响应（实测 200 / 556 B，`raw/act_activelist.json`）**：

```json
{
  "result": 1,
  "msg": null,
  "data": {
    "ext": { "_from_": "245917342_159524703_<REDACTED_UID>_<REDACTED_ENC>" },
    "readingDuration": 1,
    "activeList": [{
      "userStatus": 1, "nameOne": "手势签到", "nameTwo": "", "nameFour": "11-10 19:13",
      "otherId": "3", "groupId": 2, "source": 15, "isLook": 1,
      "type": 2, "activeType": 2, "releaseNum": 0, "attendNum": 0,
      "flagLogo": false, "id": 7000179669668,
      "startTime": 1794307395000, "endTime": 1794309195000, "status": 2,
      "logo": "https://mobilelearn.chaoxing.com/front/mobile/common/images/newActiveIcon80/active_type_2_gray.png?v=7"
    }]
  }
}
```

- `ext._from_` = `{courseId}_{classId}_{uid}_{32位hash}`，是同一会话内的关联指纹，可用于串联后续请求。
- `data.readingDuration`：阅读时长埋点，与业务无关。

### 5.2 活动对象字段

| 字段 | 含义 | 观测 |
|---|---|---|
| `id` | 活动 ID（19 位） | 7000179669668 / 6000190663488 两种量级 → **签到类 7e12 段、课堂互动类 6e12 段** |
| `type` = `activeType` | 活动类型码 | 见 5.3 映射表，二者实测恒等 |
| `nameOne` | 活动名（教师自填或系统默认） | "手势签到"、"随堂练习"、"选人" |
| `nameTwo` / `nameFour` | 副标题 / 时间展示串 | `nameFour` = `MM-DD HH:MM` |
| `groupId` | 活动分组 | 恒 2 |
| `source` | 来源端 | 15=移动端发起；缺省(null)=PC 端 |
| `status` | 状态 | 2 = 已结束（实测全部为历史活动） |
| `userStatus` | 我是否参与 | 1 |
| `isLook` | 是否已读 | 1 |
| `releaseNum` / `attendNum` | 发放数 / 参与数 | 随堂练习 releaseNum=47、attendNum=9 |
| `startTime` / `endTime` | 毫秒时间戳 | — |
| `flagLogo` | 角标开关 | false |
| `logo` | 图标 URL，`active_type_{type}_gray.png`，灰色=已结束 | 按 type 拼接，可直接据 `type` 构造 |
| `otherId` | 扩展 ID（部分活动才有，87/165） | "3" |
| `extraInfo` / `content` | 附加信息（少量，8/165、3/165） | 部分活动带正文 |
| `nameTwo` | 162/165 有该键 | 空串居多 |

### 5.3 活动类型码（type / activeType）实测映射

对 19 门课 **165 条活动** 全量统计（脚本 `_act_types.py`）：

| type | 条数 | 名称样本 |
|---|---|---|
| **2** | 86 | 手势签到、二维码签到、签到码签到、普通签到、位置签到（`source=15` 的签到族） |
| **11** | 32 | 选人（随机抽人答题） |
| **42** | 33 | 随堂练习、例题、四则运算求导数（课堂测验） |
| **5** | 5 | 主题讨论（"你为什么来读大学？"、"狼孩是人吗"） |
| **4** | 4 | 抢答 |
| **43** | 1 | 投票（"狼孩是人"） |
| **45** | 3 | 通知类活动（"衣服认领"、"上课地点通知"） |
| **74** | 1 | 签退（"下课也要签到-签退"） |

> 签到族的 4 种形态（手势 / 二维码 / 签到码 / 位置 / 普通）**共享 type=2**，靠 `nameOne` 与 `otherId` 区分 —— 这一点若不实测极易踩坑（前端也是按 nameOne 文案分派图标的）。

### 5.4 各课程活动量（19 门课，共 165 条）

| courseId_clazzId | 条数 | 主要类型 |
|---|---|---|
| 266766589_153815882 | **59** | 选人 12、随堂练习 10、抢答 4、例题 3、主题讨论 2 |
| 266935526_154264698 | 23 | 二维码签到 16、选人 7 |
| 266911718_154758994 | 13 | 普通签到 6、选人 5、位置签到 1 |
| 266933679_154259584 | 13 | 签到码签到 11、手势 1、二维码 1 |
| 267351237_156133705 | 12 | 二维码签到 8、主题讨论 2、选人 1 |
| 266959809_154332306 | 11 | 签到码签到 8、通知类 3 |
| 268085275_157216405 | 10 | 位置签到 10（按日期命名 20261102~20261106，每天 2 条） |
| 267094273_154681941 | 9 | 按周日期命名（12.7/11.30/11.23/11.16）+ 选人 |
| 266910213_154195197 | 6 | 选人 6 |
| 266937263_154269784 | 4 | 上课/下课签退各 2 |
| 245917342_158038979 | 2 | 手势签到 2 |
| 267743072_157216320 | 2 | 签到/签退对 |
| 245917342_159524703 | 1 | 手势签到 1 |
| 224451327_154953027、261864092_154556485、267876145_156718205、268085255_157216377、268085292_157216426、269035476_159438784 | 0 | 无活动（文件 166 B，`activeList: []`） |

数据文件：`raw/a2_activelist_{courseId}_{classId}.json` × 19。

### 5.5 相关活动接口（历史脚本线索 `_auth_crawl.py:81-82`）

| 地址 | 用途 |
|---|---|
| `https://mobilelearn.chaoxing.com/widget/sign/pcSignController/pcSignIn?activeId=&courseId=&classId=&fid=` | 签到页（`activeId` 为活动 id） |
| `https://mobilelearn.chaoxing.com/v2/apis/active/getPPTActiveInfo?activeId=` | PPT 类活动信息 |

---

## 6. 鉴权与反爬要点（跨域通用）

### 6.1 Cookie 组成（实测必需项）

```text
fid=2676; _uid=<REDACTED_UID>; UID=<REDACTED_UID>; vc3=...; uf=...; JSESSIONID=<REDACTED_SESSION>
```

| Cookie | 作用 | 缺失后果 |
|---|---|---|
| `JSESSIONID` | 会话主体 | 直接跳登录页 |
| `_uid` / `UID` | 用户号（两处必须一致） | 数据为空或 `用户信息异常` |
| `fid` | 单位号 | 通知域返回空列表 / mobilelearn 500 |

### 6.2 Referer 是硬门槛

| 域 | 必须的 Referer |
|---|---|
| notice | `https://notice.chaoxing.com/pc/notice/myNotice`（或对应详情页） |
| groupweb | `https://groupweb.chaoxing.com/course/topic/topicList?bbsid=..&courseid=..&clazzid=..&cpi=..&ut=s` |
| mobilelearn | `https://mobilelearn.chaoxing.com/page/active/index` |
| i.chaoxing | `https://i.chaoxing.com/base` |

缺 Referer → 返回 200 但内容是「非法请求,参数不能为空」/「用户登录」/ 空列表，**不是 403**。这比 403 更坑：状态码骗人。

### 6.3 三种"假成功"

| 现象 | 真实含义 |
|---|---|
| 200 + `{"msg":"非法请求,参数不能为空","status":false}` | 必填参数缺（多半是 `bbsid` / `tags`） |
| 200 + title=「用户登录」的 HTML | 写操作需要更强登录态，Cookie 不够 |
| 200 + 581/767/1422 B 的 HTML | 站内 404 页，路径不存在（不是 Nginx 级 404） |

**判别方法**：`Content-Type` 是 `text/html` 但你想拿 JSON → 一律视为失败；再比对体积（404 页固定 767 B、登录页 775 B、IM 错误页 1422 B）。

### 6.4 时效性参数

| 参数 | 生命周期 | 刷新方式 |
|---|---|---|
| `enc`（课程页） | 分钟级 | 每次经 `mooc1/visit/stucoursemiddle` 换新 |
| `s`（webim/notice 票据） | 会话级 | 重新登录 |
| `examEnc`（讨论区） | 会话级 | 由 `getTopicList` 的 `userAuth.groupAuth.examEnc` 下发 |
| `ut=s` | 恒定 | 无 |

### 6.5 并发建议

本次全部串行，无封禁。若要批量：notice 1 rps、groupweb 1 rps、mobilelearn 0.5 rps 起步；同一 JSESSIONID 并发过高会触发 `/vBack` 错误页（表现为突然大量 581 B 响应）。

---

## 7. 踩坑清单（按踩到的先后）

1. **`notice.chaoxing.com/` 和 `groupweb.chaoxing.com/` 根路径都返回 400**（错误图片页）——不要用根路径探活，直接打业务路径。
2. **`topiclist` 404** —— 域名错。讨论区在 `groupweb`，且必须带 `bbsid`（见 3.8）。
3. **`bbsid` 无处可取** —— 不在任何列表接口里，只能从 `mooc2-ans/mycourse/stu` 的隐藏域抓，且要先经 `stucoursemiddle` 换 `enc`（见 3.1）。
4. **`enc` 过期** —— 直接复用旧 `enc` 只得 775 B「温馨提示」页，极易误判为"无权限"。
5. **`getTopicList` 空态没有 `datas` 键** —— 用 `j["datas"]` 会 KeyError，必须 `j.get("datas") or []`。
6. **`getLabelList` 的 `msg` 是字符串化 JSON** —— `json.loads(j["msg"])` 才能取 `data`。
7. **`attachment` 和 `extendParam.cparams` 都是字符串化 JSON** —— 二次 parse。
8. **通知 `type` 只有 1/2 有语义** —— 3/4/5 与 2 逐字节相同（67,531 B）。
9. **通知 uuid 带 `$CACG$` 前缀** —— 作 URL 段必须整体 URL 编码（`%24CACG%24`），否则 404。
10. **IM 配置接口全 404** —— org/app/token 纯运行期下发，静态抓不到（见 2.7）。
11. **`mobilelearn` 活动列表不带 courseId/classId 会 500**（不是 400/403）。
12. **签到族 type 全等 2** —— 手势/二维码/签到码/位置/普通五种共用 `type=2`，别指望 type 区分。
13. **Windows 控制台是 GBK** —— 打印中文 JSON 会 `UnicodeEncodeError('gbk')`，脚本一律 `json.dumps(..., ensure_ascii=True)`。
14. **`i.chaoxing.com/base/getToken` 不是 IM token** —— 它要 `id` 参数，是跨域应用跳转票，别混用。

---

## 8. raw 证据索引

### 8.1 通知域（`docs/chaoxing-research/live/raw/`）

| 文件 | 大小 | 对应请求 |
|---|---|---|
| `notice_getNoticeList.json` | 67,531 B | POST `/pc/notice/getNoticeList` type=2 |
| `notice_getNoticeList_t2.json` | 67,531 B | 同上（重复校验） |
| `notice_list_type1_full.json` | — | type=1（发件箱） |
| `notice_list_type1_kw.json` / `notice_list_type2_kw.json` | — | 带 `kw` 的关键字检索 |
| `notice_list_type3.json` / `_type4` / `_type5` | 67,531 B 各 | type=3/4/5（与 2 一致） |
| `notice_detail_json.json` | 4,157 B | GET `/pc/notice/{idCode}/getNoticeDetail` |
| `notice_detail_json_uuid.json` | 4,157 B | 同上，uuid 主键（`%24CACG%24...`），逐字节一致 |
| `notice_detail_sendTag1.json` | — | `sendTag=1` |
| `notice_detail_sendTag2.json` | 38 B | `sendTag=2` → 参数错误 |
| `notice_detail_4BB1.html` | 209,485 B | 详情页 HTML |
| `notice_getNoticeReplays.json` | 129 B | 回复列表 |
| `notice_getNoticePraises.json` | 166 B | 点赞列表 |
| `notice_getNoticeFolders.json` / `_2` | 24 B | 文件夹 |
| `notice_checkRedDot.json` | — | 红点 |
| `notice_getListByFold.json` | — | 空参报错样例 |
| `notice_exportNoticePerson.json` | — | 导出名单（权限不足） |
| `js_notice_0..16.js` | 1 KB ~ 227 KB | 通知前端 bundle（`notice.util.js`=`js_notice_13.js` 227,583 B；`notice_detailRtf.util.js` 在 `js_notice_0.js`/12） |
| `i_getNoticeCount.json` | 27 B | `i.chaoxing.com/base/getNoticeCount` |

### 8.2 消息中心（IM）

| 文件 | 大小 | 内容 |
|---|---|---|
| `msg_i_base.html` | 92,161 B | 个人空间，含菜单「消息 / 收件箱」与 `s` 票据 |
| `msg_webim_index.html` | 10 KB | webim SPA 外壳（modulepreload easemob） |
| `js_webim_1.js` | 985 KB | 消息中心主 bundle（API_BASES、环信路径模板） |
| `im_cfg_a.json` ~ `im_cfg_d.json` | 1,422 B 各 | 4 个配置候选，全 404 |
| `im_root.html` / `im_sdk.txt` | 1,422 B / — | `im.chaoxing.com` 根与 SDK 路径 |
| `i_msg_list.json` | 581 B | `i.chaoxing.com/base/messageList` 404 |
| `i_msgcount.json` | 581 B | `/base/getMsgCount` 404 |

### 8.3 讨论区

| 文件 | 大小 | 内容 |
|---|---|---|
| `gw_getTopicList.json` | 1,997 B | 主列表（空态，无 `datas`） |
| `gw_getTopTopicList.json` | 1,582 B | 置顶（有 `datas: []`） |
| `gw_tl_{cid}_{clid}.json` × 19 | — | 19 门课批量扫描结果 |
| `gw_tl_tags_all.json` / `gw_tl_cl2.json` / `gw_tl_notags.json` | — | `tags` 参数对照实验（缺 tags → 无权限） |
| `gw_getLabelList.json` | 50 B | 标签（`msg` 字符串化） |
| `gw_topicCountTags.json` | 56 B | 按标签计数（空参报错） |
| `gw_topicFolderList.json` | — | 404 |
| `gw_replys_empty.json` | 1,646 B | 回复列表（假 uuid → HTML 错误页） |
| `gw_myTopic.json` / `gw_myReply.json` / `gw_replyMe.json` | 78,202 / 75,498 / 75,750 B | SSR 页面 |
| `gw_topiclist_ok.html` | 117,804 B | `/course/topic/topicList` 页面 |
| `gw_topiclist_pc.html` | 114,842 B | `/pc/topic/topiclist/index` 页面 |
| `gw_chapter_discussion.html` | 76,780 B | 章节讨论 |
| `gw_recycle_list.html` | 89,877 B | 回收站 |
| `gw_label_index.html` | 9,897 B | 讨论区管理 |
| `gw_addtopic_page.html` | 37,822 B | 发话题页（跳登录） |
| `gw_topic_a~d.html` | — | 话题相关页 |
| `a2_topiclist.html` | 770 B | 历史 404 证据 |

### 8.4 答疑

| 文件 | 说明 |
|---|---|
| `ans_mooc-ans_ans_{index,anslist,getAnsList,answerList}.json` | 4 条 404（767/770 B） |
| `ansprobe_a~f.json`（767 B）`g,h.json`（224 B，500） | 10 条候选路径探针 |

### 8.5 班级活动

| 文件 | 大小 | 内容 |
|---|---|---|
| `act_activelist.json` | 556 B | 单课程活动列表（手势签到 1 条） |
| `act_activelist_all.json` | 224 B | 空参 → 500 |
| `a2_activelist_{cid}_{clid}.json` × 19 | 166 B ~ 28,826 B | 19 门课活动全量 |

### 8.6 本次脚本

| 文件 | 作用 |
|---|---|
| `_msg_probe*.py` | 通知域探针（列表/详情/回复/点赞/文件夹） |
| `_msg_probe22.py` | 章节讨论 / 回收站 / 标签管理页 |
| `_topic_scan3.py` + `_topic_scan3.json` | 19 门课讨论区全量扫描 |
| `_act_stat.py` / `_act_types.py` | 活动数量与 type 编码统计 |

---

## 9. 一页速查表

| 需求 | 接口 | 方法 | 关键参数 |
|---|---|---|---|
| 收件箱 | `notice.chaoxing.com/pc/notice/getNoticeList` | POST form | `type=2` |
| 通知详情 | `/pc/notice/{idCode}/getNoticeDetail` | GET | `sendTag=0` |
| 通知回复 | `/pc/notice/{id}/getNoticeReplays` | GET | `page,pageSize` |
| 未读数 | `i.chaoxing.com/base/getNoticeCount` | GET | — |
| 消息中心 | `fe.chaoxing.com/front/webim/index.html` | GET | `s=<票>` |
| IM 历史消息 | `im.chaoxing.com/{org}/{app}/users/{user}/messages/search/get` | POST | `Bearer` |
| 话题列表 | `groupweb.chaoxing.com/course/topic/{bbsid}/getTopicList` | POST form | `tags` |
| 置顶话题 | `.../getTopTopicList` | POST | `courseId` |
| 话题回复 | `.../course/topic/v3/bbs/{bbsid}/{uuid}/replysList` | GET | `classId` |
| 标签 | `.../pc/topic/topiclist/getLabelList` | GET | `bbsid` |
| 章节讨论 | `.../course/topic/chapter/chapterDiscussion` | GET | `bbsid,courseId,classId` |
| 班级活动 | `mobilelearn.chaoxing.com/v2/apis/active/student/activelist` | GET | `fid,courseId,classId` |

---

*实测时间：2026-12-10 · 账号 fid=2676 / _uid=<REDACTED_UID> · 证据目录 `docs/chaoxing-research/live/raw/`*