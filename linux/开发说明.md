# Phone Mic · Linux 源码

[安装与使用](使用说明.md)

## 构建

从项目根目录运行 [Linux 构建与测试](../docs/development.md#linux)。头文件在自定义路径时，给 linux/native/build.sh 传入同时含有 pipewire-0.3 和 spa-0.2 的目录。音频组件动态链接目标系统的 libpipewire-0.3.so.0，GTK 界面使用系统 Python 和 GObject Introspection。关闭窗口后，当前用户的接收服务仍可运行。

## 运行原理和安全边界

- 手机通过 Web Audio 采集声音，按每包 40 毫秒、每秒 48000 个 16 位单声道采样输出。服务只允许本机指定私网地址所在网段访问，验证 Host、Origin、配对密钥、会话 IP 及序号。音频通信使用 HTTPS，配对码输错达到限制会暂时限流。手机中断后约 4 秒清除会话。
- 接收器与音频进程使用匿名 SOCK_SEQPACKET，PipeWire 注册为 Audio/Source。没有扬声器回放节点。固定长度缓冲区包含抖动容限，长时间积压会丢弃旧数据。无人收音、用户静音或断开时不保留可供日后播放的声音。
- 本机控制套接字位于用户运行目录的 phone-mic/control.sock，目录权限 0700，套接字 0600。服务器根签发密钥只在创建时位于内存，服务端私钥保存在本用户状态目录内。二维码密钥仅随用户主动查看的配对页导出。请避免分享配对信息。
- 可通过使用说明中的 SSH 命令在可信的电脑上获取离线配对页。

## 验证

- 优先通过仓库根目录 scripts/linux-test.sh 在临时会话执行验证。以下独立测试均从 linux 目录运行。
- tests/source_test.py 仅用于安装前的隔离测试。在未启动 Phone Mic 的 Linux 目录下运行，临时创建原生输入，验证捕获前丢弃、有效音频和重置静音。
- 安装完成后可在隔离显示器下运行 xvfb-run -a python3 tests/panel_test.py 和 xvfb-run -a dbus-run-session -- tests/launcher.sh。需要 Xvfb、gtk-launch、xwininfo。面板预览图使用演示数据。
- tests/controls.py 在空闲时执行换码、停止、启动和证书校验，**会让已有配对链接失效**。只在测试实例上手动运行。
- tests/live.cjs 用隔离的 Playwright 测试进程和合成音源执行跨机器测试。需要指定 PLAYWRIGHT_MODULE、已核实的 SSH 别名和服务器测试目录，其下包含 tests/measure.py。PHONE_MIC_CHROMIUM_ONLY=1 可单独测 Chromium。Linux 上还可用 xvfb-run -a python3 tests/webkit_linux.py 通过 WebKitGTK、手输配对码和 pw-record 验证。测试不使用物理麦克风。运行前确认无其他客户端正在收音。
