# 学习通场景协议核验清单（登录 / 刷课 / 上报，2026-12-10）

## 结论

用户此前要的“各种如登录，刷课，上报的这类协议”在本项目里已经存在，且比官网公示的用户协议/隐私政策更贴近该说法。

- 官网公开协议共核验到 3 份：学习通《用户协议》、学习通《隐私政策》、《隐私条款》。
- 官网没有找到独立的“登录协议”“刷课协议”“上报协议”；公开协议仅在通用层面覆盖账号登录、课程活动、签到/通知/问卷、位置和设备权限等。
- 项目内 `docs/chaoxing-protocols/00-学习通协议总档.md` 等文档，才是按登录、课程/章节、刷课/视频进度上报、作业/章节检测、加密签名整理的技术协议档案（含一手/代码/KB 证据等级）。

## 官网公开协议产物

- 用户协议原件：https://homewh.chaoxing.com/html/agree/userAgreement.html
  - 本地：`artifacts/chaoxing-user-agreement-2026-12-10.html` / `.txt`
  - HTTP 200，title=学习通《用户协议》
- 隐私政策原件：https://homewh.chaoxing.com/html/agree/privacyPolicy.html
  - 本地：`artifacts/chaoxing-privacy-policy-2026-12-10.html` / `.txt`
  - HTTP 200，title=学习通《隐私政策》
- 隐私条款原件：https://homewh.chaoxing.com/html/agree/agreement.html
  - 本地：`artifacts/chaoxing-privacy-terms-2026-12-10.html` / `.txt`
  - HTTP 200，title=《隐私条款》

负面控制：官网以下候选路径均返回 404：`privacyAgreement.html`、`privacy.html`、`childrenPrivacyPolicy.html`、`thirdPartyShare.html`、`accountCancel.html`、`unsubscribe.html`、`serviceAgreement.html`、`help.html`、`index.html`、`useragree.html`、`privacy_policy.html`、`privacy-policy.html`、`kidsPrivacyPolicy.html`、`childPrivacyPolicy.html`、`children.html`、`personalInfo.html`、`personalInformation.html`、`infoCollectionList.html`、`thirdPartySDK.html`、`sdkList.html`、`cancelAccount.html`、`accountLogoff.html`、`logout.html`、`terms.html`、`protocol.html`、`service.html`、`webAgree.html`、`xy.html`、`faq.html`、`/help`、`/help.html`、`/about`、`/about.html`、`/agreement`、`/agreement.html`、`/privacy`、`/privacy.html`。官网未展示发布日期/版本号，不能声称有发布日期或版本。

## 官网公开协议与场景的对应关系

| 场景 | 官方公开协议里的覆盖 | 原文证据 |
|---|---|---|
| 登录 | 隐私政策 1.3、2.1、4.3、5.2 | "当您登录学习通即表示您接受本隐私政策的全部内容"；"我们将通过发送短信验证码的方式来验证您的身份是否有效"；"您须通过密码或者手机验证码进行登录，否则无法正常使用学习通"；"您将无法登录、使用注销账户" |
| 刷课/课程学习 | 用户协议 2.1-2.4、3.2.2；隐私政策 2.2(2)(3)(5) 与 2.4 SDK 列表 | 用户协议：“发布、查看、接收图文/音频/视频信息或其他文件，或与其他用户进行延时/实时交流的服务”；隐私政策：“参与课堂活动（如：主题讨论、选人、抢答、测验、问卷、评分、分组任务等）”；信鸽SDK“推送学习通的通知、课程活动” |
| 上报/签到 | 用户协议 2.4、3.1.2；隐私政策 2.2(1)、2.4(q)、4.5(1) | 用户协议：“通知、提醒、审批、定时、评论、发起问卷、投票等行为设置”；隐私政策：“位置签到功能和发送位置功能”；百度地图SDK“用于位置签到等功能的服务”；教师发起调查时学生填写身份证/家庭住址的提醒 |

隐私政策关键行：1.3、2.1(1)(2)、2.2(1)-(7)、2.4(3) SDK a-q、2.5、2.8、4.2、4.3、4.5(1)、5.2、10。均可在本地 TXT 中直接检索。

## 项目内技术协议档案（真正对应“登录/刷课/上报”）

来源：`D:\Docker\git clone\coursehub-web-go\docs\chaoxing-protocols\00-学习通协议总档.md` 及同目录 01-04。

- `00-学习通协议总档.md`：唯一入口档案，含证据等级约定和域名/系统矩阵；410 行。
  - §1 认证与登录协议：`/fanyalogin` 账密（AES-128-CBC，key=iv=`u2oh6Vu^HWe4_AES`）、验证码、机构账号、二维码、v8 独立登录链、SSO、双因子。
  - §2 课程 / 章节 / 任务点：课程列表、章节列表、任务卡 `knowledge/cards`。
  - §3 刷课 / 视频进度上报：视频元数据 `/ananas/status/<objectid>`；进度上报 `/mooc-ans/multimedia/log/a/<cpi>/<dtoken>`；签名 `enc=md5([clazzId][userid][jobid][objectId][playingTime*1000][d_yHJ!$pdA~5][duration*1000][clipTime])`；`isdrag=4/3`、`rt=0.9/1`、2s 限速、`isPassed` 判定；文档/阅读/心跳上报。
  - §4 作业 / 章节检测 / 答题：`/mooc-ans/work/getWork`、`submitWork`、`addStudentWorkNew`，字体反混淆与 `pyFlag`。
  - §5 加密 / 签名机制总表：登录 AES、v8 明文、视频上报 MD5、二维码令牌、滑块 validate、移动端 sign 缺口。
  - §6 项目实现现状对照与缺口清单；§7 移动端 App 协议缺口。
- `01-public-api-inventory.md`：公开渠道接口清单。
- `02-auth-sign-mechanisms.md`：认证签名与加密机制，一手官方页面/JS 去混淆。
- `03-existing-baseline.md`：本地代码 + 知识库基线。
- `04-未接入协议清单.md`：未实现接口与优先级。
- `docs/PROTOCOLS.md`：项目维护的“已确认协议（本地存档）”，包括登录、课程/章节/任务点、刷课视频上报、加密实现等。

本地项目这些档案不是官网法律协议，而是源码核对、本机实测和公开页面一手抓取得到的技术协议事实记录；证据等级已在总档中标注为 `[一手]`、`[代码]`、`[KB]`、`[搜索·弱]`。

## 回滚证明

本次新增本地产物 `artifacts/chaoxing-{privacy-policy,privacy-terms}-2026-12-10.{html,txt}` 与 `artifacts/chaoxing-scene-protocol-checklist-2026-12-10.md`；未修改任何既有源码/文档。工作目录不是 Git 仓库（`git status` 返回 `fatal: not a git repository`）。回滚仅需删除这些本次新增文件。
## 补充修正（2026-12-10，官方动态协议入口）

子任务发现更完整的官方入口：`https://homewh.chaoxing.com/agree/agreement?appId=1000&type=N`。实测 `type=1..8` 返回独立协议/清单，`type=9..20` 回退通用《用户协议》模板；`type=0` 也是通用模板。此入口覆盖比静态 `/html/agree/*.html` 更完整，产物保存在 `artifacts/chaoxing-agreements/`。

官方协议清单：

- type=7：学习通登录政策，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=7
- type=2：学习通用户协议，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=2
- type=1：学习通隐私政策，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=1 （版本 20250507）
- type=3：学习通人脸识别协议，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=3
- type=4：学习通未成年人个人信息保护规则及监护人须知，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=4
- type=5：学习通个人信息收集清单，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=5
- type=6：学习通第三方信息共享清单，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=6
- type=8：学习通实名认证协议，https://homewh.chaoxing.com/agree/agreement?appId=1000&type=8
- 统一身份认证隐私政策：https://cas.chaoxing.com/cas/privacy

场景对应原文：登录政策明确手机号/验证码/密码/学号工号登录和未注册手机号快速注册登录；隐私政策明确“人脸信息仅用于确认账号为本人使用，涉及模块包括章节学习，考试，签到，打卡”，位置签到和 WiFi 打卡会调用位置权限，百度地图 SDK 用于签到或定位，创蓝闪验 SDK 用于一键登录。官方没有命名“刷课协议”或“上报协议”；项目里的 `docs/chaoxing-protocols/00-学习通协议总档.md` 仍是最接近该说法的技术协议总档。

回滚补充：`artifacts/chaoxing-agreements/` 目录及本文件为本次新增内容，工作目录不是 Git 仓库；删除这些新增产物即可回滚。