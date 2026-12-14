//go:build unix

package eklenti

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
)

// kontrolKomutu, kontrolün sürecidir: metin komut sh ile çalışır. Süreç kendi
// süreç grubunda başlar ki süre dolunca bütün alt süreçleriyle sonlandırılsın.
func kontrolKomutu(ctx context.Context, t kontrolTanimi) *exec.Cmd {
	var cmd *exec.Cmd
	if t.Kabuk != "" {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", t.Kabuk)
	} else {
		cmd = exec.CommandContext(ctx, t.Komut[0], t.Komut[1:]...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// surecAgaciniSonlandir, kontrol sürecini ve süreç grubundaki bütün alt
// süreçleri sonlandırır.
func surecAgaciniSonlandir(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return cmd.Process.Kill()
	}
	return nil
}
