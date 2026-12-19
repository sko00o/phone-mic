//go:build darwin || windows

package main

import (
	"context"
	"local/phonemic/internal/update"
)

var upgrades = update.New(buildVersion)
var updateCtx, stopChecks = context.WithCancel(context.Background())

// Called by the native UI between event dispatches. Downloads take place off
// the UI thread. Never let a sender join between the idle check and shutdown.
func finishDesktop(s *server) (restart bool) {
	p := upgrades.Take()
	if p == nil {
		return false
	}
	if s != nil {
		if !s.reserveUpdate() {
			p.Close()
			upgrades.Finish(update.ErrBusy)
			return false
		}
		s.stop()
	}
	err := p.Relaunch(s == nil)
	upgrades.Finish(err)
	return err != nil && s != nil
}
func watchDesktop()         { go upgrades.Watch(updateCtx) }
func clickUpdate(s *server) { upgrades.Click(updateCtx, s != nil && s.status().Active) }

func stopDesktopUpdates() { stopChecks(); upgrades.Discard() }

type updateView struct {
	Text, Hint                     string
	Disabled, Offer, Done, Recover bool
}

func updateLabel(v update.State, zh, active bool) updateView {
	t := func(a, b string) string {
		if zh {
			return a
		}
		return b
	}
	r := updateView{Text: t("检查更新", "Check updates"), Hint: t("从 GitHub 检查正式版", "Check GitHub for a stable release")}
	switch v.Phase {
	case "current":
		r.Text = t("已是最新", "Up to date")
	case "checking":
		r.Text = t("检查中…", "Checking…")
		r.Disabled = true
	case "downloading":
		r.Text = t("下载并验证…", "Verifying…")
		r.Disabled = true
	case "staged", "installing":
		r.Text = t("安装中…", "Installing…")
		r.Disabled = true
	case "done":
		r.Done = true
	case "available":
		if active {
			r.Text = t("停止传音再更新", "Stop stream first")
			r.Disabled = true
		} else {
			r.Text = t("更新至 ", "Update to ") + v.Latest
			r.Hint = t("安装后自动重新打开，需重新扫码", "Installs and reopens. Scan the new QR code.")
			r.Offer = true
		}
	case "error":
		switch v.Error {
		case "network":
			r.Text = t("网络错误 · 重试", "Offline · Retry")
		case "invalid":
			r.Text = t("校验失败 · 重试", "Invalid · Retry")
		case "launch":
			r.Text = t("已回退 · 重试", "Rolled back · Retry")
		case "restore":
			r.Text = t("需重新安装", "Reinstall app")
		case "changed":
			r.Text = t("版本变化 · 重试", "Recheck version")
		case "busy":
			r.Text = t("稍后重试", "Retry later")
		default:
			r.Text = t("检查目录权限", "Check folder")
		}
	}
	return r
}
