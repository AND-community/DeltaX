//go:build windows

package eklenti

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

const (
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// kontrolKomutu, kontrolün sürecidir: metin komut cmd.exe ile çalışır
// ("/d /s /c" — AutoRun betikleri çalışmaz, komut satırı olduğu gibi geçer).
// Masaüstünde konsol penceresi açılmasın diye pencere oluşturulmaz.
func kontrolKomutu(ctx context.Context, t kontrolTanimi) *exec.Cmd {
	var cmd *exec.Cmd
	attr := &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNewProcessGroup | createNoWindow}
	if t.Kabuk != "" {
		kabuk := os.Getenv("ComSpec")
		if kabuk == "" {
			kabuk = "cmd.exe"
		}
		cmd = exec.CommandContext(ctx, kabuk)
		attr.CmdLine = `"` + kabuk + `" /d /s /c "` + t.Kabuk + `"`
	} else {
		cmd = exec.CommandContext(ctx, t.Komut[0], t.Komut[1:]...)
	}
	cmd.SysProcAttr = attr
	return cmd
}

// surecAgaciniSonlandir, kontrol sürecini bütün alt süreçleriyle sonlandırır
// (cmd.exe'nin başlattığı go, node… süreçleri kendiliğinden kapanmaz).
func surecAgaciniSonlandir(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := kill.Run(); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
