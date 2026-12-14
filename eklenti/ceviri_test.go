package eklenti

import (
	"encoding/json"
	"testing"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	anadil "github.com/lucian95511/and/dil"
	"github.com/lucian95511/and/dil/diltest"
)

func TestCeviriKapsami(t *testing.T) {
	diltest.Kapsam(t, "ceviri.json", ceviriVerisi, diltest.Tara(t, "."))
}

// DeltaX'in çevirileri AND'ın ortak kataloğuna girmez: telefonda AND'la aynı
// süreçte çalışırken AND'ın aynı metni (ör. ayarlardaki "açık" → "on") kendi
// çevirisinde kalır, DeltaX'inki ("açık" → "open") yalnızca DeltaX'te geçer.
func TestCeviriOrtakKataloguEzmez(t *testing.T) {
	and, err := anadil.Gomulu()
	if err != nil {
		t.Fatal(err)
	}
	var deltax map[string]map[string]string
	if err := json.Unmarshal(ceviriVerisi, &deltax); err != nil {
		t.Fatal(err)
	}
	if !anadil.Ayarla("en") {
		t.Fatal("en etkinleşmedi")
	}
	t.Cleanup(func() { anadil.Ayarla(anadil.Kaynak) })
	ayrisan := 0
	for kaynak, c := range deltax {
		a := and[kaynak]["en"]
		if a == "" || c["en"] == "" || a == c["en"] {
			continue
		}
		ayrisan++
		if got := anadil.T(kaynak); got != a {
			t.Errorf("AND'ın %q çevirisi DeltaX'inkiyle ezildi: %q (%q olmalı)", kaynak, got, a)
		}
		if got := dil.T(kaynak); got != c["en"] {
			t.Errorf("DeltaX'te %q = %q; %q olmalı", kaynak, got, c["en"])
		}
	}
	if ayrisan == 0 {
		t.Skip("AND'la çevirisi ayrışan ortak metin yok")
	}
}
