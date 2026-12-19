package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"local/phonemic/internal/update"
)

var linuxUpdates = update.New(buildVersion)

func service(action string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := []string{"--user", action, "phone-mic.service"}
	if action == "show" {
		args = append(args, "--property=ActiveState", "--value")
	}
	out, err := exec.CommandContext(ctx, "/usr/bin/systemctl", args...).Output()
	return strings.TrimSpace(string(out)), err
}

func serviceHealthy(version string) bool {
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if x, e := request("status"); e == nil && x.Version == version && x.Driver && x.Node != 0 && x.Error == "" {
			return true
		}
		time.Sleep(160 * time.Millisecond)
	}
	return false
}

func installLinux(version string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if v, err := request("status"); err == nil && v.Active {
		return update.ErrBusy
	}
	p, err := update.Prepare(ctx, buildVersion, version)
	if err != nil {
		return err
	}
	defer p.Close()
	prior, err := service("show")
	if err != nil || (prior != "active" && prior != "inactive") {
		return update.ErrLocation
	}
	running := prior == "active"
	if running {
		v, e := request("reserve-update")
		if e != nil || !v.Reserved || v.Version != buildVersion {
			return update.ErrBusy
		}
		if _, err = service("stop"); err != nil {
			return update.ErrBusy
		}
	} else if _, e := request("status"); e == nil {
		return update.ErrBusy
	}
	err = p.Apply(func() error {
		if !running {
			return nil
		}
		if _, e := service("start"); e != nil || !serviceHealthy(version) {
			_, _ = service("stop")
			return update.ErrStart
		}
		return nil
	})
	if err != nil && running {
		if _, e := service("start"); e != nil || !serviceHealthy(buildVersion) {
			return update.ErrRestore
		}
	}
	return err
}

func linuxUpdateCommand(args []string) error {
	machine := args[0] == "update-json"
	install := args[0] == "update" || (machine && len(args) == 2)
	if (!machine && len(args) != 1) || len(args) > 2 {
		return errors.New("usage: phone-mic check-update | update")
	}
	state := update.State{Current: buildVersion, Phase: "current"}
	var err error
	if install && machine {
		state.Latest = args[1]
		if !update.Newer(state.Latest, buildVersion) {
			err = update.ErrInvalid
		}
	} else {
		state.Latest, err = update.Latest(context.Background(), buildVersion)
	}
	if err == nil && state.Latest != "" {
		state.Phase = "available"
		if install {
			err = installLinux(state.Latest)
			if err == nil {
				state.Phase = "done"
			}
		}
	}
	if err != nil {
		state.Error = update.Code(err)
		state.Phase = "error"
	}
	if machine {
		return json.NewEncoder(os.Stdout).Encode(state)
	}
	if err != nil {
		if errors.Is(err, update.ErrBusy) {
			return errors.New(ui("请先停止传音，稍后重试。", "Stop streaming and retry."))
		}
		return fmt.Errorf("%s (%s)", ui("更新失败", "Update failed"), state.Error)
	}
	switch state.Phase {
	case "available":
		fmt.Printf(ui("发现 Phone Mic %s，运行 phone-mic update 更新。\n", "Phone Mic %s is available. Run phone-mic update.\n"), state.Latest)
	case "done":
		fmt.Printf(ui("已更新到 Phone Mic %s。请重新扫码。\n", "Updated to Phone Mic %s. Scan the new QR code.\n"), state.Latest)
	default:
		fmt.Printf(ui("Phone Mic %s 已是最新版本。\n", "Phone Mic %s is up to date.\n"), buildVersion)
	}
	return nil
}
