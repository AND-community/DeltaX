package eklenti

// cli_sorun.go — deltax sorun: projenin sorun kayıtları (GitHub'daki issue;
// bkz. olay.go).

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// cliSorun: deltax sorun [liste [--hepsi]] | ac <başlık> [-m açıklama] |
// goster <no> | yorum <no> -m <metin> | kapat <no> [-m metin] | yeniden-ac <no>.
func cliSorun(o *cliOturum, args []string) error {
	alt := "liste"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		alt, args = args[0], args[1:]
	}
	metinSecenekleri := []string{"-m", "--metin", "--body"}
	switch alt {
	case "liste", "list", "ls":
		return o.cliKonuListesi(olaySorun, args)

	case "ac", "new", "create", "open":
		s, kalan, err := secenekleriAyir(args, metinSecenekleri, nil)
		if err != nil {
			return err
		}
		baslik := strings.TrimSpace(strings.Join(kalan, " "))
		if baslik == "" {
			return kullanimHatasi{dil.T("sorunun başlığı gerekli")}
		}
		ben, err := kimligiOku(o.dataDir)
		if err != nil {
			return err
		}
		metin, _ := ilkVar(s, metinSecenekleri...)
		id, err := olayEkle(o.dataDir, o.p.ID, Olay{Tur: olaySorun, Baslik: baslik, Metin: metin, Yazar: ben.Ad})
		if err != nil {
			return err
		}
		o.yaz(dil.F("Sorun açıldı: %s %s", o.boya(renkSari, konuNo(id)), safe(baslik)))
		o.olayNotlari(id)
		return nil

	case "goster", "show", "view":
		if len(args) != 1 {
			return kullanimHatasi{}
		}
		k, err := o.konuSec(olaySorun, args[0])
		if err != nil {
			return err
		}
		o.konuYaz(k)
		return nil

	case "yorum", "comment", "kapat", "close", "yeniden-ac", "reopen":
		return o.cliKonuOlayi(olaySorun, alt, args)
	case "etiket", "label", "ata", "assign":
		return o.cliKonuEtiketAta(olaySorun, alt, args)
	}
	return kullanimHatasi{dil.F("bilinmeyen seçenek: %s", alt)}
}

// cliKonuOlayi, bir soruna ya da isteğe yorum, kapatma, yeniden açma ya da
// (isteklerde) onay olayı ekler: <no> [-m metin] ya da <no> metin…
func (o *cliOturum) cliKonuOlayi(tur, alt string, args []string) error {
	metinSecenekleri := []string{"-m", "--metin", "--body"}
	dosyaSec, satirSec := []string{"--dosya", "--file"}, []string{"--satir", "--line"}
	degerli := append(append(append([]string{}, metinSecenekleri...), dosyaSec...), satirSec...)
	s, kalan, err := secenekleriAyir(args, degerli, nil)
	if err != nil {
		return err
	}
	if len(kalan) == 0 {
		return kullanimHatasi{}
	}
	k, err := o.konuSec(tur, kalan[0])
	if err != nil {
		return err
	}
	metin, _ := ilkVar(s, metinSecenekleri...)
	if metin == "" {
		metin = strings.Join(kalan[1:], " ")
	} else if len(kalan) > 1 {
		return kullanimHatasi{}
	}
	if dosya, ok := ilkVar(s, dosyaSec...); ok {
		satirMetni, _ := ilkVar(s, satirSec...)
		satir, err := strconv.Atoi(satirMetni)
		if err != nil || (alt != "yorum" && alt != "comment") {
			return kullanimHatasi{dil.T("satır yorumu için: yorum <no> --dosya <yol> --satir <n> -m <metin>")}
		}
		ben, err := kimligiOku(o.dataDir)
		if err != nil {
			return err
		}
		h, err := istekSatirYorumu(o.dataDir, o.p.ID, o.g, k, dosya, satir, metin, ben)
		if err != nil {
			return err
		}
		o.yaz(dil.F("%s satırına yorumun eklendi.", fmt.Sprintf("%s:%d", dosya, satir)))
		o.olayNotlari(h)
		return nil
	}
	olay := Olay{Tur: olayYorum, Metin: metin}
	switch alt {
	case "kapat", "close":
		olay.Tur = olayKapat
	case "yeniden-ac", "reopen":
		olay.Tur = olayYenidenAc
	case "onayla", "approve":
		olay.Tur = olayOnay
	default:
		if strings.TrimSpace(metin) == "" {
			return kullanimHatasi{dil.T("yorum boş olamaz")}
		}
	}
	h, err := o.konuyaEkle(k, olay)
	if err != nil {
		return err
	}
	switch olay.Tur {
	case olayKapat:
		o.yaz(dil.F("%s kapatıldı.", konuNo(k.ID)))
	case olayYenidenAc:
		o.yaz(dil.F("%s yeniden açıldı.", konuNo(k.ID)))
	case olayOnay:
		o.yaz(dil.F("%s onaylandı.", konuNo(k.ID)))
	default:
		o.yaz(dil.F("%s konusuna yorum eklendi.", konuNo(k.ID)))
	}
	o.olayNotlari(h)
	return nil
}

// konuSec, verilen türdeki konulardan numarası (kimliğinin başı) no olanı bulur.
func (o *cliOturum) konuSec(tur, no string) (Konu, error) {
	var liste []Konu
	for _, k := range konulariOku(o.dataDir, o.p.ID, o.g) {
		if k.Tur == tur {
			liste = append(liste, k)
		}
	}
	return konuBul(liste, no)
}

// konuyaEkle, kullanıcının kimliğiyle konuya bir olay ekler.
func (o *cliOturum) konuyaEkle(k Konu, olay Olay) (string, error) {
	ben, err := kimligiOku(o.dataDir)
	if err != nil {
		return "", err
	}
	olay.Yazar = ben.Ad
	return konuyaOlayEkle(o.dataDir, o.p.ID, o.g, k, ben.PeerID, olay)
}

// olayNotlari, yeni yazılan olay için kullanıcıya gereken notları yazar.
func (o *cliOturum) olayNotlari(h string) {
	if olay, err := olayOku(o.dataDir, o.p.ID, h); err == nil && olay.Imza == "" {
		o.yaz(o.boya(renkSoluk, dil.T("not: imzasız yazıldı — imza için AND açık ve Ayarlar'da harici bağlantı açık olmalı")))
	}
	o.yaz(o.boya(renkSoluk, dil.T("Üyeler bunu DeltaX'ten bir sonraki gönderimde (ya da çekişte) alır.")))
}

// cliKonuListesi: liste [--hepsi] [--etiket <e>] [--bana].
func (o *cliOturum) cliKonuListesi(tur string, args []string) error {
	s, kalan, err := secenekleriAyir(args, []string{"--etiket", "--label"}, []string{"--hepsi", "--all", "-a", "--bana", "--mine"})
	if err != nil {
		return err
	}
	if len(kalan) > 0 {
		return kullanimHatasi{}
	}
	_, hepsi := ilkVar(s, "--hepsi", "--all", "-a")
	var sz konuSuzgeci
	sz.etiket, _ = ilkVar(s, "--etiket", "--label")
	_, sz.bana = ilkVar(s, "--bana", "--mine")
	if sz.bana {
		ben, err := kimligiOku(o.dataDir)
		if err != nil {
			return err
		}
		o.benPeer = ben.PeerID
	}
	o.konuListesiYaz(tur, hepsi, sz)
	return nil
}

// cliKonuEtiketAta: etiket <no> [etiket, …] ya da ata <no> [üye, …] — boş
// değer etiketleri/atananları kaldırır.
func (o *cliOturum) cliKonuEtiketAta(tur, alt string, args []string) error {
	if len(args) < 1 {
		return kullanimHatasi{}
	}
	k, err := o.konuSec(tur, args[0])
	if err != nil {
		return err
	}
	ben, err := kimligiOku(o.dataDir)
	if err != nil {
		return err
	}
	deger := strings.Join(args[1:], " ")
	var h string
	switch alt {
	case "etiket", "label":
		etiketler, err := konuEtiketleriniAyristir(deger)
		if err != nil {
			return err
		}
		if h, err = konuyaEtiketKoy(o.dataDir, o.p.ID, o.g, k, etiketler, ben); err != nil {
			return err
		}
		o.yaz(dil.F("%s etiketleri: %s", konuNo(k.ID), safe(cmp.Or(strings.Join(etiketler, ", "), "—"))))
	default:
		atananlar, err := uyeleriCoz(o.g, deger, ben)
		if err != nil {
			return err
		}
		if h, err = konuyuAta(o.dataDir, o.p.ID, o.g, k, atananlar, ben); err != nil {
			return err
		}
		o.yaz(dil.F("%s atananları: %s", konuNo(k.ID), safe(cmp.Or(atananAdlari(o.g, atananlar), "—"))))
	}
	o.olayNotlari(h)
	return nil
}

// konuListesiYaz, verilen türdeki açık (hepsi: bütün) konuları süzgeçle listeler.
func (o *cliOturum) konuListesiYaz(tur string, hepsi bool, sz konuSuzgeci) {
	type satir struct {
		k     Konu
		durum string
	}
	var satirlar []satir
	genislik := 0
	for _, k := range konulariOku(o.dataDir, o.p.ID, o.g) {
		if k.Tur != tur || (!hepsi && k.Durum != durumAcik) || !sz.gecer(k, o.benPeer) {
			continue
		}
		d := durumAdi(k.Durum)
		genislik = max(genislik, len([]rune(d)))
		satirlar = append(satirlar, satir{k, d})
	}
	if len(satirlar) == 0 {
		switch {
		case tur == olayIstek && hepsi:
			o.yaz(dil.T("Hiç birleştirme isteği yok."))
		case tur == olayIstek:
			o.yaz(dil.T("Açık birleştirme isteği yok (kapalılar ve birleşenler için: --hepsi)."))
		case hepsi:
			o.yaz(dil.T("Hiç sorun yok."))
		default:
			o.yaz(dil.T("Açık sorun yok (kapalılar için: --hepsi)."))
		}
		return
	}
	for _, s := range satirlar {
		k := s.k
		ek := safe(k.Yazar) + " · " + k.Acilis.Local().Format("2006-01-02")
		if k.Tur == olayIstek {
			ek = safe(k.KaynakDal) + " → " + safe(k.HedefDal) + " · " + ek
			if n := len(k.Onaylayanlar); n > 0 {
				ek += " · " + dil.F("%d onay", n)
			}
		}
		if y := k.yorumSayisi(); y > 0 {
			ek += " · " + dil.F("%d yorum", y)
		}
		if len(k.Atananlar) > 0 {
			ek += " · → " + safe(atananAdlari(o.g, k.Atananlar))
		}
		baslik := safe(k.Baslik)
		for _, e := range k.Etiketler {
			baslik += " " + o.boya(renkMavi, "["+safe(e)+"]")
		}
		durum := s.durum + strings.Repeat(" ", genislik-len([]rune(s.durum)))
		o.yaz(fmt.Sprintf("%s  %s  %s  %s", o.boya(renkSari, konuNo(k.ID)), o.boya(durumRengi(k.Durum), durum), baslik, o.boya(renkSoluk, ek)))
	}
}

func durumRengi(d string) string {
	switch d {
	case durumKapali:
		return renkKirmizi
	case durumBirlesti:
		return renkMavi
	}
	return renkYesil
}

// imzaIsareti, imza durumunun kısa (renkli) işaretidir.
func (o *cliOturum) imzaIsareti(d imzaDurumu) string {
	switch d {
	case imzaGecerli:
		return o.boya(renkYesil, "✓")
	case imzaGecersiz:
		return o.boya(renkKirmizi, "✗ "+dil.T("geçersiz imza"))
	}
	return o.boya(renkSoluk, dil.T("imzasız"))
}

// konuYaz, bir konuyu açıklaması ve geçmişiyle yazar.
func (o *cliOturum) konuYaz(k Konu) {
	o.konuBasligiYaz(k)
	o.konuGecmisiYaz(k)
}

// konuBasligiYaz, konunun başlığını, durumunu ve açıklamasını yazar.
func (o *cliOturum) konuBasligiYaz(k Konu) {
	o.yaz(o.boya(renkSari, konuNo(k.ID)) + " " + o.boya(renkKalin, safe(k.Baslik)))
	o.yaz(o.boya(durumRengi(k.Durum), durumAdi(k.Durum)) + " · " + dil.F("%s açtı", safe(k.Yazar)) + " · " +
		k.Acilis.Local().Format("2006-01-02 15:04") + " · " + o.boya(map[imzaDurumu]string{imzaGecerli: renkYesil, imzaGecersiz: renkKirmizi, imzaYok: renkSoluk}[k.Imza], safe(imzaDurumAciklamasi(o.g, k.YazarPeer, k.Imza))))
	if len(k.Etiketler) > 0 {
		o.yaz(dil.F("Etiketler: %s", safe(strings.Join(k.Etiketler, ", "))))
	}
	if len(k.Atananlar) > 0 {
		o.yaz(dil.F("Atananlar: %s", safe(atananAdlari(o.g, k.Atananlar))))
	}
	if strings.TrimSpace(k.Metin) != "" {
		o.yaz("")
		for satir := range strings.SplitSeq(k.Metin, "\n") {
			o.yaz("    " + safe(satir))
		}
	}
}

// konuGecmisiYaz, konunun yorumlarını ve durum değişikliklerini yazar.
func (o *cliOturum) konuGecmisiYaz(k Konu) {
	for _, e := range k.Gecmis {
		o.yaz("")
		o.yaz(o.boya(renkMavi, "── ") + safe(girdiAciklamasi(e)) + " · " + e.TS.Local().Format("2006-01-02 15:04") + " · " + o.imzaIsareti(e.Imza))
		if e.Alinti != "" {
			o.yaz("    " + o.boya(renkSoluk, "› "+safe(strings.TrimSpace(e.Alinti))))
		}
		for satir := range strings.SplitSeq(strings.TrimSpace(e.Metin), "\n") {
			if satir != "" {
				o.yaz("    " + safe(satir))
			}
		}
	}
}
