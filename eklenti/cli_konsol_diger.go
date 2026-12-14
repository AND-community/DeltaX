//go:build !windows

package eklenti

// konsoluHazirla, Windows dışında bir şey yapmaz: terminaller UTF-8 ve renk
// kodlarını zaten anlar (bkz. cli_konsol_windows.go).
func konsoluHazirla() (geriAl func(), renk bool) { return func() {}, true }
