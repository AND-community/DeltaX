package eklenti

// olaylar.go — arayüz kipindeki kullanıcı olaylarının işlenmesi. Bir olay önce
// seçimi ya da form değerini modele yazar, sonra terminal arayüzünün tuş
// işleyicisini ilgili tuşla çalıştırır: doğrulamalar ve yan etkiler iki
// arayüzde tektir. Çıkış tuşları (q, ctrl+c, ana menüde esc) arayüzden hiçbir
// zaman gönderilmez: eklentiyi AND kapatır.

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
)

// tusMsg, tuşun adından (enter, esc, ctrl+s ya da tek karakter) bir tuş
// mesajı kurar.
func tusMsg(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

// tus, açık ekranın tuş işleyicisini k tuşuyla çalıştırır.
func (m model) tus(k string) (tea.Model, tea.Cmd) { return m.handleKey(tusMsg(k)) }

// diyalogEkranlari, arayüzde diyalog olarak açılan ekranlardır; Esc (ya da
// diyaloğun kapatılması) terminaldeki esc'nin yaptığını yapar.
var diyalogEkranlari = []ekran{ekGrupOlustur, ekProjeOlustur, ekUyeDavet, ekYoneticiSecim, ekOnay, ekYeniDal,
	ekGonderSecim, ekPullIste, ekDisaAktar, ekYeniDosya, ekDosyaOnay, ekKlasorDegistir, ekEtiketOlustur, ekSorunOlustur, ekIstekOlustur, ekGezginRef, ekSurumOlustur, ekDalKoruma, ekIstekYontem, ekAcikDepo, ekKlon, ekAynaEkle}

func (m model) olayIsle(o arayuz.Olay) (tea.Model, tea.Cmd) {
	switch o.Olay {
	case arayuz.OlayDiyalogKapat:
		return m.diyalogKapat()
	case arayuz.OlayGeri:
		return m.geri()
	case arayuz.OlayZamanlayici:
		return m.zamanlayiciGeldi()
	}
	switch o.ID {
	case "yolAna":
		m.notice, m.ekran = "", ekAnaMenu
		return m, nil
	case "vazgec", "onayHayir":
		return m.diyalogKapat()
	case "onayEvet":
		if m.ekran == ekOnay {
			return m.tus("y")
		}
	case "dosyaOnayEvet", "dosyaOnayHayir":
		// Gelen dosya onayı her görünümün üstünde açılır.
		if m.ekran == ekDosyaOnay {
			if o.ID == "dosyaOnayEvet" {
				return m.tus("y")
			}
			return m.tus("n")
		}

	// Giriş
	case "yeniGrup":
		m.grupAdIn.SetValue("")
		m.notice, m.ekran = "", ekGrupOlustur
		return m, nil
	case "grupFormu":
		m.ekran = ekGrupOlustur
		m.grupAdIn.SetValue(o.Degerler["ad"])
		return m.tus("enter")
	case "gruplar":
		i := slices.IndexFunc(m.gruplar, func(g Grup) bool { return g.ID == o.Deger })
		if i < 0 {
			return m, nil
		}
		m.grupAramaIn.SetValue("")
		m.grupAramaAktif = false
		m.ekran, m.grupIdx = ekGrupListesi, i
		return m.tus("enter")
	case "davetKabul", "davetRed":
		i := slices.IndexFunc(m.bekleyenDavetler, func(d bekleyenDavet) bool { return d.GrupID == o.Deger })
		if i < 0 {
			return m, nil
		}
		m.ekran, m.davetIdx = ekDavetler, i
		if o.ID == "davetKabul" {
			return m.tus("a")
		}
		return m.tus("r")
	case "sonKayitlar":
		return m.sonKayidaGit(o.Deger)

	// Grup
	case "yeniProje":
		m.projeAdIn.SetValue("")
		m.klasorIn.SetValue("")
		m.notice, m.ekran = "", ekProjeOlustur
		return m, nil
	case "projeFormu":
		m.ekran = ekProjeOlustur
		m.projeAdIn.SetValue(o.Degerler["ad"])
		m.klasorIn.SetValue(o.Degerler["klasor"])
		return m.tus("enter")
	case "projeler":
		i := slices.IndexFunc(m.projeler, func(p Proje) bool { return p.ID == o.Deger })
		if i < 0 {
			return m, nil
		}
		m.ekran, m.projeIdx = ekGrupPaneli, i
		return m.tus("enter")
	case "uyeDavet":
		m.ekran = ekGrupPaneli
		return m.tus("i")
	case "davetFormu":
		m.ekran = ekUyeDavet
		m.uyeDavetIn.SetValue(strings.TrimSpace(o.Degerler["peer"]))
		return m.tus("enter")
	case "yoneticiAta":
		m.ekran = ekGrupPaneli
		return m.tus("y")
	case "yoneticiler":
		i := slices.IndexFunc(m.yoneticiHar, func(u Uye) bool { return u.PeerID == o.Deger })
		if i < 0 || m.ekran != ekYoneticiSecim {
			return m, nil
		}
		m.yoneticiIdx = i
		return m.tus("enter")
	case "gruptanCik":
		m.ekran = ekGrupPaneli
		return m.tus("x")
	case "imzaKurali":
		m.ekran = ekGrupPaneli
		return m.tus("s")
	case "grupProjeleriEsitle":
		if m.aktifGrup == nil {
			return m, nil
		}
		cmd, n := m.grupProjeleriniEsitleCmd(*m.aktifGrup, true)
		if n == 0 {
			m.notice, m.isErr = dil.T("Çevrimiçi üye yok."), true
			return m, nil
		}
		m.notice, m.isErr = dil.T("Çevrimiçi üyelerle projeler eşitleniyor…"), false
		return m, cmd
	case "cihazEsitle":
		return m.cihazlariEsitle()
	case "cihazlar":
		return m, nil // cihaz satırının kendi işlemi yok
	}
	if y, c, islendi := m.kesfetOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.klonOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.sAynaOlayi(o); islendi {
		return y, c
	}
	if m.aktifProje != nil {
		return m.projeOlayi(o)
	}
	return m, nil
}

// projeOlayi, proje görünümünün olaylarıdır.
func (m model) projeOlayi(o arayuz.Olay) (tea.Model, tea.Cmd) {
	if y, c, islendi := m.sorunOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.istekOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.gezginOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.surumOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.etkinlikOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.aramaOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.dalKorumaOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.acikDepoOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.cakismaOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.konuEtiketOlayi(o); islendi {
		return y, c
	}
	if y, c, islendi := m.gecmisOlayi(o); islendi {
		return y, c
	}
	switch o.ID {
	case "yolGrup":
		m.notice, m.ekran = "", ekGrupPaneli
		return m, nil
	case "projeSekmeleri":
		for _, s := range projeSekmeleri {
			if s.kod == o.Deger {
				m.notice = ""
				if webSayfaSekmesiMi(s.kod) {
					m.web.sekme = s.kod // zengin sayfa da bu sekmeyle açılır
				}
				return m.sekmeyiAc(s.ekran)
			}
		}
	case "yenile":
		return m.sekmeyiAc(m.sonSekme)
	case "dal":
		return m.dalDegistirmeyiSor(o.Deger), nil
	case "gorunum":
		m.web.klasik = !m.web.klasik
		if !m.web.klasik {
			// Sayfa, klasik görünümde açık olan sekmeyle açılır (sayfada varsa).
			if s := m.sekmesi(m.arkaPlanEkrani()); webSayfaSekmesiMi(s) {
				m.web.sekme = s
			}
			return m, nil
		}
		// Klasik görünüm sayfada açık olan sekmeyle açılır (verisiyle).
		if e, ok := webSekmeEkranlari[m.web.sekme]; ok && m.sekmesi(m.arkaPlanEkrani()) != m.web.sekme {
			return m.sekmeyiAc(e)
		}
		return m, nil

	// Değişiklikler
	case "degisiklikler", "geriAl", "uzaktakiniAl", "hazirla", "hazirliktanCikar":
		liste := degisiklikListesi(m.durum)
		i := slices.IndexFunc(liste, func(d DosyaDegisikligi) bool { return d.Yol == o.Deger })
		if i < 0 {
			return m, nil
		}
		m.ekran, m.durumIdx = ekDurum, i
		switch o.ID {
		case "geriAl":
			return m.tus("g")
		case "uzaktakiniAl":
			return m.tus("u")
		case "hazirla", "hazirliktanCikar":
			return m.tus(" ")
		}
		return m.tus("enter")
	case "birlesmeIptal":
		m.ekran = ekDurum
		return m.tus("a")
	case "sakla", "geriGetir":
		m.ekran = ekDurum
		return m.tus(map[string]string{"sakla": "s", "geriGetir": "p"}[o.ID])
	case "tersineCevir":
		m.ekran = ekKayit
		return m.tus("r")
	case "etiketle":
		m.ekran = ekKayit
		return m.tus("t")
	case "etiketFormu":
		m.ekran = ekEtiketOlustur
		m.etiketIn.SetValue(strings.TrimSpace(o.Degerler["ad"]))
		m.etiketMesajIn.SetValue(strings.TrimSpace(o.Degerler["mesaj"]))
		return m.tus("enter")
	case "commitFormu":
		m.ekran = ekCommitMesaj
		m.commitMsgIn.SetValue(o.Degerler["mesaj"])
		return m.tus("enter")

	// Geçmiş
	case "kayitlar":
		i := slices.IndexFunc(m.gunlukGorunur(), func(k LogGirdisi) bool { return k.Hash == o.Deger })
		if i < 0 {
			return m, nil
		}
		m.ekran, m.gunlukIdx = ekGunluk, i
		return m.tus("enter")
	case "kayitDosyalari":
		i := slices.IndexFunc(m.kayit.degisiklikler, func(d DosyaDegisikligi) bool { return d.Yol == o.Deger })
		if i < 0 {
			return m, nil
		}
		m.ekran, m.kayit.idx = ekKayit, i
		return m.tus("enter")
	case "buradanDal":
		m.ekran = ekKayit
		return m.tus("b")

	// Dallar
	case "yeniDal":
		m.ekran = ekDallar
		return m.tus("n")
	case "dalFormu":
		m.ekran = ekYeniDal
		m.yeniDalIn.SetValue(o.Degerler["ad"])
		return m.tus("enter")
	// Araç çubuğu
	case "gonder", "cek", "disaAktar", "klasoruAc", "klasoruDegistir":
		tus := map[string]string{"gonder": "p", "cek": "u", "disaAktar": "e", "klasoruAc": "o", "klasoruDegistir": "w"}[o.ID]
		return m.projeIsleminiCalistir(tus)
	case "klasorFormu":
		if m.gomulu {
			return m.gomuluUyar(gomuluKlasorUyarisi())
		}
		m.ekran = ekKlasorDegistir
		m.klasorIn.SetValue(strings.TrimSpace(o.Degerler["yol"]))
		return m.tus("enter")
	case "gonderHedefleri", "cekHedefleri":
		i := slices.IndexFunc(m.uyelerHar, func(u Uye) bool { return u.PeerID == o.Deger })
		if i < 0 || (m.ekran != ekGonderSecim && m.ekran != ekPullIste) {
			return m, nil
		}
		if m.ekran == ekGonderSecim {
			m.pushIdx = i
		} else {
			m.pullIdx = i
		}
		return m.diyalogdanIsle("enter")
	case "herkeseGonder", "herkestenCekDiyalog":
		return m.diyalogdanIsle("a")
	case "herkestenCek":
		m.uyelerHar = digerUyeler(m.aktifGrup.Uyeler, m.identity.PeerID)
		geri := m.ekran
		m.ekran = ekPullIste
		yeni, cmd := m.tus("a")
		if y, ok := yeni.(model); ok && y.ekran == ekPullIste {
			y.ekran = geri
			return y, cmd
		}
		return yeni, cmd
	case "disaAktarFormu":
		if m.gomulu {
			return m.gomuluUyar(gomuluKlasorUyarisi())
		}
		m.ekran = ekDisaAktar
		m.disaAktarIn.SetValue(strings.TrimSpace(o.Degerler["hedef"]))
		return m.tus("enter")

	// Uzak
	case "birlestir":
		i := indexOf(m.uzakAnahtarlari, o.Deger)
		if i < 0 {
			return m, nil
		}
		m.ekran, m.uzakIdx = ekUzakDallar, i
		return m.tus("enter")

	// Dosyalar
	case "dosyalar":
		i := indexOf(m.dosyaListesi, o.Deger)
		if i < 0 {
			return m, nil
		}
		m.ekran, m.dosyaIdx = ekDosyaListesi, i
		return m.tus("enter")
	case "dosyaSil":
		i := indexOf(m.dosyaListesi, o.Deger)
		if i < 0 {
			return m, nil
		}
		// Onayı AND sordu; terminaldeki ikinci "d" gibi.
		m.ekran, m.dosyaIdx, m.dosyaSilOnayi = ekDosyaListesi, i, o.Deger
		return m.tus("d")
	case "yeniDosya":
		m.ekran = ekDosyaListesi
		return m.tus("n")
	case "yeniDosyaFormu":
		m.ekran = ekYeniDosya
		m.yeniDosyaIn.SetValue(strings.TrimSpace(o.Degerler["yol"]))
		yeni, cmd := m.tus("enter")
		if y, ok := yeni.(model); ok && y.ekran == ekDosyaDuzenle {
			y.duzenleyiciIcerik = "" // yeni dosya boştur
			return y, cmd
		}
		return yeni, cmd
	case "duzenleyici":
		if m.ekran != ekDosyaDuzenle {
			return m, nil
		}
		icerik := o.Degerler["icerik"]
		m.duzenleyiciIcerik = icerik
		return m, dosyaKaydetCmd(m.calismaDir(), m.dosyaDuzenleYol, m.dosyaDuzenleBicim.geriCevir(icerik))
	case "duzenleyiciKapat":
		if m.ekran == ekDosyaDuzenle {
			m.ekran = ekDosyaListesi
		}
		return m, nil

	case "dalaGec", "dalSil":
		i := indexOf(m.dallar, o.Deger)
		if i < 0 {
			return m, nil
		}
		m.ekran, m.dalIdx = ekDallar, i
		if o.ID == "dalSil" {
			return m.tus("d")
		}
		return m.tus("enter")
	}
	return m, nil
}

// diyalogdanIsle, gönder/çek diyaloğunda k tuşuyla işlemi başlatır ve
// diyaloğu kapatır (işlem arka planda sürer; sonucu ileti olarak gelir).
func (m model) diyalogdanIsle(k string) (tea.Model, tea.Cmd) {
	if m.ekran != ekGonderSecim && m.ekran != ekPullIste {
		return m, nil
	}
	yeni, cmd := m.tus(k)
	if y, ok := yeni.(model); ok && y.pending && (y.ekran == ekGonderSecim || y.ekran == ekPullIste) {
		y.ekran = ekProjePaneli
		return y, cmd
	}
	return yeni, cmd
}

// dalDegistirmeyiSor, araç çubuğundaki dal seçiminden sonra dal
// değiştirmenin onayını açar (terminaldeki Dallar ekranındaki enter gibi).
func (m model) dalDegistirmeyiSor(hedef string) model {
	if m.pending || hedef == m.aktifProje.AktifDal {
		return m
	}
	m.dallar = dalAnahtarlari(m.aktifProje.Dallar)
	i := indexOf(m.dallar, hedef)
	if i < 0 {
		return m
	}
	m.dalIdx = i
	m.onayTip, m.onayGeriEkran = onayDalDegistir, m.ekran
	if slices.Contains(diyalogEkranlari, m.onayGeriEkran) {
		m.onayGeriEkran = ekProjePaneli
	}
	m.ekran = ekOnay
	return m
}

// diyalogKapat, açık diyaloğu terminaldeki esc gibi kapatır.
func (m model) diyalogKapat() (tea.Model, tea.Cmd) {
	if slices.Contains(diyalogEkranlari, m.ekran) {
		return m.tus("esc")
	}
	return m, nil
}

// geri, bir üst görünüme döner (diyalog açıksa onu kapatır). Girişte bir
// şey yapmaz: eklentiyi AND kapatır.
func (m model) geri() (tea.Model, tea.Cmd) {
	if slices.Contains(diyalogEkranlari, m.ekran) {
		return m.diyalogKapat()
	}
	switch arka := m.arkaPlanEkrani(); {
	case arka == ekGrupPaneli || arka == ekKesfet || arka == ekKesfetDepo:
		m.notice, m.ekran = "", ekAnaMenu
	case m.ekran == ekDiff || m.ekran == ekKayit || m.ekran == ekDosyaDuzenle:
		return m.tus("esc") // fark → listesi, kayıt → geçmiş
	case projeEkraniMi(arka):
		m.notice, m.ekran = "", ekGrupPaneli
	}
	return m, nil
}

// sonKayidaGit, girişteki "son kayıtlar"dan birine (grupID/projeID/hash)
// gider: grubu ve projeyi açar.
func (m model) sonKayidaGit(anahtar string) (tea.Model, tea.Cmd) {
	parca := strings.SplitN(anahtar, "/", 3)
	if len(parca) != 3 {
		return m, nil
	}
	gi := slices.IndexFunc(m.gruplar, func(g Grup) bool { return g.ID == parca[0] })
	if gi < 0 {
		return m, nil
	}
	g := m.gruplar[gi]
	m.aktifGrup = &g
	m.projeler = projeleriListele(m.dataDir, g.ID)
	pi := slices.IndexFunc(m.projeler, func(p Proje) bool { return p.ID == parca[1] })
	if pi < 0 {
		m.ekran = ekGrupPaneli
		return m, peersPollCmd(m.client)
	}
	m.ekran, m.projeIdx = ekGrupPaneli, pi
	return m.tus("enter")
}
