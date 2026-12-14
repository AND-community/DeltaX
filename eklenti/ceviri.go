package eklenti

import (
	_ "embed"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// ceviriVerisi, bu eklentinin arayüz metinlerinin çevirileridir (biçim için
// bkz. dil paketi). AND'ın kendi kataloğunda olan metinler ("vazgeç",
// "Peer ID" …) buraya yazılmaz; eksiksizliğini TestCeviriKapsami denetler.
//
//go:embed ceviri.json
var ceviriVerisi []byte

// Çeviriler AND'ın ortak kataloğuna değil DeltaX'in kendi sözlüğüne girer
// (bkz. internal/dil): mobilde AND'la aynı süreçte çalışırken AND'ın ve öbür
// eklentilerin metinlerini değiştirmesinler.
func init() { _ = dil.Kur(ceviriVerisi) } // geçerliliğini TestCeviriKapsami denetler
