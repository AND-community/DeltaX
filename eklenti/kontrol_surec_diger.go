//go:build !unix && !windows

package eklenti

import (
	"context"
	"os/exec"
)

// kontrolKomutu: süreç grubu olmayan platformlarda yalnızca doğrudan
// çalışan komutlar desteklenir (kabuk yok).
func kontrolKomutu(ctx context.Context, t kontrolTanimi) *exec.Cmd {
	if t.Kabuk != "" {
		return exec.CommandContext(ctx, "sh", "-c", t.Kabuk)
	}
	return exec.CommandContext(ctx, t.Komut[0], t.Komut[1:]...)
}

func surecAgaciniSonlandir(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
