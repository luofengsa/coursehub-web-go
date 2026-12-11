# 学习通场景协议抓取报告（2026-12-10）

## 需求对应

用户要的是“各种如登录，刷课，上报的这类协议”，不是单份通用《用户协议》。本次从学习通/超星官方公开页面抓取了一组协议与清单，覆盖登录、课程学习/签到、人脸核验、实名认证、个人信息收集、第三方共享与统一身份认证。

## 官方页面与证据（HTTP 200）

- 学习通登录政策：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=7
- 学习通用户协议：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=2
- 学习通隐私政策：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=1（页面显示版本号 20250507）
- 学习通人脸识别协议：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=3
- 学习通未成年人个人信息保护规则及监护人须知：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=4
- 学习通个人信息收集清单：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=5
- 学习通第三方信息共享清单：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=6
- 学习通实名认证协议：https://homewh.chaoxing.com/agree/agreement?appId=1000&type=8
- 超星统一身份认证隐私政策：https://cas.chaoxing.com/cas/privacy

基准对照：https://homewh.chaoxing.com/html/agree/userAgreement.html 返回 200，标题“学习通《用户协议》”；主站 https://www.chaoxing.com/ 返回 200，标题“超星”。

## “刷课/上报”对应关系

- “登录”对应《学习通登录政策》：明确注册/登录所需手机号、短信验证码、密码、单位用户学号/工号；若手机号未注册，平台会通过快速注册直接创建账号并登录。
- “刷课”没有官方命名的“刷课协议”；公开隐私政策中对应的是“章节学习、考试、签到、打卡”等场景的人脸识别、位置权限和设备信息采集。官方原文：“人脸信息仅用于确认账号为本人使用，涉及模块包括章节学习，考试，签到，打卡”；隐私政策 2.6 写明人脸识别用于“验证是本人学习与考试”。
- “上报”没有找到标题含“上报”的独立公开协议；相关内容散见在隐私政策、个人信息收集清单、第三方信息共享清单、人脸识别协议，以及旧版用户协议关于通知、提醒、审批、定时、评论、问卷、投票等用户行为设置。关键词负面控制：登录政策/隐私政策等页面对“上报”命中数为 0。

## 场景要点（原文证据）

- 登录政策（更新日期/生效日期 2022年10月08日）：“您需要向我们提供您注册时的手机号码，并在输入验证码或密码后进行登录”；单位用户可以“输入您注册时的登录账号（学号/工号）和密码的方式进行登录”；未注册手机号会被快速注册并登录。
- 隐私政策 2.2/2.3：“位置签到功能、WiFi打卡功能和发送位置功能”可开通位置权限，定位由百度地图提供；附加功能可能需要开启地理位置、相机、相册、麦克风访问权限。位置信息包括 GNSS/WLAN/蓝牙/基站等精确位置和 IP 粗略位置。
- 隐私政策人脸核验：“系统将采用本地采集的方式采集人脸照片，并将信息上传至云端进行相似度比对……涉及模块包括章节学习，考试，签到，打卡”。
- 隐私政策 2.6：“人脸识别功能只用于以验证是本人学习与考试……身份核验过程中采集的人脸信息两年内可临时查看……人脸档案信息将在云端服务器进行永久存储，用户在注销账号时系统会删除对应的人脸档案信息。”
- 隐私政策 2.12：“app中除sdk外不存在自动采集个人信息”；百度 OCR、瑞为、百度地图、创蓝闪验等 SDK 在特定功能时初始化。
- 旧版/静态用户协议（2026-12-10 抓取的 userAgreement.html）2.4：“可能存在由其他用户进行通知、提醒、审批、定时、评论、发起问卷、投票等行为设置，平台方仅为前述行为提供技术支持，前述行为均为用户自身行为，与平台方无关。”

## 产物清单

目录：artifacts/chaoxing-agreements/
命名规则：<场景>.html 为官网原始响应，<场景>.txt 为可读正文，manifest.csv 包含每个来源 URL、HTTP 状态、字节数和 SHA256。

- login-policy：学习通登录政策
- user-agreement-app：学习通用户协议（App 协议入口）
- privacy-policy：学习通隐私政策（版本 20250507）
- face-recognition：学习通人脸识别协议
- minor-protection：学习通未成年人个人信息保护规则及监护人须知
- personal-info-collection：学习通个人信息收集清单
- third-party-sharing：学习通第三方信息共享清单
- real-name：学习通实名认证协议
- sso-privacy：超星统一身份认证隐私政策

## 技术说明

- `agree/agreement?type=*` 页面把协议正文存放在 `<input id="contentHide" value="...">` 的 HTML 转义值中，直接去除标签只能看到“温馨提示”弹窗，抓正文时必须先提取该 hidden 值并二次 HtmlDecode。
- 枚举 type=0..20：type=1..8 分别命中九类协议/清单（含未成年人规则）；type=9..20 均回退到通用《用户协议》模板，不是新的独立协议。
- 负面控制：此前猜测的 /html/agree/privacy.html、/html/agree/privacyAgreement.html、/html/agree/ 与 robots.txt/sitemap.xml 返回 404；本次新增入口均为实际返回 200 的官方页面。

## 回滚证明

本次仅在 artifacts/chaoxing-agreements/ 下新增产物，未修改或删除其他文件。工作目录 D:\Docker\git clone\coursehub-web-go 不是 Git 仓库（git status 返回 fatal: not a git repository）。回滚只需删除 artifacts/chaoxing-agreements 目录即可；此前 artifacts/chaoxing-user-agreement-2026-12-10.* 三个文件保持不变。