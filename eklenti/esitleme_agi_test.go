package eklenti

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/pluginapi"
)

// Birkaç üyenin modelini birbirine bağlayan bellek içi ağ: mesajlar ve
// paketler gerçekten karşı tarafta işlenir.

type agIletisi struct {
	kimden, kime string
	metin        string      // DM
	dosya        *sahteDosya // ya da paket
}

type testAgi struct {
	t        *testing.T
	mu       sync.Mutex
	kuyruk   []agIletisi
	uyeler   map[string]*agUyesi
	sira     []string
	dm       int
	paket    int
	enUzunDM int
}

type agUyesi struct {
	m     model
	dizin string
}

// agIstemci, gönderilenleri ağa veren istemcidir.
type agIstemci struct {
	*sahteIstemci
	ag  *testAgi
	ben string
}

func (c agIstemci) SendDM(peer, metin string) error {
	c.ag.mu.Lock()
	defer c.ag.mu.Unlock()
	c.ag.dm++
	c.ag.enUzunDM = max(c.ag.enUzunDM, len(metin))
	c.ag.kuyruk = append(c.ag.kuyruk, agIletisi{kimden: c.ben, kime: peer, metin: metin})
	return nil
}

func (c agIstemci) SendDMQueued(peer, metin string) error { return c.SendDM(peer, metin) }

func (c agIstemci) SendFile(peer, yol string) error {
	veri, err := os.ReadFile(yol)
	if err != nil {
		return err
	}
	c.ag.mu.Lock()
	defer c.ag.mu.Unlock()
	c.ag.paket++
	c.ag.kuyruk = append(c.ag.kuyruk, agIletisi{kimden: c.ben, kime: peer, dosya: &sahteDosya{ad: filepath.Base(yol), veri: veri}})
	return nil
}

func yeniTestAgi(t *testing.T, g Grup) *testAgi {
	ag := &testAgi{t: t, uyeler: map[string]*agUyesi{}}
	for _, u := range g.Uyeler {
		dizin := t.TempDir()
		if err := grupKaydet(dizin, g); err != nil {
			t.Fatal(err)
		}
		m := newModel(agIstemci{&sahteIstemci{}, ag, u.PeerID}, pluginapi.IdentityInfo{Name: u.Ad, PeerID: u.PeerID}, dizin)
		ag.uyeler[u.PeerID] = &agUyesi{m: m, dizin: dizin}
		ag.sira = append(ag.sira, u.PeerID)
	}
	return ag
}

// baglan, verilen üyeleri birbirine çevrimiçi gösterir ve ağ durulana kadar
// iletileri dağıtır.
func (ag *testAgi) baglan(uyeler ...string) {
	for _, ben := range uyeler {
		var esler []pluginapi.PeerInfo
		for _, u := range uyeler {
			if u != ben {
				esler = append(esler, pluginapi.PeerInfo{PeerID: u, AND: true})
			}
		}
		u := ag.uyeler[ben]
		var cmd tea.Cmd
		u.m, cmd = testEslerIsle(u.m, esler)
		sonuclariUygula(&u.m, cmd)
	}
	ag.dagit()
}

func (ag *testAgi) dagit() {
	for tur := 0; ; tur++ {
		ag.mu.Lock()
		if len(ag.kuyruk) == 0 {
			ag.mu.Unlock()
			return
		}
		i := ag.kuyruk[0]
		ag.kuyruk = ag.kuyruk[1:]
		ag.mu.Unlock()
		if tur > 5000 {
			ag.t.Fatal("ağ durulmuyor: iletiler birbirini doğuruyor")
		}
		u := ag.uyeler[i.kime]
		if i.dosya != nil {
			u.m = paketiTeslimEtVeIsle(ag.t, u.m, *i.dosya, i.kimden)
			continue
		}
		if z, ok := zarfCoz(i.metin); ok {
			var cmd tea.Cmd
			u.m, cmd = u.m.zarfIsle(z, i.kimden, time.Now())
			sonuclariUygula(&u.m, cmd)
		}
	}
}

func paketiTeslimEtVeIsle(t *testing.T, m model, d sahteDosya, gonderen string) model {
	t.Helper()
	yol := filepath.Join(t.TempDir(), d.ad)
	if err := os.WriteFile(yol, d.veri, 0o600); err != nil {
		t.Fatal(err)
	}
	mm, cmd := m.dosyaOnayiIstendi(consentPollResultMsg{reqs: []pluginapi.FileConsentReq{{TransferID: "a", SenderID: gonderen, Filename: d.ad}}})
	m = mm.(model)
	sonuclariUygula(&m, cmd)
	mm, cmd = m.dosyalarGeldi(filePollResultMsg{msgs: []pluginapi.FileMsg{{From: gonderen, Filename: d.ad, SavePath: yol}}})
	m = mm.(model)
	sonuclariUygula(&m, cmd)
	return m
}

func (ag *testAgi) sifirla() { ag.dm, ag.paket, ag.enUzunDM = 0, 0, 0 }

func (ag *testAgi) herkesteMi(proje, uc string, uyeler ...string) {
	ag.t.Helper()
	for _, u := range uyeler {
		p, err := projeOku(ag.uyeler[u].dizin, proje)
		if err != nil || p.Dallar["ana"] != uc {
			ag.t.Fatalf("%s üyesinde proje %s ucu %s, beklenen %s (%v)", u, proje, kisaHash(p.Dallar["ana"]), kisaHash(uc), err)
		}
	}
}

func TestGrupEsitleme_HerPaketUyeBasinaBirKez(t *testing.T) {
	g := oeGrup(t, oeA, oeB, oeC, oeBen)
	ag := yeniTestAgi(t, g)
	a := ag.uyeler[oeA.PeerID]
	const projeSayisi = 6
	uclar := map[string]string{}
	var ilk Proje
	for i := range projeSayisi {
		p, err := projeOlustur(a.dizin, g.ID, fmt.Sprintf("proje %d", i), "")
		if err != nil {
			t.Fatal(err)
		}
		uclar[p.ID] = oeKayit(t, a.dizin, p, "ayşe", fmt.Sprintf("v1 %d\n", i))
		ilk = p
	}

	// 1. Üç üye birer kez alır.
	ag.baglan(oeA.PeerID, oeB.PeerID, oeC.PeerID)
	for id, uc := range uclar {
		ag.herkesteMi(id, uc, oeB.PeerID, oeC.PeerID)
	}
	t.Logf("ilk eşitleme: %d mesaj, %d paket", ag.dm, ag.paket)
	if want := projeSayisi * 2; ag.paket != want {
		t.Errorf("ilk eşitlemede %d paket gitti, %d yeterli", ag.paket, want)
	}

	// 2. Dördüncü üye bağlanınca içerik üç üyede de var: birinden alır.
	ag.sifirla()
	ag.baglan(oeA.PeerID, oeB.PeerID, oeC.PeerID, oeBen.PeerID)
	for id, uc := range uclar {
		ag.herkesteMi(id, uc, oeBen.PeerID)
	}
	t.Logf("yeni üye: %d mesaj, %d paket", ag.dm, ag.paket)
	if ag.paket != projeSayisi {
		t.Errorf("yeni üye %d paket aldı, %d yeterli", ag.paket, projeSayisi)
	}

	// 3. Yeni bir kayıt: üye başına bir duyuru ve bir paket.
	ag.sifirla()
	uc := oeKayit(t, a.dizin, ilk, "ayşe", "v2\n")
	taban := time.Now()
	simdi = func() time.Time { return taban.Add(5 * time.Minute) }
	t.Cleanup(func() { simdi = time.Now })
	ag.baglan(oeA.PeerID, oeB.PeerID, oeC.PeerID, oeBen.PeerID)
	ag.herkesteMi(ilk.ID, uc, oeB.PeerID, oeC.PeerID, oeBen.PeerID)
	t.Logf("yeni kayıt: %d mesaj, %d paket", ag.dm, ag.paket)
	if ag.paket != 3 {
		t.Errorf("yeni kayıt için %d paket gitti, 3 yeterli", ag.paket)
	}

	// 4. Değişen bir şey yokken ağ sessizdir.
	ag.sifirla()
	simdi = func() time.Time { return taban.Add(10 * time.Minute) }
	ag.baglan(oeA.PeerID, oeB.PeerID, oeC.PeerID, oeBen.PeerID)
	if ag.dm != 0 || ag.paket != 0 {
		t.Errorf("değişiklik yokken %d mesaj, %d paket gitti", ag.dm, ag.paket)
	}
}

// 60 projeli bir gruba sonradan katılan üye bütün projeleri alır; hiçbir
// mesaj AND'ın sınırını aşmaz.
func TestGrupEsitleme_CokProjeliGrup(t *testing.T) {
	g := oeGrup(t, oeA, oeBen)
	ag := yeniTestAgi(t, g)
	a := ag.uyeler[oeA.PeerID]
	uclar := map[string]string{}
	for i := range 60 {
		p, err := projeOlustur(a.dizin, g.ID, fmt.Sprintf("Uzunca bir proje adı: müşteri taşıma çalışması %d", i), "")
		if err != nil {
			t.Fatal(err)
		}
		uclar[p.ID] = oeKayit(t, a.dizin, p, "ayşe", fmt.Sprintf("%d\n", i))
	}
	ag.baglan(oeA.PeerID, oeBen.PeerID)
	t.Logf("%d mesaj (en uzunu %d), %d paket", ag.dm, ag.enUzunDM, ag.paket)
	for id, uc := range uclar {
		ag.herkesteMi(id, uc, oeBen.PeerID)
	}
	if ag.paket != len(uclar) || ag.enUzunDM > maxZarfMetni {
		t.Errorf("%d paket (beklenen %d), en uzun mesaj %d", ag.paket, len(uclar), ag.enUzunDM)
	}
}

func testEslerIsle(m model, esler []pluginapi.PeerInfo) (model, tea.Cmd) { return m.esleriIsle(esler) }
