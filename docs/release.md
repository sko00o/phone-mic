手机用 Safari 或 Chrome 扫码配对，点击「开始传音」后保持网页在前台。多台电脑同时使用时，先在手机展开「添加其他电脑」，逐一输入对应地址和配对码。最多同时连接三台，每台都需要受手机信任的 HTTPS 证书。

| 系统 | 下载文件 | 应用中选择的麦克风 |
| --- | --- | --- |
| Linux x86_64 | PhoneMic-Linux-x86_64.tar.gz | Phone Mic |
| Windows 10 / 11 x64 | PhoneMic-Windows-x86_64.zip | CABLE Output |
| macOS 14+，Apple Silicon 或 Intel | PhoneMic-macOS-universal.zip | Phone Mic |

- Linux 使用 PipeWire、WirePlumber 和用户级 systemd，安装步骤见压缩包内的中文说明。
- Windows 需先单独安装 [VB-CABLE](https://vb-audio.com/Cable/)。接收程序未经 Authenticode 签名。没有虚拟线时只能查看音量。
- Mac 应用已内置驱动安装包，单独的 PhoneMic-Driver.pkg 无需重复下载。应用与驱动使用本地签名，未经 Apple 公证。安装驱动需要管理员验证。
- 建议使用 SHA256SUMS 核对文件。PhoneMic-Source.tar.gz 包含对应的完整源码和构建脚本。
