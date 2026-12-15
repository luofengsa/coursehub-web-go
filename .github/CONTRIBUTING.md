<!-- SPDX-License-Identifier: Apache-2.0 -->
# 贡献指南

感谢参与 CourseHub Web Go。提交贡献前，请阅读 [DCO 1.1](../DCO)、[Apache-2.0](../LICENSE)、[贡献者权益与版权链](../CONTRIBUTOR_RIGHTS.md) 与 [NOTICE](../NOTICE)。

## 开发与验证

- Go 版本：Go 1.23 或更新版本，模块为 `coursehub`。
- 常用检查：

  ```bash
  go build ./...
  go test ./...
  go vet ./...
  ```

- 前端位于 `internal/web/web/`，修改后执行 `go build ./...` 重新内嵌。
- 集成测试由 `CX_*` 环境变量显式启用。真实 Cookie、令牌、账号、`profiles/` 与 `web-data/` 内容不提交。
- 项目当前只有 Go 标准库依赖。新增依赖前先说明用途，并同步更新 `NOTICE` 与相关许可记录。

## DCO 提交签名

本项目使用 [Developer Certificate of Origin 1.1](../DCO)，不要求 CLA。

1. 在 Git 中设置署名：

   ```bash
   git config user.name "你的姓名"
   git config user.email "你的邮箱"
   ```

2. 每个提交都使用 `-s`：

   ```bash
   git commit -s -m "fix: 简明说明改动"
   ```

   提交说明末尾将出现 `Signed-off-by: 姓名 <邮箱>`。通过 Web 界面提交时，也在说明末尾加入同样格式的签名行。
3. 已提交但缺少签名时，在提交范围内补签：

   ```bash
   git commit --amend -s --no-edit
   git rebase --signoff origin/master
   ```

   `git rebase --signoff` 将签名补充到该范围中的每个提交；请按分支起点调整参数。
4. 推送前可在仓库根目录验证：

   ```bash
   bash scripts/check-dco.sh origin/master..HEAD
   ```

   脚本要求范围内每个非合并提交都包含与提交作者或提交者邮箱一致的 `Signed-off-by`。默认分支是 `master`。
5. 每个 PR 聚焦一个主题，避免混入无关重构。提交信息说明具体改动；不要在提交说明中附带无关的生成信息。

`Signed-off-by` 表示你同意 [DCO 1.1](../DCO) 的条款。请只对有权限提交的内容签名。

## 许可与版权

- 本项目采用 [Apache License 2.0](../LICENSE)。贡献者保留自己贡献的版权，并按 Apache-2.0 授予项目及下游使用者版权许可与适用的专利许可。
- 新建源文件顶部加入 SPDX 头：

  ```go
  // SPDX-FileCopyrightText: 2026 luofengsa and contributors
  // SPDX-License-Identifier: Apache-2.0
  ```

  JavaScript 使用 `//` 注释；HTML 注释放在 `<!DOCTYPE html>` 之后，避免触发浏览器的兼容模式。
- 引入第三方代码、数据或文档时，确认其许可证与 Apache-2.0 兼容，保留原版权与许可证，并在 `NOTICE` 或 `THIRD_PARTY_NOTICES.md` 中记录来源和修改。
- 贡献者名单见 [.github/CONTRIBUTORS.md](CONTRIBUTORS.md)。权益链详见 [CONTRIBUTOR_RIGHTS.md](../CONTRIBUTOR_RIGHTS.md)。
