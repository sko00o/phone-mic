# Phone Mic

[English](README.md) · [观看操作演示](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Demo.mp4) · [开源许可](LICENSE)

把手机当作电脑的麦克风。手机在局域网内用浏览器采音，无需安装手机 App。一次采音可同时发送至 **1 到 3 台** Linux、Windows 或 Mac 电脑。

[下载最新版本](https://github.com/sko00o/phone-mic/releases/latest) · [构建和测试](docs/development.md) · [GitHub Actions](https://github.com/sko00o/phone-mic/actions)

[![Mac 接收窗口和手机网页，画面使用示例二维码、配对码与合成音频](docs/media/preview.png)](https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-Demo.mp4)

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

- **Windows**　安装官方 [VB-CABLE](https://vb-audio.com/Cable/) 并重启后，解压运行 PhoneMic.exe。程序只向标准虚拟音频线的 CABLE Input 写入声音。它不会选用默认扬声器。没有虚拟线时手机可以测音量。第三方驱动由厂商提供，Windows 接收程序未做 Authenticode 签名。
- **macOS**　解压后打开 Phone Mic，按窗口指引安装内置的 Core Audio 驱动。安装驱动需要管理员验证。应用和驱动使用本地签名，未经 Apple 公证。若系统未加载驱动，请先保存工作再重新启动。独立的 PhoneMic-Driver.pkg 与应用内的副本一致。

## 连接手机

1. 手机和各台电脑接入同一可信局域网，确保设备之间可以直接访问。打开各台电脑上的 Phone Mic。
2. 手机用相机扫描第一台电脑的二维码，用 Safari 或 Chrome 打开。也可以输入页面显示的 HTTPS 地址和 8 位配对码。
3. 需要多端传音时，先确认手机浏览器信任每台电脑的 HTTPS 证书。回到主页面，展开「添加其他电脑」，输入第二台电脑的地址和它自己的配对码。可再添加一台。端口默认 47831，也可填写完整的 HTTPS 地址。所有接收端都需要支持多端传音的版本。
4. 点击「开始传音」并允许浏览器访问手机麦克风。保持网页在前台。每台电脑的目标应用都需要获得其操作系统的麦克风权限。系统扬声器保持原样。
5. 再次点击麦克风即可一起静音和恢复。点「移除」只断开选中的附加电脑。主连接断开或点击「结束传音」时，手机会停止向所有电脑发音。附加电脑意外断开不会影响其他连接。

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

Mac 驱动基于 BlackHole v0.7.2，保留 [上游完整源码及 GPL v3 许可](driver/upstream)。发布包包含相应驱动源码和修改，驱动安装包内附上游许可。Linux 与 Windows 版本使用 go-qrcode，Windows 另使用 golang.org/x/sys。第三方许可随相应产物提供。
