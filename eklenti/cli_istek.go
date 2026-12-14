package eklenti

// cli_istek.go — deltax istek: birleştirme istekleri (GitHub'daki pull
// request; bkz. istek.go).

import (
	"errors"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// cliIstek: deltax istek [liste [--hepsi]] | ac <başlık> [--kaynak dal]
// [--hedef dal] [-m açıklama] | goster <no> | fark <no> | yorum <no> -m <metin>
// | onayla <no> | birlestir <no> [--sikistir | --ileri | --yontem <y>] |
// kapat <no> | yeniden-ac <no>.
func cliIstek(o *cliOturum, args []string) error {
	alt := "liste"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		alt, args = args[0], args[1:]
	}
	switch alt {
	case "liste", "list", "ls":
		return o.cliKonuListesi(olayIstek, args)

	case "ac", "new", "create", "open":
		metinSec := []string{"-m", "--metin", "--body"}
		kaynakSec := []string{"--kaynak", "--head", "-H"}
		hedefSec := []string{"--hedef", "--base", "-B"}
		s, kalan, err := secenekleriAyir(args, append(append(append([]string{}, metinSec...), kaynakSec...), hedefSec...), nil)
		if err != nil {
			return err
		}
		baslik := strings.TrimSpace(strings.Join(kalan, " "))
		if baslik == "" {
			return kullanimHatasi{dil.T("isteğin başlığı gerekli")}
		}
		kaynak, ok := ilkVar(s, kaynakSec...)
		if !ok {
			kaynak = o.p.AktifDal
		}
		hedef, ok := ilkVar(s, hedefSec...)
		if !ok {
			hedef = varsayilanHedefDal(o.p, kaynak)
		}
		ben, err := kimligiOku(o.dataDir)
		if err != nil {
			return err
		}
		metin, _ := ilkVar(s, metinSec...)
		id, err := istekAc(o.dataDir, o.p.ID, o.g, baslik, metin, kaynak, hedef, ben.Ad)
		if err != nil {
			return err
		}
		o.yaz(dil.F("Birleştirme isteği açıldı: %s %s (%s → %s)", o.boya(renkSari, konuNo(id)), safe(baslik), safe(kaynak), safe(hedef)))
		o.olayNotlari(id)
		return nil

	case "kontrol", "check", "checks":
		return o.cliIstekKontrol(args)

	case "goster", "show", "view":
		if len(args) != 1 {
			return kullanimHatasi{}
		}
		k, err := o.konuSec(olayIstek, args[0])
		if err != nil {
			return err
		}
		o.istekYaz(k)
		return nil

	case "fark", "diff":
		if len(args) != 1 {
			return kullanimHatasi{}
		}
		k, err := o.konuSec(olayIstek, args[0])
		if err != nil {
			return err
		}
		oz := istekOzetiCikar(o.dataDir, o.p.ID, o.p, k)
		if oz.eksik {
			return errors.New(dil.T("isteğin kayıtları bu bilgisayarda yok — isteği açan üyeden çek iste"))
		}
		if oz.tabanBilinmiyor {
			return errors.New(tabanBilinmiyorMetni())
		}
		for _, d := range oz.dosyalar {
			satirlar, err := kayitlarArasiDosyaFarki(o.dataDir, o.p.ID, oz.taban, k.Uc, d.Yol)
			if err != nil {
				o.yaz(o.boya(renkSoluk, safe(err.Error())))
				continue
			}
			eski, yeni := "a/"+d.Yol, "b/"+d.Yol
			switch d.Tip {
			case '+':
				eski = "/dev/null"
			case '-':
				yeni = "/dev/null"
			}
			birlesikFarkYaz(o.cikti, eski, yeni, satirlar, o.renk)
			for _, y := range dosyaYorumlari(k, d.Yol) {
				o.yaz(o.boya(renkSari, "# "+dil.F("satır %d", y.Satir)) + " " + safe(y.Yazar) + ": " + safe(strings.ReplaceAll(strings.TrimSpace(y.Metin), "\n", " ")))
			}
		}
		return nil

	case "birlestir", "merge":
		yontemSec := []string{"--yontem", "--method"}
		s, kalan, err := secenekleriAyir(args, yontemSec, []string{"--sikistir", "--squash", "--ileri", "--ff-only"})
		if err != nil {
			return err
		}
		if len(kalan) != 1 {
			return kullanimHatasi{}
		}
		ad, _ := ilkVar(s, yontemSec...)
		if _, ok := ilkVar(s, "--sikistir", "--squash"); ok {
			ad = string(yontemSikistir)
		}
		if _, ok := ilkVar(s, "--ileri", "--ff-only"); ok {
			if ad != "" {
				return kullanimHatasi{dil.T("tek bir birleştirme yöntemi seç")}
			}
			ad = string(yontemIleri)
		}
		yontem, err := istekYontemiAyristir(ad)
		if err != nil {
			return kullanimHatasi{err.Error()}
		}
		k, err := o.konuSec(olayIstek, kalan[0])
		if err != nil {
			return err
		}
		ben, err := kimligiOku(o.dataDir)
		if err != nil {
			return err
		}
		b, err := istekBirlestir(o.dataDir, o.p.ID, o.g, k, ben, yontem)
		if err != nil {
			return err
		}
		if len(b.catismalar) > 0 {
			return o.catismalariYaz(b.catismalar, "birlestir")
		}
		if b.zatenGuncel {
			o.yaz(dil.F("%s zaten güncel", safe(k.HedefDal)))
		} else if yontem == yontemSikistir {
			o.yaz(dil.F("%s sıkıştırılarak birleştirildi: %s", konuNo(k.ID), kisaHash(b.yeniKayit)))
		} else if b.ileriSarma {
			o.yaz(dil.F("%s birleştirildi: %s dalı ileri sarıldı (%s).", konuNo(k.ID), safe(k.HedefDal), kisaHash(b.yeniKayit)))
		} else {
			o.yaz(dil.F("%s birleştirildi: %s", konuNo(k.ID), kisaHash(b.yeniKayit)))
		}
		if son, _ := o.konuSec(olayIstek, k.ID); son.Durum != durumBirlesti {
			o.yaz(o.boya(renkSoluk, dil.T("not: istek birleşmiş olarak işaretlenemedi — imza için AND açık ve Ayarlar'da harici bağlantı açık olmalı")))
		}
		return nil

	case "yorum", "comment", "kapat", "close", "yeniden-ac", "reopen", "onayla", "approve":
		return o.cliKonuOlayi(olayIstek, alt, args)
	case "etiket", "label", "ata", "assign":
		return o.cliKonuEtiketAta(olayIstek, alt, args)
	}
	return kullanimHatasi{dil.F("bilinmeyen seçenek: %s", alt)}
}

// istekleriIlerlet, kayıt ve birleştirmeden sonra isteklerin durumunu yerel
// dallara göre ilerletir (bkz. istekleriEsle).
func (o *cliOturum) istekleriIlerlet() {
	ben, err := kimligiOku(o.dataDir)
	if err != nil {
		return
	}
	if n := istekleriEsle(o.dataDir, o.p.ID, o.g, ben); n > 0 {
		o.yaz(dil.F("%d sorun ya da isteğin durumu güncellendi.", n))
	}
}

// varsayilanHedefDal, bir isteğin hedefi verilmediğinde kullanılan daldır:
// "ana" (kaynak "ana" değilse), yoksa kaynaktan başka ilk dal.
func varsayilanHedefDal(p Proje, kaynak string) string {
	if _, ok := p.Dallar["ana"]; ok && kaynak != "ana" {
		return "ana"
	}
	for _, d := range dalAnahtarlari(p.Dallar) {
		if d != kaynak {
			return d
		}
	}
	return ""
}

// istekYaz, bir isteği kayıtları, değişen dosyaları ve geçmişiyle yazar.
func (o *cliOturum) istekYaz(k Konu) {
	o.konuBasligiYaz(k)
	defer o.konuGecmisiYaz(k)
	o.yaz("")
	o.yaz(dil.F("%s, %s dalını %s dalına birleştirmek istiyor", safe(k.Yazar), o.boya(renkMavi, safe(k.KaynakDal)), o.boya(renkMavi, safe(k.HedefDal))) +
		" · " + o.boya(renkSari, kisaHash(k.Uc)))
	if len(k.Onaylayanlar) > 0 {
		var adlar []string
		for _, p := range k.Onaylayanlar {
			adlar = append(adlar, uyeAdiBul(o.g, p))
		}
		o.yaz(o.boya(renkYesil, dil.F("Onaylayanlar: %s", safe(strings.Join(adlar, ", ")))))
	}
	if metin, yeterli := istekOnayDurumu(o.g, o.p.ID, k); metin != "" && k.Durum == durumAcik {
		renk := renkYesil
		if !yeterli {
			renk = renkSari
		}
		o.yaz(o.boya(renk, metin))
	}
	if son, gecti, varMi := k.kontrolDurumu(); varMi {
		renk := renkYesil
		if !gecti {
			renk = renkKirmizi
		}
		o.yaz(o.boya(renk, kontrolRozetMetni(son, gecti, safe(uyeAdiBul(o.g, son.Peer)), time.Now())))
	}
	oz := istekOzetiCikar(o.dataDir, o.p.ID, o.p, k)
	if oz.eksik {
		o.yaz(o.boya(renkSari, dil.T("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste.")))
		return
	}
	if oz.tabanBilinmiyor {
		o.yaz("")
		o.yaz(o.boya(renkSoluk, tabanBilinmiyorMetni()))
		return
	}
	if k.Durum == durumAcik && oz.kontrolDegisiyor() {
		o.yaz(o.boya(renkSari, kontrolDegisiyorMetni()))
	}
	o.yaz("")
	o.yaz(o.boya(renkKalin, dil.F("Kayıtlar (%d)", len(oz.kayitlar))))
	for _, g := range oz.kayitlar {
		o.yaz("  " + o.boya(renkSari, kisaHash(g.Hash)) + " " + safe(ilkSatir(g.Commit.Mesaj)) + o.boya(renkSoluk, " · "+safe(g.Commit.Yazar)))
	}
	if kapanacak := kapatacagiSorunlar(konulariOku(o.dataDir, o.p.ID, o.g), oz.kayitlar); len(kapanacak) > 0 && k.Durum == durumAcik {
		o.yaz("")
		o.yaz(o.boya(renkYesil, dil.F("Birleşince kapanacak sorunlar: %s", safe(konuListesiMetni(kapanacak)))))
	}
	o.yaz("")
	o.yaz(o.boya(renkKalin, dil.F("Değişen dosyalar (%d)", len(oz.dosyalar))))
	for _, d := range oz.dosyalar {
		renk := map[byte]string{'+': renkYesil, '-': renkKirmizi, '~': renkSari}[d.Tip]
		o.yaz("  " + o.boya(renk, string(d.Tip)) + " " + safe(d.Yol))
	}
}
