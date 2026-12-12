# XueXiTong-Plus 协议对比与修复报告 · 2026-12-12

> 参考权威：`D:\Docker\git clone\XueXiTong-Plus`（本地克隆，api/base.py 2253 行等）
> 原则：**真实回执 > 权威参考源码 > 协议文档**。参考项目过时的地方按真实实测保留。

## 一、已修复（与参考不符且确凿）

| # | 问题 | 修复 |
|---|---|---|
| 1 | 康熙部首表错位：`⿏⿇⿑`（缺 ⿈、⿏后应为 ⿈…⿏⿐）导致含"鼻/黄"部首解码错误 | 按 cxsecret_font.py 替换完整表；加逐码点断言测试 |
| 2 | 账密登录 client 未注入 sec-ch-* 指纹头（UA 131 vs 声明 118 矛盾） | LoginPassword 注入 cxBrowserHeaders |
| 3 | 二维码 type=7 用 newPage 重拉登录页（官方应 refreshQRCode）；type=2 未重置轮询计数；成功未跳 data.url | 抽 refreshQR 复用 /refreshQRCode；type=2/7 重置 i=0；成功后 GET data.url 再存 cookie |
| 4 | 课程作业页 parseHwQuestions 没调用 FontDecoder，加密字体题干/选项会错题 | 接入 NewFontDecoder(page) 解码题干与选项 |
| 5 | api/work 的 workId 优先用 property.workid（可能与 jobid 不同） | 改以 jobid 去 work- 前缀为准，workid 兜底 |
| 6 | 多选答案未排序去重（XXT 明确"否则提交失败"）；判断题词表缺 √/×/t/f/1/0/yes/no | normalizeLetters 排序去重；normalizeWorkAnswer 补齐词表；加单测 |
| 7 | **视频结尾确认**：Go 连续上报 isdrag=4 三次（验证码主因，参考 60/65 次验证码来自第 3 次结尾上报） | 移植 `_confirm_end`：3/6/12s 只读查卡片 → 补报一次结尾 → 等 5s 再查；结尾未确认返回 SUCCESS(待确认)不判失败；开头近结尾先 cardPassed 只读确认；重置后补报 0 |
| 8 | getJobs 没给 job 带 card_num/knowledgeid，无法只读复查卡片 | cxJob 加 CardNum/KnowledgeID，getJobs 填充，新增 cardPassed |

## 二、按真实回执保留（与参考源码不同但正确）

| # | 差异 | 依据 |
|---|---|---|
| 1 | document/read 端点用 `/mooc-ans/job/` + checkMicroTopic/microTopicId/courseEngineInfo | 真实实测 `/ananas/job/document` 返 46B「无效的参数」，`/mooc-ans/` 返 45B 成功；协议 22-rust-patch-plan.md 明确此修复 |
| 2 | 章节检测提交用 form action 的 `addStudentWorkNewWeb` | 真实答题页 form action 即此，addStudentWorkNew 返「作业提交失败」；改后提交成功 |
| 3 | work/validate 门禁 status==3 | 真实提交前校验要求；参考无此步但平台已更新 |
| 4 | rt 正则支持 `-rt_0.5` 小数 | 早期协议文档记录实测存在 -rt_0.5；参考只认 1/d。多支持一个值不破坏 d/1 行为 |
| 5 | 风控字段透传（randomCaptureTime 等） | 真实协议研究记录这些字段由服务端下发；多带不破坏 |

## 三、存疑未改（需真实样本才能定）

1. clipTime 动态（start/end）vs 参考写死 `0_{duration}`：普通视频等价，分段视频未取得真实样本，保留动态实现（与协议总档一致）。
2. ananas/status 的 `ro=0`：参考无此参数，实测宽松接口忽略，保留。
3. 403 恢复无真正重登录：Go 仅 reloadCookies + 明确提示，参考有 relogin_if_needed；Go 无法自动重登（需用户扫码），属环境限制。
4. AI failover 的 JSON 解析失败不触发切 provider、反馈重做闭环未移植：属增强功能，不影响当前真实答题（题库命中为主）。
5. 课程作业富文本/多空答案（`tiankongsize`/`answerEditor`）：当前未取得真实多空样本，保留简单文本提交。

## 四、验证

- `gofmt` / `go vet` / `go build` / `go test ./...` 全通过
- 新增/更新单测：康熙部首断言、判断题词表、多选排序、字体解析真实 dump
- 真实账号：QR 自动出码正常（id/qr_len=1404）、健康接口 200
- 服务已重启（8090 = Go）

## 五、结论

当前协议**主体正确**。本次对照 XueXiTong-Plus 修复了 8 处确凿差异（其中视频结尾确认是最关键的实质协议错误——原实现会主动触发验证码），并按真实回执保留了 5 处与参考不同但正确的实现。存疑 5 项均需真实样本才能定夺，不影响主链路。
