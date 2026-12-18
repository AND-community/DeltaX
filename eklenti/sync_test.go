package eklenti

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
