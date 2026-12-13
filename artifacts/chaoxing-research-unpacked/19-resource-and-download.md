# 19 · 超星学习通「资料下载 / 云盘 / 文档预览 / 附件」全链路实测

> 实测环境：账号 uid=`<REDACTED_UID>`、fid=`2676`；Cookie 取自 `live/cookie.txt`；pan-yz 令牌 `_token=d336d7f0bcffdfeffe7e2ee3a2275c23`。
> 所有结论均有 `live/raw_res/` 下的原始响应落地，脚本为 `live/probe_res1.py … probe_res25.py`。
> 采集时间：2026-12-10（页面/JS 版本号 `202612030001`）。

---

## 0. 一句话结论

**课程资料、云盘、文档预览、附件四条链路里，真正值得写进 Rust 的只有三条：**

1. **列表**：`mooc2-ans.chaoxing.com/mooc2-ans/coursedata/stu-datalist`（整页 HTML，靠 `dataBody_td` 属性解析，支持文件夹递归展开）。
2. **下载**：`batchDownload` 返回 **JSON 数组形式的 CDN 直链**（比 `downloadData` 的 302 更稳，且不触发 antispider）；落盘走 `d0.cldisk.com/download/{objectid}`。
3. **预览**：文档 → `s3.cldisk.com/sv-w7/doc/{md5末6位}/…/{objectid}/thumb/{n}.png`（**纯静态、无鉴权**）与同目录 `pdf/{objectid}.pdf`；视频 → `/api/v2/media/redirectVideoUrl.mp4` 的 302。

`pan-yz /api/…` 这条线索是**半个陷阱**：`/api/` 下除 `token/uservalid` 外，v1 猜测路径全部 404，真正活着的是 **`/api/v2/media/*`**；云盘业务实体在 `/pcuserpan/*`。`p.ananas.chaoxing.com` / `p.cldisk.com` 的 star3/star4 老模板**已废弃**（全部 404），图片实际域名是 `s2/s3.cldisk.com`。

---

## 1. 域名与命名空间地图（实测）

| 域名 | 角色 | 实测关键路径 | 鉴权 |
|---|---|---|---|
| `pan-yz.chaoxing.com` | 云盘 + 预览外壳 + **v2 API** | `/api/token/uservalid`、`/api/v2/media/redirectVideoUrl.mp4`、`/api/v2/media/info`、`/pcuserpan/*`、`/screen/v2/file_{oid}`、`/preview/v2/objectshowpreview.html`、`/thumbnail/origin/{oid}` | Cookie（+ `_token`/`p_auth_token` 头） |
| `mooc1.chaoxing.com` | 课程主站 / **下载跳转** / **附件元数据** | `/coursedata/downloadData`（302）、`/ananas/status/{oid}`、`/upload-ans`（301，上传侧） | Cookie |
| `mooc2-ans.chaoxing.com` | **资料列表 + 预览/下载入口的唯一正确前缀** | `/mooc2-ans/coursedata/{stu-datalist,batchDownload,get-preview-url,getWpsPreview,cloud-disk-list,copy-to-cloud-disk}` | Cookie |
| `s3.cldisk.com` | **文档**对象存储（唯一可用域） | `/sv-w7/doc/{a}/{b}/{c}/{oid}/thumb/{n}.png`、`…/pdf/{oid}.pdf` | **无鉴权**（只带 UA 即 200，3 连击稳定） |
| `s2.cldisk.com` | **视频**对象存储 | `/sv-w7/video/{a}/{b}/{c}/{oid}/sd.mp4` | 必须 `at_/ak_/ad_`；同域请求 `/doc/**` **稳定 403**（557 B，3 连击实测） |
| `d0.cldisk.com` | 下载域 | `/download/{oid}?at_=&ak_=&ad_=&fn=` | 签名；仅此路径可用 |
| `wps1.cldisk.com` | 文档在线编辑 | `/weboffice/office/w/{oid}?_w_appid=…` | 由 `getWpsPreview` 签发的 url |
| `pan-static.chaoxing.com` | 前端静态资源 | `/pan/static/…`（yunpanAjax.js、ckplayer、jquery） | 无 |
| `p.ananas.chaoxing.com` / `p.cldisk.com` | **已废弃的预览域** | star3/star4 全 404 | — |

> 注：`p.cldisk.com` 仍作为前端变量出现（`var pAnanasDomainName = "https://p.cldisk.com"`，见 `raw_res/63_objectshowpreview_mp4.html`），但**不承服务文档/视频字节**；实测 `p.cldisk.com/sv-w7/doc/…` 与 `p.cldisk.com/star3|star4/…` 均 404。

---

## 2. 鉴权模型（三层，从弱到强）

| 层 | 载体 | 适用范围 | 实测 |
|---|---|---|---|
| L0 无鉴权 | — | `s2/s3.cldisk.com` 的 `doc/**/thumb/{n}.png`、`doc/**/pdf/{oid}.pdf` | 200，无 Cookie 也返回（实测只带 UA 即成功） |
| L1 Cookie | `Cookie` 头 | 所有 `mooc1/mooc2-ans/pan-yz` 业务接口 | `raw_res/01_token_uservalid.txt` 起全部请求 |
| L2 `_token` | query `_token` / header `p-auth-token` | `pan-yz` 侧：`getCapacityInfo`、`fileinfo`、`copy-to-cloud-disk`、`/api/v2/media/*` | `GET /api/token/uservalid` → `{"result":true,"_token":"d336…5c23"}` |
| L3 CDN 签名 | `at_`(ms 时间戳) `ak_`(32hex) `ad_`(32hex) | `d0.cldisk.com/download/*`、`s2.cldisk.com/video/*` | 篡改 `ak_`→**403**；`at_` 减 1 天→**403**；65 秒后复用旧链接仍 **200** |

**签名由服务端下发，不可自行构造。** 结论对实现有直接影响：直链必须**即时获取**（`batchDownload` / `ananas/status` / `redirectVideoUrl`），不能缓存；但缓存 ≤ 分钟级问题不大（65s 实测有效），实际按"每次下载前现取"最稳。

`pan-yz` 的 `_token` 获取（无 Cookie 也能拿到）：

```
GET https://pan-yz.chaoxing.com/api/token/uservalid
→ 200 text/html
{"result":true,"_token":"d336d7f0bcffdfeffe7e2ee3a2275c23"}
```

> 这个 token 与 uid 绑定；云盘页面内联同名变量（`raw_res/02_panyz_root.txt`：`var _token`、`currentPuid="<REDACTED_UID>"`、`currentFid="2676"`）。

---

## 3. 接口表（全部实测，标注状态码）

### 3.1 云盘侧（pan-yz）

| # | 方法 | 路径 | 参数 | 鉴权 | 返回 | 证据 |
|---|---|---|---|---|---|---|
| C1 | GET | `/api/token/uservalid` | — | 无 | `{"result":true,"_token":"…"}` 200 | `01_token_uservalid.txt` |
| C2 | GET | `/pcuserpan/getCapacityInfo` | `_token`, `puid` | Cookie+token | `{"code":2,"data":{"usedTotalFileSizeFormatStr":"0 B","maxCapacityFormatStr":"10 GB","percent":0.0},"newCode":200001,"result":true}` 200 | 探针 15 |
| C3 | GET | `/pcuserpan/index` | `_token`, `puid` | Cookie+token | 200，44857 B 服务端渲染页（空目录时无 `resid`/`fileName`）；含 `yunpanDomainName`、`visitPrefix`、`copyMaxCount="1000"` | `80_pcuserpan_index.html` |
| C4 | GET | `/pcuserpan/folder/fileinfo` | 必填 `residEnc` | Cookie+token | 缺参：`{"code":-5,"msg":"参数错误, residEnc不能为空","newCode":200008,"result":false}` | 探针 15 |
| C5 | GET | `/pcuserpan/operation/fileinfo` | `resid`, `puid`, `_token`, `showShareInfo=true` | Cookie+token | 由 `yunpanAjax.js` 调用（另一入口） | `raw_res/js/` |
| C6 | GET | `/pcuserpan/squareIndex` `/recycle` | `_token` | Cookie | 200 页（分享广场/回收站） | 探针 16 |
| C7 | POST | `/mooc2-ans/coursedata/copy-to-cloud-disk` | form: `name,objectid,dataId,dataType,fldid,courseid,cpi,clazzid,ut` | Cookie | 真实对象 `fafcc08d…` → 200 `true`；伪造 objectid → `{"result":false,"msg":"资料为空"}` | 探针 16 |
| C8 | GET | `/mooc2-ans/coursedata/cloud-disk-list` | `fldid=0`, `courseId` | Cookie | `{"result":true,"shareCount":0,"data":[],"curDir":1313527905109884928,"status":true}` | `51_cloud_disk_list.json` |

**关键否证**：`/api/pan/list`、`/api/file/list`、`/api/space/info`、`/api/user/info`、`/api/download`、`/api/preview/list`、`/api/object/list`、`/api/pan/folder/list`、`/api/file/get` **全部 404**（统一 737 B 404 页）；`/api/v2/{file,pan,user,space,preview,object,upload,download}` 同样 404。
**仍存活的 `/api/` 只有 `/api/token/uservalid` 与 `/api/v2/media/*`**：

| # | 方法 | 路径 | 参数 | 返回 | 证据 |
|---|---|---|---|---|---|
| C9 | GET | `/api/v2/media/redirectVideoUrl.mp4` | `objectId` + `url`(512 hex 签名) | **302** → `https://s2.cldisk.com/sv-w7/video/{a}/{b}/{c}/{oid}/sd.mp4?at_&ak_&ad_`（10 938 787 B，`video/mp4`） | `63_objectshowpreview_mp4.html` 内嵌 video 源 |
| C10 | GET | `/api/v2/media/redirectVideoUrl.mp4` 去 url | 仅 `objectId` | 403 `{"result":false,"code":-30,"newCode":200033,"msg":"参数校验错误, 参数不完整, {\"objectId\":\"…\"}"}` | 探针 21 |
| C11 | GET | `/api/v2/media/info` | `objectId`(+任意) | 403 参数校验错误 → **端点存在，缺必填项** | 探针 22 |

### 3.2 资料列表（mooc2-ans）

| # | 方法 | 路径 | 参数 | 返回 | 证据 |
|---|---|---|---|---|---|
| L1 | GET | `/mooc2-ans/coursedata/stu-datalist` | `courseid,clazzid,cpi,ut=s` | 200 整页 HTML（128 852–158 678 B）；隐藏域 `downpath=https://p.ananas.chaoxing.com/star4/`、`downloadDomain=https://mooc1.chaoxing.com`、`pages`、`courseId/classId/cpi` | `30_mooc2-ans_coursedata_stu-datalist.html`、`31_datalist_items.json` |
| L2 | GET | 同上 | `+ dataName(urle), dataId=<folderId>, type=1, parent=<逗号祖先>, clazzid, enc, ut=s, t=<ms>` | 200 HTML（143 926 B），返回该文件夹子项 | `50_folder_expand.html` |
| L3 | GET | `/mooc2-ans/coursedata/get-full-topic-path` | 由 `q_fanyaData_stu.js` 调用 | 面包屑 | `raw_res/js2/q_fanyaData_stu.js` |
| L4 | GET | `/mooc2-ans/coursedata/course-data-isPreview` | 由 JS 调用 | 是否可预览 | 同上 |

条目结构（`dataBody_td` 属性，逐项实测）：

```html
<td dataBody_td dataName="编程农场.zip" type="zip" id="1244270228" isdown="1"
    isOpen="1" loadurl="" objectId="b8d453fc79ceb4c6db3daa6ddfefca04" source="1" order="1">
```

- 文件夹：`type="afolder"`，`objectId` 为空、`loadurl` 为空、`isdown` 空 → 只能展开不能下载。
- 可下载：`isdown="1"` 且 `objectId` 32 hex 非空。
- 实测根目录（课程 245917342 / 班 159524703）：4 文件夹 + 3 zip：
  `编程-1`(dataId 1233463551)、`ACM`(1060830970)、`CTF`(1060830969)、`网络安全运营`(1060830547)；
  `编程农场.zip`(1244270228/b8d453fc79ceb4c6db3daa6ddfefca04)、`win-x64-1.1.zip`(1230860397/fafcc08d441ca9f9fe355bbbef14e4f6)、`Umi-OCR_Rapid_v2.0.0.zip`(1228743030/24ca175180362a15b33c710c24065d45)。
- 已枚举 47 个文档型资料（`53_docs_found.json`）。

### 3.3 下载

| # | 方法 | 路径 | 参数 | 返回 | 证据 |
|---|---|---|---|---|---|
| D1 | GET | `https://mooc1.chaoxing.com/coursedata/downloadData` | `dataId,classId,cpi,courseId,ut=s` | **302** `Location: https://d0.cldisk.com/download/{oid}?at_&ak_&ad_&fn=`；连打多次 → 302 到 `/antispiderShowVerify.ac` | `40_downloadData.txt` |
| D2 | GET | `https://mooc2-ans.chaoxing.com/mooc2-ans/coursedata/batchDownload` | `dataId,courseId,classId,cpi,ut=s` | 200，`Content-Type: text/html`，正文是 **JSON 数组**：`["https://d0.cldisk.com/download/{oid}?at_=…&ak_=…&ad_=…&fn=…"]`（单条也是数组） | 探针 15/17 |
| D3 | GET | `https://mooc1.chaoxing.com/ananas/status/{oid}` | `k=<fid>`, `flag=normal`（两者可省） | 200 JSON：`{"download":"http://d0.cldisk.com/download/{oid}?at_&ak_&ad_","filename":"…","pdf":"https://s3.cldisk.com/sv-w7/doc/{a}/{b}/{c}/{oid}/pdf/{oid}.pdf…","dtoken":…,"duration":…,"status":"success"}` | 探针 16 |
| D4 | GET | `https://s3.cldisk.com/sv-w7/doc/{a}/{b}/{c}/{oid}/pdf/{oid}.pdf` | — | 200 `application/pdf`，**无签名无 Cookie**；pdf 原件 6 544 279 B；docx 转换件 329 992 B | 探针 17/18，`71_docx_as_pdf.pdf` |

**CDN 下载实测**（`d0.cldisk.com`）：200、`Content-Type: application/octet-stream`、`Content-Length` 与 `attachment/status` 的 filesize 一致、`Content-Disposition: attachment;filename*=utf-8''…`、首字节 `%PDF-1.7`。

### 3.4 预览

| # | 方法 | 路径 | 参数 | 返回 | 证据 |
|---|---|---|---|---|---|
| P1 | GET | `/mooc2-ans/coursedata/get-preview-url` | `dataId,cpi,clazzid,ut=s,courseid`（**必须 `clazzid`，写 `classId` 会 `{"msg":"参数错误","status":false}`） | pdf/docx → `screen/v2/file_{oid}` URL；mp4/zip → `preview/v2/objectshowpreview.html` URL | `60_preview_{pdf,docx,mp4}.json` |
| P2 | GET | `/screen/v2/file_{oid}?ext=<urlenc {"_from":"{courseid}_{clazzid}_{uid}_{32hex}"}>&appid=17A5D3CB-7D64-4755-9FB6-272EA52D39D9&nonce&timestamp&signature` | — | 200，44 051 B 页；内嵌 `fileinfo`（`download`/`suffix`/`objectId`/`filesize`/`thumbnail`）与**全部页 `<img src="https://s3.cldisk.com/sv-w7/doc/…/thumb/{n}.png">`**，`pagenum=100` | `61_previewpage_pdf.html` |
| P3 | GET | `/preview/v2/objectshowpreview.html?puid&objectid&fn&appid&nonce&timestamp&signature` | — | mp4 → 8 559 B ckplayer 页，内嵌 `video: "https://pan-yz.chaoxing.com/api/v2/media/redirectVideoUrl.mp4?objectId=…&url=<512hex>"`；zip → **3 844 B 500 页**（`mirror_500.css`），即 zip 不提供在线预览 | `63_objectshowpreview_mp4.html` / `…_zip.html` |
| P4 | GET | `/mooc2-ans/coursedata/getWpsPreview` | `courseId,classId,dataId,ut=s` | 200 `{"wpsUrl":"https://wps1.cldisk.com/weboffice/office/w/{oid}?_w_appid=HZHBUAJBBNCZOQDF&_w_third_appid=…&_w_third_file_id={oid}&_w_third_param_obj=NEWAESCODE_…"}` | 探针 16 |
| P5 | GET | `https://pan-yz.chaoxing.com/thumbnail/origin/{oid}` | `type=document&appid&nonce&timestamp&signature`（签名可省） | 200 `image/png` 88 885 B（1023×1447）= 首页大图；`?page=2`/`?index=2` 不改结果 | 探针 17 |
| P6 | GET | `https://s3.cldisk.com/sv-w7/doc/{a}/{b}/{c}/{oid}/thumb/{n}.png` | — | 见 §4 分页规则 | `img/page_1.png`、`page_2.png`、`page_100.png` |

**已废弃模板（全 404，571 B HTML）**：`p.ananas.chaoxing.com/star3/origin/{oid}.png|.jpg`、`star3/1023_1447/{oid}.png`、`star3|star4/{oid}/1.png`、`star4/{oid}/p1.png`；`p.cldisk.com` 同路径、`p.cldisk.com/sv-w7/doc/…` 亦 404。

### 3.5 附件 / 上传侧

| # | 方法 | 路径 | 实测 | 说明 |
|---|---|---|---|---|
| A1 | GET | `https://mooc1.chaoxing.com/upload-ans` | **301**；`/upload-ans/` → 404 | 上传端点（课程附件上传），**不是下载路径**；无表单时不做业务响应 |
| A2 | GET | `https://mooc1.chaoxing.com/ananas/status/{oid}?k=&flag=normal` | 200 JSON（见 D3） | 章节附件/资料/视频共用元数据入口；`k` 可空 |
| A3 | GET | `https://mooc1.chaoxing.com/ananas/job/document` / `ananas/job/readv2` | 仓库已在用（`chaoxing.rs:818/825`） | 任务点上报，非资源 |
| A4 | GET | `/mooc2-ans/coursedata/savecancleclouddisk`（及 `/mooc-ans/…`） | **404** | 旧"收藏/取消云盘"接口已下线，由 C7 `copy-to-cloud-disk` 取代 |

---

## 4. 直链构造规则（核心，已三重验证）

### 4.1 目录切片：`md5(objectId)` 的**最后 6 位**，每 2 位一段

```python
h = md5(objectid.encode()).hexdigest()      # 32 hex
seg = "%s/%s/%s" % (h[-6:-4], h[-4:-2], h[-2:])
```

实测三例（`probe_res23.py`）：

| objectId | md5 | 末 6 位 | 目录 | 实际路径验证 |
|---|---|---|---|---|
| `0e4a7499fff9be8b2afe8c20e26de1cf` | `729e2011aa9053b113f273ef5ac4dc97` | `c4dc97` | `c4/dc/97` | 与 `screen/v2` 页面内嵌 img 完全一致 |
| `f08304de541932974781f9a0e352b816` | `b81fdbf13709ee87aeef174c5fc7edae` | `c7edae` | `c7/ed/ae` | `/pdf/{oid}.pdf` 200 |
| `f498eeecce773d526ad40d93e41d37b6` | `0f6fc72b45002fabc6101501db1734ee` | `1734ee` | `17/34/ee` | 视频 302 落点一致 |

> 注意：**不是** `h[6:12]`。本仓库/其他资料若记成中段会全部 404，这是最容易踩的坑。

### 4.2 四类资源 URL 模板

```
# 1) 文档分页图（无鉴权，n 从 1 开始，上限 = 预览页 pagenum，通常 = PDF 页数）
https://s3.cldisk.com/sv-w7/doc/{seg}/{objectid}/thumb/{n}.png
# 文档只能用 s3；s2.cldisk.com 是视频专用域，对 /doc/** 稳定 403（557 B）

# 2) 文档整本 PDF（无鉴权；doc/docx/pdf 均有，docx 为服务端转换件）
https://s3.cldisk.com/sv-w7/doc/{seg}/{objectid}/pdf/{objectid}.pdf

# 3) 视频（需签名；签名只能从预览页/redirect 拿）
https://pan-yz.chaoxing.com/api/v2/media/redirectVideoUrl.mp4?objectId={objectid}&url={512hex}
  → 302 https://s2.cldisk.com/sv-w7/video/{seg}/{objectid}/sd.mp4?at_={ms}&ak_={32hex}&ad_={32hex}

# 4) 任意文件下载（需签名；zip/rar/mp4/pdf 通用）
https://d0.cldisk.com/download/{objectid}?at_={ms}&ak_={32hex}&ad_={32hex}&fn={urlenc filename}
```

### 4.3 分页图实测矩阵

| 页 | 状态 | 字节 | 备注 |
|---|---|---|---|
| 1 | 200 | 88 885 | PNG 1023×1447 |
| 2 | 200 | 72 588 | |
| 37 | 200 | 472 876 | 图文大页，单页最大实测值 |
| 50 | 200 | 456 125 | 内容多的大页 |
| 100 | 200 | 115 303 | `pagenum=100` 的末页 |
| 101 | **404** | 44 297 | 3 次重试均 404，返回 1200×675 的 CDN **防盗占位图**（仍是 PNG，需按页数截断） |

- 无需 Cookie / 签名 / Referer（带不带都 200）。
- **首次请求偶发 404 或 `ConnectionReset`，重试即 200**（CDN 边缘未命中），实现里必须"404 且响应体 ≈44 KB 占位图 → 重试 1–2 次，仍失败则判定越界"。

### 4.4 模板自证（脱离页面、仅凭 md5 规则）

脚本 `live/verify_matrix.py`（只带 UA，不带任何 Cookie/签名）一次性验证模板可用性，结果落 `raw_res/90_verify_matrix.json`：

| 资源 | 状态 | 字节 | Content-Type | 重试次数 |
|---|---|---|---|---|
| `thumb/1.png` | 200 | 88 885 | image/png | 1 |
| `thumb/37.png` | 200 | 472 876 | image/png | 1 |
| `thumb/100.png` | 200 | 115 303 | image/png | 1 |
| `thumb/101.png`（越界） | 404 | 44 297（占位图） | image/png | 3（均 404） |
| `pdf/{oid}.pdf`（pdf 原件） | 200 | 6 544 279 | application/pdf | 2（首轮抖动） |
| `pdf/{oid}.pdf`（docx 转换件） | 200 | 329 992 | application/pdf | 1 |
| `s2.cldisk.com` 同 doc 路径 | **403** | 557 | text/html | 3（均 403） |

→ **文档资源只用 s3**；pdf/thumb 直链可完全脱离页面自行拼装，这是整份文档里最省事、最稳的一条通道。

### 4.5 签名参数语义（实测）

| 参数 | 实测行为 |
|---|---|
| `at_` | 毫秒时间戳；减 1 天 → **403**；+65 s 复用 → 仍 200（有效期 > 1 分钟，具体上限未测） |
| `ak_` | 32 hex；改成全 0 → **403**（强校验） |
| `ad_` | 32 hex，与 `ak_` 成对的第二段签名 |
| `fn=` | `urlenc` 的文件名，影响 `Content-Disposition`，缺失时仍可下载 |

> 即：**直链一次性下发、服务端签名、不可离线构造**；但同一 objectid 反复请求会得到 `at_` 递增的新签名（每次 `batchDownload` 都会刷新），适合"取一次、立刻下"。

---

## 5. 实测证据索引（`docs/chaoxing-research/live/`）

| 文件 | 内容 |
|---|---|
| `cookie.txt` | 账号 Cookie（fid=2676） |
| `deep_index.json` | 课程三元组（courseid/clazzid/cpi） |
| `probe_res1.py … probe_res26.py` | 26 个探针脚本，逐步收敛结论 |
| `verify_matrix.py` + `raw_res/90_verify_matrix.json` | 纯模板自证（无 Cookie），7 条断言逐条落盘 |
| `raw_res/01_token_uservalid.txt` | token 接口原文 |
| `raw_res/02_panyz_root.txt` | 云盘根页（44840 B，含 `_token`/`currentPuid`/`currentFid`） |
| `raw_res/03…06_*.txt` | `/api/*` 404 否证 |
| `raw_res/30_mooc2-ans_coursedata_stu-datalist.html` | 资料列表页 200（正确前缀的唯一命中） |
| `raw_res/30_mooc1*、30_*_mooc-ans_*` | 同一路径在 mooc1 / mooc-ans 前缀的 404 否证 |
| `raw_res/31_datalist_items.json` | 条目属性抽取结果 |
| `raw_res/40_downloadData.txt` | 302 + `Location` 原文 |
| `raw_res/50_folder_expand.html` | 文件夹展开（143 926 B） |
| `raw_res/51_cloud_disk_list.json` | 课程云盘目录 JSON |
| `raw_res/52_preview_url_zip.json` | zip 预览 URL |
| `raw_res/53_docs_found.json` | 47 个文档型资料清单 |
| `raw_res/60_preview_{pdf,docx,mp4}.json` | `get-preview-url` 三种返回 |
| `raw_res/61_previewpage_{pdf,docx,mp4}.html` | `screen/v2` 页（内嵌 fileinfo + 全部 img） |
| `raw_res/63_objectshowpreview_{mp4,zip}.html` | mp4 播放页（含 redirectVideoUrl 签名）/ zip 500 页 |
| `raw_res/70_pdf_sample.bin` | CDN 下载落盘样本（6 544 279 B，`%PDF-1.7`） |
| `raw_res/71_docx_as_pdf.pdf` | docx 的 s3 转换 PDF（329 992 B） |
| `raw_res/80_pcuserpan_index.html` | 云盘主页 |
| `raw_res/img/page_{1,2,100}.png` | 分页图样本 |
| `raw_res/js/`、`raw_res/js2/` | 云盘 `yunpanAjax.js` 等 / 资料页 `q_fanyaData_stu.js` 等 |

---

## 6. 反爬与实现边界（实测）

1. **antispider**：`downloadData` 连续多次 → 302 到 `https://mooc1.chaoxing.com/antispiderShowVerify.ac`，等待后恢复。**改用 `batchDownload` 可规避**（实测连续调用无触发）。
2. **`get-preview-url` 参数严格**：`clazzid` 不可写成 `classId`，否则 `{"msg":"参数错误","status":false}`。
3. **zip 无在线预览**：`objectshowpreview` 返回 500 页，只能走下载。
4. **视频签名绑定预览页**：`url=` 后接 512 hex，只能从 `objectshowpreview.html` 的 `video:` 字段取；`redirectVideoUrl` 缺该参数直接 403。
5. **CDN 边缘抖动**：s3 首轮 404/连接重置 → 重试。
6. **`/pcuserpan/index` 是服务端渲染**：空云盘时页面里没有 `resid`；个人云盘列表**没有公开 JSON 接口**，只有 `getCapacityInfo` + HTML。
7. **s2/s3 按资源类型分流**：s3 只出文档（无鉴权），s2 只出视频（需签名）；把 doc 路径打到 s2 一律 403（557 B，3 连击实测）。实现里不要做多域轮询，直接锁 s3。
8. **`upload-ans` 301**：仅上传侧，不承担下载。

---

## 7. 对 `rust/coursehub` 的实现建议

### 7.1 现状核对（`rust/coursehub/src/platform/chaoxing.rs`，1564 行）

| 位置 | 现有内容 | 与本任务关系 |
|---|---|---|
| `:34` `VIDEO_REFERER` | `ananas/modules/video/index.html?v=2025-0725-1842` | 视频任务点，与本链路无关 |
| `:36` `AUDIO_REFERER` | `ananas/modules/audio/index_new.html` | 同上 |
| `:818` | `ananas/job/document?jobid=…` | 任务点上报 |
| `:825` | `ananas/job/readv2?…` | 阅读点上报 |
| `:974-1000` `refresh_meta` | `GET ananas/status/{objectid}?k={fid}&flag=normal`，只取 `dtoken`/`duration` | **已有 status 调用，但只解析视频字段**；同一响应里的 `download`/`pdf`/`filename` 被丢弃 |
| `:1011-1040` `study_video_type` | 再次 status 取 `dtoken` | 同上 |

**结论：全仓库没有任何资料列表 / 云盘 / 文档预览 / 附件下载实现**（`grep -r "pan-yz|clouddisk|cldisk|batchDownload|downloadData"` 零命中）。`refresh_meta` 是唯一可复用的锚点——把它的 JSON 解析扩成完整结构即可拿到下载直链。

### 7.2 建议新增模块（不改动现有视频逻辑）

```
src/platform/chaoxing_res.rs        // 资源链路独立文件，避免 chaoxing.rs 继续膨胀
  pub struct CxResRef { pub data_id: String, pub object_id: String, pub name: String, pub kind: ResKind }
  pub enum ResKind { Folder, File { ext: String } }
  pub struct CxDownloadUrl { pub url: String, pub filename: String, pub expires_at_ms: i64 }
  impl Chaoxing {
      pub async fn res_list(&mut self, course_id, clazz_id, cpi) -> AppResult<Vec<CxResRef>>;
      pub async fn res_expand(&mut self, folder: &CxResRef, parents: &[String]) -> AppResult<Vec<CxResRef>>;
      pub async fn res_download_url(&mut self, item: &CxResRef) -> AppResult<CxDownloadUrl>;
      pub async fn res_pdf_pages(&mut self, object_id: &str) -> AppResult<Vec<String>>;  // thumb URL 列表
      pub async fn res_pdf_url(&self, object_id: &str) -> String;                        // 无签名直连
      pub async fn res_video_url(&mut self, object_id: &str) -> AppResult<String>;        // 走预览页取签名
  }
```

### 7.3 关键实现要点（逐条对应实测）

1. **列表必须用 `mooc2-ans` 前缀**，且路径是 `/mooc2-ans/coursedata/stu-datalist`（`mooc1` / `mooc-ans` 404）。
2. **解析用属性正则而非 DOM 树**：`dataBody_td` + `dataName|type|id|isdown|objectId|loadurl`，注意 `dataName` 可能含中文与空格（HTML 已转义），`objectId` 为空即文件夹。
3. **递归展开**：`type=1`、`parent` = 祖先 dataId 逗号串、`t` = 当前毫秒；**别忘 `dataName`**（缺失返回首页而非子目录）。
4. **下载取链优先 `batchDownload`**（JSON 数组、无 antispider）；失败再退化到 `downloadData` 的 302 `Location`。解析：
   ```rust
   // 响应头是 text/html，正文是 JSON 数组，必须直接 serde_json 解析
   let urls: Vec<String> = serde_json::from_str(&resp.body)?;
   ```
5. **落盘要绕过 `http.rs` 的 8 MB 上限**：`const MAX_RESPONSE_BYTES: usize = 8 << 20;`（`http.rs:9`）会把 6.5 MB PDF 之外的 zip 截断。建议给 `HttpClient` 加：
   ```rust
   pub async fn get_stream_to_file(&mut self, url: &str, extra: &[(&str, &str)], path: &Path) -> AppResult<u64>
   ```
   用 `reqwest::Response::chunk()` 边读边写，附带 `Referer: https://mooc1.chaoxing.com/`。
6. **文档预览零成本**：`res_pdf_url` 直接拼 `s3.cldisk.com/sv-w7/doc/{seg}/{oid}/pdf/{oid}.pdf`（无需任何请求前置），要分页图就拼 `thumb/{n}.png`；`n` 上限从 `screen/v2` 页面的 `pagenum` 读，或按 `pdf` 页数（可用 pdf 库读 `/Count`）。
7. **`seg` 计算必须用末 6 位**（§4.1），加单元测试锁死：
   ```rust
   #[test]
   fn seg_matches_live_samples() {
       assert_eq!(seg("0e4a7499fff9be8b2afe8c20e26de1cf"), "c4/dc/97");
       assert_eq!(seg("f08304de541932974781f9a0e352b816"), "c7/ed/ae");
       assert_eq!(seg("f498eeecce773d526ad40d93e41d37b6"), "17/34/ee");
   }
   ```
8. **状态码策略**：`s3` 的 200/404 都可能出现（404 占位图 44 297 B），判定用 `Content-Length > 100_000` 或 `Content-Type: image/png` + 重试；`d0` 的 403 = 签名失效，重取直链一次。
9. **复用 `refresh_meta`**：把它的解析结构从 `(dtoken, duration)` 扩成完整 `CxStatus { download, pdf, filename, dtoken, duration }`，视频链路不动，附件链路直接受益。

### 7.4 建议的落地顺序（每步可独立验证）

1. `seg()` + 三个样本单测 → 纯函数，先锁死。
2. `res_pdf_url` / `res_pdf_pages` → 无鉴权，可直接跑通（用 `0e4a7499…`）。
3. `res_list` + HTML 属性解析 → 用课程 245917342/159524703 对账 7 个条目。
4. `res_expand` → 对账 `编程-1`(1233463551) 展开出的 `编程资料合集.rar`(1233463589)。
5. `res_download_url`（batchDownload）→ 对账 `win-x64-1.1.zip` 的 `d0` 直链 + 实际下载 6.5 MB PDF 校验 `%PDF`。
6. `get_stream_to_file` → 大文件不截断；加 `antispider` 检测（`Location` 含 `antispiderShowVerify` → 退避重试）。
7. `res_video_url` → 从 `objectshowpreview` 正则取 `video:s*"([^"]+)"` 再 `get_no_redirect` 拿 `Location`。

### 7.5 测试夹具（可直接写进 `#[cfg(test)]`）

```
对象：0e4a7499fff9be8b2afe8c20e26de1cf  → seg c4/dc/97, pdf 6544279 B, 100 页
对象：f08304de541932974781f9a0e352b816  → seg c7/ed/ae, pdf 329992 B (docx 转换)
对象：f498eeecce773d526ad40d93e41d37b6  → seg 17/34/ee, sd.mp4 10938787 B
资料：dataId 1230860397 / objectId fafcc08d441ca9f9fe355bbbef14e4f6 (zip, 可下载)
```

---

## 8. 未解/存疑（不要当成已知）

1. `/api/v2/media/info` 的**必填参数名**未定（`objectId`/`_token`/`puid` 组合都报"参数不完整"），未继续猜。
2. 视频 `hd.mp4` / `origin.mp4` 是否存在未证（未签名时统一 403，无法区分 404）。
3. `at_` 签名的**确切有效期上限**未测（仅知 > 65 s、< 1 天）。
4. 个人云盘的**文件列表 JSON 接口**未找到（页面服务端渲染；账号云盘为空，无法从渲染结果反推）。
5. `copy-to-cloud-disk` 成功后条目在 `/pcuserpan/index` 的呈现未抓（需云盘有文件后重抓）。
