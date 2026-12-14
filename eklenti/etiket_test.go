package eklenti

import (
	"strings"
	"testing"
)

func TestEtiketIslemleri(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", "1\n")
	k1 := mustKayit(t, dataDir, p.ID, "ilk")
	if err := etiketOlusturIslemi(dataDir, p.ID, "v1.0", k1, "ayşe", "ilk sürüm"); err != nil {
		t.Fatal(err)
	}
	if err := etiketOlusturIslemi(dataDir, p.ID, "v1.0", k1, "ayşe", ""); err == nil {
		t.Error("aynı adlı etiket yeniden oluşturulamamalı")
	}
	if err := etiketOlusturIslemi(dataDir, p.ID, "ana", k1, "ayşe", ""); err == nil {
		t.Error("bir dalla aynı adı taşıyan etiket reddedilmeli")
	}
	if err := etiketOlusturIslemi(dataDir, p.ID, "a b", k1, "ayşe", ""); err == nil {
		t.Error("geçersiz ad reddedilmeli")
	}
	if err := etiketOlusturIslemi(dataDir, p.ID, "v2", strings.Repeat("0", 64), "ayşe", ""); err == nil {
		t.Error("olmayan kayda etiket konamamalı")
	}
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", "2\n")
	mustKayit(t, dataDir, p.ID, "ikinci")
	p, _ = projeOku(dataDir, p.ID)
	if got, err := kayitCoz(dataDir, p, "v1.0"); err != nil || got != k1 {
		t.Errorf("kayitCoz(v1.0) = %q, %v", got, err)
	}
	if e := p.Etiketler["v1.0"]; e.Kayit != k1 || e.Mesaj != "ilk sürüm" || e.Yazar != "ayşe" {
		t.Errorf("etiket %+v", e)
	}
	if err := etiketSilIslemi(dataDir, p.ID, "v1.0"); err != nil {
		t.Fatal(err)
	}
	if p, _ = projeOku(dataDir, p.ID); len(p.Etiketler) != 0 {
		t.Error("etiket silinmedi")
	}
}

// TestEtiketlerPaketleGider: gönderilen paket, gönderilen geçmişteki
// etiketleri taşır; alan taraf, kaydı yerelde olan ve aynı adı yerelde
// taşımayan geçerli etiketleri alır.
func TestEtiketlerPaketleGider(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", "1\n")
	k1 := mustKayit(t, dataDir, p.ID, "ilk")
	if err := etiketOlusturIslemi(dataDir, p.ID, "v1", k1, "ayşe", ""); err != nil {
		t.Fatal(err)
	}
	p, _ = projeOku(dataDir, p.ID)
	gidecek := gonderilecekEtiketler(dataDir, p, k1)
	if len(gidecek) != 1 {
		t.Fatalf("gönderilecek etiketler %v", gidecek)
	}
	paket, _, err := paketOlustur(dataDir, p.ID, paketManifest{Dal: "ana", HeadHash: k1, Etiketler: gidecek}, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}

	alan := t.TempDir()
	q := Proje{ID: p.ID, Dallar: map[string]string{"ana": ""}, AktifDal: "ana",
		Etiketler: map[string]Etiket{"yerel": {Kayit: k1}}}
	if err := projeKaydet(alan, q); err != nil {
		t.Fatal(err)
	}
	manifest, _, err := paketUygula(alan, p.ID, paket)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Etiketler["gecersiz ad"] = Etiket{Kayit: k1}
	manifest.Etiketler["yerel"] = Etiket{Kayit: strings.Repeat("1", 64)}
	manifest.Etiketler["olmayan"] = Etiket{Kayit: strings.Repeat("2", 64)}
	if n := gelenEtiketleriAl(alan, &q, manifest.Etiketler); n != 1 {
		t.Errorf("alınan etiket sayısı %d, 1 beklenirdi", n)
	}
	if q.Etiketler["v1"].Kayit != k1 || q.Etiketler["yerel"].Kayit != k1 {
		t.Errorf("etiketler %+v", q.Etiketler)
	}
}

// TestKayitDuzelt: son kayıt yerine yeni bir kayıt (aynı ebeveynlerle) gelir;
// üyelerle paylaşılmış kayıt --zorla olmadan düzeltilmez.
func TestKayitDuzelt(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, "a.txt", "1\n")
	k1 := mustKayit(t, dataDir, p.ID, "ilk")
	yazDosya(t, dir, "a.txt", "2\n")
	k2 := mustKayit(t, dataDir, p.ID, "ikinci (yazım hatası)")

	yazDosya(t, dir, "b.txt", "unutulan\n")
	d, err := kayitDuzelt(dataDir, p.ID, "ayşe", "ikinci", false)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := commitOku(dataDir, p.ID, d.hash)
	if d.hash == k2 || c.Mesaj != "ikinci" || len(c.Ebeveynler) != 1 || c.Ebeveynler[0] != k1 {
		t.Fatalf("düzeltilmiş kayıt %+v", c)
	}
	agac, _ := agacHaritala(dataDir, p.ID, c.Agac)
	if _, ok := agac["b.txt"]; !ok {
		t.Error("düzeltme çalışma klasörünü de almalı")
	}
	// Mesaj boşsa eski mesaj kalır; değişiklik de yoksa hata.
	if _, err := kayitDuzelt(dataDir, p.ID, "ayşe", "", false); err == nil {
		t.Error("değişiklik yokken düzeltme hata vermeli")
	}

	// Bir üyeden gelen uç son kaydı içeriyorsa paylaşılmıştır.
	if _, err := projeyiDegistir(dataDir, p.ID, func(p *Proje) error {
		p.Gonderilen = map[string]string{pUye + "/ana": d.hash}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := kayitDuzelt(dataDir, p.ID, "ayşe", "yine", false); err == nil {
		t.Error("paylaşılmış kayıt --zorla olmadan düzeltilmemeli")
	}
	if _, err := kayitDuzelt(dataDir, p.ID, "ayşe", "yine", true); err != nil {
		t.Errorf("--zorla ile düzeltilmeli: %v", err)
	}
}

func TestCLI_EtiketVeDuzelt(t *testing.T) {
	dataDir, klasor, _ := cliKur(t)
	yazDosya(t, klasor, "a.txt", "1\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "ilk")
	cliTamam(t, dataDir, klasor, "tag", "v1", "-m", "ilk sürüm")
	icerir(t, cliTamam(t, dataDir, klasor, "tag"), "v1", "ilk sürüm")
	icerir(t, cliTamam(t, dataDir, klasor, "log", "--oneline"), "etiket: v1", "⎇ ana")
	icerir(t, cliTamam(t, dataDir, klasor, "commit", "--amend", "-m", "ilk kayıt"), "ilk kayıt")
	icerir(t, cliTamam(t, dataDir, klasor, "log", "--oneline"), "ilk kayıt")
	cliTamam(t, dataDir, klasor, "tag", "-d", "v1")
	if c := cliTamam(t, dataDir, klasor, "tag"); strings.Contains(c, "v1") {
		t.Errorf("etiket silinmedi: %s", c)
	}
}
