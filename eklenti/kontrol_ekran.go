package eklenti

// kontrol_ekran.go — DeltaX Kontrolleri'nin terminal ve masaüstü yüzü (bkz.
// kontrol.go): istek ekranında c kontrolleri çalıştırır (çalışırken
// durdurur). Bir checks.json içeriği bu bilgisayarda ilk kez çalışmadan önce
// komutları gösterilip onaylatılır. Bitince sonuç imzalanıp isteğe eklenir ve
// çevrimiçi üyelere gönderilir; son çalıştırmanın çıktısı yalnızca bu
// bilgisayarda gösterilir.

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/ui"
)

// kontrolCiktiSatiri, kalan bir kontrolün gösterilen son çıktı satırlarıdır.
const kontrolCiktiSatiri = 12

// kontrolEkrani, kontrollerin bu bilgisayardaki çalışma durumudur. Model
// kopyaları aynı göstericiyi paylaşır; testlerin kurduğu modellerde nil
// olabilir.
type kontrolEkrani struct {
	calisiyor bool
	istek     string // kontrolleri çalışan isteğin kimliği
	toplam    int
	simdiki   int      // çalışan kontrolün sırası
	ad        string   // çalışan kontrolün adı
	adlar     []string // kontrollerin adları (sırayla)
	iptal     context.CancelFunc
	kanal     chan tea.Msg

	rapor      *kontrolRaporu  // bu bilgisayardaki son çalıştırma
	raporIstek string          // son çalıştırmanın isteği
	bekleyen   *kontrolDosyasi // onay bekleyen checks.json (terminal)
}

// kontrolIlerlemesi, bir kontrolün başladığıdır.
type kontrolIlerlemesi struct {
	istek string
	i     int
}

// kontrolBitti, kontrollerin bittiği (ya da başlatılamadığı) andır.
type kontrolBitti struct {
	istek string
	rapor kontrolRaporu
	err   error
}

func kontrolDinle(kanal chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-kanal }
}

// kontrolSuruyor, id'li isteğin kontrollerinin şu an çalışıp çalışmadığıdır.
func (m model) kontrolSuruyor(id string) bool {
	return m.kontrol != nil && m.kontrol.calisiyor && m.kontrol.istek == id
}

// kontrolRaporu, id'li isteğin bu bilgisayardaki son çalıştırmasıdır.
func (m model) kontrolRaporuBul(id string) *kontrolRaporu {
	if m.kontrol == nil || m.kontrol.raporIstek != id {
		return nil
	}
	return m.kontrol.rapor
}

// kontrolDosyasiniHazirla, isteğin ucundaki checks.json'u çalıştırmaya
// hazırlar; çalıştırılamıyorsa kullanıcıya söylenecek nedeni döner.
func (m model) kontrolDosyasiniHazirla(k Konu) (kontrolDosyasi, string) {
	switch {
	case m.aktifProje == nil || k.Tur != olayIstek:
		return kontrolDosyasi{}, dil.T("kontroller yalnızca birleştirme isteklerinde çalışır")
	case k.Durum != durumAcik:
		return kontrolDosyasi{}, dil.T("Kontroller yalnızca açık isteklerde çalışır.")
	case m.kontrol != nil && m.kontrol.calisiyor:
		return kontrolDosyasi{}, dil.T("Kontroller zaten çalışıyor; bitmesini bekle ya da durdur.")
	}
	d, varMi, err := kayittakiKontrolDosyasi(m.dataDir, m.aktifProje.ID, k.Uc)
	switch {
	case err != nil && !varMi:
		return kontrolDosyasi{}, dil.T("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste.")
	case !varMi:
		return kontrolDosyasi{}, dil.T("Bu istekte .deltax/checks.json yok: kontrolleri tanımlamak için bu dosyayı ekle.")
	case err != nil:
		return kontrolDosyasi{}, describeErr(err)
	}
	return d, ""
}

// kontrolleriBaslat, açık isteğin kontrollerini başlatır; checks.json bu
// bilgisayarda onaylanmamışsa önce onay ekranını açar.
func (m model) kontrolleriBaslat(k Konu) (tea.Model, tea.Cmd) {
	if m.gomulu {
		return m.gomuluUyar(gomuluKontrolUyarisi())
	}
	d, neden := m.kontrolDosyasiniHazirla(k)
	if neden != "" {
		m.notice, m.isErr = neden, true
		return m, nil
	}
	if m.kontrol == nil {
		m.kontrol = &kontrolEkrani{}
	}
	if !kontrolGuveniliMi(m.dataDir, m.aktifProje.ID, d.Ozet) {
		m.kontrol.bekleyen = &d
		m.onayTip, m.onayGeriEkran, m.ekran = onayKontrol, ekIstek, ekOnay
		return m, nil
	}
	return m.kontrolleriCalistir(k, d)
}

// kontrolOnaylandi, onay ekranında gösterilen checks.json'u onaylar ve
// kontrolleri başlatır. İstek bu arada güncellendiyse ve checks.json
// değiştiyse çalıştırmaz: kullanıcı yeni komutları görmeden onaylamış olmasın.
func (m model) kontrolOnaylandi() (tea.Model, tea.Cmd) {
	k, ok := m.acikSorun()
	if !ok || m.kontrol == nil || m.kontrol.bekleyen == nil {
		return m, nil
	}
	gosterilen := m.kontrol.bekleyen.Ozet
	m.kontrol.bekleyen = nil
	return m.kontrolleriOnaylaVeCalistir(k, gosterilen)
}

// kontrolleriOnaylaVeCalistir, gosterilen özetli checks.json'u onaylayıp
// kontrolleri başlatır (masaüstündeki onaylı düğme de buradan geçer).
func (m model) kontrolleriOnaylaVeCalistir(k Konu, gosterilen string) (tea.Model, tea.Cmd) {
	if m.gomulu {
		return m.gomuluUyar(gomuluKontrolUyarisi())
	}
	d, neden := m.kontrolDosyasiniHazirla(k)
	if neden != "" {
		m.notice, m.isErr = neden, true
		return m, nil
	}
	if !strings.HasPrefix(d.Ozet, gosterilen) || gosterilen == "" {
		m.notice, m.isErr = dil.T("checks.json bu arada değişti; yeni komutları görmek için kontrolleri yeniden çalıştır."), true
		return m, nil
	}
	if err := kontrolaGuven(m.dataDir, m.aktifProje.ID, d.Ozet); err != nil {
		m.notice, m.isErr = describeErr(err), true
		return m, nil
	}
	return m.kontrolleriCalistir(k, d)
}

// kontrolleriCalistir, kontrolleri arka planda çalıştırır; ilerleme ve sonuç
// kanaldan mesaj olarak gelir.
func (m model) kontrolleriCalistir(k Konu, d kontrolDosyasi) (tea.Model, tea.Cmd) {
	if m.gomulu {
		return m.gomuluUyar(gomuluKontrolUyarisi())
	}
	if m.kontrol == nil {
		m.kontrol = &kontrolEkrani{}
	}
	ctx, iptal := context.WithCancel(context.Background())
	kanal := make(chan tea.Msg, len(d.Kontroller)+1) // gönderen hiç beklemesin
	dataDir, projeID, id, uc := m.dataDir, m.aktifProje.ID, k.ID, k.Uc
	go func() {
		r, err := kayitKontrolleriniCalistir(ctx, dataDir, projeID, uc, d, func(i int) { kanal <- kontrolIlerlemesi{istek: id, i: i} })
		iptal()
		kanal <- kontrolBitti{istek: id, rapor: r, err: err}
	}()
	*m.kontrol = kontrolEkrani{calisiyor: true, istek: id, toplam: len(d.Kontroller), ad: d.Kontroller[0].Ad,
		iptal: iptal, kanal: kanal, rapor: m.kontrol.rapor, raporIstek: m.kontrol.raporIstek}
	m.kontrol.adlar = make([]string, len(d.Kontroller))
	for i, t := range d.Kontroller {
		m.kontrol.adlar[i] = t.Ad
	}
	m.notice, m.isErr = "", false
	return m, kontrolDinle(kanal)
}

// kontrolleriDurdur, çalışan kontrolleri durdurur (sonuç yayınlanmaz).
func (m model) kontrolleriDurdur() (tea.Model, tea.Cmd) {
	if m.kontrol != nil && m.kontrol.calisiyor && m.kontrol.iptal != nil {
		m.kontrol.iptal()
		m.notice, m.isErr = dil.T("Kontroller durduruluyor…"), false
	}
	return m, nil
}

// kontrolIlerledi, çalışan kontrolü günceller.
func (m model) kontrolIlerledi(msg kontrolIlerlemesi) (tea.Model, tea.Cmd) {
	if m.kontrol == nil || !m.kontrol.calisiyor || m.kontrol.istek != msg.istek {
		return m, nil
	}
	m.kontrol.simdiki = msg.i
	if msg.i < len(m.kontrol.adlar) {
		m.kontrol.ad = m.kontrol.adlar[msg.i]
	}
	return m, kontrolDinle(m.kontrol.kanal)
}

// kontrolSonucuGeldi, biten kontrollerin sonucunu imzalayıp isteğe ekler.
func (m model) kontrolSonucuGeldi(msg kontrolBitti) (tea.Model, tea.Cmd) {
	if m.kontrol == nil || m.kontrol.istek != msg.istek {
		return m, nil
	}
	m.kontrol.calisiyor, m.kontrol.iptal, m.kontrol.kanal = false, nil, nil
	if msg.err != nil {
		m.notice, m.isErr = dil.F("Kontroller çalıştırılamadı: %s", describeErr(msg.err)), true
		return m, nil
	}
	r := msg.rapor
	m.kontrol.rapor, m.kontrol.raporIstek = &r, msg.istek
	if r.iptal {
		m.notice, m.isErr = dil.T("Kontroller durduruldu; sonuç yayınlanmadı."), false
		return m, nil
	}
	m = m.konulariYukle()
	k, err := konuBul(m.sorun.konular, msg.istek)
	if err == nil && m.aktifProje != nil {
		o := kontrolOlayi(r)
		o.Yazar = m.identity.Name
		_, err = konuyaOlayEkle(m.dataDir, m.aktifProje.ID, m.grup(), k, m.identity.PeerID, o)
	}
	if err != nil {
		m.notice, m.isErr = dil.F("Kontroller bitti ama sonuç isteğe eklenemedi: %s", describeErr(err)), true
		return m, nil
	}
	m = m.konulariYukle()
	if r.gecti() {
		m.notice, m.isErr = dil.T("Kontroller geçti; imzalı sonuç isteğe eklendi."), false
	} else {
		c := kontrolKaydi{Sonuclar: kontrolOlayi(r).Kontroller}
		m.notice, m.isErr = dil.F("Kontroller kaldı: %s; imzalı sonuç isteğe eklendi.", strings.Join(c.kalanlar(), ", ")), true
	}
	return m, m.olaylariYayCmd()
}

// kontrolRozeti, masaüstü istek listesindeki kontrol rozetidir (kontroller
// isteğin güncel ucunda çalışmadıysa yok).
func kontrolRozeti(k Konu) (arayuz.Rozet, bool) {
	_, gecti, varMi := k.kontrolDurumu()
	switch {
	case !varMi:
		return arayuz.Rozet{}, false
	case gecti:
		return arayuz.Rozet{Metin: dil.T("✓ kontroller geçti"), Renk: "iyi"}, true
	}
	return arayuz.Rozet{Metin: dil.T("✗ kontroller kaldı"), Renk: "hata"}, true
}

// kontrolOnayMetni, onay ekranının (ve masaüstü onay kutusunun) metnidir.
func (m model) kontrolOnayMetni(k Konu, d kontrolDosyasi) (baslik string, satirlar []string) {
	return kontrolOnaySatirlari(m.identity.PeerID, k, d)
}

func kontrolOnaySatirlari(benimPeer string, k Konu, d kontrolDosyasi) (baslik string, satirlar []string) {
	baslik = dil.T("Kontroller bu bilgisayarda çalıştırılsın mı?")
	satirlar = []string{dil.T("Bu komutlar isteğin kodunu bilgisayarında çalıştırır; yalnızca güvendiğin kod için onayla. Onay bu checks.json içeriği için hatırlanır.")}
	if k.YazarPeer != benimPeer {
		satirlar = append(satirlar, dil.F("İsteği %s açtı: çalışacak kodu sen yazmadın.", safe(k.Yazar)))
	}
	for _, t := range d.Kontroller {
		satirlar = append(satirlar, fmt.Sprintf("• %s: %s (%s)", safe(t.Ad), safe(kisalt(t.komutMetni(), 200)), kontrolSuresi(t.Sure.Milliseconds())))
	}
	return baslik, satirlar
}

// kisalt, metni en çok n karaktere indirir.
func kisalt(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// kontrolSatirlari, istek ekranının kontrol satırlarıdır (terminal).
func (m model) kontrolSatirlari(k Konu, w int) []string {
	var satirlar []string
	switch son, gecti, varMi := k.kontrolDurumu(); {
	case m.kontrolSuruyor(k.ID):
		satirlar = append(satirlar, ui.S.Accent.Render(dil.F("⟳ Kontroller çalışıyor: %s (%d/%d)", safe(m.kontrol.ad), m.kontrol.simdiki+1, m.kontrol.toplam)))
	case varMi && gecti:
		satirlar = append(satirlar, ui.Truncate(ui.S.Success.Render(kontrolRozetMetni(son, true, safe(m.uyeAdi(son.Peer)), simdi())), w))
	case varMi:
		satirlar = append(satirlar, ui.Truncate(ui.S.Error.Render(kontrolRozetMetni(son, false, safe(m.uyeAdi(son.Peer)), simdi())), w))
	case m.sorun.ozet.kontrol.hata != nil && k.Durum == durumAcik:
		satirlar = append(satirlar, ui.Truncate(ui.S.Warning.Render(dil.F("checks.json geçersiz: %s", describeErr(m.sorun.ozet.kontrol.hata))), w))
	case m.sorun.ozet.kontrol.varMi && k.Durum == durumAcik:
		satirlar = append(satirlar, ui.S.Muted.Render(dil.T("Kontroller isteğin son kaydında henüz çalışmadı.")))
	}
	if k.Durum == durumAcik && m.sorun.ozet.kontrolDegisiyor() {
		satirlar = append(satirlar, ui.S.Warning.Render(ui.Wrap(kontrolDegisiyorMetni(), ui.Measure(w))))
	}
	r := m.kontrolRaporuBul(k.ID)
	if r == nil {
		return satirlar
	}
	satirlar = append(satirlar, "", ui.Section(dil.F("Bu bilgisayardaki son çalıştırma (%s)", kisa7(r.kayit))))
	for _, c := range r.calismalar {
		isaret, stil := "✓", ui.S.Success
		if c.Sonuc != kontrolGecti {
			isaret, stil = "✗", ui.S.Error
		}
		satir := "  " + stil.Render(isaret+" "+safe(c.Ad)) + ui.S.Muted.Render(" · "+kontrolSonucAdi(c.Sonuc))
		if c.Sonuc == kontrolKaldi && c.cikis > 0 {
			satir += ui.S.Muted.Render(dil.F(" (çıkış %d)", c.cikis))
		}
		if c.Sonuc != kontrolIptal {
			satir += ui.S.Muted.Render(" · " + kontrolSuresi(c.SureMs))
		}
		satirlar = append(satirlar, ui.Truncate(satir, w))
		if c.Sonuc == kontrolKaldi || c.Sonuc == kontrolZamanAsimi {
			for _, s := range ciktiSonu(c.cikti, kontrolCiktiSatiri) {
				satirlar = append(satirlar, ui.Truncate(ui.S.Muted.Render("    │ ")+safe(s), w))
			}
		}
	}
	return satirlar
}

// kontrolOgeleri, masaüstünde isteğin kontrol kartıdır: rozet, çalışma
// durumu, düğme ve bu bilgisayardaki son çalıştırma.
func (m model) kontrolOgeleri(k Konu) []arayuz.Oge {
	var ogeler []arayuz.Oge
	son, gecti, varMi := k.kontrolDurumu()
	switch {
	case m.kontrolSuruyor(k.ID):
		ogeler = append(ogeler, arayuz.Metin(dil.F("⟳ Kontroller çalışıyor: %s (%d/%d)", safe(m.kontrol.ad), m.kontrol.simdiki+1, m.kontrol.toplam)),
			arayuz.Ilerleme(float64(m.kontrol.simdiki)/float64(max(m.kontrol.toplam, 1))))
	case varMi:
		stil := "iyi"
		if !gecti {
			stil = "hata"
		}
		ogeler = append(ogeler, arayuz.Metin(kontrolRozetMetni(son, gecti, safe(m.uyeAdi(son.Peer)), simdi()), arayuz.IleStil(stil)))
	case m.sorun.ozet.kontrol.hata != nil && k.Durum == durumAcik:
		ogeler = append(ogeler, arayuz.Metin(dil.F("checks.json geçersiz: %s", describeErr(m.sorun.ozet.kontrol.hata)), arayuz.IleStil("uyari")))
	case m.sorun.ozet.kontrol.varMi && k.Durum == durumAcik:
		ogeler = append(ogeler, arayuz.Metin(dil.T("Kontroller isteğin son kaydında henüz çalışmadı."), arayuz.Soluk))
	}
	if k.Durum == durumAcik && m.sorun.ozet.kontrolDegisiyor() {
		ogeler = append(ogeler, arayuz.Metin(kontrolDegisiyorMetni(), arayuz.IleStil("uyari")))
	}
	if m.kontrolSuruyor(k.ID) {
		ogeler = append(ogeler, arayuz.SatirOge(arayuz.Dugme("kontrolDurdur", dil.T("Kontrolleri durdur"), arayuz.Hayalet, arayuz.IleIkon("kapat"))))
	} else if oz := m.sorun.ozet.kontrol; m.gomulu && oz.varMi && k.Durum == durumAcik {
		ogeler = append(ogeler, arayuz.Metin(gomuluKontrolUyarisi(), arayuz.Soluk))
	} else if oz := m.sorun.ozet.kontrol; oz.varMi && oz.hata == nil && k.Durum == durumAcik && m.aktifProje != nil {
		ayarlar := []arayuz.Ayar{arayuz.Hayalet, arayuz.IleIkon("kalkan"), arayuz.DevreDisiIse(m.kontrol != nil && m.kontrol.calisiyor)}
		if !kontrolGuveniliMi(m.dataDir, m.aktifProje.ID, oz.d.Ozet) {
			baslik, satirlar := m.kontrolOnayMetni(k, oz.d)
			ayarlar = append(ayarlar, arayuz.IleOnay(baslik, strings.Join(satirlar, "\n"), dil.T("Onayla ve çalıştır")))
		}
		ogeler = append(ogeler, arayuz.SatirOge(arayuz.Dugme("kontrolCalistir/"+oz.d.Ozet[:16], dil.T("Kontrolleri çalıştır"), ayarlar...)))
	}
	if r := m.kontrolRaporuBul(k.ID); r != nil {
		var satirlar []arayuz.Oge
		for _, c := range r.calismalar {
			stil := "iyi"
			if c.Sonuc != kontrolGecti {
				stil = "hata"
			}
			bilgi := kontrolSonucAdi(c.Sonuc)
			if c.Sonuc != kontrolIptal {
				bilgi += " · " + kontrolSuresi(c.SureMs)
			}
			satirlar = append(satirlar, arayuz.Zengin(arayuz.Parca{Metin: safe(c.Ad), Stil: stil}, arayuz.Parca{Metin: safe(c.komut), Stil: "kod"},
				arayuz.Parca{Metin: bilgi, Stil: "soluk"}))
			if c.Sonuc == kontrolKaldi || c.Sonuc == kontrolZamanAsimi {
				if cikti := ciktiSonu(c.cikti, 40); len(cikti) > 0 {
					satirlar = append(satirlar, arayuz.Kod(safe(strings.Join(cikti, "\n"))))
				}
			}
		}
		ogeler = append(ogeler, bolum(dil.F("Bu bilgisayardaki son çalıştırma (%s)", kisa7(r.kayit)), nil, satirlar...))
	}
	return ogeler
}

// kontrolOlayi (masaüstü), "kontrolCalistir/<özet>" ve "kontrolDurdur"
// düğmeleridir. Düğmedeki özet, onay kutusunda gösterilen checks.json'dur.
func (m model) kontrolMasaustuOlayi(id string) (tea.Model, tea.Cmd, bool) {
	k, ok := m.acikSorun()
	switch {
	case id == "kontrolDurdur":
		y, c := m.kontrolleriDurdur()
		return y, c, true
	case strings.HasPrefix(id, "kontrolCalistir/"):
		if !ok {
			return m, nil, true
		}
		m.ekran = ekIstek
		y, c := m.kontrolleriOnaylaVeCalistir(k, strings.TrimPrefix(id, "kontrolCalistir/"))
		return y, c, true
	}
	return m, nil, false
}
