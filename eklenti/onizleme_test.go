//go:build onizleme

package eklenti

// onizleme_test.go — zengin proje sayfasını örnek bir projeyle (kayıtlar, dal,
// sürüm, sorunlar, satır yorumlu bir birleştirme isteği) tarayıcıda açan
// önizleme sunucusu. Sayfanın AND.send/onMessage'ı HTTP üzerinden gerçek
// DeltaX modeline bağlanır; sayfadaki işlemler (yorum, onay…) gerçekten
// çalışır. Normal derlemeye girmez:
//
//	DELTAX_ONIZLEME=127.0.0.1:8765 go test -tags onizleme -run TestOnizleme -v ./Eklentiler/DeltaX/eklenti
//
// Sonra http://127.0.0.1:8765/ açılır (telefonu denemek için tarayıcının
// cihaz görünümüyle); DELTAX_ONIZLEME_DIL=en dili seçer, /kapat sunucuyu
// kapatır (yoksa 25 dakika sonra kapanır).

import (
	"cmp"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucian95511/and/arayuz"
	"github.com/lucian95511/and/arayuz/arayuztest"
	"github.com/lucian95511/and/pluginapi"
)

const onizlemeSDK = `(function(){
  var L = [];
  function al() {
    fetch("/al").then(function (r) { return r.json(); }).then(function (ms) {
      (ms || []).forEach(function (m) { L.forEach(function (f) { try { f(m); } catch (e) { console.error(e); } }); });
      setTimeout(al, 60);
    }).catch(function () { setTimeout(al, 400); });
  }
  window.AND = Object.freeze({
    send: function (v) { fetch("/gonder", { method: "POST", body: JSON.stringify(v) }); },
    onMessage: function (f) { L.push(f); return function () {}; },
    onTheme: function () { return function () {}; },
    notify: function (m, d) { window.__bildirim = (window.__bildirim || []).concat([[m, d]]); },
    copy: function () {},
    openFile: function () { return Promise.resolve({ iptal: true }); },
    saveFile: function () {},
    lang: function () { return "__DIL__"; }
  });
  document.addEventListener("DOMContentLoaded", function () { AND.send({ tur: "hazir" }); al(); });
})();`

const onizlemeReadme = "# Hesap Makinesi\n\nKüçük, bağımlılıksız bir **dört işlem** kütüphanesi ve komut satırı aracı.\n\n## Kurulum\n\n```sh\ngo install example.com/hesap@latest\n```\n\n## Kullanım\n\n```go\nsonuc, err := hesap.Bol(10, 2)\n```\n\n| İşlem | İşlev | Örnek |\n|---|---|---|\n| Toplama | `Topla` | `Topla(2, 3)` |\n| Bölme | `Bol` | `Bol(10, 2)` |\n\n- Testler: `go test ./...`\n- Lisans: MIT\n"

const onizlemeHesap = `// Package hesap, dört işlemi yapan küçük bir kütüphanedir.
package hesap

// Topla, iki sayının toplamıdır.
func Topla(a, b float64) float64 {
	return a + b
}

// Cikar, a'dan b'nin farkıdır.
func Cikar(a, b float64) float64 {
	return a - b
}

// Carp, iki sayının çarpımıdır.
func Carp(a, b float64) float64 {
	return a * b
}

// Bol, a'nın b'ye bölümüdür.
func Bol(a, b float64) float64 {
	return a / b
}
`

const onizlemeHesapYeni = `// Package hesap, dört işlemi yapan küçük bir kütüphanedir.
package hesap

import "errors"

// ErrSifiraBolme, sıfıra bölmeye çalışıldığında döner.
var ErrSifiraBolme = errors.New("hesap: sıfıra bölme")

// Topla, iki sayının toplamıdır.
func Topla(a, b float64) float64 {
	return a + b
}

// Cikar, a'dan b'nin farkıdır.
func Cikar(a, b float64) float64 {
	return a - b
}

// Carp, iki sayının çarpımıdır.
func Carp(a, b float64) float64 {
	return a * b
}

// Bol, a'nın b'ye bölümüdür; b sıfırsa ErrSifiraBolme döner.
func Bol(a, b float64) (float64, error) {
	if b == 0 {
		return 0, ErrSifiraBolme
	}
	return a / b, nil
}
`

const onizlemeMain = `package main

import (
	"fmt"
	"os"
	"strconv"

	"example.com/hesap/hesap"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "kullanım: hesap <sayı> <işlem> <sayı>")
		os.Exit(2)
	}
	a, _ := strconv.ParseFloat(os.Args[1], 64)
	b, _ := strconv.ParseFloat(os.Args[3], 64)
	switch os.Args[2] {
	case "+":
		fmt.Println(hesap.Topla(a, b))
	case "/":
		fmt.Println(hesap.Bol(a, b))
	}
}
`

func TestOnizleme(t *testing.T) {
	adres := os.Getenv("DELTAX_ONIZLEME")
	if adres == "" {
		t.Skip("DELTAX_ONIZLEME=127.0.0.1:<port> ile çalışır")
	}
	// Yalnızca bu bilgisayardan açılır: sayfa gerçek işlemler yapabilir.
	if host, _, err := net.SplitHostPort(adres); err != nil || !(host == "localhost" || net.ParseIP(host).IsLoopback()) {
		t.Fatalf("DELTAX_ONIZLEME yerel bir adres olmalı (ör. 127.0.0.1:8765): %q", adres)
	}
	dilKodu := cmp.Or(os.Getenv("DELTAX_ONIZLEME_DIL"), "tr")
	dataDir := t.TempDir()
	ben, ayse, mehmet := yeniTestKimligi(t), yeniTestKimligi(t), yeniTestKimligi(t)
	eski := kayitImzalayicisi
	kayitImzalayicisi = ben.imz
	t.Cleanup(func() { kayitImzalayicisi = eski })

	g := Grup{ID: "0123456789abcdef", Ad: "Açık Kaynak Ekibi", Sir: mustSir(t), KurucuAd: "umut", KurucuPeer: ben.peerID,
		Uyeler: []Uye{{Ad: "umut", PeerID: ben.peerID}, {Ad: "ayşe", PeerID: ayse.peerID}, {Ad: "mehmet", PeerID: mehmet.peerID}}}
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	p, err := projeOlustur(dataDir, g.ID, "hesap-makinesi", "")
	if err != nil {
		t.Fatal(err)
	}
	dir := p.calismaDizini(dataDir)
	kaydetOlarak := func(k testKimligi, ad, mesaj string) string {
		var h string
		k.olarak(t, func() {
			b, err := kayitOlustur(dataDir, p.ID, ad, mesaj)
			if err != nil {
				t.Fatal(err)
			}
			h = b.hash
		})
		return h
	}
	yazDosya(t, dir, "README.md", onizlemeReadme)
	yazDosya(t, dir, "go.mod", "module example.com/hesap\n\ngo 1.24\n")
	yazDosya(t, dir, "hesap/hesap.go", onizlemeHesap)
	yazDosya(t, dir, "main.go", onizlemeMain)
	kaydetOlarak(ben, "umut", "İlk sürüm: dört işlem ve komut satırı aracı")
	yazDosya(t, dir, "hesap/hesap_test.go", "package hesap\n\nimport \"testing\"\n\nfunc TestTopla(t *testing.T) {\n\tif Topla(2, 3) != 5 {\n\t\tt.Fatal(\"2+3\")\n\t}\n}\n")
	kaydetOlarak(ayse, "ayşe", "Toplama için test eklendi")
	if _, err := surumYayinla(dataDir, p.ID, g, "v1.0.0", "ana", "İlk sürüm", "## Neler var\n\n- Dört işlem\n- Komut satırı aracı", Uye{Ad: "umut", PeerID: ben.peerID}); err != nil {
		t.Fatal(err)
	}

	if err := dalOlusturIslemi(dataDir, p.ID, "sifira-bolme", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dalaGecIslemi(dataDir, p.ID, "sifira-bolme"); err != nil {
		t.Fatal(err)
	}
	yazDosya(t, dir, "hesap/hesap.go", onizlemeHesapYeni)
	yazDosya(t, dir, "main.go", strings.Replace(onizlemeMain, "\t\tfmt.Println(hesap.Bol(a, b))\n",
		"\t\tsonuc, err := hesap.Bol(a, b)\n\t\tif err != nil {\n\t\t\tfmt.Fprintln(os.Stderr, err)\n\t\t\tos.Exit(1)\n\t\t}\n\t\tfmt.Println(sonuc)\n", 1))
	kaydetOlarak(ayse, "ayşe", "Sıfıra bölmede hata döndür")
	yazDosya(t, dir, "hesap/hesap_test.go", "package hesap\n\nimport (\n\t\"errors\"\n\t\"testing\"\n)\n\nfunc TestTopla(t *testing.T) {\n\tif Topla(2, 3) != 5 {\n\t\tt.Fatal(\"2+3\")\n\t}\n}\n\nfunc TestSifiraBolme(t *testing.T) {\n\tif _, err := Bol(1, 0); !errors.Is(err, ErrSifiraBolme) {\n\t\tt.Fatalf(\"hata: %v\", err)\n\t}\n}\n")
	uc := kaydetOlarak(ayse, "ayşe", "Sıfıra bölme için test")
	if _, err := dalaGecIslemi(dataDir, p.ID, "ana"); err != nil {
		t.Fatal(err)
	}

	olay := func(k testKimligi, o Olay) string {
		var h string
		k.olarak(t, func() {
			var err error
			if h, err = olayEkle(dataDir, p.ID, o); err != nil {
				t.Fatal(err)
			}
		})
		return h
	}
	sorun := olay(mehmet, Olay{Tur: olaySorun, Baslik: "Sıfıra bölünce program çöküyor", Yazar: "mehmet",
		Metin: "`hesap 1 / 0` çalıştırınca `+Inf` yazıyor, hata vermiyor.\n\n**Beklenen:** anlaşılır bir hata mesajı.\n\n```\n$ hesap 1 / 0\n+Inf\n```"})
	olay(ayse, Olay{Tur: olayYorum, Hedef: sorun, Yazar: "ayşe", Metin: "Bakıyorum; `Bol` hata döndürmeli bence."})
	olay(ben, Olay{Tur: olaySorun, Baslik: "README'de kurulum adımı eksik", Yazar: "umut", Metin: "Go sürümü yazılmamış."})

	var istek string
	ayse.olarak(t, func() {
		var err error
		if istek, err = istekAc(dataDir, p.ID, g, "Sıfıra bölmede hata döndür", "Sıfıra bölme artık `ErrSifiraBolme` döndürüyor.\n\n- `Bol` imzası değişti: `(float64, error)`\n- Komut satırı hatayı yazıp 1 ile çıkıyor\n- Test eklendi", "sifira-bolme", "ana", "ayşe"); err != nil {
			t.Fatal(err)
		}
	})
	olay(mehmet, Olay{Tur: olayYorum, Hedef: istek, Kayit: uc, Yol: "hesap/hesap.go", Satir: 7, Yazar: "mehmet",
		Metin: "Hata metnine paket adını koyman güzel olmuş 👍"})
	olay(mehmet, Olay{Tur: olayYorum, Hedef: istek, Yazar: "mehmet", Metin: "Değişiklik bana iyi görünüyor; README'deki örneği de güncelleyelim mi?"})

	s := arayuztest.Yeni(newModel(&sahteIstemci{}, pluginapi.IdentityInfo{Name: "umut", PeerID: ben.peerID}, dataDir))
	s.Yurut(s.Gonder(arayuz.Merhaba{Surum: arayuz.Surum, Dil: dilKodu}), 2)
	s.Gonder(webUIKurulduMsg{})
	s.Yurut(s.Ac("gruplar", g.ID), 4)
	s.Yurut(s.Ac("projeler", p.ID), 8)
	if modeli(s).aktifProje == nil {
		t.Fatalf("proje açılmadı: %v", arayuztest.Metinler(s.Ekran()))
	}
	s.WebMesajlari()

	var (
		mu     sync.Mutex
		kuyruk []json.RawMessage
		bitti  = make(chan struct{})
		once   sync.Once
	)
	alt, err := fs.Sub(gomuluUI, gomuluUIKoku)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/_and/sdk.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = io.WriteString(w, strings.ReplaceAll(onizlemeSDK, "__DIL__", dilKodu))
	})
	mux.HandleFunc("/gonder", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		s.Yurut(s.Gonder(arayuz.WebMesaj{Veri: b}), 12)
		kuyruk = append(kuyruk, s.WebMesajlari()...)
		mu.Unlock()
	})
	mux.HandleFunc("/al", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		out := kuyruk
		kuyruk = nil
		mu.Unlock()
		if out == nil {
			out = []json.RawMessage{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/kapat", func(http.ResponseWriter, *http.Request) { once.Do(func() { close(bitti) }) })
	mux.Handle("/", http.FileServer(http.FS(alt)))
	srv := &http.Server{Addr: adres, Handler: mux}
	go func() { _ = srv.ListenAndServe() }()
	t.Logf("HAZIR http://%s/index.html", adres)
	select {
	case <-bitti:
	case <-time.After(25 * time.Minute):
	}
	_ = srv.Close()
}
