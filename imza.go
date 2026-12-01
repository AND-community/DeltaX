package main

// imza.go — kayıtların yazarın AND kimliğiyle imzalanması ve doğrulanması.
//
// Kayıt, yazarın Peer ID'sini (YazarPeer) ve imzasını (Imza) taşır. İmza,
// kaydın Imza'sız JSON'unun AND'a imzalatılmasıdır (POST /api/v1/sign; AND
// veriyi alan ayırıcı ve "DeltaX" adıyla sarar, bkz.
// pluginapi.EklentiImzaVerisi). Doğrulamak için anahtar dağıtmak gerekmez:
// libp2p Peer ID'si yazarın Ed25519 açık anahtarını içerir. Böylece grubun
// herhangi bir üyesi — ya da kayıtları sonradan inceleyen biri — bir kaydın
// gerçekten o eşten çıktığını ve sonradan değiştirilmediğini görür; yalnızca
// kayıttaki "Yazar" adına güvenmek gerekmez.
//
// İmza isteğe bağlıdır: imzalayıcı yoksa (eski AND, izin verilmemiş, komut
// satırında AND kapalı) ya da imzalama başarısız olursa kayıt imzasız
// oluşturulur; eski DeltaX'ler imza alanlarını tanımadan taşır.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/lucian95511/and/dil"
	"github.com/lucian95511/and/pluginapi"
)

// eklentiAdi, imzaların alan ayırıcısındaki addır (manifest'teki ad).
const eklentiAdi = "DeltaX"

// imzalayici, kayıtları imzalayan kimliktir: peerID imzalamadan önce kayda
// yazılır (imzalanan verinin parçasıdır), imzala AND'a imzalatır.
type imzalayici struct {
	peerID string
	imzala func(veri []byte) (imza []byte, peerID string, err error)
}

// kayitImzalayicisi, bu süreçte kayıtları imzalayan kimliktir (bkz. main ve
// cliMain); nil ise kayıtlar imzasızdır.
var kayitImzalayicisi *imzalayici

// sonImzaHatasi, son imzalama denemesinin hatasıdır (başarıda nil). Komut
// satırı, kaydın neden imzasız kaldığını söylemek için okur.
var sonImzaHatasi error

// imzaMu, imzalamayı sıraya koyar: kayıtlar arka plandaki komutlardan
// eşzamanlı oluşturulabilir; sonImzaHatasi ve tekDenemeli'nin durumu tek
// elden değişir.
var imzaMu sync.Mutex

// commitImzaVerisi, imzalanan baytlardır: kaydın Imza alanı boş JSON'u.
func commitImzaVerisi(c Commit) []byte {
	c.Imza = ""
	data, _ := json.Marshal(c)
	return data
}

// commitImzala, imzalayıcı varsa kaydı imzalar; başaramazsa kaydı imzasız
// bırakır ve sonImzaHatasi'na yazar.
func commitImzala(c *Commit) {
	imzaMu.Lock()
	defer imzaMu.Unlock()
	s := kayitImzalayicisi
	sonImzaHatasi = nil
	if s == nil || s.peerID == "" {
		return
	}
	c.YazarPeer = s.peerID
	imza, peerID, err := s.imzala(commitImzaVerisi(*c))
	if err == nil && peerID != s.peerID {
		err = errImzalayanFarkli
	}
	if err != nil {
		c.YazarPeer = ""
		sonImzaHatasi = err
		return
	}
	c.Imza = base64.StdEncoding.EncodeToString(imza)
}

var errImzalayanFarkli = errors.New("imzalayan kimlik beklenenden farklı")

// tekDenemeli, imzala'yı ilk başarısızlıktan sonra bir daha çağırmayan bir
// imzalayıcıdır: izin verilmemişse, AND eskiyse ya da (komut satırında) AND'a
// ulaşılamıyorsa her kayıtta yeniden denemek boşunadır.
func tekDenemeli(peerID string, imzala func(veri []byte) ([]byte, string, error)) *imzalayici {
	var kapali error
	return &imzalayici{peerID: peerID, imzala: func(veri []byte) ([]byte, string, error) {
		if kapali != nil {
			return nil, "", kapali
		}
		imza, p, err := imzala(veri)
		if err != nil {
			kapali = err
		}
		return imza, p, err
	}}
}

// imzaAciklamasi, kaydın imzasının kullanıcıya gösterilecek açıklamasıdır;
// imzalayanın adı grubun üye listesinden gelir.
func imzaAciklamasi(g Grup, c Commit) (string, imzaDurumu) {
	d := kayitImzaDurumu(c)
	switch d {
	case imzaGecerli:
		for _, u := range g.Uyeler {
			if u.PeerID == c.YazarPeer && u.Ad != "" {
				return dil.F("✓ %s imzaladı (%s)", u.Ad, kisaPeer(c.YazarPeer)), d
			}
		}
		return dil.F("✓ %s imzaladı (grup üyesi değil)", kisaPeer(c.YazarPeer)), d
	case imzaGecersiz:
		return dil.T("✗ geçersiz imza: kayıt değiştirilmiş ya da sahte"), d
	}
	return dil.T("imzasız"), d
}

// imzaDurumu, bir kaydın imzasının durumudur.
type imzaDurumu int

const (
	imzaYok      imzaDurumu = iota // imzasız (eski ya da imzalanamamış kayıt)
	imzaGecerli                    // YazarPeer'in anahtarıyla geçerli
	imzaGecersiz                   // imza var ama tutmuyor: kayıt değiştirilmiş ya da sahte
)

// kayitImzaDurumu, kaydın imzasını yazarın Peer ID'sinden çıkan açık
// anahtarla doğrular.
func kayitImzaDurumu(c Commit) imzaDurumu {
	if c.Imza == "" && c.YazarPeer == "" {
		return imzaYok
	}
	imza, err := base64.StdEncoding.DecodeString(c.Imza)
	if err != nil || len(imza) == 0 {
		return imzaGecersiz
	}
	pid, err := peer.Decode(c.YazarPeer)
	if err != nil {
		return imzaGecersiz
	}
	pub, err := pid.ExtractPublicKey()
	if err != nil {
		return imzaGecersiz
	}
	ok, err := pub.Verify(pluginapi.EklentiImzaVerisi(eklentiAdi, commitImzaVerisi(c)), imza)
	if err != nil || !ok {
		return imzaGecersiz
	}
	return imzaGecerli
}
