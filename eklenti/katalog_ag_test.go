package eklenti

import (
	crand "crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lucian95511/and/pluginapi"
)

// p2pIletisi, kim'in AND'ından gelmiş bir katalog iletisidir.
func p2pIletisi(t *testing.T, kim testKimligi, seq uint64, dogrudan bool, km katalogMesaji) pluginapi.AppP2PMessage {
	t.Helper()
	pub, ok := ed25519PeerAnahtari(kim.peerID)
	if !ok {
		t.Fatal("test kimliğinin anahtarı yok")
	}
	return pluginapi.AppP2PMessage{Seq: seq, Channel: katalogKanali, Direct: dogrudan, FromKey: hex.EncodeToString(pub),
		PayloadB64: base64.StdEncoding.EncodeToString(katalogMesajiKodla(km))}
}

// katalogModeli, kataloğu açık, P2P'si sahte bir modeldir.
func katalogModeli(t *testing.T, ben testKimligi) (model, *sahteIstemci) {
	t.Helper()
	c := &sahteIstemci{p2p: true}
	dataDir := t.TempDir()
	m := model{client: c, identity: pluginapi.IdentityInfo{PeerID: ben.peerID, Name: "ben"}, dataDir: dataDir,
		kat: katalogAc(dataDir, ben.peerID), katAg: yeniKatalogAgi(), cevrimici: map[string]bool{}}
	m.katAg.durum = katalogAcik
	return m, c
}

// kuyruktakiler, giden kuyruğundaki iletilerin hedefi ve çözülmüş hâlidir.
func kuyruktakiler(t *testing.T, a *katalogAgi) (hedefler []string, iletiler []katalogMesaji) {
	t.Helper()
	for _, g := range a.kuyruk {
		km, err := katalogMesajiCoz(g.veri)
		if err != nil {
			t.Fatal(err)
		}
		hedefler, iletiler = append(hedefler, g.hedef), append(iletiler, km)
	}
	return hedefler, iletiler
}

// rastgeleHex, sıkıştırılamayan n baytlık bir metindir (hex).
func rastgeleHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := crand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func TestKatalogAg_IletileriBoler(t *testing.T) {
	ayse := yeniTestKimligi(t)
	var kayitlar []imzaliKayit
	for i := range 300 {
		kayitlar = append(kayitlar, ornekDepoKaydi(t, ayse, fmt.Sprintf("%016x", i+1), 1, func(x *KatalogKaydi) {
			x.Aciklama = rastgeleHex(t, 125)
		}))
	}
	son := simdi()
	iletiler := katalogIletileri(kayitlar, son, true)
	if len(iletiler) < 2 {
		t.Fatalf("büyük küme bölünmeliydi: %d ileti", len(iletiler))
	}
	toplam := 0
	for i, v := range iletiler {
		if len(v) > katalogIletiSiniri {
			t.Fatalf("ileti %d sınırı aşıyor: %d", i, len(v))
		}
		km, err := katalogMesajiCoz(v)
		if err != nil {
			t.Fatal(err)
		}
		toplam += len(km.Kayitlar)
		sonuncu := i == len(iletiler)-1
		if km.Devam != sonuncu || km.Son.IsZero() == sonuncu {
			t.Fatalf("ileti %d: Devam %v Son %v", i, km.Devam, km.Son)
		}
	}
	if toplam != len(kayitlar) {
		t.Fatalf("%d kayıttan %d'i iletildi", len(kayitlar), toplam)
	}
	// Boş yanıt da gider (isteyen sonucu bilsin).
	if v := katalogIletileri(nil, son, false); len(v) != 1 {
		t.Fatalf("boş yanıt %d ileti", len(v))
	}
	// Açılınca sınırı aşan (sıkıştırma bombası) ileti reddedilir.
	bomba := katalogMesajiKodla(katalogMesaji{T: katalogMsgKayitlar, Isteyen: strings.Repeat("a", katalogAcikSinir)})
	if _, err := katalogMesajiCoz(bomba); err == nil {
		t.Fatal("açılınca sınırı aşan ileti kabul edildi")
	}
}

func TestKatalogAg_PeerIDAnahtardan(t *testing.T) {
	for range 5 {
		kim := yeniTestKimligi(t)
		pub, _ := ed25519PeerAnahtari(kim.peerID)
		if got, ok := peerIDAnahtardan(hex.EncodeToString(pub)); !ok || got != kim.peerID {
			t.Fatalf("%s yerine %s", kim.peerID, got)
		}
	}
	if _, ok := peerIDAnahtardan("zz"); ok {
		t.Fatal("bozuk anahtar kabul edildi")
	}
}

func TestKatalogAg_KayitlarVeIstekler(t *testing.T) {
	ben, ayse, mehmet := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	m, _ := katalogModeli(t, ben)
	simdi := simdi()

	// Yayınla gelen kayıt kataloğa girer; göndereni katalog eşi olur.
	h := ornekDepoKaydi(t, ayse, "000000000000000a", 1, nil)
	if n := m.katalogIletisiIsle(p2pIletisi(t, mehmet, 1, false, katalogMesaji{T: katalogMsgKayitlar, Kayitlar: []imzaliKayit{h}}), simdi); n != 1 {
		t.Fatalf("eklenen %d", n)
	}
	if _, ok := m.katAg.esler[mehmet.peerID]; !ok {
		t.Fatal("gönderen katalog eşi sayılmadı")
	}

	// İstek yalnızca doğrudan ve isteyenin kendisinden gelirse yanıtlanır.
	m.katalogIletisiIsle(p2pIletisi(t, mehmet, 2, false, katalogMesaji{T: katalogMsgIste, Isteyen: mehmet.peerID}), simdi)
	m.katalogIletisiIsle(p2pIletisi(t, mehmet, 3, true, katalogMesaji{T: katalogMsgIste, Isteyen: ayse.peerID}), simdi)
	if len(m.katAg.kuyruk) != 0 {
		t.Fatalf("yayın ya da başkası adına istek yanıtlandı: %d", len(m.katAg.kuyruk))
	}
	m.katalogIletisiIsle(p2pIletisi(t, mehmet, 4, true, katalogMesaji{T: katalogMsgIste, Isteyen: mehmet.peerID}), simdi)
	hedefler, iletiler := kuyruktakiler(t, m.katAg)
	if len(iletiler) != 1 || hedefler[0] != mehmet.peerID || len(iletiler[0].Kayitlar) != 1 || iletiler[0].Son.IsZero() {
		t.Fatalf("yanıt %v %+v", hedefler, iletiler)
	}
	// Hemen tekrarlanan istek (hız sınırı) yanıtlanmaz.
	m.katalogIletisiIsle(p2pIletisi(t, mehmet, 5, true, katalogMesaji{T: katalogMsgIste, Isteyen: mehmet.peerID}), simdi.Add(time.Second))
	if len(m.katAg.kuyruk) != 1 {
		t.Fatalf("hız sınırı: %d", len(m.katAg.kuyruk))
	}

	// Devamı olan doğrudan yanıt, sonraki sayfanın isteğini doğurur.
	m.katAg.kuyruk = nil
	son := simdi.Add(-time.Minute)
	m.katalogIletisiIsle(p2pIletisi(t, ayse, 6, true, katalogMesaji{T: katalogMsgKayitlar, Son: son, Devam: true}), simdi)
	hedefler, iletiler = kuyruktakiler(t, m.katAg)
	if len(iletiler) != 1 || hedefler[0] != ayse.peerID || iletiler[0].T != katalogMsgIste || !iletiler[0].Sonra.Equal(son) || iletiler[0].Isteyen != ben.peerID {
		t.Fatalf("sonraki sayfa isteği %v %+v", hedefler, iletiler)
	}
	// Kendi iletin ve başka kanal yok sayılır.
	kendi := p2pIletisi(t, ben, 7, false, katalogMesaji{T: katalogMsgKayitlar, Kayitlar: []imzaliKayit{ornekDepoKaydi(t, ayse, "000000000000000b", 1, nil)}})
	baska := p2pIletisi(t, ayse, 8, false, katalogMesaji{T: katalogMsgKayitlar, Kayitlar: []imzaliKayit{ornekDepoKaydi(t, ayse, "000000000000000c", 1, nil)}})
	baska.Channel = "baska"
	if m.katalogIletisiIsle(kendi, simdi)+m.katalogIletisiIsle(baska, simdi) != 0 {
		t.Fatal("kendi iletin ya da başka kanal işlendi")
	}
}

func TestKatalogAg_KatilmaVeTik(t *testing.T) {
	ben, uye := yeniTestKimligi(t), yeniTestKimligi(t)
	m, _ := katalogModeli(t, ben)
	m.katAg.durum = katalogAciliyor
	mm, _ := m.katalogKatildi(katalogKatildiMsg{err: &pluginapi.APIError{Status: 403}})
	if a := mm.(model).katAg; a.durum != katalogKapali || !strings.Contains(a.hata, "izni") {
		t.Fatalf("izin yokken: %v %q", a.durum, a.hata)
	}
	m.katAg.durum = katalogAciliyor
	mm, _ = m.katalogKatildi(katalogKatildiMsg{err: &pluginapi.APIError{Status: 404}})
	if a := mm.(model).katAg; a.durum != katalogKapali || !strings.Contains(a.hata, "güncelle") {
		t.Fatalf("eski AND: %v %q", a.durum, a.hata)
	}
	m.katAg.durum, m.katAg.hata = katalogAciliyor, ""
	mm, _ = m.katalogKatildi(katalogKatildiMsg{})
	m = mm.(model)
	if m.katAg.durum != katalogAcik {
		t.Fatal("katılınca katalog açılmalı")
	}

	// İlk tikte çevrimiçi grup arkadaşından eksikler istenir, kendi
	// kayıtların yeniden yayılır.
	m.gruplar = []Grup{{ID: "g", Uyeler: []Uye{{PeerID: ben.peerID}, {PeerID: uye.peerID}}}}
	m.cevrimici[uye.peerID] = true
	if _, _, err := m.kat.ekle(ornekDepoKaydi(t, ben, "000000000000000a", 1, nil), simdi()); err != nil {
		t.Fatal(err)
	}
	m.katAg.gonderiliyor = true // kuyruk gönderime alınmasın, içeriğine bakalım
	mm, _ = m.katalogTik(katalogTikMsg{})
	m = mm.(model)
	hedefler, iletiler := kuyruktakiler(t, m.katAg)
	var istek, yayin bool
	for i, km := range iletiler {
		istek = istek || (km.T == katalogMsgIste && hedefler[i] == uye.peerID)
		yayin = yayin || (km.T == katalogMsgKayitlar && hedefler[i] == "" && len(km.Kayitlar) == 1)
	}
	if !istek || !yayin {
		t.Fatalf("tik: istek %v yayın %v (%v)", istek, yayin, hedefler)
	}
}

// TestKatalogAg_IkiDeltaXArasinda: birinin yayınladığı kayıt, P2P iletisi
// olarak öbürünün kataloğuna girer; yeni açılan, eşinden eksiklerini ister.
func TestKatalogAg_IkiDeltaXArasinda(t *testing.T) {
	ayse, mehmet := yeniTestKimligi(t), yeniTestKimligi(t)
	a, ca := katalogModeli(t, ayse)
	b, cb := katalogModeli(t, mehmet)
	eskiAralik := katalogGonderAraligi
	katalogGonderAraligi = 0
	t.Cleanup(func() { katalogGonderAraligi = eskiAralik })

	gonder := func(m model) {
		t.Helper()
		for len(m.katAg.kuyruk) > 0 || m.katAg.gonderiliyor {
			cmd := m.katalogKuyrukCmd()
			if cmd == nil {
				t.Fatal("kuyruk ilerlemiyor")
			}
			mm, _ := m.katalogGonderildi(cmd().(katalogGonderildiMsg))
			m = mm.(model)
		}
	}
	if err := a.katalogaYayinla(ornekDepoKaydi(t, ayse, "000000000000000a", 1, nil)); err != nil {
		t.Fatal(err)
	}
	gonder(a)
	if len(ca.p2pYayinlar) != 1 {
		t.Fatalf("yayın %d", len(ca.p2pYayinlar))
	}
	ileti := p2pIletisi(t, ayse, 1, false, katalogMesaji{})
	ileti.PayloadB64 = base64.StdEncoding.EncodeToString(ca.p2pYayinlar[0])
	cb.p2pGelenler = append(cb.p2pGelenler, ileti)
	mm, _ := b.katalogPollGeldi(katalogPollMsg(func() katalogPollMsg {
		msgs, imlec, err := cb.P2PPoll(0)
		return katalogPollMsg{msgs: msgs, imlec: imlec, err: err}
	}()))
	b = mm.(model)
	if d := b.kat.depolar("", ""); len(d) != 1 || d[0].K.Sahip != ayse.peerID {
		t.Fatalf("mehmet'in kataloğu %+v", d)
	}
	if b.katAg.imlec != 1 {
		t.Fatalf("imleç %d", b.katAg.imlec)
	}

	// Yeni bir DeltaX (zeynep) mehmet'ten ister, mehmet yanıtlar.
	zeynep := yeniTestKimligi(t)
	z, cz := katalogModeli(t, zeynep)
	b.katalogIletisiIsle(p2pIletisi(t, zeynep, 2, true, katalogMesaji{T: katalogMsgIste, Isteyen: zeynep.peerID}), simdi())
	gonder(b)
	if len(cb.p2pGonderiler) != 1 || cb.p2pGonderiler[0].peer != zeynep.peerID {
		t.Fatalf("yanıt %+v", cb.p2pGonderiler)
	}
	yanit := p2pIletisi(t, mehmet, 1, true, katalogMesaji{})
	yanit.PayloadB64 = base64.StdEncoding.EncodeToString(cb.p2pGonderiler[0].veri)
	cz.p2pGelenler = append(cz.p2pGelenler, yanit)
	if n := z.katalogIletisiIsle(yanit, simdi()); n != 1 {
		t.Fatalf("zeynep %d kayıt aldı", n)
	}
}

func TestKatalogIstekHedefleri_ANDFiltresiVeDortHedef(t *testing.T) {
	ben := yeniTestKimligi(t)
	m, _ := katalogModeli(t, ben)
	katEs := yeniTestKimligi(t).peerID
	grupEs := yeniTestKimligi(t).peerID
	and1 := yeniTestKimligi(t).peerID
	and2 := yeniTestKimligi(t).peerID
	sade1 := yeniTestKimligi(t).peerID
	sade2 := yeniTestKimligi(t).peerID

	m.katAg.esler[katEs] = simdi()
	m.gruplar = []Grup{{ID: "g1", Uyeler: []Uye{{PeerID: ben.peerID}, {PeerID: grupEs}}}}
	m.esler = []pluginapi.PeerInfo{
		{PeerID: sade1, AND: false},
		{PeerID: sade2, AND: false},
		{PeerID: and1, AND: true},
		{PeerID: and2, AND: true},
	}
	for _, p := range []string{katEs, grupEs, and1, and2, sade1, sade2} {
		m.cevrimici[p] = true
	}

	hedefler := m.katalogIstekHedefleri()
	if len(hedefler) != 4 {
		t.Fatalf("hedef sayısı = %d, beklenen 4 (%v)", len(hedefler), hedefler)
	}
	var katVar, grupVar, and1Var, and2Var bool
	for _, h := range hedefler {
		if h == sade1 || h == sade2 {
			t.Fatalf("AND: false olan eş seçilmemeliydi: %s", h)
		}
		katVar = katVar || h == katEs
		grupVar = grupVar || h == grupEs
		and1Var = and1Var || h == and1
		and2Var = and2Var || h == and2
	}
	if !katVar || !grupVar || !and1Var || !and2Var {
		t.Fatalf("beklenen tüm AND hedefleri dolmalı: %v", hedefler)
	}
}
