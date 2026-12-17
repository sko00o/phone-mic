## Phone Mic 1.3

Use your phone's browser as a microphone for up to three computers on one
trusted network. This release adds English alongside Chinese in the phone
page and desktop receivers, updates the mute and input indicators, and
includes installation guides, source and license notices.

[Watch the demo](https://github.com/sko00o/phone-mic/releases/download/v1.3.0/PhoneMic-Demo.mp4) · [Setup](https://github.com/sko00o/phone-mic/blob/v1.3.0/README.md) · [中文说明](https://github.com/sko00o/phone-mic/blob/v1.3.0/README.zh-CN.md)

| Platform / 平台 | Download / 下载 | Recording input / 录音输入 |
| --- | --- | --- |
| Linux x86-64 · Ubuntu 24.04 | [Linux tar.gz](https://github.com/sko00o/phone-mic/releases/download/v1.3.0/PhoneMic-Linux-x86_64.tar.gz) | Phone Mic |
| Windows 10 / 11 x64 | [Windows zip](https://github.com/sko00o/phone-mic/releases/download/v1.3.0/PhoneMic-Windows-x86_64.zip) | CABLE Output |
| macOS 14+ · Apple silicon / Intel | [Mac zip](https://github.com/sko00o/phone-mic/releases/download/v1.3.0/PhoneMic-macOS-universal.zip) | Phone Mic |

- Linux needs a user session with PipeWire and WirePlumber. The GTK panel is optional.
- Windows needs [VB-CABLE](https://vb-audio.com/Cable/) installed separately. The app is unsigned.
- The Mac zip includes the driver. Install it once with administrator approval. The app and driver are signed locally without Apple notarization.
- Check SHA256SUMS before opening. PhoneMic-Source.tar.gz contains the matching source and build scripts. The demo uses a synthetic signal and an inactive QR code.

### 中文

手机无需安装 App。用 Safari 或 Chrome 扫码，核对接收端地址和证书后点击「开始传音」，允许麦克风并保持页面在前台。需要同时传给其他电脑时，先展开「添加其他电脑」，逐一输入地址和各自的配对码。

Linux 需 PipeWire 和 WirePlumber。Windows 程序未签名，需另装 VB-CABLE 并重启。Mac 压缩包已带驱动，安装驱动需要管理员验证，应用与驱动使用本地签名，未经 Apple 公证。请核对 SHA256SUMS，妥善保管配对信息。
