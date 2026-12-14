package eklenti

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/pluginapi"
)

// saTestModeli, kataloğu açık ve şifreli aynası kurulu bir modeldir. Giden
// kuyruk gönderime alınmaz: testler iletileri kuyruktan okur.
func saTestModeli(t *testing.T, ben testKimligi) (model, *sahteIstemci) {
	t.Helper()
	m, c := katalogModeli(t, ben)
	m.sa = yeniSAyna(m.dataDir, simdi())
	m.katAg.gonderiliyor = true
	return m, c
}

// saGrubu, kurucu ve bir üyeden oluşan grubu verilen modellerin diskine yazar.
func saGrubu(t *testing.T, kurucu, uye testKimligi, modeller ...*model) Grup {
	t.Helper()
	g := Grup{ID: "0123456789abcdef", Ad: "Ekip", Sir: mustSir(t), KurucuAd: "kurucu", KurucuPeer: kurucu.peerID,
		Uyeler: []Uye{{Ad: "kurucu", PeerID: kurucu.peerID}, {Ad: "ayşe", PeerID: uye.peerID}}}
	for _, m := range modeller {
		if err := grupKaydet(m.dataDir, g); err != nil {
			t.Fatal(err)
		}
		m.gruplar = gruplariListele(m.dataDir)
		gg := g
		m.aktifGrup = &gg
	}
	return g
}

// saKuyruktan, kuyruktaki iletileri döner ve kuyruğu boşaltır.
func saKuyruktan(t *testing.T, m model) (hedefler []string, iletiler []katalogMesaji) {
	t.Helper()
	hedefler, iletiler = kuyruktakiler(t, m.katAg)
	m.katAg.kuyruk = nil
	return hedefler, iletiler
}

// saIlet, gönderenin kuyruğundaki alıcıya giden şifreli ayna iletilerini
// alıcıya işletir (diğerleri atılır).
func saIlet(t *testing.T, gonderen model, alici model, an time.Time) (model, []tea.Cmd) {
	t.Helper()
	hedefler, iletiler := saKuyruktan(t, gonderen)
	var cmds []tea.Cmd
	for i, km := range iletiler {
		if hedefler[i] != alici.identity.PeerID || !sAynaTuruMu(km.T) {
			continue
		}
		var cmd tea.Cmd
		alici, cmd = alici.sAynaIletisiIsle(km, gonderen.identity.PeerID, gonderen.identity.Name, true, an)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return alici, cmds
}

// saDosyaAktar, gönderenin AND'ının gönderdiği son dosyayı alıcıya indirir:
// önce sorulmadan verilen onay, kabul edildiyse dosyanın işlenmesi.
func saDosyaAktar(t *testing.T, gc *sahteIstemci, gonderen string, alici model, ac *sahteIstemci) (model, tea.Cmd, bool) {
	t.Helper()
	if len(gc.dosyalar) == 0 {
		t.Fatal("gönderilen dosya yok")
	}
	d := gc.dosyalar[len(gc.dosyalar)-1]
	gc.dosyalar = gc.dosyalar[:len(gc.dosyalar)-1]
	req := pluginapi.FileConsentReq{TransferID: "aktarim", Filename: d.ad, SenderID: gonderen, Size: int64(len(d.veri))}
	cmd, ok := alici.saDosyaOnayi(req)
	if !ok || cmd == nil {
		t.Fatalf("%s şifreli ayna dosyası sayılmadı", d.ad)
	}
	cmd()
	if son := ac.onaylar[len(ac.onaylar)-1]; son != "aktarim|true" {
		return alici, nil, false
	}
	yol := filepath.Join(t.TempDir(), d.ad)
	if err := os.WriteFile(yol, d.veri, 0o600); err != nil {
		t.Fatal(err)
	}
	alici, cmd, ok = alici.saDosyaGeldi(pluginapi.FileMsg{From: gonderen, Filename: d.ad, SavePath: yol, Size: int64(len(d.veri))})
	if !ok {
		t.Fatalf("%s işlenmedi", d.ad)
	}
	return alici, cmd, true
}

// saKayit, projenin çalışma klasörüne bir dosya yazıp kayıt oluşturur.
func saKayit(t *testing.T, dataDir string, p Proje, icerik string) string {
	t.Helper()
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", icerik)
	k, err := kayitOlustur(dataDir, p.ID, "kurucu", icerik)
	if err != nil {
		t.Fatal(err)
	}
	return k.hash
}

func TestSAyna_CerceveVeDosyaAdi(t *testing.T) {
	an := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	b := saPaketBasligi{Proje: "0123456789abcdef", Ad: "Kod", Yukleyen: pKurucu, Zaman: an}
	veri, err := saPaketKodla(b, []byte("tar-govdesi"))
	if err != nil {
		t.Fatal(err)
	}
	gb, govde, err := saPaketCoz(veri)
	if err != nil || gb != b || string(govde) != "tar-govdesi" {
		t.Fatalf("gidiş-dönüş: %+v %q %v", gb, govde, err)
	}
	bozuk := append([]byte("DXSAP2\n"), veri[len(saPaketBuyusu):]...)
	if _, _, err := saPaketCoz(bozuk); err == nil {
		t.Error("yanlış büyü kabul edildi")
	}
	if _, _, err := saPaketCoz(veri[:len(saPaketBuyusu)+2]); err == nil {
		t.Error("kısa çerçeve kabul edildi")
	}
	buyuk, _ := saCerceve(saPaketBuyusu, strings.Repeat("x", saPaketBaslikSiniri+1), nil)
	if _, _, err := saPaketCoz(buyuk); err == nil {
		t.Error("sınırı aşan başlık kabul edildi")
	}

	ad := saDosyaAdi(saYuklemeOneki, "0123456789abcdef")
	if g, ok := saDosyaAyristir(ad, saYuklemeOneki); !ok || g != "0123456789abcdef" {
		t.Fatalf("%s ayrıştırılamadı", ad)
	}
	for _, kotu := range []string{"aynaya-0123456789abcdef.pack", "aynaya-../../x-0123456789abcdef.pack",
		"aynadan-0123456789abcdef-0123456789abcdef.pack", "aynaya-0123456789ABCDEF-0123456789abcdef.pack"} {
		if _, ok := saDosyaAyristir(kotu, saYuklemeOneki); ok {
			t.Errorf("%s kabul edildi", kotu)
		}
	}
}

func TestSAyna_YuklemeYalnizcaUyedenVeAlanVarsa(t *testing.T) {
	dataDir := t.TempDir()
	kurucu, uye, yabanci := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	b, err := barindirmayiBaslat(dataDir, aynaIstegi{Grup: "0123456789abcdef", Ad: "Ekip", Isteyen: kurucu.peerID, Kurucu: kurucu.peerID,
		Uyeler: []Uye{{PeerID: kurucu.peerID}, {PeerID: uye.peerID}}}, simdi())
	if err != nil {
		t.Fatal(err)
	}
	b.Kota = 1000
	if err := barindirilanKaydet(dataDir, b); err != nil {
		t.Fatal(err)
	}
	ad := saDosyaAdi(saYuklemeOneki, b.Grup)
	durumlar := []struct {
		ad, kim string
		boyut   int64
		kabul   bool
	}{
		{ad, uye.peerID, 500, true},
		{ad, yabanci.peerID, 500, false},
		{ad, uye.peerID, saEnKucukSifreli - 1, false},
		{ad, uye.peerID, 1001, false},
		{saDosyaAdi(saYuklemeOneki, "fedcba9876543210"), uye.peerID, 500, false},
		{saDosyaAdi(saDemetOneki, b.Grup), uye.peerID, 500, false},
	}
	for _, d := range durumlar {
		if got := aynayaYuklemeKabulMu(dataDir, d.ad, d.kim, d.boyut); got != d.kabul {
			t.Errorf("%s %d bayt: %t, beklenen %t", d.ad, d.boyut, got, d.kabul)
		}
	}

	// Kabul edilmiş gibi inen dosya yine denetlenir: üye olmayanınki silinir.
	yol := filepath.Join(t.TempDir(), ad)
	if err := os.WriteFile(yol, bytes.Repeat([]byte{1}, 600), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := aynaPaketiEkle(dataDir, yol, yabanci.peerID, simdi()); err == nil {
		t.Fatal("üye olmayanın paketi eklendi")
	}
	if _, err := os.Stat(yol); !os.IsNotExist(err) {
		t.Error("reddedilen dosya silinmedi")
	}
	for range 2 {
		if err := os.WriteFile(yol, bytes.Repeat([]byte{1}, 600), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err = aynaPaketiEkle(dataDir, yol, uye.peerID, simdi())
	}
	if err == nil {
		t.Fatal("kotayı aşan ikinci paket eklendi")
	}
	if b, _ := barindirilanOku(dataDir, b.Grup); b.Son != 1 || b.Kullanilan != 600 || len(b.Paketler) != 1 {
		t.Fatalf("durum %+v", b)
	}
}

// TestSAyna_UctanUca: kurucu bir düğümden ayna olmasını ister, ayna kabul
// eder, kurucu değişikliklerini aynaya bırakır, sonradan açılan üye aynadan
// alır. Aynaya giden hiçbir şey grup anahtarını taşımaz; aynanın yeniden
// sunduğu eski bir uç, üyenin bildiği yeni ucun yerine geçmez.
func TestSAyna_UctanUca(t *testing.T) {
	kurucu, uye, aynaK := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	a, ca := saTestModeli(t, kurucu)
	b, cb := saTestModeli(t, uye)
	ayna, cm := saTestModeli(t, aynaK)
	a.identity.Name, ayna.identity.Name = "kurucu", "sunucu"
	g := saGrubu(t, kurucu, uye, &a, &b)
	an := simdi()

	// Aynaya giden her şey: kuyruk, doğrudan P2P ve dosyalar.
	var aynaya [][]byte
	aynayaGidenler := func(c *sahteIstemci, m model) {
		for _, gk := range m.katAg.kuyruk {
			if gk.hedef == aynaK.peerID {
				aynaya = append(aynaya, gk.veri)
			}
		}
		for _, p := range c.p2pGonderiler {
			if p.peer == aynaK.peerID {
				aynaya = append(aynaya, p.veri)
			}
		}
		for _, d := range c.dosyalar {
			if d.peer == aynaK.peerID {
				aynaya = append(aynaya, d.veri)
			}
		}
	}

	// 1. Kurucu isteği gönderir.
	a, _ = a.aynaEkle(aynaK.peerID)
	if a.isErr || len(a.sa.ist.Istekler) != 1 {
		t.Fatalf("istek gönderilmedi: %q", a.notice)
	}
	aynayaGidenler(ca, a)
	ayna, _ = saIlet(t, a, ayna, an)
	if len(ayna.sa.gelen) != 1 || ayna.sa.gelen[0].Isteyen != kurucu.peerID || len(ayna.sa.gelen[0].Uyeler) != 2 {
		t.Fatalf("aynaya istek gelmedi: %+v", ayna.sa.gelen)
	}
	if len(barindirilanlar(ayna.dataDir)) != 0 {
		t.Fatal("ayna sormadan barındırmaya başladı")
	}

	// 2. Ayna sahibi kabul eder; kurucu aynayı gruba ekler ve üye listesini yayar.
	ayna, _ = ayna.barindirmayiKabulEt(g.ID, kurucu.peerID)
	if ayna.isErr || len(ayna.sa.barindirilan) != 1 {
		t.Fatalf("kabul edilmedi: %q", ayna.notice)
	}
	a, cmds := saIlet(t, ayna, a, an)
	if len(cmds) != 1 {
		t.Fatalf("yanıt işlenmedi: %d komut", len(cmds))
	}
	if gg, _ := grupOku(a.dataDir, g.ID); !gg.aynaMi(aynaK.peerID) {
		t.Fatal("ayna gruba eklenmedi")
	}
	cmds[0]() // rosterYayinCmd
	if len(ca.p2pGonderiler) != 1 || ca.p2pGonderiler[0].peer != aynaK.peerID {
		t.Fatalf("aynaya üye listesi gitmedi: %d", len(ca.p2pGonderiler))
	}
	if km, err := katalogMesajiCoz(ca.p2pGonderiler[0].veri); err != nil || km.T != saUyeler || len(km.SA.Uyeler) != 2 {
		t.Fatalf("üye listesi %+v %v", km, err)
	}
	// Yanıt bir istek olmadan gelirse (ör. sahte bir düğümden) yok sayılır.
	sahte := yeniTestKimligi(t)
	a2, _ := a.sAynaIletisiIsle(katalogMesaji{T: saYanit, SA: &sAynaMesaji{Grup: g.ID, Kabul: true, Nesil: "n"}}, sahte.peerID, "", true, an)
	if gg, _ := grupOku(a2.dataDir, g.ID); gg.aynaMi(sahte.peerID) {
		t.Fatal("istenmeyen yanıt gruba ayna ekledi")
	}

	// Üye, ayna listesini kurucunun üye güncellemesiyle öğrenir.
	gA, _ := grupOku(a.dataDir, g.ID)
	if err := grupKaydet(b.dataDir, gA); err != nil {
		t.Fatal(err)
	}
	b.gruplar = gruplariListele(b.dataDir)
	*b.aktifGrup = gA
	a.cevrimici[aynaK.peerID] = true

	// 3. Kurucu bir kayıt yapar ve gönderir: üye çevrimdışı, değişiklik aynaya bırakılır.
	p, err := projeOlustur(a.dataDir, g.ID, "GizliProje", "")
	if err != nil {
		t.Fatal(err)
	}
	uc1 := saKayit(t, a.dataDir, p, "gizli-icerik-1")
	p, _ = projeOku(a.dataDir, p.ID)
	n, yuk := a.aynalaraGonder(gA, p, an)
	if n != 1 || len(yuk) != 1 {
		t.Fatalf("bırakma başlamadı: %d ayna, %d komut", n, len(yuk))
	}
	msg := yuk[0]().(saYuklendiMsg)
	if msg.err != nil || msg.nesne == 0 {
		t.Fatalf("bırakma: %+v", msg)
	}
	ym, _ := a.saYuklendi(msg)
	a = ym.(model)
	if bag := a.sa.ist.Baglantilar[saAnahtar(g.ID, aynaK.peerID)]; len(bag.Bekleyen) != 0 {
		t.Fatalf("bekleyen kaldı: %v", bag.Bekleyen)
	}
	if q, _ := projeOku(a.dataDir, p.ID); q.Gonderilen[aynaK.peerID+"/ana"] != uc1 {
		t.Fatalf("aynaya bırakılan uç kaydedilmedi: %v", q.Gonderilen)
	}
	// Değişiklik yoksa yeniden bırakılmaz.
	if _, yuk := a.aynalaraGonder(gA, p, an); len(yuk) == 1 {
		if msg := yuk[0]().(saYuklendiMsg); msg.nesne != 0 {
			t.Fatalf("aynı uç yeniden bırakıldı: %d nesne", msg.nesne)
		}
		delete(a.sa.yukleniyor, saAnahtar(g.ID, aynaK.peerID))
	}
	aynayaGidenler(ca, a)
	ayna, _, kabul := saDosyaAktar(t, ca, kurucu.peerID, ayna, cm)
	if !kabul {
		t.Fatal("ayna üyenin paketini almadı")
	}
	if bg, _ := barindirilanOku(ayna.dataDir, g.ID); bg.Son != 1 || bg.Paketler[0].Yukleyen != kurucu.peerID {
		t.Fatalf("aynadaki günlük %+v", bg)
	}

	// 4. Üye açılır, aynadan ister ve alır.
	b.sAynaTik(an, false)
	ayna, cmds = saIlet(t, b, ayna, an)
	if len(cmds) != 1 {
		t.Fatalf("sunum başlamadı: %d komut", len(cmds))
	}
	sm, _ := ayna.saSunuldu(cmds[0]().(saSunulduMsg))
	ayna = sm.(model)
	if len(cm.dosyalar) != 1 || cm.dosyalar[0].peer != uye.peerID || !strings.HasPrefix(cm.dosyalar[0].ad, saDemetOneki) {
		t.Fatalf("demet gönderilmedi: %+v", cm.dosyalar)
	}
	demet := cm.dosyalar[0]
	b, cmd, kabul := saDosyaAktar(t, cm, aynaK.peerID, b, cb)
	if !kabul || cmd == nil {
		t.Fatal("üye beklediği demeti almadı")
	}
	alinan := cmd().(saAlindiMsg)
	if alinan.err != nil || alinan.alim.paket != 1 || alinan.alim.imlec != 1 {
		t.Fatalf("demet uygulanmadı: %+v %v", alinan.alim, alinan.err)
	}
	bm, _ := b.saAlindi(alinan)
	b = bm.(model)
	q, err := projeOku(b.dataDir, p.ID)
	if err != nil || q.GrupID != g.ID || q.Ad != "GizliProje" {
		t.Fatalf("proje üyede kurulmadı: %+v %v", q, err)
	}
	if q.Uzaklar[kurucu.peerID+"/ana"] != uc1 {
		t.Fatalf("uzak uç %v", q.Uzaklar)
	}
	if !nesneVarMi(b.dataDir, p.ID, uc1) {
		t.Fatal("kayıt nesnesi gelmedi")
	}
	if !strings.Contains(b.notice, "Uzak Dallar") {
		t.Errorf("bildirim %q", b.notice)
	}

	// İstenmeden gelen demet alınmaz.
	cm.dosyalar = append(cm.dosyalar, demet)
	if _, _, kabul := saDosyaAktar(t, cm, aynaK.peerID, b, cb); kabul {
		t.Fatal("istenmeyen demet kabul edildi")
	}
	// Başkasından gelen demet de.
	b.sa.cekiliyor[saAnahtar(g.ID, sahte.peerID)] = an
	cm.dosyalar = append(cm.dosyalar, demet)
	if _, _, kabul := saDosyaAktar(t, cm, sahte.peerID, b, cb); kabul {
		t.Fatal("ayna olmayandan demet kabul edildi")
	}

	// 5. Kurucu yeni bir kayıt bırakır, üye alır; ayna eski paketi yeniden
	// sunarsa üyenin bildiği uç geri gitmez.
	uc2 := saKayit(t, a.dataDir, p, "gizli-icerik-2")
	p, _ = projeOku(a.dataDir, p.ID)
	_, yuk = a.aynalaraGonder(gA, p, an.Add(time.Second))
	ym, _ = a.saYuklendi(yuk[0]().(saYuklendiMsg))
	a = ym.(model)
	aynayaGidenler(ca, a)
	ayna, _, _ = saDosyaAktar(t, ca, kurucu.peerID, ayna, cm)
	bag := *b.sa.ist.Baglantilar[saAnahtar(g.ID, aynaK.peerID)]
	yol2, _, err := aynaDemetiYaz(ayna.dataDir, mustBarindirilan(t, ayna.dataDir, g.ID), bag.Imlec)
	if err != nil || yol2 == "" {
		t.Fatalf("demet: %v", err)
	}
	gB, _ := grupOku(b.dataDir, g.ID)
	al, err := aynaDemetiniUygula(b.dataDir, gB, aynaK.peerID, uye.peerID, yol2, bag)
	os.Remove(yol2)
	if err != nil || al.paket != 1 {
		t.Fatalf("ikinci demet: %+v %v", al, err)
	}
	if q, _ := projeOku(b.dataDir, p.ID); q.Uzaklar[kurucu.peerID+"/ana"] != uc2 {
		t.Fatalf("yeni uç alınmadı: %v", q.Uzaklar)
	}
	eski, _, _ := aynaDemetiYaz(ayna.dataDir, mustBarindirilan(t, ayna.dataDir, g.ID), 0)
	bag.Imlec = 0
	al, err = aynaDemetiniUygula(b.dataDir, gB, aynaK.peerID, uye.peerID, eski, bag)
	os.Remove(eski)
	if err != nil || len(al.uclar) != 0 {
		t.Fatalf("yeniden sunum: %+v %v", al, err)
	}
	if q, _ := projeOku(b.dataDir, p.ID); q.Uzaklar[kurucu.peerID+"/ana"] != uc2 {
		t.Fatalf("eski uç yenisinin yerine geçti: %v", q.Uzaklar)
	}

	// Aynaya giden hiçbir şey grup anahtarını, proje adını ya da içeriği taşımaz.
	anahtar, _ := hex.DecodeString(g.Sir)
	if len(aynaya) < 3 {
		t.Fatalf("aynaya giden %d parça", len(aynaya))
	}
	for i, v := range aynaya {
		acik := v
		if km, err := katalogMesajiCoz(v); err == nil {
			j, _ := json.Marshal(km)
			acik = j
		}
		for _, gizli := range [][]byte{[]byte(g.Sir), anahtar, []byte("GizliProje"), []byte("gizli-icerik")} {
			if bytes.Contains(acik, gizli) {
				t.Fatalf("aynaya giden %d. parça gizli bilgi taşıyor: %q", i, gizli)
			}
		}
	}
	for _, pk := range mustBarindirilan(t, ayna.dataDir, g.ID).Paketler {
		veri, _ := os.ReadFile(aynaPaketYolu(ayna.dataDir, g.ID, pk.Seq))
		if bytes.Contains(veri, []byte("GizliProje")) || bytes.Contains(veri, []byte(p.ID)) {
			t.Fatal("aynada saklanan paket açık bilgi taşıyor")
		}
	}
}

func mustBarindirilan(t *testing.T, dataDir, grupID string) barindirilanGrup {
	t.Helper()
	b, err := barindirilanOku(dataDir, grupID)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// saAynaKur, kurucunun grubuna aynayı doğrudan kurar (istek akışı olmadan).
func saAynaKur(t *testing.T, a, b, ayna *model, g *Grup, kurucu, uye testKimligi) {
	t.Helper()
	b0, err := barindirmayiBaslat(ayna.dataDir, aynaIstegi{Grup: g.ID, Ad: g.Ad, Isteyen: kurucu.peerID, Kurucu: kurucu.peerID,
		Yetkililer: []string{kurucu.peerID}, Uyeler: saUyeListesi(*g)}, simdi())
	if err != nil {
		t.Fatal(err)
	}
	ayna.sa.barindirilan = barindirilanlar(ayna.dataDir)
	g.Aynalar = []Uye{{Ad: "sunucu", PeerID: ayna.identity.PeerID}}
	for _, m := range []*model{a, b} {
		if err := grupKaydet(m.dataDir, *g); err != nil {
			t.Fatal(err)
		}
		m.gruplar = gruplariListele(m.dataDir)
		gg := *g
		m.aktifGrup = &gg
		m.sa.ist.baglanti(g.ID, ayna.identity.PeerID).Nesil = b0.Nesil
	}
}

// TestSAyna_BaskaGrubunProjesi: bir üye, aynadaki paketle başka bir grubun
// projesine yazamaz.
func TestSAyna_BaskaGrubunProjesi(t *testing.T) {
	kurucu, uye, aynaK := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	a, ca := saTestModeli(t, kurucu)
	b, _ := saTestModeli(t, uye)
	ayna, cm := saTestModeli(t, aynaK)
	g := saGrubu(t, kurucu, uye, &a, &b)
	saAynaKur(t, &a, &b, &ayna, &g, kurucu, uye)
	p, _ := projeOlustur(a.dataDir, g.ID, "Kod", "")
	saKayit(t, a.dataDir, p, "x")
	// Üyede aynı kimlikli proje başka bir gruba ait.
	if err := projeKaydet(b.dataDir, Proje{ID: p.ID, GrupID: "fedcba9876543210", Ad: "Başka", Dallar: map[string]string{}, AktifDal: "ana"}); err != nil {
		t.Fatal(err)
	}
	if _, err := aynayaYukle(ca, a.dataDir, g, p.ID, aynaK.peerID, "ana", kurucu.peerID, simdi()); err != nil {
		t.Fatal(err)
	}
	ayna, _, _ = saDosyaAktar(t, ca, kurucu.peerID, ayna, cm)
	yol, _, err := aynaDemetiYaz(ayna.dataDir, mustBarindirilan(t, ayna.dataDir, g.ID), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(yol)
	al, err := aynaDemetiniUygula(b.dataDir, g, aynaK.peerID, uye.peerID, yol, saBaglanti{})
	if err != nil || al.paket != 0 || al.hatali != 1 || al.imlec != 1 {
		t.Fatalf("başka grubun projesine yazıldı: %+v %v", al, err)
	}
	if q, _ := projeOku(b.dataDir, p.ID); q.GrupID != "fedcba9876543210" || len(q.Uzaklar) != 0 {
		t.Fatalf("proje değişti: %+v", q)
	}
	// Yanlış anahtarla şifrelenmiş (başka grubun) paket de atlanır.
	baska := g
	baska.Sir = mustSir(t)
	if al, err := aynaDemetiniUygula(t.TempDir(), baska, aynaK.peerID, uye.peerID, yol, saBaglanti{}); err != nil || al.hatali != 1 {
		t.Fatalf("yanlış anahtar: %+v %v", al, err)
	}
}

// TestSAyna_NesilDegisince: ayna sıfırlanınca üye imlecini sıfırlar ve
// bildiklerini yeniden bırakmak üzere sıraya koyar.
func TestSAyna_NesilDegisince(t *testing.T) {
	kurucu, uye, aynaK := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	a, ca := saTestModeli(t, kurucu)
	b, _ := saTestModeli(t, uye)
	ayna, cm := saTestModeli(t, aynaK)
	g := saGrubu(t, kurucu, uye, &a, &b)
	saAynaKur(t, &a, &b, &ayna, &g, kurucu, uye)
	p, _ := projeOlustur(a.dataDir, g.ID, "Kod", "")
	uc := saKayit(t, a.dataDir, p, "x")
	if _, err := aynayaYukle(ca, a.dataDir, g, p.ID, aynaK.peerID, "ana", kurucu.peerID, simdi()); err != nil {
		t.Fatal(err)
	}
	ayna, _, _ = saDosyaAktar(t, ca, kurucu.peerID, ayna, cm)
	if q, _ := projeOku(a.dataDir, p.ID); q.Gonderilen[aynaK.peerID+"/ana"] != uc {
		t.Fatal("bırakılan uç kaydedilmedi")
	}

	// Kurucu aynayı sıfırlatır.
	a, _ = a.aynaSifirla(aynaK.peerID)
	eskiNesil := mustBarindirilan(t, ayna.dataDir, g.ID).Nesil
	ayna, _ = saIlet(t, a, ayna, simdi())
	yeni := mustBarindirilan(t, ayna.dataDir, g.ID)
	if yeni.Nesil == eskiNesil || yeni.Son != 0 || len(yeni.Paketler) != 0 {
		t.Fatalf("ayna sıfırlanmadı: %+v", yeni)
	}
	if !strings.Contains(ayna.notice, "Ekip") {
		t.Errorf("aynaya bildirilmedi: %q", ayna.notice)
	}

	// Kurucunun isteğine ayna yeni nesille yanıt verir.
	a.sAynaTik(simdi().Add(time.Hour), false)
	ayna, _ = saIlet(t, a, ayna, simdi())
	a, _ = saIlet(t, ayna, a, simdi())
	bag := a.sa.ist.Baglantilar[saAnahtar(g.ID, aynaK.peerID)]
	if bag.Nesil != yeni.Nesil || bag.Imlec != 0 {
		t.Fatalf("bağlantı %+v", bag)
	}
	if len(bag.Bekleyen) != 1 || bag.Bekleyen[0] != p.ID+"/ana" {
		t.Fatalf("yeniden bırakılacaklar %v", bag.Bekleyen)
	}
	if q, _ := projeOku(a.dataDir, p.ID); q.Gonderilen[aynaK.peerID+"/ana"] != "" || q.GonderilenOlay[aynaK.peerID] != 0 {
		t.Fatalf("aynaya gönderilenler unutulmadı: %v", q.Gonderilen)
	}

	// Yetkili olmayanın sıfırlama isteği yok sayılır.
	once := mustBarindirilan(t, ayna.dataDir, g.ID).Nesil
	ayna, _ = ayna.sAynaIletisiIsle(katalogMesaji{T: saSifirla, SA: &sAynaMesaji{Grup: g.ID}}, uye.peerID, "", true, simdi())
	if mustBarindirilan(t, ayna.dataDir, g.ID).Nesil != once {
		t.Fatal("üye aynayı sıfırlattı")
	}
}

// TestSAyna_SinirlarVeYetki: aynanın sıklık sınırları ve yetkisiz iletiler.
func TestSAyna_SinirlarVeYetki(t *testing.T) {
	kurucu, uye, aynaK, yabanci := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	a, _ := saTestModeli(t, kurucu)
	b, _ := saTestModeli(t, uye)
	ayna, _ := saTestModeli(t, aynaK)
	g := saGrubu(t, kurucu, uye, &a, &b)
	saAynaKur(t, &a, &b, &ayna, &g, kurucu, uye)
	an := simdi()
	cek := katalogMesaji{T: saCek, SA: &sAynaMesaji{Grup: g.ID}}

	// Üye çok sık isterse "meşgul" yanıtını alır; yabancı yalnızca bir kez "yok".
	ayna, _ = ayna.sAynaIletisiIsle(cek, uye.peerID, "", true, an)
	ayna, _ = ayna.sAynaIletisiIsle(cek, uye.peerID, "", true, an.Add(time.Second))
	ayna, _ = ayna.sAynaIletisiIsle(cek, yabanci.peerID, "", true, an)
	ayna, _ = ayna.sAynaIletisiIsle(cek, yabanci.peerID, "", true, an.Add(time.Second))
	hedefler, iletiler := saKuyruktan(t, ayna)
	var durumlar []string
	for i, km := range iletiler {
		durumlar = append(durumlar, kisaPeer(hedefler[i])+":"+km.SA.Durum)
	}
	beklenen := []string{kisaPeer(uye.peerID) + ":", kisaPeer(uye.peerID) + ":" + saDurumMesgul, kisaPeer(yabanci.peerID) + ":" + saDurumYok}
	if strings.Join(durumlar, ",") != strings.Join(beklenen, ",") {
		t.Fatalf("yanıtlar %v, beklenen %v", durumlar, beklenen)
	}

	// Meşgul yanıtını alan üye beklemeden yeniden ister.
	b.sa.cekiliyor[saAnahtar(g.ID, aynaK.peerID)] = an
	b.sa.ist.baglanti(g.ID, aynaK.peerID).SonCek = an
	b, _ = b.sAynaIletisiIsle(katalogMesaji{T: saDurum, SA: &sAynaMesaji{Grup: g.ID, Durum: saDurumMesgul,
		Nesil: b.sa.ist.baglanti(g.ID, aynaK.peerID).Nesil}}, aynaK.peerID, "", true, an)
	saKuyruktan(t, b)
	b.sAynaTik(an.Add(saMesgulBekleme), false)
	if _, iletiler := saKuyruktan(t, b); len(iletiler) != 1 || iletiler[0].T != saCek {
		t.Fatalf("meşgulden sonra yeniden istenmedi: %+v", iletiler)
	}

	// "Barındırmıyor" diyen aynaya seyrek yeniden sorulur.
	bag := b.sa.ist.baglanti(g.ID, aynaK.peerID)
	delete(b.sa.cekiliyor, saAnahtar(g.ID, aynaK.peerID))
	bag.Durum, bag.SonCek = saDurumYok, an
	b.sAynaTik(an.Add(30*time.Minute), false)
	if _, iletiler := saKuyruktan(t, b); len(iletiler) != 0 {
		t.Fatalf("barındırmayan aynaya hemen soruldu: %+v", iletiler)
	}
	b.sAynaTik(an.Add(saYokBekleme), false)
	if _, iletiler := saKuyruktan(t, b); len(iletiler) != 1 {
		t.Fatalf("barındırmayan aynaya yeniden sorulmadı: %+v", iletiler)
	}

	// Doğrudan olmayan (yayın) iletiler sayılmaz; üye listesini yalnızca yetkili değiştirir.
	ayna, _ = ayna.sAynaIletisiIsle(katalogMesaji{T: saUyeler, SA: &sAynaMesaji{Grup: g.ID, Uyeler: []Uye{{PeerID: yabanci.peerID}}}}, kurucu.peerID, "", false, an)
	ayna, _ = ayna.sAynaIletisiIsle(katalogMesaji{T: saUyeler, SA: &sAynaMesaji{Grup: g.ID, Uyeler: []Uye{{PeerID: yabanci.peerID}}}}, uye.peerID, "", true, an)
	if bh := mustBarindirilan(t, ayna.dataDir, g.ID); bh.uyeMi(yabanci.peerID) || !bh.uyeMi(uye.peerID) {
		t.Fatalf("üye listesi yetkisizce değişti: %+v", bh.Uyeler)
	}
	ayna, _ = ayna.sAynaIletisiIsle(katalogMesaji{T: saUyeler, SA: &sAynaMesaji{Grup: g.ID, Uyeler: []Uye{{PeerID: kurucu.peerID}, {PeerID: "gecersiz"}}}}, kurucu.peerID, "", true, an)
	if bh := mustBarindirilan(t, ayna.dataDir, g.ID); bh.uyeMi(uye.peerID) || len(bh.Uyeler) != 1 {
		t.Fatalf("kurucunun listesi alınmadı: %+v", bh.Uyeler)
	}
	// Çıkarılan üye artık alamaz ve yükleyemez.
	ayna, _ = ayna.sAynaIletisiIsle(cek, uye.peerID, "", true, an.Add(time.Minute))
	if _, iletiler := saKuyruktan(t, ayna); len(iletiler) != 1 || iletiler[0].SA.Durum != saDurumYok {
		t.Fatalf("çıkarılan üyeye yanıt %+v", iletiler)
	}
	if aynayaYuklemeKabulMu(ayna.dataDir, saDosyaAdi(saYuklemeOneki, g.ID), uye.peerID, 100) {
		t.Fatal("çıkarılan üyenin yüklemesi kabul edildi")
	}
	// Yetkili olmayanın bırak isteği yok sayılır.
	ayna, _ = ayna.sAynaIletisiIsle(katalogMesaji{T: saBirak, SA: &sAynaMesaji{Grup: g.ID}}, yabanci.peerID, "", true, an)
	mustBarindirilan(t, ayna.dataDir, g.ID)

	// Barındırma istekleri: aynı eşten dakikada bir, en çok saIstekSiniri bekleyen.
	yeni, _ := saTestModeli(t, aynaK)
	iste := func(kim testKimligi, grup string, zaman time.Time) {
		yeni, _ = yeni.sAynaIletisiIsle(katalogMesaji{T: saIste, SA: &sAynaMesaji{Grup: grup, Ad: "G", Kurucu: kim.peerID,
			Yetkililer: []string{kim.peerID}, Uyeler: []Uye{{PeerID: kim.peerID}}}}, kim.peerID, "", true, zaman)
	}
	iste(kurucu, "1111111111111111", an)
	iste(kurucu, "2222222222222222", an.Add(time.Second))
	if len(yeni.sa.gelen) != 1 {
		t.Fatalf("dakikada bir istek: %d", len(yeni.sa.gelen))
	}
	for i := range saIstekSiniri + 3 {
		iste(yeniTestKimligi(t), rastgeleID(), an.Add(time.Duration(i)*time.Second))
	}
	if len(yeni.sa.gelen) != saIstekSiniri {
		t.Fatalf("bekleyen istek %d, sınır %d", len(yeni.sa.gelen), saIstekSiniri)
	}
	// İsteyen, beyan ettiği yetkililerden değilse istek alınmaz.
	once := len(aynaIstekleriOku(yeni.dataDir, an))
	sahte := yeniTestKimligi(t)
	yeni.sa.gelen = nil
	_ = aynaIstekleriKaydet(yeni.dataDir, nil)
	yeni, _ = yeni.sAynaIletisiIsle(katalogMesaji{T: saIste, SA: &sAynaMesaji{Grup: "3333333333333333", Kurucu: kurucu.peerID,
		Yetkililer: []string{kurucu.peerID}, Uyeler: []Uye{{PeerID: kurucu.peerID}}}}, sahte.peerID, "", true, an)
	if len(yeni.sa.gelen) != 0 || once == 0 {
		t.Fatalf("yetkili olmayanın isteği alındı: %+v", yeni.sa.gelen)
	}
}

// TestSAyna_KaldirVeBirak: kurucu aynayı kaldırınca aynaya bırak iletisi
// gider; ayna barındırmayı bırakınca kurucu onu gruptan çıkarır.
func TestSAyna_KaldirVeBirak(t *testing.T) {
	kurucu, uye, aynaK := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	a, _ := saTestModeli(t, kurucu)
	b, _ := saTestModeli(t, uye)
	ayna, _ := saTestModeli(t, aynaK)
	g := saGrubu(t, kurucu, uye, &a, &b)
	saAynaKur(t, &a, &b, &ayna, &g, kurucu, uye)

	// Ayna bırakır: kurucu çıkarır.
	ayna, _ = ayna.barindirmayiBirakOnayli(g.ID)
	if len(barindirilanlar(ayna.dataDir)) != 0 {
		t.Fatal("ayna saklananları silmedi")
	}
	a, cmds := saIlet(t, ayna, a, simdi())
	if gg, _ := grupOku(a.dataDir, g.ID); gg.aynaMi(aynaK.peerID) || len(cmds) != 1 {
		t.Fatalf("bırakan ayna gruptan çıkarılmadı: %+v", gg.Aynalar)
	}

	// Kurucu kaldırır: aynaya bırak gider, ayna siler.
	saAynaKur(t, &a, &b, &ayna, &g, kurucu, uye)
	a, _ = a.aynaKaldir(aynaK.peerID)
	if gg, _ := grupOku(a.dataDir, g.ID); gg.aynaMi(aynaK.peerID) {
		t.Fatal("ayna kaldırılmadı")
	}
	ayna, _ = saIlet(t, a, ayna, simdi())
	if len(barindirilanlar(ayna.dataDir)) != 0 {
		t.Fatal("kaldırılan ayna saklananları silmedi")
	}

	// Üye, güncellemede listeden çıkan aynanın bağlantısını unutur.
	b.sa.ist.baglanti(g.ID, aynaK.peerID).Imlec = 5
	b.aynalarDegisti(g, nil)
	if _, ok := b.sa.ist.Baglantilar[saAnahtar(g.ID, aynaK.peerID)]; ok {
		t.Fatal("çıkan aynanın bağlantısı kaldı")
	}
}

// TestSAyna_AynaEkleDenetimleri: yalnızca yetkili ekler; kendisi, üye ve
// geçersiz Peer ID ayna olamaz.
func TestSAyna_AynaEkleDenetimleri(t *testing.T) {
	kurucu, uye := yeniTestKimligi(t), yeniTestKimligi(t)
	a, _ := saTestModeli(t, kurucu)
	b, _ := saTestModeli(t, uye)
	saGrubu(t, kurucu, uye, &a, &b)
	for _, peer := range []string{"", "gecersiz", kurucu.peerID, uye.peerID} {
		if m, _ := a.aynaEkle(peer); !m.isErr || len(m.sa.ist.Istekler) != 0 {
			t.Errorf("%q ayna olarak istendi", peer)
		}
	}
	if m, _ := b.aynaEkle(yeniTestKimligi(t).peerID); !m.isErr {
		t.Error("üye ayna ekleyebildi")
	}
	a.katAg.durum = katalogKapali
	if m, _ := a.aynaEkle(yeniTestKimligi(t).peerID); !m.isErr {
		t.Error("P2P kapalıyken istek gönderildi")
	}
}

// TestSAyna_Zamanlayici: AND'ın arka plan zamanlayıcısı aynalarla
// eşitlemeyi başlatır; çok sık gelen uyandırma yok sayılır.
func TestSAyna_Zamanlayici(t *testing.T) {
	kurucu, uye, aynaK := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	a, _ := saTestModeli(t, kurucu)
	b, _ := saTestModeli(t, uye)
	ayna, _ := saTestModeli(t, aynaK)
	g := saGrubu(t, kurucu, uye, &a, &b)
	saAynaKur(t, &a, &b, &ayna, &g, kurucu, uye)
	y, _ := b.olayIsle(arayuz.Olay{Olay: arayuz.OlayZamanlayici})
	b = y.(model)
	if _, iletiler := saKuyruktan(t, b); len(iletiler) != 1 || iletiler[0].T != saCek {
		t.Fatalf("zamanlayıcı eşitlemedi: %+v", iletiler)
	}
	delete(b.sa.cekiliyor, saAnahtar(g.ID, aynaK.peerID))
	y, _ = b.olayIsle(arayuz.Olay{Olay: arayuz.OlayZamanlayici})
	b = y.(model)
	if _, iletiler := saKuyruktan(t, b); len(iletiler) != 0 {
		t.Fatalf("sık uyandırma yok sayılmadı: %+v", iletiler)
	}
}

// TestSAyna_MasaustuOlaylari: barındırma isteği masaüstünden kabul edilir.
func TestSAyna_MasaustuOlaylari(t *testing.T) {
	kurucu, aynaK := yeniTestKimligi(t), yeniTestKimligi(t)
	ayna, _ := saTestModeli(t, aynaK)
	ayna, _ = ayna.sAynaIletisiIsle(katalogMesaji{T: saIste, SA: &sAynaMesaji{Grup: "0123456789abcdef", Ad: "Ekip", Kurucu: kurucu.peerID,
		Yetkililer: []string{kurucu.peerID}, Uyeler: []Uye{{Ad: "kurucu", PeerID: kurucu.peerID}}}}, kurucu.peerID, "kurucu", true, simdi())
	if b := ayna.barindirmaBolumu(); b == nil {
		t.Fatal("barındırma bölümü görünmüyor")
	}
	y, _ := ayna.olayIsle(arayuz.Olay{ID: "barindirKabul", Deger: "0123456789abcdef/" + kurucu.peerID})
	ayna = y.(model)
	if len(ayna.sa.barindirilan) != 1 || len(ayna.sa.gelen) != 0 {
		t.Fatalf("kabul edilmedi: %+v", ayna.sa)
	}
	if _, iletiler := saKuyruktan(t, ayna); len(iletiler) != 1 || iletiler[0].T != saYanit || !iletiler[0].SA.Kabul {
		t.Fatalf("yanıt %+v", iletiler)
	}
	y, _ = ayna.olayIsle(arayuz.Olay{ID: "barindirBirak", Deger: "0123456789abcdef"})
	ayna = y.(model)
	if len(barindirilanlar(ayna.dataDir)) != 0 {
		t.Fatal("bırakılmadı")
	}
}

// aynaOrnekIcerigi, ayna ekranlarındaki test verisinin özel adlarıdır.
var aynaOrnekIcerigi = []string{"sunucu", "yedek", "Oyun Stüdyosu", "Açık Kaynak Ekibi", "mehmet"}

const (
	pAyna1 = "12D3KooWAynaBirAbCdEfGhJkLmNpQrStUvWxYz123456789abc"
	pAyna2 = "12D3KooWAynaIkiAbCdEfGhJkLmNpQrStUvWxYz123456789abc"
	pAyna3 = "12D3KooWAynaUcAbCdEfGhJkLmNpQrStUvWxYz123456789abcd"
)

// ornekAynaEkranlari, şifreli aynanın terminal ekranlarıdır: aynasız ve
// aynalı grup, ayna ekleme, onaylar ve barındırma.
func ornekAynaEkranlari(t *testing.T, w, h int) map[string]model {
	t.Helper()
	bos, _, _ := ornekProje(t, w, h)
	bosGrup := bas(t, bos, "esc")
	bosAna := bas(t, bosGrup, "esc", "esc")

	m, _, _ := ornekProje(t, w, h)
	g := *m.aktifGrup
	g.Aynalar = []Uye{{Ad: "sunucu", PeerID: pAyna1}, {Ad: "yedek", PeerID: pAyna2}}
	if err := grupKaydet(m.dataDir, g); err != nil {
		t.Fatal(err)
	}
	*m.aktifGrup = g
	m.gruplar = gruplariListele(m.dataDir)
	an := simdi()
	b1 := m.sa.ist.baglanti(g.ID, pAyna1)
	b1.Nesil, b1.SonAlim, b1.SonYanit, b1.Kullanilan, b1.Kota = "n", an.Add(-time.Hour), an.Add(-time.Minute), 300<<20, saKotaVarsayilan
	b1.Bekleyen = []string{"0123456789abcdef/ana"}
	b2 := m.sa.ist.baglanti(g.ID, pAyna2)
	b2.Durum, b2.Kullanilan, b2.Kota, b2.SonYanit = saDurumDolu, saKotaVarsayilan, saKotaVarsayilan, an.Add(-2*time.Hour)
	m.sa.ist.Istekler[saAnahtar(g.ID, pAyna3)] = an
	m.cevrimici[pAyna1] = true
	if err := aynaIstekleriKaydet(m.dataDir, []aynaIstegi{{Grup: "1111111111111111", Ad: "Açık Kaynak Ekibi", Isteyen: pYonetici, IsteyenAd: "mehmet",
		Kurucu: pYonetici, Yetkililer: []string{pYonetici}, Uyeler: []Uye{{PeerID: pYonetici}, {PeerID: pDavetli}, {PeerID: pUye}}, Zaman: an.Add(-time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	if err := barindirilanKaydet(m.dataDir, barindirilanGrup{Grup: "2222222222222222", Ad: "Oyun Stüdyosu", Isteyen: pDavetli, Kurucu: pDavetli,
		Uyeler: []Uye{{PeerID: pDavetli}, {PeerID: pUye}}, Nesil: "n", Son: 40, Kullanilan: saKotaVarsayilan, Kota: saKotaVarsayilan,
		Kabul: an.Add(-48 * time.Hour), SonEtkinlik: an.Add(-3 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	m.sa.gelen, m.sa.barindirilan = aynaIstekleriOku(m.dataDir, an), barindirilanlar(m.dataDir)
	// Ekranlar çizilmeden önce hepsi kurulur: her biri aynanın durumunun
	// kendi kopyasıyla (seçim ve onay hedefi ekrana özgü) başlar.
	ayir := func(m model) model {
		s := *m.sa
		m.sa = &s
		return m
	}
	grup := bas(t, ayir(m), "esc")
	ana := bas(t, ayir(grup), "esc", "esc")
	barindir := bas(t, ayir(ana), "down", "down", "down", "down", "down", "enter")
	return map[string]model{
		"aynalar-bos":      bas(t, ayir(bosGrup), "a"),
		"ayna-ekle":        bas(t, ayir(bosGrup), "a", "n"),
		"barindir-bos":     bas(t, ayir(bosAna), "down", "down", "down", "down", "down", "enter"),
		"grup-aynali":      grup,
		"aynalar":          bas(t, ayir(grup), "a"),
		"ayna-kaldir":      bas(t, ayir(grup), "a", "x"),
		"ayna-sifirla":     bas(t, ayir(grup), "a", "down", "r"),
		"gonder-aynali":    bas(t, ayir(m), "p"),
		"ana-aynali":       ana,
		"barindir":         barindir,
		"barindir-birak":   bas(t, ayir(barindir), "down", "x"),
		"barindir-yardim":  bas(t, ayir(barindir), "?"),
		"aynalar-yardim":   bas(t, ayir(grup), "a", "?"),
		"ayna-ekle-yardim": bas(t, ayir(bosGrup), "a", "n", "?"),
	}
}

// TestSAyna_Ekranlar: ekranlar beklenen içeriği gösterir.
func TestSAyna_Ekranlar(t *testing.T) {
	e := ornekAynaEkranlari(t, 100, 40)
	beklenen := map[string][]string{
		"aynalar-bos":    {"n ile"},
		"grup-aynali":    {"sunucu", "yedek"},
		"aynalar":        {"sunucu", "1 gönderim bekliyor", "yedek", "dolu", "yanıt bekleniyor"},
		"ayna-kaldir":    {"sunucu artık grubun şifreli aynası olmayacak"},
		"ayna-sifirla":   {"yedek grubun sakladığı"},
		"gonder-aynali":  {"şifreli aynasına da bırakılır"},
		"barindir":       {"Açık Kaynak Ekibi", "mehmet", "Oyun Stüdyosu", "dolu"},
		"barindir-birak": {"Oyun Stüdyosu"},
		"ana-aynali":     {"1 ayna isteği bekliyor"},
		"barindir-bos":   {"Henüz bir grubun aynası değilsin", "Bekleyen istek yok"},
	}
	for ad, parcalar := range beklenen {
		metin := ekranMetni(t, e[ad])
		for _, p := range parcalar {
			if !strings.Contains(metin, p) {
				t.Errorf("%s ekranında %q yok:\n%s", ad, p, metin)
			}
		}
	}
	if e["ayna-ekle"].ekran != ekAynaEkle || e["barindir"].ekran != ekAynaBarindir || e["ayna-kaldir"].ekran != ekOnay {
		t.Error("ekranlar açılmadı")
	}
}
