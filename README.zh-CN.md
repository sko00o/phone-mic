# Phone Mic

[English](README.md) · [项目主页](https://sko00o.github.io/phone-mic/?lang=zh) · [观看操作演示](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Demo.mp4) · [开源许可](LICENSE)

把手机变成电脑的无线麦克风，支持 **macOS、Windows 和 Linux**。在电脑上打开 Phone Mic，用手机扫码，在 Safari 或 Chrome 中即可通过局域网传音。手机无需安装 App，也无需注册账号。

[下载最新版本](https://github.com/sko00o/phone-mic/releases/latest) · [构建和测试](docs/development.md) · [GitHub Actions](https://github.com/sko00o/phone-mic/actions)

[![Mac 接收窗口和手机网页，画面使用示例二维码、配对码与合成音频](docs/media/preview.zh-CN.png)](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Demo.mp4)

桌面预览 · [Windows](docs/media/windows.zh-CN.png) · [Linux](docs/media/linux.zh-CN.png) · [macOS 和手机](docs/media/preview.zh-CN.png)

## 选择接收端

下载后可用 [SHA256SUMS](https://github.com/sko00o/phone-mic/releases/latest/download/SHA256SUMS) 核对文件。手机页面和电脑端会按设备语言显示中文或英文。

| 电脑 | 下载文件 | 在通话或录音应用中选择 |
| --- | --- | --- |
| [Linux x86_64](linux/使用说明.md) · Ubuntu 24.04、PipeWire | [PhoneMic-Linux-x86_64.tar.gz](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Linux-x86_64.tar.gz) | Phone Mic |
| [Windows 10 / 11 x64](windows/使用说明.txt) | [PhoneMic-Windows-x86_64.zip](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Windows-x86_64.zip) | CABLE Output |
| [macOS 14+](使用说明.txt) · Apple Silicon 与 Intel | [PhoneMic-macOS-universal.zip](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-macOS-universal.zip) | Phone Mic |

- **Linux**　解压后进入 PhoneMic-Linux 目录，用需要收音的账号执行以下命令。将 PRIVATE_IPV4 换成本机的局域网 IPv4。第二条命令用于安装可选的 GTK 桌面窗口，第三条可选命令让服务随用户会话启动。没有桌面的服务器可执行 ~/.local/bin/phone-mic pair 查看二维码。安装器会保护已存在的安装。

      ./install.sh PRIVATE_IPV4
      ./desktop/install.sh
      systemctl --user enable phone-mic.service

- **Windows**　安装官方 [VB-CABLE](https://vb-audio.com/Cable/) 并重启后，解压运行 PhoneMic.exe。Phone Mic 将声音送入 CABLE Input，录音或通话应用的麦克风选 **CABLE Output**。安装驱动后，检查普通播放和通话输出是否仍是常用的扬声器或耳机。没有虚拟线时可以先测手机音量。第三方驱动由厂商提供，Windows 接收程序未做 Authenticode 签名。
- **macOS**　解压后打开 Phone Mic，按窗口指引安装内置的 Core Audio 驱动。安装驱动需要管理员验证。应用和驱动使用本地签名，未经 Apple 公证。若系统未加载驱动，请先保存工作再重新启动。独立的 PhoneMic-Driver.pkg 与应用内的副本一致。

## 一键更新

从 v1.5 起，接收端会在启动时和之后每隔 24 小时向 GitHub 检查正式版。看到「更新至 …」时，先结束传音，再点一次更新。静音时仍在连接，程序会等你断开。下载后会校验发布清单签名和安装包。更新成功会清理上一版程序，保留证书、设置和已安装的驱动。新版启动失败会尝试回退。重开后请重新扫码。

没有桌面的 Linux 服务器可用 `~/.local/bin/phone-mic check-update` 检查，运行 `~/.local/bin/phone-mic update` 更新。更新通过 GitHub Releases 下载，网络异常时可改用 GitHub 官方 API。请求不会附带音频、局域网地址或配对信息。用环境变量 `PHONE_MIC_NO_UPDATE_CHECK=1` 启动接收端可关闭后台检查。[首次升级和恢复说明](docs/updates.md#中文)

## 连接手机

1. 手机和电脑接入同一可信局域网，打开电脑上的 Phone Mic。
2. 手机扫码后用 Safari 或 Chrome 打开链接，也可以手动输入电脑显示的 HTTPS 地址和 8 位配对码。首次连接请先核对地址和证书。
3. 点击「开始传音」，允许浏览器使用麦克风，保持网页在前台。在电脑的通话、录音或语音输入应用中允许麦克风权限，选择上表对应的输入设备。播放设备选扬声器或耳机。
4. 再次点击麦克风可静音或恢复。点「结束传音」即可停止。

### 同时传音到其他电脑

先在手机上核对其他电脑的 HTTPS 证书。开始传音前，在手机网页展开「添加其他电脑」，输入对应电脑的局域网 IPv4 地址或完整 HTTPS 地址，以及它自己的 8 位配对码。默认端口为 47831。

当前最多同时连接三台电脑，包含主机。移除或断开附加电脑不会影响其他连接。主机断开或手机点击「结束传音」时，所有连接都会停止传音。

### 证书与配对

首次连接时，手机可能要求信任接收端生成的本地根证书。请使用电脑端的证书说明核对网址和 SHA-256 指纹。只通过可信方式传递公开的 .cer 文件，切勿复制 identity.pem。信任证书会改变手机的信任设置，结束使用后可以移除。请勿公开二维码、配对码或包含密钥的链接。接收端重启或换码后需要重新配对。

### 数据流

- 手机只采集一次麦克风。每个接收端分别配对、传输、限流，各自使用局域网 HTTPS。附加连接直接从手机发往指定地址，主电脑不代理其他设备的音频。连接地址必须在同一子网。
- 48 kHz 单声道 16 位 PCM，每包 40 毫秒，每台接收端约 0.77 Mbit/s 音频负载。每台电脑一次只允许一部手机占用。接收服务使用固定长度的队列，不写录音文件。目标应用有各自的联网和存储行为。
- 手机网页不加载第三方资源。每个附加连接的浏览器 Worker 只能访问一台指定电脑的输出接口。不会保存附加设备的配对信息，刷新页面后要重新添加。
- 操作系统的录音权限仍然有效。仅同一 Linux 用户会话内的应用能直接使用其虚拟源。容器、远程桌面和独立服务账号可能需要单独接入对应音频会话。

## 通话和语音输入

手机有波形但应用没声音时，先检查接收端是否显示「仅测音量」。若是，请先确认驱动或 PipeWire 已就绪，再重新开始传音。录音、通话或语音输入应用仍需系统麦克风权限。使用网页时，浏览器和网站都需要授权。若应用只使用系统默认输入，请在系统声音设置中选用上表中的输入设备。Mac 版「接入其他 App」可引导你检查授权。

## 源码和第三方组件

Phone Mic 采用 [GPL-3.0-only](LICENSE) 开源，可下载[与安装包对应的 PhoneMic-Source.tar.gz](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Source.tar.gz)。参阅[第三方声明](NOTICE.md)、[贡献指南](CONTRIBUTING.md)和[安全问题私密报告方式](SECURITY.md)。

[Mac 驱动与上游来源](docs/macos.md) · [Linux 接收服务](linux/开发说明.md) · [Windows 接收器](windows/使用说明.txt)

Mac 驱动基于 BlackHole v0.7.2，保留 [上游完整源码及 GPL v3 许可](driver/upstream)。发布包包含相应驱动源码和修改，驱动安装包内附上游许可。Linux 与 Windows 版本使用 go-qrcode，macOS 与 Windows 版本使用 golang.org/x/sys。第三方许可随相应产物提供。
