# 学习通官方场景协议清单（登录 / 刷课 / 上报，2026-12-10）

结论：官网存在独立的《学习通登录政策》；未发现单一名称为“刷课协议”或“上报协议”的独立法律文本。刷课/签到/上报相关内容分布在用户协议、隐私政策、人脸识别协议、个人信息收集清单、第三方共享清单和实名认证协议中。

## 官方入口与本地产物

| 场景 | 官方页面 | 本地正文 |
|---|---|---|
| 登录 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=7 | artifacts/chaoxing-agreements/login-policy.txt |
| 通用服务 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=2 | artifacts/chaoxing-agreements/user-agreement-app.txt |
| 隐私 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=1 | artifacts/chaoxing-agreements/privacy-policy.txt |
| 刷课/考试/签到人脸核验 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=3 | artifacts/chaoxing-agreements/face-recognition.txt |
| 未成年人 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=4 | artifacts/chaoxing-agreements/minor-protection.txt |
| 信息收集清单 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=5 | artifacts/chaoxing-agreements/personal-info-collection.txt |
| 第三方共享清单 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=6 | artifacts/chaoxing-agreements/third-party-sharing.txt |
| 实名认证 | https://homewh.chaoxing.com/agree/agreement?appId=1000&type=8 | artifacts/chaoxing-agreements/real-name.txt |
| 统一身份认证 | https://cas.chaoxing.com/cas/privacy | artifacts/chaoxing-agreements/sso-privacy.txt |

所有官方页面实测 HTTP 200；HTML 原件与纯文本正文均保存在 `artifacts/chaoxing-agreements/`，逐项哈希见 `manifest.csv`。

## 登录场景原文证据

来源：`artifacts/chaoxing-agreements/login-policy.txt`

- 注册：个人用户注册需提供本人手机号码，平台通过短信验证码验证身份；教师用户申请学校培训时系统自动填写注册账户登记的手机号码。
- 单位注册：单位用户注册需提供个人姓名、登录账号（学号/工号）以便单位管理和统计；单位用户可使用单位提前注册的账户信息登录，并自行绑定手机号以便使用手机号登录与重设密码。
- 登录：使用注册时的手机号码并输入验证码或密码登录；单位用户可使用登录账号（学号/工号）和密码登录；忘记密码时使用注册手机号或登录账号（学号/工号）验证。
- 快速注册：若手机号码未在平台注册，平台将通过快速注册方式直接注册学习通账号并登录。
- 必要性：此类信息属于登录功能的必要信息，不提供则无法正常登录。

## 刷课/课程学习场景原文证据

来源：`artifacts/chaoxing-agreements/face-recognition.txt`、`personal-info-collection.txt`、`privacy-policy.txt`

- 人脸核验：人脸信息仅用于确认账号为本人使用，涉及模块包括章节学习、考试、签到、打卡等。
- 采集方式：系统将通过本地采集的方式采集人脸照片，并将信息上传至云端进行相似度比对。
- 摄像头/相册：扫一扫、写笔记、写话题、创作专题、发通知、发直播、发视频、发布课堂活动、参与课堂活动、超星课堂、上传头像、创建课程、上传证书、人脸识别，可选择授权摄像头或读取设备相册。
- WLAN：下载、上传、视频播放时检查是否连接 Wi-Fi 以节省流量；WiFi传书和 wifi 打卡会获取 WiFi 的 ssid 及 ip 信息。
- 位置：位置签到、WiFi打卡和发送位置功能可开通位置权限，由百度地图提供定位。
- SD卡：产生缓存、上传手机文件至云盘、下载图书至本机时读取 SD 卡。
- 蓝牙：连接运动手环记录信息，以及座位预约进入特定范围自动签到。

## 上报/签到场景原文证据

来源：`artifacts/chaoxing-agreements/privacy-policy.txt`、`personal-info-collection.txt`、`real-name.txt`、`third-party-sharing.txt`

- 签到打卡：位置签到、WiFi打卡、发送位置可申请位置权限；人脸核验涉及签到、打卡。
- 信息发布/上传：发布课堂活动、参与课堂活动、上传头像/证书等涉及摄像头、相册、SD卡权限。
- 实名认证风险条款：提交虚假、伪造、变造、冒用他人身份证信息，或转借、出租、出售实名认证账号，或利用账号从事违法违规活动的，平台有权暂停/终止服务、冻结权限、上报监管部门并追究法律责任。
- 第三方 SDK：第三方共享清单列有位置、设备信息、人脸识别、中国移动授权登录 SDK 等数据类型和使用场景。

## 负面控制

- 未发现独立名称为“刷课协议”“上报协议”的官方法律文本。
- 静态猜测路径 `/html/agree/privacy.html`、`/html/agree/privacyAgreement.html`、`/html/agree/` 返回 404。
- `/robots.txt`、`/sitemap.xml` 返回 404；正文无 iframe 指向其他协议版本。
- 页面均未要求登录即可访问，所有实测状态为 200。

## 回滚证明

工作目录不是 Git 仓库，`git status` 返回 `fatal: not a git repository`。本次新增 `artifacts/chaoxing-agreements/` 目录及本清单；删除该目录和本清单即可回滚，不触碰其他文件。