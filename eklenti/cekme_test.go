package eklenti

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/pluginapi"
)

// Çekme takibi: kimden, ne zaman istenir. Zaman ve depo dışarıdan verilir.
type cekmeOrtami struct {
	t       *testing.T
	takip   cekmeTakibi
	an      time.Time
	burada  map[string]bool
	kapali  map[string]bool // ulaşılamayan üyeler
	alinmis []cekim
}

func yeniCekmeOrtami(t *testing.T) *cekmeOrtami {
	return &cekmeOrtami{t: t, an: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC), burada: map[string]bool{}, kapali: map[string]bool{}}
}

func (o *cekmeOrtami) duyur(proje, peer, uc string) {
	o.takip.ekle("g", proje, peer, "ana", uc, o.an)
}

// ilerlet, istenenleri "peer:uç" olarak döndürür.
func (o *cekmeOrtami) ilerlet() string {
	istenecek, alinan := o.takip.ilerlet(o.an, func(_, uc string) bool { return o.burada[uc] },
		func(a cekimAdayi) bool { return !o.kapali[a.peer] })
	o.alinmis = append(o.alinmis, alinan...)
	var out []string
	for _, i := range istenecek {
		out = append(out, i.peer+":"+i.uc)
	}
	return strings.Join(out, " ")
}

func (o *cekmeOrtami) bekle(ad, got, want string) {
	o.t.Helper()
	if got != want {
		o.t.Fatalf("%s: istenen %q, beklenen %q", ad, got, want)
	}
}

func TestCekme_YanitGelmezseSiradakiUyedenIstenir(t *testing.T) {
	o := yeniCekmeOrtami(t)
	for _, u := range []string{"A", "B", "C"} {
		o.duyur("p", u, "k1")
	}
	o.bekle("ilk", o.ilerlet(), "A:k1")
	o.an = o.an.Add(cekimYanitSuresi - time.Second)
	o.bekle("süre dolmadan", o.ilerlet(), "")
	o.an = o.an.Add(2 * time.Second)
	o.bekle("süre dolunca", o.ilerlet(), "B:k1")

	// Gelmeye başlayan paket daha uzun beklenir.
	o.takip.basladi("p", "B", o.an)
	o.an = o.an.Add(5 * time.Minute)
	o.bekle("aktarım sürerken", o.ilerlet(), "")

	// Paket geldi: üçünün de ucu bilinir, başka istek gitmez.
	o.burada["k1"] = true
	o.takip.bitti("p", "B")
	o.bekle("paket gelince", o.ilerlet(), "")
	if len(o.alinmis) != 3 || len(o.takip.projeler) != 0 {
		t.Fatalf("üç üyenin ucu da kaydedilmeliydi: %+v, kalan %d", o.alinmis, len(o.takip.projeler))
	}
}

func TestCekme_YanitsizKayittanVazgecilir(t *testing.T) {
	o := yeniCekmeOrtami(t)
	o.duyur("p", "A", "k1")
	istek := 0
	for range 20 {
		if o.ilerlet() != "" {
			istek++
		}
		o.an = o.an.Add(cekimYanitSuresi + time.Second)
	}
	if istek != cekimDenemesi || len(o.takip.projeler) != 0 {
		t.Fatalf("%d istek gitti (beklenen %d), kalan proje %d", istek, cekimDenemesi, len(o.takip.projeler))
	}
	// Yeniden duyurulursa yeniden denenir.
	o.duyur("p", "A", "k1")
	o.bekle("yeni duyuru", o.ilerlet(), "A:k1")
}

func TestCekme_CevrimdisiUyeBeklenir(t *testing.T) {
	o := yeniCekmeOrtami(t)
	o.kapali["A"] = true
	o.duyur("p", "A", "k1")
	for range 10 {
		o.bekle("çevrimdışıyken", o.ilerlet(), "")
		o.an = o.an.Add(time.Hour)
	}
	o.kapali["A"] = false
	o.bekle("bağlanınca", o.ilerlet(), "A:k1")
	// İstek ulaşmadıysa deneme sayılmaz, hemen de yinelenmez.
	for range 5 {
		o.takip.ulasmadi("p", "A", o.an)
		o.bekle("hemen", o.ilerlet(), "")
		o.an = o.an.Add(cekimYanitSuresi)
		o.bekle("bir süre sonra", o.ilerlet(), "A:k1")
	}
}

func TestCekme_AyniAndaIstenenProjeSayisiSinirli(t *testing.T) {
	o := yeniCekmeOrtami(t)
	for i := range 30 {
		o.duyur(fmt.Sprintf("p%d", i), "A", fmt.Sprintf("k%d", i))
	}
	suren := strings.Fields(o.ilerlet())
	if len(suren) != cekimSiniri {
		t.Fatalf("aynı anda %d proje istendi, sınır %d", len(suren), cekimSiniri)
	}
	// Biten her paketin yerine sıradaki istenir; hepsi gelir, hiçbiri iki kez
	// istenmez.
	istenen := map[string]bool{}
	for len(suren) > 0 {
		is := suren[0]
		suren = suren[1:]
		if istenen[is] {
			t.Fatalf("%s iki kez istendi", is)
		}
		istenen[is] = true
		uc := strings.TrimPrefix(is, "A:")
		o.burada[uc] = true
		o.takip.bitti("p"+strings.TrimPrefix(uc, "k"), "A")
		suren = append(suren, strings.Fields(o.ilerlet())...)
	}
	if len(istenen) != 30 {
		t.Fatalf("30 projeden %d tanesi istendi", len(istenen))
	}
}

// Üyelerin uçları farklıysa (ayrı ayrı çalıştılar) ikisi de alınır.
func TestCekme_AyrilanUclarinIkisiDeAlinir(t *testing.T) {
	o := yeniCekmeOrtami(t)
	o.duyur("p", "A", "a1")
	o.duyur("p", "B", "b1")
	o.bekle("ilk", o.ilerlet(), "A:a1")
	o.duyur("p", "A", "a2") // istek sürerken yeni kayıt
	o.bekle("istek sürerken", o.ilerlet(), "")
	o.burada["a1"], o.burada["a2"] = true, true // yanıt o anki ucu getirir
	o.takip.bitti("p", "A")
	o.bekle("A'dan gelince", o.ilerlet(), "B:b1")
	o.burada["b1"] = true
	o.takip.bitti("p", "B")
	o.bekle("B'den gelince", o.ilerlet(), "")
}

// Aynı üye aynı projeyi art arda isterse (eski sürümler biriken her duyuru
// için ister) paket bir kez gönderilir; arada yeni kayıt olduysa o da gider.
func TestPullIstek_ArtArdaIstekTekPaket(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	m, c, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	oeKayit(t, dizin, p, "ben", "v1\n")
	veri, _ := json.Marshal(pullIstekPayload{Dal: "ana", Isteyen: oeA})
	z := kontrolZarfi{Tip: mPullIstek, GrupID: g.ID, ProjeID: p.ID, Payload: veri}
	m, ilk := m.zarfIsle(z, oeA.PeerID, time.Now())
	for range 9 {
		var cmd tea.Cmd
		if m, cmd = m.zarfIsle(z, oeA.PeerID, time.Now()); cmd != nil {
			t.Fatal("gönderim sürerken gelen istek ikinci bir gönderim başlattı")
		}
	}
	sonuclariUygula(&m, ilk)
	if len(c.dosyalar) != 1 {
		t.Fatalf("%d paket gitti", len(c.dosyalar))
	}

	// Gönderim sürerken hem istek geldi hem yeni kayıt oldu.
	m, ilk = m.zarfIsle(z, oeA.PeerID, time.Now())
	m, _ = m.zarfIsle(z, oeA.PeerID, time.Now())
	hash := oeKayit(t, dizin, p, "ben", "v2\n")
	sonuclariUygula(&m, ilk)
	if son, _ := projeOku(dizin, p.ID); son.Gonderilen[oeA.PeerID+"/ana"] != hash {
		t.Fatalf("gönderim sürerken oluşan kayıt gitmedi: %v", son.Gonderilen)
	}
	if len(m.cekYanitlari) != 0 {
		t.Fatalf("biten gönderim kaydı kaldı: %d", len(m.cekYanitlari))
	}
}

// Üyeden alınan kayıt öteki çevrimiçi üyelere yeniden duyurulmaz: onu
// oluşturan zaten duyurdu.
func TestDuyuru_AgdanGelenKayitYinelenmez(t *testing.T) {
	g := oeGrup(t, oeA, oeBen, oeB)
	mA, cA, dizinA := oeModel(t, oeA, g)
	p, err := projeOlustur(dizinA, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	hash := oeKayit(t, dizinA, p, "ayşe", "v1\n")
	p, _ = projeOku(dizinA, p.ID)
	if _, err := pushYap(cA, dizinA, g, p, oeBen, ""); err != nil {
		t.Fatal(err)
	}
	_ = mA

	m, c, dizin := oeModel(t, oeBen, g)
	esler := []pluginapi.PeerInfo{{PeerID: oeA.PeerID}, {PeerID: oeB.PeerID}}
	m, cmd := m.esleriIsle(esler)
	sonuclariUygula(&m, cmd)
	m = paketiTeslimEt(t, m, cA.dosyalar[0], oeA.PeerID)
	if son, err := projeOku(dizin, p.ID); err != nil || son.Dallar["ana"] != hash {
		t.Fatalf("kayıt alınmadı: %+v %v", son.Dallar, err)
	}
	taban := time.Now()
	simdi = func() time.Time { return taban.Add(2 * duyuruAraligi) }
	t.Cleanup(func() { simdi = time.Now })
	m, cmd = m.esleriIsle(esler)
	sonuclariUygula(&m, cmd)
	if z := gidenZarflar(t, c.dogrudan, mProjeDuyuru); len(z) != 0 {
		t.Fatalf("ağdan gelen kayıt %d üyeye yeniden duyuruldu", len(z))
	}
}

// Yanıtlanmayan soru süresi dolunca kapanır, sıradaki sorulur.
func TestDosyaOnayi_SiraVeSure(t *testing.T) {
	m, c, _ := oeModel(t, oeBen)
	m.ekran = ekGrupListesi
	iste := func(id string) {
		mm, _ := m.dosyaOnayiIstendi(consentPollResultMsg{reqs: []pluginapi.FileConsentReq{{TransferID: id, SenderID: "peerX", Filename: id + ".png"}}})
		m = mm.(model)
	}
	iste("bir")
	iste("iki")
	if m.pendingConsent == nil || m.pendingConsent.TransferID != "bir" {
		t.Fatalf("ilk soru değişti: %+v", m.pendingConsent)
	}
	m = m.onaySuresiDoldu(onaySuresiDolduMsg{"bir"})
	if m.pendingConsent == nil || m.pendingConsent.TransferID != "iki" || m.ekran != ekDosyaOnay {
		t.Fatalf("sıradaki soru açılmadı: %+v", m.pendingConsent)
	}
	mm, cmd := m.keyDosyaOnay(tusMsg("y"))
	m = mm.(model)
	calistir(cmd)
	if len(c.onaylar) != 1 || c.onaylar[0] != "iki|true" {
		t.Fatalf("yanıtlar: %v", c.onaylar)
	}
	if m.pendingConsent != nil || m.ekran != ekGrupListesi {
		t.Fatalf("sorular bitince önceki ekrana dönülmedi: %v", m.ekran)
	}
	if m = m.onaySuresiDoldu(onaySuresiDolduMsg{"iki"}); m.ekran != ekGrupListesi {
		t.Fatal("yanıtlanmış sorunun süresi ekranı değiştirdi")
	}
}

// Kalabalık grubun üye listesi sınıra sığdırılır; sığmıyorsa gönderen bunu
// öğrenir (AND karşı tarafta sessizce atardı).
func TestDavetMetni_KalabalikGrup(t *testing.T) {
	g := oeGrup(t, oeBen)
	uyeEkle := func(n int) {
		for len(g.Uyeler) < n {
			g.Uyeler = append(g.Uyeler, Uye{Ad: fmt.Sprintf("Üye %d", len(g.Uyeler)), PeerID: "12D3KooW" + strings.Repeat("x", 44), PubKey: strings.Repeat("a", 64)})
		}
	}
	uyeEkle(90)
	metin, err := davetMetni(mUyeGuncelle, g.ID, davetPayloadOlustur(g, oeBen))
	if err != nil {
		t.Fatalf("90 üyelik grup sığmadı: %v", err)
	}
	if n := dmPaketBoyu(t, metin); n > andDMSiniri {
		t.Fatalf("paket %d bayt", n)
	}
	z, _ := zarfCoz(metin)
	var dp davetPayload
	if err := json.Unmarshal(z.Payload, &dp); err != nil || len(dp.Uyeler) != 90 {
		t.Fatalf("üye sayısı %d, err=%v", len(dp.Uyeler), err)
	}
	uyeEkle(300)
	if _, err := davetMetni(mUyeGuncelle, g.ID, davetPayloadOlustur(g, oeBen)); err == nil {
		t.Fatal("sığmayan üye listesi hata vermeliydi")
	}
	if g.Uyeler[1].PubKey == "" {
		t.Fatal("grubun kendi kaydı değişti")
	}
}

// Yarıda kalan bir paket (disk dolması, kapanma) son kaydı "burada" göstermez:
// gösterseydi eksik kalan içerik bir daha hiç istenmezdi.
func TestPaketUygula_YaridaKalirsaUcYazilmaz(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	_, _, kaynak := oeModel(t, oeBen, g)
	p, err := projeOlustur(kaynak, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		dosyaYaz(t, p.calismaDizini(kaynak), fmt.Sprintf("d%d.txt", i), strings.Repeat(fmt.Sprint(i), 4000))
	}
	hash := oeKayit(t, kaynak, p, "ben", "v1\n")
	paket, toplam, err := paketOlustur(kaynak, p.ID, paketManifest{Dal: "ana", HeadHash: hash}, nil)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(paket))
	if err != nil {
		t.Fatal(err)
	}
	tar, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	var yarim bytes.Buffer
	w := gzip.NewWriter(&yarim)
	_, _ = w.Write(tar[:len(tar)/2])
	_ = w.Close()

	hedef := t.TempDir()
	if _, _, err := paketUygula(hedef, p.ID, yarim.Bytes()); err == nil {
		t.Fatal("yarım paket hata vermeliydi")
	}
	if nesneVarMi(hedef, p.ID, hash) {
		t.Fatal("içeriği eksik kalan son kayıt burada görünüyor")
	}
	if _, n, err := paketUygula(hedef, p.ID, paket); err != nil || n != toplam || !nesneVarMi(hedef, p.ID, hash) {
		t.Fatalf("tam paket sonradan uygulanmalıydı: %d/%d nesne, err=%v", n, toplam, err)
	}
}

// Arayüzdeki bir birleştirme dakikalık turu beklemeden duyurulur.
func TestDuyuru_BirlestirmeHemenGider(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	m, c, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	p, _ = projeOku(dizin, p.ID)
	m.aktifGrup, m.aktifProje, m.ekran = &g, &p, ekProjePaneli
	esler := []pluginapi.PeerInfo{{PeerID: oeA.PeerID}}
	m, cmd := m.esleriIsle(esler)
	sonuclariUygula(&m, cmd)
	hash := oeKayit(t, dizin, p, "ben", "birleşim\n")
	mm, _ := m.Update(birlestirSonucu{projeID: p.ID, bilgi: birlestirmeBilgisi{yeniKayit: hash}})
	m = mm.(model)
	m, cmd = m.esleriIsle(esler)
	sonuclariUygula(&m, cmd)
	z := gidenZarflar(t, c.dogrudan, mProjeDuyuru)
	if len(z) != 2 || !strings.Contains(string(z[1].zarf.Payload), hash) {
		t.Fatalf("birleştirme duyurulmadı: %d duyuru", len(z))
	}
}
