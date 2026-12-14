package eklenti

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	lp2pcrypto "github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/lucian95511/and/pluginapi"
)

// testImzalayicisi, AND'ın POST /api/v1/sign'ı gibi imzalayan (alan ayırıcı
// ve eklenti adıyla) bir imzalayıcı kurar ve test bitince kaldırır.
func testImzalayicisi(t *testing.T) (peerID string) {
	t.Helper()
	priv, pub, err := lp2pcrypto.GenerateEd25519Key(nil)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := peer.IDFromPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	eski := kayitImzalayicisi
	kayitImzalayicisi = &imzalayici{peerID: pid.String(), imzala: func(veri []byte) ([]byte, string, error) {
		imza, err := priv.Sign(pluginapi.EklentiImzaVerisi(eklentiAdi, veri))
		return imza, pid.String(), err
	}}
	t.Cleanup(func() { kayitImzalayicisi = eski })
	return pid.String()
}

func TestKayitImzalanir(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", "1\n")
	imzasiz := mustKayit(t, dataDir, p.ID, "imzasız")
	if c, _ := commitOku(dataDir, p.ID, imzasiz); kayitImzaDurumu(c) != imzaYok {
		t.Error("imzalayıcı yokken kayıt imzasız olmalı")
	}

	peerID := testImzalayicisi(t)
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", "2\n")
	h := mustKayit(t, dataDir, p.ID, "imzalı")
	c, _ := commitOku(dataDir, p.ID, h)
	if c.YazarPeer != peerID || c.Imza == "" || kayitImzaDurumu(c) != imzaGecerli {
		t.Fatalf("imzalı kayıt bekleniyordu: %+v (%v)", c, kayitImzaDurumu(c))
	}

	// İçeriği değiştirilmiş kayıt (ör. mesajı) geçersizdir.
	sahte := c
	sahte.Mesaj = "değiştirildi"
	if kayitImzaDurumu(sahte) != imzaGecersiz {
		t.Error("değiştirilmiş kayıt geçersiz sayılmalı")
	}
	// Başka bir eşin adına (YazarPeer'i değiştirerek) gösterilemez.
	baska := testImzalayicisi(t)
	sahte = c
	sahte.YazarPeer = baska
	if kayitImzaDurumu(sahte) != imzaGecersiz {
		t.Error("başka eşin Peer ID'siyle geçersiz sayılmalı")
	}
	// Ham veriyle (alan ayırıcısız) yapılmış imza geçmez.
	sahte = c
	sahte.Imza = c.Imza[:len(c.Imza)-4] + "AAAA"
	if kayitImzaDurumu(sahte) != imzaGecersiz {
		t.Error("bozuk imza geçersiz sayılmalı")
	}
}

// TestKayitImza_EskiKayitlarAyniKalir: imza alanları boşken kayıt nesnesi
// eskisiyle aynı baytlara serileşir (eski kayıtların adresi değişmez).
func TestKayitImza_EskiKayitlarAyniKalir(t *testing.T) {
	data, _ := json.Marshal(Commit{Agac: "a", Yazar: "y", Mesaj: "m"})
	if strings.Contains(string(data), "yazar_peer") || strings.Contains(string(data), "imza") {
		t.Errorf("boş imza alanları serileşmemeli: %s", data)
	}
}

// TestKayitImza_HataOlursaImzasiz: imzalayıcı hata verirse kayıt yine
// oluşturulur, imzasız olur ve hata bildirilir.
func TestKayitImza_HataOlursaImzasiz(t *testing.T) {
	dataDir, p := testProjesiKur(t)
	eski := kayitImzalayicisi
	kayitImzalayicisi = &imzalayici{peerID: "12D3KooWX", imzala: func([]byte) ([]byte, string, error) {
		return nil, "", errors.New("AND kapalı")
	}}
	t.Cleanup(func() { kayitImzalayicisi = eski })
	yazDosya(t, p.calismaDizini(dataDir), "a.txt", "1\n")
	h := mustKayit(t, dataDir, p.ID, "x")
	c, _ := commitOku(dataDir, p.ID, h)
	if c.Imza != "" || c.YazarPeer != "" || kayitImzaDurumu(c) != imzaYok {
		t.Errorf("imzasız kayıt bekleniyordu: %+v", c)
	}
	if sonImzaHatasi == nil {
		t.Error("imza hatası bildirilmeli")
	}
}

func TestCLI_ImzaGosterilir(t *testing.T) {
	dataDir, klasor, p := cliKur(t)
	peerID := testImzalayicisi(t)
	g, _ := grupOku(dataDir, p.GrupID)
	g.uyeEkleGuncelle(Uye{Ad: "ayşe", PeerID: peerID})
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, klasor, "a.txt", "1\n")
	cliTamam(t, dataDir, klasor, "commit", "-m", "imzalı kayıt")
	icerir(t, cliTamam(t, dataDir, klasor, "log"), "İmza:", "✓", "ayşe")
}

// TestEd25519PeerAnahtari: Peer ID'den çıkan anahtar libp2p'ninkiyle aynıdır;
// Ed25519 olmayan ve bozuk Peer ID'ler doğrulanamaz.
func TestEd25519PeerAnahtari(t *testing.T) {
	for range 50 {
		_, pub, err := lp2pcrypto.GenerateEd25519Key(nil)
		if err != nil {
			t.Fatal(err)
		}
		pid, _ := peer.IDFromPublicKey(pub)
		ham, _ := pub.Raw()
		got, ok := ed25519PeerAnahtari(pid.String())
		if !ok || string(got) != string(ham) {
			t.Fatalf("%s: %x (%v), beklenen %x", pid, got, ok, ham)
		}
	}
	_, secp, _ := lp2pcrypto.GenerateSecp256k1Key(nil)
	secpID, _ := peer.IDFromPublicKey(secp)
	gecerli, _ := testKimligiUret(t)
	for _, s := range []string{secpID.String(), "", "QmYyQSo1c1Ym7orWxLYvCrM2EmxFTANf8wXmmE7DWjhx5N", gecerli[:len(gecerli)-1], gecerli + "1", "12D3KooW0OIl", strings.Repeat("z", 200)} {
		if _, ok := ed25519PeerAnahtari(s); ok {
			t.Errorf("%q doğrulanabilir sayıldı", s)
		}
	}
}

// testKimligiUret, rastgele bir Ed25519 Peer ID'si döndürür.
func testKimligiUret(t *testing.T) (string, lp2pcrypto.PrivKey) {
	t.Helper()
	priv, pub, err := lp2pcrypto.GenerateEd25519Key(nil)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := peer.IDFromPublicKey(pub)
	return pid.String(), priv
}
