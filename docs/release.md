## Phone Mic 1.5

Use your phone as a wireless microphone for macOS, Windows, and Linux.
Scan the QR code to stream from your browser over the local network.
No mobile app required.

**One-click updates on all three desktops.** Starting with this version, Phone Mic checks GitHub for stable releases at launch and once a day. End your stream and click **Update to …** to install. It verifies the signed release manifest and package digest, preserves settings and certificates and cleans up previous app files after a successful update. If startup fails, it tries to roll back. Drivers stay in place.

From 1.4 or earlier, [upgrade once manually](https://github.com/sko00o/phone-mic/blob/v1.5.0/docs/updates.md). On headless Linux use `~/.local/bin/phone-mic check-update` and `~/.local/bin/phone-mic update` after the first upgrade.

[Project website](https://sko00o.github.io/phone-mic/) · [Watch the demo](https://github.com/sko00o/phone-mic/releases/download/v1.5.0/PhoneMic-Demo.mp4) · [Setup](https://github.com/sko00o/phone-mic/blob/main/README.md) · [中文说明](https://github.com/sko00o/phone-mic/blob/main/README.zh-CN.md)

| Platform / 平台 | Download / 下载 | Recording input / 录音输入 |
| --- | --- | --- |
| Linux x86-64 · Ubuntu 24.04 | [Linux tar.gz](https://github.com/sko00o/phone-mic/releases/download/v1.5.0/PhoneMic-Linux-x86_64.tar.gz) | Phone Mic |
| Windows 10 / 11 x64 | [Windows zip](https://github.com/sko00o/phone-mic/releases/download/v1.5.0/PhoneMic-Windows-x86_64.zip) | CABLE Output |
| macOS 14+ · Apple silicon / Intel | [Mac zip](https://github.com/sko00o/phone-mic/releases/download/v1.5.0/PhoneMic-macOS-universal.zip) | Phone Mic |

- Linux needs a user session with PipeWire and WirePlumber. The GTK panel is optional.
- Windows needs [VB-CABLE](https://vb-audio.com/Cable/) installed separately. Follow the vendor’s restart instructions. Choose **CABLE Output** as your microphone. Check that playback and communications still use your speakers or headphones. The app is unsigned.
- The Mac zip includes the driver. Install it once with administrator approval. The app and driver are signed locally without Apple notarization.
- Check SHA256SUMS before opening. PhoneMic-Source.tar.gz contains the matching source and build scripts. The demo uses a synthetic signal and an inactive QR code.

### 中文

把手机变成 macOS、Windows 和 Linux 电脑的无线麦克风。用 Safari 或 Chrome 扫码连接，在局域网内传音，手机无需安装 App。

**三端支持一键更新。** 从这个版本开始，启动时和每隔 24 小时自动检查 GitHub 正式版。结束传音，点「更新至 …」后，程序会检查发布清单签名和下载文件，更新成功后清理旧版，保留证书、设置和音频驱动。如果新版启动失败，会尝试恢复原版。

v1.4 或更早版本需先[手动升级一次](https://github.com/sko00o/phone-mic/blob/v1.5.0/docs/updates.md#中文)。Linux 服务器以后可用 `~/.local/bin/phone-mic update` 更新。重启接收端后请重新扫码。

核对接收端地址和证书后，点击「开始传音」，允许麦克风并保持网页在前台。Windows 的麦克风选 **CABLE Output**，普通播放和通话输出都选实际使用的扬声器或耳机。

Linux 需 PipeWire 和 WirePlumber。Windows 程序未签名，需另装 VB-CABLE 并重启。Mac 压缩包已带驱动，安装驱动需要管理员验证，应用与驱动使用本地签名，未经 Apple 公证。请核对 SHA256SUMS，妥善保管配对信息。
