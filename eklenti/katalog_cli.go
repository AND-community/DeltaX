package eklenti

// katalog_cli.go — deltax katalog: bu bilgisayardaki katalogda (DeltaX'in
// AND'da açıkken eşlerden aldığı açık depolar) arar. Komut satırı AND'a
// bağlanmaz; katalog DeltaX açıldıkça güncellenir.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

func cliKatalog(o *cliOturum, args []string) error {
	sirala := siralaEtkinlik
	yildizli := false
	var sozcukler []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--yildizli", "--starred":
			yildizli = true
		case "--sirala", "--sort":
			if i+1 >= len(args) {
				return kullanimHatasi{}
			}
			i++
			switch args[i] {
			case siralaEtkinlik, "activity":
				sirala = siralaEtkinlik
			case siralaYildiz, "stars":
				sirala = siralaYildiz
			case siralaAd, "name":
				sirala = siralaAd
			default:
				return kullanimHatasi{dil.F("bilinmeyen sıralama: %s (etkinlik, yildiz ya da ad)", args[i])}
			}
		default:
			if strings.HasPrefix(a, "--") {
				return kullanimHatasi{}
			}
			sozcukler = append(sozcukler, a)
		}
	}
	ben := ""
	if k, err := kimligiOku(o.dataDir); err == nil {
		ben = k.PeerID
	}
	kat := katalogAc(o.dataDir, ben)
	liste := kat.depolar(strings.Join(sozcukler, " "), sirala)
	if yildizli {
		liste = slices.DeleteFunc(liste, func(d katalogDepoOzeti) bool { return !d.Yildizladim })
	}
	if len(liste) == 0 {
		switch {
		case len(sozcukler) > 0:
			o.yaz(dil.T("Aramayla eşleşen açık depo yok."))
		case yildizli:
			o.yaz(dil.T("Henüz bir depo yıldızlamadın: Keşfet'te bir depoda y'ye bas."))
		default:
			o.yaz(dil.T("Bu bilgisayardaki katalog boş: açık depolar, DeltaX AND'da açıkken eşlerden gelir."))
		}
		return nil
	}
	an := simdi()
	for _, d := range liste {
		k := d.K
		bas := o.boya(renkKalin, safe(k.Ad))
		if k.Dil != "" {
			bas += "  " + o.boya(renkMavi, safe(k.Dil))
		}
		if d.Yildiz > 0 {
			bas += "  " + o.boya(renkSari, "★ "+strconv.Itoa(d.Yildiz))
		}
		sahip := kisaPeer(k.Sahip)
		switch {
		case k.Sahip == ben && ben != "":
			sahip = dil.T("sen")
		case safe(k.YazarAd) != "":
			sahip = safe(k.YazarAd) + " · " + sahip
		}
		o.yaz(bas + "  " + o.boya(renkSoluk, sahip+" · "+goreliZaman(depoEtkinligi(k), an)))
		if k.Aciklama != "" {
			o.yaz("    " + safe(k.Aciklama))
		}
		if len(k.Konular) > 0 {
			o.yaz("    " + o.boya(renkSoluk, "#"+strings.Join(k.Konular, " #")))
		}
		if k.Kaynak != nil {
			kaynak := k.Kaynak.Sahip + "/" + k.Kaynak.Depo
			if ko, ok := kat.depoOzeti(*k.Kaynak); ok {
				kaynak = safe(ko.K.Ad) + " (" + kaynak + ")"
			}
			o.yaz("    " + o.boya(renkSoluk, dil.F("fork: %s", kaynak)))
		}
		o.yaz("    " + o.boya(renkSoluk, k.Sahip+"/"+k.Depo))
	}
	return nil
}
