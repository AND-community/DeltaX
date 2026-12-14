package eklenti

// etiket.go — etiketler (git tag) ve son kaydı düzeltme (git commit
// --amend). Etiket bir kayda verilen kalıcı addır (ör. "v1.0"); mesajı ve
// yazarı olabilir. Gönderilen paket, gönderilen geçmişteki etiketleri de
// taşır; alan taraf, aynı adı yerelde taşımayan etiketleri alır (git'teki
// gibi var olan bir etiketin üzerine yazılmaz).

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// Etiket, bir kayda verilmiş addır.
type Etiket struct {
	Kayit string    `json:"kayit"`
	Mesaj string    `json:"mesaj,omitempty"`
	Yazar string    `json:"yazar,omitempty"`
	TS    time.Time `json:"ts"`
}

// etiketAdiDenetle, etiket adının dal adlarıyla aynı kurallara uyduğunu
// doğrular (bkz. dalAdiDenetle).
func etiketAdiDenetle(ad string) error {
	if dalAdiDenetle(ad) != nil {
		return fmt.Errorf(dil.T("geçersiz etiket adı: %q"), ad)
	}
	return nil
}

// etiketOlusturIslemi, hash kaydına ad etiketini koyar.
func etiketOlusturIslemi(dataDir, projeID, ad, hash, yazar, mesaj string) error {
	if err := etiketAdiDenetle(ad); err != nil {
		return err
	}
	if _, err := commitOku(dataDir, projeID, hash); err != nil {
		return fmt.Errorf(dil.T("bilinmeyen kayıt ya da dal: %s"), kisaHash(hash))
	}
	_, err := projeyiDegistir(dataDir, projeID, func(p *Proje) error {
		if _, varMi := p.Etiketler[ad]; varMi {
			return fmt.Errorf(dil.T("bu etiket zaten var: %s"), ad)
		}
		if _, varMi := p.Dallar[ad]; varMi {
			return fmt.Errorf(dil.T("bu adda bir dal var: %s"), ad)
		}
		if p.Etiketler == nil {
			p.Etiketler = map[string]Etiket{}
		}
		p.Etiketler[ad] = Etiket{Kayit: hash, Mesaj: strings.TrimSpace(mesaj), Yazar: yazar, TS: time.Now().UTC()}
		return nil
	})
	return err
}

// etiketSilIslemi, etiketi kaldırır; kayıt geçmişte kalır.
func etiketSilIslemi(dataDir, projeID, ad string) error {
	_, err := projeyiDegistir(dataDir, projeID, func(p *Proje) error {
		if _, varMi := p.Etiketler[ad]; !varMi {
			return fmt.Errorf(dil.T("böyle bir etiket yok: %s"), ad)
		}
		delete(p.Etiketler, ad)
		return nil
	})
	return err
}

// etiketAdlari, etiketlerin sıralı adlarıdır.
func etiketAdlari(etiketler map[string]Etiket) []string {
	out := make([]string, 0, len(etiketler))
	for ad := range etiketler {
		out = append(out, ad)
	}
	sort.Strings(out)
	return out
}

// gonderilecekEtiketler, head'den ulaşılabilen kayıtlara konmuş etiketlerdir:
// alan taraf bu kayıtları paketle (ya da önceden) almış olur.
func gonderilecekEtiketler(dataDir string, p Proje, head string) map[string]Etiket {
	if len(p.Etiketler) == 0 || head == "" {
		return nil
	}
	atalar := atalariTopla(dataDir, p.ID, head)
	out := map[string]Etiket{}
	for ad, e := range p.Etiketler {
		if atalar[e.Kayit] {
			out[ad] = e
		}
	}
	return out
}

// gelenEtiketleriAl, bir üyeden gelen etiketlerden geçerli olanları p'ye
// ekler: ad geçerli, kayıt yerelde var ve bu ad yerelde (etiket ya da dal
// olarak) kullanılmıyor. Eklenen etiket sayısını döndürür.
func gelenEtiketleriAl(dataDir string, p *Proje, gelen map[string]Etiket) int {
	n := 0
	for ad, e := range gelen {
		if etiketAdiDenetle(ad) != nil || !reHex64.MatchString(e.Kayit) {
			continue
		}
		if _, varMi := p.Etiketler[ad]; varMi {
			continue
		}
		if _, varMi := p.Dallar[ad]; varMi {
			continue
		}
		if tip, _, err := nesneOku(dataDir, p.ID, e.Kayit); err != nil || tip != 'C' {
			continue
		}
		if p.Etiketler == nil {
			p.Etiketler = map[string]Etiket{}
		}
		p.Etiketler[ad] = e
		n++
	}
	return n
}

// ─── Son kaydı düzeltme ─────────────────────────────────────────────────────

// paylasildiMi, kaydın bir grup üyesine ulaştığı biliniyor mu: bir üyeden
// gelen ya da bir üyeye gönderilen herhangi bir uç onu içeriyorsa evet.
func paylasildiMi(dataDir string, p Proje, hash string) bool {
	kumeler := []map[string]string{p.Uzaklar, p.Gonderilen}
	for _, uclar := range p.CihazUclari {
		kumeler = append(kumeler, uclar) // öbür kendi cihazlara geçmiş uçlar
	}
	for _, uclar := range kumeler {
		for _, uc := range uclar {
			if uc == hash || atalariTopla(dataDir, p.ID, uc)[hash] {
				return true
			}
		}
	}
	return false
}

// kayitDuzelt, etkin dalın son kaydını çalışma klasörünün şimdiki hâli ve
// (boş değilse) yeni mesajla değiştirir (git commit --amend): yeni kayıt eski
// kaydın ebeveynlerini alır, eski kayıt dalda kalmaz. Son kayıt grup
// üyeleriyle paylaşılmışsa, geçmişler ayrılacağı için zorla olmadan yapılmaz.
func kayitDuzelt(dataDir, projeID, yazar, mesaj string, zorla bool) (kayitBilgisi, error) {
	var b kayitBilgisi
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return b, err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return b, err
	}
	if is, bekliyor := bekleyenIslemOku(dataDir, projeID); bekliyor {
		return b, errIslemVar(is)
	}
	head := p.Dallar[p.AktifDal]
	if head == "" {
		return b, fmt.Errorf(dil.T("%s dalında henüz kayıt yok"), p.AktifDal)
	}
	if err := gecmisYazmaEngeli(dataDir, p); err != nil {
		return b, err
	}
	if !zorla && paylasildiMi(dataDir, p, head) {
		return b, errors.New(dil.T("son kayıt grup üyeleriyle paylaşıldı; düzeltmek geçmişleri ayırır (yine de yapmak için --zorla)"))
	}
	eski, err := commitOku(dataDir, projeID, head)
	if err != nil {
		return b, err
	}
	if strings.TrimSpace(mesaj) == "" {
		mesaj = eski.Mesaj
	}
	agac, atlanan, err := kaydedilecekAgac(dataDir, projeID, p.calismaDizini(dataDir), eski.Agac, false)
	if err != nil {
		return b, err
	}
	if agac == eski.Agac && mesaj == eski.Mesaj {
		return b, hataCevir(errDegisiklikYok)
	}
	hash, err := commitOlustur(dataDir, projeID, agac, eski.Ebeveynler, yazar, mesaj)
	if err != nil {
		return b, err
	}
	p.Dallar[p.AktifDal] = hash
	if err := projeKaydet(dataDir, p); err != nil {
		return b, err
	}
	hazirlikBosalt(dataDir, projeID)
	return kayitBilgisi{hash: hash, atlanan: atlanan}, nil
}

// ─── Süslemeler ─────────────────────────────────────────────────────────────

// kayitSuslemeleri, kayıt başına günlükte yanında gösterilecek dal ve etiket
// adlarıdır (git log --decorate): "⎇ ana", "etiket: v1.0".
func kayitSuslemeleri(p Proje) map[string][]string {
	out := map[string][]string{}
	for _, ad := range dalAnahtarlari(p.Dallar) {
		if h := p.Dallar[ad]; h != "" {
			out[h] = append(out[h], "⎇ "+ad)
		}
	}
	for _, ad := range etiketAdlari(p.Etiketler) {
		h := p.Etiketler[ad].Kayit
		out[h] = append(out[h], dil.T("etiket:")+" "+ad)
	}
	return out
}
