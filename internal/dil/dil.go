// Package dil, DeltaX'in arayüz dilidir: AND'ın dil paketinin DeltaX'in kendi
// sözlüğüyle (eklenti/ceviri.json) çalışan eşi. Çağrılar AND'ınkiyle aynıdır
// (dil.T, dil.F, dil.N, dil.K); etkin dil de AND'ınkidir.
//
// Fark: DeltaX'in çevirileri AND'ın ortak kataloğuna katılmaz. Mobilde DeltaX
// AND'la aynı süreçte çalışır; DeltaX'teki "Gönder"in karşılığı ("Push")
// AND'ın ve Özel Chat'in "Gönder"ini ("Send") değiştirmemeli, AND'ın "açık"ı
// ("on") da DeltaX'in "açık"ını ("open"). Sözlükte olmayan metin AND'ın
// kataloğundan çevrilir (ör. "vazgeç").
package dil

import (
	"sync/atomic"

	anadil "github.com/lucian95511/and/dil"
)

// sozluk, DeltaX'in çevirileridir; Kur'dan önce boştur (yalnızca AND'ın
// kataloğu kullanılır).
var sozluk atomic.Pointer[anadil.Sozluk]

// Kur, DeltaX'in çeviri dosyasını sözlük yapar (eklenti paketinin açılışı).
func Kur(veri []byte) error {
	s, err := anadil.YeniSozluk(veri)
	if err != nil {
		return err
	}
	sozluk.Store(s)
	return nil
}

// T, Türkçe kaynak metnin etkin dildeki karşılığıdır (bkz. AND'ın dil.T'si).
func T(kaynak string) string { return sozluk.Load().T(kaynak) }

// F, biçim metnini çevirip doldurur (bkz. AND'ın dil.F'si).
func F(bicim string, args ...any) string { return sozluk.Load().F(bicim, args...) }

// N, sayıya göre tekil/çoğul biçimi seçer (bkz. AND'ın dil.N'si).
func N(n int, bicim string, args ...any) string { return sozluk.Load().N(n, bicim, args...) }

// K, metni olduğu gibi döndürür; yalnızca "bu metin çevrilir" işaretidir
// (bkz. AND'ın dil.K'sı).
func K(kaynak string) string { return kaynak }

// Baslat, komut satırının açılışta etkin dili belirlemesidir (bkz. AND'ın
// dil.Baslat'ı).
func Baslat(dataDir string) string { return anadil.Baslat(dataDir) }

// OrtamdanAyarla, AND'ın AND_DIL ile ilettiği dili etkinleştirir.
func OrtamdanAyarla() string { return anadil.OrtamdanAyarla() }
