# Third-Party Notices

前端静态资源中的以下文件用于学习通二维码签到（生成预览/扫描解码），未修改原协议实现：

- `internal/web/web/qr.js`：精简 QR Code 字节模式编码器，来自 [tong174/xxt-signin-helper](https://github.com/tong174/xxt-signin-helper)（Apache-2.0）。
- `internal/web/web/jsqr.min.js`：二维码解码器，来自 [coolsnowwind/jsQR](https://github.com/coolsnowwind/jsQR)（Apache-2.0）。

相关签到协议参考：

- [cxOrz/chaoxing-signin](https://github.com/cxOrz/chaoxing-signin)
- [myitmx/chaoxing_sign](https://github.com/myitmx/chaoxing_sign)
- [tong174/xxt-signin-helper](https://github.com/tong174/xxt-signin-helper)（`docs/PROTOCOL.md`）
- [aquamarine5/ChaoxingSignFaker](https://github.com/aquamarine5/ChaoxingSignFaker)（二维码格式解析、`signDetail` 过期校验与多账号连续代签流程参考）
- [lihe-he/xuexitong](https://github.com/lihe-he/xuexitong)（`docs/protocol.md` 二维码抢签与状态码笔记参考）

服务端二维码图片解码依赖：

- [github.com/makiuchi-d/gozxing](https://github.com/makiuchi-d/gozxing) v0.1.1（MIT License，ZXing 的 Go 移植，用于监听截图文件夹时本地解码二维码）
