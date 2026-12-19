# 构建、测试与发布

以下命令均从仓库根目录执行。Go 使用 go.mod 中声明的工具链版本。三端按 Go 文件后缀选择原生实现，共用 receiver.go、outputs.go、cert.go 和 web/。构建不要求在开发机安装虚拟驱动。

## 基础检查

    go mod download
    go mod verify
    go vet ./...
    go test -race -count=1 -v ./...
    python3 scripts/test_release.py

接收端测试包括证书指纹与地址限制、配对限流、来源 IP 和 Origin 绑定、帧顺序、静音和过期回收。音频线测试检查设备热插拔、拒绝扬声器、立体声转换、缓冲区上限、出错时释放与内存固定。Windows 上的竞态检测需要支持 Go 的 MinGW-w64 编译器，发行程序本身使用纯 Go 构建。

## macOS 与浏览器

在安装了 Xcode Command Line Tools、Go 和 Node.js 的 Mac 上执行

    npm ci --prefix tests --ignore-scripts
    tests/node_modules/.bin/playwright install chromium webkit
    ./build.sh
    ./tests/guide.sh
    node tests/site.cjs
    ./tests/mobile.sh
    TEST_MULTI=1 go test -race -v -count=1 -run '^TestBrowserOutputs$' -timeout 120s .
    ./tests/loop.sh
    ./release.sh

生成 Universal 应用、驱动及可下载 ZIP。测试直接从解开的安装包加载驱动二进制，用合成信号检查回环，不向系统安装驱动。浏览器测试通过回环地址临时接收，使用独立浏览器配置和临时测试证书，不需要真机麦克风。多端测试会创建三个接收服务，验证各自收到声音、一起静音、恢复、失效隔离、逐台移除和最终停止。

只需更新中英文首页截图时，在完成构建后执行 ./tests/demo.sh --poster-only，保留现有视频。

可选的演示录制需要 FFmpeg 的 H.264 编码支持。构建后执行 ./tests/demo.sh，录制本地浏览器、示例 SwiftUI 窗口和合成音频驱动的电平变化。演示视频不带音轨。

## Linux

在 Ubuntu 24.04 x86_64 上安装编译和测试依赖，软件包列表见 [工作流](../.github/workflows/ci.yml)。使用普通用户执行

    mkdir -p .cache
    ./linux/build.sh
    ./linux/native/build.sh
    go test -c -o .cache/receiver.test .
    ./scripts/linux-test.sh
    python3 scripts/package.py linux

测试使用临时 HOME、D-Bus、PipeWire、WirePlumber、PulseAudio 插件和 Xvfb。用 FFmpeg 读取指定虚拟源，检查 500 Hz 测试音与静音后的输出，并启动 GTK 面板。脚本只面向 WirePlumber 0.4 的隔离测试环境，不碰用户已安装的服务。具体安装方法见 [Linux 使用说明](../linux/使用说明.md)。

## Windows

在 Windows x64 上用 PowerShell、Go 与 Python 3 执行

    go test -v ./...
    ./windows/build.ps1

运行时仅调用系统 DLL，不打包第三方驱动。Windows 测试实际创建隐藏的 Win32 窗口，检查正常配对、换码、停止、中英文状态、静音、缩放和 WinMM 系统接口。队列测试使用模拟音频端点。CI 不安装 VB-CABLE。

安装标准 VB-CABLE 的电脑可单独执行以下测试。请先关闭正在使用虚拟线的应用，以免其他应用收到测试音。测试通过临时的本机 HTTPS 接收端发送两种频率的声音，读取 CABLE Output 并验证中间的静音间隔。音频仅在内存中处理。

    $env:PHONE_MIC_VB_CABLE_TEST = '1'
    try {
        go test -count=1 -v -run '^TestWindowsCableLoopback$' .
    } finally {
        Remove-Item Env:PHONE_MIC_VB_CABLE_TEST
    }

## 自动发布

普通的 main 提交、面向 main 的 PR 以及手动运行会执行三个平台的任务。只有推送版本标签才会发布。每次发布要先修改 VERSION 和 native/Info.plist，更新 docs/release.md 及其中的版本链接，把提交合入 main，再在对应提交执行

    git tag "v$(cat VERSION)"
    git push origin "v$(cat VERSION)"

- 版本格式为 v主版本.次版本.修订号。标签必须与 VERSION 相符，并指向 main 可追溯的提交。请勿移动已经发布的标签。
- 三端构建和测试都通过后，发布任务下载当前运行的制品，校验文件、内置驱动、版本、架构及敏感内容，使用 git archive 生成完整源码并计算 SHA-256。GitHub Release 使用仓库的 GITHUB_TOKEN，只有发布任务请求 contents: write。
- 依赖的 Actions 固定到提交。标签构建的临时制品保留一天，Release 中的资产独立保存。安装包、驱动、演示视频与源码包均提供 SHA-256 校验。
- Mac 端为本地签名，Windows 端未做 Authenticode 签名。分发时应使用可信发布页并核对 SHA256SUMS。

## 真机验收

使用同一局域网中的手机，分别验证电脑上选中的录音设备、实际通话应用的电平、静音和退出。三台同时接收时，撤销附加电脑的配对后，其他两台应继续收音。模拟音源、Wine 和 CI 的无硬件测试不能覆盖真实手机证书信任、驱动加载和目标应用的权限。

## 更新签名和网站

流水线用各平台的真实安装包验证解压与版本。发布任务先构建签名工具，只有签名步骤读取 `phone-mic-releases` 环境的 `PHONE_MIC_UPDATE_SEED`。该环境限制为版本标签。密钥是标准 Base64 编码的 32 字节 Ed25519 种子。签名工具会核对内置公钥、签署版本清单并自验，密钥缺失或不匹配就停止发布。签名清单也会列入 SHA256SUMS。

不要把私钥写到项目、日志或发布文件里。计划换钥时，先修改发布工具和验签逻辑，用原密钥签发信任下一把公钥的过渡版本，再调整发布环境。旧密钥丢失或泄露时暂停自动发布，通过独立核验的手动升级分发新公钥。派生项目需要自己的发布地址、密钥和任务条件。

只有 Mac 驱动实际变化时才更新 `driver/VERSION`。应用内升级不会安装系统驱动。网站使用 main 分支的 docs 目录。装好测试浏览器后用 `node tests/site.cjs` 验证两种语言、演示和各平台的下载。
