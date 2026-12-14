package eklenti

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/lucian95511/and/internal/dosya"
)

// TestYokSayici_GitignoreSozdizimi: kurallar .gitignore'un anlamıyla eşleşir
// (eğik çizgisiz desen her düzeyde, eğik çizgili desen köke bağlı, sonda "/"
// yalnızca klasör, "**" sıfır ya da daha çok klasör, "!" yeniden dahil eder,
// son eşleşen kural kazanır).
func TestYokSayici_GitignoreSozdizimi(t *testing.T) {
	y := yokSayiciKur(
		"# yorum",
		"",
		"node_modules",
		"*.log",
		"!onemli.log",
		"build/",
		"src/gizli.txt",
		"/kok.txt",
		"**/gecici",
		"belgeler/**/*.taslak",
		"kayitlar/",
		"!kayitlar/tut.txt",
		`\#diyez`,
		"bosluklu   ",
	)
	vakalar := []struct {
		yol   string
		dizin bool
		yok   bool
	}{
		{"node_modules/paket/index.js", false, true},
		{"alt/node_modules", true, true},
		{"src/app.log", false, true},
		{"onemli.log", false, false},
		{"alt/onemli.log", false, false},
		{"build/cikti.bin", false, true},
		{"build", false, false}, // "build/" yalnızca klasörü yok sayar
		{"build", true, true},
		{"src/gizli.txt", false, true},
		{"alt/src/gizli.txt", false, false}, // eğik çizgili desen köke bağlıdır
		{"kok.txt", false, true},
		{"alt/kok.txt", false, false},
		{"gecici/a", false, true},
		{"a/b/gecici/c", false, true},
		{"belgeler/x.taslak", false, true},
		{"belgeler/a/b/x.taslak", false, true},
		{"diger/x.taslak", false, false},
		{"kayitlar/tut.txt", false, true}, // yok sayılan klasörün içi yeniden dahil edilemez
		{"#diyez", false, true},
		{"bosluklu", false, true},
		{"src/app.go", false, false},
		{"README.md", false, false},
	}
	for _, v := range vakalar {
		if got := y.yokSayilsinMi(v.yol, v.dizin); got != v.yok {
			t.Errorf("yokSayilsinMi(%q, dizin=%v) = %v, beklenen %v", v.yol, v.dizin, got, v.yok)
		}
	}
}

// TestYokSayici_HepYokSayilanlar: .git klasörü ve AND'ın atomik yazmalarının
// geçici dosyaları (dosya.GeciciEk) kural olmasa da yok sayılır.
func TestYokSayici_HepYokSayilanlar(t *testing.T) {
	var y yokSayici
	for _, yol := range []string{".git", ".git/config", "alt/.git/HEAD", "src/main.go.123456" + dosya.GeciciEk} {
		dizin := yol == ".git"
		if !y.yokSayilsinMi(yol, dizin) {
			t.Errorf("%q hep yok sayılmalı", yol)
		}
	}
	if y.yokSayilsinMi("src/main.go", false) {
		t.Error("sıradan dosya yok sayılmamalı")
	}
	if y.yokSayilsinMi(".gitignore", false) {
		t.Error(".gitignore dosyasının kendisi izlenmeli")
	}
}

// TestYokSayiciOku_UcDosya: kökteki .gitignore, .deltaxignore ve eski
// .projeagignore birlikte okunur; sonraki dosyanın kuralı öncekini ezer.
func TestYokSayiciOku_UcDosya(t *testing.T) {
	dir := t.TempDir()
	yazDosya(t, dir, ".gitignore", "*.tmp\ndist/\n")
	yazDosya(t, dir, deltaxIgnoreDosyasi, "!sakla.tmp\n")
	yazDosya(t, dir, projeAgIgnoreDosyasi, "eski/\n")
	y := yokSayiciOku(dir)
	for yol, beklenen := range map[string]bool{"a.tmp": true, "sakla.tmp": false, "dist/x.js": true, "eski/y": true, "kod.go": false} {
		if got := y.yokSayilsinMi(yol, false); got != beklenen {
			t.Errorf("%q: %v, beklenen %v", yol, got, beklenen)
		}
	}
}

func TestProjeAgIgnoreCalismaSnapshotindanCikartir(t *testing.T) {
	_, _, calismaDir := yeniTestProjesi(t)
	yazDosya(t, calismaDir, "a.go", "paket ana")
	yazDosya(t, calismaDir, "node_modules/paket/index.js", "// üretilmiş")
	yazDosya(t, calismaDir, projeAgIgnoreDosyasi, "node_modules\n")

	snap, err := calismaSnapshotHesapla(calismaDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := snap["node_modules/paket/index.js"]; ok {
		t.Fatal("node_modules altındaki dosya yok sayılmalıydı")
	}
	if _, ok := snap["a.go"]; !ok {
		t.Fatal("a.go izlenmeliydi")
	}
	if _, ok := snap[projeAgIgnoreDosyasi]; !ok {
		t.Fatal(".projeagignore dosyasının kendisi izlenmeliydi")
	}
}

// TestCalismaTara: tarama .git'e ve yok sayılan klasörlere hiç girmez,
// sembolik bağlantıları izlemez, çok büyük dosyaları atlananlara yazar.
func TestCalismaTara(t *testing.T) {
	dir := t.TempDir()
	yazDosya(t, dir, "a.go", "a")
	yazDosya(t, dir, "alt/b.go", "b")
	yazDosya(t, dir, ".git/config", "[core]")
	yazDosya(t, dir, "node_modules/x.js", "x")
	yazDosya(t, dir, ".gitignore", "node_modules/\n")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(dir, "alt"), filepath.Join(dir, "bag")); err != nil {
			t.Fatal(err)
		}
	}
	dosyalar, atlanan, err := calismaTara(dir)
	if err != nil {
		t.Fatal(err)
	}
	var yollar []string
	for _, d := range dosyalar {
		yollar = append(yollar, d.rel)
	}
	sort.Strings(yollar)
	beklenen := []string{".gitignore", "a.go", "alt/b.go"}
	if len(yollar) != len(beklenen) {
		t.Fatalf("taranan %v, beklenen %v", yollar, beklenen)
	}
	for i := range beklenen {
		if yollar[i] != beklenen[i] {
			t.Fatalf("taranan %v, beklenen %v", yollar, beklenen)
		}
	}
	if len(atlanan) != 0 {
		t.Fatalf("atlanan %v", atlanan)
	}
}

// TestCalismaTara_KlasorYok: çalışma klasörü taşınmış ya da silinmişse
// anlaşılır bir hata döner.
func TestCalismaTara_KlasorYok(t *testing.T) {
	_, _, err := calismaTara(filepath.Join(t.TempDir(), "yok"))
	if err == nil {
		t.Fatal("olmayan klasör hata vermeli")
	}
}

// TestCalismaTara_AltKlasorKurallari: alt klasördeki kural dosyası o klasöre
// görelidir ve üst klasörünkini ezer; kural dosyası, adı sözlükte ondan önce
// gelen alt klasörlere de uygulanır.
func TestCalismaTara_AltKlasorKurallari(t *testing.T) {
	dir := t.TempDir()
	yazDosya(t, dir, ".gitignore", "*.log\n")
	yazDosya(t, dir, "alt/.gitignore", "gizli.txt\n/yerel/\n!onemli.log\n")
	for _, ad := range []string{"a.log", "gizli.txt", "alt/gizli.txt", "alt/-ilk/gizli.txt", "alt/yerel/a.txt", "alt/x/yerel/b.txt",
		"alt/onemli.log", "alt/baska.log", "diger/yerel/c.txt"} {
		yazDosya(t, dir, ad, "x")
	}
	dosyalar, _, err := calismaTara(dir)
	if err != nil {
		t.Fatal(err)
	}
	var yollar []string
	for _, d := range dosyalar {
		yollar = append(yollar, d.rel)
	}
	sort.Strings(yollar)
	beklenen := []string{".gitignore", "alt/.gitignore", "alt/onemli.log", "alt/x/yerel/b.txt", "diger/yerel/c.txt", "gizli.txt"}
	if strings.Join(yollar, ",") != strings.Join(beklenen, ",") {
		t.Errorf("taranan %v\nbeklenen %v", yollar, beklenen)
	}
}

// TestYokSayma_IzlenenDosya: kayıtlı bir dosya sonradan bir kurala uysa da
// izlenmeye devam eder (git'teki gibi; yoksa bir sonraki kayıt onu depodan,
// çeken üyelerin klasöründen de silerdi); izlemeyi-birak ile bırakılır.
func TestYokSayma_IzlenenDosya(t *testing.T) {
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "ayar.json", "{}\n")
	yazDosya(t, klasor, "build/tut.txt", "1\n")
	yazDosya(t, klasor, "kod.go", "package x\n")
	mustKayit(t, dataDir, p.ID, "ilk")
	yazDosya(t, klasor, ".gitignore", "ayar.json\nbuild/\n")
	yazDosya(t, klasor, "build/yeni.o", "ikili\n")

	durum := func() DurumSonucu {
		t.Helper()
		q, _ := projeOku(dataDir, p.ID)
		agac, _ := headTreeOf(dataDir, p.ID, q.Dallar[q.AktifDal])
		d, err := durumHesapla(dataDir, p.ID, klasor, agac)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if d := durum(); strings.Join(d.Eklenen, ",") != ".gitignore" || len(d.Silinen)+len(d.Degisen) != 0 {
		t.Fatalf("kural eklenince durum %+v", d)
	}
	yazDosya(t, klasor, "ayar.json", "{\"a\":1}\n")
	yazDosya(t, klasor, "build/tut.txt", "2\n")
	if d := durum(); strings.Join(d.Degisen, ",") != "ayar.json,build/tut.txt" {
		t.Fatalf("izlenen dosyaların değişikliği görünmeli: %+v", d)
	}
	k := mustKayit(t, dataDir, p.ID, "değişiklik")
	c, _ := commitOku(dataDir, p.ID, k)
	girdiler, _ := agacHaritala(dataDir, p.ID, c.Agac)
	if _, ok := girdiler["ayar.json"]; !ok || girdiler["build/yeni.o"].Hash != "" {
		t.Fatalf("kayıt: %v", girdiler)
	}

	icerir(t, cliTamam(t, dataDir, klasor, "izlemeyi-birak", "ayar.json"), "ayar.json")
	if _, _, kod := cli(t, dataDir, klasor, "izlemeyi-birak", "yok.txt"); kod == 0 {
		t.Error("kayıtlı olmayan yol için hata beklenirdi")
	}
	mustKayit(t, dataDir, p.ID, "ayar izlenmesin")
	q, _ := projeOku(dataDir, p.ID)
	c, _ = commitOku(dataDir, p.ID, q.Dallar[q.AktifDal])
	if girdiler, _ := agacHaritala(dataDir, p.ID, c.Agac); girdiler["ayar.json"].Hash != "" || girdiler["kod.go"].Hash == "" {
		t.Fatalf("izlemesi bırakılan dosya kayıtta kaldı: %v", girdiler)
	}
	if _, err := os.Stat(filepath.Join(klasor, "ayar.json")); err != nil {
		t.Fatalf("dosya klasörde kalmalı: %v", err)
	}
	if d := durum(); !d.temizMi() {
		t.Errorf("artık yok sayılan dosya görünmemeli: %+v", d)
	}
}
