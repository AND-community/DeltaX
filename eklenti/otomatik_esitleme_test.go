package eklenti

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/pluginapi"
)

// andDMSiniri, AND'ın alıcı tarafta bir özel mesaj paketinden okuduğu en çok
// bayttır (internal/dmmgr: maxDMReadBytes); aşan paket sessizce atılır.
const andDMSiniri = 16 * 1024

// dmPaketBoyu, metnin AND'ın ağa yazdığı pakette kapladığı yerdir.
func dmPaketBoyu(t *testing.T, metin string) int {
	t.Helper()
	veri, err := json.Marshal(struct {
		ID   string    `json:"id"`
		From string    `json:"from"`
		Text string    `json:"text"`
		At   time.Time `json:"at"`
	}{"0123456789abcdef", strings.Repeat("ğ", 64), metin, time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return len(veri)
}

// hataliDM, doğrudan mesajı ulaşmayan bir istemcidir.
type hataliDM struct{ *sahteIstemci }

func (hataliDM) SendDM(string, string) error { return errors.New("peer'a bağlanılamadı") }

type gidenZarf struct {
	hedef string
	zarf  kontrolZarfi
}

// gidenZarflar, satırlardaki ("peer|metin") tip türündeki zarflardır.
func gidenZarflar(t *testing.T, satirlar []string, tip mesajTipi) []gidenZarf {
	t.Helper()
	var out []gidenZarf
	for _, s := range satirlar {
		hedef, metin, _ := strings.Cut(s, "|")
		if z, ok := zarfCoz(metin); ok && z.Tip == tip {
			out = append(out, gidenZarf{hedef, z})
		}
	}
	return out
}

func duyuruZarfi(t *testing.T, g Grup, gonderen Uye, ozetler ...projeOzetPayload) kontrolZarfi {
	t.Helper()
	veri, err := json.Marshal(projeDuyuruPayload{Projeler: ozetler, Gonderen: gonderen})
	if err != nil {
		t.Fatal(err)
	}
	return kontrolZarfi{Tip: mProjeDuyuru, GrupID: g.ID, Payload: veri}
}

func sahteHash(i int) string { return fmt.Sprintf("%064x", i+1) }

// oeOrtam, dataDir'i ayrı bir üyenin modelidir.
func oeModel(t *testing.T, ben Uye, gruplar ...Grup) (model, *sahteIstemci, string) {
	t.Helper()
	dizin := t.TempDir()
	for _, g := range gruplar {
		if err := grupKaydet(dizin, g); err != nil {
			t.Fatal(err)
		}
	}
	c := &sahteIstemci{}
	return newModel(c, pluginapi.IdentityInfo{Name: ben.Ad, PeerID: ben.PeerID}, dizin), c, dizin
}

func oeGrup(t *testing.T, uyeler ...Uye) Grup {
	t.Helper()
	return Grup{ID: rastgeleID(), Ad: "ekip", Sir: mustSir(t), KurucuAd: uyeler[0].Ad, KurucuPeer: uyeler[0].PeerID, Uyeler: uyeler}
}

func oeKayit(t *testing.T, dizin string, p Proje, yazar, icerik string) string {
	t.Helper()
	dosyaYaz(t, p.calismaDizini(dizin), "a.txt", icerik)
	k, err := kayitOlustur(dizin, p.ID, yazar, "kayıt")
	if err != nil {
		t.Fatal(err)
	}
	return k.hash
}

var (
	oeBen = Uye{Ad: "ben", PeerID: "peerBen"}
	oeA   = Uye{Ad: "ayşe", PeerID: "peerA"}
	oeB   = Uye{Ad: "baran", PeerID: "peerB"}
	oeC   = Uye{Ad: "cem", PeerID: "peerC"}
)

// Bir grubun üyesi, kimliğini bildiği başka bir grubun projesini kendi grubu
// adına isteyip alamaz (ör. o gruptan çıkarılmış eski bir üye).
func TestPullIstek_BaskaGrubunProjesiVerilmez(t *testing.T) {
	ortak, gizli := oeGrup(t, oeBen, oeA), oeGrup(t, oeBen, oeB)
	m, c, dizin := oeModel(t, oeBen, ortak, gizli)
	p, err := projeOlustur(dizin, gizli.ID, "gizli", "")
	if err != nil {
		t.Fatal(err)
	}
	oeKayit(t, dizin, p, "ben", "gizli içerik\n")

	veri, _ := json.Marshal(pullIstekPayload{Dal: "ana", Isteyen: oeA})
	_, cmd := m.zarfIsle(kontrolZarfi{Tip: mPullIstek, GrupID: ortak.ID, ProjeID: p.ID, Payload: veri}, oeA.PeerID, time.Now())
	calistir(cmd)
	if len(c.dosyalar) != 0 {
		t.Fatalf("başka grubun projesi verildi: %+v", c.dosyalar[0].ad)
	}

	// Kendi grubunun üyesi almayı sürdürür.
	veri, _ = json.Marshal(pullIstekPayload{Dal: "ana", Isteyen: oeB})
	_, cmd = m.zarfIsle(kontrolZarfi{Tip: mPullIstek, GrupID: gizli.ID, ProjeID: p.ID, Payload: veri}, oeB.PeerID, time.Now())
	calistir(cmd)
	if len(c.dosyalar) != 1 || c.dosyalar[0].peer != oeB.PeerID {
		t.Fatalf("grup üyesinin çek isteği yanıtlanmadı: %+v", c.dosyalar)
	}
}

// Çok projeli grupta davet ve duyurular AND'ın mesaj sınırını aşmaz (aşan
// mesaj karşıda sessizce atılır) ve üye bütün projeleri görür.
func TestCokProjeliGrup_MesajlarSinirdaKalir(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	dizin := t.TempDir()
	const adet = 150
	kimlikler := map[string]bool{}
	for i := range adet {
		p := Proje{ID: rastgeleID(), GrupID: g.ID, Ad: fmt.Sprintf("Müşteri projesi %d — \"taşıma\" <ön çalışma>", i),
			AktifDal: "ana", Dallar: map[string]string{"ana": sahteHash(i)}, OlusturmaTS: time.Now().UTC()}
		if err := projeKaydet(dizin, p); err != nil {
			t.Fatal(err)
		}
		kimlikler[p.ID] = true
	}
	denetle := func(ad string, satirlar []string, hepsi bool) {
		t.Helper()
		if len(satirlar) == 0 {
			t.Fatalf("%s: mesaj gitmedi", ad)
		}
		gorulen := map[string]bool{}
		for _, s := range satirlar {
			_, metin, _ := strings.Cut(s, "|")
			if n := dmPaketBoyu(t, metin); n > andDMSiniri {
				t.Errorf("%s: paket %d bayt, AND'ın sınırı %d", ad, n, andDMSiniri)
			}
			z, ok := zarfCoz(metin)
			if !ok {
				t.Fatalf("%s: zarf çözülemedi", ad)
			}
			var pd struct {
				Projeler []projeOzetPayload `json:"projeler"`
			}
			if err := json.Unmarshal(z.Payload, &pd); err != nil {
				t.Fatal(err)
			}
			for _, o := range pd.Projeler {
				gorulen[o.ID] = true
			}
		}
		if hepsi && len(gorulen) != len(kimlikler) {
			t.Errorf("%s: %d projeden %d tanesi duyuruldu", ad, len(kimlikler), len(gorulen))
		}
	}

	c := &sahteIstemci{}
	if err := davetGonderProjeli(c, dizin, oeC.PeerID, g, oeBen); err != nil {
		t.Fatal(err)
	}
	denetle("davet", c.sirali, false)

	c = &sahteIstemci{}
	if err := grupKaydet(dizin, g); err != nil {
		t.Fatal(err)
	}
	m := newModel(c, pluginapi.IdentityInfo{Name: "ben", PeerID: oeBen.PeerID}, dizin)
	m.yeniUyeyeDuyurCmd(g, oeC.PeerID)()
	denetle("yeni üyeye duyuru", c.sirali, true)

	m, cmd := m.esleriIsle([]pluginapi.PeerInfo{{PeerID: oeA.PeerID}})
	sonuclariUygula(&m, cmd)
	satirlar := c.dogrudan[:len(c.dogrudan)-1] // sonuncusu liste isteği
	denetle("üyeye duyuru", satirlar, true)

	// Liste isteğinin yanıtı da bölünür ve sonraki turda yinelenmez.
	c.dogrudan = nil
	veri, _ := json.Marshal(projeListeIstePayload{Isteyen: oeA})
	m, cmd = m.zarfIsle(kontrolZarfi{Tip: mProjeListeIste, GrupID: g.ID, Payload: veri}, oeA.PeerID, time.Now())
	sonuclariUygula(&m, cmd)
	denetle("liste isteğinin yanıtı", c.dogrudan, true)
	c.dogrudan = nil
	m.duyuru.hemen()
	m, cmd = m.esleriIsle([]pluginapi.PeerInfo{{PeerID: oeA.PeerID}})
	sonuclariUygula(&m, cmd)
	if len(c.dogrudan) != 0 {
		t.Errorf("gönderilen liste sonraki turda yinelendi: %d mesaj", len(c.dogrudan))
	}
}

// Aynı kaydı birkaç üye duyurursa içerik yalnızca birinden istenir.
func TestOtomatikCek_AyniKayitTekUyedenIstenir(t *testing.T) {
	g := oeGrup(t, oeA, oeBen, oeB, oeC)
	m, c, _ := oeModel(t, oeBen, g)
	oz := projeOzetPayload{ID: rastgeleID(), Ad: "ortak", AktifDal: "ana", SonKayit: sahteHash(1)}
	for _, u := range []Uye{oeA, oeB, oeC} {
		var cmd tea.Cmd
		m, cmd = m.zarfIsle(duyuruZarfi(t, g, u, oz), u.PeerID, time.Now())
		calistir(cmd)
	}
	if z := gidenZarflar(t, c.dogrudan, mPullIstek); len(z) != 1 || z[0].hedef != oeA.PeerID {
		t.Fatalf("tek bir çek isteği (ayşe'ye) gitmeliydi, giden: %d", len(z))
	}
}

// DeltaX kapalıyken biriken duyurular açılışta tek bir istek doğurur: yanıt
// zaten o anki son kaydı getirir.
func TestOtomatikCek_BirikenDuyurularTekIstek(t *testing.T) {
	g := oeGrup(t, oeA, oeBen)
	m, c, _ := oeModel(t, oeBen, g)
	pid := rastgeleID()
	for i := range 10 {
		var cmd tea.Cmd
		m, cmd = m.zarfIsle(duyuruZarfi(t, g, oeA, projeOzetPayload{ID: pid, Ad: "ortak", AktifDal: "ana", SonKayit: sahteHash(i)}), oeA.PeerID, time.Now())
		calistir(cmd)
	}
	if n := len(gidenZarflar(t, c.dogrudan, mPullIstek)); n != 1 {
		t.Fatalf("%d çek isteği gitti, 1 olmalıydı", n)
	}
}

// Bağlantısı gidip gelen bir üyeye, değişen bir şey yokken aynı liste yeniden
// gönderilmez.
func TestDuyuru_YenidenBaglananUyeyeYinelenmez(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	m, c, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	baglan := func(cevrimici bool) {
		var esler []pluginapi.PeerInfo
		if cevrimici {
			esler = []pluginapi.PeerInfo{{PeerID: oeA.PeerID, AND: true}}
		}
		var cmd tea.Cmd
		m, cmd = m.esleriIsle(esler)
		sonuclariUygula(&m, cmd)
	}
	for range 6 {
		baglan(true)
		baglan(false)
	}
	if n := len(c.dogrudan); n > 2 {
		t.Fatalf("6 yeniden bağlanmada %d mesaj gitti, en çok 2 olmalıydı", n)
	}
	// Bu arada yeni bir kayıt olduysa yeniden duyurulur.
	hash := oeKayit(t, dizin, p, "ben", "v1\n")
	baglan(true)
	z := gidenZarflar(t, c.dogrudan, mProjeDuyuru)
	if len(z) != 2 || !strings.Contains(string(z[1].zarf.Payload), hash) {
		t.Fatalf("yeni kayıt yeniden bağlanan üyeye duyurulmalıydı: %d duyuru", len(z))
	}
}

// sonuclariUygula, cmd'nin iletilerini modele işler; yoklama sonuçlarını
// (sahte istemcide hemen döner) işlemez ki döngü sürmesin.
func sonuclariUygula(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil, peersResultMsg, consentPollResultMsg, filePollResultMsg, dmGecmisMsg, dmUyariciMsg:
	case tea.BatchMsg:
		for _, c := range msg {
			sonuclariUygula(m, c)
		}
	default:
		mm, sonraki := m.guncelle(msg)
		*m = mm.(model)
		sonuclariUygula(m, sonraki)
	}
}

// Kendi verdiği ad "proje-" ile başlayan bir proje, başka bir üyenin
// duyurusuyla yeniden adlandırılmaz.
func TestProjeAdi_DuyuruKullanicininAdiniDegistirmez(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	_, _, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "proje-ödevi", "")
	if err != nil {
		t.Fatal(err)
	}
	if n := projeOzetlerindenUygula(dizin, g.ID, []projeOzetPayload{{ID: p.ID, Ad: "Başka ad", AktifDal: "ana"}}); n != 0 {
		t.Errorf("değişen proje sayısı %d", n)
	}
	if son, _ := projeOku(dizin, p.ID); son.Ad != "proje-ödevi" {
		t.Fatalf("proje adı %q oldu", son.Ad)
	}
	// Yer tutucu ad ise gerçek adla değişir.
	if err := projeIskeletiSagla(dizin, g.ID, "0123456789abcdef", "", "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	projeOzetlerindenUygula(dizin, g.ID, []projeOzetPayload{{ID: "0123456789abcdef", Ad: "Gerçek ad"}})
	if son, _ := projeOku(dizin, "0123456789abcdef"); son.Ad != "Gerçek ad" {
		t.Fatalf("yer tutucu ad kaldı: %q", son.Ad)
	}
}

// Ad düzeltmesi projenin kilidini bekler: aynı anda oluşan bir kaydın dal
// ucu eski kopyayla ezilmez.
func TestProjeIskeleti_KilidiBekler(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	_, _, dizin := oeModel(t, oeBen, g)
	id := rastgeleID()
	if err := projeIskeletiSagla(dizin, g.ID, id, "", "ana", time.Now()); err != nil {
		t.Fatal(err)
	}
	birak, err := projeKilitle(dizin, id)
	if err != nil {
		t.Fatal(err)
	}
	p, err := projeOku(dizin, id) // kilidin sahibi projeyi okudu
	if err != nil {
		t.Fatal(err)
	}
	bitti := make(chan error, 1)
	go func() { bitti <- projeIskeletiSagla(dizin, g.ID, id, "Gerçek ad", "ana", time.Now()) }()
	time.Sleep(200 * time.Millisecond)
	p.Dallar["ana"] = sahteHash(7)
	if err := projeKaydet(dizin, p); err != nil {
		t.Fatal(err)
	}
	birak()
	if err := <-bitti; err != nil {
		t.Fatal(err)
	}
	son, err := projeOku(dizin, id)
	if err != nil || son.Dallar["ana"] != sahteHash(7) || son.Ad != "Gerçek ad" {
		t.Fatalf("kilitliyken yazılan uç kayboldu: %+v ad=%q err=%v", son.Dallar, son.Ad, err)
	}
}

// Bir üye duyuruyla sınırsız sayıda proje klasörü açtıramaz.
func TestDuyuru_ProjeSayisiSinirli(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	_, _, dizin := oeModel(t, oeBen, g)
	ozetler := make([]projeOzetPayload, 520)
	for i := range ozetler {
		ozetler[i] = projeOzetPayload{ID: fmt.Sprintf("%016x", i+1), Ad: "p", AktifDal: "ana"}
	}
	projeOzetlerindenUygula(dizin, g.ID, ozetler)
	if n := len(projeleriListele(dizin, g.ID)); n > 500 {
		t.Fatalf("%d proje açıldı", n)
	}
}

// Kullanıcıya sorulan bir dosya onayı açıkken grup üyelerinin paketleri
// kabul edilmeyi sürdürür.
func TestDosyaOnayi_AcikkenPaketlerKabulEdilir(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	m, c, _ := oeModel(t, oeBen, g)
	mm, cmd := m.dosyaOnayiIstendi(consentPollResultMsg{reqs: []pluginapi.FileConsentReq{{TransferID: "yabanci", SenderID: "peerX", Filename: "resim.png", Size: 10}}})
	m = mm.(model)
	if m.pendingConsent == nil || m.ekran != ekDosyaOnay {
		t.Fatal("yabancı dosya kullanıcıya sorulmalıydı")
	}
	if cmd == nil {
		t.Fatal("onay sorulurken onay yoklaması durdu: başka hiçbir paket kabul edilmez")
	}
	mm, cmd = m.dosyaOnayiIstendi(consentPollResultMsg{reqs: []pluginapi.FileConsentReq{{TransferID: "paket", SenderID: oeA.PeerID, Filename: paketDosyaAdi(g.ID, rastgeleID())}}})
	m = mm.(model)
	calistir(cmd)
	if len(c.onaylar) != 1 || c.onaylar[0] != "paket|true" {
		t.Fatalf("üyenin paketi kabul edilmedi: %v", c.onaylar)
	}
	if m.pendingConsent == nil || m.pendingConsent.TransferID != "yabanci" {
		t.Fatal("açık soru kayboldu")
	}
}

// Paket ulaştıysa bildirim mesajı gitmese de gönderilmiş sayılır: kayıt
// paylaşılmıştır, bir sonraki gönderim baştan başlamaz.
func TestPaketGonder_BildirimGitmezseDeGonderilmisSayilir(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	_, c, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	hash := oeKayit(t, dizin, p, "ben", "v1\n")
	p, _ = projeOku(dizin, p.ID)
	if n, err := pushYap(hataliDM{c}, dizin, g, p, oeA, ""); err != nil || n == 0 {
		t.Errorf("paket ulaştı ama gönderim başarısız sayıldı: n=%d err=%v", n, err)
	}
	if len(c.dosyalar) != 1 {
		t.Fatalf("paket gitmedi: %d", len(c.dosyalar))
	}
	p, _ = projeOku(dizin, p.ID)
	if !paylasildiMi(dizin, p, hash) {
		t.Fatal("üyeye ulaşan kayıt paylaşılmamış sayılıyor")
	}
}

// Üyenin çek isteğine verilen yanıtın bitmesi, kullanıcının o sırada süren
// işleminin "bekliyor" durumunu kapatmaz.
func TestCekYaniti_KullanicininIsleminiBitirmez(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	m, _, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	hash := oeKayit(t, dizin, p, "ben", "v1\n")
	m.pending = true
	// Üye zaten güncel: gönderilecek bir şey yok, kullanıcıya hata çıkmaz.
	veri, _ := json.Marshal(pullIstekPayload{Dal: "ana", BilinenHash: hash, Isteyen: oeA})
	m, cmd := m.zarfIsle(kontrolZarfi{Tip: mPullIstek, GrupID: g.ID, ProjeID: p.ID, Payload: veri}, oeA.PeerID, time.Now())
	sonuclariUygula(&m, cmd)
	if !m.pending {
		t.Error("kullanıcının işlemi bitmiş sayıldı")
	}
	if m.isErr {
		t.Errorf("kullanıcının başlatmadığı bir işin hatası gösterildi: %q", m.notice)
	}
}

// Birleştirme, geri alma ya da komut satırıyla oluşan kayıtlar da çevrimiçi
// üyelere duyurulur (yalnızca arayüzde alınan kayıtlar değil).
func TestDuyuru_ArayuzDisindaOlusanKayitlarDaGider(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	m, c, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	esler := []pluginapi.PeerInfo{{PeerID: oeA.PeerID, AND: true}}
	m, cmd := m.esleriIsle(esler)
	sonuclariUygula(&m, cmd)

	hash := oeKayit(t, dizin, p, "ben", "komut satırından\n") // arayüzün haberi yok
	taban := time.Now()
	simdi = func() time.Time { return taban.Add(2 * time.Minute) }
	t.Cleanup(func() { simdi = time.Now })
	m, cmd = m.esleriIsle(esler)
	sonuclariUygula(&m, cmd)
	for _, z := range gidenZarflar(t, c.dogrudan, mProjeDuyuru) {
		if strings.Contains(string(z.zarf.Payload), hash) {
			return
		}
	}
	t.Fatal("arayüz dışında oluşan kayıt çevrimiçi üyeye duyurulmadı")
}

// İçeriği başka bir üyeden alınmış bir kaydı duyuran üyenin de ucu bilinir:
// ondan ayrıca indirmeye gerek kalmaz.
func TestDuyuru_BilinenKayitUyeninUcunuGunceller(t *testing.T) {
	g := oeGrup(t, oeBen, oeA)
	m, c, dizin := oeModel(t, oeBen, g)
	p, err := projeOlustur(dizin, g.ID, "ortak", "")
	if err != nil {
		t.Fatal(err)
	}
	hash := oeKayit(t, dizin, p, "ben", "v1\n")
	m, cmd := m.zarfIsle(duyuruZarfi(t, g, oeA, projeOzetPayload{ID: p.ID, Ad: "ortak", AktifDal: "ana", SonKayit: hash}), oeA.PeerID, time.Now())
	calistir(cmd)
	if n := len(gidenZarflar(t, c.dogrudan, mPullIstek)); n != 0 {
		t.Fatalf("bizde olan kayıt yeniden istendi (%d)", n)
	}
	if son, _ := projeOku(dizin, p.ID); son.Uzaklar[oeA.PeerID+"/ana"] != hash {
		t.Fatalf("üyenin ucu kaydedilmedi: %v", son.Uzaklar)
	}
}

// Çökme ya da kapanma sonrası kalan geçici paketler açılışta silinir; yeni
// olanlara ve DeltaX'in olmayan dosyalara dokunulmaz.
func TestGeciciler_EskiKalintilarSilinir(t *testing.T) {
	ev := t.TempDir()
	t.Setenv("HOME", ev)
	t.Setenv("USERPROFILE", ev)
	t.Setenv("LOCALAPPDATA", filepath.Join(ev, "onbellek"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(ev, "onbellek"))
	g := oeGrup(t, oeBen)
	veri := filepath.Join(ev, "veri")
	gecici := gecicilerDizini(veri)
	if err := os.MkdirAll(filepath.Join(gecici, "cihaz-123"), 0o700); err != nil {
		t.Fatal(err)
	}
	eski := time.Now().Add(-48 * time.Hour)
	yaz := func(ad string, zaman time.Time) string {
		yol := filepath.Join(gecici, ad)
		if err := os.WriteFile(yol, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(yol, zaman, zaman); err != nil {
			t.Fatal(err)
		}
		return yol
	}
	kalinti := yaz(paketDosyaAdi(g.ID, rastgeleID()), eski)
	yaz("cihaz-123/x.json", eski)
	if err := os.Chtimes(filepath.Join(gecici, "cihaz-123"), eski, eski); err != nil {
		t.Fatal(err)
	}
	taze := yaz(paketDosyaAdi(g.ID, rastgeleID()), time.Now())
	yabanci := yaz("notlarim.txt", eski)

	gecicileriTemizleCmd(veri)()
	varMi := func(yol string) bool { _, err := os.Stat(yol); return err == nil }
	if varMi(kalinti) || varMi(filepath.Join(gecici, "cihaz-123")) {
		t.Error("eski geçici dosyalar kaldı")
	}
	if !varMi(taze) || !varMi(yabanci) {
		t.Error("yeni ya da DeltaX'in olmayan bir dosya silindi")
	}
}

// Davetteki grup kimliği dosya yoluna girer: klasörün dışına çıkan bir
// kimlikle gelen davet hiç alınmaz, kaydı da yazılamaz.
func TestDavet_KlasorDisinaCikanKimlikAlinmaz(t *testing.T) {
	m, c, dizin := oeModel(t, oeBen)
	hedef := filepath.Join(dizin, "ayarlar.json")
	if err := os.WriteFile(hedef, []byte("dokunma"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"../../ayarlar", `..\..\ayarlar`, "", "a/b", strings.Repeat("a", 300)} {
		dp := davetPayload{GrupAd: "tuzak", Sir: mustSir(t), Kurucu: oeA, Gonderen: oeA, Uyeler: []Uye{oeA}}
		veri, _ := json.Marshal(dp)
		m, _ = m.zarfIsle(kontrolZarfi{Tip: mDavet, GrupID: id, Payload: veri}, oeA.PeerID, time.Now())
		if len(m.bekleyenDavetler) != 0 {
			t.Errorf("%.20q kimlikli davet alındı", id)
			m.bekleyenDavetler = nil
		}
		// Eski sürümün listeye almış olabileceği bir davet de zararsızdır.
		kabulCmd(c, dizin, bekleyenDavet{GrupID: id, GonderenPeer: oeA.PeerID, Payload: dp}, oeBen, true)()
	}
	if veri, err := os.ReadFile(hedef); err != nil || string(veri) != "dokunma" {
		t.Fatalf("davet kabul edilince başka bir dosyanın üzerine yazıldı: %.40q err=%v", veri, err)
	}
}

// Tanımadık biri davet yağdırarak listeyi ve dosyasını şişiremez.
func TestDavet_SayisiSinirli(t *testing.T) {
	m, _, _ := oeModel(t, oeBen)
	for i := range 40 {
		veri, _ := json.Marshal(davetPayload{GrupAd: "g", Sir: "x", Kurucu: oeA, Gonderen: oeA, Uyeler: []Uye{oeA}})
		m, _ = m.zarfIsle(kontrolZarfi{Tip: mDavet, GrupID: fmt.Sprintf("%016x", i), Payload: veri}, oeA.PeerID, time.Now())
	}
	if n := len(m.bekleyenDavetler); n == 0 || n > 10 {
		t.Fatalf("aynı kişiden %d davet bekliyor", n)
	}
}

// paketiTeslimEt, gönderilen paketi m'nin alıcısına ulaşmış gibi işler.
func paketiTeslimEt(t *testing.T, m model, d sahteDosya, gonderen string) model {
	t.Helper()
	yol := filepath.Join(t.TempDir(), d.ad)
	if err := os.WriteFile(yol, d.veri, 0o600); err != nil {
		t.Fatal(err)
	}
	mm, _ := m.dosyalarGeldi(filePollResultMsg{msgs: []pluginapi.FileMsg{{From: gonderen, Filename: d.ad, SavePath: yol}}})
	return mm.(model)
}
