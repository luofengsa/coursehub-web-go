<!-- SPDX-License-Identifier: Apache-2.0 -->
# 贡献者权益与版权链

本文件说明 CourseHub Web Go 如何记录贡献者权利、授权路径以及项目发布后的权利传承。本文件是治理说明，不修改 Apache License 2.0 或 DCO 1.1 的条款；与 LICENSE 冲突时以 LICENSE 为准。

## 基本原则

- 本项目采用 Apache License 2.0（见 LICENSE）。版权归 luofengsa、各位贡献者及原权利人所有；贡献者保留自己原创贡献的版权，不转让给组织或维护者。
- 本项目不要求签署 CLA。每个提交通过 DCO 1.1 的 Signed-off-by 表明贡献者有权按 Apache-2.0 提交该贡献。
- 贡献者依 Apache-2.0 第 2 条授予版权许可，并依第 3 条授予适用的专利许可；第 6 条保留商标权，项目名称和标志不随代码许可一并授权。
- 已按 Apache-2.0 发布的贡献，其许可对已发布的副本持续有效。贡献者可以停止后续贡献，已发布版本继续按原许可证使用。

## 权益链

1. **来源：DCO 1.1。** 原创贡献由提交者使用 `git commit -s` 签署；基于他人作品的贡献保留原作品版权、LICENSE 与 NOTICE，仅在该许可证允许时提交，并注明来源和修改。代传作品须有原作者符合 DCO 的认证记录。
2. **记录：Git 历史与签名。** 每个非合并提交的说明末尾包含 `Signed-off-by: 姓名 <邮箱>`，签名邮箱与提交作者或提交者邮箱一致。Git 历史、Signed-off-by 与 .github/CONTRIBUTORS.md 共同构成可追溯记录。
3. **承继：保留原权利。** 合并与发布时保留原版权声明、LICENSE、NOTICE、第三方许可及修改说明。本流程自本次许可证与 DCO 治理提交起生效；历史提交的既有版权与许可保持不变，不因历史提交缺少 DCO 签名而失效。
4. **发布：统一许可。** 项目原创代码与修改按 Apache-2.0 发布；第三方材料保留各自许可证，并在 NOTICE 或其他 THIRD_PARTY 文件中列明。下游使用、修改、再分发时遵守 Apache-2.0，包括保留版权、许可与 NOTICE 声明，以及对修改文件标注修改。
5. **追溯与更正。** 贡献者可在 .github/CONTRIBUTORS.md 记录署名与角色；如发现归属、署名或来源记录有误，可通过仓库 Issue 或维护者联系渠道提出更正。名单是致谢与角色记录，具体版权归属仍以源文件头、NOTICE、DCO 签名与 Git 历史为准。

## 维护者义务

- 维护 LICENSE、NOTICE、源文件 SPDX 头和贡献者记录；
- 合并前核对提交的 DCO 签名、内容来源与许可证兼容性；
- 审核新引入的第三方代码、数据与文档，保留原版权、许可和修改说明；
- 合并时保留作者、提交者、Signed-off-by 和原版权声明。

## 文件索引

| 文件 | 作用 |
| --- | --- |
| LICENSE | Apache License 2.0 完整条款 |
| NOTICE | 项目版权、第三方及上游声明 |
| DCO | Developer Certificate of Origin 1.1 原文 |
| .github/CONTRIBUTORS.md | 贡献者署名与角色记录 |
| .github/CONTRIBUTING.md | 开发、提交签名与许可流程 |
| .github/PULL_REQUEST_TEMPLATE.md | PR 的 DCO 与许可核对清单 |
| scripts/check-dco.sh | 本地检查提交范围中的 DCO 签名 |
