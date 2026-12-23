<!-- SPDX-License-Identifier: Apache-2.0 -->
# CourseHub Web · 多平台刷课/作业中枢（Go 单文件版）

[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE) [![DCO](https://img.shields.io/badge/contributions-DCO--1.1-brightgreen.svg)](DCO)

一个本机运行的多平台刷课与作业自动化中枢。Go 编写，编译后是**单个 exe**（前端 `go:embed` 内嵌），双击即用，数据全部落在本机目录，无需数据库。

支持平台：**智慧树/知到（zhs）**、**智慧职教（icve）**、**学习通 / 超星（chaoxing）**。

## 快速开始

```powershell
go run .                          # 开发态直接跑
go build -o coursehub-web.exe .   # 编译单文件
.\coursehub-web.exe               # 运行（或双击 exe）
```

启动后请在浏览器中手动打开 `http://localhost:8090`（服务不会自动弹出浏览器）。数据根 = exe 所在目录（便携版解压即用）；也可用环境变量 `COURSEHUB_DATA` 指定数据目录（多实例隔离）。关闭控制台窗口即停止服务。

需要局域网访问时，在「设置」里打开 `lan_mode` 并重启，服务监听 `0.0.0.0`，同网段设备可用 `http://<本机IP>:8090` 访问。

## 主要功能

- **账号档案**：多账号隔离（`profiles/<slug>/`），可创建/切换/删除，登录态独立；统一显示三平台登录状态
- **登录**：智慧树/知到扫码、学习通账密 + 二维码、智慧职教 token；登录态后台扫描
- **课程**：三平台统一课程模型，默认带章节进度并默认只看未完成；勾选批量刷课；智慧树/知到同账号刷课串行互斥（防风控）
- **学习通签到（二维码）**：扫描账号课程下进行中的签到活动；支持摄像头扫码、上传任意二维码图片、粘贴 `SIGNIN:...` 原串/链接/enc/code，或填写 activeId+enc+code，由服务端完成动态码 signDetail 校验、预签反爬链并模拟扫码提交；解析成功的 enc/code/原串自动保存到本机 `web-data/sign-qr-cache.json`，切换其他学习通账号后可直接用缓存模拟扫码签到；可预览/下载二维码、查看真实签到状态
- **持续扫码 · 一人扫码多账号签到**：签到页顶部只列出学习通登录态 `VALID` 的有效账号，支持全选/清空/重新检测登录态和多选；扫描活动、手动二维码提交、持续摄像头扫码统一作用于勾选账号。一个人用摄像头持续对准老师二维码，镜头不关闭，每识别到一个新码自动保存/覆盖项目本地缓存 `web-data/sign-qr-cache.json`，并按勾选账号顺序逐个排队模拟扫码。同一码 2.5 秒内不重复入队，老师换码后尚未执行的账号自动使用最新 enc/code，过期自动移除；服务端提交前再次实时校验所选账号登录态
- **刷课**：按账号+平台隔离的任务队列（自动去重，持久化 + 重启续跑）；学习通同一账号可并行多门课程任务（数量取 `chaoxing_jobs`，上限 8），并通过账号级共享信号量保证多门课合计活跃任务点仍不超过 `chaoxing_jobs`，其他平台/账号互不阻塞；每门课独立任务、可逐门或批量取消；可调倍速/并发/夜间暂停/定期休息；学习通同一课程把所有待刷章节任务点摊平为一个全局队列，视频/文档/阅读优先于耗时的章节检测（`workid`），任务点完成即更新进度；识别 `catalog_points=0` 的空章节为无需刷课（不再因官方不计完成而永远待刷）；章节检测 AI 答案严格按选项文本反查字母（修复 DHCP 等英文术语被误当字母串提交），无法归一/旧错题缓存会清理并实时重问，归一后的正确字母/判断答案写入 AI 题库；智慧树/知到视频、AI 智课、智慧职教
- **作业分类**：作业分为「刷课任务点作业」（学习通章节 `workid`/章节测验，归课程界面）与「老师布置的作业 / 其他内容」（学习通 `cxhw:`、智慧树/知到作业、智慧职教课件树测验/考试/讨论，归作业页）。作业页不再显示或计数章节任务点作业；课程界面新增「刷课任务点作业」独立面板与每课待答角标，可勾选后一键自动答题（`doTaskPointHomework`，走题库→手动题库→AI 题库→AI 实时），刷课时也会自动作答。任务点作业单独统计、不计入章节进度 `done/total`，避免重复计数；刷课/任务点答题结束后自动刷新任务点缓存。
- **作业作答**：学习通做题按 `chaoxing_jobs`（与刷课线程数一致）并发抓取题目并查答案，抓题完成即推送题目预览到主页/总览（并行准备 x/N），全部准备完成后按原课程顺序逐份缓慢提交，每题加入 0.12~0.22 秒读题随机耗时（单份上限约 7 秒）+ 自适应间隔/定期休息，模拟真人节奏；同账号正在刷课也可同时做作业（学习通平台 lane 多任务并行，任务点仍共享线程上限）。刷课中的章节检测也走题库→手动题库→AI 题库→AI 实时答题链，AI 现场生成并归一后的最终答案自动写回 `web-data/ai-answers.json`，后续刷课/作业直接命中；AI 多轮交叉验证（严格多数才采纳，平局弃答）；提交后回读对错、错题本
- **题库**：三合一管理（题库缓存 / 手动题库 / AI 题库），跨库搜索、导入导出、编辑删除、答案格式提示
- **验证码**：遇滑块/风控自动记录到「验证码」页；启动验证码时显示阶段文案与加载进度条；在本项目内嵌验证码浏览器中通过后**自动续刷**，无需手动确认；只有在官方网页/APP/其他浏览器完成验证时才需点「确认已过并继续任务」
- **任务动态**：结构化日志（账号/平台/标签/级别），多条件筛选、关键词搜索、一键清除
- **计划任务**：定时/周期任务（cron 表达式），刷课/做作业
- **代理池 / 日志 / 设置**：代理节点健康检查、全量日志、配置项在线编辑
- **设置热更新**：设置页保存后运行中任务立即采用新配置（无需重启/重跑）：`chaoxing_jobs` 动态调整账号任务点/课程任务并发、`zhs_speed`/`zhs_ai_speed` 下一个播放 tick 即生效、`adaptive`/`rest_*`/`night_*` 实时热读、`ai_answer` 服务商/开关/模型/批量/间隔/交叉验证轮数热刷新；`zhs_jobs`/`icve_jobs` 运行中课程槽位动态扩缩。

## 配置

首次运行会在数据根生成 `web-data/config.ini`（含真实密钥，**不入库**）。主要配置项：

| 分组 | 项 | 说明 |
|---|---|---|
| `plats` | `zhs_speed` / `zhs_ai_speed` / `chaoxing_speed` / `icve_speed` | 各平台视频倍速 |
| `plats` | `zhs_jobs` / `chaoxing_jobs` / `icve_jobs` | 并发数（`chaoxing_jobs` 为学习通单账号章节任务点并发线程数） |
| `stealth` | `adaptive` / `rest_every` / `rest_seconds` / `night_off` / `night_from` / `night_to` | 防风控：自适应限速、定期休息、夜间暂停 |
| `homework` | `enable` / `threshold` / `max_submit` / `require_all` | 作业提交策略 |
| `question_bank` | `enabled` / `token` / `url` | 题库 API |
| `ai_answer` | `enabled` / `endpoint` / `key` / `model` / `batch` / `verify_rounds` | AI 答题（OpenAI 兼容接口） |
| `captcha` | `enabled` / `ocr_url` | 学习通验证码自动通关（本地 OCR 服务） |
| `server` | `lan_mode` / `port` | 内网开放与端口（改后重启生效） |

## 目录结构

```
coursehub-web-go/
├── main.go                       # 入口：数据根、启动 Web（不自动打开浏览器）
├── internal/
│   ├── core/                     # 公共层：配置/HTTP/JSON/任务队列/账号/题库/防风控/验证码
│   ├── platform/                 # 三平台协议：课程/刷课/作业/答题/登录/AI智课
│   └── web/
│       ├── server.go             # API 路由 + CSRF + 任务执行
│       ├── adapter.go            # 平台实现注入
│       ├── module/               # 代理池/计划任务/日志/缓存/登录态扫描
│       ├── embed.go              # 前端 go:embed
│       └── web/                  # 前端 index.html / app.js
├── profiles/<slug>/state/        # 运行时：cookie / token / 二维码（不入库）
├── web-data/                     # 运行时：config.ini / 任务/日志/题库/错题本（不入库）
└── shared/                       # 共享题库缓存（不入库）
```

## 构建与测试

```powershell
go build ./...
go vet ./...
go test ./...        # 真实平台集成测试默认门控跳过
node --check internal/web/web/app.js
```

零外部依赖（仅 Go 标准库），`go.mod` 无 require 项。平台协议细节内嵌在 `internal/platform/` 代码与注释中。

## 说明

本项目为本地个人工具，仅发布源码；学习通/智慧树/知到/智慧职教协议实现细节均内嵌在 `internal/platform/` 代码与注释中。

## 隐私与脱敏

- 仓库只保留源码与合成测试数据，不包含真实账号、Cookie、Token、API Key、权限码或真实课程/作业 ID。
- `profiles/`、`web-data/`、`shared/`、`release/`、`docs/`、`artifacts/`、`.agents/`、日志和可执行文件均由 `.gitignore` 排除，只保留在本地。
- 单元测试使用占位账号与合成 ID；需要真实账号的集成测试必须显式设置环境变量门控后才会运行。

## 版本与发布

当前版本 `v1.7.1`（见 `internal/web/server.go` 的 `appVersion`）。

- 推送 `v*` 格式的 Git 标签（如 `v1.7.1`）会触发 GitHub Actions 自动测试、构建 Windows/Linux x64 单文件程序并创建 GitHub Release。
- 也可以在 GitHub Actions 页面手动运行 **CI & Release** 工作流，填写 `version`（不带 `v` 前缀）和是否预发布。
- 发布资产包含两个平台的可执行文件与 `SHA256SUMS.txt`；发布说明来自 `.github/release-notes.md`。

## 开源许可

本项目采用 [Apache License 2.0](LICENSE) 授权。版权归 luofengsa 及 CourseHub 贡献者所有，详见 [NOTICE](NOTICE)、[贡献者名单](.github/CONTRIBUTORS.md) 与 [贡献者权益与版权链](CONTRIBUTOR_RIGHTS.md)。项目源代码文件带有 `SPDX-License-Identifier: Apache-2.0` 头。

## 贡献

欢迎提交问题和拉取请求。提交前请阅读 [贡献指南](.github/CONTRIBUTING.md) 与 [DCO 1.1](DCO)：使用 `git commit -s` 为每个提交添加 `Signed-off-by`，本项目不要求 CLA。贡献者保留自己贡献的版权，并按 Apache-2.0 授权；权利记录与传承见 [贡献者权益与版权链](CONTRIBUTOR_RIGHTS.md)。
