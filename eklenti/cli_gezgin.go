package eklenti

// cli_gezgin.go — deltax agac (ls-tree) ve deltax goster kayıt:yol: kayıtlı
// ağacı gezme (bkz. gezgin.go).

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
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

// cliAra: deltax ara <metin> [kayıt] [-b] [-E] — git grep -n gibi "yol:satır:metin"
// yazar; eşleşme yoksa çıkış kodu 1'dir.
func cliAra(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, nil, []string{"-b", "--harf-duyarli", "--case-sensitive", "-E", "--duzenli", "--extended-regexp"})
	if err != nil {
		return err
	}
	if len(kalan) < 1 || len(kalan) > 2 {
		return kullanimHatasi{}
	}
	ref := ""
	if len(kalan) == 2 {
		ref = kalan[1]
	}
	_, duyarli := ilkVar(s, "-b", "--harf-duyarli", "--case-sensitive")
	_, duzenli := ilkVar(s, "-E", "--duzenli", "--extended-regexp")
	r, err := kodAra(o.dataDir, o.p, ref, kalan[0], aramaSecenekleri{harfDuyarli: duyarli, duzenli: duzenli})
	if err != nil {
		return err
	}
	for _, e := range r.Sonuclar {
		if e.Satir == 0 {
			o.yaz(o.boya(renkMavi, safe(e.Yol)))
			continue
		}
		o.yaz(o.boya(renkMavi, safe(e.Yol)) + ":" + o.boya(renkYesil, fmt.Sprint(e.Satir)) + ":" + safe(e.Metin))
	}
	if r.Sinirli {
		o.yaz(o.boya(renkSoluk, dil.F("(ilk %d gösteriliyor)", aramaSiniri)))
	}
	if len(r.Sonuclar) == 0 {
		return errSessiz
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
