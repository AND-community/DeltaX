package main

// birlestir.go — üç yönlü birleştirme. Dosya düzeyinde: yalnız bir tarafın
// değiştirdiği dosya o taraftan alınır. İki tarafın da değiştirdiği metin
// dosyası satır düzeyinde birleştirilir (diff3): temele göre iki tarafın
// farkları çıkarılır; yalnız bir tarafın değiştirdiği bölgeler o taraftan
// alınır, iki tarafın aynı biçimde değiştirdiği bölgeler bir kez yazılır,
// yalnızca iki tarafın farklı değiştirdiği bölgeler çakışma işaretleriyle
// yazılır. İkili ya da çok büyük dosyada çakışma bütün dosyadır ve yerel
// sürüm kalır (bkz. uzaktakiniAl).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lucian95511/and/dil"
	"github.com/lucian95511/and/internal/dosya"
)

// Çakışma işaretleri; git'inkilerle aynı biçimde, dosya içeriği gruptaki
// herkes için aynı kalsın diye dile göre değişmez.
const (
	isaretYerel = "<<<<<<< "
	isaretAyrac = "======="
	isaretUzak  = ">>>>>>> "
)

// satirlarSonlu, içeriği satır sonlarıyla birlikte satırlara böler: satırları
// birleştirip yazmak içeriği bayt bayt geri verir (son satırda satır sonu
// olup olmadığı da korunur).
func satirlarSonlu(data []byte) []string {
	var out []string
	s := string(data)
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

// esles, o'nun her satırının x'teki karşılığıdır (değişmişse -1).
func esles(o, x []string) []int {
	silinen, eklenen := farkIsaretle(o, x)
	m := make([]int, len(o))
	for i, j := 0, 0; i < len(o); {
		switch {
		case silinen[i]:
			m[i] = -1
			i++
		case j < len(x) && eklenen[j]:
			j++
		default:
			m[i] = j
			i, j = i+1, j+1
		}
	}
	return m
}

func esitSatirlar(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// isaretAdi, çakışma işaretinin yanına yazılacak adı tek satıra indirger.
func isaretAdi(ad string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(ad)
}

// ucluBirlestir, temel'den ayrılmış yerel ve uzak metinleri satır düzeyinde
// birleştirir. Çakışan bölgeler git'teki gibi işaretlenir (iki tarafın ortak
// baş ve son satırları işaretlerin dışında kalır); catisma, en az bir böyle
// bölge olduğunu söyler.
func ucluBirlestir(temel, yerel, uzak []byte, yerelAd, uzakAd string) (sonuc []byte, catisma bool) {
	o, a, b := satirlarSonlu(temel), satirlarSonlu(yerel), satirlarSonlu(uzak)
	ma, mb := esles(o, a), esles(o, b)
	var out strings.Builder
	yaz := func(satirlar []string) {
		for _, s := range satirlar {
			out.WriteString(s)
		}
	}
	// bolumYaz, işaretlerin arasındaki bölümü yazar; işaret kendi satırında
	// başlasın diye son satıra gerekirse satır sonu ekler.
	bolumYaz := func(satirlar []string) {
		yaz(satirlar)
		if n := len(satirlar); n > 0 && !strings.HasSuffix(satirlar[n-1], "\n") {
			out.WriteByte('\n')
		}
	}
	i, ja, jb := 0, 0, 0
	for i < len(o) || ja < len(a) || jb < len(b) {
		// Kararlı bölge: temelin satırları iki tarafta da değişmeden duruyor.
		k := 0
		for i+k < len(o) && ma[i+k] == ja+k && mb[i+k] == jb+k {
			k++
		}
		if k > 0 {
			yaz(o[i : i+k])
			i, ja, jb = i+k, ja+k, jb+k
			continue
		}
		// Kararsız bölge: iki tarafta da değişmeden duran bir sonraki temel
		// satırına (dayanak) kadar.
		oSon, aSon, bSon := len(o), len(a), len(b)
		for q := i; q < len(o); q++ {
			if ma[q] >= 0 && mb[q] >= 0 {
				oSon, aSon, bSon = q, ma[q], mb[q]
				break
			}
		}
		oc, ac, bc := o[i:oSon], a[ja:aSon], b[jb:bSon]
		switch {
		case esitSatirlar(ac, oc):
			yaz(bc)
		case esitSatirlar(bc, oc), esitSatirlar(ac, bc):
			yaz(ac)
		default:
			catisma = true
			bas := 0
			for bas < len(ac) && bas < len(bc) && ac[bas] == bc[bas] {
				bas++
			}
			son := 0
			for son < len(ac)-bas && son < len(bc)-bas && ac[len(ac)-1-son] == bc[len(bc)-1-son] {
				son++
			}
			yaz(ac[:bas])
			out.WriteString(isaretYerel + "YEREL (" + isaretAdi(yerelAd) + ")\n")
			bolumYaz(ac[bas : len(ac)-son])
			out.WriteString(isaretAyrac + "\n")
			bolumYaz(bc[bas : len(bc)-son])
			out.WriteString(isaretUzak + "UZAK (" + isaretAdi(uzakAd) + ")\n")
			yaz(ac[len(ac)-son:])
		}
		i, ja, jb = oSon, aSon, bSon
	}
	return []byte(out.String()), catisma
}

// cakismaIsaretiVarMi, içerikte hâlâ çözülmemiş bir çakışma bölgesi olup
// olmadığıdır: satır başında hem yerel hem uzak işareti.
func cakismaIsaretiVarMi(data []byte) bool {
	var yerel, uzak bool
	for _, s := range satirlarSonlu(data) {
		yerel = yerel || strings.HasPrefix(s, isaretYerel)
		uzak = uzak || strings.HasPrefix(s, isaretUzak)
	}
	return yerel && uzak
}

// ─── Ağaç düzeyinde birleştirme ─────────────────────────────────────────────

// birlestirGirdi, tek bir dosya yolu için temel/yerel/uzak durumlarını
// karşılaştırıp sonucu belirler. catisma, iki tarafın da (farklı biçimde)
// değiştirdiğini söyler; o zaman girdi yalnızca yer tutucudur.
func birlestirGirdi(bok bool, b AgacGirdi, lok bool, l AgacGirdi, rok bool, r AgacGirdi) (girdi AgacGirdi, varMi, catisma bool) {
	switch {
	case lok && rok && l.Hash == r.Hash:
		return l, true, false
	case !lok && !rok:
		return AgacGirdi{}, false, false
	case lok && !rok:
		if bok && b.Hash == l.Hash {
			return AgacGirdi{}, false, false // uzakta silinmiş, yerel değişmemiş → sil
		}
		if !bok {
			return l, true, false // yalnız yerelde yeni
		}
		return l, true, true // yerel değişti, uzak sildi → çakışma
	case !lok && rok:
		if bok && b.Hash == r.Hash {
			return AgacGirdi{}, false, false
		}
		if !bok {
			return r, true, false
		}
		return r, true, true
	default: // lok && rok, hash'ler farklı
		if bok && b.Hash == l.Hash {
			return r, true, false // yalnız uzak değişti
		}
		if bok && b.Hash == r.Hash {
			return l, true, false // yalnız yerel değişti
		}
		return l, true, true // ikisi de değişti
	}
}

func birlesikYollar(setler ...map[string]AgacGirdi) []string {
	gorulen := map[string]bool{}
	var out []string
	for _, s := range setler {
		for yol := range s {
			if !gorulen[yol] {
				gorulen[yol] = true
				out = append(out, yol)
			}
		}
	}
	sort.Strings(out)
	return out
}

// birlestirmeUygula, temel/yerel/uzak ağaçları üç yönlü birleştirir, sonucu
// çalışma klasörüne yazar (çalışma klasörünün yerel ağaçta olduğu varsayılır)
// ve birleşik ağacı döndürür. Çakışmalar:
//   - iki taraf da değiştirdi: metin dosyası satır düzeyinde birleştirilir;
//     çakışan bölgeler işaretlenir. İkili ya da çok büyük dosyada yerel kalır.
//   - yerel değiştirdi, uzak sildi: yerel kalır.
//   - yerel sildi, uzak değiştirdi: uzaktaki yazılır.
//
// Çakışma varsa dönen ağaç kaydedilmez; kullanıcı çözüp kendisi kaydeder.
func birlestirmeUygula(dataDir, projeID, calismaDir, temelTree, yerelTree, uzakTree, yerelAd, uzakAd string) (map[string]AgacGirdi, []string, error) {
	temel, err := agacHaritala(dataDir, projeID, temelTree)
	if err != nil {
		return nil, nil, err
	}
	yerel, err := agacHaritala(dataDir, projeID, yerelTree)
	if err != nil {
		return nil, nil, err
	}
	uzak, err := agacHaritala(dataDir, projeID, uzakTree)
	if err != nil {
		return nil, nil, err
	}
	oku := func(g AgacGirdi, ok bool) ([]byte, error) {
		if !ok {
			return nil, nil
		}
		_, data, err := nesneOku(dataDir, projeID, g.Hash)
		return data, err
	}

	sonuc := map[string]AgacGirdi{}
	var catismalar []string
	for _, yol := range birlesikYollar(temel, yerel, uzak) {
		if !gecerliGoreliYol(yol) {
			// bkz. dosyayiCalismayaYaz'ın doc yorumu — güvensiz bir yol
			// içeren ağaç girdisi çalışma dizini dışına yazım/silmeye yol
			// açabilir (zip-slip); bu yol için birleştirmeyi atla.
			continue
		}
		b, bok := temel[yol]
		l, lok := yerel[yol]
		r, rok := uzak[yol]
		full := filepath.Join(calismaDir, filepath.FromSlash(yol))
		girdi, varMi, catisma := birlestirGirdi(bok, b, lok, l, rok, r)
		if !catisma {
			if !varMi {
				if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
					return nil, nil, err
				}
				bosDizinleriTemizle(calismaDir, filepath.Dir(full))
				continue
			}
			sonuc[yol] = girdi
			if !lok || l.Hash != girdi.Hash {
				if err := dosyayiCalismayaYaz(dataDir, projeID, calismaDir, girdi); err != nil {
					return nil, nil, err
				}
			}
			continue
		}
		catismalar = append(catismalar, yol)
		switch {
		case lok && rok:
			sonuc[yol] = l
			if l.Boyut > maxDiffBoyutu || r.Boyut > maxDiffBoyutu || (bok && b.Boyut > maxDiffBoyutu) {
				continue // çok büyük: yerel kalır
			}
			bData, err := oku(b, bok)
			if err != nil {
				return nil, nil, err
			}
			lData, err := oku(l, true)
			if err != nil {
				return nil, nil, err
			}
			rData, err := oku(r, true)
			if err != nil {
				return nil, nil, err
			}
			if ikiliMi(bData) || ikiliMi(lData) || ikiliMi(rData) {
				continue // ikili: yerel kalır
			}
			birlesik, cakisti := ucluBirlestir(bData, lData, rData, yerelAd, uzakAd)
			if err := dosya.AtomikYaz(full, birlesik, calismaDosyaIzni); err != nil {
				return nil, nil, err
			}
			if !cakisti {
				catismalar = catismalar[:len(catismalar)-1]
				h, err := nesneYaz(dataDir, projeID, 'B', birlesik)
				if err != nil {
					return nil, nil, err
				}
				sonuc[yol] = AgacGirdi{Yol: yol, Hash: h, Boyut: int64(len(birlesik))}
			}
		case lok:
			sonuc[yol] = l // uzak sildi, yerel değiştirdi: yerel kalır
		default:
			sonuc[yol] = r // yerel sildi, uzak değiştirdi: uzaktaki yazılır
			if err := dosyayiCalismayaYaz(dataDir, projeID, calismaDir, r); err != nil {
				return nil, nil, err
			}
		}
	}
	return sonuc, catismalar, nil
}

// agacYaz, girdilerden bir ağaç nesnesi yazar.
func agacYaz(dataDir, projeID string, girdiler map[string]AgacGirdi) (string, error) {
	a := Agac{Girdiler: make([]AgacGirdi, 0, len(girdiler))}
	for yol, g := range girdiler {
		g.Yol = yol
		a.Girdiler = append(a.Girdiler, g)
	}
	sort.Slice(a.Girdiler, func(i, j int) bool { return a.Girdiler[i].Yol < a.Girdiler[j].Yol })
	payload, err := json.Marshal(a)
	if err != nil {
		return "", err
	}
	return nesneYaz(dataDir, projeID, 'T', payload)
}

// ─── Bekleyen birleştirme ───────────────────────────────────────────────────
//
// Çakışmalı bir birleştirme beklerken projenin klasöründe üç dosya durur:
// MERGE_HEAD (uzak uç), MERGE_CATISMALAR (çakışan yollar) ve MERGE_MSG (kayıt
// mesajı boş bırakılırsa kullanılacak mesaj). birlesmeTemizle üçünü de siler.

func catismaListesiYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "MERGE_CATISMALAR")
}

func birlesmeMesajiYolu(dataDir, projeID string) string {
	return filepath.Join(projeKokDizini(dataDir, projeID), "MERGE_MSG")
}

// birlesmeDurumuYaz, çakışmalı bir birleştirmenin bekleyen durumunu yazar.
func birlesmeDurumuYaz(dataDir, projeID, uzakHead string, catismalar []string, mesaj string) error {
	data, err := json.Marshal(catismalar)
	if err != nil {
		return err
	}
	if err := dosya.AtomikYaz(catismaListesiYolu(dataDir, projeID), data, 0o600); err != nil {
		return err
	}
	if err := dosya.AtomikYaz(birlesmeMesajiYolu(dataDir, projeID), []byte(mesaj), 0o600); err != nil {
		return err
	}
	return birlesmeIsaretle(dataDir, projeID, uzakHead)
}

// catismalariOku, bekleyen birleştirmenin çakışan yollarıdır.
func catismalariOku(dataDir, projeID string) []string {
	var liste []string
	if data, err := os.ReadFile(catismaListesiYolu(dataDir, projeID)); err == nil {
		_ = json.Unmarshal(data, &liste)
	}
	return liste
}

// birlesmeMesajiOku, bekleyen birleştirmenin önerilen kayıt mesajıdır.
func birlesmeMesajiOku(dataDir, projeID string) string {
	data, err := os.ReadFile(birlesmeMesajiYolu(dataDir, projeID))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// isaretliDosyalar, çakışan yollardan hâlâ çakışma işareti taşıyanlardır.
func isaretliDosyalar(calismaDir string, yollar []string) []string {
	var out []string
	for _, yol := range yollar {
		if !gecerliGoreliYol(yol) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(calismaDir, filepath.FromSlash(yol)))
		if err == nil && !ikiliMi(data) && cakismaIsaretiVarMi(data) {
			out = append(out, yol)
		}
	}
	return out
}

var errBirlesmeYok = errors.New(dil.K("bekleyen bir birleştirme yok"))

// birlesmeyiIptalEt, bekleyen birleştirmeyi bırakır (git merge --abort):
// birleştirmenin dokunduğu izlenen dosyalar son kayıttaki hâline döner,
// birleştirmenin getirdiği dosyalar silinir, izlenmeyen dosyalar kalır.
func birlesmeyiIptalEt(dataDir, projeID string) error {
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return err
	}
	defer birak()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return err
	}
	uzakHead, bekliyor := birlesmeBekleniyorMu(dataDir, projeID)
	if !bekliyor {
		return hataCevir(errBirlesmeYok)
	}
	headTree, err := headTreeOf(dataDir, projeID, p.Dallar[p.AktifDal])
	if err != nil {
		return err
	}
	uzakTree, err := headTreeOf(dataDir, projeID, uzakHead)
	if err != nil {
		return err
	}
	head, err := agacHaritala(dataDir, projeID, headTree)
	if err != nil {
		return err
	}
	uzak, err := agacHaritala(dataDir, projeID, uzakTree)
	if err != nil {
		return err
	}
	calisma := p.calismaDizini(dataDir)
	for _, yol := range birlesikYollar(head, uzak) {
		if !gecerliGoreliYol(yol) {
			continue
		}
		full := filepath.Join(calisma, filepath.FromSlash(yol))
		g, ok := head[yol]
		if !ok {
			if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
				return err
			}
			bosDizinleriTemizle(calisma, filepath.Dir(full))
			continue
		}
		if data, err := os.ReadFile(full); err == nil && blobHash(data) == g.Hash {
			continue
		}
		if err := dosyayiCalismayaYaz(dataDir, projeID, calisma, g); err != nil {
			return err
		}
	}
	birlesmeTemizle(dataDir, projeID)
	return nil
}

// uzaktakiniAl, bekleyen birleştirmede bir dosyanın uzaktaki sürümünü seçer
// (git restore --theirs): uzakta varsa çalışma klasörüne yazılır, yoksa silinir.
func uzaktakiniAl(dataDir, projeID, yol string) error {
	if !gecerliGoreliYol(yol) {
		return errors.New(dil.T("geçersiz dosya yolu"))
	}
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return err
	}
	uzakHead, bekliyor := birlesmeBekleniyorMu(dataDir, projeID)
	if !bekliyor {
		return hataCevir(errBirlesmeYok)
	}
	uzakTree, err := headTreeOf(dataDir, projeID, uzakHead)
	if err != nil {
		return err
	}
	uzak, err := agacHaritala(dataDir, projeID, uzakTree)
	if err != nil {
		return err
	}
	calisma := p.calismaDizini(dataDir)
	if g, ok := uzak[yol]; ok {
		return dosyayiCalismayaYaz(dataDir, projeID, calisma, g)
	}
	full := filepath.Join(calisma, filepath.FromSlash(yol))
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("%s: %w", yol, err)
	}
	bosDizinleriTemizle(calisma, filepath.Dir(full))
	return nil
}
