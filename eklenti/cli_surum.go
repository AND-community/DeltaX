package eklenti

// cli_surum.go — deltax surum (release) ve deltax arsiv (archive): sürümler
// ve kaynak kodu arşivi (bkz. surum.go).

import (
	"fmt"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// cliSurum: deltax surum [liste] | yayinla <etiket> [kayıt] [-t başlık]
// [-m notlar] | goster <etiket> | arsiv <etiket> [-o klasör] | sil <etiket>.
func cliSurum(o *cliOturum, args []string) error {
	alt := "liste"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		alt, args = args[0], args[1:]
	}
	switch alt {
	case "liste", "list", "ls":
		if len(args) > 0 {
			return kullanimHatasi{}
		}
		surumler := surumleriOku(o.dataDir, o.p.ID, o.g)
		if len(surumler) == 0 {
			o.yaz(dil.T("Henüz sürüm yok (yayınlamak için: deltax surum yayinla <etiket>)."))
			return nil
		}
		for i, s := range surumler {
			satir := o.boya(renkSari, "◆ "+safe(s.Etiket)) + "  " + o.boya(renkKalin, safe(s.Baslik)) + "  " +
				o.boya(renkSoluk, kisaHash(s.Kayit)+" · "+safe(s.Yazar)+" · "+s.KayitTS.Local().Format("2006-01-02"))
			if i == 0 {
				satir += "  " + o.boya(renkYesil, dil.T("en son"))
			}
			o.yaz(satir)
		}
		return nil

	case "yayinla", "create", "new":
		baslikSec, notSec := []string{"-t", "--baslik", "--title"}, []string{"-m", "--notlar", "--notes"}
		s, kalan, err := secenekleriAyir(args, append(append([]string{}, baslikSec...), notSec...), nil)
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
		ben, err := kimligiOku(o.dataDir)
		if err != nil {
			return err
		}
		baslik, _ := ilkVar(s, baslikSec...)
		notlar, _ := ilkVar(s, notSec...)
		sr, err := surumYayinla(o.dataDir, o.p.ID, o.g, kalan[0], ref, baslik, notlar, ben)
		if err != nil {
			return err
		}
		o.yaz(dil.F("Sürüm yayınlandı: %s %s (%s)", o.boya(renkSari, "◆ "+safe(sr.Etiket)), safe(sr.Baslik), kisaHash(sr.Kayit)))
		o.yaz(o.boya(renkSoluk, dil.T("Üyeler bunu DeltaX'ten bir sonraki gönderimde (ya da çekişte) alır.")))
		return nil

	case "goster", "show", "view":
		if len(args) != 1 {
			return kullanimHatasi{}
		}
		surumler := surumleriOku(o.dataDir, o.p.ID, o.g)
		sr, err := surumBul(surumler, args[0])
		if err != nil {
			return err
		}
		o.yaz(o.boya(renkSari, "◆ "+safe(sr.Etiket)) + " " + o.boya(renkKalin, safe(sr.Baslik)))
		o.yaz(dil.F("%s yayınladı", safe(sr.Yazar)) + " · " + sr.TS.Local().Format("2006-01-02 15:04") + " · " +
			o.boya(renkSari, kisaHash(sr.Kayit)) + " · " + o.boya(renkYesil, safe(imzaDurumAciklamasi(o.g, sr.YazarPeer, sr.Imza))))
		if notlar := strings.TrimSpace(sr.Notlar); notlar != "" {
			o.yaz("")
			for satir := range strings.SplitSeq(notlar, "\n") {
				o.yaz("    " + safe(satir))
			}
		}
		onceki, oncekiVar, kayitlar := surumDegisiklikleri(o.dataDir, o.p.ID, surumler, sr)
		o.yaz("")
		if oncekiVar {
			o.yaz(o.boya(renkKalin, dil.F("%d kayıt (%s sürümünden bu yana)", len(kayitlar), safe(onceki.Etiket))))
		} else {
			o.yaz(o.boya(renkKalin, dil.F("Kayıtlar (%d)", len(kayitlar))))
		}
		for _, k := range kayitlar {
			o.yaz("  " + o.boya(renkSari, kisaHash(k.Hash)) + " " + safe(ilkSatir(k.Commit.Mesaj)) + o.boya(renkSoluk, " · "+safe(k.Commit.Yazar)))
		}
		return nil

	case "arsiv", "download", "archive":
		s, kalan, err := secenekleriAyir(args, []string{"-o", "--cikti", "--output"}, nil)
		if err != nil {
			return err
		}
		if len(kalan) != 1 {
			return kullanimHatasi{}
		}
		sr, err := surumBul(surumleriOku(o.dataDir, o.p.ID, o.g), kalan[0])
		if err != nil {
			return err
		}
		return o.arsivYaz(sr.Kayit, surumArsivAdi(o.p.Ad, sr.Etiket), s)

	case "sil", "delete":
		if len(args) != 1 {
			return kullanimHatasi{}
		}
		ben, err := kimligiOku(o.dataDir)
		if err != nil {
			return err
		}
		if err := surumSil(o.dataDir, o.p.ID, o.g, args[0], ben); err != nil {
			return err
		}
		o.yaz(dil.F("%s sürümü silindi (etiket duruyor).", safe(args[0])))
		return nil
	}
	return kullanimHatasi{dil.F("bilinmeyen seçenek: %s", alt)}
}

// cliArsiv: deltax arsiv [kayıt] [-o klasör] — kaydın dosyalarını .zip olarak yazar.
func cliArsiv(o *cliOturum, args []string) error {
	s, kalan, err := secenekleriAyir(args, []string{"-o", "--cikti", "--output"}, nil)
	if err != nil {
		return err
	}
	if len(kalan) > 1 {
		return kullanimHatasi{}
	}
	ref := ""
	if len(kalan) == 1 {
		ref = kalan[0]
	}
	kayit, err := kayitCoz(o.dataDir, o.p, ref)
	if err != nil {
		return err
	}
	ad := dosyaAdiTemizle(o.p.Ad) + "-" + kisaHash(kayit)
	if ref != "" && dalAdiDenetle(ref) == nil {
		ad = surumArsivAdi(o.p.Ad, ref)
	}
	return o.arsivYaz(kayit, ad, s)
}

// arsivYaz, kaydın arşivini -o klasörüne (yoksa çalışılan klasöre) yazar.
func (o *cliOturum) arsivYaz(kayit, ad string, secenekler map[string]string) error {
	klasor, ok := ilkVar(secenekler, "-o", "--cikti", "--output")
	if !ok {
		klasor = o.cwd
	}
	yol, err := kaynakArsivi(o.dataDir, o.p.ID, kayit, ad, klasor)
	if err != nil {
		return err
	}
	o.yaz(fmt.Sprintf("%s (%s)", yol, kisaHash(kayit)))
	return nil
}
