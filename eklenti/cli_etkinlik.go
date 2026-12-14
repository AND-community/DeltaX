package eklenti

// cli_etkinlik.go — deltax etkinlik (activity): katkıda bulunanlar, haftalık
// kayıtlar ve son etkinlik (bkz. etkinlik.go).

import (
	"fmt"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

func cliEtkinlik(o *cliOturum, args []string) error {
	if len(args) > 0 {
		return kullanimHatasi{}
	}
	e := etkinlikHesapla(o.dataDir, o.p, o.g, time.Now())
	o.yaz(o.boya(renkKalin, dil.F("Kayıt: %d · Katkıda bulunan: %d · Dal: %d · Etiket: %d · Sürüm: %d · Açık sorun: %d · Açık istek: %d",
		e.ToplamKayit, len(e.Katkilar), e.Dal, e.Etiket, e.Surum, e.AcikSorun, e.AcikIstek)))
	if e.Sinirli {
		o.yaz(o.boya(renkSoluk, dil.F("(yalnızca en yeni %d kayıt sayıldı)", etkinlikKayitSiniri)))
	}
	o.yaz("")
	o.yaz(o.boya(renkKalin, dil.T("Katkıda bulunanlar")))
	adW := 0
	for _, k := range e.Katkilar {
		adW = max(adW, len([]rune(safe(k.Ad))))
	}
	for _, k := range e.Katkilar {
		ad := safe(k.Ad) + strings.Repeat(" ", adW-len([]rune(safe(k.Ad))))
		imza := ""
		if k.Peer != "" {
			imza = o.boya(renkYesil, " ✓")
		}
		o.yaz(fmt.Sprintf("  %6d  %s%s  %s", k.Kayit, ad, imza,
			o.boya(renkSoluk, dil.F("%d dosya", k.Dosya)+" · "+k.Ilk.Local().Format("2006-01-02")+" – "+k.Son.Local().Format("2006-01-02"))))
	}
	o.yaz("")
	o.yaz(o.boya(renkKalin, dil.F("Son %d hafta", len(e.Haftalar))))
	enCok := 0
	for _, h := range e.Haftalar {
		enCok = max(enCok, h.Kayit)
	}
	for _, h := range e.Haftalar {
		o.yaz(fmt.Sprintf("  %s  %3d  %s", h.Baslangic.Format("2006-01-02"), h.Kayit, o.boya(renkMavi, cubuk(h.Kayit, enCok, 40))))
	}
	o.yaz("")
	o.yaz(o.boya(renkKalin, dil.T("Son etkinlik")))
	for _, a := range e.Akis[:min(len(e.Akis), 15)] {
		o.yaz("  " + o.boya(renkSoluk, a.TS.Local().Format("2006-01-02 15:04")) + "  " + safe(a.Metin))
	}
	return nil
}
