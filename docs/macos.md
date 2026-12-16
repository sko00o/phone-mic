# Phone Mic

[使用说明](../使用说明.txt) · [Mac 驱动源码和配置](../driver) · [验证工具](../tests)

接收器使用 SwiftUI、Go 标准库和 Core Audio。手机端只使用浏览器自带的 Web Audio 和 Fetch，无需安装 App。页面不加载外部资源或跟踪脚本。Mac App 内含驱动安装包。

## 独立应用

双击 Phone Mic.app 启动，安装驱动后可作为任何支持 Core Audio 输入设备的应用的麦克风。不需要启动其他工具、账号或外部后端。手机浏览器从接收端加载网页。按 ⌥⌘G 打开通用授权指引，可拖入应用查看路径，或将选中的图标拖到支持手动添加的系统列表。麦克风授权由实际收音的应用发起。引导不修改隐私数据库，也不读取应用的授权记录。

## 工作方式

- 从以太网和 Wi-Fi 接口中选择一个私有 IPv4，绑定到该地址的 TCP 47831 端口。端口被占用时自动选择临时端口。校验来源子网、Host 和 Origin。局域网应允许设备互访。
- 二维码的 URL 片段携带随机的 192 位密钥。手输时可用 8 位数字配对，输错 6 次后限流一分钟。链接和配对码可重复使用，换码、停止接收或重启使旧链接失效。一次只接受一个绑定来源 IP 的发送会话。
- HTTPS 按 IP 生成证书，有效期 180 天，CA 签名密钥不落盘。手机是否信任证书由设备所有者决定。接收端不会安装证书或更改系统隐私设置。证书和服务器私钥位于用户的 Application Support/PhoneMic 下，不在项目里。
- 优先使用 AudioWorklet，部分旧版浏览器可用 ScriptProcessor。每 40 毫秒发送 1920 个 16 位单声道 PCM 采样，48 kHz。若手机使用不同采样率则在客户端转换。有效载荷约 0.77 Mbit/s。HTTPS POST 兼容 HTTP/2 和 HTTP/1.1。最多 4 个在途请求，接收端重排有限数量的数据包，延迟过大时跳过积压。音频回调使用有限长度的无锁环形缓冲区，向两声道写入相同信号。
- 接收器按 UID 直接打开隐藏的 PhoneMic_2_UID 输出，普通应用从可见的 PhoneMic_UID 输入读取。找不到目标时只显示音量，不回退到扬声器。传音使用局域网，无公网中继、录音文件或登录启动项。
- 应用正常退出或手机掉线时尝试恢复先前的默认输入，前提是设备仍在且用户尚未选择其他输入。异常强制退出后如有需要请手动切换。

## 构建和测试

[通用安装包构建、浏览器测试和驱动回环测试](development.md)。可在运行应用后通过 tests/trust.sh IP 端口，对指定的本机根证书检查 Apple Security、OpenSSL 和 HTTPS。测试不会向钥匙串写入证书。

## 驱动来源

driver/upstream 中的源代码和 plist 来自 [Existential Audio 的 BlackHole 源码](https://github.com/ExistentialAudio/BlackHole/tree/561d934c77a1fa64987e01ccabe890fed30e181f)，Git 标签 v0.7.2，提交 561d934c77a1fa64987e01ccabe890fed30e181f。Go 模块归档校验值为 h1:DAehXYaRfIEQsB970ygFLlKGVLmjsFgyofl1om/KoTQ=。上游许可和版权声明见 [GPL v3](../driver/upstream/LICENSE)。

Phone Mic 是独立的本机构建。driver/config.h 负责设备命名、隐藏的输出端、双声道和采样率。driver/hal.patch 修正 UID 参数长度检查、独立设备的对象归属和作用域过滤。driver/build.sh 使用独立的包标识、图标和工厂 UUID。没有包含厂方发行的预编译驱动或品牌图标。
