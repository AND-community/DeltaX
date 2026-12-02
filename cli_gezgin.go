package main

// cli_gezgin.go — deltax agac (ls-tree) ve deltax goster kayıt:yol: kayıtlı
// ağacı gezme (bkz. gezgin.go).

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lucian95511/and/dil"
)

// cliAgac: deltax agac [kayıt] [yol] — bir klasörün kayıttaki içeriği ve her
// girdiyi son değiştiren kayıt. Tek argüman bir kayıt gösterimi değilse yol
// sayılır.
func cliAgac(o *cliOturum, args []string) error {
	if len(args) > 2 {
		return kullanimHatasi{}
	}
	ref, yol := "", ""
	switch len(args) {
	case 1:
		if _, err := kayitCoz(o.dataDir, o.p, args[0]); err == nil {
			ref = args[0]
		} else {
			yol = args[0]
		}
	case 2:
		ref, yol = args[0], args[1]
	}
	kayit, _, agac, err := gezginAgaci(o.dataDir, o.p, ref)
	if err != nil {
		return err
	}
	klasor := gezginKlasoru(yol)
	if g, ok := agac[klasor]; ok && klasor != "" {
		// Bir dosya verildi: tek satır.
		o.yaz(fmt.Sprintf("%10s  %s", boyutYaz(g.Boyut), safe(klasor)))
		return nil
	}
	girdiler, ok := klasorIcerigi(agac, klasor)
	if !ok {
		return fmt.Errorf(dil.T("%s kaydında böyle bir klasör yok: %s"), kisaHash(kayit), klasor)
	}
	son := sonDegistirenler(o.dataDir, o.p.ID, kayit, klasor, girdiler)
	adW := 0
	for _, g := range girdiler {
		adW = max(adW, len([]rune(safe(g.Ad)))+1)
	}
	adW = min(adW, 40)
	for _, g := range girdiler {
		ad, boyut := safe(g.Ad), boyutYaz(g.Boyut)
		if g.Klasor {
			ad += "/"
			boyut = dil.F("%d dosya", g.Boyut)
		}
		satir := fmt.Sprintf("%-*s  %10s", adW, ad, boyut)
		if g.Klasor {
			satir = o.boya(renkMavi, satir)
		}
		if s, ok := son[g.Ad]; ok {
			satir += "  " + o.boya(renkSari, kisaHash(s.Hash)) + " " + safe(ilkSatir(s.Commit.Mesaj)) +
				o.boya(renkSoluk, " · "+s.Commit.TS.Local().Format("2006-01-02"))
		}
		o.yaz(satir)
	}
	return nil
}

// cliDosyaGoster, deltax goster kayıt:yol — dosyanın o kayıttaki içeriğini
// yazar (klasörse içeriğini listeler).
func cliDosyaGoster(o *cliOturum, arg string) error {
	ref, yol, _ := strings.Cut(arg, ":")
	kayit, _, agac, err := gezginAgaci(o.dataDir, o.p, ref)
	if err != nil {
		return err
	}
	yol = gezginKlasoru(yol)
	g, ok := agac[yol]
	if !ok {
		if _, klasorVar := klasorIcerigi(agac, yol); klasorVar {
			return cliAgac(o, []string{kayit, yol})
		}
		return fmt.Errorf(dil.T("%s kaydında böyle bir dosya yok: %s"), kisaHash(kayit), yol)
	}
	_, data, err := nesneOku(o.dataDir, o.p.ID, g.Hash)
	if err != nil {
		return err
	}
	if ikiliMi(data) && o.renk {
		// Terminale ikili veri basılmaz; yönlendirilmiş çıktıya olduğu gibi yazılır.
		return errors.New(dil.F("%s ikili bir dosya (%s); içeriği için çıktıyı bir dosyaya yönlendir", yol, boyutYaz(g.Boyut)))
	}
	_, err = o.cikti.Write(data)
	return err
}
