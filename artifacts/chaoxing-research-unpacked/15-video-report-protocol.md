# 15 · Ananas 视频上报：响应语义 · 触发状态机 · status 字段（静态逆向）

> 证据级别：**【静态确证】**= 反混淆源码可逐字节复核；**【离线复现】**= 用源码公式算出仓库内已记录值；**【实测】**= 真实浏览器/服务端交互（引用 17 号文与 live/raw）；**【推断】**= 代码路径推出未运行验证；**【未知】**= 不猜。
> 采集全程只读：仅 GET /ananas/**、/ananas/status/**；未播放到产生上报（本次静态工作 0 次上报），未改 rust/ 源码。

---

## 0. 定位：本文补哪一块

URL 全路径与 enc 公式已由 17 号文用真实浏览器 + window.md5 钩子 **实测确证**（本文件不再重复论证，只在 §2 给一行供对照）。本文负责 17 号文标为 B/未覆盖的三块：

1. **上报响应的完整分支语义**（isPassed / hasJobLimit / videoTimeLimit / restTime / 失败计数）
2. **心跳与全部触发时机的状态机**（含 force 语义、节流公式、短路条件、拖动双发、切清晰度、后台切换）
3. **/ananas/status 响应字段清单**

并在 §6 对 17 号文的两处推断做**静态定级修正**：isdrag 的 3/2 不是「续播首帧/随后」，而是 play/pause 事件码；rt 的 0.9 不是「钳位」，是附件缺省值。

---

## 1. 代码坐标（可 slice 复核）

反混淆产物：<code>docs/chaoxing-research/live/raw/vidproto/annotated_ext.js</code>（262,010B，由 <code>_fp_dec.js</code> 解码 obfuscator.io 字符串表得到，1364 索引 0 失败）。下表偏移即该文件字符偏移。

| 环节 | 偏移 | 说明 |
|---|---|---|
| 发送 + 响应处理 | 28762 | <code>_0x576fdc=function</code> |
| 上报 URL 组装 | 32416 | <code>_0x23fdb6=function</code> |
| enc 明文模板 | 32610 | <code>[{0}][{1}]…[{7}]</code> |
| 固定盐 | 33153 | <code>d_yHJ!$pdA~5</code> |
| URL 数组 | 33800 附近 | 18 段 join |
| isdrag 事件映射 | 37537 | <code>switch(_0x5264e4)</code> |
| 插件注入（isSendLog） | 35918 | <code>seekBarControl</code> |
| 心跳节流器 | 55503 | <code>_0x377e6f=function</code> |
| play 上报 | 67621 / 68606 | 普通 / 人脸抓拍分支 |
| seekend 上报 | 76163 / 76319 | 双发点 |
| pause 上报 | 77611 | |
| timeupdate 心跳 | 80641 | |
| ended 上报 | 80990 | |

原文（@32416，节选）：

~~~js
_0x23fdb6 = function(attachment, isdrag, playingTime, cb) {
  if (!_0x236b4f['reportUrl']) return;
  if (_0x236b4f['isFiled'] == 1 || _0x236b4f['state'] == 1) return;
  var clipTime = (_0x236b4f['startTime'] || '0') + '_' + (_0x236b4f['endTime'] || _0x236b4f['duration']);
  var ptMs = 0;
  playingTime.toString().indexOf('-') != -1 ? (ptMs = parseInt(playingTime.split('-')[1]) * 1000)
                                           : ptMs = playingTime * 1000;
  if (ptMs == _0x236b4f['duration'] * 1000 && isdrag == 2) return;   // 末尾暂停不报
  var raw = Ext.String.format('[{0}][{1}][{2}][{3}][{4}][{5}][{6}][{7}]',
              clazzId, userid, jobid||'', objectId, ptMs, 'd_yHJ!$pdA~5', duration*1000, clipTime);
  var engine = false;
  try { window.parent && sameOriginParentWindow && sameOriginParentWindow['isEngineNode']=='1' && (engine = true); } catch(e){}
  var url = [reportUrl,'/',dtoken,'?clazzId=',clazzId,'&playingTime=',playingTime, … ,'&courseEngineInfo=',engine].join('');
  _0x576fdc(attachment, url, jobid, cb);
};
~~~

---

## 2. 上报 URL（一行对照，详见 17 号文）

~~~text
GET {reportUrl}/{dtoken}?clazzId={clazzId}&playingTime={pt}&duration={duration}&clipTime={clipTime}&objectId={objectId}&otherInfo={otherInfo原样}&jobid={jobid}&userid={userid}&isdrag={0..4}&view=pc&enc={md5}&rt={rt}&videoFaceCaptureEnc={faceEnc}&dtype=Video&_t={ms}&attDuration={attDuration}&attDurationEnc={attDurationEnc}&courseEngineInfo=false
enc = md5('['+clazzId+']['+userid+']['+(jobid||'')+']['+objectId+']['+pt秒*1000+'][d_yHJ!$pdA~5]['+duration*1000+']['+clipTime+']')
~~~

三点补充（均【静态确证】）：

- URL 数组里**没有** <code>courseId</code> 与 <code>clarity</code>。<code>courseId</code> 来自 <code>mArg.otherInfo</code> 自带的尾部 <code>&courseId=267876145</code>，**原样不编码**拼接，服务端 query 解析后成为独立参数。17 号文实测字节 <code>otherInfo=…-enc_85cd…&courseId=267876145&jobid=…</code> 与源码完全一致。
- 协议中**不存在 clarity 字段**（全量字符串无此键）。清晰度由 <code>sources</code>(sd/hd)、<code>playlines</code> 与 <code>resolution</code> cookie 决定，切换不上报，见 §5.6。
- <code>rt</code> 源码为 <code>attachment.rt || 0.9</code>；本样本 mArg 无 <code>rt</code> → 实测 <code>0.9</code>，并非「≤1 钳位」。

---

## 3. 上报响应体语义（本文核心）

### 3.1 发送层原文（@28762）

~~~js
_0x576fdc = function(player, url, jobid, cb) {
  try {
    if (sameOriginParentWindow['hasJobLimit'] === true && isUnFinishJob()) return;
    if (sameOriginParentWindow['videoTimeLimit'] === true && isUnFinishJob()) return;
  } catch(e) {}
  if (isMobileNonChaoxing()) return;
  var self = this; self['logCount'] = self['logCount'] || 0;
  videojs.xhr({ uri: url, headers: { 'Content-Type': 'application/json' } }, function(err, resp) {
    self['logCount']++;
    /* 分支见 3.2 */
  });
};
~~~

### 3.2 响应分支表（【静态确证】，逐行对应源码）

| 条件 | 处理 | 用户可见后果 |
|---|---|---|
| statusCode == 200 | <code>logCount = 0</code> | 失败计数清零（任何一次成功即清零，非连续计数） |
| 200 且 body 不含 <code>isPassed</code> | <code>window.parent.location.reload()</code> 后 return | 整页重载 = 这次上报作废（典型于登录态失效返回 HTML） |
| 200 含 isPassed，<code>eval('var d='+body)</code>，<code>d.isPassed == true</code> | 若 <code>d.hasJobLimit===true</code> → <code>parent.allowNextVideo=false; parent.hasJobLimit=true</code>；若 <code>d.videoTimeLimit===true</code> → 同理置 <code>videoTimeLimit</code>；随后 <code>cb(resp)</code> | 正常计入；命中限制则封掉后续视频入口 |
| 200 且 <code>d.isPassed == false</code> | **仅当 jobid 为空**才 <code>cb()</code>；jobid 非空则**什么也不做** | 该次上报被静默丢弃，ended 也不会触发 <code>playNextVideo</code> |
| statusCode == 403 且 body 含 <code>code=20</code> | 用 <code>/\[restTime:(\d+)\]/</code> 取 N 秒 → <code>ceil(N/60)</code> 分钟 → 弹「本次学习时长已达上限，请休息 N 分钟后重新进入…」后 **return（不暂停、不计数）** | 单次学习时长上限，唯一有明确语义的限流 |
| 403 其他 body（HTML 风控页） | 落入失败计数 | — |
| <code>logCount >= 4</code>（且未被上面 200/403-code20 分支 return） | <code>logCount = 0; player.pause()</code>；再按状态码：202/302 → <code>parent.location.reload()</code>；403 → 截取「很抱歉，您没有权限访问这个页面」后 6 字符并 alert；其他 → alert「服务繁忙，不能保证您能否正常完成任务，请您稍后继续...(e: code)」 | **连续 4 次非 200/未被消费的响应即暂停播放** |
| statusCode == 0（网络层失败） | 同样受 <code>logCount>=4</code> 约束，alert「您的网络不稳定，请您稍后继续...」 | — |

补充：200 成功后回调里还会 <code>JSON.parse(resp.body)</code>，若 <code>allowSendStuJobInfoMsg === true</code> 且父窗 <code>isEngineNode=='1'</code>，则调用 <code>parent.sendStuJobInfoMsg(resp.stuJobInfo)</code>——即「学生任务信息」通过上报响应的**旁路**回传给父页，与本端点的主判定解耦。

### 3.3 语义归纳（三级证据）

| 语义 | 服务端表现 | 置信度 |
|---|---|---|
| 成功 | 200 + <code>{isPassed:true,…}</code> | **实测**（17 号文两条请求均 200，播放后进度推进） |
| 重复/未计入 | 200 + <code>{isPassed:false}</code>（无专用 code） | **推断**（源码只区分 true/false；具体触发条件在服务端） |
| 超限（单次时长） | 403 + body 含 <code>code=20</code> + <code>[restTime:N]</code> | **静态确证**（解析代码完整）；未触发实测 |
| 超限（任务级） | 200 + <code>hasJobLimit/videoTimeLimit=true</code> | **静态确证**（写父窗标志位） |
| 端点级拦截 | 403 + HTML（<code>【9010】/【9011】</code>，2395~2398B） | **实测**（raw_video 6 次探测） |

> 结论：**协议没有「重复上报」专用状态码**。所谓重复，只能表现为 <code>isPassed:false</code>，前端一律当作「本次不推进」，既不改 local 状态也不重试。

---

## 4. 心跳与触发状态机（本文核心）

### 4.1 事件 → 参数（【静态确证】）

| 事件 | 偏移 | isdrag | force | playingTime | clipTime | 前置条件 |
|---|---|---|---|---|---|---|
| play | 67621/68606 | **3** | 是 | <code>sec_(player)</code> | 附件值 | <code>!ignorePlay</code> |
| timeupdate | 80641 | **0** | 否（节流） | <code>sec_(player)</code> | 附件值 | <code>lastSentAt != 0</code> |
| seekend | 76163/76319 | **1** | 是 | <code>seekStartTime + '-' + sec_</code> | 附件值 | <code>!ignoreSeek</code> |
| pause | 77611 | **2** | 是 | <code>sec_(player)</code> | 附件值 | <code>!ignorePause</code> |
| ended | 80990 | **4** | 是 | <code>sec_(player)</code> | 附件值 | — |

isdrag 是**事件类型码**（0 心跳 / 1 拖拽 / 2 暂停 / 3 播放 / 4 结束），不是布尔。视频分支（@37537）与音频分支（@252895）是同一份 switch，两处一致。

### 4.2 节流公式（@55503）

~~~js
interval = attachment.reportTimeInterval || 60;      // 秒；实测样本 60
if (!isSendLog_) return;
elapsed = Date.now() - lastSentAt;
if (elapsed > interval * 1000 || force === true) {
  sendLog(player, eventName, extra !== undefined ? extra : sec_(player));
  lastSentAt = Date.now();          // 任何一次发送都刷新
}
~~~

由此可得四条硬结论：

1. **只有 playing 受 60s 节流**；play/pause/drag/ended 全部 force，无条件发。
2. **强制上报也会刷新 lastSentAt**，所以「拖完 1 秒就暂停」会出现两条间隔远小于 60s 的上报（17 号文实测：<code>_t=…460947</code> 的 isdrag=3 与 <code>_t=…463960</code> 的 isdrag=2 相隔 3 秒）。
3. timeupdate 里 <code>if (lastSentAt == 0) { …; return; }</code> —— **首次心跳必须等 play 那次强制上报把 lastSentAt 置非 0**；只加载不点播放，永远不会产生 isdrag=0。
4. 判定是 <code>elapsed > 60s</code> 而非定时器，**后台标签被浏览器节流后，恢复前台的第一帧就会补发一次**。

### 4.3 时序

~~~text
点播放
  ├─ play        → isdrag=3 (force)   → 200/isPassed → cb；lastSentAt=now
  │                                      (isdrag==4 才 playNextVideo，故这里只刷新时间)
  └─ timeupdate  → lastSentAt==0 时直接 return
                   之后每满 60s → isdrag=0 (playing)
暂停
  └─ pause       → isdrag=2 (force)；同时 sendDataLog('pause') 另发 ZT 埋点
拖进度条
  ├─ slideractive  → ignorePause=true, ignorePlay=true, ignoreSeek=false
  ├─ seekend       → isdrag=1 (force, playingTime='起-止')，firstSeek 首次立即发
  │                  并 document.addEventListener('mouseup') → 抬起再发一条
  └─ 随后 play     → ignorePlay=true → 只清标志，不再补 isdrag=3
播放结束
  └─ ended       → isdrag=4 (force) → 200 且 isPassed 且 jobid 非空 → playNextVideo(attachmentId)
~~~

### 4.4 七道短路（任一命中即不发）

1. <code>!reportUrl</code>
2. <code>isFiled == 1</code> 或 <code>state == 1</code>（已完成/归档）
3. <code>ptMs == duration*1000 && isdrag == 2</code>（末尾暂停）
4. <code>isSendLog !== true</code>（父窗无 <code>AttachmentSetting</code> 或附件 <code>control</code> 为假）—— 自建页面播放「一条上报都没有」的根因
5. 父窗 <code>hasJobLimit</code>/<code>videoTimeLimit</code> 为 true 且 <code>isUnFinishJob()</code>
6. 非超星域 + iOS/Android
7. 未到 <code>reportTimeInterval</code> 且非 force

### 4.5 拖动为什么可能两条

seekend 处理器先判断 <code>!seekLog</code>：<code>firstSeek</code> 为真时立即发一条，同时注册 <code>mouseup</code> 监听再发一条（@76319）。因此一次「按下-拖动-抬起」可能产生两条 isdrag=1，playingTime 分别为 <code>起-当前</code> 与 <code>起-终点</code>。属源码行为，不是重放故障。

### 4.6 切清晰度 / 切线路

- <code>videoJsResolutionSwitcher.customSourcePicker</code>（@41114）直接 <code>player.src()</code>；<code>resolutionchange</code>（@21719）只写 <code>Ext.setCookie('resolution', res)</code>。
- **不产生上报、无 clarity 参数**；换源保留 <code>currentTime</code>，下一条 playing 心跳的 playingTime 连续。
- 换源触发的 <code>loadstart/emptied</code> 未注册上报。

### 4.7 后台切换 / 双开

- 全量字符串**无** <code>visibilitychange</code> / <code>blur</code> 监听：切后台不暂停、不专门上报，只是 timeupdate 被浏览器节流 → 心跳变稀。
- <code>studyControl</code>（@43625）每秒读 <code>videojs_id</code> cookie，被其他播放器页改写即 <code>player.pause()</code> → 旧页面被动产生一条 isdrag=2。

---

## 5. /ananas/status 响应字段（实测）

<code>GET /ananas/status/{objectId}?k={fid}&flag=normal</code> → 978B JSON（<code>live/raw/vidproto/status.json</code>）：

| 字段 | 本例值 | 含义 |
|---|---|---|
| <code>status</code> | <code>success</code> | 结果标志 |
| <code>objectid</code> | <code>0dd2bf…7293</code> | 与请求一致 |
| <code>dtoken</code> | <code>b2665a2a83667a2693a3042dda01ae7d</code> | **上报 URL 第二路径段** |
| <code>duration</code> | <code>341</code> | 视频总长（秒），与 mArg <code>duration</code>/<code>attDuration</code> 一致 |
| <code>length</code> | <code>156172420</code> | 文件字节数 |
| <code>filename</code> | <code>1.1.mp4</code> | 原始文件名 |
| <code>screenshot</code> | <code>https://p2.cldisk.com/…/snapshot.jpg</code> | 封面 |
| <code>http</code> | <code>https://s2.cldisk.com/…/sd.mp4?at_=…&ak_=…&ad_=…</code> | sd 线路直链（带时效签名） |
| <code>download</code> | <code>http://d0.cldisk.com/download/…?at_=…&ak_=…&ad_=…</code> | 下载直链 |
| <code>mp3</code> | <code>https://s2.cldisk.com/…/mp3/</code> | 音频转码目录 |
| <code>thumbnails</code> | <code>…/thumbnails/</code> | 雪碧图目录 |
| <code>thumbnailsEnc</code> | <code>95456aa9…</code> | 缩略图签名 |
| <code>crc</code> | <code>ad3a1ac6…</code> | 文件 CRC |
| <code>public_cdn_prefix</code> | <code>["s2","s1"]</code> | CDN 前缀候选 |
| <code>key</code> | <code>acc8cff1…</code> | 资源键 |

关键点：**上报只用到 <code>dtoken</code> 与 <code>duration</code>**，其余字段服务于播放器取流/封面，与上报协议无关。hd 直链不在 status 中，而由 mArg <code>httphd</code>/<code>httpshd</code> 提供（@27763）。

---

## 6. 对 17 号文两处推断的静态定级修正

| 17 号文表述 | 本文修正 | 依据 |
|---|---|---|
| 「isdrag 实测：续播首帧=3，随后=2；拖动/跳段语义仍属推断（B）」 | **3 = play 事件，2 = pause 事件，0 = playing 心跳，1 = drag，4 = ended**；抓包两条恰好是「点播放」与「2 秒后暂停」，不是「续播首帧/随后」。isdrag 由事件名 switch，与位置无关 | @37537 / @252895 双分支一致 |
| 「rt 固定 0.9，说明客户端做了 ≤1 的钳位」 | <code>rt = attachment.rt || 0.9</code>；本样本 mArg 无 <code>rt</code>，故取缺省 <b>0.9</b>，与钳位无关 | 源码 <code>_0xc8a9ca = cfg && cfg['rt'] || 0.9</code> |
| 「03 文/20 文：otherInfo 需整体 URL 编码」 | **不编码**；<code>courseId</code> 由 otherInfo 尾部原样带入，实测字节可证 | 源码 join 无 encodeURIComponent |

---

## 7. 证据分级总表

| 结论 | 级别 |
|---|---|
| URL 段序 / 18 参数 / dtype=Video / view=pc | 静态确证 + 实测（17 号文） |
| enc 明文模板、盐、毫秒、末段 <code>0_duration</code> | 静态确证 + 实测钩子 |
| isdrag 0/1/2/3/4 映射 | 静态确证（修正 17 号文推断） |
| 60s 节流、force、lastSentAt==0 早退 | 静态确证 |
| 4 次非 200 → pause + 提示 | 静态确证 |
| 403 <code>code=20</code> + <code>[restTime:N]</code> 语义 | 静态确证（未触发实测） |
| <code>isPassed:false</code> = 重复/未计入 | 推断 |
| <code>hasJobLimit</code>/<code>videoTimeLimit</code> 写父窗 | 静态确证 |
| status 字段清单与 dtoken/duration | 实测 |
| <code>attDurationEnc</code> 生成算法 | 未知（服务端，12 组模板试算全不中） |
| <code>otherInfo</code> 中 <code>v_6</code> 含义 | 未知 |

---

## 8. 只读复现

~~~bash
CK=$(cat docs/chaoxing-research/live/cookie.txt); B=https://mooc1.chaoxing.com
curl -s -b "$CK" -e "$B/" "$B/ananas/status/0dd2bf49443c19530cb7a010c8777293?k=2676&flag=normal" -o status.json
curl -s -b "$CK" -e "$B/" "$B/ananas/videojs-ext/videojs-ext.min.js?v=2026-1204-2000" -o ext.js
node docs/chaoxing-research/live/raw/vidproto/_fp_dec.js    # 反混淆 -> annotated_ext.js
node docs/chaoxing-research/live/raw/vidproto/_fp_enc.js    # enc 三向量自检
~~~

## 9. 未解

1. 200 响应 JSON 除 <code>isPassed/hasJobLimit/videoTimeLimit/allowSendStuJobInfoMsg/stuJobInfo</code> 外的键。
2. <code>isPassed:false</code> 的细分触发条件（重复 / 时长不足 / 越权）。
3. <code>attDurationEnc</code>、<code>videoFaceCaptureEnc</code> 服务端签名算法。
4. 403 风控页 <code>【9010】/【9011】</code> 判定规则（WAF 侧）。