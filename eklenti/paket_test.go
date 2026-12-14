package eklenti

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/pluginapi"
)

// TestPaket_ArtimliGonderimDegismeyenleriTasimaz: karşı tarafın bildiği bir
// kayıttan sonraki paket, yalnızca yeni kaydı, yeni ağacı ve değişen dosyayı
// taşır — değişmeyen dosyalar (bilinen kaydın ağacındakiler) yeniden gitmez.
func TestPaket_ArtimliGonderimDegismeyenleriTasimaz(t *testing.T) {
	dataDir, projeID, calisma := yeniTestProjesi(t)
	yazDosya(t, calisma, "a.txt", "bir\n")
	yazDosya(t, calisma, "b.txt", "iki\n")
	yazDosya(t, calisma, "c.txt", "üç\n")
	k1 := kaydet(t, dataDir, projeID, calisma, "", "ilk")
	yazDosya(t, calisma, "b.txt", "iki — değişti\n")
	k2 := kaydet(t, dataDir, projeID, calisma, k1, "ikinci")
	yazDosya(t, calisma, "c.txt", "üç — değişti\n")
	k3 := kaydet(t, dataDir, projeID, calisma, k2, "üçüncü")

	bilinen := atalariTopla(dataDir, projeID, k1)
	_, n, err := paketOlustur(dataDir, projeID, paketManifest{Dal: "ana", HeadHash: k3}, bilinen)
	if err != nil {
		t.Fatal(err)
	}
	if n != 6 { // iki kayıt + iki ağaç + iki değişen blob
		t.Fatalf("artımlı paket %d nesne taşıyor, 6 bekleniyordu", n)
	}
	// Hiçbir şey bilinmiyorsa her şey gider.
	if _, n, err := paketOlustur(dataDir, projeID, paketManifest{Dal: "ana", HeadHash: k3}, nil); err != nil || n != 11 {
		t.Fatalf("tam paket %d nesne, %v", n, err)
	}
}

// buyukMetin, gzip'in kolay sıkıştıramadığı, ortasındaki tek satırı farklı
// büyük bir metindir.
func buyukMetin(orta string) string {
	var b strings.Builder
	for i := range 2000 {
		if i == 1000 {
			b.WriteString(orta + "\n")
			continue
		}
		fmt.Fprintf(&b, "satır %d: %x\n", i, sha256.Sum256([]byte{byte(i), byte(i >> 8)}))
	}
	return b.String()
}

// paketGirdileri, açık (şifresi çözülmüş) bir paketin girdi adlarıdır.
func paketGirdileri(t *testing.T, paket []byte) []string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(paket))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var adlar []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return adlar
		}
		if err != nil {
			t.Fatal(err)
		}
		adlar = append(adlar, hdr.Name)
	}
}

func deltaSayisi(adlar []string) int {
	n := 0
	for _, a := range adlar {
		if strings.HasSuffix(a, deltaEki) {
			n++
		}
	}
	return n
}

// deltaliProje, büyük bir dosyası ve küçük bir dosyası iki kayıtta değişen
// bir projedir.
func deltaliProje(t *testing.T) (dataDir, projeID, k1, k2 string) {
	t.Helper()
	dataDir, projeID, calisma := yeniTestProjesi(t)
	yazDosya(t, calisma, "veri.txt", buyukMetin("eski satır"))
	yazDosya(t, calisma, "kucuk.txt", "küçük\n")
	yazDosya(t, calisma, "sabit.txt", buyukMetin("hiç değişmez"))
	k1 = kaydet(t, dataDir, projeID, calisma, "", "ilk")
	yazDosya(t, calisma, "veri.txt", buyukMetin("yeni satır"))
	yazDosya(t, calisma, "kucuk.txt", "küçük değişti\n")
	k2 = kaydet(t, dataDir, projeID, calisma, k1, "ikinci")
	return dataDir, projeID, k1, k2
}

// TestPaket_DeltaIleGonderim: değişen büyük dosya, alıcının bildiği eski
// sürümüne göre delta olarak gider; paket küçülür ve alıcıda bütün nesneler
// birebir kurulur.
func TestPaket_DeltaIleGonderim(t *testing.T) {
	dataDir, projeID, k1, k2 := deltaliProje(t)
	ilk, _, err := paketOlustur(dataDir, projeID, paketManifest{Dal: "ana", HeadHash: k1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	alan := t.TempDir()
	if _, _, err := paketUygula(alan, projeID, ilk); err != nil {
		t.Fatal(err)
	}

	bilinen := atalariTopla(dataDir, projeID, k1)
	man := paketManifest{Dal: "ana", HeadHash: k2}
	tam, nTam, err := paketYap(dataDir, projeID, man, bilinen, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	deltali, n, err := paketYap(dataDir, projeID, man, bilinen, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 || nTam != 4 { // kayıt + ağaç + iki değişen dosya
		t.Fatalf("nesne sayısı %d / %d, 4 bekleniyordu", n, nTam)
	}
	if d := deltaSayisi(paketGirdileri(t, deltali)); d != 1 { // küçük dosya tam gider
		t.Fatalf("%d delta girdisi, 1 bekleniyordu", d)
	}
	if deltaSayisi(paketGirdileri(t, tam)) != 0 {
		t.Fatal("deltasız pakette delta girdisi var")
	}
	if len(deltali)*4 > len(tam) {
		t.Errorf("deltalı paket %d bayt, tam paket %d bayt — beklenen kazanç yok", len(deltali), len(tam))
	}

	if _, sayac, err := paketUygula(alan, projeID, deltali); err != nil || sayac != 4 {
		t.Fatalf("uygula: %d nesne, %v", sayac, err)
	}
	c, err := commitOku(alan, projeID, k2)
	if err != nil {
		t.Fatal(err)
	}
	agac, err := agacOku(alan, projeID, c.Agac)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range agac.Girdiler {
		got, err := nesneHamOku(alan, projeID, g.Hash)
		want, _ := nesneHamOku(dataDir, projeID, g.Hash)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s alıcıda kurulmadı: %v", g.Yol, err)
		}
	}
}

// TestPaket_DeltaTabaniYoksaHata: tabanı olmayan bir alıcı paketi sessizce
// eksik uygulamaz, hata verir.
func TestPaket_DeltaTabaniYoksaHata(t *testing.T) {
	dataDir, projeID, k1, k2 := deltaliProje(t)
	deltali, _, err := paketYap(dataDir, projeID, paketManifest{Dal: "ana", HeadHash: k2}, atalariTopla(dataDir, projeID, k1), nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := paketUygula(t.TempDir(), projeID, deltali); err == nil || !strings.Contains(err.Error(), "delta tabanı") {
		t.Fatalf("tabansız delta: %v", err)
	}
}

// TestPaket_BozukDeltaAtlanir: kurulamayan ya da hash'i tutmayan delta
// girdileri, bozuk tam girdiler gibi atlanır.
func TestPaket_BozukDeltaAtlanir(t *testing.T) {
	dataDir, projeID, k1, _ := deltaliProje(t)
	c, _ := commitOku(dataDir, projeID, k1)
	agac, _ := agacOku(dataDir, projeID, c.Agac)
	taban := agac.Girdiler[slices.IndexFunc(agac.Girdiler, func(g AgacGirdi) bool { return g.Yol == "veri.txt" })].Hash
	tabanHam, _ := nesneHamOku(dataDir, projeID, taban)
	baska := append([]byte{'B'}, "başka içerik\n"...)
	hedef := fmt.Sprintf("%x", sha256.Sum256(append([]byte{'B'}, "beklenen\n"...)))

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	yaz := func(ad string, veri []byte) {
		if err := tw.WriteHeader(&tar.Header{Name: ad, Size: int64(len(veri)), Mode: 0o600}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(veri); err != nil {
			t.Fatal(err)
		}
	}
	yaz(hedef+deltaEki, append([]byte(taban), 0xff, 0xff))                       // kurulamaz
	yaz(hedef+deltaEki, append([]byte(taban), deltaOlustur(tabanHam, baska)...)) // hash tutmaz
	yaz(strings.Repeat("g", 64)+deltaEki, append([]byte(taban), 1, 2, 3))        // ad hash değil
	yaz(hedef+deltaEki, []byte("kısa"))                                          // taban yok
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if _, sayac, err := paketUygula(dataDir, projeID, buf.Bytes()); err != nil || sayac != 0 {
		t.Fatalf("bozuk deltalar: %d nesne, %v", sayac, err)
	}
	if nesneVarMi(dataDir, projeID, hedef) {
		t.Fatal("bozuk delta depoya yazıldı")
	}
}

// TestPaket_DeltaYalnizcaBildirenUyeye: delta yalnızca "delta" yeteneğini
// bildiren üyeye gider; üye olmayanın bildirimi kaydedilmez, bildirmeyi
// bırakan üyeye (eski sürüme dönen) yeniden tam nesne gider.
func TestPaket_DeltaYalnizcaBildirenUyeye(t *testing.T) {
	dataDir := t.TempDir()
	hedef := Uye{Ad: "ayşe", PeerID: pUye}
	g := testGrubu(t, dataDir, hedef)
	p, err := projeOlustur(dataDir, g.ID, "proje", "")
	if err != nil {
		t.Fatal(err)
	}
	calisma := projeCalismaDizini(dataDir, p.ID)
	yazDosya(t, calisma, "veri.txt", buyukMetin("eski satır"))
	k1 := kaydet(t, dataDir, p.ID, calisma, "", "ilk")
	yazDosya(t, calisma, "veri.txt", buyukMetin("yeni satır"))
	p.Dallar["ana"] = kaydet(t, dataDir, p.ID, calisma, k1, "ikinci")
	if err := projeKaydet(dataDir, p); err != nil {
		t.Fatal(err)
	}
	c := &dosyaYakalayan{}
	gonder := func() int {
		t.Helper()
		q, _ := projeOku(dataDir, p.ID)
		q.Gonderilen = nil // her gönderim k1'i bilen üyeye ilk kez gidiyormuş gibi
		if err := projeKaydet(dataDir, q); err != nil {
			t.Fatal(err)
		}
		if _, err := pushYap(c, dataDir, g, q, hedef, k1); err != nil {
			t.Fatal(err)
		}
		acik, err := sirliCoz(g.Sir, c.dosyalar[len(c.dosyalar)-1])
		if err != nil {
			t.Fatal(err)
		}
		return deltaSayisi(paketGirdileri(t, acik))
	}
	if d := gonder(); d != 0 {
		t.Fatalf("yetenek bildirmemiş üyeye %d delta gitti", d)
	}
	uyeYetenekleriniAl(dataDir, g.ID, pUye, []string{yetenekDelta, "gelecekte-bir-yetenek", yetenekDelta})
	if got := esYetenekleriOku(dataDir)[pUye]; !slices.Equal(got, []string{yetenekDelta}) {
		t.Fatalf("kaydedilen yetenekler %v", got)
	}
	if d := gonder(); d != 1 {
		t.Fatalf("deltayı bildiren üyeye %d delta gitti", d)
	}
	uyeYetenekleriniAl(dataDir, g.ID, "12D3KooWyabanci", []string{yetenekDelta})
	if _, ok := esYetenekleriOku(dataDir)["12D3KooWyabanci"]; ok {
		t.Fatal("grubun üyesi olmayanın yeteneği kaydedildi")
	}
	uyeYetenekleriniAl(dataDir, g.ID, pUye, nil)
	if _, ok := esYetenekleriOku(dataDir)[pUye]; ok {
		t.Fatal("yeteneği bildirmeyen üyenin kaydı silinmedi")
	}
	if d := gonder(); d != 0 {
		t.Fatalf("eski sürüme dönen üyeye %d delta gitti", d)
	}
	// Gönderim bildirimi bu sürümün yeteneklerini taşır.
	son := c.dogrudan[len(c.dogrudan)-1]
	z, ok := zarfCoz(strings.SplitN(son, "|", 2)[1])
	var bp pushBildirPayload
	if !ok || json.Unmarshal(z.Payload, &bp) != nil || !slices.Equal(bp.Yetenekler, deltaxYetenekleri) {
		t.Fatalf("gönderim bildirimi %q", son)
	}
}

// TestZarfIsle_CekIstegiYetenekleriKaydeder: üyenin çek isteğindeki
// yetenekler kaydedilir ve yanıt paketi onlara göre hazırlanır; çek isteği
// de bu sürümün yeteneklerini taşır.
func TestZarfIsle_CekIstegiYetenekleriKaydeder(t *testing.T) {
	dataDir := t.TempDir()
	isteyen := Uye{Ad: "isteyen", PeerID: pDavetli}
	g := testGrubu(t, dataDir, isteyen)
	p, err := projeOlustur(dataDir, g.ID, "proje", "")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(pullIstekPayload{Dal: "ana", Isteyen: isteyen, Yetenekler: []string{yetenekDelta}})
	m := model{dataDir: dataDir, identity: pluginapi.IdentityInfo{PeerID: pKurucu}}
	m.zarfIsle(kontrolZarfi{Tip: mPullIstek, GrupID: g.ID, ProjeID: p.ID, Payload: payload}, isteyen.PeerID, time.Now())
	if !esDeltaAlirMi(dataDir, isteyen.PeerID) {
		t.Fatal("çek isteğindeki yetenek kaydedilmedi")
	}
	bildir, _ := json.Marshal(pushBildirPayload{Dal: "ana", NesneSayisi: 1})
	m.zarfIsle(kontrolZarfi{Tip: mPushBildir, GrupID: g.ID, ProjeID: p.ID, Payload: bildir}, isteyen.PeerID, time.Now())
	if esDeltaAlirMi(dataDir, isteyen.PeerID) {
		t.Fatal("yeteneksiz gönderim bildirimi kaydı silmedi")
	}

	c := &sahteIstemci{}
	if err := pullIste(c, isteyen, g, p, Uye{Ad: "kurucu", PeerID: pKurucu}); err != nil {
		t.Fatal(err)
	}
	z, ok := zarfCoz(strings.SplitN(c.dogrudan[0], "|", 2)[1])
	var pp pullIstekPayload
	if !ok || json.Unmarshal(z.Payload, &pp) != nil || !slices.Equal(pp.Yetenekler, deltaxYetenekleri) {
		t.Fatalf("çek isteği %q", c.dogrudan[0])
	}
}
