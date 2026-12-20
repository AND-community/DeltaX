package eklenti

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/pluginapi"
)

func TestPaketGonderenGuvenilirMiBelirliGrubaGoreKontrolEder(t *testing.T) {
	dataDir := t.TempDir()

	uyeA := Uye{Ad: "uyeA", PeerID: "peerA"}
	uyeB := Uye{Ad: "uyeB", PeerID: "peerB"}

	grupIcinde := Grup{ID: rastgeleID(), Ad: "İçinde Olduğu Grup", Sir: mustSir(t), Uyeler: []Uye{uyeA}}
	grupDisinda := Grup{ID: rastgeleID(), Ad: "Üyesi Olmadığı Grup", Sir: mustSir(t), Uyeler: []Uye{uyeB}}
	if err := grupKaydet(dataDir, grupIcinde); err != nil {
		t.Fatal(err)
	}
	if err := grupKaydet(dataDir, grupDisinda); err != nil {
		t.Fatal(err)
	}

	dosyaKendiGrubu := paketDosyaAdi(grupIcinde.ID, rastgeleID())
	if !paketGonderenGuvenilirMi(dataDir, dosyaKendiGrubu, "peerA") {
		t.Fatal("peerA kendi grubunun paketi için güvenilir sayılmalıydı")
	}

	// peerA, grup1'in üyesi ama grup2'nin değil — grup2 adına gelen bir
	// paket için otomatik onaylanmamalı, üyesi olduğu HERHANGİ bir grup
	// yeterli sayılmamalı.
	dosyaBaskaGrup := paketDosyaAdi(grupDisinda.ID, rastgeleID())
	if paketGonderenGuvenilirMi(dataDir, dosyaBaskaGrup, "peerA") {
		t.Fatal("peerA, üyesi olmadığı grup2 adına gelen paket için güvenilir sayılmamalıydı")
	}

	if paketGonderenGuvenilirMi(dataDir, "ilgisiz-dosya.pack", "peerA") {
		t.Fatal("proje ağı biçimine uymayan dosya adı güvenilir sayılmamalıydı")
	}
}

func mustSir(t *testing.T) string {
	t.Helper()
	s, err := sirUret()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDavetProjeliVePushPaketProjeAdi(t *testing.T) {
	kurucuDir := t.TempDir()
	davetliDir := t.TempDir()
	kurucu := Uye{Ad: "kurucu", PeerID: "peerKurucu"}
	davetli := Uye{Ad: "davetli", PeerID: "peerDavetli"}
	sir := mustSir(t)
	g := Grup{ID: "0123456789abcdef", Ad: "Ekip", Sir: sir, KurucuAd: kurucu.Ad, KurucuPeer: kurucu.PeerID,
		Uyeler: []Uye{kurucu, davetli}}
	if err := grupKaydet(kurucuDir, g); err != nil {
		t.Fatal(err)
	}
	if err := grupKaydet(davetliDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(kurucuDir, g.ID, "Canlı Depo", "")
	if err != nil {
		t.Fatal(err)
	}

	// 1. davetPayloadProjeli gruptaki projeyi taşır; projeOzetlerindenUygula iskelet kurar.
	dp := davetPayloadProjeli(kurucuDir, g, kurucu)
	if len(dp.Projeler) != 1 || dp.Projeler[0].ID != p.ID || dp.Projeler[0].Ad != "Canlı Depo" {
		t.Fatalf("davet payload projeleri = %+v", dp.Projeler)
	}
	if degisen := projeOzetlerindenUygula(davetliDir, g.ID, dp.Projeler); degisen != 1 {
		t.Fatalf("degisen = %d, beklenen 1", degisen)
	}
	okunan, err := projeOku(davetliDir, p.ID)
	if err != nil || okunan.Ad != "Canlı Depo" {
		t.Fatalf("iskeket proje = %+v err=%v", okunan, err)
	}

	// 2. Yeni proje mProjeDuyuru ile alıcıya gider ve yer tutucu adı varsa yükseltilir.
	p2, err := projeOlustur(kurucuDir, g.ID, "İkinci Proje", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = projeIskeletiSagla(davetliDir, g.ID, p2.ID, "", "ana", time.Now().UTC())
	cKurucu := &sahteIstemci{}
	if errs := projeDuyuruGonder(cKurucu, g, p2, kurucu); len(errs) != 0 || len(cKurucu.sirali) != 1 {
		t.Fatalf("proje duyurusu gönderilemedi: errs=%v sent=%d", errs, len(cKurucu.sirali))
	}
	_, metin, _ := strings.Cut(cKurucu.sirali[0], "|")
	z, ok := zarfCoz(metin)
	if !ok || z.Tip != mProjeDuyuru {
		t.Fatalf("zarf çözülemedi: ok=%v tip=%v", ok, z.Tip)
	}
	mDavetli := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: davetli.Ad, PeerID: davetli.PeerID}, davetliDir)
	mDavetli.gruplar = gruplariListele(davetliDir)
	mDavetli, _ = mDavetli.zarfIsle(z, kurucu.PeerID, time.Now().UTC())
	okunan2, err := projeOku(davetliDir, p2.ID)
	if err != nil || okunan2.Ad != "İkinci Proje" {
		t.Fatalf("proje duyurusu adı güncellemedi: %+v err=%v", okunan2, err)
	}

	// 3. Hiç özet almadan doğrudan pushPaketiIsle ile gelen ilk pakette ProjeAd kullanılır.
	p3, err := projeOlustur(kurucuDir, g.ID, "Üçüncü Depo", "")
	if err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, p3.calismaDizini(kurucuDir), "oku.txt", "selam\n")
	head, err := kayitOlustur(kurucuDir, p3.ID, kurucu.Ad, "ilk")
	if err != nil {
		t.Fatal(err)
	}
	p3, err = projeOku(kurucuDir, p3.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = head
	paket, _, err := paketOlustur(kurucuDir, p3.ID, paketManifest{ProjeAd: p3.Ad, Dal: "ana", HeadHash: head.hash}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sifreli, err := sirliSifrele(g.Sir, paket)
	if err != nil {
		t.Fatal(err)
	}
	paketYol := filepath.Join(t.TempDir(), paketDosyaAdi(g.ID, p3.ID))
	if err := os.WriteFile(paketYol, sifreli, 0o600); err != nil {
		t.Fatal(err)
	}
	_, projeID, alinanMan, _, err := pushPaketiIsle(davetliDir, paketYol, kurucu.PeerID)
	if err != nil || projeID != p3.ID || alinanMan.ProjeAd != "Üçüncü Depo" {
		t.Fatalf("pushPaketiIsle = id:%q man:%+v err:%v", projeID, alinanMan, err)
	}
	okunan3, err := projeOku(davetliDir, p3.ID)
	if err != nil || okunan3.Ad != "Üçüncü Depo" {
		t.Fatalf("pushPaketiIsle proje adını yazmadı: %+v err=%v", okunan3, err)
	}
}

// zarfCoz yardımcısı yoksa raw json dönüşü engellemek için kontrol.
var _ = json.Marshal

func TestCevrimiciUyeGelinceProjeDuyurulurVeCekilir(t *testing.T) {
	kurucuDir := t.TempDir()
	uyeDir := t.TempDir()
	kurucu := Uye{Ad: "Lucian", PeerID: "peerLucian"}
	uye := Uye{Ad: "test", PeerID: "peerTest"}
	sir := mustSir(t)
	g := Grup{ID: "0123456789abcdef", Ad: "deneme", Sir: sir, KurucuAd: kurucu.Ad, KurucuPeer: kurucu.PeerID,
		Uyeler: []Uye{kurucu, uye}}
	if err := grupKaydet(kurucuDir, g); err != nil {
		t.Fatal(err)
	}
	if err := grupKaydet(uyeDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(kurucuDir, g.ID, "web proje", "")
	if err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, p.calismaDizini(kurucuDir), "index.html", "<h1>merhaba</h1>\n")
	head, err := kayitOlustur(kurucuDir, p.ID, kurucu.Ad, "nav")
	if err != nil {
		t.Fatal(err)
	}
	p, err = projeOku(kurucuDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Üye çevrimiçi olunca kurucu hem mProjeDuyuru (SonKayit'lı) hem mProjeListeIste yollar.
	cKurucu := &sahteIstemci{}
	mKurucu := newModel(cKurucu, pluginapi.IdentityInfo{Name: kurucu.Ad, PeerID: kurucu.PeerID}, kurucuDir)
	mm, cmd := mKurucu.eslerGeldi(peersResultMsg{peers: []pluginapi.PeerInfo{{PeerID: uye.PeerID, AND: true}}})
	mKurucu = mm.(model)
	calistir(cmd)
	var duyuruZarf, listeIstekZarf kontrolZarfi
	var duyuruBulundu, istekBulundu bool
	for _, s := range cKurucu.dogrudan {
		_, metin, _ := strings.Cut(s, "|")
		z, ok := zarfCoz(metin)
		if !ok {
			continue
		}
		switch z.Tip {
		case mProjeDuyuru:
			duyuruZarf, duyuruBulundu = z, true
		case mProjeListeIste:
			listeIstekZarf, istekBulundu = z, true
		}
	}
	if !duyuruBulundu || !istekBulundu {
		t.Fatalf("çevrimiçi olunca duyuru (%v) ve liste isteği (%v) gitmeliydi: %v", duyuruBulundu, istekBulundu, cKurucu.dogrudan)
	}

	// 2. mProjeListeIste alan kurucu mProjeDuyuru ile yanıt verir.
	cYanit := &sahteIstemci{}
	mKurucu.client = cYanit
	reqPayload, _ := json.Marshal(projeListeIstePayload{Isteyen: uye})
	reqZarf := kontrolZarfi{Tip: mProjeListeIste, GrupID: g.ID, Payload: reqPayload}
	_, yCmd := mKurucu.zarfIsle(reqZarf, uye.PeerID, time.Now().UTC())
	calistir(yCmd)
	if len(cYanit.dogrudan) != 1 {
		t.Fatalf("mProjeListeIste yanıtı gitmedi: %v", cYanit.dogrudan)
	}
	_, yanitMetin, _ := strings.Cut(cYanit.dogrudan[0], "|")
	yanitZarf, ok := zarfCoz(yanitMetin)
	if !ok || yanitZarf.Tip != mProjeDuyuru {
		t.Fatalf("yanıt mProjeDuyuru olmalıydı: %+v ok=%v", yanitZarf, ok)
	}
	_ = listeIstekZarf

	// 3. Projesi olmayan üye mProjeDuyuru alınca iskeleti kurar ve otomatik mPullIstek yollar.
	cUye := &sahteIstemci{}
	mUye := newModel(cUye, pluginapi.IdentityInfo{Name: uye.Ad, PeerID: uye.PeerID}, uyeDir)
	mUye, pCmd := mUye.zarfIsle(duyuruZarf, kurucu.PeerID, time.Now().UTC())
	calistir(pCmd)
	uyeProje, err := projeOku(uyeDir, p.ID)
	if err != nil || uyeProje.Ad != "web proje" || uyeProje.Dallar["ana"] != "" {
		t.Fatalf("üye proje iskeleti beklenenden farklı: %+v err=%v", uyeProje, err)
	}
	var cekIstegiBulundu bool
	for _, s := range cUye.dogrudan {
		_, metin, _ := strings.Cut(s, "|")
		if z, ok := zarfCoz(metin); ok && z.Tip == mPullIstek && z.ProjeID == p.ID {
			cekIstegiBulundu = true
		}
	}
	if !cekIstegiBulundu {
		t.Fatalf("mProjeDuyuru sonrası otomatik mPullIstek gitmeliydi: %v", cUye.dogrudan)
	}

	// 4. Boş proje için ilk .pack gelince dosyalarGeldi ana dalı otomatik ileri sarar ve dosyayı çıkarır.
	paket, _, err := paketOlustur(kurucuDir, p.ID, paketManifest{ProjeAd: p.Ad, Dal: "ana", HeadHash: head.hash}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sifreli, err := sirliSifrele(g.Sir, paket)
	if err != nil {
		t.Fatal(err)
	}
	paketYol := filepath.Join(t.TempDir(), paketDosyaAdi(g.ID, p.ID))
	if err := os.WriteFile(paketYol, sifreli, 0o600); err != nil {
		t.Fatal(err)
	}
	mm2, _ := mUye.dosyalarGeldi(filePollResultMsg{msgs: []pluginapi.FileMsg{{
		From: kurucu.PeerID, Filename: filepath.Base(paketYol), SavePath: paketYol,
	}}})
	mUye = mm2.(model)
	sonProje, err := projeOku(uyeDir, p.ID)
	if err != nil || sonProje.Dallar["ana"] != head.hash {
		t.Fatalf("ilk paket sonrası ana dal ileri sarılmalıydı: %+v err=%v (beklenen %s)", sonProje.Dallar, err, head.hash)
	}
	icerik, err := os.ReadFile(filepath.Join(sonProje.calismaDizini(uyeDir), "index.html"))
	if err != nil || string(icerik) != "<h1>merhaba</h1>\n" {
		t.Fatalf("çalışma klasörüne dosya çıkarılmalıydı: %q err=%v", icerik, err)
	}
}

type testGeciciKimlik struct{}

func (testGeciciKimlik) Name() string                      { return "test" }
func (testGeciciKimlik) PubKeyHex() string                 { return "00" }
func (testGeciciKimlik) PeerIDStr() string                 { return "12D3KooWSelf" }
func (testGeciciKimlik) IsFounder() bool                   { return false }
func (testGeciciKimlik) IsModerator() bool                 { return false }
func (testGeciciKimlik) ConnectedPeers() []pluginapi.PeerInfo { return nil }

type testGeciciDosya struct {
	gonderilen []string
}

func (d *testGeciciDosya) SendFile(_ context.Context, _, _, localPath string) error {
	d.gonderilen = append(d.gonderilen, localPath)
	return nil
}
func (d *testGeciciDosya) Subscribe() chan pluginapi.FileMsg                        { return make(chan pluginapi.FileMsg) }
func (d *testGeciciDosya) Unsubscribe(chan pluginapi.FileMsg)                       {}
func (d *testGeciciDosya) SubscribeConsent() chan pluginapi.FileConsentReq          { return make(chan pluginapi.FileConsentReq) }
func (d *testGeciciDosya) UnsubscribeConsent(chan pluginapi.FileConsentReq)         {}
func (d *testGeciciDosya) RespondConsent(string, bool)                              {}

func TestGecicilerDizini_PluginAPISendFileIzinVerir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("XDG_CACHE_HOME", "")

	dataDir := filepath.Join(home, "AppData", "Roaming", "AND")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}

	dosyaArkaUc := &testGeciciDosya{}
	srv := pluginapi.NewServer(&testGeciciKimlik{}, nil, nil, nil, dosyaArkaUc, nil, nil, dataDir, nil)
	srv.HariciKapat()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addr, token, err := srv.Start(ctx)
	if err != nil {
		t.Fatalf("sunucu başlatılamadı: %v", err)
	}
	client := pluginapi.NewClient(addr, token)

	// Eski konum (AND_DATA_DIR içi) gerçek sunucu tarafından reddedilmeli.
	eskiYol := filepath.Join(dataDir, "DeltaX", "gecici", "eski.pack")
	if err := os.MkdirAll(filepath.Dir(eskiYol), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(eskiYol, []byte("eski"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := client.SendFile("12D3KooWTest", eskiYol); err == nil {
		t.Fatal("AND_DATA_DIR içindeki dosya SendFile tarafından reddedilmeliydi")
	}

	// Yeni gecicilerDizini kullanıcı ana dizini içinde ve dataDir dışında olmalı,
	// gerçek SendFile isteği başarılı dönmeli.
	gecici := gecicilerDizini(dataDir)
	if !yolIcinde(gecici, home) || yolIcinde(gecici, dataDir) {
		t.Fatalf("gecicilerDizini geçersiz konum döndürdü: %q (home=%q dataDir=%q)", gecici, home, dataDir)
	}
	if err := os.MkdirAll(gecici, 0o700); err != nil {
		t.Fatal(err)
	}
	yol := filepath.Join(gecici, "test.pack")
	if err := os.WriteFile(yol, []byte("paket"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := client.SendFile("12D3KooWTest", yol); err != nil {
		t.Fatalf("gecicilerDizini içindeki dosya gönderilemedi: %v", err)
	}
	if len(dosyaArkaUc.gonderilen) != 1 || dosyaArkaUc.gonderilen[0] != yol {
		t.Fatalf("beklenen gönderim %q, alınan %v", yol, dosyaArkaUc.gonderilen)
	}

	// Önbellek dizini home dışında olsa bile home içine düşmeli ve SendFile geçmeli.
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	gecici2 := gecicilerDizini(dataDir)
	if !yolIcinde(gecici2, home) || yolIcinde(gecici2, dataDir) {
		t.Fatalf("home dışı önbellek sonrası gecicilerDizini geçersiz: %q (home=%q dataDir=%q)", gecici2, home, dataDir)
	}
	if err := os.MkdirAll(gecici2, 0o700); err != nil {
		t.Fatal(err)
	}
	yol2 := filepath.Join(gecici2, "test2.pack")
	if err := os.WriteFile(yol2, []byte("paket2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := client.SendFile("12D3KooWTest", yol2); err != nil {
		t.Fatalf("yedek gecicilerDizini içindeki dosya gönderilemedi: %v", err)
	}
}

func TestPushBildir_ZatenAlinanKayittaEskiMesajYazmaz(t *testing.T) {
	dataDir := t.TempDir()
	ben := Uye{Ad: "ben", PeerID: "peerBen"}
	uye := Uye{Ad: "uye", PeerID: "peerUye"}
	g := Grup{ID: rastgeleID(), Ad: "Grup", Sir: mustSir(t), KurucuAd: ben.Ad, KurucuPeer: ben.PeerID, Uyeler: []Uye{ben, uye}}
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(dataDir, g.ID, "proje", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.calismaDizini(dataDir), "a.txt"), []byte("merhaba"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := kayitOlustur(dataDir, p.ID, ben.Ad, "ilk")
	if err != nil {
		t.Fatal(err)
	}

	m := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: ben.Ad, PeerID: ben.PeerID}, dataDir)
	m.notice = "onceki"
	bp, err := json.Marshal(pushBildirPayload{Dal: "ana", HeadHash: c.hash, NesneSayisi: 3})
	if err != nil {
		t.Fatal(err)
	}
	m, _ = m.zarfIsle(kontrolZarfi{Tip: mPushBildir, GrupID: g.ID, ProjeID: p.ID, Payload: bp}, uye.PeerID, time.Now())
	if strings.Contains(m.notice, "Bir üye değişiklik gönderiyor") {
		t.Fatalf("zaten alınan kayıt için eski gönderim bildirimi yazılmamalıydı: %q", m.notice)
	}
	if m.notice != "onceki" {
		t.Fatalf("beklenen notice='onceki', alınan=%q", m.notice)
	}

	// Bilinmeyen bir kayıt hash'i gelince bildirim normal şekilde gösterilmeli.
	bilinmeyenHash := strings.Repeat("a", 64)
	bp2, _ := json.Marshal(pushBildirPayload{Dal: "ana", HeadHash: bilinmeyenHash, NesneSayisi: 3})
	m, _ = m.zarfIsle(kontrolZarfi{Tip: mPushBildir, GrupID: g.ID, ProjeID: p.ID, Payload: bp2}, uye.PeerID, time.Now())
	if !strings.Contains(m.notice, "Bir üye değişiklik gönderiyor") {
		t.Fatalf("eksik kayıt için gönderim bildirimi gösterilmeliydi: %q", m.notice)
	}
}

func TestDMUyarici_AnlikGecmisTetikler(t *testing.T) {
	c := &sahteIstemci{}
	m := newModel(c, pluginapi.IdentityInfo{Name: "ben", PeerID: "peerBen"}, t.TempDir())
	m.imlec = dmImleci{ID: "m1", Zaman: time.Now().UTC()}

	mm, cmd := m.dmUyariciGeldi(dmUyariciMsg{msgs: []pluginapi.DMMsg{{Text: "x"}}})
	if cmd == nil {
		t.Fatal("dmUyariciGeldi bir komut döndürmeliydi")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("BatchMsg bekleniyordu, alınan: %T", cmd())
	}
	var anlikMsg *dmGecmisMsg
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if gm, ok := sub().(dmGecmisMsg); ok {
			gmCopy := gm
			anlikMsg = &gmCopy
			break
		}
	}
	if anlikMsg == nil || !anlikMsg.anlik {
		t.Fatalf("anlik=true olan dmGecmisMsg üretilmeliydi: %+v", anlikMsg)
	}
	// anlik geçmiş yanıtı yeni bir zamanlayıcı başlatmamalı.
	_, nextCmd := mm.(model).dmGecmisiGeldi(*anlikMsg)
	if nextCmd != nil {
		t.Fatalf("anlik dmGecmisMsg yeni bir zamanlayıcı başlatmamalıydı, dönen: %T", nextCmd())
	}
}

func TestOtomatikGuncelleme_YeniKayitCekilirVeIleriSarilir(t *testing.T) {
	kurucuDir := t.TempDir()
	uyeDir := t.TempDir()
	kurucu := Uye{Ad: "kurucu", PeerID: "peerKurucu"}
	uye := Uye{Ad: "uye", PeerID: "peerUye"}
	g := Grup{ID: rastgeleID(), Ad: "deneme", Sir: mustSir(t), KurucuAd: kurucu.Ad, KurucuPeer: kurucu.PeerID, Uyeler: []Uye{kurucu, uye}}
	if err := grupKaydet(kurucuDir, g); err != nil {
		t.Fatal(err)
	}
	if err := grupKaydet(uyeDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(kurucuDir, g.ID, "web proje", "")
	if err != nil {
		t.Fatal(err)
	}
	dosyaYaz(t, p.calismaDizini(kurucuDir), "index.html", "v1\n")
	c1, err := kayitOlustur(kurucuDir, p.ID, kurucu.Ad, "ilk")
	if err != nil {
		t.Fatal(err)
	}
	p, err = projeOku(kurucuDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}

	cKurucu := &sahteIstemci{}
	cUye := &sahteIstemci{}
	mKurucu := newModel(cKurucu, pluginapi.IdentityInfo{Name: kurucu.Ad, PeerID: kurucu.PeerID}, kurucuDir)
	mUye := newModel(cUye, pluginapi.IdentityInfo{Name: uye.Ad, PeerID: uye.PeerID}, uyeDir)
	mKurucu.aktifGrup = &g
	mKurucu.aktifProje = &p
	mKurucu.cevrimici = map[string]bool{uye.PeerID: true}

	// 1. İlk senkron: üye c1 kaydını alır.
	paket1, _, err := paketOlustur(kurucuDir, p.ID, paketManifest{ProjeAd: p.Ad, Dal: "ana", HeadHash: c1.hash}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sifreli1, err := sirliSifrele(g.Sir, paket1)
	if err != nil {
		t.Fatal(err)
	}
	yol1 := filepath.Join(t.TempDir(), paketDosyaAdi(g.ID, p.ID))
	if err := os.WriteFile(yol1, sifreli1, 0o600); err != nil {
		t.Fatal(err)
	}
	mmUye, _ := mUye.dosyalarGeldi(filePollResultMsg{msgs: []pluginapi.FileMsg{{From: kurucu.PeerID, Filename: filepath.Base(yol1), SavePath: yol1}}})
	mUye = mmUye.(model)

	// 2. Kurucu c2 kaydını oluşturur -> commitBitti çevrimiçi üyeye mProjeDuyuru yollar.
	dosyaYaz(t, p.calismaDizini(kurucuDir), "index.html", "v2\n")
	c2, err := kayitOlustur(kurucuDir, p.ID, kurucu.Ad, "ikinci")
	if err != nil {
		t.Fatal(err)
	}
	mmKurucu, cmdK := mKurucu.commitBitti(commitSonucu{projeID: p.ID, hash: c2.hash})
	mKurucu = mmKurucu.(model)
	calistir(cmdK)
	var duyuruZarf kontrolZarfi
	var duyuruBulundu bool
	for _, s := range cKurucu.dogrudan {
		hedef, metin, _ := strings.Cut(s, "|")
		if hedef == uye.PeerID {
			if z, ok := zarfCoz(metin); ok && z.Tip == mProjeDuyuru && z.ProjeID == p.ID {
				duyuruZarf = z
				duyuruBulundu = true
			}
		}
	}
	if !duyuruBulundu {
		t.Fatalf("commitBitti çevrimiçi üyeye mProjeDuyuru göndermeliydi: %v", cKurucu.dogrudan)
	}

	// 3. Üye mProjeDuyuru alınca mevcut c1 üzerine otomatik mPullIstek yollar.
	var pCmd tea.Cmd
	mUye, pCmd = mUye.zarfIsle(duyuruZarf, kurucu.PeerID, time.Now())
	calistir(pCmd)
	var cekBulundu bool
	for _, s := range cUye.dogrudan {
		_, metin, _ := strings.Cut(s, "|")
		if z, ok := zarfCoz(metin); ok && z.Tip == mPullIstek && z.ProjeID == p.ID {
			var pp pullIstekPayload
			if json.Unmarshal(z.Payload, &pp) == nil && pp.BilinenHash == c1.hash {
				cekBulundu = true
			}
		}
	}
	if !cekBulundu {
		t.Fatalf("üye c1 tabanıyla otomatik mPullIstek göndermeliydi: %v", cUye.dogrudan)
	}

	// 4. Temiz çalışma klasöründe c2 paketi gelince otomatik ileri sarılır ve Web UI damgası artar.
	revOnce := mUye.webVeriRev
	paket2, _, err := paketOlustur(kurucuDir, p.ID, paketManifest{ProjeAd: p.Ad, Dal: "ana", HeadHash: c2.hash}, map[string]bool{c1.hash: true})
	if err != nil {
		t.Fatal(err)
	}
	sifreli2, err := sirliSifrele(g.Sir, paket2)
	if err != nil {
		t.Fatal(err)
	}
	yol2 := filepath.Join(t.TempDir(), paketDosyaAdi(g.ID, p.ID))
	if err := os.WriteFile(yol2, sifreli2, 0o600); err != nil {
		t.Fatal(err)
	}
	mmUye, _ = mUye.dosyalarGeldi(filePollResultMsg{msgs: []pluginapi.FileMsg{{From: kurucu.PeerID, Filename: filepath.Base(yol2), SavePath: yol2}}})
	mUye = mmUye.(model)
	uyeProje, err := projeOku(uyeDir, p.ID)
	if err != nil || uyeProje.Dallar["ana"] != c2.hash {
		t.Fatalf("temiz projede c2 otomatik ileri sarılmalıydı: %+v err=%v", uyeProje.Dallar, err)
	}
	icerik, err := os.ReadFile(filepath.Join(uyeProje.calismaDizini(uyeDir), "index.html"))
	if err != nil || string(icerik) != "v2\n" {
		t.Fatalf("çalışma klasörü v2 olmalıydı: %q err=%v", icerik, err)
	}
	if mUye.webVeriRev <= revOnce {
		t.Fatalf("webVeriRev artmalıydı: once=%d sonra=%d", revOnce, mUye.webVeriRev)
	}

	// 5. Yerel kaydedilmemiş değişiklik varken c3 paketi gelirse dosya ezilmez; Uzak Dallar'da kalır.
	dosyaYaz(t, uyeProje.calismaDizini(uyeDir), "index.html", "yerel-degisiklik\n")
	dosyaYaz(t, p.calismaDizini(kurucuDir), "index.html", "v3\n")
	c3, err := kayitOlustur(kurucuDir, p.ID, kurucu.Ad, "ucuncu")
	if err != nil {
		t.Fatal(err)
	}
	paket3, _, err := paketOlustur(kurucuDir, p.ID, paketManifest{ProjeAd: p.Ad, Dal: "ana", HeadHash: c3.hash}, map[string]bool{c2.hash: true})
	if err != nil {
		t.Fatal(err)
	}
	sifreli3, err := sirliSifrele(g.Sir, paket3)
	if err != nil {
		t.Fatal(err)
	}
	yol3 := filepath.Join(t.TempDir(), paketDosyaAdi(g.ID, p.ID))
	if err := os.WriteFile(yol3, sifreli3, 0o600); err != nil {
		t.Fatal(err)
	}
	mmUye, _ = mUye.dosyalarGeldi(filePollResultMsg{msgs: []pluginapi.FileMsg{{From: kurucu.PeerID, Filename: filepath.Base(yol3), SavePath: yol3}}})
	mUye = mmUye.(model)
	uyeProje, err = projeOku(uyeDir, p.ID)
	if err != nil || uyeProje.Dallar["ana"] != c2.hash {
		t.Fatalf("kirli çalışma klasöründe ana dal c2'de kalmalıydı: %+v err=%v", uyeProje.Dallar, err)
	}
	if uyeProje.Uzaklar[kurucu.PeerID+"/ana"] != c3.hash {
		t.Fatalf("c3 Uzaklar'a kaydedilmeliydi: %+v", uyeProje.Uzaklar)
	}
	icerik, err = os.ReadFile(filepath.Join(uyeProje.calismaDizini(uyeDir), "index.html"))
	if err != nil || string(icerik) != "yerel-degisiklik\n" {
		t.Fatalf("yerel düzenleme ezilmemeliydi: %q err=%v", icerik, err)
	}
	if !strings.Contains(mUye.notice, "Uzak Dallar") {
		t.Fatalf("kirli klasörde Uzak Dallar bildirimi bekleniyordu: %q", mUye.notice)
	}
}
