# 11 · 加密、签名与票据算法全景（coursehub-web 只读梳理）

> 范围：登录凭据 AES / DES 兜底、播放进度 enc、课程与讨论 enc / stuenc、二维码 enc、云盘 enc、签到 code，以及 uid、jtoken、dtoken、cpi、deviceCode、route_widget 的来源与生成规则。
> 约束：本报告只在 docs/chaoxing-research/ 下产出，未修改 rust/ 任何代码。

---

## 0. 证据分级与结论速览

| 级别 | 含义 | 本次适用范围 |
|---|---|---|
| **A** | 本仓可执行代码 / 已落地实现 / 我方对真服务端实测返回 | `cx_enc`、`aes_encrypt`、`_uid`、`dtoken`、二维码 enc 链路、签到 code、服务端下发 Cookie |
| **B** | 上游前端 JS/HTML 明文可读，逻辑确定但未在我方代码里复现 | `encryptByAES` / `encryptByDES` 的 CryptoJS 参数、`vercode` 双编码、云盘 enc 抽取 |
| **C** | 仅按行为推断、无可解样本 | 课程/讨论 `enc`、`stuenc`、`t` 时间戳形态、`deviceCode`、`independentNameId` |

**一句话结论**：这套体系里真正需要「自己算」的只有两处 —— 登录凭据的 AES-128-CBC（key=iv=`u2oh6Vu^HWe4_AES`，Pkcs7，输出 Base64）和播放进度的 `enc`（8 段方括号拼接后取 MD5 小写 hex）。其余全部是**服务端下发、客户端透传**的票据：`enc`（课程/二维码/云盘）、`stuenc`、`cpi`、`jtoken`、`dtoken`、`route_*`、签到 `code`。仓库当前只实现了前两处，票据部分靠解析 HTML 与 302 链路透传。

| 算法/票据 | 是否客户端可算 | 等级 | 主证据 |
|---|---|---|---|
| 登录 `uname`/`password` AES | 是 | A | `rust/coursehub/src/platform/chaoxing.rs:223-231`；`docs/chaoxing-research/live/raw/login_js.js:162-176` |
| 登录 DES 兜底 | 是（当前未启用） | C | `login_js.js:153-160`（仅定义，全量无调用点） |
| 播放进度 `enc` | 是 | A | `chaoxing.rs:233-247`、`838-885` |
| 课程/讨论 `enc`、`stuenc` | 否（服务端下发） | C | `docs/chaoxing-site/course-views.json`；`docs/chaoxing-research/07-course-and-content.md:94-100,125` |
| 二维码登录 `enc` | 否（服务端下发，与 `uuid` 成对） | A | `live/raw/login.html:492-495,586-596,720-731`；`chaoxing.rs:1427-1545` |
| 云盘 `enc` | 否（首页 HTML 抽取） | B | `analysis-temp/endpoints.py:49-52`；`analysis-temp/photo.py:32-40` |
| 签到 `code` | 否（服务端下发 32hex，纯回放） | A | `live/raw/analysis.html:1`；`live/probe-risk.json:44-65`；`analysis-temp/presign.py:22,53-79` |

---

## 1. 登录凭据加密：AES-128-CBC（主路径，A）

### 1.1 参数（一个字都不能改）

| 项 | 值 | 说明 |
|---|---|---|
| 算法 | AES-128-CBC | 不是 AES-256，key 只有 16 字节 |
| key | `u2oh6Vu^HWe4_AES` | 16 个 ASCII 字符，含 `^` |
| iv | **等于 key** | 同一串，iv 不是全零也不是随机 |
| padding | PKCS7 | 块长 16，满块也补一整块 |
| 明文编码 | UTF-8 | 手机号/密码原样，先 `trim()` 再加密 |
| 输出编码 | **Base64(仅 ciphertext)** | 不含 OpenSSL 的 `Salted__` 头；16 字节明文 → 密文 24 字节 → Base64 32 字符 |
| 开关 | 页面 `#t == "true"` | 为假时明文直传；仓库固定发 `t=true`，即永远加密 |

### 1.2 上游 JS 实现（B，明文可读）

`docs/chaoxing-research/live/raw/login_js.js:162-176`：

~~~js
function encryptByAES(message, key) {
    let CBCOptions = {
        iv: CryptoJS.enc.Utf8.parse(key),
        mode: CryptoJS.mode.CBC,
        padding: CryptoJS.pad.Pkcs7
    };
    let aeskey = CryptoJS.enc.Utf8.parse(key);
    let secretData = CryptoJS.enc.Utf8.parse(message);
    let encrypted = CryptoJS.AES.encrypt(secretData, aeskey, CBCOptions);
    return CryptoJS.enc.Base64.stringify(encrypted.ciphertext);   // 只序列化 ciphertext
}
~~~

关键点：`Base64.stringify(encrypted.ciphertext)` 只取密文本体。若写成 `encrypted.toString()`，CryptoJS 会输出 `U2FsdGVkX1...`（`Salted__` + 盐），服务端不接受，这是最容易踩的坑。

### 1.3 仓库实现（A）

`rust/coursehub/src/platform/chaoxing.rs`

| 行 | 内容 |
|---|---|
| 26 | `const AES_KEY: &str = "u2oh6Vu^HWe4_AES";` |
| 23 | `type Aes128CbcEnc = cbc::Encryptor<aes::Aes128>;` |
| 5 | `use aes::cipher::{BlockEncryptMut, KeyIvInit, block_padding::Pkcs7};` |
| 223-231 | `aes_encrypt()`：key 与 iv 都取 `AES_KEY.as_bytes()`，缓冲 `plain.len()+16`，`encrypt_padded_mut::<Pkcs7>`，`STANDARD.encode` |
| 171-177 | 登录时 `uname`、`password` 都过 `aes_encrypt`，再逐字段 URL 编码拼 body |

### 1.4 调用矩阵（哪些接口加密哪些字段）

| 接口 | 字段 | 是否密文 | 证据 |
|---|---|---|---|
| `POST https://passport2.chaoxing.com/fanyalogin` | `uname`、`password` | 都是（`t=true`） | `login_js.js:236-260`；`chaoxing.rs:171-177` |
| 同上 | `fid`、`refer`、`t`、`forbidotherlogin`、`validate`、`doubleFactorLogin`、`independentId`、`independentNameId` | 明文 | 同上 |
| `POST .../fanyaloginbycode` | `verCode` | 密文，且 **先 `encodeURIComponent` 再由 ajax 编码一次** | `login_js.js:347-362` |
| 同上 | `uname` | **明文手机号**（与密码登录不同） | `login_js.js:354-357` |
| 机构登录 `unitlogin` | `uname`、`password` | 都加密 | `login_js.js:444-446` |
| 旧函数 `loginByPhoneAndPwd` | `pwd` | 只加密 pwd，且只写进局部变量 | `login_js.js:211-215` |

关于「是否会双重加密」：`loginByPhoneAndPwd`（211-215）把密文写进局部 `pwd`，随后调用 `loginByPhoneAndPwdSubmit()`，后者在 227 行重新 `$("#pwd").val()` 从 DOM 取值再加密一次。所以**实际只加密一次**，局部变量那份被丢弃。这是读代码时极易误判的点（B）。

### 1.5 请求体形状（A，与 JS 逐字段对齐）

~~~
POST /fanyalogin HTTP/1.1
Content-Type: application/x-www-form-urlencoded
Referer: https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com

fid=-1&uname=<b64>&password=<b64>&refer=https%3A%2F%2Fi.chaoxing.com&t=true
&forbidotherlogin=0&validate=&doubleFactorLogin=0&independentId=0
~~~

差异点（C）：JS 还发 `independentNameId`（一般空串），`chaoxing.rs:173-177` 未发；实测登录成功与否不敏感，但补上更贴近浏览器。`refer` 在两处都被硬编码成已编码形态 `https%3A%2F%2Fi.chaoxing.com`；Rust 又用 `encode()` 二次编码 `uname`/`password` 的 Base64（`+` `/` `=` 会被转义），服务端 form 解码后还原，等价于 JS 的 ajax 自动编码。

### 1.6 可复现测试向量（A，本机 `node:crypto` 计算，供实现自校验）

| 明文 | key/iv | 期望密文 Base64 |
|---|---|---|
| `123456` | `u2oh6Vu^HWe4_AES` | `0QgUbMUJj2usHikiqtb8HQ==` |
| `13800138000` | 同上 | `yYcVatS+4J+JGnm88UM56A==` |

实现若输出 `U2FsdGVkX1...` 前缀，说明用了 OpenSSL 兼容封装而不是裸 ciphertext。

### 1.7 伪代码

Rust（与现仓一致，可直接对照）：

~~~rust
fn aes_encrypt(plain: &str) -> String {
    let key = AES_KEY.as_bytes();                            // "u2oh6Vu^HWe4_AES"
    let cipher = Aes128CbcEnc::new(key.into(), key.into());  // iv = key
    let mut buf = vec![0u8; plain.len() + 16];
    buf[..plain.len()].copy_from_slice(plain.as_bytes());
    let ct = cipher.encrypt_padded_mut::<Pkcs7>(&mut buf, plain.len()).unwrap();
    STANDARD.encode(ct)                                      // Base64，无 Salted 头
}
~~~

Python（校验/复刻用）：

~~~python
from base64 import b64encode
from Crypto.Cipher import AES
from Crypto.Util.Padding import pad

KEY = b"u2oh6Vu^HWe4_AES"

def aes_encrypt(plain: str) -> str:
    data = plain.strip().encode("utf-8")
    ct = AES.new(KEY, AES.MODE_CBC, iv=KEY).encrypt(pad(data, 16))
    return b64encode(ct).decode()

assert aes_encrypt("123456") == "0QgUbMUJj2usHikiqtb8HQ=="
assert aes_encrypt("13800138000") == "yYcVatS+4J+JGnm88UM56A=="
~~~

---

## 2. DES 兜底：DES-ECB + Pkcs7 + hex（C，当前未启用）

### 2.1 定义（B）

`docs/chaoxing-research/live/raw/login_js.js:153-160`：

~~~js
function encryptByDES(message, key) {
    var keyHex = CryptoJS.enc.Utf8.parse(key);
    var encrypted = CryptoJS.DES.encrypt(message, keyHex, {
        mode: CryptoJS.mode.ECB,
        padding: CryptoJS.pad.Pkcs7
    });
    return encrypted.ciphertext.toString();   // hex，不是 Base64
}
~~~

| 项 | 值 |
|---|---|
| 算法 | DES / ECB |
| padding | Pkcs7（块长 8） |
| 输出 | 小写 hex，长度是 16 的倍数 |
| key | 与 AES 同一串 `u2oh6Vu^HWe4_AES`（16 字节） |
| **有效密钥** | CryptoJS 的 DES 只消费前 2 个 32 位字（8 字节），后 8 字节被忽略 → 实际密钥为 `u2oh6Vu`（8 字符）。此点需本地实测确认，故标 **C** 而非 A |

### 2.2 现状：抓到的页面里没有任何调用点（A 的否定证据）

对 `docs/chaoxing-research/live/raw/` 全目录 grep `encryptByDES(`：只命中定义行 153，**无调用**。同目录 `util_js.js:504-518` 另有一份 `encryptByAES`（与 login.js 完全同构，供其他页面复用），也没有 DES 版本。

结论：DES 属于**历史/降级通道**，当前 `fanyalogin` 链路只走 AES。落地建议：

1. 默认 AES，不主动发 DES；
2. 保留 `if server_rejects_base64 { retry_with_des_hex() }` 的兜底开关；
3. DES 兜底一旦启用，密钥取 `u2oh6Vu`（8 字节）还是截断到 8 字节的全串，必须先实测一次再固化为常量。

### 2.3 伪代码

~~~rust
// 兜底通道（默认关闭）：DES-ECB + Pkcs7 -> 小写 hex
fn des_encrypt_hex(plain: &str) -> String {
    let key8 = &AES_KEY.as_bytes()[..8];              // 有效 8 字节，见 2.1
    let cipher = des::Des::new(key8.into());          // ECB 无需 iv
    let mut buf = vec![0u8; plain.len() + 8];
    buf[..plain.len()].copy_from_slice(plain.as_bytes());
    let ct = cipher.encrypt_padded_mut::<Pkcs7>(&mut buf, plain.len()).unwrap();
    ct.iter().map(|b| format!("{b:02x}")).collect()
}
~~~

~~~python
from Crypto.Cipher import DES
from Crypto.Util.Padding import pad

def des_encrypt_hex(plain: str) -> str:
    ct = DES.new(b"u2oh6Vu", DES.MODE_ECB).encrypt(pad(plain.strip().encode(), 8))
    return ct.hex()          # 小写；长度 16/32/48...
~~~

---

## 3. enc 家族：五个位置，两种性质

先给结论表，再逐个展开。**只有播放进度 enc 是可算的 MD5；其余 enc 都是票据**。

| 位置 | 性质 | 公式/来源 | 等级 |
|---|---|---|---|
| 播放进度 `enc` | 客户端 MD5 | 8 段方括号拼接 → `md5` → 小写 32 hex | A |
| 课程/讨论/作业/考试 `enc` 与 `stuenc` | 服务端票据 | 由 `stu`/菜单页下发，客户端透传 | C |
| 二维码登录 `enc` | 服务端票据 | 登录页 hidden input，与 `uuid` 成对，`refreshQRCode` 换新 | A |
| 云盘 `enc` | 服务端票据 | 云盘首页 HTML 内嵌，正则抽取 | B |
| 签到 `code` | 服务端下发 | `/pptSign/analysis` 返回 JS 里的 32hex，回放给 `analysis2` | A |

### 3.1 播放进度 enc（A，已实现）

#### 公式（`chaoxing.rs:233-247`）

~~~
raw = "[" + clazz_id + "][" + userid + "][" + job_id + "][" + object_id + "]"
      + "[" + (playing_sec * 1000) + "]"
      + "[d_yHJ!$pdA~5]"
      + "[" + (duration_sec * 1000) + "]"
      + "[0_" + duration_sec + "]"
enc = lower_hex( md5( raw ) )      // 32 字符，小写
~~~

拼接顺序固定 8 段，缺一不可；分隔符是**方括号**而不是 `|` 或 `_`。

| 段 | 内容 | 单位 | 坑 |
|---|---|---|---|
| 1 | `clazz_id` | — | 班级 id，来自课程链接的 `clazzid` |
| 2 | `userid` | — | `cookie("_uid")`，空则 `cookie("UID")`（`chaoxing.rs:848`） |
| 3 | `job_id` | — | 任务点 jobid |
| 4 | `object_id` | — | 视频对象 id |
| 5 | `playing_sec * 1000` | **毫秒** | 传秒进来，这里乘 1000 |
| 6 | `d_yHJ!$pdA~5` | — | 硬编码盐，10 字符，含 `$` `!` `~` |
| 7 | `duration_sec * 1000` | **毫秒** | 同 5 |
| 8 | `0_` + `duration_sec` | **秒** | 唯一不乘 1000 的一段，格式 `0_5400` |

三个已踩过的坑：
1. 第 5/7 段必须毫秒，第 8 段必须是秒；写成同一个单位就整串错；
2. 盐里的 `$` `!` `~` 必须原样，不要 URL 编码（编码发生在最后整串拼 query 时）；
3. MD5 **输出小写**，服务端按小写比对；`format!("{:x}")` 天然小写，别用 `to_uppercase()`。

#### 与之相邻的上报字段（A，`chaoxing.rs:838-885`）

播放进度 URL 为 `https://mooc1.chaoxing.com/mooc-ans/multimedia/log/a/{cpi}/{dtoken}`，query 顺序：

~~~
clazzId, playingTime(秒), duration(秒), clipTime="0_{duration}", objectId, otherInfo,
courseId, jobid, userid, isdrag, view=pc, enc, dtype
[, videoFaceCaptureEnc][, attDuration][, attDurationEnc]
~~~

`isdrag`：`3` = 正常计时心跳，`4` = 直接完成（`chaoxing.rs:1060-1075` 先试 4，失败才进 30..=90 秒随机间隔的真实计时）。人脸/防挂机字段来自任务 JSON（`782-798`）：`videoFaceCaptureEnc`、`attDuration`、`attDurationEnc`。

#### 测试向量（A，本机计算，可直接断言）

输入：`clazz_id=100`、`userid=200`、`job_id=300`、`object_id=400`、`playing_sec=10`、`duration_sec=100`

~~~
raw = [100][200][300][400][10000][d_yHJ!$pdA~5][100000][0_100]
enc = 4591d4384c30d8ac70bb40e61b9dd9f7
~~~

全零向量：`[0][0][0][0][0][d_yHJ!$pdA~5][0][0_0]` → `0c67640a3c3a9de2391e69b545aecb3e`。

#### 伪代码

~~~rust
pub fn cx_enc(clazz_id: &str, userid: &str, job_id: &str, object_id: &str,
              playing_sec: i64, duration_sec: i64) -> String {
    let raw = format!(
        "[{clazz_id}][{userid}][{job_id}][{object_id}][{}][d_yHJ!$pdA~5][{}][0_{duration_sec}]",
        playing_sec * 1000, duration_sec * 1000
    );
    format!("{:x}", Md5::digest(raw.as_bytes()))
}
~~~

~~~python
import hashlib

SALT = "d_yHJ!$pdA~5"

def cx_enc(clazz_id, userid, job_id, object_id, playing_sec, duration_sec):
    raw = f"[{clazz_id}][{userid}][{job_id}][{object_id}]" \
          f"[{playing_sec*1000}][{SALT}][{duration_sec*1000}][0_{duration_sec}]"
    return hashlib.md5(raw.encode()).hexdigest()

assert cx_enc(100, 200, 300, 400, 10, 100) == "4591d4384c30d8ac70bb40e61b9dd9f7"
~~~

### 3.2 课程 / 讨论 / 作业 / 考试 的 enc 与 stuenc（C，未捕获公式）

#### 事实（A/B）

| 页面 | 查询键 | 证据 |
|---|---|---|
| 任务 `mobilelearn.../page/active/stuActiveList` | `courseid,clazzid,cpi,ut,t,userId,stuenc,fid` | `docs/chaoxing-site/course-views.json:35-47` |
| 讨论 `groupweb.../course/topic/topicList` | `courseid,clazzid,cpi,ut,t,userId,stuenc,bbsid,...,enc` | `07-course-and-content.md:95` |
| 作业 `mooc1.../mooc2/work/list` | `courseId,classId,cpi,ut,t,stuenc,enc` | `07-course-and-content.md:96`；`sessions/20261210T120805543614Z.json:226-239` |
| 考试 `mooc1.../exam-ans/mooc2/exam/exam-list` | `courseid,clazzid,cpi,ut,t,userId,stuenc,enc,openc` | `07-course-and-content.md:97`；同 session 文件 `212-224` |
| 章节 `.../mycourse/studentcourse`、资料 `stu-datalist`、学习记录 `study-data/index` | `courseid,clazzid,cpi,ut,t,userId,stuenc`（**无 enc**） | `07-course-and-content.md:98-100` |
| 课程主页 Shell `/mooc2-ans/mycourse/stu` | `courseid,clazzid,cpi,enc,t,pageHeader,v,hideHead`（**无 stuenc**） | `course-views.json:20-33` |

仓库侧：`chaoxing.rs` 只从链接里正则提 `cpi`（`292`），`studentcourse` 只拼 `courseid/clazzid/cpi/ut=s`（`353-355`），**从不生成 `enc`/`stuenc`/`t`/`userId`**；`07-course-and-content.md:125` 已明确记录这条差异。

#### 为什么没有样本：抓取时全部被 302 到登录页（A，本轮新证据）

`docs/chaoxing-research/live/raw/` 下的 `courselist.html`、`examlist.html`、`worklist.html`、`topiclist.html`、`studydata.html`、`panyz.html` 等，`<title>` 全是 **用户登录**（如 `courselist.html:6`），并统一引用 `passport2-static.../js/fanya/login.js`（`courselist.html:770`）。也就是说这些「课程页」抓到的其实是 passport 登录页落地副本 —— 因此：

* 每个文件 `492` 行的 `id="uuid"`、`493` 行的 `id="enc"`、`495` 行的 `/createqr?uuid=...&fid=-1` 都属于**扫码登录**，不是课程 enc；
* 各文件里 `enc` 值互不相同（`a8e991b3...`、`f6631d...`、`7dc6e189...`），恰恰说明它是**每次会话新生成的服务端票据**；
* 课程级 `enc`/`stuenc` 至今**零样本**，任何「照抄某个公式」的写法都无据。

#### 可执行的反推设计（若后续拿到登录态样本）

判定 32hex 是否可算，只需三组差分样本，扰动一个因子看它是否变：

~~~python
# 在同一 cookie jar 下连续取三次同一个课程页，比较 enc/stuenc
# case A: 同 course、同 clazz，间隔 60s 两次请求
# case B: 同账号换另一个 course
# case C: 换账号、同一个 course
#
# 判读：
#   A 不变 + B 变 + C 变   -> enc 绑定 (course,clazz[,uid])，很可能是 md5(拼接)
#   A 变                  -> 含时间戳/随机，不可预计算，只能透传
#   A 不变 + B 不变 + C 变  -> 只绑定 uid，即用户级票据
~~~

若落到「A 不变」分支，再按 `cx_enc` 的风格穷举候选拼接（课程 enc 的已知盐集只有 `d_yHJ!$pdA~5` 一个），用下面脚本一次判定，**不要凭猜写进生产代码**：

~~~python
import hashlib, itertools

def probe(target_hex, parts):
    salts = ["d_yHJ!$pdA~5", "", "chaoxing", "mooc"]
    seps  = ["", "_", "|", "&"]
    for sal, sep in itertools.product(salts, seps):
        body = sep.join(parts)
        for cand in (body, body + sal, sal + body, body + sep + sal):
            if hashlib.md5(cand.encode()).hexdigest() == target_hex:
                return cand
    return None
~~~

### 3.3 二维码登录 enc（A，服务端下发，与 uuid 成对）

链路（`live/raw/login.html` 与 `chaoxing.rs:1398-1545` 双向印证）：

~~~
1) GET  https://passport2.chaoxing.com/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com
   HTML 里两个 hidden input（login.html:492-493）：
        <input type="hidden" value="ab0572402d5243549976321c5c1d2fc2" id="uuid"/>
        <input type="hidden" value="a8e991b3f9175f3508009d5820187090" id="enc"/>
        <img src="/createqr?uuid=ab0572...&fid=-1" id="quickCode">      (login.html:495)
2) GET  /createqr?uuid={uuid}&fid=-1            -> 二维码 PNG 字节
3) POST /getauthstatus/v2
        enc={enc}&uuid={uuid}&doubleFactorLogin=..&forbidotherlogin=..   (login.html:586-596)
        status: 4=已扫码待确认  6=已取消  7=带 mes 提示  其他=未扫码
4) 过期 -> POST /refreshQRCode  -> JSON {enc, uuid}，两个值同时换新 (login.html:720-731)
~~~

| 项 | 结论 | 等级 |
|---|---|---|
| `uuid` 形态 | 32 hex（16 字节随机） | A（三份样本均 32 hex） |
| `enc` 形态 | 32 hex | A |
| 生成方 | 服务端；客户端只读 hidden input | A（静态 HTML + `refreshQRCode` 下发） |
| 有效期 | 页面侧 3 秒 × 50 次（`chaoxing.rs:1427-1545`），过期走 refresh | A |
| 与账号绑定 | 否，登录前生成；扫码成功后由 App 侧身份决定 | B |

注意：`enc` **不是** 对 `uuid` 的哈希，也不是时间戳派生 —— `refreshQRCode` 同时返回两个新值，同一 HTML 内两者无结构关联。别尝试本地构造。

伪代码（Rust，对应现仓）：

~~~rust
let page = get(&format!("{PASS_HOST}/login?fid=-1&newversion=true&refer=https%3A%2F%2Fi.chaoxing.com")).await?;
let uuid = extract_input(&page, "uuid")?;   // 正则 value=".." id="uuid" | id="uuid" value=".."
let enc  = extract_input(&page, "enc")?;
let png  = get_bytes(&format!("{PASS_HOST}/createqr?uuid={}&fid=-1", encode(&uuid))).await?;
let body = format!("enc={}&uuid={}&doubleFactorLogin=0&forbidotherlogin=0", encode(&enc), encode(&uuid));
let st   = post_json(&format!("{PASS_HOST}/getauthstatus/v2"), &body).await?;
// 需要换码时：
let fresh = post_json(&format!("{PASS_HOST}/refreshQRCode"), "").await?;   // {enc, uuid}
~~~

### 3.4 云盘 enc（B，HTML 抽取）

| 项 | 值 | 证据 |
|---|---|---|
| 主机 | `https://pan-yz.chaoxing.com` | `analysis-temp/endpoints.py:49` |
| 列表 | `POST /opt/listres` | `endpoints.py:50` |
| 令牌探测 | `GET /api/token/uservalid`（未登录 `{"code":-4,"msg":"你没有权限"}`） | `endpoints.py:51` |
| 上传 | `POST /upload`（multipart） | `endpoints.py:52` |
| enc 来源 | 云盘首页 HTML，正则 `enc\s*=\s*"([^"]+)"` + `_rootdir` | `analysis-temp/photo.py:32-40` |

`listres` 请求体（`photo.py`）：

~~~
puid=0&shareid=0&parentId={_rootdir}&page=1&size=50&enc={enc}
~~~

`enc` 与 `_rootdir` 必须**同一次页面**取到；跨刷新会失配（票据随会话变）。拍照签到最终要的是 `0.jpg` 的 `objectId`，`enc` 只是列目录的通行证。

~~~python
ENC_RE  = re.compile(r'enc\s*=\s*"([^"]+)"')          # 见 analysis-temp/photo.py:32-40
ROOT_RE = re.compile(r'_rootdir\s*=\s*"([^"]+)"')

def pan_tickets(sess):
    html = sess.get(PAN_HOME).text
    enc, root = ENC_RE.search(html).group(1), ROOT_RE.search(html).group(1)
    return enc, root        # 二者同批使用，不要缓存跨会话
~~~

### 3.5 签到 code（A，纯回放，无需本地生成）

#### 事实链

| 步 | 请求/响应 | 证据 |
|---|---|---|
| 1 | `GET /newsign/preSign?courseId&classId&activePrimaryId&general=1&sys=1&ls=1&appType=15&tid=&uid&ut=s` | `presign.py:37-50`；`probe-risk.json:68`（未登录 302 `/widget/mobileError`） |
| 2 | `GET /pptSign/analysis?vs=1&DB_STRATEGY=RANDOM&aid={activeId}` → 一行 JS | `presign.py:53-58`；`live/index.json:240` |
| 3 | 从 JS 正则取 32hex | `presign.py:22` |
| 4 | `GET /pptSign/analysis2?DB_STRATEGY=RANDOM&code={code}` → 纯文本 `success` | `presign.py:73-79`；`live/raw/analysis2.html:1` |
| 5 | 等 500ms 再提交 `stuSignajax` | `presign.py:25,99-101` |

实测原文（`live/raw/analysis.html:1`，aid=1）：

~~~js
$.ajax({type:'get',url:'/pptSign/analysis2?DB_STRATEGY=RANDOM&code='+'a739c0d230f97395c474edc5ee55762e',success:function(res){}});
~~~

#### 反推结论（已证伪的假设）

对 `code=a739c0d230f97395c474edc5ee55762e` 穷举 `md5` / `sha1` / `sha256` 截断，输入覆盖 `aid`、`aid=1` 与盐集合（`RANDOM`、`pptSign`、`pptSign/analysis`、`chaoxing`、`d_yHJ!$pdA~5`、`analysis`、`vs=1`、`DB_STRATEGY=RANDOM`），正反序与带分隔符组合**全部不匹配**。

* 同 `aid` 重复请求 code 相同、换 `aid` 才变 → 服务端按 `aid` 派生并缓存；
* `analysis2` 用全零 `code=00000000000000000000000000000000` 也返回 `success`（`probe-risk.json:56-65`）→ **服务端不校验 code 正确性**，它只是行为打点。

工程结论：**不要把 code 当签名去算**，原样回放即可；解析失败（页面结构变体 `code='+'XXXX'`）直接跳过，不阻断签到（`presign.py:63-70,82-97` 已是该策略）。

~~~python
CODE_RE = re.compile(r"code\s*=\s*'\+?'([0-9A-Za-z]+)")   # 等价 presign.py:22

def presign_chain(sess, activity_id, course):
    sess.get(PRE_SIGN, params={"courseId": course.cid, "classId": course.clazz,
                              "activePrimaryId": activity_id, "general": "1", "sys": "1",
                              "ls": "1", "appType": "15", "tid": "", "uid": sess.uid, "ut": "s"})
    html = sess.get(ANALYSIS, params={"vs": "1", "DB_STRATEGY": "RANDOM", "aid": activity_id}).text
    m = CODE_RE.search(html)
    if not m:
        return "missing"                      # 结构变体：跳过，不阻断
    sess.get(ANALYSIS2, params={"DB_STRATEGY": "RANDOM", "code": m.group(1)})
    time.sleep(0.5)
    return "ok"
~~~

---

## 4. 身份与票据：uid / jtoken / dtoken / cpi / deviceCode / route_widget / fid

| 票据 | 来源 | 生成方 | 等级 | 证据 |
|---|---|---|---|---|
| `_uid` | 登录成功后 passport 下发的 cookie | 服务端 | A | `chaoxing.rs:140,553,848`（空则判未登录） |
| `UID` | `_uid` 缺失时的别名 cookie | 服务端 | A | `chaoxing.rs:140,848` |
| `jtoken` | 任务 JSON 字段 `property.jtoken` | 服务端（内嵌） | A | `chaoxing.rs:787`，用于 `ananas/job/document|readv2`（`818-828`） |
| `dtoken` | `GET https://mooc1.chaoxing.com/ananas/status/{objectId}?k={fid}&flag=normal` 响应 | 服务端 | A | `chaoxing.rs:1060-1075`（失败可重取，`1104-1117`） |
| `cpi` | 课程链接 query 内正则 `cpi=([^&]*)` | 服务端 | A | `chaoxing.rs:292` |
| `fid` | cookie `fid`，缺失兜底 `1024`；登录时固定 `-1` | 服务端/常量 | A | `chaoxing.rs:1002-1009,174` |
| `ut` | 常量 `s`（学生端） | 客户端常量 | A | `chaoxing.rs:354,359`；`presign.py:47` |
| `deviceCode` | 无 H5 出现，应来自账号固定的 App 设备身份 | 客户端（需账号级固定） | C | `analysis-temp/base.py:113-128`（仅注释与透传） |
| `route_widget` / `route` / `route_mobilelearn` | 响应 `Set-Cookie`，32 hex 网关路由票 | 服务端 | A | `live/probe-risk.json:8-9,19-21,85-88` |
| `jrose` / `k8s` | 同上，复合形态 | 服务端 | A | `probe-risk.json:86-87`（`1796908388.028.7196.855644`、`B23DDBD62F1F5FB19C71F9CDA770BBA8.mooc2-2483829213-v20p8`） |
| `JSESSIONID` | 同上，Java 会话 id（32 hex 大写） | 服务端 | A | `probe-risk.json:20,50,62,74` |

### 4.1 三条硬规则

1. **`_uid` 缺失等于未登录**：`chaoxing.rs:553-557` 直接用 `_uid` 判定并返回「学习通还没登录」，所以任何依赖 `userid` 的签名（播放 enc、签到 uid）都必须先确保 cookie 里有 `_uid`；
2. **`userid` 不是手机号也不是随便取的 `UID`**：`cx_log_params` 固定 `cookie("_uid")` → 空则 `cookie("UID")`（`848`），两个都空则 enc 必然算错；
3. **`route_*` 一律透传，绝不手工生成**：它们是网关路由票，同一轮探测里 `route_widget=4ad4c9...`、`route_mobilelearn=a01a11...`、`route=1ab934...` 三者互不相关，用 cookie jar 自动存取即可。

### 4.2 deviceCode 落地建议（C）

`analysis-temp/base.py:113-114` 的注释直言：同一个设备码签多个人的到，服务端一眼串号。因此：

* 值必须**账号级固定**，首次生成后持久化到该 profile 的 state 目录，不要每次随机；
* 来源优先级：活动/任务 JSON 若带 `deviceCode` 用它 > cookie 里已有 > 本地按账号派生并持久化；
* H5 链路可缺省（`base.py:127-128` 是「有则加」），App 链路据传必填 —— 无样本，标 C。

~~~rust
// 账号级稳定设备码（首次生成后落盘，之后只读）
fn device_code(state_dir: &Path, slug: &str) -> String {
    let p = state_dir.join("device_code");
    if let Ok(s) = std::fs::read_to_string(&p) {
        if s.trim().len() == 32 { return s.trim().to_owned(); }
    }
    let code = format!("{:x}", Md5::digest(format!("coursehub|{slug}|cx-device").as_bytes()));
    let _ = std::fs::write(&p, &code);
    code
}
~~~

### 4.3 二维码会话 id（本地生成，与加密无关）

`rust/coursehub/src/platform/qrlogin.rs`：`QrStore.sequence` 从 1 起（`26,33`），`create()` 生成 `format!("{}{}-{}", platform_prefix(platform), now_millis(), seq)`（`41-46`）；`chaoxing` 前缀 `CXQ`，其余 `Q`（`133-138`）；终态 `success|failed|expired`（`140-142`）；保留 10 分钟、上限 32 个（`75-100`）。纯本地 id，不参与任何签名。

### 4.4 `vc3` / `_d` / `route` 三个 cookie 的真实含义（A/B，实测样本）

样本（`docs/chaoxing-research/live/cookie.txt:1`，本会话扫码登录后落地）：

~~~
JSESSIONID=<REDACTED_SESSION>; route=52ffa9af7a380e114204ed76732d509c;
fid=2676; _uid=<REDACTED_UID>; _d=<REDACTED_TS>; UID=<REDACTED_UID>;
vc3=ecbgD3e%2BkDGGjsJQWlZ1XhmmfMeb0ZBHjWY7jDvRLoQg82OBEYLiG5GjlhZhPOkrrB5wKNyRvOJJMPo9P8bPo2PZn8ma9PSvJPdpjIG3KfNHeEqFZDmj%2FuoIIK5J2LI25B%2BBVl4dGA8mZwJTPF
~~~

| cookie | 结构与判定 | 生命周期 | 可复用性 | 等级 |
|---|---|---|---|---|
| `vc3` | URL 编码的 Base64；解码后 **109 字节**，熵 6.37、可打印率 0.39，长度既非 16 也非 8 的倍数 → **不是 AES/DES 密文**，是自定义编码/带校验的二进制票据；已知 AES 密钥（key=iv=`u2oh6Vu^HWe4_AES`）解密直接报 `DATA_NOT_MULTIPLE_OF_BLOCK_LENGTH` | 账号级，随重登/改密轮换 | **可复用**：与 `_uid` 一起原样透传即可，不要尝试解码 | B（结构实测） |
| `_d` | `<REDACTED_TS>` = 13 位毫秒时间戳，等于抓取时刻（2026-12-10 21:18:40 +08） | 每会话刷新 | 无签名作用，可任意改，不必复用 | A（值可验算） |
| `route` | `52ffa9af7a380e114204ed76732d509c` = 32 hex 网关路由票（与 `route_widget`/`route_mobilelearn` 同族但不同值） | 会话/节点级，随响应重发 | **不可复用为身份**；cookie jar 自动存取即可 | A（同族三份样本互不相同） |
| `JSESSIONID` | 32 hex 大写，Java 会话 id | 分钟级，每次响应可能重发 | 不可作为长期凭据 | A |
| `_uid` / `UID` / `fid` | 账号 id 2676 与用户 id <REDACTED_UID>，纯数字明文 | 账号级 | **可复用**：`_uid` 是 `cx_enc` 的 `userid` 输入（§3.1），也是「是否已登录」的唯一判据（`chaoxing.rs:140,553,848`） | A |

**结论**：一套可直接复用的登录态是 `_uid` + `UID` + `fid` + `vc3`（+ 可选 cookie jar 内的 `route*`）。`JSESSIONID`、`route*` 属传输层，跨会话无效；`_d` 只是时间戳。`vc3` 不必也不应尝试解密 —— 全仓没有任何解 `vc3` 的代码，第三方实现一律透传。
---

## 5. 时间戳、随机数、大小写、URL 编码

### 5.1 时间戳

| 参数 | 形态 | 证据 | 等级 |
|---|---|---|---|
| `_t`（播放进度） | 13 位毫秒 | `chaoxing.rs:938-972`（`now_millis()`） | A（代码） |
| `_dc`（document 任务） | 13 位毫秒 | `chaoxing.rs:818` | A |
| `_`（活动列表） | 13 位毫秒 | `probe-risk.json:26` → `_=1796908376777` | A（实测值） |
| `t`（课程/菜单链接） | 未捕获值，按站内惯例应为 13 位毫秒 | `course-views.json`、`07:94-100` 仅键名 | C |
| `k8s` cookie | 秒级 + 序号 | `probe-risk.json:86` → `1796908388.028.7196.855644` | A（实测值） |

`now_millis()` 实现：`helpers.rs:88-93`，`SystemTime::now().duration_since(UNIX_EPOCH).as_millis() as i64`。

`_t` 的重试语义值得单记（`chaoxing.rs:938-972`）：播放上报 403 或命中 blocked 响应时，**先移除旧 `_t`、重新取一次 `now_millis()`** 再发一遍；复用旧值会被风控认成重放。

### 5.2 随机数

| 位置 | 用法 | 证据 |
|---|---|---|
| 计时心跳间隔 | `30..=90` 秒随机 | `chaoxing.rs:1060-1090` 区（真实计时循环） |
| 签到后等待 | 固定 `0.5s`（`SUBMIT_DELAY`） | `presign.py:25,99-101` |
| `DB_STRATEGY=RANDOM` | **不是随机数**，是服务端策略名，必须原样发 | `presign.py:56,77`；`analysis.html:1` |
| 二维码 `uuid`/`enc` | 服务端随机（32 hex） | `login.html:492-493` |

### 5.3 大小写（站点真实混用，不要「统一」）

1. 查询键：作业/考试用驼峰 `courseId`、`classId`；章节/资料/学习记录/讨论/任务用全小写 `courseid`、`clazzid`（`07-course-and-content.md:102-105`）。同一路径 `studentcourse` 实测两种写法都出现过（A-流量）。
2. 哈希输出：`enc` 一律**小写** 32 hex，服务端按小写比对。
3. Base64：大小写敏感，`+` `/` `=` 在 form 编码后变 `%2B` `%2F` `%3D`，服务端解码还原。
4. `JSESSIONID` 是大写 hex，`route_*` 是小写 hex —— 原样存、原样回。

### 5.4 URL 编码：两套编码器，别混用

| 场景 | JS 侧 | Rust 侧 | 差异 |
|---|---|---|---|
| `uname`/`password` 进 body | `$.ajax data` 自动 form 编码 | `helpers.rs:50-52` `encode()` = `form_urlencoded::byte_serialize` | 空格：JS `%20`（ajax 提交时转 `+`）vs Rust `+`，等价 |
| `vercode` | **先 `encodeURIComponent(encryptByAES(...))`，ajax 再编码一次**（`login.js:348`） | 现仓无此链路 | Rust 复刻时只应编码一次；否则服务端拿到双重编码串（C，需实测） |
| `qr uuid` 进 query | 拼进 `<img src>` | `chaoxing.rs:1398-1425` 用 `encode(&uuid)` | 等价 |
| 播放进度 query | 浏览器 form 编码 | `chaoxing.rs:938-972` `Serializer` | 等价；`enc` 是 hex，无需再编码 |

---

## 6. 验收清单（照着跑就能判定实现对不对）

| # | 检查 | 期望 | 依据 |
|---|---|---|---|
| 1 | `aes_encrypt("123456")` | `0QgUbMUJj2usHikiqtb8HQ==` | §1.6 |
| 2 | `aes_encrypt("13800138000")` | `yYcVatS+4J+JGnm88UM56A==` | §1.6 |
| 3 | `cx_enc(100,200,300,400,10,100)` | `4591d4384c30d8ac70bb40e61b9dd9f7` | §3.1 |
| 4 | `cx_enc` 全零向量 | `0c67640a3c3a9de2391e69b545aecb3e` | §3.1 |
| 5 | 登录成功判定 | JSON `status == true` 且 cookie jar 出现 `_uid` | `chaoxing.rs:195-201,140` |
| 6 | 二维码链路 | HTML 抽到 32hex `uuid`+`enc`；`createqr` 返回 PNG 头 `89504E47` | §3.3 |
| 7 | 签到链 | `analysis` 抽出 32hex → `analysis2` 返回 `success` | §3.5 |
| 8 | 播放上报 | 首轮 `isdrag=4` 成功即完成；失败才进 30..=90s 心跳 | `chaoxing.rs:1060-1075` |

---

## 7. 未解问题（明确列出，不装作已解）

1. **课程/讨论 `enc` 与 `stuenc` 的生成算法**：零样本（抓取被 302 到登录页），只能按 §3.2 的差分设计补采。这是本报告唯一影响「能否全离线构造 URL」的缺口 —— 当前只能登录后解析页面/透传。
2. **`t` 的位宽**：13 位毫秒是推断（同族 `_`/`_dc`/`_t` 均为 13 位），无课程链接实测值。
3. **DES 有效密钥是否 `u2oh6Vu`**：CryptoJS DES 只消费 8 字节，需一次实测确认；同时确认历史接口是否仍接受 DES。
4. **`vercode` 是否被双重编码**：JS 显式 `encodeURIComponent` 后 ajax 再编码，服务端容忍哪种形态未验证。
5. **`deviceCode` 取值域**：H5 不出现，App 侧无样本，只能先做账号级稳定派生。
6. **`independentNameId` 语义**：JS 发空串，仓库未发；可能与多机构账号（`independentId`）选择相关，标 C。

---

## 8. 证据索引（文件:行号 / URL）

| 主题 | 证据 |
|---|---|
| AES 实现（JS） | `docs/chaoxing-research/live/raw/login_js.js:162-176`；`util_js.js:504-518`（同构副本） |
| DES 定义（JS） | `live/raw/login_js.js:153-160`（无调用点） |
| 密码/手机号登录 | `login_js.js:210-215,225-260` |
| 验证码登录 | `login_js.js:347-362` |
| 机构登录 | `login_js.js:437-447` |
| AES 实现（Rust） | `rust/coursehub/src/platform/chaoxing.rs:5,23,26,223-231` |
| 登录 body | `chaoxing.rs:171-177` |
| 播放 enc | `chaoxing.rs:233-247`；参数拼装 `838-885`；上报 `887-936,938-972` |
| 视频状态/完成策略 | `chaoxing.rs:1060-1075,1104-1117` |
| `_uid` / `fid` / `cpi` | `chaoxing.rs:140,292,553,848,1002-1009` |
| 二维码链路 | `chaoxing.rs:1398-1425,1427-1545,1548-1564`；`live/raw/login.html:492-495,586-596,720-731` |
| 签到链 | `analysis-temp/presign.py:22,25,37-50,53-79,82-101`；`live/raw/analysis.html:1`；`live/raw/analysis2.html:1` |
| 签到 code 实测与不校验 | `live/probe-risk.json:44-65` |
| 服务端票据 Cookie | `live/probe-risk.json:8-9,19-21,49-51,61-64,73-76,85-88` |
| 签到公共参数 | `analysis-temp/base.py:110-129`；`docs/chaoxing-site/ALL-PROTOCOLS.md:65-92` |
| 云盘 enc | `analysis-temp/endpoints.py:49-52`；`analysis-temp/photo.py:32-40` |
| 课程/讨论 enc 键位 | `docs/chaoxing-site/course-views.json:20-47`；`sessions/20261210T120805543614Z.json:212-239`；`docs/chaoxing-research/07-course-and-content.md:94-100,125` |
| 登录页 vs 课程页混淆（本轮新证据） | `live/raw/courselist.html:6,492-495,770`（`<title>用户登录</title>` + hidden `uuid`/`enc`） |
| 编码与时间戳工具 | `rust/coursehub/src/platform/helpers.rs:50-52,88-93` |
| 二维码会话 id | `rust/coursehub/src/platform/qrlogin.rs:26,33,41-46,75-100,133-142` |

> 备注：`docs/chaoxing-research/live/raw/` 下所有 `*.html` 均为未登录态落地页（302 到 passport），其中 `id="enc"` 属扫码登录票据，不可用作课程 enc 样本；这一点此前未被记录，是本轮对证据库的修正。
