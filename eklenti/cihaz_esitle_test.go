package eklenti

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

// ─── Sahte kendi cihazlar ağı ───────────────────────────────────────────────
//
// sahteKendiAg, AND'ın kendi cihazlar kanalının bellekteki taklididir: her
// cihazın gelen kutusu, gönderilen dosyaların kopyaları ve çevrimiçi durumu.

type sahteKendiAg struct {
	mu       sync.Mutex
	dizin    string
	cihazlar []*sahteKendi
	kutular  map[string][]pluginapi.OwnDeviceMessage
	seq      map[string]uint64
	sayac    int
	sinirli  int // sonraki bu kadar dosya gönderimi 429 (hız sınırı) alır
}

type sahteKendi struct {
	ag         *sahteKendiAg
	id, ad     string
	cevrimdisi bool
}

func (a *sahteKendiAg) bul(id string) *sahteKendi {
	for _, k := range a.cihazlar {
		if k.id == id {
			return k
		}
	}
	return nil
}

func (a *sahteKendiAg) teslimEt(gonderen *sahteKendi, hedef string, m pluginapi.OwnDeviceMessage) error {
	k := a.bul(hedef)
	if k == nil || k.cevrimdisi || hedef == gonderen.id {
		return &pluginapi.APIError{Status: 409, Message: "cihaz yok"}
	}
	a.seq[hedef]++
	m.Seq, m.Device, m.DeviceName, m.At = a.seq[hedef], gonderen.id, gonderen.ad, time.Now().UTC()
	a.kutular[hedef] = append(a.kutular[hedef], m)
	return nil
}

func (s *sahteIstemci) OwnDevices() (pluginapi.OwnDevice, []pluginapi.OwnDevice, error) {
	if s.kendi == nil {
		return pluginapi.OwnDevice{}, nil, &pluginapi.APIError{Status: 404, Message: "yok"}
	}
	a := s.kendi.ag
	a.mu.Lock()
	defer a.mu.Unlock()
	ben := pluginapi.OwnDevice{ID: s.kendi.id, Name: s.kendi.ad, Online: true}
	var liste []pluginapi.OwnDevice
	for _, k := range a.cihazlar {
		if k.id != s.kendi.id {
			liste = append(liste, pluginapi.OwnDevice{ID: k.id, Name: k.ad, Platform: "test", Online: !k.cevrimdisi})
		}
	}
	return ben, liste, nil
}

func (s *sahteIstemci) OwnDeviceSend(device, channel string, payload []byte) error {
	if s.kendi == nil {
		return &pluginapi.APIError{Status: 404, Message: "yok"}
	}
	a := s.kendi.ag
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.teslimEt(s.kendi, device, pluginapi.OwnDeviceMessage{Channel: channel, PayloadB64: base64.StdEncoding.EncodeToString(payload)})
}

func (s *sahteIstemci) OwnDeviceSendFile(device, channel, yol string) error {
	if s.kendi == nil {
		return &pluginapi.APIError{Status: 404, Message: "yok"}
	}
	veri, err := os.ReadFile(yol)
	if err != nil {
		return err
	}
	a := s.kendi.ag
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sinirli > 0 {
		a.sinirli--
		return &pluginapi.APIError{Status: 429, Message: "çok hızlı gönderim"}
	}
	a.sayac++
	kopya := filepath.Join(a.dizin, fmt.Sprintf("%d-%s", a.sayac, filepath.Base(yol)))
	if err := os.WriteFile(kopya, veri, 0o600); err != nil {
		return err
	}
	return a.teslimEt(s.kendi, device, pluginapi.OwnDeviceMessage{Channel: channel, File: kopya, FileName: filepath.Base(yol), Size: int64(len(veri))})
}

func (s *sahteIstemci) OwnDevicePoll(since uint64) ([]pluginapi.OwnDeviceMessage, uint64, error) {
	if s.kendi == nil {
		return nil, since, &pluginapi.APIError{Status: 404, Message: "yok"}
	}
	a := s.kendi.ag
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []pluginapi.OwnDeviceMessage
	for _, m := range a.kutular[s.kendi.id] {
		if m.Seq > since {
			out = append(out, m)
		}
	}
	return out, max(since, a.seq[s.kendi.id]), nil
}

// ─── Test cihazları ─────────────────────────────────────────────────────────

const testCihazGrubu = "a1b2c3d4e5f60718"

type testCihazi struct {
	id, ad, dataDir string
	c               *sahteIstemci
	imlec           uint64
	baslangic       time.Time
	sonuclar        []cihazUygulamaSonucu
	silinen         []string
	hatalar         []string
	tekrar          []string
}

func kendiCihazlarKur(t *testing.T, adlar ...string) []*testCihazi {
	t.Helper()
	ag := &sahteKendiAg{dizin: t.TempDir(), kutular: map[string][]pluginapi.OwnDeviceMessage{}, seq: map[string]uint64{}}
	var out []*testCihazi
	for i, ad := range adlar {
		k := &sahteKendi{ag: ag, id: fmt.Sprintf("%016x", 0xc1000+i), ad: ad}
		ag.cihazlar = append(ag.cihazlar, k)
		out = append(out, &testCihazi{id: k.id, ad: ad, dataDir: t.TempDir(), c: &sahteIstemci{kendi: k}, baslangic: time.Now()})
	}
	return out
}

// isle, cihazın gelen kutusundakileri bir kez işler.
func (d *testCihazi) isle(t *testing.T) int {
	t.Helper()
	msgs, imlec, err := d.c.OwnDevicePoll(d.imlec)
	if err != nil {
		t.Fatal(err)
	}
	d.imlec = imlec
	s := cihazIletileriniIsle(d.c, d.dataDir, "ben", msgs, d.baslangic)
	d.sonuclar = append(d.sonuclar, s.projeler...)
	d.silinen = append(d.silinen, s.silinen...)
	d.hatalar = append(d.hatalar, s.hatalar...)
	d.tekrar = append(d.tekrar, s.tekrar...)
	return len(msgs)
}

// esitle, modelin tikini taklit eder: özeti değişen (ilk turda her) cihaz
// özetini öbürlerine gönderir, gelen kutular boşalana dek işlenir; hiçbir
// özet değişmeyince durur.
func esitle(t *testing.T, cihazlar ...*testCihazi) {
	t.Helper()
	for _, d := range cihazlar {
		d.sonuclar, d.silinen, d.hatalar = nil, nil, nil
	}
	gonderilen := map[*testCihazi]string{}
	for range 10 {
		gitti := false
		for _, d := range cihazlar {
			sayfalar, iz := cihazOzetiHazirla(d.dataDir)
			if gonderilen[d] == iz {
				continue
			}
			gonderilen[d], gitti = iz, true
			for _, o := range cihazlar {
				if o != d {
					if err := cihazOzetiGonder(d.c, o.id, sayfalar, iz, ""); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		if !gitti {
			for _, d := range cihazlar {
				if len(d.hatalar) > 0 {
					t.Fatalf("%s: eşitleme hatası: %v", d.ad, d.hatalar)
				}
			}
			return
		}
		for i := 0; ; i++ {
			if i == 20 {
				t.Fatal("gelen kutular boşalmadı")
			}
			n := 0
			for _, d := range cihazlar {
				n += d.isle(t)
			}
			if n == 0 {
				break
			}
		}
	}
	t.Fatal("eşitleme durulmadı")
}

func (d *testCihazi) proje(t *testing.T, id string) Proje {
	t.Helper()
	p, err := projeOku(d.dataDir, id)
	if err != nil {
		t.Fatalf("%s: proje okunamadı: %v", d.ad, err)
	}
	return p
}

func (d *testCihazi) dosya(t *testing.T, p Proje, ad string) string {
	t.Helper()
	veri, err := os.ReadFile(filepath.Join(p.calismaDizini(d.dataDir), ad))
	if err != nil {
		return ""
	}
	return string(veri)
}

func (d *testCihazi) kaydet(t *testing.T, projeID, dosyaAdi, icerik, mesaj string) string {
	t.Helper()
	p := d.proje(t, projeID)
	dosyaYaz(t, p.calismaDizini(d.dataDir), dosyaAdi, icerik)
	b, err := kayitOlustur(d.dataDir, projeID, "ben", mesaj)
	if err != nil {
		t.Fatalf("%s: kayıt: %v", d.ad, err)
	}
	return b.hash
}

// cihazProjesiKur, A'da bir grup ve iki kayıtlı, iki dallı, etiketli ve bir
// sorunu olan bir proje kurar.
func cihazProjesiKur(t *testing.T, a *testCihazi) Proje {
	t.Helper()
	g := Grup{ID: testCihazGrubu, Ad: "Ekip", Sir: mustSir(t), KurucuAd: "ben", KurucuPeer: pKurucu,
		Uyeler: []Uye{{Ad: "ben", PeerID: pKurucu}}, OlusturmaTS: time.Now().UTC(), Katildi: time.Now().UTC()}
	if err := grupKaydet(a.dataDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(a.dataDir, g.ID, "Uygulama", "")
	if err != nil {
		t.Fatal(err)
	}
	ilk := a.kaydet(t, p.ID, "oku.md", "merhaba\n", "ilk")
	if err := etiketOlusturIslemi(a.dataDir, p.ID, "v1", ilk, "ben", ""); err != nil {
		t.Fatal(err)
	}
	a.kaydet(t, p.ID, "kod.go", "package x\n", "ikinci")
	if err := dalOlusturIslemi(a.dataDir, p.ID, "dev", ilk); err != nil {
		t.Fatal(err)
	}
	if _, err := olayEkle(a.dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "Hata var", Yazar: "ben"}); err != nil {
		t.Fatal(err)
	}
	return a.proje(t, p.ID)
}

// ─── Testler ────────────────────────────────────────────────────────────────

func TestCihazEsitle_YeniCihazGrubuVeProjeyiAlir(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Telefon")
	a, b := c[0], c[1]
	p := cihazProjesiKur(t, a)

	esitle(t, a, b)

	ga, _ := grupOku(a.dataDir, testCihazGrubu)
	gb, err := grupOku(b.dataDir, testCihazGrubu)
	if err != nil || gb.Sir != ga.Sir || gb.Ad != "Ekip" || !gb.Guncelleme.Equal(ga.Guncelleme) {
		t.Fatalf("grup anahtarıyla birlikte gelmeli: %+v %v", gb, err)
	}
	q := b.proje(t, p.ID)
	if q.Ad != "Uygulama" || q.GrupID != testCihazGrubu || q.AktifDal != "ana" ||
		q.Dallar["ana"] != p.Dallar["ana"] || q.Dallar["dev"] != p.Dallar["dev"] || len(q.Dallar) != 2 {
		t.Fatalf("dallar gelmeli: %+v (A: %+v)", q.Dallar, p.Dallar)
	}
	if b.dosya(t, q, "oku.md") != "merhaba\n" || b.dosya(t, q, "kod.go") != "package x\n" {
		t.Fatal("çalışma klasörü etkin dalın son kaydıyla dolmalı")
	}
	if q.Etiketler["v1"].Kayit != p.Etiketler["v1"].Kayit {
		t.Fatalf("etiket gelmeli: %+v", q.Etiketler)
	}
	if len(olayDizini(b.dataDir, p.ID)) != 1 {
		t.Fatal("sorun gelmeli")
	}
	for k := range q.Uzaklar {
		if strings.HasPrefix(k, cihazUzakOneki) {
			t.Fatalf("ayrışma yokken cihaz uzak ucu olmamalı: %v", q.Uzaklar)
		}
	}
	if len(b.sonuclar) == 0 || !b.sonuclar[0].yeni {
		t.Fatalf("yeni proje olarak bildirilmeli: %+v", b.sonuclar)
	}
	if k := cihazKayitlari(b.dataDir)[a.id]; k.SonEsitleme.IsZero() {
		t.Fatal("son eşitleme anı kaydedilmeli")
	}

	// İkinci tur: değişiklik yok, hiçbir şey değişmez.
	esitle(t, a, b)
	if len(a.sonuclar)+len(b.sonuclar) != 0 {
		t.Fatalf("değişiklik yokken eşitleme bir şey değiştirmemeli: %+v %+v", a.sonuclar, b.sonuclar)
	}
}

// Hız sınırına takılan paket kullanıcıya hata olarak gösterilmez; özet
// yeniden gidince karşı taraf eksiği yeniden ister ve alır.
func TestCihazEsitle_HizSiniriSonrakiTurdaTamamlanir(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Telefon")
	a, b := c[0], c[1]
	p := cihazProjesiKur(t, a)
	a.c.kendi.ag.sinirli = 1

	sayfalar, iz := cihazOzetiHazirla(a.dataDir)
	if err := cihazOzetiGonder(a.c, b.id, sayfalar, iz, ""); err != nil {
		t.Fatal(err)
	}
	for b.isle(t)+a.isle(t) > 0 {
	}
	if len(a.hatalar) > 0 || len(b.hatalar) > 0 {
		t.Fatalf("geçici hata gösterilmemeli: %v %v", a.hatalar, b.hatalar)
	}
	if len(a.tekrar) != 1 || a.tekrar[0] != b.id {
		t.Fatalf("paketi gidemeyen cihaz yeniden denenmeli: %v", a.tekrar)
	}
	if _, err := grupOku(b.dataDir, testCihazGrubu); err != nil {
		t.Fatalf("grup iletiyle gelmiş olmalı: %v", err)
	}
	if _, err := projeOku(b.dataDir, p.ID); err == nil {
		t.Fatal("paket gidemediyse proje henüz olmamalı")
	}

	// Sonraki tik: özet yeniden gider, eksik yeniden istenir.
	if err := cihazOzetiGonder(a.c, b.id, sayfalar, iz, ""); err != nil {
		t.Fatal(err)
	}
	for b.isle(t)+a.isle(t) > 0 {
	}
	if q := b.proje(t, p.ID); q.Dallar["ana"] != p.Dallar["ana"] || len(b.hatalar) > 0 {
		t.Fatalf("ikinci turda proje gelmeli: %+v %v", q.Dallar, b.hatalar)
	}

	// Model: yeniden denenecek cihazın gönderim kaydı silinir (sonraki tik özeti yollar).
	m := cihazliModel(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "ben", PeerID: pKurucu}, t.TempDir()), true)
	m.cihaz.gonderilen["00000000000c1001"] = cihazGonderim{iz: "x", an: time.Now()}
	sonuc, _ := m.cihazPollGeldi(cihazPollMsg{islem: cihazIslemSonucu{tekrar: []string{"00000000000c1001"}}})
	if _, ok := sonuc.(model).cihaz.gonderilen["00000000000c1001"]; ok || sonuc.(model).isErr {
		t.Fatal("geçici hatada gönderim kaydı silinmeli, hata gösterilmemeli")
	}
	if !cihazGeciciHata(&pluginapi.APIError{Status: 409}) || cihazGeciciHata(&pluginapi.APIError{Status: 400}) ||
		!cihazOzelligiYok(&pluginapi.APIError{Status: 503}) {
		t.Fatal("hata sınıfları yanlış")
	}
}

func TestCihazEsitle_IleriSarmaAyrismaVeBirlesme(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Dizüstü")
	a, b := c[0], c[1]
	p := cihazProjesiKur(t, a)
	esitle(t, a, b)

	// A ilerler → B ileri sarılır, klasörü güncellenir.
	yeni := a.kaydet(t, p.ID, "oku.md", "merhaba dünya\n", "güncelle")
	esitle(t, a, b)
	q := b.proje(t, p.ID)
	if q.Dallar["ana"] != yeni || b.dosya(t, q, "oku.md") != "merhaba dünya\n" {
		t.Fatalf("B ileri sarılmalı: %s ≠ %s", q.Dallar["ana"], yeni)
	}

	// İki taraf ayrı kayıt yapar → ikisinde de karşının ucu uzak uç olur.
	ua := a.kaydet(t, p.ID, "a.txt", "A\n", "A'da")
	ub := b.kaydet(t, p.ID, "b.txt", "B\n", "B'de")
	esitle(t, a, b)
	pa, pb := a.proje(t, p.ID), b.proje(t, p.ID)
	if pa.Dallar["ana"] != ua || pb.Dallar["ana"] != ub {
		t.Fatal("ayrışmada yerel dal yerinde kalmalı")
	}
	if pa.Uzaklar[cihazUzakOneki+b.id+"/ana"] != ub || pb.Uzaklar[cihazUzakOneki+a.id+"/ana"] != ua {
		t.Fatalf("karşının ucu uzak uç olmalı: A %v · B %v", pa.Uzaklar, pb.Uzaklar)
	}
	if len(b.sonuclar) == 0 || len(b.sonuclar[0].ayrisan) == 0 {
		t.Fatalf("ayrışma bildirilmeli: %+v", b.sonuclar)
	}

	// B birleştirir → A ileri sarılır; iki taraftaki uzak uçlar kalkar.
	bb, err := birlestirIslemi(b.dataDir, p.ID, ua, "ben", "Masaüstü/ana")
	if err != nil || len(bb.catismalar) > 0 {
		t.Fatalf("birleştirme: %v %+v", err, bb)
	}
	esitle(t, a, b)
	pa, pb = a.proje(t, p.ID), b.proje(t, p.ID)
	if pa.Dallar["ana"] != bb.yeniKayit || pb.Dallar["ana"] != bb.yeniKayit {
		t.Fatalf("A birleşime ileri sarılmalı: %s ≠ %s", pa.Dallar["ana"], bb.yeniKayit)
	}
	if a.dosya(t, pa, "b.txt") != "B\n" {
		t.Fatal("A'nın klasörüne B'nin dosyası gelmeli")
	}
	for _, pr := range []Proje{pa, pb} {
		for k := range pr.Uzaklar {
			if strings.HasPrefix(k, cihazUzakOneki) {
				t.Fatalf("birleşmeden sonra cihaz uzak ucu kalmamalı: %v", pr.Uzaklar)
			}
		}
	}
}

func TestCihazEsitle_KaydedilmemisDegisiklikEzilmez(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Dizüstü")
	a, b := c[0], c[1]
	p := cihazProjesiKur(t, a)
	esitle(t, a, b)

	q := b.proje(t, p.ID)
	dosyaYaz(t, q.calismaDizini(b.dataDir), "oku.md", "B'nin kaydedilmemiş işi\n")
	once := q.Dallar["ana"]
	yeni := a.kaydet(t, p.ID, "oku.md", "A'nın değişikliği\n", "A")
	esitle(t, a, b)

	q = b.proje(t, p.ID)
	if q.Dallar["ana"] != once || b.dosya(t, q, "oku.md") != "B'nin kaydedilmemiş işi\n" {
		t.Fatal("kaydedilmemiş değişiklik varken etkin dal ileri sarılmamalı, dosya ezilmemeli")
	}
	if q.Uzaklar[cihazUzakOneki+a.id+"/ana"] != yeni {
		t.Fatalf("A'nın ucu uzak uç olarak kalmalı: %v", q.Uzaklar)
	}
	if len(b.sonuclar) == 0 || b.sonuclar[0].engel == "" {
		t.Fatalf("engel bildirilmeli: %+v", b.sonuclar)
	}
	if bildirim, hata := cihazBildirimi(cihazIslemSonucu{projeler: b.sonuclar, kaynak: map[string]string{p.ID: "Masaüstü"}}); !hata || !strings.Contains(bildirim, "Masaüstü") {
		t.Fatalf("bildirim engeli anlatmalı: %q", bildirim)
	}

	// Değişiklik kaydedilmeden atılınca bir sonraki eşitlemede ileri sarılır.
	dosyaYaz(t, q.calismaDizini(b.dataDir), "oku.md", "merhaba\n")
	esitle(t, a, b)
	if q = b.proje(t, p.ID); q.Dallar["ana"] != yeni || q.Uzaklar[cihazUzakOneki+a.id+"/ana"] != "" {
		t.Fatalf("engel kalkınca ileri sarılmalı ve uzak uç kalkmalı: %v %v", q.Dallar, q.Uzaklar)
	}
}

func TestCihazEsitle_DallarAcilirVeSilinir(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Dizüstü")
	a, b := c[0], c[1]
	p := cihazProjesiKur(t, a)
	esitle(t, a, b)

	// A'da silinen dal, B'de ilerlemediyse B'de de silinir.
	if err := dalSilIslemi(a.dataDir, p.ID, "dev"); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	if _, var_ := b.proje(t, p.ID).Dallar["dev"]; var_ {
		t.Fatal("karşıda silinen dal burada da silinmeli")
	}

	// B'de açılan dal A'da da açılır; A'da silinince geri gelmez ve B'de de
	// silinir.
	if err := dalOlusturIslemi(b.dataDir, p.ID, "deneme", ""); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	if a.proje(t, p.ID).Dallar["deneme"] != p.Dallar["ana"] {
		t.Fatal("karşıda açılan dal burada da açılmalı")
	}
	if err := dalSilIslemi(a.dataDir, p.ID, "deneme"); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	esitle(t, a, b)
	if _, var_ := a.proje(t, p.ID).Dallar["deneme"]; var_ {
		t.Fatal("burada silinen dal geri gelmemeli")
	}
	if _, var_ := b.proje(t, p.ID).Dallar["deneme"]; var_ {
		t.Fatal("ilerlememiş dal karşıda da silinmeli")
	}

	// A'da silinen ama B'de ilerlemiş dal B'de kalır; A'ya uzak uç olarak gelir.
	if err := dalOlusturIslemi(a.dataDir, p.ID, "x", ""); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	ileri := kaydet(t, b.dataDir, p.ID, b.proje(t, p.ID).calismaDizini(b.dataDir), b.proje(t, p.ID).Dallar["x"], "x'te")
	if _, err := projeyiDegistir(b.dataDir, p.ID, func(q *Proje) error { q.Dallar["x"] = ileri; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := dalSilIslemi(a.dataDir, p.ID, "x"); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	if b.proje(t, p.ID).Dallar["x"] != ileri {
		t.Fatal("ilerlemiş dal karşıda silindi diye silinmemeli")
	}
	pa := a.proje(t, p.ID)
	if _, var_ := pa.Dallar["x"]; var_ || pa.Uzaklar[cihazUzakOneki+b.id+"/x"] != ileri {
		t.Fatalf("silinen dal geri gelmemeli, yeni kayıtlar uzak uç olmalı: %v %v", pa.Dallar, pa.Uzaklar)
	}
	// Uzak uç sonraki eşitlemelerde de görünür kalır.
	if err := dalOlusturIslemi(b.dataDir, p.ID, "y", ""); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	if pa := a.proje(t, p.ID); pa.Uzaklar[cihazUzakOneki+b.id+"/x"] != ileri || pa.Dallar["y"] == "" {
		t.Fatalf("uzak uç sonraki eşitlemede kaybolmamalı: %v %v", pa.Dallar, pa.Uzaklar)
	}
}

func TestCihazEsitle_GruptanCikmaVeYenidenKatilma(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Dizüstü")
	a, b := c[0], c[1]
	cihazProjesiKur(t, a)
	esitle(t, a, b)

	if err := grupSil(a.dataDir, testCihazGrubu); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	if _, err := grupOku(b.dataDir, testCihazGrubu); err == nil {
		t.Fatal("bir cihazda çıkılan grup öbüründe de silinmeli")
	}
	if len(b.silinen) != 1 {
		t.Fatalf("silinen grup bildirilmeli: %v", b.silinen)
	}
	esitle(t, a, b)
	if _, err := grupOku(a.dataDir, testCihazGrubu); err == nil {
		t.Fatal("silinen grup geri gelmemeli")
	}

	// B'de yeniden katılma (davet kabulü) çıkmayı geçersiz kılar.
	g := Grup{ID: testCihazGrubu, Ad: "Ekip", Sir: mustSir(t), KurucuAd: "ben", KurucuPeer: pKurucu,
		Uyeler: []Uye{{Ad: "ben", PeerID: pKurucu}}, Katildi: time.Now().UTC().Add(time.Second)}
	if err := grupKaydet(b.dataDir, g); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	if ga, err := grupOku(a.dataDir, testCihazGrubu); err != nil || ga.Sir != g.Sir {
		t.Fatalf("yeniden katılınan grup gelmeli: %v", err)
	}
}

func TestCihazEsitle_GruptaSonDegisenKazanir(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Dizüstü")
	a, b := c[0], c[1]
	cihazProjesiKur(t, a)
	esitle(t, a, b)

	g, _ := grupOku(a.dataDir, testCihazGrubu)
	g.ImzaZorunlu = true
	if err := grupKaydet(a.dataDir, g); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	gb, _ := grupOku(b.dataDir, testCihazGrubu)
	gb.Ad = "Yeni Ad"
	if err := grupKaydet(b.dataDir, gb); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	for _, d := range []*testCihazi{a, b} {
		if g, _ := grupOku(d.dataDir, testCihazGrubu); g.Ad != "Yeni Ad" || g.ImzaZorunlu {
			t.Fatalf("%s: son değişen kayıt (B) kazanmalı: %+v", d.ad, g)
		}
	}
}

func TestCihazEsitle_OlayVeEtiketlerIkiYonlu(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Dizüstü")
	a, b := c[0], c[1]
	p := cihazProjesiKur(t, a)
	esitle(t, a, b)

	if _, err := olayEkle(b.dataDir, p.ID, Olay{Tur: olaySorun, Baslik: "B'de açıldı", Yazar: "ben"}); err != nil {
		t.Fatal(err)
	}
	if err := etiketOlusturIslemi(b.dataDir, p.ID, "v2", p.Dallar["ana"], "ben", ""); err != nil {
		t.Fatal(err)
	}
	esitle(t, a, b)
	if n := len(olayDizini(a.dataDir, p.ID)); n != 2 {
		t.Fatalf("B'de açılan sorun A'ya gelmeli: %d olay", n)
	}
	if a.proje(t, p.ID).Etiketler["v2"].Kayit != p.Dallar["ana"] {
		t.Fatal("B'deki etiket A'ya gelmeli")
	}
}

func TestCihazOzetSayfalari_SinirAltinda(t *testing.T) {
	var projeler []cihazProjeKaydi
	for i := range 400 {
		k := cihazProjeKaydi{ID: fmt.Sprintf("%016x", i), GrupID: testCihazGrubu, Ad: "p", Dallar: map[string]string{}}
		for j := range 5 {
			k.Dallar[fmt.Sprintf("dal%d", j)] = strings.Repeat("a", 64)
		}
		projeler = append(projeler, k)
	}
	silinen := map[string]time.Time{"0000000000000001": time.Now()}
	sayfalar := cihazOzetSayfalari([]cihazGrupOzeti{{ID: testCihazGrubu, Ozet: "x"}}, silinen, projeler)
	if len(sayfalar) < 2 {
		t.Fatalf("özet bölünmeli: %d sayfa", len(sayfalar))
	}
	toplam := 0
	for i, s := range sayfalar {
		s.Iz, s.Bildigi = strings.Repeat("f", 32), strings.Repeat("e", 32)
		veri, _ := json.Marshal(s)
		if len(veri) > cihazAzamiIleti {
			t.Fatalf("%d. sayfa sınırı aşıyor: %d", i, len(veri))
		}
		if i > 0 && (len(s.Gruplar) > 0 || len(s.Silinen) > 0) {
			t.Fatal("gruplar ve silinenler ilk sayfada olmalı")
		}
		toplam += len(s.Projeler)
	}
	if toplam != len(projeler) {
		t.Fatalf("bütün projeler gitmeli: %d/%d", toplam, len(projeler))
	}
}

func TestCihazPaketAdiAyristir(t *testing.T) {
	if g, p, ok := cihazPaketAdiAyristir("dxc-a1b2c3d4e5f60718-0123456789abcdef-17.pack"); !ok || g != testCihazGrubu || p != "0123456789abcdef" {
		t.Fatal("geçerli ad ayrışmalı")
	}
	for _, ad := range []string{"projeag-a1b2c3d4e5f60718-0123456789abcdef-1.pack", "dxc-../x-0123456789abcdef-1.pack",
		"dxc-A1B2C3D4E5F60718-0123456789abcdef-1.pack", "dxc-a1b2c3d4e5f60718-0123456789abcdef.pack"} {
		if _, _, ok := cihazPaketAdiAyristir(ad); ok {
			t.Errorf("geçersiz ad kabul edildi: %s", ad)
		}
	}
}

func TestCihaz_EskiANDdeOzellikKapanir(t *testing.T) {
	m := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "ben", PeerID: pKurucu}, t.TempDir())
	cmd := m.cihazBaslat()
	if cmd == nil {
		t.Fatal("açılışta kendi cihazlar yoklanmalı")
	}
	y, sonraki := m.cihazTikGeldi(cmd().(cihazTikSonucu))
	if sonraki != nil || y.(model).cihazGorunur() || m.cihaz.durum != cihazKapali {
		t.Fatal("eski AND'da özellik kapanmalı ve yoklama durmalı")
	}
	if m.cihazBaslat() != nil || m.cihazHemenEsitle(true) != nil {
		t.Fatal("kapalı özellik yeniden başlamamalı")
	}
}

func TestCihaz_TikOzetiGonderirVeYanitKurali(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Dizüstü")
	a, b := c[0], c[1]
	cihazProjesiKur(t, a)
	m := newModel(a.c, pluginapi.IdentityInfo{Name: "ben", PeerID: pKurucu}, a.dataDir)

	y, _ := m.cihazTikGeldi(m.cihazBaslat()().(cihazTikSonucu))
	m = y.(model)
	if !m.cihazGorunur() || len(m.cihaz.cevrimiciCihazlar()) != 1 || m.cihaz.sonIz == "" {
		t.Fatalf("cihaz listesi ve iz alınmalı: %+v", m.cihaz)
	}
	if _, ok := m.cihaz.gonderilen[b.id]; !ok || b.isle(t) == 0 {
		t.Fatal("özet çevrimiçi cihaza gitmeli")
	}
	if cihazKayitlari(a.dataDir)[b.id].Ad != "Dizüstü" {
		t.Fatal("cihazın adı kaydedilmeli")
	}
	if ad := m.uyeAdi(cihazUzakOneki + b.id); !strings.Contains(ad, "Dizüstü") {
		t.Fatalf("cihaz uzak ucunun adı görünmeli: %q", ad)
	}

	// Değişmeyen özet yeniden gitmez.
	sonuc := cihazTikCmd(a.c, a.dataDir, m.cihaz.gonderilen, nil, false)().(cihazTikSonucu)
	if len(sonuc.gonderilen) != 0 {
		t.Fatal("değişmeyen özet yeniden gönderilmemeli")
	}

	// Karşı taraf bizim son özetimizi biliyorsa yanıt gerekmez; bilmiyorsa
	// (ör. yeni açıldı) özet yeniden gönderilir.
	m.cihaz.tikSuruyor = true // zamanlayıcıyı tetiklemesin
	y, _ = m.cihazPollGeldi(cihazPollMsg{islem: cihazIslemSonucu{ozetler: []cihazOzetBilgisi{{cihaz: b.id, iz: "x", bildigi: m.cihaz.sonIz}}}})
	m = y.(model)
	if _, ok := m.cihaz.gonderilen[b.id]; !ok || m.cihaz.tekrar {
		t.Fatal("güncel karşı tarafa yanıt gönderilmemeli")
	}
	y, _ = m.cihazPollGeldi(cihazPollMsg{islem: cihazIslemSonucu{ozetler: []cihazOzetBilgisi{{cihaz: b.id, iz: "y", bildigi: ""}}}})
	m = y.(model)
	if _, ok := m.cihaz.gonderilen[b.id]; ok || !m.cihaz.tekrar || m.cihaz.alinan[b.id] != "y" {
		t.Fatal("bizi bilmeyen karşı tarafa özet yeniden gitmeli")
	}
}

// cihazliModel, m'nin kendi cihazları görünen bir kopyasıdır (dil ve görünüm
// testleri için): cihazlarla, biri çevrimiçi ve eşitlenmiş; ya da cihazsız.
func cihazliModel(m model, cihazlarla bool) model {
	d := &cihazDurumu{durum: cihazAcik, ben: pluginapi.OwnDevice{ID: "00000000000c1000", Online: true},
		kayitlar: map[string]cihazKaydi{}, gonderilen: map[string]cihazGonderim{}, alinan: map[string]string{}}
	if cihazlarla {
		d.cihazlar = []pluginapi.OwnDevice{{ID: "00000000000c1001", Name: "Pixel 8", Online: true}, {ID: "00000000000c1002", Name: "ThinkPad"}}
		d.kayitlar["00000000000c1001"] = cihazKaydi{Ad: "Pixel 8", SonEsitleme: simdi().Add(-2 * time.Minute)}
	}
	m.cihaz = d
	return m
}

func TestCihaz_Gorunumler(t *testing.T) {
	m := newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "ben", PeerID: pKurucu}, t.TempDir())
	m.w, m.h = 140, 40
	if strings.Contains(ekranMetni(t, m), "Cihazlar") {
		t.Fatal("özellik kapalıyken (eski AND) cihaz satırı görünmemeli")
	}
	m.arayuzKipi = true
	if _, ok := arayuztest.Bul(m.Arayuz(), "cihazlar"); ok {
		t.Fatal("özellik kapalıyken Cihazlarım bölümü görünmemeli")
	}

	m = cihazliModel(m, true)
	liste, ok := arayuztest.Bul(m.Arayuz(), "cihazlar")
	if !ok || len(liste.Ogeler) != 2 || liste.Ogeler[0].Baslik != "Pixel 8" || !liste.Ogeler[1].Soluk ||
		!strings.Contains(liste.Ogeler[0].Alt, "son eşitleme") {
		t.Fatalf("cihazlar listelenmeli: %+v", liste.Ogeler)
	}
	if d, ok := arayuztest.Bul(m.Arayuz(), "cihazEsitle"); !ok || d.DevreDisi {
		t.Fatal("çevrimiçi cihaz varken Şimdi eşitle açık olmalı")
	}
	y, cmd := m.olayIsle(arayuz.Olay{ID: "cihazEsitle"})
	if cmd == nil || !y.(model).cihaz.esitleniyor || !y.(model).cihaz.tikSuruyor {
		t.Fatal("Şimdi eşitle tiki başlatmalı")
	}

	m.arayuzKipi = false
	if metin := ekranMetni(t, m); !strings.Contains(metin, "Cihazlar") || !strings.Contains(metin, "cihazlarla eşitle") {
		t.Fatalf("terminal özetinde cihaz satırı ve kısayolu olmalı:\n%s", metin)
	}
	bos := cihazliModel(m, false)
	bos.arayuzKipi = true
	if d, ok := arayuztest.Bul(bos.Arayuz(), "cihazEsitle"); !ok || !d.DevreDisi {
		t.Fatal("çevrimiçi cihaz yokken Şimdi eşitle kapalı olmalı")
	}
}

func TestCihazIletileriniIsle_CokSayfaliOzetIstekleriniPaylasir(t *testing.T) {
	c := kendiCihazlarKur(t, "Masaüstü", "Telefon")
	a, b := c[0], c[1]
	iz := "iz1234567890abcd"
	s1 := cihazMesaji{
		V:       cihazSurumu,
		Tur:     cihazOzet,
		Iz:      iz,
		Gruplar: []cihazGrupOzeti{{ID: testCihazGrubu, Ozet: "ozet1"}},
	}
	projeID := "0123456789abcdef"
	s2 := cihazMesaji{
		V:   cihazSurumu,
		Tur: cihazOzet,
		Iz:  iz,
		Projeler: []cihazProjeKaydi{{
			ID:       projeID,
			GrupID:   testCihazGrubu,
			Ad:       "Çok Sayfalı Proje",
			AktifDal: "ana",
			Dallar:   map[string]string{"ana": ""},
		}},
	}
	d1, _ := json.Marshal(s1)
	d2, _ := json.Marshal(s2)
	msgs := []pluginapi.OwnDeviceMessage{
		{Seq: 1, Channel: cihazKanali, Device: a.id, DeviceName: a.ad, At: time.Now().UTC(), PayloadB64: base64.StdEncoding.EncodeToString(d1)},
		{Seq: 2, Channel: cihazKanali, Device: a.id, DeviceName: a.ad, At: time.Now().UTC(), PayloadB64: base64.StdEncoding.EncodeToString(d2)},
	}
	_ = cihazIletileriniIsle(b.c, b.dataDir, "Telefon", msgs, time.Now().UTC().Add(-time.Minute))

	var istendiGrup, istendiProje bool
	ag := a.c.kendi.ag
	ag.mu.Lock()
	kutu := ag.kutular[a.id]
	ag.mu.Unlock()
	for _, m := range kutu {
		var cm cihazMesaji
		if json.Unmarshal(m.Veri(), &cm) != nil || cm.Tur != cihazIste {
			continue
		}
		for _, g := range cm.IsteGrup {
			if g == testCihazGrubu {
				istendiGrup = true
			}
		}
		for _, p := range cm.IsteProje {
			if p.ID == projeID {
				istendiProje = true
			}
		}
	}
	if !istendiGrup || !istendiProje {
		t.Fatalf("çok sayfalı özette grup (%v) ve ikinci sayfadaki proje (%v) birlikte istenmeli", istendiGrup, istendiProje)
	}
}
