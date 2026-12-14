package eklenti

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestProjeKilitle: kilit başka bir tutucudayken ikinci kilit zaman aşımıyla
// hata verir; bırakılınca alınabilir.
func TestProjeKilitle(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	birak, err := projeKilitle(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	eskiBekleme := kilitBekleme
	kilitBekleme = 100 * time.Millisecond
	t.Cleanup(func() { kilitBekleme = eskiBekleme })
	if _, err := projeKilitle(dataDir, p.ID); !errors.Is(err, errProjeMesgul) {
		t.Fatalf("ikinci kilit errProjeMesgul vermeli: %v", err)
	}
	birak()
	birak2, err := projeKilitle(dataDir, p.ID)
	if err != nil {
		t.Fatalf("bırakılan kilit alınamadı: %v", err)
	}
	birak2()
}

// TestKayitOlustur: kayıt etkin dala diske yazılır; değişiklik yoksa hata
// verir; bekleyen birleştirmenin ikinci ebeveyni eklenip temizlenir.
func TestKayitOlustur(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	calisma := p.calismaDizini(dataDir)
	yazDosya(t, calisma, "a.txt", "1")
	k1, err := kayitOlustur(dataDir, p.ID, "ayşe", "ilk")
	if err != nil {
		t.Fatal(err)
	}
	disk, _ := projeOku(dataDir, p.ID)
	if disk.Dallar["ana"] != k1.hash {
		t.Fatalf("dal ucu diske yazılmadı: %q", disk.Dallar["ana"])
	}
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "boş"); !errors.Is(err, errDegisiklikYok) {
		t.Fatalf("değişiklik yokken errDegisiklikYok beklenirdi: %v", err)
	}

	if err := birlesmeIsaretle(dataDir, p.ID, k1.hash); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "a.txt", "2")
	k2, err := kayitOlustur(dataDir, p.ID, "ayşe", "birleştirme")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := commitOku(dataDir, p.ID, k2.hash)
	if len(c.Ebeveynler) != 2 || c.Ebeveynler[1] != k1.hash {
		t.Fatalf("ebeveynler %v", c.Ebeveynler)
	}
	if _, bekliyor := birlesmeBekleniyorMu(dataDir, p.ID); bekliyor {
		t.Error("MERGE_HEAD temizlenmeliydi")
	}
}

func TestDalAdiDenetle(t *testing.T) {
	for _, ad := range []string{"", " ", "a b", "a/b", `a\b`, "-x", "..", "HEAD", "a~1", "a^", "a:b"} {
		if dalAdiDenetle(ad) == nil {
			t.Errorf("%q reddedilmeliydi", ad)
		}
	}
	for _, ad := range []string{"ana", "özellik-1", "v2.0", "hata_düzelt"} {
		if err := dalAdiDenetle(ad); err != nil {
			t.Errorf("%q kabul edilmeliydi: %v", ad, err)
		}
	}
}

// TestDalIslemleri: dal oluşturma, geçme ve silme diske yazılır; etkin dal
// silinemez; kaydedilmemiş değişiklik geçişi engeller.
func TestDalIslemleri(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	calisma := p.calismaDizini(dataDir)
	yazDosya(t, calisma, "a.txt", "ana")
	k1, err := kayitOlustur(dataDir, p.ID, "ayşe", "ilk")
	if err != nil {
		t.Fatal(err)
	}
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err == nil {
		t.Error("var olan dal yeniden oluşturulamamalı")
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "a.txt", "yan")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "yan"); err != nil {
		t.Fatal(err)
	}
	disk, _ := projeOku(dataDir, p.ID)
	if disk.AktifDal != "yan" || disk.Dallar["ana"] != k1.hash || disk.Dallar["yan"] == k1.hash {
		t.Fatalf("meta %+v", disk)
	}

	yazDosya(t, calisma, "a.txt", "kaydedilmedi")
	engel, err := dalaGecIslemi(dataDir, p.ID, "ana")
	if err != nil || len(engel) != 1 {
		t.Fatalf("engel bekleniyordu: %v %v", engel, err)
	}
	yazDosya(t, calisma, "a.txt", "yan")
	if engel, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil || len(engel) != 0 {
		t.Fatal(engel, err)
	}
	if got, _ := dosyaOku(t, calisma, "a.txt"); got != "ana" {
		t.Errorf("a.txt = %q", got)
	}
	if err := dalSilIslemi(dataDir, p.ID, "ana"); err == nil {
		t.Error("etkin dal silinememeli")
	}
	if err := dalSilIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	if disk, _ := projeOku(dataDir, p.ID); disk.Dallar["yan"] != "" {
		t.Error("dal silinmedi")
	}
}

// TestBirlestirIslemi: ileri sarma, üç yönlü birleştirme ve "zaten güncel".
func TestBirlestirIslemi(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	calisma := p.calismaDizini(dataDir)
	yazDosya(t, calisma, "a.txt", "temel")
	yazDosya(t, calisma, "b.txt", "temel")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "temel"); err != nil {
		t.Fatal(err)
	}
	if err := dalOlusturIslemi(dataDir, p.ID, "yan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "b.txt", "yan")
	yan, _ := kayitOlustur(dataDir, p.ID, "ayşe", "yan")

	// ana, yan'ın atası: ileri sarma.
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	b, err := birlestirIslemi(dataDir, p.ID, yan.hash, "ayşe", "yan")
	if err != nil || !b.ileriSarma || b.yeniKayit != yan.hash {
		t.Fatalf("ileri sarma bekleniyordu: %+v %v", b, err)
	}
	if got, _ := dosyaOku(t, calisma, "b.txt"); got != "yan" {
		t.Errorf("b.txt = %q", got)
	}
	if b, err := birlestirIslemi(dataDir, p.ID, yan.hash, "ayşe", "yan"); err != nil || !b.zatenGuncel {
		t.Fatalf("zaten güncel bekleniyordu: %+v %v", b, err)
	}

	// İki taraf ayrı dosyaları değiştirir: çakışmasız birleştirme kaydı.
	yazDosya(t, calisma, "a.txt", "ana")
	anaK, _ := kayitOlustur(dataDir, p.ID, "ayşe", "ana")
	if _, err := dalaGecIslemi(dataDir, p.ID, "yan"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, calisma, "c.txt", "yan2")
	yan2, _ := kayitOlustur(dataDir, p.ID, "ayşe", "yan2")
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	b, err = birlestirIslemi(dataDir, p.ID, yan2.hash, "ayşe", "yan")
	if err != nil || b.ileriSarma || len(b.catismalar) != 0 || b.yeniKayit == "" {
		t.Fatalf("birleştirme kaydı bekleniyordu: %+v %v", b, err)
	}
	c, _ := commitOku(dataDir, p.ID, b.yeniKayit)
	if len(c.Ebeveynler) != 2 || c.Ebeveynler[0] != anaK.hash || c.Ebeveynler[1] != yan2.hash {
		t.Fatalf("ebeveynler %v", c.Ebeveynler)
	}
	if disk, _ := projeOku(dataDir, p.ID); disk.Dallar["ana"] != b.yeniKayit {
		t.Error("dal ucu güncellenmedi")
	}
	if _, err := os.Stat(filepath.Join(calisma, "c.txt")); err != nil {
		t.Error("uzaktaki yeni dosya gelmedi")
	}
}

// TestBirlestirIslemi_BosDal: hiç kaydı olmayan dala birleştirme ileri sarmadır.
func TestBirlestirIslemi_BosDal(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	calisma := p.calismaDizini(dataDir)
	yazDosya(t, calisma, "a.txt", "x")
	k, _ := kayitOlustur(dataDir, p.ID, "ayşe", "ilk")
	if err := dalOlusturIslemi(dataDir, p.ID, "bos", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := projeyiDegistir(dataDir, p.ID, func(p *Proje) error { p.Dallar["bos"] = ""; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "bos"); err != nil {
		t.Fatal(err)
	}
	if _, ok := dosyaOku(t, calisma, "a.txt"); ok {
		t.Fatal("boş dala geçince izlenen dosya kalkmalıydı")
	}
	b, err := birlestirIslemi(dataDir, p.ID, k.hash, "ayşe", "ana")
	if err != nil || !b.ileriSarma {
		t.Fatalf("%+v %v", b, err)
	}
}
