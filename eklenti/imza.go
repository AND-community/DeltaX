package eklenti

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
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"sync"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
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
	c.YazarPeer, c.Imza = veriImzala(func(peer string) []byte {
		c.YazarPeer = peer
		return commitImzaVerisi(*c)
	})
}

// olayImzala, imzalayıcı varsa olayı imzalar (bkz. commitImzala).
func olayImzala(o *Olay) {
	o.YazarPeer, o.Imza = veriImzala(func(peer string) []byte {
		o.YazarPeer = peer
		return olayImzaVerisi(*o)
	})
}

// veriImzala, imzalanacak veriyi (imzalayanın Peer ID'si yazılmış hâliyle)
// veri'den alıp imzalatır; imzalayıcı yoksa ya da imzalama başarısız olursa
// boş döner ve hatayı sonImzaHatasi'na yazar.
func veriImzala(veri func(peerID string) []byte) (peerID, imza string) {
	imzaMu.Lock()
	defer imzaMu.Unlock()
	s := kayitImzalayicisi
	sonImzaHatasi = nil
	if s == nil || s.peerID == "" {
		return "", ""
	}
	ham, gelenPeer, err := s.imzala(veri(s.peerID))
	if err == nil && gelenPeer != s.peerID {
		err = errImzalayanFarkli
	}
	if err != nil {
		sonImzaHatasi = err
		return "", ""
	}
	return s.peerID, base64.StdEncoding.EncodeToString(ham)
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
	return imzaDurumAciklamasi(g, c.YazarPeer, d), d
}

// imzaDurumAciklamasi, bir kaydın ya da olayın imzasının açıklamasıdır.
func imzaDurumAciklamasi(g Grup, peer string, d imzaDurumu) string {
	switch d {
	case imzaGecerli:
		for _, u := range g.Uyeler {
			if u.PeerID == peer && u.Ad != "" {
				return dil.F("✓ %s imzaladı (%s)", u.Ad, kisaPeer(peer))
			}
		}
		return dil.F("✓ %s imzaladı (grup üyesi değil)", kisaPeer(peer))
	case imzaGecersiz:
		return dil.T("✗ geçersiz imza: kayıt değiştirilmiş ya da sahte")
	}
	return dil.T("imzasız")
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
	return imzaDogrula(c.YazarPeer, c.Imza, commitImzaVerisi(c))
}

// imzaDogrula, peerID'nin imzaB64 ile veriyi imzaladığını doğrular: açık
// anahtar Peer ID'den çıkar, imzalanan baytlar AND'ın alan ayırıcısıyla
// sarılmış veridir.
func imzaDogrula(peerID, imzaB64 string, veri []byte) imzaDurumu {
	if imzaB64 == "" && peerID == "" {
		return imzaYok
	}
	imza, err := base64.StdEncoding.DecodeString(imzaB64)
	if err != nil || len(imza) == 0 {
		return imzaGecersiz
	}
	pub, ok := ed25519PeerAnahtari(peerID)
	if !ok || !ed25519.Verify(pub, pluginapi.EklentiImzaVerisi(eklentiAdi, veri), imza) {
		return imzaGecersiz
	}
	return imzaGecerli
}

// ed25519PeerOneki, Ed25519 anahtarlı bir Peer ID'nin baytlarının başıdır:
// "identity" multihash (kod 0x00, uzunluk 36) içinde protobuf PublicKey
// {Type (1): Ed25519 = 1, Data (2): 32 bayt}. Ardından anahtarın 32 baytı
// gelir.
var ed25519PeerOneki = []byte{0x00, 0x24, 0x08, 0x01, 0x12, 0x20}

// ed25519PeerAnahtari, bir libp2p Peer ID'sinden ("12D3KooW…", base58btc)
// Ed25519 açık anahtarını çıkarır. AND kimlikleri Ed25519'dur; başka anahtar
// türlerinin (RSA, secp256k1…) Peer ID'leri doğrulanamaz sayılır. (libp2p'nin
// peer paketi yerine: o, eklentiye yalnızca bunun için 15 MB katıyordu.)
func ed25519PeerAnahtari(peerID string) (ed25519.PublicKey, bool) {
	b, ok := base58Coz(peerID)
	if !ok || len(b) != len(ed25519PeerOneki)+ed25519.PublicKeySize || !bytes.HasPrefix(b, ed25519PeerOneki) {
		return nil, false
	}
	return ed25519.PublicKey(b[len(ed25519PeerOneki):]), true
}

const base58Alfabesi = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// base58Coz, base58btc (Bitcoin alfabesi) metni çözer; baştaki her "1" bir
// sıfır bayttır.
func base58Coz(s string) ([]byte, bool) {
	if s == "" || len(s) > 128 {
		return nil, false
	}
	n, taban := new(big.Int), big.NewInt(58)
	for _, c := range s {
		i := strings.IndexRune(base58Alfabesi, c)
		if i < 0 {
			return nil, false
		}
		n.Mul(n, taban).Add(n, big.NewInt(int64(i)))
	}
	sifirlar := len(s) - len(strings.TrimLeft(s, "1"))
	return append(make([]byte, sifirlar), n.Bytes()...), true
}
