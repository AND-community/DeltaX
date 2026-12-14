package eklenti

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"
)

// TestDelta_GidisDonus: delta, hedefi tabandan birebir yeniden kurar; benzer
// içerikte hedeften çok küçüktür.
func TestDelta_GidisDonus(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	rastgele := func(n int) []byte {
		b := make([]byte, n)
		r.Read(b)
		return b
	}
	var satirlar []string
	for i := range 4000 {
		satirlar = append(satirlar, strings.Repeat("x", i%40)+" satır")
	}
	metin := []byte(strings.Join(satirlar, "\n"))
	degismis := bytes.Replace(metin, []byte("xxxxxxxxxx satır"), []byte("değişti"), 3)
	degismis = append([]byte("başa eklenen satır\n"), degismis...)
	ikili := rastgele(200_000)
	ikiliDegismis := append(append(append([]byte{}, ikili[:50_000]...), rastgele(100)...), ikili[60_000:]...)

	durumlar := []struct {
		ad           string
		taban, hedef []byte
		kucukOlmali  bool
	}{
		{"metin", metin, degismis, true},
		{"ikili", ikili, ikiliDegismis, true},
		{"ayni", metin, metin, true},
		{"bos-taban", nil, metin, false},
		{"bos-hedef", metin, nil, false},
		{"ikisi-bos", nil, nil, false},
		{"kisa", []byte("abc"), []byte("abd"), false},
		{"ilgisiz", rastgele(10_000), rastgele(10_000), false},
		{"tekrarli", bytes.Repeat([]byte{0}, 100_000), bytes.Repeat([]byte{0}, 100_001), true},
	}
	for _, d := range durumlar {
		delta := deltaOlustur(d.taban, d.hedef)
		got, err := deltaUygula(d.taban, delta)
		if err != nil {
			t.Fatalf("%s: %v", d.ad, err)
		}
		if !bytes.Equal(got, d.hedef) {
			t.Fatalf("%s: delta hedefi kurmadı (%d bayt yerine %d)", d.ad, len(d.hedef), len(got))
		}
		if d.kucukOlmali && len(delta)*20 > len(d.hedef) {
			t.Errorf("%s: delta %d bayt, hedef %d bayt — beklenenden büyük", d.ad, len(delta), len(d.hedef))
		}
	}
}

// TestDelta_BozukReddedilir: bozuk ya da kötü niyetli bir delta hata verir,
// taşmaz, sınırı aşan bir çıktı üretmez.
func TestDelta_BozukReddedilir(t *testing.T) {
	taban := []byte(strings.Repeat("merhaba dünya\n", 100))
	hedef := append([]byte("yeni\n"), taban...)
	iyi := deltaOlustur(taban, hedef)
	if _, err := deltaUygula(taban, iyi); err != nil {
		t.Fatal(err)
	}
	bozuklar := map[string][]byte{
		"bos":           nil,
		"yanlis-taban":  deltaOlustur(taban[1:], hedef),
		"kesik":         iyi[:len(iyi)-1],
		"bilinmeyen-op": append(append([]byte{}, iyi[:4]...), 9),
		"tasan-kopya":   {byte(len(taban)), 0x80, 0x01 /* hedef 128 */, deltaKopyala, 0xff, 0xff, 0xff, 0xff, 0x0f, 0x10},
		"uzun-ekle":     {byte(len(taban)), 0x05, deltaEkle, 0x7f, 'a'},
		"fazla-cikti":   append(append([]byte{}, iyi...), deltaEkle, 1, 'x'),
		"dev-hedef":     {byte(len(taban)), 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
	}
	for ad, d := range bozuklar {
		if ad == "tasan-kopya" || ad == "uzun-ekle" || ad == "dev-hedef" {
			// Taban boyutu tek baytlık varint'e sığmaz; başlığı gerçek boyutla kur.
			d = append(deltaBaslik(len(taban)), d[1:]...)
		}
		if _, err := deltaUygula(taban, d); err == nil {
			t.Errorf("%s: bozuk delta kabul edildi", ad)
		}
	}
}

// deltaBaslik, testler için yalnızca taban boyutunu kodlar.
func deltaBaslik(n int) []byte {
	var b []byte
	for x := uint64(n); ; x >>= 7 {
		if x < 0x80 {
			return append(b, byte(x))
		}
		b = append(b, byte(x)|0x80)
	}
}
