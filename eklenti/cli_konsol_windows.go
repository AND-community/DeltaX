//go:build windows

package eklenti

import (
	"os"

	"golang.org/x/sys/windows"
)

const cpUTF8 = 65001 // UTF-8 kod sayfası

// konsoluHazirla, Windows konsolunu komut satırı çıktısına hazırlar: çıktı kod
// sayfasını UTF-8 yapar (Türkçe karakterler bozulmasın) ve renk kodlarını
// (sanal terminal işleme) açar. Dönen işlev konsolu eski hâline getirir; renk,
// renk kodlarının kullanılabildiğini söyler. Konsol değilse (çıktı bir dosyaya
// ya da boruya gidiyorsa) hiçbir şey yapmaz.
func konsoluHazirla() (geriAl func(), renk bool) {
	h := windows.Handle(os.Stdout.Fd())
	var kip uint32
	if windows.GetConsoleMode(h, &kip) != nil {
		return func() {}, false
	}
	eskiCP, cpErr := windows.GetConsoleOutputCP()
	if cpErr == nil && eskiCP != cpUTF8 {
		_ = windows.SetConsoleOutputCP(cpUTF8)
	}
	renk = kip&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 ||
		windows.SetConsoleMode(h, kip|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
	return func() {
		_ = windows.SetConsoleMode(h, kip)
		if cpErr == nil && eskiCP != cpUTF8 {
			_ = windows.SetConsoleOutputCP(eskiCP)
		}
	}, renk
}
