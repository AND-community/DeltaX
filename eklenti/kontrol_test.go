package eklenti

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// kabuk, platforma göre metin komutudur (Windows'ta cmd, öbürlerinde sh).
func kabuk(windows, diger string) string {
	if runtime.GOOS == "windows" {
		return windows
	}
	return diger
}

// kontrolJSON, kontroller listesinden bir checks.json üretir.
func kontrolJSON(t *testing.T, kontroller ...map[string]any) []byte {
	t.Helper()
	veri, err := json.Marshal(map[string]any{"version": 1, "checks": kontroller})
	if err != nil {
		t.Fatal(err)
	}
	return veri
}

func mustKontrolDosyasi(t *testing.T, veri []byte) kontrolDosyasi {
	t.Helper()
	d, err := kontrolDosyasiCoz(veri)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestKontrol_DosyaCoz: checks.json'un iki komut biçimi, süresi ve klasörü
// çözülür; hatalı tanımlar nedeniyle reddedilir.
func TestKontrol_DosyaCoz(t *testing.T) {
	veri := []byte(`{"version":1,"yeni_alan":true,"checks":[
		{"name":"test","run":"go test ./...","timeout":"15m"},
		{"name":"vet","run":["go","vet","./..."],"dir":"alt/klasor"},
		{"name":"Biçim kontrolü","run":"gofmt -l .","dir":"."}]}`)
	d := mustKontrolDosyasi(t, veri)
	if len(d.Ozet) != 64 || len(d.Kontroller) != 3 {
		t.Fatalf("dosya %+v", d)
	}
	if c := d.Kontroller[0]; c.Ad != "test" || c.Kabuk != "go test ./..." || c.Sure != 15*time.Minute || c.Dizin != "" {
		t.Errorf("test %+v", c)
	}
	if c := d.Kontroller[1]; c.Kabuk != "" || strings.Join(c.Komut, "|") != "go|vet|./..." || c.Dizin != "alt/klasor" || c.Sure != kontrolVarsayilanSure {
		t.Errorf("vet %+v", c)
	}
	if c := d.Kontroller[2]; c.Ad != "Biçim kontrolü" || c.Dizin != "" {
		t.Errorf("biçim %+v", c)
	}
	if g := (kontrolTanimi{Komut: []string{"go", "test", "-run", "Ad Soyad", ""}}).komutMetni(); g != `go test -run "Ad Soyad" ""` {
		t.Errorf("komut metni %s", g)
	}
	// Aynı içerik aynı özet; tek bayt değişince özet de değişir.
	if mustKontrolDosyasi(t, veri).Ozet != d.Ozet || mustKontrolDosyasi(t, append(veri, ' ')).Ozet == d.Ozet {
		t.Error("özet içeriğe bağlı olmalı")
	}

	cok := make([]map[string]any, kontrolEnFazla+1)
	for i := range cok {
		cok[i] = map[string]any{"name": "k" + string(rune('a'+i)), "run": "true"}
	}
	hatali := map[string][]byte{
		"bozuk JSON":       []byte(`{"checks":[`),
		"yeni sürüm":       []byte(`{"version":2,"checks":[{"name":"a","run":"x"}]}`),
		"kontrol yok":      []byte(`{"checks":[]}`),
		"çok kontrol":      kontrolJSON(t, cok...),
		"boş ad":           kontrolJSON(t, map[string]any{"name": " ", "run": "x"}),
		"tireyle başlayan": kontrolJSON(t, map[string]any{"name": "-a", "run": "x"}),
		"uzun ad":          kontrolJSON(t, map[string]any{"name": strings.Repeat("a", 41), "run": "x"}),
		"aynı ad":          kontrolJSON(t, map[string]any{"name": "Test", "run": "x"}, map[string]any{"name": "test", "run": "y"}),
		"komut yok":        kontrolJSON(t, map[string]any{"name": "a"}),
		"boş komut":        kontrolJSON(t, map[string]any{"name": "a", "run": "  "}),
		"boş dizi":         kontrolJSON(t, map[string]any{"name": "a", "run": []string{}}),
		"sayı komut":       kontrolJSON(t, map[string]any{"name": "a", "run": 5}),
		"uzun komut":       kontrolJSON(t, map[string]any{"name": "a", "run": strings.Repeat("x", kontrolKomutSiniri+1)}),
		"kötü süre":        kontrolJSON(t, map[string]any{"name": "a", "run": "x", "timeout": "yarım saat"}),
		"kısa süre":        kontrolJSON(t, map[string]any{"name": "a", "run": "x", "timeout": "10ms"}),
		"uzun süre":        kontrolJSON(t, map[string]any{"name": "a", "run": "x", "timeout": "3h"}),
		"dışarı klasör":    kontrolJSON(t, map[string]any{"name": "a", "run": "x", "dir": "../disari"}),
		"mutlak klasör":    kontrolJSON(t, map[string]any{"name": "a", "run": "x", "dir": "/etc"}),
		"çok büyük":        append([]byte(`{"checks":[{"name":"a","run":"x"}]}`), make([]byte, kontrolDosyaSiniri)...),
	}
	for ad, v := range hatali {
		if _, err := kontrolDosyasiCoz(v); err == nil {
			t.Errorf("%s: kabul edilmemeliydi", ad)
		}
	}
}

// TestKontrol_Calistir: kontroller sırayla çalışır; çıkış kodu, süre aşımı,
// başlatılamayan program ve klasör sonuca yansır; AND anahtarı alt sürece
// geçmez.
func TestKontrol_Calistir(t *testing.T) {
	t.Setenv("AND_API_TOKEN", "gizli-eklenti-anahtari")
	kok := t.TempDir()
	if err := os.MkdirAll(filepath.Join(kok, "alt"), 0o700); err != nil {
		t.Fatal(err)
	}
	d := mustKontrolDosyasi(t, kontrolJSON(t,
		map[string]any{"name": "gecen", "run": "echo merhaba"},
		map[string]any{"name": "kalan", "run": "exit 3"},
		map[string]any{"name": "dizi", "run": []string{os.Args[0], "-test.run=^$"}},
		map[string]any{"name": "ortam", "run": kabuk(`echo [%AND_API_TOKEN%][%CI%]`, `echo "[$AND_API_TOKEN][$CI]"`)},
		map[string]any{"name": "yok", "run": []string{"deltax-olmayan-program-1f2e"}},
		map[string]any{"name": "sure", "run": kabuk("ping -n 30 127.0.0.1 >nul", "sleep 30"), "timeout": "1s"},
		map[string]any{"name": "klasor", "run": "echo x> cikti.txt", "dir": "alt"},
	))
	var baslayan []int
	bas := time.Now()
	sonuc := kontrolleriCalistir(context.Background(), kok, d, func(i int) { baslayan = append(baslayan, i) })
	if gecen := time.Since(bas); gecen > 20*time.Second {
		t.Errorf("süre aşımı süreç ağacını sonlandırmadı: %v", gecen)
	}
	if len(sonuc) != 7 || len(baslayan) != 7 {
		t.Fatalf("%d sonuç, %d başlangıç", len(sonuc), len(baslayan))
	}
	beklenen := []string{kontrolGecti, kontrolKaldi, kontrolGecti, kontrolGecti, kontrolKaldi, kontrolZamanAsimi, kontrolGecti}
	for i, c := range sonuc {
		if c.Sonuc != beklenen[i] {
			t.Errorf("%s: %s (çıktı %q), %s beklenirdi", c.Ad, c.Sonuc, c.cikti, beklenen[i])
		}
	}
	if !strings.Contains(sonuc[0].cikti, "merhaba") || sonuc[0].cikis != 0 || sonuc[0].komut != "echo merhaba" {
		t.Errorf("geçen: %+v", sonuc[0])
	}
	if sonuc[1].cikis != 3 {
		t.Errorf("kalan çıkış kodu %d", sonuc[1].cikis)
	}
	if o := sonuc[3].cikti; strings.Contains(o, "gizli-eklenti-anahtari") || !strings.Contains(o, "[true]") {
		t.Errorf("ortam çıktısı %q: AND anahtarı geçmemeli, CI=true olmalı", o)
	}
	if sonuc[4].cikis != -1 || strings.TrimSpace(sonuc[4].cikti) == "" {
		t.Errorf("başlatılamayan program nedenini göstermeli: %+v", sonuc[4])
	}
	if s := sonuc[5].SureMs; s < 900 || s > 15000 {
		t.Errorf("süre aşımı %d ms", s)
	}
	if _, err := os.Stat(filepath.Join(kok, "alt", "cikti.txt")); err != nil {
		t.Errorf("kontrol kendi klasöründe çalışmalı: %v", err)
	}

	// İptal edilmiş bağlamda hiçbir şey çalışmaz.
	ctx, iptal := context.WithCancel(context.Background())
	iptal()
	for _, c := range kontrolleriCalistir(ctx, kok, d, func(int) { t.Error("iptalde kontrol başlamamalı") }) {
		if c.Sonuc != kontrolIptal {
			t.Errorf("%s: %s", c.Ad, c.Sonuc)
		}
	}
}

// TestKontrol_OrtamVeCikti: AND_* değişkenleri ayıklanır; çıktının yalnızca
// sonu saklanır.
func TestKontrol_OrtamVeCikti(t *testing.T) {
	ortam := kontrolOrtami([]string{"PATH=/bin", "AND_API_TOKEN=x", "and_data_dir=y", "ANDROID_HOME=/sdk", "HOME=/ev"})
	if strings.Join(ortam, " ") != "PATH=/bin ANDROID_HOME=/sdk HOME=/ev CI=true DELTAX_KONTROL=1" {
		t.Errorf("ortam %v", ortam)
	}
	var s sonCikti
	for range 3 {
		_, _ = s.Write([]byte(strings.Repeat("a", kontrolCiktiSiniri/2)))
	}
	_, _ = s.Write([]byte("son"))
	if c := s.String(); len(c) != kontrolCiktiSiniri || !strings.HasSuffix(c, "son") {
		t.Errorf("çıktı %d bayt", len(c))
	}
	if g := ciktiSonu("a\r\nb\nc\nd\n", 2); strings.Join(g, "|") != "c|d" {
		t.Errorf("son satırlar %v", g)
	}
	if ciktiSonu("", 5) != nil {
		t.Error("boş çıktı")
	}
	if kontrolSuresi(850) != "850 ms" || kontrolSuresi(12_400) != "12 sn" || kontrolSuresi(185_000) != "3 dk 5 sn" || kontrolSuresi(3_720_000) != "1 sa 2 dk" {
		t.Errorf("süreler: %s %s %s %s", kontrolSuresi(850), kontrolSuresi(12_400), kontrolSuresi(185_000), kontrolSuresi(3_720_000))
	}
}

// TestKontrol_Guven: onay checks.json içeriğine bağlıdır ve hatırlanır.
func TestKontrol_Guven(t *testing.T) {
	dataDir, p, _, _, _ := olayGrubu(t)
	if kontrolGuveniliMi(dataDir, p.ID, "a1") || kontrolGuveniliMi(dataDir, p.ID, "") {
		t.Fatal("onaysız")
	}
	if err := kontrolaGuven(dataDir, p.ID, "a1"); err != nil {
		t.Fatal(err)
	}
	if !kontrolGuveniliMi(dataDir, p.ID, "a1") || kontrolGuveniliMi(dataDir, p.ID, "a2") {
		t.Fatal("onay içeriğe bağlı olmalı")
	}
	for i := range kontrolGuvenSiniri + 5 {
		if err := kontrolaGuven(dataDir, p.ID, strings.Repeat("b", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	if l := kontrolGuvenleri(dataDir, p.ID); len(l) != kontrolGuvenSiniri || kontrolGuveniliMi(dataDir, p.ID, "a1") {
		t.Errorf("en eski onaylar unutulmalı: %d", len(l))
	}
}

// TestKontrol_IstekteCalisirVeImzalanir: isteğin ucu geçici bir klasörde
// kontrol edilir (çalışma klasörüne dokunulmaz), sonuç imzalı olay olarak
// isteğe eklenir; rozet her çalıştıranın son sonucundan çıkar; yabancının ve
// biçimsiz sonuç yok sayılır.
func TestKontrol_IstekteCalisirVeImzalanir(t *testing.T) {
	dataDir, p, kurucu, uye, yabanci := istekKur(t)
	g, _ := grupOku(dataDir, p.GrupID)
	dir := p.calismaDizini(dataDir)
	yazDosya(t, dir, kontrolDosyasiYolu, string(kontrolJSON(t,
		map[string]any{"name": "dosya", "run": kabuk("if exist b.txt (exit 0) else (exit 1)", "test -f b.txt")})))
	mustKayit(t, dataDir, p.ID, "kontroller")
	uye.olarak(t, func() {
		if _, err := istekAc(dataDir, p.ID, g, "Özellik", "", "ozellik", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	k := tekKonu(t, dataDir, p.ID, g)
	d, varMi, err := kayittakiKontrolDosyasi(dataDir, p.ID, k.Uc)
	if err != nil || !varMi || len(d.Kontroller) != 1 {
		t.Fatalf("checks.json: %v %v %+v", varMi, err, d)
	}
	if _, varMi, err := kayittakiKontrolDosyasi(dataDir, p.ID, ""); varMi || err != nil {
		t.Errorf("boş kayıtta checks.json yok: %v %v", varMi, err)
	}
	once, _ := os.ReadDir(dir)
	r, err := kayitKontrolleriniCalistir(context.Background(), dataDir, p.ID, k.Uc, d, nil)
	if err != nil || !r.gecti() || r.iptal || r.kayit != k.Uc || r.ozet != d.Ozet || r.ortam != runtime.GOOS+"/"+runtime.GOARCH {
		t.Fatalf("rapor %+v %v", r, err)
	}
	if sonra, _ := os.ReadDir(dir); len(sonra) != len(once) {
		t.Error("kontroller çalışma klasörüne dokunmamalı")
	}

	kurucu.olarak(t, func() {
		o := kontrolOlayi(r)
		o.Yazar = "kurucu"
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, kurucu.peerID, o); err != nil {
			t.Fatal(err)
		}
	})
	k = tekKonu(t, dataDir, p.ID, g)
	son, gecti, varMi := k.kontrolDurumu()
	if !varMi || !gecti || son.Peer != kurucu.peerID || son.Ozet != d.Ozet || len(son.Sonuclar) != 1 {
		t.Fatalf("rozet %+v %v %v", son, gecti, varMi)
	}
	if e := k.Gecmis[len(k.Gecmis)-1]; e.Tur != olayKontrol || !strings.Contains(girdiAciklamasi(e), "hepsi geçti") {
		t.Errorf("geçmiş %+v: %s", e, girdiAciklamasi(e))
	}
	if m := kontrolRozetMetni(son, gecti, "kurucu", son.TS.Add(time.Minute)); !strings.HasPrefix(m, "✓") || !strings.Contains(m, "kurucu") {
		t.Errorf("rozet metni %q", m)
	}

	// İsteği açan üyenin kalan sonucu rozeti "kaldı" yapar.
	kalan := kontrolOlayi(kontrolRaporu{kayit: k.Uc, ozet: d.Ozet, ortam: "linux/amd64",
		calismalar: []kontrolCalismasi{{kontrolSonucu: kontrolSonucu{Ad: "dosya", Sonuc: kontrolKaldi, SureMs: 5}}}})
	kalan.Yazar, kalan.TS = "ayşe", time.Now().UTC().Add(time.Second)
	uye.olarak(t, func() {
		if _, err := konuyaOlayEkle(dataDir, p.ID, g, k, uye.peerID, kalan); err != nil {
			t.Fatal(err)
		}
	})
	// Grup dışından ve biçimsiz sonuçlar sayılmaz.
	yabanci.olarak(t, func() {
		o := kontrolOlayi(r)
		o.Hedef, o.Yazar, o.TS = k.ID, "yabancı", time.Now().UTC().Add(2*time.Second)
		if err := konuOlayiDenetle(k, g, yabanci.peerID, o); err == nil || !strings.Contains(err.Error(), "grup üyeleri") {
			t.Errorf("yabancı: %v", err)
		}
		olayImzala(&o)
		hamOlayYaz(t, dataDir, p.ID, o)
	})
	kurucu.olarak(t, func() {
		o := Olay{Tur: olayKontrol, Hedef: k.ID, Kayit: k.Uc, Yazar: "kurucu", TS: time.Now().UTC().Add(3 * time.Second),
			Kontroller: []kontrolSonucu{{Ad: "dosya", Sonuc: kontrolIptal}}}
		if _, err := olayEkle(dataDir, p.ID, o); err == nil {
			t.Error("iptal sonucu yayınlanmamalı")
		}
		olayImzala(&o)
		hamOlayYaz(t, dataDir, p.ID, o)
	})
	k = tekKonu(t, dataDir, p.ID, g)
	son, gecti, _ = k.kontrolDurumu()
	if len(k.Kontroller) != 2 || gecti || son.Peer != uye.peerID || strings.Join(son.kalanlar(), ",") != "dosya" {
		t.Fatalf("rozet %+v (%d kayıt)", son, len(k.Kontroller))
	}
	if e := k.Gecmis[len(k.Gecmis)-1]; !strings.Contains(girdiAciklamasi(e), "dosya kaldı") {
		t.Errorf("geçmiş: %s", girdiAciklamasi(e))
	}

	// Sorunda ve birleşmiş istekte kontrol yazılmaz.
	sorun := Konu{ID: k.ID, Tur: olaySorun, Durum: durumAcik}
	if err := konuOlayiDenetle(sorun, g, kurucu.peerID, kontrolOlayi(r)); err == nil || !strings.Contains(err.Error(), "yalnızca birleştirme") {
		t.Errorf("sorunda kontrol: %v", err)
	}
	birlesmis := k
	birlesmis.Durum = durumBirlesti
	if err := konuOlayiDenetle(birlesmis, g, kurucu.peerID, kontrolOlayi(r)); err == nil {
		t.Error("birleşmiş istekte kontrol yazılmamalı")
	}
}

// TestKontrol_RozetGuncelUcta: rozet yalnızca isteğin güncel ucundaki
// sonuçlardan çıkar; aynı üyenin yeni sonucu eskisini geçersiz kılar.
func TestKontrol_RozetGuncelUcta(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	gecen := []kontrolSonucu{{Ad: "test", Sonuc: kontrolGecti}}
	kalan := []kontrolSonucu{{Ad: "test", Sonuc: kontrolGecti}, {Ad: "vet", Sonuc: kontrolZamanAsimi}}
	k := Konu{Uc: "uc2", Kontroller: []kontrolKaydi{
		{Peer: "a", Kayit: "uc1", TS: t0, Sonuclar: kalan},
		{Peer: "a", Kayit: "uc2", TS: t0.Add(time.Hour), Sonuclar: kalan},
		{Peer: "a", Kayit: "uc2", TS: t0.Add(2 * time.Hour), Sonuclar: gecen},
		{Peer: "b", Kayit: "uc2", TS: t0.Add(30 * time.Minute), Sonuclar: gecen},
	}}
	son, gecti, varMi := k.kontrolDurumu()
	if !varMi || !gecti || son.Peer != "a" || !son.TS.Equal(t0.Add(2*time.Hour)) {
		t.Errorf("rozet %+v %v", son, gecti)
	}
	k.Kontroller = append(k.Kontroller, kontrolKaydi{Peer: "b", Kayit: "uc2", TS: t0.Add(3 * time.Hour), Sonuclar: kalan})
	if son, gecti, _ = k.kontrolDurumu(); gecti || son.Peer != "b" || strings.Join(son.kalanlar(), ",") != "vet" {
		t.Errorf("kalan rozet %+v", son)
	}
	k.Uc = "uc3"
	if _, _, varMi := k.kontrolDurumu(); varMi {
		t.Error("yeni uçta kontrol çalışmadı")
	}
}
