# Updating Phone Mic

[中文](#中文) · [Official releases](https://github.com/sko00o/phone-mic/releases/latest)

## First upgrade from 1.4 or earlier

Download the full package for your computer from the official release, compare the file with SHA256SUMS and end any phone session. Older receivers do not have an update button.

- **Mac** — Quit Phone Mic. Replace the entire app at its current location. Use a writable folder such as `~/Applications`. Keep the working HAL driver. The app is locally signed without Apple notarization.
- **Windows** — Quit Phone Mic. Extract the complete PhoneMic folder and replace the packaged files in the same user-writable folder. Keep VERSION and the licenses next to the executable. Shortcuts still work at the original path. VB-CABLE is a separate driver. PhoneMic.exe has no Authenticode signature.
- **Linux** — Close the panel. Note whether the user service is running and stop it with `systemctl --user stop phone-mic.service`. Keep a copy of `~/.local/lib/phone-mic` until startup succeeds. From the verified package, copy `dist/phone-mic`, `native/phone-mic-source`, VERSION, LICENSE, NOTICE.md and licenses into that existing directory. Keep both binaries executable. If you use the panel, run `./desktop/install.sh`. Leave the user unit, symlink and state directory in place. Start the service again if it was running and check `~/.local/bin/phone-mic status`. After confirming success, remove only your temporary backup. The normal install script is for a new installation.

## Subsequent updates

Open the receiver. A check runs at startup and once per 24 hours while it is running. You can also click the version action to check. End the stream, including a muted one, and choose **Update to …**. Wait for the app to reopen. Pair again using the new QR code. A stopped receiver stays stopped. Only the application is updated, without requiring administrator access.

On a headless Linux machine, run as the user who installed it.

```sh
~/.local/bin/phone-mic version
~/.local/bin/phone-mic check-update
~/.local/bin/phone-mic update
```

Automatic checks fetch a signed manifest from GitHub Releases. From v1.5.1, if a direct request fails, the updater can look up the same release through the public GitHub API and verify it against the same signing key. Package downloads start only after your action. The transfer uses HTTPS and includes no pairing data or audio. GitHub can see the usual web request information, such as the public IP. To turn off background checks, set `PHONE_MIC_NO_UPDATE_CHECK=1` in the receiver's launch environment. On Linux, use the service environment. Manual checks still work.

## If something goes wrong

- If GitHub is unreachable or verification fails, leave the installed app in place and retry later. Streaming on the LAN works without a successful update check.
- Keep the app in a local location that you can write to. Exit other copies. On Windows, leave the new app open for a few seconds so it can remove the old executable.
- If startup fails during handoff, Phone Mic tries to restore the existing installation. If recovery is incomplete or power was lost, preserve the hidden `.phone-mic-update-…` directory and reinstall from a verified package. Keep the certificate and settings directories. Never share a private key, QR code or pairing link in an issue.

## 中文

### 从 v1.4 或更早版本升级

旧版没有更新按钮。先从[正式发布页](https://github.com/sko00o/phone-mic/releases/latest)下载完整安装包，核对 SHA256SUMS，结束传音，再手动升级一次。

- **Mac**　退出接收端，原位替换整个应用。建议放在可写的 `~/Applications` 目录。已正常工作的虚拟麦克风驱动可以保留。应用为本地签名，未做 Apple 公证。
- **Windows**　退出程序，完整解压 PhoneMic 文件夹，在原有的可写目录中替换安装包内的文件。保留 VERSION 和许可证目录，原路径上的快捷方式仍然可用。VB-CABLE 单独管理，程序未做 Authenticode 签名。
- **Linux**　关闭窗口，记下服务是否在运行，用 `systemctl --user stop phone-mic.service` 停止服务。先备份 `~/.local/lib/phone-mic`。将核验过的安装包里的 `dist/phone-mic`、`native/phone-mic-source`、VERSION、LICENSE、NOTICE.md 和 licenses 复制到原安装目录，保留两个程序的执行权限。如已安装桌面窗口，在解压目录运行 `./desktop/install.sh`。保留原用户服务、符号链接和状态目录。原来运行中的服务用 `systemctl --user start phone-mic.service` 恢复，用 `~/.local/bin/phone-mic status` 检查。确认正常后再清理临时备份。原安装脚本仅用于新装。

### 后续版本

接收端在启动时及运行期间每隔 24 小时检查一次 GitHub 正式版，也可以点窗口上方的「检查更新」。发现新版后先结束传音，静音也要断开。点击「更新至 …」并等待完成。接收端会保持原来的启停状态，重新接收时请扫新二维码。更新仅替换应用，无需管理员权限。

服务器用安装时的普通账号运行 `~/.local/bin/phone-mic check-update` 检查，用 `~/.local/bin/phone-mic update` 安装。后台检查只读取发布信息和签名清单，安装包等你确认后才下载。从 v1.5.1 起，直接连接失败时会改用 GitHub 官方 API 获取同一版本，仍然使用相同公钥验签。GitHub 会收到公网 IP 等常规请求信息。请求不会携带配对数据和音频。将接收端启动环境中的 `PHONE_MIC_NO_UPDATE_CHECK` 设为 `1` 可关闭后台检查，仍可手动检查。Linux 在用户服务环境中设置。

如果网络不可用或校验失败，可以稍后重试，局域网收音仍能工作。Windows 更新完成后请保持窗口打开几秒，让系统释放旧程序。新版启动失败时会尝试恢复。如果遇到断电或提示需重新安装，请保留隐藏的 `.phone-mic-update-…` 备份目录，从已校验的正式包重新安装，并保留证书和设置。请勿在公开反馈中附带私钥、二维码或配对链接。
