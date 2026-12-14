package eklenti

// dal_koruma.go — dal koruma kuralları (GitHub'daki branch protection).
// Grubun kurucusu ya da bir yönetici bir projenin bir dalını koruyabilir;
// kural üye listesi güncellemesiyle (davetPayload.DalKurallari) üyelere
// yayılır ve her üye onu kendi bilgisayarında uygular. Korunan bir dal:
//   - silinemez, geçmişi yeniden yazılamaz (son kaydı düzeltme, zorla push);
//   - Istek açıksa doğrudan kayıt almaz: dala yalnızca onaylı birleştirme
//     isteklerinin kayıtları girer. Ya dal isteğin ucuna ileri sarılır ya da
//     ikinci ebeveyni isteğin ucu olan, ağacı iki ebeveynin kendiliğinden
//     (çakışmasız, elle değiştirilmemiş) birleşimi olan bir birleştirme kaydı
//     oluşur. Üyelerin aynı dala ayrı ayrı birleştirdiği istekler de böyle
//     bir birleştirme kaydıyla buluşur. Çakışmalar korumalı dalda çözülmez;
//     istek dalında çözülüp istek güncellenir;
//   - Onay > 0 ise isteğin birleşmesi için en az o kadar imzalı onay gerekir
//     (son güncellemeden sonra, isteği açan dışındaki üyelerden);
//   - Kontrol açıksa isteğin güncel ucundaki kontroller geçmiş olmalıdır
//     (bkz. kontrol.go: her üyenin o uçtaki son sonucu, hiçbiri kalmamış);
//   - Imza açıksa dala giren her kayıt bir grup üyesince imzalanmış olmalıdır.
// Denetim dalın ucu her değiştiğinde yapılır: kayıt, birleştirme (bir
// üyeden gelen uç dahil), kayıt uygulama, Git köprüsünden push ya da içe
// aktarma. Dal henüz boşken (ilk kayıt, projeyi ilk alış) denetlenecek bir
// geçmiş yoktur. Eski DeltaX sürümleri kuralları bilmez ve uygulamaz.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
)

// enCokOnay, bir kuralın isteyebileceği en çok onay sayısıdır.
const enCokOnay = 10

// DalKurali, bir projenin bir dalının korumasıdır.
type DalKurali struct {
	Proje string `json:"proje"`
	Dal   string `json:"dal"`
	// Istek: dala yalnızca onaylı birleştirme istekleriyle kayıt girer.
	Istek bool `json:"istek,omitempty"`
	// Onay: isteğin birleşmesi için gereken en az imzalı onay sayısı; 0'dan
	// büyükse Istek de açıktır.
	Onay int `json:"onay,omitempty"`
	// Imza: dala giren her kayıt bir grup üyesince imzalanmış olmalı.
	Imza bool `json:"imza,omitempty"`
	// Kontrol: isteğin birleşmesi için güncel ucundaki kontroller (bkz.
	// kontrol.go) geçmiş olmalı; açıksa Istek de açıktır.
	Kontrol bool `json:"kontrol,omitempty"`
}

// istekZorunlu, dala doğrudan kayıt girip giremeyeceğidir.
func (k DalKurali) istekZorunlu() bool { return k.Istek || k.Onay > 0 || k.Kontrol }

// kontrollerYeterli, birleştirme anında isteğin kontrollerinin kuralı
// karşılayıp karşılamadığıdır: ucundaki rozet "geçti" olmalı (her üyenin
// son sonucu geçmiş).
func (k DalKurali) kontrollerYeterli(istek Konu) bool {
	if !k.Kontrol {
		return true
	}
	_, gecti, varMi := istek.kontrolDurumu()
	return varMi && gecti
}

// kontrollerGecmis, gelen uçların denetiminde isteğin ucunda en az bir
// geçen sonuç olduğudur. Tek yönlüdür: sonradan (ya da geriye tarihli)
// gelen bir "kaldı" sonucu, birleşmiş bir isteğin kayıtlarını geriye dönük
// reddettirip eşitlemeyi bozamaz.
func (k DalKurali) kontrollerGecmis(istek Konu) bool {
	return !k.Kontrol || slices.ContainsFunc(istek.Kontroller, func(c kontrolKaydi) bool { return c.Kayit == istek.Uc && c.gecti() })
}

// dalKurali, projenin dalının korumasıdır (yoksa false).
func (g *Grup) dalKurali(projeID, dal string) (DalKurali, bool) {
	for _, k := range g.DalKurallari {
		if k.Proje == projeID && k.Dal == dal {
			return k, true
		}
	}
	return DalKurali{}, false
}

// projeKurallari, projenin korunan dallarıdır (dal adına göre sıralı).
func (g *Grup) projeKurallari(projeID string) []DalKurali {
	var out []DalKurali
	for _, k := range g.DalKurallari {
		if k.Proje == projeID {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b DalKurali) int { return strings.Compare(a.Dal, b.Dal) })
	return out
}

// dalKurallariniTemizle, ağdan gelen kuralları süzer: geçersiz proje ya da
// dal adı atılır, onay sayısı sınırlanır, aynı dalın ilk kuralı kalır.
func dalKurallariniTemizle(kurallar []DalKurali) []DalKurali {
	out := []DalKurali{}
	for _, k := range kurallar {
		if !reRastgeleID.MatchString(k.Proje) || dalAdiDenetle(k.Dal) != nil {
			continue
		}
		if slices.ContainsFunc(out, func(x DalKurali) bool { return x.Proje == k.Proje && x.Dal == k.Dal }) {
			continue
		}
		k.Onay = min(max(k.Onay, 0), enCokOnay)
		out = append(out, k)
	}
	return out
}

// dalKurallariYukunu, üye listesi güncellemesinde gönderilen kurallardır:
// kural yoksa da boş bir liste gider (nil, "eski sürüm, bildiğini koru"
// demektir; kaldırılan son kural böyle yayılır).
func dalKurallariYukunu(g Grup) *[]DalKurali {
	kurallar := append([]DalKurali{}, g.DalKurallari...)
	return &kurallar
}

// dalKuraliKoy, bir dalın korumasını koyar ya da değiştirir (yalnızca kurucu
// ya da bir yönetici). Kaydeder; üyelere yaymak çağıranın işidir.
func dalKuraliKoy(dataDir string, g Grup, ben Uye, k DalKurali) (Grup, error) {
	if !g.yetkiliMi(ben.PeerID) {
		return g, errors.New(dil.T("dal korumasını yalnızca grubun kurucusu ya da bir yönetici değiştirebilir"))
	}
	if err := dalAdiDenetle(k.Dal); err != nil {
		return g, err
	}
	if k.Onay < 0 || k.Onay > enCokOnay {
		return g, fmt.Errorf(dil.T("onay sayısı 0 ile %d arasında olmalı"), enCokOnay)
	}
	if k.Onay > 0 || k.Kontrol {
		k.Istek = true
	}
	g.DalKurallari = slices.DeleteFunc(slices.Clone(g.DalKurallari), func(x DalKurali) bool { return x.Proje == k.Proje && x.Dal == k.Dal })
	g.DalKurallari = append(g.DalKurallari, k)
	return g, grupKaydet(dataDir, g)
}

// dalKuraliKaldir, bir dalın korumasını kaldırır (yalnızca kurucu ya da bir
// yönetici).
func dalKuraliKaldir(dataDir string, g Grup, ben Uye, projeID, dal string) (Grup, error) {
	if !g.yetkiliMi(ben.PeerID) {
		return g, errors.New(dil.T("dal korumasını yalnızca grubun kurucusu ya da bir yönetici değiştirebilir"))
	}
	if _, ok := g.dalKurali(projeID, dal); !ok {
		return g, fmt.Errorf(dil.T("%s dalı korumalı değil"), dal)
	}
	g.DalKurallari = slices.DeleteFunc(slices.Clone(g.DalKurallari), func(x DalKurali) bool { return x.Proje == projeID && x.Dal == dal })
	return g, grupKaydet(dataDir, g)
}

// dalKuraliMetni, kuralın tek satırlık açıklamasıdır.
func dalKuraliMetni(k DalKurali) string {
	var parcalar []string
	switch {
	case k.Onay > 0:
		parcalar = append(parcalar, dil.F("istekle, %d onay", k.Onay))
	case k.istekZorunlu():
		parcalar = append(parcalar, dil.T("yalnızca istekle"))
	}
	if k.Kontrol {
		parcalar = append(parcalar, dil.T("kontroller geçmeli"))
	}
	if k.Imza {
		parcalar = append(parcalar, dil.T("imzalı kayıtlar"))
	}
	parcalar = append(parcalar, dil.T("silinemez"))
	return strings.Join(parcalar, " · ")
}

// projeDalKurali, projenin grubunu ve dalın korumasını okur.
func projeDalKurali(dataDir string, p Proje, dal string) (Grup, DalKurali, bool) {
	g, err := grupOku(dataDir, p.GrupID)
	if err != nil {
		return Grup{}, DalKurali{}, false
	}
	k, ok := g.dalKurali(p.ID, dal)
	return g, k, ok
}

// dogrudanKayitEngeli, etkin dala doğrudan kayıt (kaydet, kayıt uygula,
// tersine çevir) eklenemiyorsa nedenidir. Boş dal muaftır.
func dogrudanKayitEngeli(dataDir string, p Proje) error {
	if p.Dallar[p.AktifDal] == "" {
		return nil
	}
	if _, k, ok := projeDalKurali(dataDir, p, p.AktifDal); ok && k.istekZorunlu() {
		return fmt.Errorf(dil.T("%s dalı korumalı: değişiklikler bu dala yalnızca birleştirme isteğiyle girer — yeni bir dalda kaydedip istek aç"), p.AktifDal)
	}
	return nil
}

// istekOnayEngeli, isteğin hedef dalı korumalıysa birleşmesine yetecek onayı
// ya da geçmiş kontrolleri olmadığıdır.
func istekOnayEngeli(g Grup, projeID string, k Konu) error {
	kural, ok := g.dalKurali(projeID, k.HedefDal)
	switch {
	case !ok:
		return nil
	case len(k.Onaylayanlar) < kural.Onay:
		return fmt.Errorf(dil.T("%s dalı korumalı: birleştirmek için gereken onaylar %d/%d"), k.HedefDal, len(k.Onaylayanlar), kural.Onay)
	case !kural.kontrollerYeterli(k):
		return fmt.Errorf(dil.T("%s dalı korumalı: birleştirmek için isteğin son kaydındaki kontroller geçmeli"), k.HedefDal)
	}
	return nil
}

// istekOnayDurumu, korumalı dala giden bir isteğin birleşmeye hazır olup
// olmadığıdır ("Gereken onaylar: 1/2", geçmemiş gereken kontroller); dal
// korumalı değilse ya da ne onay ne kontrol istiyorsa boştur.
func istekOnayDurumu(g Grup, projeID string, k Konu) (metin string, yeterli bool) {
	kural, ok := g.dalKurali(projeID, k.HedefDal)
	if !ok || (kural.Onay == 0 && !kural.Kontrol) {
		return "", true
	}
	onayVar, kontrolVar := len(k.Onaylayanlar) >= kural.Onay, kural.kontrollerYeterli(k)
	switch {
	case kural.Onay > 0 && !kontrolVar:
		metin = dil.F("Gereken onaylar: %d/%d", len(k.Onaylayanlar), kural.Onay) + " · " + dil.T("kontrollerin geçmesi gerekiyor")
	case kural.Onay > 0:
		metin = dil.F("Gereken onaylar: %d/%d", len(k.Onaylayanlar), kural.Onay)
	case !kontrolVar:
		metin = dil.T("Birleştirmek için kontrollerin geçmesi gerekiyor")
	}
	return metin, onayVar && kontrolVar
}

// gecmisYazmaEngeli, etkin dalın son kaydı düzeltilemiyorsa nedenidir.
func gecmisYazmaEngeli(dataDir string, p Proje) error {
	if _, _, ok := projeDalKurali(dataDir, p, p.AktifDal); ok && p.Dallar[p.AktifDal] != "" {
		return fmt.Errorf(dil.T("%s dalı korumalı: geçmişi yeniden yazılamaz"), p.AktifDal)
	}
	return nil
}

// dalKorumaDenetle, dal'ın ucunun eski'den yeni'ye geçmesine dalın
// korumasının izin verip vermediğidir. yeni "" ise dal silinecektir.
func dalKorumaDenetle(dataDir string, p Proje, g Grup, dal, eski, yeni string) error {
	kural, ok := g.dalKurali(p.ID, dal)
	if !ok || eski == "" || eski == yeni {
		return nil
	}
	if yeni == "" {
		return fmt.Errorf(dil.T("%s dalı korumalı: silinemez"), dal)
	}
	if !atalariTopla(dataDir, p.ID, yeni)[eski] {
		return fmt.Errorf(dil.T("%s dalı korumalı: geçmişi yeniden yazılamaz"), dal)
	}
	if err := dalImzaDenetle(dataDir, p, g, kural, yeni, eski); err != nil {
		return err
	}
	if !kural.istekZorunlu() {
		return nil
	}
	d := korumaDenetcisi{dataDir: dataDir, projeID: p.ID, dal: dal,
		kabul: atalariTopla(dataDir, p.ID, eski), onayli: onayliIstekUclari(dataDir, p.ID, g, kural)}
	return d.hakli(yeni, 0)
}

// dalImzaDenetle, kural imza istiyorsa yeni'den gelip eski'de olmayan her
// kaydın bir grup üyesince imzalandığını denetler.
func dalImzaDenetle(dataDir string, p Proje, g Grup, kural DalKurali, yeni, eski string) error {
	if !kural.Imza {
		return nil
	}
	for _, k := range farkliKayitlar(dataDir, p.ID, yeni, eski, 1<<30) {
		if kayitImzaDurumu(k.Commit) != imzaGecerli || !g.uyeMi(k.Commit.YazarPeer) {
			return fmt.Errorf(dil.T("%s dalı korumalı: %s kaydı bir grup üyesince imzalanmamış"), kural.Dal, kisaHash(k.Hash))
		}
	}
	return nil
}

// onayliIstekUclari, kuralın dalına birleşebilecek isteklerin uçlarıdır:
// dalı hedefleyen, bir üyenin imzalayıp açtığı, kapatılmamış, yeterince
// onaylanmış ve (kural istiyorsa) ucunda geçen bir kontrol sonucu olan
// istekler.
func onayliIstekUclari(dataDir, projeID string, g Grup, kural DalKurali) map[string]bool {
	out := map[string]bool{}
	for _, k := range konulariOku(dataDir, projeID, g) {
		if k.Tur == olayIstek && k.HedefDal == kural.Dal && k.Durum != durumKapali && k.Imza == imzaGecerli &&
			g.uyeMi(k.YazarPeer) && len(k.Onaylayanlar) >= kural.Onay && kural.kontrollerGecmis(k) && reHex64.MatchString(k.Uc) {
			out[k.Uc] = true
		}
	}
	return out
}

// korumaDenetcisi, korunan dala giren kayıtların onaylı isteklerle
// geldiğini denetler.
type korumaDenetcisi struct {
	dataDir, projeID, dal string
	kabul                 map[string]bool // dalda zaten olanlar ve kabul edilenler
	onayli                map[string]bool // onaylı isteklerin uçları
}

// enDerinBirlesme, iç içe birleştirme kayıtlarında inilecek en çok düzeydir.
const enDerinBirlesme = 64

// hakli, uc'tan ilk ebeveynler boyunca dalda olmayan her kaydın bir onaylı
// isteğin ucu (ileri sarma) ya da ikinci ebeveyni haklı, kendiliğinden bir
// birleştirme kaydı olduğunu denetler.
func (d *korumaDenetcisi) hakli(uc string, derinlik int) error {
	for c := uc; !d.kabul[c]; {
		if d.onayli[c] {
			for h := range atalariTopla(d.dataDir, d.projeID, c) {
				d.kabul[h] = true
			}
			return nil
		}
		commit, err := commitOku(d.dataDir, d.projeID, c)
		if err != nil {
			return err
		}
		if d.sikistirmaMi(commit) {
			// Onaylı bir isteğin sıkıştırılmış hâli: isteğin kayıtları dala
			// girmez, yalnızca bu kayıt girer.
			d.kabul[c] = true
			c = commit.Ebeveynler[0]
			continue
		}
		if derinlik >= enDerinBirlesme || !kendiligindenBirlesmeMi(d.dataDir, d.projeID, commit) {
			return fmt.Errorf(dil.T("%s dalı korumalı: %s kaydı bu dala onaylı bir birleştirme isteği olmadan giriyor — isteğin onayları henüz gelmediyse önce çek"), d.dal, kisaHash(c))
		}
		if err := d.hakli(commit.Ebeveynler[1], derinlik+1); err != nil {
			return err
		}
		d.kabul[c] = true
		c = commit.Ebeveynler[0]
	}
	return nil
}

// sikistirmaMi, c'nin onaylı isteklerden birinin sıkıştırılmış hâli olup
// olmadığıdır (bkz. sikistirmaKaydiMi).
func (d *korumaDenetcisi) sikistirmaMi(c Commit) bool {
	for uc := range d.onayli {
		if sikistirmaKaydiMi(d.dataDir, d.projeID, c, uc) {
			return true
		}
	}
	return false
}

// kendiligindenBirlesmeMi, c'nin iki ebeveynli bir birleştirme kaydı ve
// ağacının ebeveynlerinin çakışmasız, elle değiştirilmemiş birleşimi
// olduğudur.
func kendiligindenBirlesmeMi(dataDir, projeID string, c Commit) bool {
	if len(c.Ebeveynler) != 2 {
		return false
	}
	return safBirlesimMi(dataDir, projeID, c.Agac, c.Ebeveynler[0], c.Ebeveynler[1])
}

// sikistirmaKaydiMi, c'nin tek ebeveynli ve ağacının ebeveyniyle uc'un
// çakışmasız, elle değiştirilmemiş birleşimi olduğudur: uc'un sıkıştırılarak
// (squash) birleştirilmesiyle oluşan kayıt.
func sikistirmaKaydiMi(dataDir, projeID string, c Commit, uc string) bool {
	if len(c.Ebeveynler) != 1 || uc == "" {
		return false
	}
	return safBirlesimMi(dataDir, projeID, c.Agac, c.Ebeveynler[0], uc)
}

// safBirlesimMi, agac'ın yerel ve uzak kayıtlarının (ortak atalarına göre)
// çakışmasız üç yönlü birleşimiyle aynı olduğudur.
func safBirlesimMi(dataDir, projeID, agac, yerel, uzak string) bool {
	agaclar := make([]string, 3)
	for i, h := range []string{ortakAta(dataDir, projeID, yerel, uzak), yerel, uzak} {
		a, err := headTreeOf(dataDir, projeID, h)
		if err != nil {
			return false
		}
		agaclar[i] = a
	}
	beklenen, catisma, err := agacSafBirlestir(dataDir, projeID, agaclar[0], agaclar[1], agaclar[2])
	if err != nil || catisma {
		return false
	}
	gercek, err := agacHaritala(dataDir, projeID, agac)
	if err != nil || len(gercek) != len(beklenen) {
		return false
	}
	for yol, g := range beklenen {
		if x, ok := gercek[yol]; !ok || x.Hash != g.Hash {
			return false
		}
	}
	return true
}

// agacSafBirlestir, birlestirmeUygula'nın çalışma klasörüne dokunmayan
// eşidir: üç ağacın birleşimini ve çakışma olup olmadığını döndürür.
// Satır düzeyinde birleşen dosyaların içeriği nesne olarak yazılır.
func agacSafBirlestir(dataDir, projeID, temelTree, yerelTree, uzakTree string) (map[string]AgacGirdi, bool, error) {
	var haritalar [3]map[string]AgacGirdi
	for i, a := range []string{temelTree, yerelTree, uzakTree} {
		h, err := agacHaritala(dataDir, projeID, a)
		if err != nil {
			return nil, false, err
		}
		haritalar[i] = h
	}
	temel, yerel, uzak := haritalar[0], haritalar[1], haritalar[2]
	oku := func(g AgacGirdi, ok bool) ([]byte, error) {
		if !ok {
			return nil, nil
		}
		_, data, err := nesneOku(dataDir, projeID, g.Hash)
		return data, err
	}
	sonuc := map[string]AgacGirdi{}
	for _, yol := range birlesikYollar(temel, yerel, uzak) {
		if !gecerliGoreliYol(yol) {
			continue // birlestirmeUygula gibi: güvensiz yol birleştirilmez
		}
		b, bok := temel[yol]
		l, lok := yerel[yol]
		r, rok := uzak[yol]
		girdi, varMi, catisma := birlestirGirdi(bok, b, lok, l, rok, r)
		if !catisma {
			if varMi {
				sonuc[yol] = girdi
			}
			continue
		}
		if !lok || !rok || l.Boyut > maxDiffBoyutu || r.Boyut > maxDiffBoyutu || (bok && b.Boyut > maxDiffBoyutu) {
			return nil, true, nil
		}
		bData, err := oku(b, bok)
		if err != nil {
			return nil, false, err
		}
		lData, err := oku(l, true)
		if err != nil {
			return nil, false, err
		}
		rData, err := oku(r, true)
		if err != nil {
			return nil, false, err
		}
		if ikiliMi(bData) || ikiliMi(lData) || ikiliMi(rData) {
			return nil, true, nil
		}
		birlesik, cakisti := ucluBirlestir(bData, lData, rData, "", "")
		if cakisti {
			return nil, true, nil
		}
		h, err := nesneYaz(dataDir, projeID, 'B', birlesik)
		if err != nil {
			return nil, false, err
		}
		sonuc[yol] = AgacGirdi{Yol: yol, Hash: h, Boyut: int64(len(birlesik))}
	}
	return sonuc, false, nil
}
