<!-- SPDX-License-Identifier: Apache-2.0 -->
# CourseHub Web · 刷课中枢（Go 单文件版）

[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE) [![DCO](https://img.shields.io/badge/contributions-DCO--1.1-brightgreen.svg)](DCO)

一个**本机运行**的多平台刷课/Web 管控中枢。Go 编写，编译后是**单个 exe**，启动后自动打开 `http://localhost:8090` 的前端页面，数据全部落在本机 `profiles/` 目录，无需数据库。

支持平台：**智慧树（zhs）**、**智慧职教（icve）**、**学习通（chaoxing）**。

## 快速开始

```powershell
# 开发态：直接跑
go run .

# 编译便携版（产物 coursehub-web.exe，放到任意目录即可运行）
go build -o coursehub-web.exe .

# 编译后双击 exe，或命令行启动
.\coursehub-web.exe
```

启动后：

- 服务地址：`http://localhost:8090`（仅监听 `127.0.0.1`，带 CSRF 防护）
- 关闭控制台窗口即停止服务
- 数据根 = **exe 所在目录**（便携版解压即用）

## 功能

- **账号档案**：多账号隔离（`profiles/<slug>/`），可创建/切换/删除，登录态独立
- **登录**：账密登录（学习通 AES 加密）、二维码登录（智慧树 / 学习通）、智慧职教 token 导入
- **课程列表**：三平台统一课程模型，可选深度统计（章节视频进度）
- **刷课**：任务队列（并发 4）、进度回调、取消任务；学习通按 5 线程并发处理章节任务
- **作业**：扫描/做作业/题库答题提交（智慧树 + 学习通课程作业 cxhw + 学习通章节检测 cx，均走完整取题→答题→提交链，含字体解码/validate/选项归一）
- **日志**：滚动日志（最近 500 条）、游标增量拉取
- **题库**：共享题库缓存 `question-bank.json`（enncy API + 本地缓存）

## 目录结构

```
coursehub-web-go/
├── main.go                     # 入口：确定数据根、启动 Web、开浏览器
├── go.mod                      # module coursehub，Go 1.23，零外部依赖
├── internal/
│   ├── core/                   # 无平台依赖的公共层
│   │   ├── http.go             # 轻量 HTTP 客户端（cookie jar / UA / 重定向）
│   │   ├── json.go             # JSON 解析 helpers（JObj/JArr/JStr/JNum/M）
│   │   ├── profiles.go         # 账号档案、课程/作业数据模型、登录态文件判定
│   │   ├── taskqueue.go        # 并发任务队列（submit/cancel/list/stats）
│   │   └── taskqueue_test.go
│   ├── platform/               # 各平台协议实现（重点：chaoxing.go）
│   │   ├── chaoxing.go         # 学习通：登录/课程/刷课/作业/答题
│   │   ├── aianswer.go         # AI 答题客户端（可选增强）
│   │   ├── captcha.go          # 学习通验证码通关
│   │   ├── coursehomework.go   # 学习通课程作业（mooc2/work/list）
│   │   ├── fontdecode.go       # 学习通字体反混淆（TTF glyph → 映射）
│   │   ├── live.go             # 学习通直播任务点
│   │   ├── zhs.go / brush.go / homework.go / zhs_crypto.go  # 智慧树
│   │   ├── icve.go             # 智慧职教
│   │   ├── polymas.go / qrlogin.go
│   │   ├── chaoxing_protocol_test.go   # 协议单元测试（含真实抓包向量）
│   │   ├── chaoxing_live_test.go       # 真实账号刷课集成测试（环境变量门控，默认跳过）
│   │   └── *_test.go
│   └── web/                    # Web 层
│       ├── server.go           # HTTP 路由 + CSRF + 任务执行
│       ├── adapter.go          # 平台实现注入（Wire）
│       ├── embed.go            # 前端静态资源 go:embed
│       └── web/                # 前端 index.html / app.js
├── profiles/<slug>/state/      # 运行时：cookie / token / 二维码（不入库）
└── current.txt                 # 当前档案 slug
```

## 前端

前端是内嵌的单页（`internal/web/web/`），`go:embed` 打包进 exe，改前端后需重新 `go build`。

## 构建与测试

```powershell
go build ./...
go test ./...          # 常规测试（真实刷课测试默认跳过，不影响结果）
go vet ./...
```

零外部依赖（仅 Go 标准库），`go mod` 无 require 项。

### 真实账号刷课测试（可选）

`internal/platform/chaoxing_live_test.go` 是环境变量门控的集成测试，直接调用平台层、不占 Web 端口。
使用前把已登录的 `chaoxing_cookies.txt` 放到 `profiles/default/state/`：

```powershell
$env:CX_BRUSH_LIVE="1"
$env:CX_BRUSH_SCAN="1"; go test ./internal/platform/ -run TestLiveBrushChaoxing -v   # 扫描各课章节/未完成数
$env:CX_BRUSH_COURSE="4"; $env:CX_BRUSH_LIMIT="1"; go test ./internal/platform/ -run TestLiveBrushChaoxing -v  # 刷指定课 1 个章节
```

门控变量：`CX_SLUG`(档案名，默认 default)、`CX_BRUSH_COURSE`(课程序号)、`CX_BRUSH_DRYRUN=1`(只展开任务点)、`CX_BRUSH_LIMIT`(最多刷几章)、`CX_SCAN_N`(扫描前 N 门)。⚠️ 刷课会真实修改账号进度。

## 隐私

真实配置（`web-data/config.ini`，含 API key / 题库 token）、登录态（`profiles/`）、题库缓存（`shared/`）均通过 `.gitignore` 排除，不在版本库中。集成测试默认跳过，只有显式设置 `CX_*` 环境变量才会连接真实平台。

## 说明

本项目为本地个人工具，仅发布源码；学习通/智慧树/智慧职教协议实现细节均内嵌在 `internal/platform/` 代码与注释中。

## 开源许可

本项目采用 [Apache License 2.0](LICENSE) 授权。版权归 luofengsa 及 CourseHub 贡献者所有，详见 [NOTICE](NOTICE)、[贡献者名单](.github/CONTRIBUTORS.md) 与 [贡献者权益与版权链](CONTRIBUTOR_RIGHTS.md)。项目源代码文件带有 `SPDX-License-Identifier: Apache-2.0` 头。

## 贡献

欢迎提交问题和拉取请求。提交前请阅读 [贡献指南](.github/CONTRIBUTING.md) 与 [DCO 1.1](DCO)：使用 `git commit -s` 为每个提交添加 `Signed-off-by`，本项目不要求 CLA。贡献者保留自己贡献的版权，并按 Apache-2.0 授权；权利记录与传承见 [贡献者权益与版权链](CONTRIBUTOR_RIGHTS.md)。
