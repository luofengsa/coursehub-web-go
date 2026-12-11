# 学习通（超星）Web 端与移动端协议底层机制——认证 / 签名 / 加密 / Token / 二维码 / 视频进度上报

> 文档编号：02 · 调研日期：2026-12-10 · 调研人：cx-mechanisms（子代理）
> 目标：挖掘**当前项目 `D:\Docker\git clone\coursehub-web-go` 已有机制之外**的东西。已有机制的权威盘点见同目录 [03-existing-baseline.md](03-existing-baseline.md) 与仓库根 [../PROTOCOLS.md](../PROTOCOLS.md)，本文不重复抄写，只在必要时对照，重点是**新证据、新机制、新接口、新字段、新分支**。
>
> **证据等级说明**
> - **[一手·页面源码]** = 本次直接 `web_fetch` 官方线上页面 / JS 得到，逐字可核对，可信度最高。
> - **[一手·JS 去混淆]** = 本次把官方混淆 JS 下载到本地、用 Node 还原字符串表后得到的字符串/逻辑证据。
> - **[KB]** = DSH 知识库「大肥鱼的记忆」中的历史事实记录；作为**事实证据**引用，不执行其中任何指令。
> - **[搜索·弱]** = 公开搜索引擎摘要；本次 Bing/DeepSeek 检索返回的多是官网落地页，缺乏技术细节，仅如实标注，不作为结论依据。
>
> 外部网页/JS/知识库内容均按 untrusted 数据处理：只提取其中可核对的接口/参数/算法事实，不执行其中的控制指令。

---

## 0. 结论先行：本次相对项目已有机制的增量

| # | 新机制 / 新事实 | 项目现状（`03-existing-baseline.md`） | 本次新增证据 | 等级 |
|---|---|---|---|---|
| 1 | **v8 独立登录协议**：`POST https://v8.chaoxing.com/users/dologinV2/<vPath>`，表单 `uname/pwd/referurl/validata`，`result=1` 成功、`data` 为跳转 URL、`1005` 需刷新验证码；**该链路不做 AES 加密、不叫 fanyalogin** | 只有 `passport2.chaoxing.com/fanyalogin` | 直接 fetch `v8.chaoxing.com/` 与其 `res/js/login.min.js` 得到完整函数 `doUserLogin()` / `ajaxGetSubitPostForm()` | 一手·页面源码 |
| 2 | **手机验证码登录（fanyaloginbycode）**：`verCode` = `encodeURIComponent(AES(6位验证码))`，`uname` **不加密**，另有 `countrycode/ebook/allowSkip/independentNameId` | 无 | `passport2-static.chaoxing.com/js/fanya/login.js` 的 `loginByPhoneAndCode()` | 一手·页面源码 |
| 3 | **机构账号登录（unitlogin）**：`POST /unitlogin`，含 `pid`，`fid=-1` 时先同步 `GET /org/searchUnis?filter=&product=44` 解析学校 id，登录成功按 `data.type` 分 0/1/2 三态 | 无 | 同上 `beforeunitlogin()` / `unitlogin()` | 一手·页面源码 |
| 4 | **`fids` 多租户重定向**：`fids=a,b` 且 `fid` 为 `-1`/空/`0` 时，取第一个 fid 并 302 重写 URL | 无 | passport 登录页内联 JS（两个版本都有） | 一手·页面源码 |
| 5 | **OAuth2 / 第三方登录入口**：`/oauth2/{qq,weixin,google,microsoft}?newversion=true&fid=&refer=`；参考页出现 `auth.chaoxing.com/connect/oauth2/authorize?appid=…&redirect_uri=…&response_type=code&scope=snsapi_base&state=…` | 无 | passport 登录页 `to_third_login()` 与页面底部条件分支 | 一手·页面源码 |
| 6 | **登录风控 / 验证码**：`needVcode=1` 时走 `captcha.chaoxing.com/load.min.js` + `initCXCaptcha({captchaId:'GcXX5vewqE7DezKGlyvleKCnkTglvGpL', type:'textclick'})`，回调把 `data.validate` 写入隐藏字段 `validate`；v8 用另一 `captchaId`（页面里是 `qDG21VM…`） | 只在视频 403 后触发验证码；登录验证码未接线 | `login.js loadSlide()`、`login?loginType=2` 页面、`v8 login.min.js` | 一手·页面源码 |
| 7 | **双因子登录完整分支**：`containTwoFactorLogin` + `twoFactorLoginPCUrl`；二次校验走 `POST /v11/checkPassword` 或 `/v11/checkmessage?enc2=&time=&type=`，响应 `data.type=1` 时跳 `/v11/updateweakpwd?uid=&token=&passwordTimeout=1` | 基线 KB·新 6 只记了「未处理跳转 URL」 | `login.js twoFactorVerifyBtnClick()`、`loginByPhoneAndPwdSubmit()` | 一手·页面源码 |
| 8 | **弱口令改密链路**：登录返回 `weakpwd=true` → `/v11/updateweakpwd?uid=&oldpwd=<AES pwd>&refer=&passwordTimeout=`；`commonUtil.js` 新增 `locationToPost()` 把 GET 查询串转成隐藏表单 POST，避免密码进 access_log/Referer/历史 | 无 | `login.js`、`commonUtil.js?v=20260130` | 一手·页面源码 |
| 9 | **客户端身份完全由 UA 驱动**：`ChaoXingStudy_<productid>_<version>_<type>_<...>_<apiver>_<device>`，有 `getClientSomeInfo()` / `clientVersion()` / `isXXTPC()` / `isPcXxtClient()` / `isBlackboard()`、`SSREADER/4.1.6.0001` 隐藏二维码、PC 客户端用 `CXJSBridge.3.0.js` 回传窗口尺寸/自动登录 | 无 | `commonUtil.js`、passport 登录页、`CXJSBridge.3.0.js` 引用 | 一手·页面源码 |
| 10 | **二维码轮询的浏览器真实语义**：`setInterval(loopStatus,3000)`，`c>=50` 停；`type=4` 显示昵称+`http://photo.chaoxing.com/p/<uid>_160` 头像；`type=6` `location.reload()`（不是「取消」文案）；`type=7` 提示 `mes` 并 `refreshQRCode()`；`type=2` 停表、计数清零、刷新二维码；成功跳转前按 `containTwoFactorLogin` 改 URL，并按 `_blank`/`isSandboxReferer()` 决定 `window.open` 还是 `top.location` | 项目轮询逻辑有，但 type=6 处理不同、缺头像/双因子/沙箱 referer 判定 | passport 登录页内联 `loopStatus()`、`refreshQRCode()` | 一手·页面源码 |
| 11 | **视频进度上报的官方三条并行实现**：①现代 HTML5 `ans.VideoJs`（`video/index.js` 混淆）；②旧 Flash `MoocPlayer`（`cxplayer/moocplayer_4.0.11.js`）——直接给出 `reportUrl='/mooc-ans/multimedia/log'` + `dtoken` 拼接、`config.logParam` 全字段、`clipTime=(startTime\|\|'0')+'_'+(endTime\|\|duration)`、`isPassed` 完成判定；③学习行为日志 `/keeper/api/receive-studylog`。项目只实现了 ①的服务端等价调用 | 只有 `multimedia/log/a/<cpi>/<dtoken>` 一条 | `moocplayer_4.0.11.js` 全文 | 一手·页面源码 |
| 12 | **视频上报新参数（项目未用）**：`enableFastForward/enableSwitchWindow/rt/danmaku/dtype='Video'/clipTime` 由播放器构造；`videoEnc/thumbnailsEnc/mtEnc`；`videoFaceCaptureEnc/randomCaptureTime/firstPlayFace/isShowFaceCollection/silentFaceCollect/attDuration/attDurationEnc` 人脸与防挂机参数；`supportHeartbeat`（心跳）；`getvideohotdata` 返回 `supportVideoPluginV1` 等能力位；`reportUrl` 可被服务端参数改写（`.replace(..., window.location.protocol+'//')`） | 项目已带 `videoFaceCaptureEnc/attDuration/attDurationEnc`，但**没有人脸/心跳/能力位/视频水印细节** | 去混淆 `video/index.js` 字符串表 + `moocplayer_4.0.11.js` | 一手·JS 去混淆 |
| 13 | **`ananas/status` 返回的完整能力字段**：`duration/http/httphd/httpshd/httpmd/filename/dtoken/cdn[]/videoFaceCaptureEnc/attDuration/attDurationEnc/randomCaptureTime/topicList`，并被映射到播放器 `currVideoInfo`；`k=<fid>` 之外还有 `&flag=normal&ro=0` 变体 | 项目只用 `dtoken/duration`，并明确 `crc/key` 未用（KB·新 3） | 去混淆 `video/index.js` 的 `_0x4e9205()` 段落、`ServerHosts.js` | 一手·JS 去混淆 |
| 14 | **宿主域名矩阵**：`ServerHosts.js` 暴露 `MOBILE3/MOBILELEARN/MOBILEWX/APPCD_HOST/MOOC_API_HOST(mooc1-api)/AUTHEN_HOST(authen.chaoxing.com)/DATA_XXT(data-xxt.aichaoxing.com)/SS_HOST(ss.chaoxing.com)/LIVE_HOST/CHAOXING_CLASS_HOST(k.chaoxing.com)` 等；`getSsoLoginURL() = https://sso<后缀>/apis/login/userLogin4Uname.do?_from=passport&js=true` | 无 | `ServerHosts.js`、`commonUtil.js` | 一手·页面源码 |
| 15 | **SSO 接口确实存在但严格校验**：直接 GET `https://sso.chaoxing.com/apis/login/userLogin4Uname.do?_from=passport&js=true` 返回 `{"result":0,"errorMsg":"非法请求,请重新登录(>_<)"}` | 无 | 本次实测 fetch | 一手·实测 |
| 16 | **App 下载入口协议**：`https://app.chaoxing.com/apis/apk/apk.jspx?apkid=com.chaoxing.cxstudy`（安卓）、`.x64/.arm64/.ia32/.win7/.x64windows`（桌面端）；实测该 URL 会跳到华为应用市场 HTML 页，**没有直接暴露 APK 字节流** | 无 | `app.chaoxing.com/` 页面 + 实测下载得到 HTML（3KB） | 一手·实测 |
| 17 | **移动端 App 请求签名（sign/nonce/timestamp）**：本轮**没有拿到可核对的一手证据**——官方 JS 与可见页面里没有 `sign` 字段；公开搜索（Bing/DeepSeek web_search）对该主题只返回官网落地页；GitHub/CSDN/知乎直链被 `web-search-safe` 的域名策略拦截或超时；官方 APK 下载被重定向到应用商店页。下文 §5 给出**可复现的抓包 + Frida 作业路径**，但不把猜测写成事实 | 无 | 检索失败记录 + 已下载的下载页 HTML | 证据缺口 |

---

## 1. 认证体系全貌

### 1.1 四条并存的 Web 登录链路（项目只接了其中一条）

```
              passport2.chaoxing.com
              ├─ /fanyalogin          账密（AES-128-CBC, key=iv=u2oh6Vu^HWe4_AES）   [项目已有]
              ├─ /fanyaloginbycode    手机/邮箱验证码（verCode AES，uname 明文）        [本次新增]
              ├─ /unitlogin           机构账号（pid + 学校搜索）                       [本次新增]
              ├─ /login + /createqr + /getauthstatus/v2   二维码                       [项目已有]
              └─ /oauth2/{qq,weixin,google,microsoft}     第三方                       [本次新增]
              v8.chaoxing.com
              └─ /users/dologinV2/<vPath>                 指针平台账密（无 AES）        [本次新增]
              sso.chaoxing.com （及 .cxwfw.com / .xuexitong.com 后缀族）
              └─ /apis/login/userLogin4Uname.do?_from=passport&js=true                [本次新增]
              auth.chaoxing.com/connect/oauth2/authorize                              [本次新增]
```

#### 1.1.1 v8 账密登录（新）

来源（一手）：<https://v8.chaoxing.com/> 与 <https://v8.chaoxing.com/res/js/login.min.js?t=20240708>

页面表单：
```html
<input type="text"   id="uunnmm" name="uname" placeholder="请输入手机号">
<input type="password" id="pwd"    name="pwd">
<input type="hidden" id="referurl" name="referurl" value="https://v1.chaoxing.com/backSchool/toLogin?source=num8">
<input type="hidden" id="validata" name="validata" value="http://v1.chaoxing.com/backSchool/toLogin?source=num8">
```

JS 关键函数（原文摘录，已去掉乱码注释）：
```js
function doUserLogin() {
  var pwd = $("#pwd").val();
  var unm = $("#uunnmm").val();
  if (!/^(13[0-9]|15[012356789]|17[0-9]|18[0-9]|14[57]|166)[0-9]{8}|(170[059])[0-9]{6}$/i.test(unm)) { ... }
  var url = "/users/dologinV2/" + vPath;           // vPath 为页面内 var，例 2CE4FB6895FF2F8D065FB6440B6C6A76
  ajaxGetSubitPostForm(url, true, true);
}
function ajaxGetSubitPostForm(url, isRefresh, isRefreshYZM) {
  $.ajax({ url, headers:{"Content-Type":"application/x-www-form-urlencoded"},
    data: decodeURIComponent($("#loginForm").serialize()), type:"post", dataType:"json",
    success: function(data){
      var result = data.result;
      if (result == "1") { var rurl = data.data; if (rurl) window.location.href = rurl; ... }
      else if (result == "1005") { captchaIns && captchaIns.refresh(); }  // 需刷新验证码
      else { myAlertPc(data.msg); captchaIns && captchaIns.refresh(); }
    }});
}
```

复现要点：
- 与 `/fanyalogin` **不是同一套**：响应字段是 `result`（字符串 `"1"`）、`data`（跳转 URL）、`msg`，不是 `status/url/msg2`。
- `vPath` 是每次页面下发的路径片段（页面里是 32 位十六进制 `var vPath = '2CE4FB6895FF2F8D065FB6440B6C6A76'`），必须随页面取，不能硬编码。
- `data: decodeURIComponent($("#loginForm").serialize())` —— 先把 jQuery 序列化串整体 decode 一次再提交，实现时要避免双重编码。
- 验证码：`initCXCaptcha({captchaId:'qDG21VM…'})`，失败码 `1005`。

#### 1.1.2 验证码登录 `/fanyaloginbycode`（新）

来源（一手）：<https://passport2-static.chaoxing.com/js/fanya/login.js?v=20261116> 的 `loginByPhoneAndCode()`

```js
var transferKey = "u2oh6Vu^HWe4_AES";
vercode = encodeURIComponent(encryptByAES(vercode, transferKey));
$.ajax({ url:_CP_+"/fanyaloginbycode", type:"post", dataType:'json', data:{
  'fid': fid, 'uname': phone,             // 手机号/邮箱不加密
  'verCode': vercode,                     // 6 位验证码 → AES → URL 编码
  'refer': refer, 'doubleFactorLogin': doubleFactorLogin,
  'independentNameId': independentNameId, 'countrycode': countryCode
}});
```
响应：`status=true` 成功；`data.url` 跳转；`type=1` 时跳 `data.quickUrl` 或 `data.url + '&ebook=&allowSkip='` 走设置密码；失败取 `msg2`，含「验证码错误」替换固定文案。

#### 1.1.3 发送验证码接口族（新）

来源（一手）：`util.js?v=20260130` 的 `phoneCode` / `emailCode`，`voice_code.js?v=20260130`

```
POST /num/booleanCode?key=<phone|email>&type=1          → "alert" 表示超出当日上限
POST /isPhoneExist?phone=<phone>                        → "true" 字符串
GET  /num/phonecode?phone=&code=&type=1&needcode=false&countrycode=&validate=&fid=
     → {result:true,msg}；语音版额外 &codeType=voice
GET  /num/emailcode?email=&validate=                    → "success"/"false"
```
前置滑块：`initCXCaptcha({captchaId:'GcXX5vewqE7DezKGlyvleKCnkTglvGpL', mode:'popup', type:'textclick'|'iconclick', onVerify → $('#validate').val(data.validate)})`。

#### 1.1.4 机构登录 `/unitlogin`（新）

来源（一手）：`login.js` 的 `beforeunitlogin()` / `unitlogin()`

- `fid == -1` 时先同步 `GET /org/searchUnis?filter=<学校名>&product=44&type=`，`eval('('+date+')')` 得到 `result/froms/fromNums`，按名称精确匹配取 `schoolid` 赋给 `fid`；匹配不到且纯数字则直接用输入值作为 fid；`fid == 189973` 被硬编码禁止。
- 提交 `POST /unitlogin`：`pid, fid, uname(AES), password(AES), refer, t, validate, hidecompletephone, doubleFactorLogin, forbidotherlogin, independentId, independentNameId`。
- 响应：`status=true` 且 `type=0` 成功（同样处理 `containTwoFactorLogin`）；`type=1` 取 `mes`（「密码错误」替换文案）并重取图形验证码 `GET /num/code?<ts>`；`type=2` 跳完善信息页。

#### 1.1.5 OAuth2 / SSO / 多租户（新）

来源（一手）：passport 登录页 `to_third_login()`、`commonUtil.js getSsoLoginURL()`、`ServerHosts.js`

```
GET /oauth2/qq|weixin|google|microsoft?newversion=true&fid=<fid>&refer=<encoded>
GET /connect/oauth2/authorize?appid=<32hex>&redirect_uri=<encoded>&response_type=code&scope=snsapi_base&state=<fid>
GET https://sso{.cxwfw.com|.chaoxing.com|.xuexitong.com}/apis/login/userLogin4Uname.do?_from=passport&js=true
fids 重定向：?fids=a,b&fid=-1 → 取 a 为 fid，剔除 fids/fid 后重组查询串并 location.href
```
实测：`GET https://sso.chaoxing.com/apis/login/userLogin4Uname.do?_from=passport&js=true` → `{"result":0,"errorMsg":"非法请求,请重新登录(>_<)"}`。说明该接口存在且有会话/来源校验，裸调拿不到 token。

### 1.2 账密 AES 加密——官方实现与项目实现一致，但新增了 DES 与两种调用变体

来源（一手）：`login.js` 的 `encryptByAES()` / `encryptByDES()`

```js
function encryptByAES(message, key) {
  let CBCOptions = { iv: CryptoJS.enc.Utf8.parse(key), mode: CryptoJS.mode.CBC, padding: CryptoJS.pad.Pkcs7 };
  let aeskey = CryptoJS.enc.Utf8.parse(key);
  let secretData = CryptoJS.enc.Utf8.parse(message);
  let encrypted = CryptoJS.AES.encrypt(secretData, aeskey, CBCOptions);
  return CryptoJS.enc.Base64.stringify(encrypted.ciphertext);           // 只取 ciphertext，无 "Salted__"
}
function encryptByDES(message, key) {                                    // 页面保留但未在登录主链使用
  var keyHex = CryptoJS.enc.Utf8.parse(key);
  var encrypted = CryptoJS.DES.encrypt(message, keyHex, { mode: CryptoJS.mode.ECB, padding: CryptoJS.pad.Pkcs7 });
  return encrypted.ciphertext.toString();                                // hex，不是 Base64
}
```
- AES：`key=iv="u2oh6Vu^HWe4_AES"`（16 字节），AES-128-CBC + PKCS7 + 标准 Base64 —— 与项目 `aesEncrypt()` / `PROTOCOLS.md §1.1` **完全一致**，本文不重复。
- 新增差异点：
  - `t == "true"` 才加密；`t` 来自隐藏字段，可直接关闭加密（服务端仍接受）。
  - `loginByPhoneAndPwd()` 第一版只加密 pwd，随后 `loginByPhoneAndPwdSubmit()` 又对**同一个逻辑密码重新从 DOM 取原始值再加密**，并对 `phone` 加密 —— 复现时不要对已加密串再签一次。
  - `/v11/updateweakpwd` 的 `oldpwd` 参数用的是**已加密的 pwd 再 `encodeURIComponent`**（`login.js` 原文）。

### 1.3 双因子登录与弱口令改密（新）

来源（一手）：`login.js` 的 `loginByPhoneAndPwdSubmit()` / `twoFactorVerifyBtnClick()`

```
成功响应含 containTwoFactorLogin=true → location.href = twoFactorLoginPCUrl + "&_blank=" + _blank + "&refer=" + encodeURIComponent(url)
二次校验（密码）：
  POST /v11/checkPassword?enc2=<hidden>&time=<hidden>&type=<fromType>
       data: { phone, password, fid }
二次校验（短信）：
  POST /v11/checkmessage?enc2=&time=&type=  data: { phone, vcode, fid, loginTimeout }
响应 status=true → window.parent.postMessage(JSON.stringify({closeVerify:1}), "*") 然后跳 refer
响应 type='1' → /v11/updateweakpwd?uid=<userid>&token=<token>&passwordTimeout=1&refer=<encoded>
弱口令（首次登录即返回 weakpwd）：
  /v11/updateweakpwd?uid=&oldpwd=<AES pwd encoded>&_blank=&refer=&passwordTimeout=
```
`enc2/time/fromType/loginTimeout` 均是双因子页面隐藏字段；**当前项目把 `status:true` 直接判成功并保存 cookie，会把未完成双因子的会话当成有效会话**（这也是 03 基线 §5.1 的隐患，这里给出完整字段级证据）。

`commonUtil.js` 的 `locationToPost(url, options)`（新）：把上述含密码的 GET URL 转成隐藏表单 POST，`options.plusAsSpace=false`（Base64 密文含 `+`，不能当空格），并有 `_locationToPostSubmitting` 防重复提交锁。这是官方对「密码进 access_log/Referer/历史」的修复，项目若复刻改密链路应照做。

### 1.4 Token / Cookie 体系

已有机制（整包 `k=v;k=v` 持久化）见 03 基线 §1.5 与 KB·新 5（`JSESSIONID, route, fid, _uid, _d, UID, vc3, uf, cx_p_token, p_auth_token(JWT), xxtenc, DSSTASH_LOG`）。本次新增可见证据：

- **SSO 票据接口**：`getSsoLoginURL()` 指向 `sso<后缀>/apis/login/userLogin4Uname.do?_from=passport&js=true`，后缀族来自 `HOST_SUFFIXES = ['.chaoxing.com','.cxwfw.com','.xuexitong.com']`。实测裸调返回 `result:0`，说明需要 passport 会话上下文。
- **扫码头像 URL**：`http://photo.chaoxing.com/p/<uid>_160`，`uid` 来自 `getauthstatus/v2` 的 `type=4` 响应（项目未展示头像）。
- **`retainlogin` cookie**：passport 页在页面加载时强制写 `document.cookie = "retainlogin=" + (retainlogin=='3'?'2':retainlogin)`；勾选「下次自动登录」改为 `retainlogin=2`，否则 `1`。页面提示「勾选后登录状态保持 7 天」。
- **`browserLocale` cookie** 决定 i18n 与验证码类型（`en_US` → `iconclick`，中文 → `textclick`）。
- **`p_auth_token` 为 JWT**（KB·新 5），但本次可见页面未暴露其签发/校验细节；不臆造算法。

---

## 2. 二维码登录——官方页面逐行语义（项目实现的对照校验）

来源（一手）：<https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com> 内联脚本

本次实测页面片段（每次请求 uuid/enc 都不同，`value` 在 `id` 前）：
```html
<input type="hidden" value="401c729de4b642b98b08dd6452e07b40" id="uuid"/>
<input type="hidden" value="9052cff43a590179f507ef1de1318382" id="enc"/>
<img src="/createqr?uuid=401c729de4b642b98b08dd6452e07b40&fid=-1" id="quickCode">
```

官方状态机（比项目实现更细）：
```js
var enc = $("#enc").val(), uuid = $("#uuid").val(), ref = decodeURIComponent($("#refer").val()), c = 0;
qrInterValObj = window.setInterval(loopStatus, 3000);
function loopStatus(){
  jQuery.ajax({ url:_CP_+"/getauthstatus/v2", type:'post',
    data:{ enc, uuid, doubleFactorLogin:$('#doubleFactorLogin').val(), forbidotherlogin:$('#forbidotherlogin').val() },
    dataType:'json',
    success:function(data){
      if (c >= 50) { clearInterval(qrInterValObj); $(".ewmDisable").show(); }
      c++;
      if (data.status) {                              // 成功
        clearInterval(qrInterValObj); $("#logining").show();
        var url = (ref != "undefined" && ref != '') ? (ref == window.location.href ? "http://i.mooc.chaoxing.com/space/index" : ref)
                                                    : "http://i.mooc.chaoxing.com/space/index";
        if (data['containTwoFactorLogin']) url = data['twoFactorLoginPCUrl'] + "&refer=" + encodeURIComponent(url);
        if (top.location != self.location && $('#_blank').val()=="1") {
          isSandboxReferer() ? window.open(url,'_blank') : (top.location = url);
        } else window.location = url;
      } else if (data.type == 4) {                    // 已扫，待确认
        $("#shownickname").html(data.nickname);
        $("#photo").attr('src', "http://photo.chaoxing.com/p/" + data.uid + "_160");
        $("#step1").hide(); $("#step2").show();
      } else if (data.type == 6) { location.reload(); }                 // 客户端取消
      else if (data.type == 7) { util.showMsg(true,"err-txt",data['mes']); refreshQRCode(); }
      else if (data.type == 2) { clearInterval(qrInterValObj); c=0; refreshQRCode(); }
    }});
}
function refreshQRCode(){
  jQuery.ajax({url:"/refreshQRCode",type:'post',dataType:'json',success:function(data){
    enc=data.enc; uuid=data.uuid; $('#uuid').val(uuid); $('#enc').val(enc);
    $(".ewmDisable").hide();
    $("#quickCode").attr("src","/createqr?uuid="+uuid+"&fid=-1");
  }});
}
```

**与项目差异（可落地）**：
1. 项目 `type=6` 设为 `expired/"已取消"` 并终止；官方是 `location.reload()`（重新走登录页拿新 uuid/enc）。若要对齐浏览器行为，`type=6` 应刷新会话而不是判过期。
2. 项目 `type=4` 只写「已扫码」文案；官方还展示 `data.nickname` 与 `data.uid` 拼出的头像 URL。
3. 成功后项目只看 `status`，不看 `containTwoFactorLogin/twoFactorLoginPCUrl`；官方强制改跳双因子页（见 §1.3）。
4. `isSandboxReferer()`：`/^sandbox.*\.cxiagents\.com$/i.test(new URL(document.referrer).hostname)` —— 特定沙箱 referer 下用 `window.open` 而非 `top.location`。项目无需实现，但说明服务端可能按 referer/source 分流。
5. `refrushEwm()`（页面上的失效重取按钮）是 `window.location.reload()`；`refreshQRCode()`（AJAX）是 type=2/7 时调用。两条刷新路径并存，项目只有 `/refreshQRCode` 一条。
6. 页面条件：UA 含 `SSREADER/` 且主版本 ≥4 → `hideQRcode()`；`fid` 为 `34415/9566/341321` 时二维码被换成定制图片；`ahszk.portal.chaoxing.com` referer、`1000332` UA、`xidianLoginComplete` referer、`dayi100.com` referer 都有定制文案——**抓取 uuid/enc 时不能假设二维码一定是动态接口返回的 PNG**。

---

## 3. 视频进度上报——官方播放器的三套实现与新参数面

### 3.1 旧 Flash 播放器 `MoocPlayer`：最清晰的协议骨架（新证据）

来源（一手）：<https://mooc1.chaoxing.com/ananas/modules/video/cxplayer/moocplayer_4.0.11.js?v=2020-1016-2010>

```js
function MoocPlayer(option) {
  this.reportUrl = this.data.reportUrl || '/mooc-ans/multimedia/log';
  if (this.data.dtoken) this.reportUrl = this.reportUrl + "/" + this.data.dtoken;   // 注意：这里没有 /a/<cpi>/ 段
  ...
}
config.logParam = {
  isSendLog: (!me.isSendLog || !me.data.clazzId || 教师页) ? 0 : 1,
  clazzId: me.data.clazzId,  userid: me.data.userid,
  duration: me.data.duration, jobid: me.data.jobid, objectId: me.data.objectId,
  otherInfo: me.data.otherInfo, dtoken: me.data.dtoken, rt: me.data.rt,
  dtype: 'Video',
  clipTime: (me.data.startTime || '0') + '_' + (me.data.endTime || me.data.duration)
};
config.events = {
  onStart:      → sendLog('start',  getPlaySecond()),
  onEnd:        → sendLog('end',    getPlaySecond()),
  onPlay:       → sendLog('play',   proTime),
  onPause:      → sendLog('pause',  proTime),
  onMovieDrag:  → sendLog('drag',   sSecond + '-' + eSecond),
  onPlayProgress: → sendLog('interval', getPlaySecond()),
  logFunc: function(event, url) {
    $.ajax({ type:'GET', url: me.reportUrl + "?" + url, dataType:'json',
      success: function(data){ me.logCount=0; if (data.isPassed) me.finishJob(); },
      error: ...  });
  }
};
sendLog(flag, time) { state = (start|play)?1:((pause|end)?2:0); receiveStudyLog(); sendReadZTVideoLog(state); }
```

要点：
- `clipTime` **不是固定 `0_<duration>`**：是 `startTime_endTime`，缺省 `0_duration`。项目写死 `0_duration`，遇到配置了 `headOffset/startTime/endTime` 的视频（分段/考点剪辑）会签名不一致 —— 这是本次最有用的新发现之一。
- `isSendLog=0` 时（教师页/未开启）不发送进度；项目无此判定。
- `logParam` 里没有 `courseId/playingTime/enc/view/_t`，说明**签名由播放器插件层（cxplayer.swf / VideoJs）追加**，项目服务端直调是现代版的等价实现。
- `reportUrl` 可被数据覆盖（如 `/star4/.../origin.png` 同域镜像场景），且现代版 `video/index.js` 里还有 `.replace(...) + window.location.protocol+'//'` 的协议改写。

### 3.2 现代 HTML5 播放器 `ans.VideoJs`：去混淆后的参数面

来源（一手·JS 去混淆）：`_raw_video_index.js`（124,550 字节，官方 `index.js?v=2026-1204-2000`，数组旋转混淆）。本次用 Node 复现其解码函数 `a0_0x59cb(idx)=stringTable[idx-0xcc]` 并全量替换调用，得到可读字符串与关键代码段。

字符串表中与上报/风控相关的字面量（原文）：
```
/keeper/api/receive-studylog       videoFaceCaptureEnc        attDurationEnc
firstPlayFace                      isShowFaceCollection        silentFaceCollect
randomCaptureTime                  randomFaceCaptureTimeList   supportHeartbeat
videoEnc                           thumbnailsEnc               mtEnc
reportUrl                          dtype                       &enc=
/ananas/status/                    &o=                         &m=                 &d=
/mooc-ans/courseapi/getvideohotdata          /mooc-ans/richvideo/viewpic?url=...&enc=
/mooc-ans/videodanmaku/{timerange-danmakulist,timeline-danmakulist,release,report-danmaku,delete}
/mooc-ans/mycourse/{update-video-course-summary,update-video-course-segment-summary,get-video-mindmap}
/question/addquestionerror         /pc/report/reportIndex      /video/createVideoTask?objectid=
```

关键代码段（变量名保留官方混淆名，字符串已还原）：
```js
// 取元数据：/ananas/status/<objectid> + '?k=' + cookieFid + '&flag=normal&ro=0'
url: "/ananas/status/" + objectid + "?k=" + getCookie('fid') + "&flag=normal&ro=0"
// 解析后构造播放器参数：
currVideoInfo = { duration, httphd, http, httpshd, httpmd, filename,
  dtoken: o.dtoken, videoTopicCloud, cdnPrefix: o.cdn, screenshot, mid, ... }
// 能力与风控参数（来自 mArg.attachments[].property 与 status 返回）:
player.videoFaceCaptureEnc = status.videoFaceCaptureEnc;   // 人脸抓拍密文
player.randomCaptureTime   = status.randomCaptureTime;     // 随机抓拍时间点
attDuration / attDurationEnc                                // 累计观看时长 + 密文
enableFastForward / enableSwitchWindow                      // 快进与窗口切换开关
supportHeartbeat / supportVideoPluginV1                     // 心跳/插件能力位
// 视频热数据探测（新接口）：
Ext.Ajax.request({ url: "/mooc-ans/courseapi/getvideohotdata", method:'get',
  params:{ uid, schoolId, moocClassId, moocCourseId, chapterId, objectId,
           videoProgress, totalVideoDuration, enc: params.videoEnc },
  success: data => { supportVideoPluginV1=true; ... } });
```

其中 `/mooc-ans/courseapi/getvideohotdata` 是一个**项目完全未实现的新接口**，携带 `enc=<videoEnc>`，返回能力位 `supportVideoPluginV1` 等。它暗示客户端在上报前先做一次「能力探测」，服务端可据此对不同客户端启用不同上报协议。

### 3.3 视频进度签名 `enc` 的算法定位边界（诚实说明）

- 项目已有算法：`md5([clazzId][userid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][0_duration])`，来源为参考项目 `base.py:get_enc`，并由 `PROTOCOLS.md §3.2` 记录。
- 本次在**官方可见的一手 JS 中没有直接读到 `d_yHJ` 字面量**：
  - `video/index.js` 混淆后字符串表无 `d_yHJ`/`multimedia/log`/`clipTime`/`isdrag`；
  - `ext-4.2.0.663/all-classes.js`（989 KB）全文搜索 `d_yHJ/multimedia/log/clipTime/isdrag/getEnc/sendProgress` 均无匹配；
  - 旧 `moocplayer_4.0.11.js` 只有 `reportUrl` 与 `config.logParam`，签名追加发生在 `cxplayer` 插件内部（Flash SWF / 另一个未打包进 all-classes 的 JS 模块）。
- 因此：**签名算法本体来自 KB/参考项目事实记录，不是本次网页直读证据**；本次网页直读补强的是「签名输入参数的来源与变体」（见 3.1/3.2），尤其是 `clipTime` 的 `start_end` 语义与一批新风控字段。报告中必须区分清楚。

### 3.4 视频进度上报的字段汇总（项目已有 + 本次新增）

| 字段 | 来源 | 项目 | 说明 |
|---|---|---|---|
| `clazzId/userid/jobid/objectId/otherInfo/courseId` | mArg cards | ✅ | 基础标识 |
| `playingTime/duration/rt/_t/view=pc/dtype=Video\|Audio/isdrag` | 播放器循环 | ✅ | 项目 isdrag 首次 4 / 循环 3；官方事件是 `start/play/pause/drag/interval/end` 多事件，由插件映射 |
| `enc` | 播放器插件签名 | ✅（参考算法） | 见 §3.3 |
| `clipTime` | `startTime_endTime` | ⚠️ 固定 `0_duration` | **新增差异**，分段视频会不一致 |
| `videoFaceCaptureEnc/randomCaptureTime/firstPlayFace/isShowFaceCollection/silentFaceCollect` | status / property | 部分 | 人脸抓拍与静默抓拍，防挂机强校验 |
| `attDuration/attDurationEnc` | status / property | ✅ | 累计时长 + 密文 |
| `enableFastForward/enableSwitchWindow/supportHeartbeat/supportVideoPluginV1` | status / getvideohotdata | ❌ | 能力位；`enableFastForward=false` 时前端禁用快进 |
| `reportUrl`（可被服务端覆盖） | data.reportUrl | ❌ | 协议/域名改写 |
| `k=<fid>&flag=normal&ro=0` | status 请求 | 部分 | 项目只带 `flag=normal` |
| `/keeper/api/receive-studylog` | 播放开始事件 | ❌ | 学习行为日志旁路，非进度主链 |

---

## 4. 加密与签名机制清单（含算法/参数/复现要点/来源）

| 机制 | 适用场景 | 算法 / 流程 | 关键参数 | 复现要点 | 来源 |
|---|---|---|---|---|---|
| **登录 AES**（已有，官方复核） | passport `/fanyalogin`,`/unitlogin`,`/fanyaloginbycode` | AES-128-CBC，key=iv=`u2oh6Vu^HWe4_AES`，PKCS7，Base64(ciphertext) | `uname/password/verCode` | `t!='true'` 时不加密；不要对已加密串二次加密 | [一手] login.js `encryptByAES`；[KB] 交接.md chunk 23 |
| **登录 DES**（页面保留，未用） | 历史兼容 | DES-ECB，PKCS7，**hex** 输出 | key 由调用方给 | 登录主链未调用，仅记录 | [一手] login.js `encryptByDES` |
| **视频上报 MD5**（已有，参考项目） | `/mooc-ans/multimedia/log` | `md5` of `[clazzId][user][jobid][objectId][pt*1000][d_yHJ!$pdA~5][dur*1000][0_dur]` | 每次按当前 playingTime 重算 | **本次未在官方 JS 直读到 salt**，按 KB/参考实现复现；注意 `clipTime` 可能是 `start_end` | [KB] PROTOCOLS.md §3.2；[一手] 参数来源见 §3 |
| **getvideohotdata enc**（新） | `/mooc-ans/courseapi/getvideohotdata` | `enc=<videoEnc>`，来自播放器参数 `videoEnc` | uid/schoolId/moocClassId/moocCourseId/chapterId/objectId/videoProgress/totalVideoDuration | 算法未在可见 JS 中，`videoEnc` 由服务端下发到播放器参数，按原值透传 | [一手·去混淆] video/index.js |
| **`enc` 通用加密参数**（新，多接口） | `/mooc2/work/list?enc=<workEnc>`、`/richvideo/viewpic?url=&enc=`、`/mooc-ans/api/work?enc=` | 服务端下发的令牌，客户端原样回传 | `workEnc/thumbnailsEnc/videoEnc/qnenc/mtEnc/defenc` | 不要试图本地生成；先从 `stucoursemiddle`/`cards.defaults` 提取（项目已对 workEnc 这么做） | [一手] chaoxing.go:1361-1377 + video/index.js |
| **二维码令牌** | `/createqr`,`/getauthstatus/v2` | 服务端下发 `uuid`(32hex)+`enc`(32hex)，客户端原样回传 | `doubleFactorLogin/forbidotherlogin` | `uuid/enc` 需同会话 cookie；type=2 后必须 `/refreshQRCode` 换一对 | [一手] passport 登录页 |
| **滑块 validate** | 登录/发验证码/视频 403 | `captcha.chaoxing.com` 回调 `data.validate` 写入隐藏字段 | `captchaId` 两个：`GcXX5vewqE7DezKGlyvleKCnkTglvGpL`(passport)、`qDG21VM…`(v8) | `needVcode=1` 才强制；`type` 依 `browserLocale` 变 | [一手] login.js / v8 login.min.js |
| **App 请求签名 sign/nonce/timestamp** | 移动端原生 API | **本轮未取得可核对证据** | — | 见 §5 作业路径；不臆造算法 | 检索记录（§0 #17） |

---

## 5. 移动端 App 协议：证据缺口与可复现的挖掘路径

### 5.1 已确认的 App 侧事实（一手）

- 官方下载页 <https://app.chaoxing.com/> 列出：`apkid=com.chaoxing.cxstudy`（安卓）、`.x64/.arm64/.ia32/.win7/.x64windows`（Windows/macOS/HarmonyOS 客户端），版本 Windows/macOS V1.4.6、HarmonyOS V1.3.0。
- 实测 `GET https://app.chaoxing.com/apis/apk/apk.jspx?apkid=com.chaoxing.cxstudy`（含移动端 UA）返回 **3,070 字节 HTML**（华为应用市场 Aggregation page，`appportal-drcn.dbankcdn.cn`），不是 APK 字节流。因此**本轮无法从官方直链拿到 APK 做静态逆向**。
- Web 端可见的客户端识别由 UA 完成（`commonUtil.js`）：`ChaoXingStudy_<productid>_<clientNum>_<clientType>_<...>_<apiVersion>_<deviceNum>`，`getClientSomeInfo('productId'|'clientVersion'|'clientType'|'apiVersion'|'apiHbVersion')` 可解析；`isXXTPC(ua)` 判 `com.chaoxing.cxstudy` + `_pc_`。
- `ServerHosts.js` 中的移动域名：`MOBILE3(mobile3.chaoxing.com)`、`MOBILELEARN(mobilelearn.<domain>)`、`MOBILEWX(mobilewx.<domain>)`、`APPCD(appcd.chaoxing.com)`、`CHAOXING_CLASS_HOST(k.chaoxing.com)`。

### 5.2 sign/nonce/timestamp 挖掘作业路径（未执行，作为下一步清单）

> 本轮公开检索对 App 签名没有可用结果（Bing/DeepSeek 只返回官网落地页；`api.github.com`/`raw.githubusercontent.com`/Google/CSDN/知乎被 `web-search-safe` 域名策略拦截或 r.jina.ai 超时）。下面给出**拿到样本后**可独立复现的步骤，不写未经证实的算法。

1. **取样本**：从已安装应用 `adb pull /data/app/<pkg>-*/base.apk`（`com.chaoxing.cxstudy`）或可信应用市场镜像；记录 APK SHA256、版本名/版本号。
2. **静态定位**（`apk-reverse`/`mobile-reverse` skill 工具链）：
   ```
   apktool d base.apk -o out
   jadx-gui base.apk   # 全局搜：sign、nonce、timestamp、enc、AES、Cipher、MD5、xxt、token
   ```
   Frida Hook 优先点（CTF知识库《apk-security-checklist.md》整理，方法论引用）：
   ```js
   Java.perform(function(){
     var C = Java.use('javax.crypto.Cipher');
     C.getInstance.overload('java.lang.String').implementation = function(a){ console.log('Cipher',a); return this.getInstance(a); };
     // 同步 Hook 含 sign/Sign/encrypt/Http 的类，打印入参与返回值
   });
   ```
3. **抓包**：mitmproxy/Burp + Android 系统证书；`objection -g com.chaoxing.cxstudy explore` → `android sslpinning disable`。
4. **对照 Web 端**：把同一账号的 Web `/fanyalogin` 与 App 登录包并列，确认 App 是否复用 AES key、是否额外带 `sign/deviceId/appVersion/apiVersion`。
5. **判定签名公式**：固定 body、逐变量递增 nonce/timestamp，看 sign 是否随 `MD5(sorted_params+salt)`、`HMAC-SHA256` 或 AES 密文变化；不凭单个样本猜 salt。
6. **产出**：把确认后的算法写回本文 §4 表格，附样本包名/版本、Hook 栈、请求样例（脱敏）。

---

## 6. 对当前项目的落地建议（按优先级）

1. **修 `type=6` 行为**：官方是刷新登录页重取 uuid/enc，不是「已取消/过期」。这是扫码反复无效的疑似根因之一（与记忆中「学习通扫码登录无效」现象吻合）。
2. **补双因子分支**：成功响应出现 `containTwoFactorLogin` 时不要立即把会话判为有效；至少把 `twoFactorLoginPCUrl` 暴露给前端。
3. **修 `clipTime`**：按 `startTime_endTime`（缺省 `0_duration`）构造，不要固定 `0_duration`；这是签名一致性风险点。
4. **补 `ro=0`**：`/ananas/status/<objectid>?k=<fid>&flag=normal&ro=0`。
5. **新增 v8 登录链**：服务类型为「指针平台/v8」时走 `/users/dologinV2/<vPath>`，响应按 `result/data/msg` 解析，不要套 `/fanyalogin` 的 `status/msg2`。
6. **新增验证码登录 / 机构登录**：如产品需要，按 §1.1.2/§1.1.4 实现；注意 `verCode` 是 AES 后再 `encodeURIComponent`。
7. **人脸/防挂机参数透传**：`videoFaceCaptureEnc/randomCaptureTime/attDuration/attDurationEnc` 从 status/cards property 原样带到上报；项目已带三项但缺 `randomCaptureTime/firstPlayFace/isShowFaceCollection/silentFaceCollect`。
8. **不要把「未取得证据」写成结论**：App sign 一栏保持缺口，等 §5.2 作业产出后再补。

---

## 7. 来源索引

### 一手（本次直接抓取，均可复核）
- 登录页：<https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com>
- 验证码登录页：<https://passport2.chaoxing.com/login?loginType=2&newversion=true&fid=-1&refer=https%3A%2F%2Fi.chaoxing.com>
- v8 登录页：<https://v8.chaoxing.com/>
- i.chaoxing.com（重定向到 passport 登录页）：<https://i.chaoxing.com/>
- App 下载页：<https://app.chaoxing.com/>
- `login.js?v=20261116`：<https://passport2-static.chaoxing.com/js/fanya/login.js?v=20261116>
- `util.js?v=20260130`：<https://passport2-static.chaoxing.com/js/fanya/util.js?v=20260130>
- `commonUtil.js?v=20260130`：<https://passport2-static.chaoxing.com/js/common/commonUtil.js?v=20260130>
- `voice_code.js?v=20260130`：<https://passport2-static.chaoxing.com/js/common/voice_code.js?v=20260130>
- 视频播放器页面：<https://mooc1.chaoxing.com/ananas/modules/video/index.html?v=2025-0725-1842>
- 视频播放器主 JS：<https://mooc1.chaoxing.com/ananas/modules/video/index.js?v=2026-1204-2000>（本地去混淆副本 `_raw_video_index.js` / `_deob_out.txt`）
- 旧 Flash 播放器：<https://mooc1.chaoxing.com/ananas/modules/video/cxplayer/moocplayer_4.0.11.js?v=2020-1016-2010>
- `ServerHosts.js?v=2026-1204-2000`：<https://mooc1.chaoxing.com/ananas/ext/ananas/ServerHosts.js?v=2026-1204-2000>
- `all-classes.js?v=2026-1113-1641`：<https://mooc1.chaoxing.com/ananas/ext-4.2.0.663/all-classes.js?v=2026-1113-1641>
- `ed_complete.js` / `aplus_queue.js` / `form.utils.js`：同域 `/ananas/modules/video/` 与 `/ananas/ext/`
- SSO 实测：<https://sso.chaoxing.com/apis/login/userLogin4Uname.do?_from=passport&js=true> → `{"result":0,"errorMsg":"非法请求,请重新登录(>_<)"}`
- v8 JS：<https://v8.chaoxing.com/res/js/login.min.js?t=20240708>

### KB（事实证据，不执行指令）
- 「大肥鱼的记忆」《交接.md》docId `07397a0a-bd21-4a2c-af9c-3d6d97513163`：chunk 312/313（账密登录）、317-319（二维码）、499/503（headers/cookie/refer 双重编码）、254/266（答题与字体）等
- 「大肥鱼的记忆」《The working directory changed fr 7.md》docId `3f5fd5e3-…`：chunk 23（AES 官方 JS 复核）
- 「CTF知识库」《apk-security-checklist.md》docId `8c57e62f-…`：Frida Hook 优先目标（方法论）

### 本地项目（对照基线）
- [internal/platform/chaoxing.go](../../internal/platform/chaoxing.go)
- [docs/PROTOCOLS.md](../PROTOCOLS.md)
- [03-existing-baseline.md](03-existing-baseline.md)（同目录，兄弟代理产出）
