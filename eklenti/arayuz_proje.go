package eklenti

// arayuz_proje.go — arayüz kipinde proje görünümü: araç çubuğu (dal, gönder,
// çek, dışa aktar, klasör), özet satırı ve sekmeler (Değişiklikler, Geçmiş,
// Kod, Dallar, Uzak, Sorunlar, İstekler, Sürümler, Etkinlik, Dosyalar). Sekmeler terminaldeki proje ekranlarının
// karşılığıdır; hangisinin açık olduğu m.ekran'dan çıkar.

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
)

// farkSiniri, bir dosyanın farkından arayüze gönderilen en çok satırdır
// (protokol sınırları aşılmasın; kalanı tek satırla belirtilir).
const farkSiniri = 2000

// Proje sekmeleri: arayüzdeki kimliği, terminaldeki ekranı ve o ekranı açan
// proje paneli tuşu.
var projeSekmeleri = []struct {
	kod   string
	ekran ekran
	tus   string
}{
	{"degisiklikler", ekDurum, "d"},
	{"gecmis", ekGunluk, "l"},
	{"kod", ekGezgin, "g"},
	{"dallar", ekDallar, "b"},
	{"uzak", ekUzakDallar, "m"},
	{"sorunlar", ekSorunlar, "s"},
	{"istekler", ekIstekler, "i"},
	{"surumler", ekSurumler, "v"},
	{"etkinlik", ekEtkinlik, "a"},
	{"dosyalar", ekDosyaListesi, "f"},
}

// sekmesi, proje görünümünde açık olan sekmenin kodudur.
func (m model) sekmesi(e ekran) string {
	switch e {
	case ekDurum, ekCommitMesaj, ekCakisma:
		return "degisiklikler"
	case ekGunluk, ekKayit, ekEtiketOlustur, ekGrafik:
		return "gecmis"
	case ekDiff:
		switch m.diffGeri {
		case ekKayit:
			return "gecmis"
		case ekIstek:
			return "istekler"
		}
		return "degisiklikler"
	case ekYeniDal:
		if m.dalKaynak != "" {
			return "gecmis"
		}
		return "dallar"
	case ekDallar, ekDalKoruma:
		return "dallar"
	case ekUzakDallar:
		return "uzak"
	case ekDosyaListesi, ekYeniDosya, ekDosyaDuzenle:
		return "dosyalar"
	case ekSorunYorum, ekKonuEtiket:
		if k, ok := m.acikSorun(); ok && k.Tur == olayIstek {
			return "istekler"
		}
		return "sorunlar"
	case ekSorunlar, ekSorun, ekSorunOlustur:
		return "sorunlar"
	case ekIstekler, ekIstek, ekIstekOlustur, ekIstekSatirYorum, ekIstekYontem:
		return "istekler"
	case ekGezgin, ekGezginDosya, ekGezginRef, ekGezginAra, ekGezginSonuc:
		return "kod"
	case ekSurumler, ekSurum, ekSurumOlustur:
		return "surumler"
	case ekEtkinlik:
		return "etkinlik"
	}
	for _, s := range projeSekmeleri {
		if s.ekran == m.sonSekme {
			return s.kod
		}
	}
	return "degisiklikler"
}

// sekmeyiAc, proje görünümünde e ekranının sekmesini açar (terminaldeki
// proje paneli işlemiyle). Açık ileti korunur.
func (m model) sekmeyiAc(e ekran) (tea.Model, tea.Cmd) {
	tus := "d"
	m.sonSekme = ekDurum
	for _, s := range projeSekmeleri {
		if s.ekran == e {
			tus, m.sonSekme = s.tus, e
		}
	}
	notice, isErr := m.notice, m.isErr
	m.ekran = ekProjePaneli
	yeni, cmd := m.projeIsleminiCalistir(tus)
	if y, ok := yeni.(model); ok {
		if y.notice == "" {
			y.notice, y.isErr = notice, isErr
		}
		return y, cmd
	}
	return yeni, cmd
}

func degisiklikHarfi(tip byte) (string, string) {
	switch tip {
	case '+':
		return "A", "iyi"
	case '-':
		return "D", "hata"
	}
	return "M", "vurgu"
}

// farkOgesi, bir dosyanın farkıdır (satır numaralarıyla, en çok farkSiniri
// satır).
func farkOgesi(satirlar []DiffSatiri, yol, durum string) arayuz.Oge {
	f := arayuz.FarkDosyasi{Yol: safe(yol), Durum: durum}
	eski, yeni := 0, 0
	for i, s := range satirlar {
		l := arayuz.FarkSatiri{Tur: string(s.Tip), Metin: s.Metin}
		switch s.Tip {
		case '+':
			yeni++
			f.Eklenen++
			l.Yeni = yeni
		case '-':
			eski++
			f.Silinen++
			l.Eski = eski
		default:
			eski++
			yeni++
			l.Tur, l.Eski, l.Yeni = " ", eski, yeni
		}
		if i < farkSiniri {
			f.Satirlar = append(f.Satirlar, l)
		}
	}
	if n := len(satirlar) - farkSiniri; n > 0 {
		f.Satirlar = append(f.Satirlar, arayuz.FarkSatiri{Tur: "@", Metin: dil.F("… %d satır daha", n)})
	}
	o := arayuz.Fark(f)
	o.ID = "fark"
	return o
}

// projeAraclari, proje görünümünün araç çubuğudur.
func (m model) projeAraclari() []arayuz.Oge {
	p := m.aktifProje
	var araclar []arayuz.Oge
	if dallar := dalAnahtarlari(p.Dallar); len(dallar) > 0 {
		var secenekler []arayuz.Secenek
		for _, d := range dallar {
			secenekler = append(secenekler, arayuz.Secenek{Deger: d, Etiket: "⎇ " + safe(d)})
		}
		araclar = append(araclar, arayuz.Secim("dal", "", p.AktifDal, secenekler, arayuz.Aninda, arayuz.DevreDisiIse(m.pending)))
	}
	araclar = append(araclar,
		arayuz.Dugme("gonder", dil.T("Gönder"), arayuz.IleIkon("gonder"), arayuz.DevreDisiIse(m.pending)),
		arayuz.Dugme("cek", dil.T("Çek"), arayuz.IleIkon("asagi"), arayuz.DevreDisiIse(m.pending)))
	if !m.gomulu { // telefonda projeler DeltaX'in kendi klasöründedir
		araclar = append(araclar,
			arayuz.Dugme("disaAktar", dil.T("Dışa aktar"), arayuz.Hayalet, arayuz.IleIkon("belge")),
			arayuz.Dugme("klasoruAc", dil.T("Klasörü aç"), arayuz.Hayalet, arayuz.IleIkon("dis")),
			arayuz.Dugme("klasoruDegistir", dil.T("Klasörü değiştir"), arayuz.Hayalet, arayuz.IleIkon("ayarlar"), arayuz.DevreDisiIse(m.pending)))
	}
	return append(append(araclar, m.gorunurlukDugmesi()), m.gorunumDugmesi()...)
}

// ozetSatiri, projenin üst satırıdır: etkin dal, son kayıt, bekleyen
// değişiklikler ve uzaklardaki yeni kayıtlar.
func (m model) ozetSatiri() arayuz.Oge {
	p := m.aktifProje
	parcalar := []arayuz.Parca{{Metin: "⎇ " + safe(p.AktifDal), Stil: "kod"}}
	if o := m.ozet; o != nil && o.projeID == p.ID {
		if o.son != nil {
			parcalar = append(parcalar, arayuz.Parca{Metin: ilkSatirSafe(o.son.Commit.Mesaj)},
				arayuz.Parca{Metin: safe(o.son.Commit.Yazar) + " · " + o.son.Commit.TS.Format(zamanBicimi), Stil: "soluk"})
		} else {
			parcalar = append(parcalar, arayuz.Parca{Metin: dil.T("Henüz kayıt yok."), Stil: "soluk"})
		}
		if n := len(degisiklikListesi(o.durum)); n > 0 {
			parcalar = append(parcalar, arayuz.Parca{Metin: dil.F("%d değişiklik", n), Stil: "uyari"})
		}
		if n := toplamYeni(o.uzakYeni); n > 0 {
			parcalar = append(parcalar, arayuz.Parca{Metin: dil.F("uzaklarda %d yeni kayıt", n), Stil: "iyi"})
		}
	}
	if p.Kaynak != nil {
		parcalar = append(parcalar, arayuz.Parca{Metin: dil.F("kaynak: %s", safe(p.Kaynak.Ad)), Stil: "soluk"})
	}
	return arayuz.Zengin(parcalar...)
}

// projeGorunumu, proje görünümünün gövdesidir; arka, açık sekmenin ekranıdır.
func (m model) projeGorunumu(arka ekran) arayuz.Oge {
	kod := m.sekmesi(arka)
	sekmeler := []arayuz.Sekme{
		{ID: "degisiklikler", Etiket: dil.T("Değişiklikler"), Ikon: "belge"},
		{ID: "kod", Etiket: dil.T("Kod"), Ikon: "ara"},
		{ID: "gecmis", Etiket: dil.T("Geçmiş"), Ikon: "kod"},
		{ID: "dallar", Etiket: dil.T("Dallar"), Ikon: "ag"},
		{ID: "uzak", Etiket: dil.T("Uzak"), Ikon: "kure"},
		{ID: "sorunlar", Etiket: dil.T("Sorunlar"), Ikon: "uyari", Sayac: m.yeniKonuSayisi(olaySorun)},
		{ID: "istekler", Etiket: dil.T("İstekler"), Ikon: "yanitla", Sayac: m.yeniKonuSayisi(olayIstek)},
		{ID: "surumler", Etiket: dil.T("Sürümler"), Ikon: "yildiz", Sayac: m.yeniSurumSayisi()},
		{ID: "etkinlik", Etiket: dil.T("Etkinlik"), Ikon: "bilgi"},
		{ID: "dosyalar", Etiket: dil.T("Dosyalar"), Ikon: "belge"},
	}
	if m.ozet != nil && m.ozet.projeID == m.aktifProje.ID {
		sekmeler[0].Sayac = len(degisiklikListesi(m.ozet.durum))
	}
	var icerik arayuz.Oge
	switch kod {
	case "gecmis":
		icerik = m.gecmisSekmesi(arka)
	case "dallar":
		icerik = m.dallarSekmesi()
	case "uzak":
		icerik = m.uzakSekmesi()
	case "kod":
		icerik = m.kodSekmesi(arka)
	case "sorunlar":
		icerik = m.sorunlarSekmesi(arka)
	case "istekler":
		icerik = m.isteklerSekmesi(arka)
	case "surumler":
		icerik = m.surumlerSekmesi(arka)
	case "etkinlik":
		icerik = m.etkinlikSekmesi()
	case "dosyalar":
		icerik = m.dosyalarSekmesi(arka)
	default:
		icerik = m.degisikliklerSekmesi(arka)
	}
	return arayuz.Yigin(m.ozetSatiri(), arayuz.SekmeCubugu("projeSekmeleri", kod, sekmeler...), icerik)
}

func (m model) degisikliklerSekmesi(arka ekran) arayuz.Oge {
	if arka == ekCakisma {
		return m.cakismaGorunumu()
	}
	liste := degisiklikListesi(m.durum)
	secili := ""
	if arka == ekDiff && m.diffGeri == ekDurum {
		secili = m.diffBaslik
	}
	var ogeler []arayuz.ListeOgesi
	for _, d := range liste {
		harf, renk := degisiklikHarfi(d.Tip)
		oge := arayuz.ListeOgesi{ID: d.Yol, Baslik: safe(d.Yol), Ikon: "belge",
			Rozetler: []arayuz.Rozet{{Metin: harf, Renk: renk}},
			Dugmeler: []arayuz.Oge{arayuz.Dugme("geriAl", dil.T("Geri al"), arayuz.Hayalet)}}
		if _, hazir := m.hazir[d.Yol]; hazir {
			oge.Rozetler = append(oge.Rozetler, arayuz.Rozet{Metin: dil.T("hazır"), Renk: "iyi"})
			oge.Dugmeler = append(oge.Dugmeler, arayuz.Dugme("hazirliktanCikar", dil.T("Çıkar"), arayuz.Hayalet))
		} else {
			oge.Dugmeler = append(oge.Dugmeler, arayuz.Dugme("hazirla", dil.T("Hazırla"), arayuz.Hayalet))
		}
		if m.birlesme.var_ && slices.Contains(m.birlesme.catismalar, d.Yol) {
			if slices.Contains(m.birlesme.isaretli, d.Yol) {
				oge.Rozetler = append(oge.Rozetler, arayuz.Rozet{Metin: dil.T("çakışma"), Renk: "hata"})
			}
			if slices.Contains(m.birlesme.isaretli, d.Yol) {
				oge.Dugmeler = append(oge.Dugmeler, arayuz.Dugme("cakismaCoz", dil.T("Çöz"), arayuz.IleIkon("kod")))
			}
			oge.Dugmeler = append(oge.Dugmeler, arayuz.Dugme("uzaktakiniAl", dil.T("Uzaktakini al"), arayuz.Hayalet))
		}
		ogeler = append(ogeler, oge)
	}
	form := arayuz.Form("commitFormu",
		arayuz.Girdi("mesaj", dil.T("Kayıt mesajı"), m.commitMsgIn.Value(), arayuz.IleEnUzun(200),
			arayuz.IleYerTutucu(dil.T("Bu kayıtta ne değişti?"))),
		arayuz.SatirOge(
			arayuz.Dugme("kaydet", dil.T("Kaydet"), arayuz.Birincil, arayuz.Gonderir, arayuz.IleIkon("tamam"),
				arayuz.IleKisayol("ctrl+enter"), arayuz.DevreDisiIse((len(liste) == 0 && !m.birlesme.var_) || m.pending)),
			arayuz.Dugme("yenile", dil.T("Yenile"), arayuz.Hayalet, arayuz.IleIkon("yenile"), arayuz.DevreDisiIse(m.pending)),
			arayuz.Dugme("sakla", dil.T("Sakla"), arayuz.Hayalet, arayuz.DevreDisiIse(len(liste) == 0 || m.pending)),
			arayuz.Dugme("geriGetir", dil.F("Saklananı geri getir (%d)", m.saklanan), arayuz.Hayalet, arayuz.DevreDisiIse(m.saklanan == 0 || m.pending)),
		))
	sol := arayuz.Yigin(
		arayuz.Liste("degisiklikler", ogeler, arayuz.IleSecili(secili), arayuz.IleBos(dil.T("Kaydedilecek değişiklik yok."))),
		form,
	)
	if n := len(m.hazir); n > 0 {
		sol.Cocuklar = append(sol.Cocuklar[:1], append([]arayuz.Oge{
			arayuz.Metin(dil.F("%d dosya kayda hazır: kaydet yalnız bunları kaydeder.", n), arayuz.IleStil("iyi"))}, sol.Cocuklar[1:]...)...)
	}
	if m.birlesme.var_ {
		stil := "iyi"
		if len(m.birlesme.isaretli) > 0 {
			stil = "uyari"
		}
		kart := arayuz.Kart(arayuz.Metin(m.birlesmeUyarisi(), arayuz.IleStil(stil)),
			arayuz.SatirOge(arayuz.Dugme("birlesmeIptal", dil.T("İşlemi iptal et"), arayuz.Tehlikeli, arayuz.DevreDisiIse(m.pending))))
		sol.Cocuklar = append([]arayuz.Oge{kart}, sol.Cocuklar...)
	}
	var sag arayuz.Oge
	if secili != "" {
		durum := "M"
		for _, d := range liste {
			if d.Yol == secili {
				durum, _ = degisiklikHarfi(d.Tip)
			}
		}
		sag = farkOgesi(m.diffSatirlar, secili, durum)
	} else {
		sag = arayuz.Bos("belge", dil.T("Bir dosya seç"), dil.T("Seçtiğin dosyanın son kayda göre farkı burada görünür."))
	}
	return arayuz.Bolunmus(sol, sag)
}

func (m model) gecmisSekmesi(arka ekran) arayuz.Oge {
	kayitAcik := arka == ekKayit || arka == ekEtiketOlustur || (arka == ekDiff && m.diffGeri == ekKayit) || (arka == ekYeniDal && m.dalKaynak != "")
	secili := ""
	if kayitAcik {
		secili = m.kayit.hash
	}
	var ogeler []arayuz.ListeOgesi
	for _, k := range m.gunlukGorunur() {
		oge := arayuz.ListeOgesi{ID: k.Hash, Baslik: ilkSatirSafe(k.Commit.Mesaj), Ikon: "kod",
			Alt: safe(k.Commit.Yazar) + " · " + kisa7(k.Hash), Sag: k.Commit.TS.Format(zamanBicimi)}
		for _, ad := range etiketAdlari(m.aktifProje.Etiketler) {
			if m.aktifProje.Etiketler[ad].Kayit == k.Hash {
				oge.Rozetler = append(oge.Rozetler, arayuz.Rozet{Metin: safe(ad), Renk: "vurgu"})
			}
		}
		switch kayitImzaDurumu(k.Commit) {
		case imzaGecerli:
			oge.Rozetler = append(oge.Rozetler, arayuz.Rozet{Metin: "✓", Renk: "iyi"})
		case imzaGecersiz:
			oge.Rozetler = append(oge.Rozetler, arayuz.Rozet{Metin: "✗", Renk: "hata"})
		}
		ogeler = append(ogeler, oge)
	}
	sol := bolum(dil.T("Kayıtlar"), m.gecmisAraclari(),
		arayuz.Liste("kayitlar", ogeler, arayuz.IleSecili(secili), arayuz.Aranabilir, arayuz.IleBos(dil.T("Henüz kayıt yok."))))
	if arka == ekGrafik {
		return arayuz.Bolunmus(sol, m.grafikBolmesi())
	}
	if !kayitAcik {
		return arayuz.Bolunmus(sol, arayuz.Bos("kod", dil.T("Bir kayıt seç"), dil.T("Seçtiğin kaydın ayrıntısı ve değişen dosyaları burada görünür.")))
	}
	k := m.kayit
	mesaj := safe(strings.TrimSpace(k.commit.Mesaj))
	baslik, govde, _ := strings.Cut(mesaj, "\n")
	kart := arayuz.Kart(arayuz.Baslik(3, baslik))
	if govde = strings.TrimSpace(govde); govde != "" {
		kart.Cocuklar = append(kart.Cocuklar, arayuz.Metin(govde))
	}
	kart.Cocuklar = append(kart.Cocuklar, arayuz.AnahtarDeger(
		arayuz.Cift{Anahtar: dil.T("Kayıt"), Deger: k.hash, Kod: true, Kopyala: true},
		arayuz.Cift{Anahtar: dil.T("Yazar"), Deger: safe(k.commit.Yazar)},
		arayuz.Cift{Anahtar: dil.T("İmza"), Deger: safe(m.imzaMetni(k.commit))},
		arayuz.Cift{Anahtar: dil.T("Tarih"), Deger: k.commit.TS.Format(zamanBicimi)},
	))
	dosyaSecili := ""
	if arka == ekDiff {
		dosyaSecili = m.diffBaslik
	}
	var dosyalar []arayuz.ListeOgesi
	durum := "M"
	for _, d := range k.degisiklikler {
		harf, renk := degisiklikHarfi(d.Tip)
		if d.Yol == dosyaSecili {
			durum = harf
		}
		dosyalar = append(dosyalar, arayuz.ListeOgesi{ID: d.Yol, Baslik: safe(d.Yol), Ikon: "belge", Rozetler: []arayuz.Rozet{{Metin: harf, Renk: renk}}})
	}
	sag := arayuz.Yigin(kart, bolum(dil.T("Değişen dosyalar"),
		[]arayuz.Oge{arayuz.Dugme("buradanDal", dil.T("Buradan dal oluştur"), arayuz.Hayalet, arayuz.IleIkon("arti")),
			arayuz.Dugme("tersineCevir", dil.T("Tersine çevir"), arayuz.Hayalet, arayuz.IleIkon("geri"),
				arayuz.DevreDisiIse(m.pending || len(k.commit.Ebeveynler) > 1)),
			arayuz.Dugme("etiketle", dil.T("Etiketle"), arayuz.Hayalet, arayuz.IleIkon("yildiz")),
			arayuz.Dugme("kayittaGozat", dil.T("Bu kayıtta gözat"), arayuz.Hayalet, arayuz.IleIkon("ara")),
			arayuz.Dugme("uygula", dil.T("Etkin dala uygula"), arayuz.Hayalet, arayuz.IleIkon("arti"),
				arayuz.DevreDisiIse(m.pending || k.etkinDalda || len(k.commit.Ebeveynler) > 1))},
		arayuz.Liste("kayitDosyalari", dosyalar, arayuz.IleSecili(dosyaSecili))))
	if dosyaSecili != "" {
		sag.Cocuklar = append(sag.Cocuklar, farkOgesi(m.diffSatirlar, dosyaSecili, durum))
	}
	return arayuz.Bolunmus(sol, sag)
}

func (m model) dallarSekmesi() arayuz.Oge {
	g := m.grup()
	yetkili := m.korumaYetkisi()
	var ogeler []arayuz.ListeOgesi
	for _, d := range m.dallar {
		o := arayuz.ListeOgesi{ID: d, Baslik: "⎇ " + safe(d), Alt: dil.T("Henüz kayıt yok.")}
		if k, ok := m.dalSon[d]; ok {
			o.Alt, o.Sag = ilkSatirSafe(k.Commit.Mesaj), k.Commit.TS.Format(zamanBicimi)
		}
		if d == m.aktifProje.AktifDal {
			o.Rozetler = []arayuz.Rozet{{Metin: dil.T("etkin"), Renk: "iyi"}}
		} else {
			o.Dugmeler = []arayuz.Oge{arayuz.Dugme("dalaGec", dil.T("Geç"))}
		}
		kural, korumali := g.dalKurali(m.aktifProje.ID, d)
		if korumali {
			o.Rozetler = append(o.Rozetler, arayuz.Rozet{Metin: dil.T("korumalı"), Renk: "uyari"})
			o.Alt += " · " + dalKuraliMetni(kural)
		}
		if korumali || yetkili {
			o.Dugmeler = append(o.Dugmeler, arayuz.Dugme("dalKoruma", dil.T("Koruma"), arayuz.Hayalet, arayuz.IleIkon("kilit")))
		}
		if d != m.aktifProje.AktifDal && !korumali {
			o.Dugmeler = append(o.Dugmeler, arayuz.Dugme("dalSil", dil.T("Sil"), arayuz.Tehlikeli))
		}
		ogeler = append(ogeler, o)
	}
	return bolum(dil.T("Dallar"), []arayuz.Oge{arayuz.Dugme("yeniDal", dil.T("Yeni dal"), arayuz.Hayalet, arayuz.IleIkon("arti"))},
		arayuz.Liste("dallarListesi", ogeler, arayuz.IleBos(dil.T("Henüz kayıt yok."))))
}

// imzaMetni, kaydın imza açıklamasıdır (etkin grubun üye listesiyle).
func (m model) imzaMetni(c Commit) string {
	var g Grup
	if m.aktifGrup != nil {
		g = *m.aktifGrup
	}
	aciklama, _ := imzaAciklamasi(g, c)
	return aciklama
}
