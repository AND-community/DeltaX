package eklenti

// and_kopru.go — DeltaX ↔ Git çift yönlü köprüsü:
//   - "deltax import-and <klasör>" / "and-ice-aktar": mevcut Git deposunu
//     (tüm geçmişi, dalları, etiketleri ve dosyalarıyla) DeltaX'e aktarır.
//   - "deltax export-and <klasör> [--ciplak]" / "and-disa-aktar": DeltaX
//     projesini eksiksiz bir Git deposuna yazar.
//   - "deltax and-remote" / "and-uzak": projenin "and://<grup>/<proje>"
//     adresini verir ve "git-remote-and" ikilisini kurar.
//   - "git-remote-and": Git çalıştırılabilirinin "git clone and://...",
//     "git pull", "git push" ve "git fetch" komutlarını doğrudan yerel
//     DeltaX deposuna bağlayan uzak yardımcı (remote helper) protokolüdür.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/internal/dosya"
	"github.com/lucian95511/and/pluginapi"
)

const (
	andSemasi          = "and://"
	gitRemoteAndAdi    = "git-remote-and"
	andKopruMarksDosya = "deltax.marks.json"
	gitKopruMarksDosya = "git.marks"
)

type aktarimOzeti struct {
	KayitSayisi  int
	DalSayisi    int
	EtiketSayisi int
	AktifDal     string
}

type markKaydi struct {
	Tip  byte   `json:"tip"` // 'B' veya 'C'
	Hash string `json:"hash"`
}

type kopruMarkDurumu struct {
	SonMark   int               `json:"son_mark"`
	Marklar   map[int]markKaydi `json:"marklar,omitempty"`
	HashMark  map[string]int    `json:"hash_mark,omitempty"`
	GitHashDX map[string]string `json:"git_hash_dx,omitempty"` // Git commit SHA-1 -> DeltaX commit hash
}

func yeniKopruMarkDurumu() *kopruMarkDurumu {
	return &kopruMarkDurumu{
		Marklar:   map[int]markKaydi{},
		HashMark:  map[string]int{},
		GitHashDX: map[string]string{},
	}
}

func (d *kopruMarkDurumu) ekle(mark int, tip byte, hash string) {
	if mark <= 0 || hash == "" {
		return
	}
	if d.Marklar == nil {
		d.Marklar = map[int]markKaydi{}
	}
	if d.HashMark == nil {
		d.HashMark = map[string]int{}
	}
	d.Marklar[mark] = markKaydi{Tip: tip, Hash: hash}
	d.HashMark[string(tip)+":"+hash] = mark
	if mark > d.SonMark {
		d.SonMark = mark
	}
}

func (d *kopruMarkDurumu) ayir(tip byte, hash string) (mark int, yeni bool) {
	key := string(tip) + ":" + hash
	if m, ok := d.HashMark[key]; ok && m > 0 {
		return m, false
	}
	d.SonMark++
	d.ekle(d.SonMark, tip, hash)
	return d.SonMark, true
}

func (d *kopruMarkDurumu) yukle(yol string) {
	veri, err := os.ReadFile(yol)
	if err != nil {
		return
	}
	var yuklenen kopruMarkDurumu
	if json.Unmarshal(veri, &yuklenen) != nil {
		return
	}
	if yuklenen.SonMark > d.SonMark {
		d.SonMark = yuklenen.SonMark
	}
	for m, k := range yuklenen.Marklar {
		d.ekle(m, k.Tip, k.Hash)
	}
	if d.GitHashDX == nil {
		d.GitHashDX = map[string]string{}
	}
	maps.Copy(d.GitHashDX, yuklenen.GitHashDX)
}

func (d *kopruMarkDurumu) kaydet(yol string) error {
	if err := os.MkdirAll(filepath.Dir(yol), 0o700); err != nil {
		return err
	}
	veri, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return dosya.AtomikYaz(yol, veri, 0o600)
}

// ─── Adres, yol ve kimlik temizleme ──────────────────────────────────────────

func gitIkiliBul() (string, error) {
	arac, err := exec.LookPath("git")
	if err != nil {
		return "", errors.New(dil.T("'git' komutu sistemde bulunamadı — bu işlem için Git kurulu olmalıdır"))
	}
	return arac, nil
}

// gitYoluTemizle, Git fast-export satırındaki dosya yolunu (varsa C-tırnaklı
// kaçışları açarak) temizler ve güvenli göreli eğik çizgili yol döndürür.
func gitYoluTemizle(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var buf []byte
		for i := 1; i < len(s)-1; i++ {
			c := s[i]
			if c != '\\' {
				buf = append(buf, c)
				continue
			}
			i++
			if i >= len(s)-1 {
				return "", false
			}
			switch s[i] {
			case 'a':
				buf = append(buf, '\a')
			case 'b':
				buf = append(buf, '\b')
			case 'f':
				buf = append(buf, '\f')
			case 'n':
				buf = append(buf, '\n')
			case 'r':
				buf = append(buf, '\r')
			case 't':
				buf = append(buf, '\t')
			case 'v':
				buf = append(buf, '\v')
			case '\\', '"':
				buf = append(buf, s[i])
			default:
				if s[i] >= '0' && s[i] <= '7' && i+2 < len(s)-1 {
					v, err := strconv.ParseUint(s[i:i+3], 8, 8)
					if err != nil {
						return "", false
					}
					buf = append(buf, byte(v))
					i += 2
				} else {
					buf = append(buf, s[i])
				}
			}
		}
		s = string(buf)
	}
	s = strings.ReplaceAll(s, "\\", "/")
	if s == "" || strings.ContainsRune(s, 0) || strings.HasPrefix(s, "/") {
		return "", false
	}
	if len(s) >= 2 && s[1] == ':' {
		return "", false
	}
	temiz := path.Clean(s)
	if temiz == "" || temiz == "." || temiz == ".." || strings.HasPrefix(temiz, "../") || strings.HasPrefix(temiz, "/") {
		return "", false
	}
	if temiz == ".git" || strings.HasPrefix(temiz, ".git/") || strings.Contains(temiz, "/.git/") {
		return "", false
	}
	return temiz, true
}

func gitYoluKacis(p string) string {
	gerekli := strings.HasPrefix(p, "\"")
	if !gerekli {
		for i := 0; i < len(p); i++ {
			c := p[i]
			if c < 0x20 || c == ' ' || c == '"' || c == '\\' || c >= 0x7f {
				gerekli = true
				break
			}
		}
	}
	if !gerekli {
		return p
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(&b, `\%03o`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// gitYolIkilisiAyir, fast-export içindeki "R src dst" veya "C src dst" satırının
// iki (olasılıkla tırnaklı) yolunu ayırır.
func gitYolIkilisiAyir(rest string) (string, string, bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", "", false
	}
	okuBir := func(s string) (token, kalan string, ok bool) {
		if strings.HasPrefix(s, `"`) {
			for i := 1; i < len(s); i++ {
				if s[i] == '\\' {
					i++
					continue
				}
				if s[i] == '"' {
					return s[:i+1], strings.TrimSpace(s[i+1:]), true
				}
			}
			return "", "", false
		}
		i := strings.IndexAny(s, " \t")
		if i < 0 {
			return s, "", true
		}
		return s[:i], strings.TrimSpace(s[i+1:]), true
	}
	t1, kalan, ok := okuBir(rest)
	if !ok || kalan == "" {
		return "", "", false
	}
	t2, extra, ok := okuBir(kalan)
	if !ok || extra != "" {
		return "", "", false
	}
	return t1, t2, true
}

func gitDalAdiTemizle(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	ad := strings.TrimPrefix(ref, "refs/heads/")
	if ad == "" || ad == ref {
		if strings.Contains(ref, "/") {
			return "", false
		}
		ad = ref
	}
	ad = strings.ReplaceAll(ad, "/", "-")
	if dalAdiDenetle(ad) != nil {
		return "", false
	}
	return ad, true
}

func gitEtiketAdiTemizle(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	ad := strings.TrimPrefix(ref, "refs/tags/")
	if ad == "" {
		return "", false
	}
	ad = strings.ReplaceAll(ad, "/", "-")
	if etiketAdiDenetle(ad) != nil {
		return "", false
	}
	return ad, true
}

func gitKimlikSatiri(ad, peerID string, ts time.Time) string {
	temiz := strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', '\r', '\n':
			return ' '
		default:
			if r < 0x20 {
				return -1
			}
			return r
		}
	}, strings.TrimSpace(ad))
	if temiz == "" {
		temiz = "deltax"
	}
	kimlik := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, strings.TrimSpace(peerID))
	if kimlik == "" {
		kimlik = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				return r
			}
			return '-'
		}, strings.ToLower(temiz))
		if kimlik == "" {
			kimlik = "user"
		}
	}
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	return fmt.Sprintf("%s <%s@and.local> %d +0000", temiz, kimlik, ts.UTC().Unix())
}

func gitKimlikOku(satir string) (ad string, ts time.Time) {
	lt := strings.LastIndexByte(satir, '<')
	gt := strings.LastIndexByte(satir, '>')
	if lt > 0 {
		ad = strings.TrimSpace(satir[:lt])
	}
	if gt >= 0 && gt+1 < len(satir) {
		parcalar := strings.Fields(satir[gt+1:])
		if len(parcalar) >= 1 {
			if sec, err := strconv.ParseInt(parcalar[0], 10, 64); err == nil {
				ts = time.Unix(sec, 0).UTC()
			}
		}
	}
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	if ad == "" {
		ad = "git"
	}
	return ad, ts
}

// ─── DeltaX → Git fast-import akışı ─────────────────────────────────────────

// deltaxFastImportYaz, p'deki tüm ulaşılabilir kayıtları, ağaçları, dalları
// ve etiketleri Git fast-import biçiminde w'ye yazar.
// refOnek boşsa dallar "refs/heads/<ad>", doluysa "<refOnek>heads/<ad>" biçimindedir.
// gitMarksYol boş değilse akışa import-marks-if-exists / export-marks özellikleri eklenir.
func deltaxFastImportYaz(dataDir string, p Proje, w io.Writer, refOnek, gitMarksYol string, durum *kopruMarkDurumu) (aktarimOzeti, error) {
	if durum == nil {
		durum = yeniKopruMarkDurumu()
	}
	headsOnek := "refs/heads/"
	tagsOnek := "refs/tags/"
	if refOnek != "" {
		if !strings.HasSuffix(refOnek, "/") {
			refOnek += "/"
		}
		headsOnek = refOnek + "heads/"
		tagsOnek = refOnek + "tags/"
	}

	commitler := map[string]Commit{}
	hedefDal := map[string]string{}

	dallar := make([]string, 0, len(p.Dallar))
	for d, h := range p.Dallar {
		if h != "" {
			dallar = append(dallar, d)
		}
	}
	sort.Strings(dallar)

	var tara func(hash, dalRef string) error
	tara = func(hash, dalRef string) error {
		if hash == "" {
			return nil
		}
		if _, varMi := commitler[hash]; varMi {
			return nil
		}
		c, err := commitOku(dataDir, p.ID, hash)
		if err != nil {
			return err
		}
		commitler[hash] = c
		if _, varMi := hedefDal[hash]; !varMi {
			hedefDal[hash] = dalRef
		}
		for _, eb := range c.Ebeveynler {
			if err := tara(eb, dalRef); err != nil {
				return err
			}
		}
		return nil
	}
	for _, d := range dallar {
		if err := tara(p.Dallar[d], headsOnek+d); err != nil {
			return aktarimOzeti{}, err
		}
	}
	etiketAd := etiketAdlari(p.Etiketler)
	fallbackRef := headsOnek + "main"
	if len(dallar) > 0 {
		fallbackRef = headsOnek + dallar[0]
	}
	for _, ad := range etiketAd {
		e := p.Etiketler[ad]
		if e.Kayit != "" {
			if err := tara(e.Kayit, fallbackRef); err != nil {
				return aktarimOzeti{}, err
			}
		}
	}

	// Topolojik sıralama (tüm ebeveynler çocuklardan önce yazılmalı).
	sira := make([]string, 0, len(commitler))
	durumMap := map[string]int{} // 0: yok, 1: ziyaret ediliyor, 2: tamam
	var ziyaret func(h string) error
	ziyaret = func(h string) error {
		switch durumMap[h] {
		case 2:
			return nil
		case 1:
			return errors.New(dil.T("kayıt grafiğinde döngü bulundu"))
		}
		durumMap[h] = 1
		c := commitler[h]
		for _, eb := range c.Ebeveynler {
			if err := ziyaret(eb); err != nil {
				return err
			}
		}
		durumMap[h] = 2
		sira = append(sira, h)
		return nil
	}
	tumHash := make([]string, 0, len(commitler))
	for h := range commitler {
		tumHash = append(tumHash, h)
	}
	sort.Slice(tumHash, func(i, j int) bool {
		ci, cj := commitler[tumHash[i]], commitler[tumHash[j]]
		if !ci.TS.Equal(cj.TS) {
			return ci.TS.Before(cj.TS)
		}
		return tumHash[i] < tumHash[j]
	})
	for _, h := range tumHash {
		if err := ziyaret(h); err != nil {
			return aktarimOzeti{}, err
		}
	}

	bw := bufio.NewWriterSize(w, 64*1024)
	if _, err := bw.WriteString("feature done\n"); err != nil {
		return aktarimOzeti{}, err
	}
	if strings.TrimSpace(gitMarksYol) != "" {
		slashMarks := filepath.ToSlash(gitMarksYol)
		if _, err := fmt.Fprintf(bw, "feature import-marks-if-exists=%s\nfeature export-marks=%s\n", slashMarks, slashMarks); err != nil {
			return aktarimOzeti{}, err
		}
	}

	yerelBlobMark := map[string]int{}
	yazilanKayit := 0
	for _, h := range sira {
		if _, varMi := durum.HashMark["C:"+h]; varMi {
			continue
		}
		c := commitler[h]
		agac, err := agacOku(dataDir, p.ID, c.Agac)
		if err != nil {
			return aktarimOzeti{}, err
		}
		blobMarklar := make([]int, len(agac.Girdiler))
		for i, g := range agac.Girdiler {
			m, yeni := yerelBlobMark[g.Hash], false
			if m == 0 {
				durum.SonMark++
				m = durum.SonMark
				yerelBlobMark[g.Hash] = m
				yeni = true
			}
			blobMarklar[i] = m
			if yeni {
				tip, veri, err := nesneOku(dataDir, p.ID, g.Hash)
				if err != nil {
					return aktarimOzeti{}, err
				}
				if tip != 'B' {
					return aktarimOzeti{}, errors.New(dil.T("beklenmeyen nesne tipi: dosya içeriği bekleniyordu"))
				}
				if _, err := fmt.Fprintf(bw, "blob\nmark :%d\ndata %d\n", m, len(veri)); err != nil {
					return aktarimOzeti{}, err
				}
				if _, err := bw.Write(veri); err != nil {
					return aktarimOzeti{}, err
				}
				if err := bw.WriteByte('\n'); err != nil {
					return aktarimOzeti{}, err
				}
			}
		}

		cm, _ := durum.ayir('C', h)
		kimlik := gitKimlikSatiri(c.Yazar, c.YazarPeer, c.TS)
		dalHedefi := hedefDal[h]
		if dalHedefi == "" {
			dalHedefi = fallbackRef
		}
		if _, err := fmt.Fprintf(bw, "commit %s\nmark :%d\nauthor %s\ncommitter %s\ndata %d\n%s\n",
			dalHedefi, cm, kimlik, kimlik, len(c.Mesaj), c.Mesaj); err != nil {
			return aktarimOzeti{}, err
		}
		for i, eb := range c.Ebeveynler {
			em, ok := durum.HashMark["C:"+eb]
			if !ok {
				return aktarimOzeti{}, fmt.Errorf(dil.T("ebeveyn kayıt mark'ı bulunamadı: %s"), kisaHash(eb))
			}
			if i == 0 {
				if _, err := fmt.Fprintf(bw, "from :%d\n", em); err != nil {
					return aktarimOzeti{}, err
				}
			} else {
				if _, err := fmt.Fprintf(bw, "merge :%d\n", em); err != nil {
					return aktarimOzeti{}, err
				}
			}
		}
		if _, err := bw.WriteString("deleteall\n"); err != nil {
			return aktarimOzeti{}, err
		}
		for i, g := range agac.Girdiler {
			if _, ok := gitYoluTemizle(g.Yol); !ok {
				continue
			}
			if _, err := fmt.Fprintf(bw, "M 100644 :%d %s\n", blobMarklar[i], gitYoluKacis(g.Yol)); err != nil {
				return aktarimOzeti{}, err
			}
		}
		if err := bw.WriteByte('\n'); err != nil {
			return aktarimOzeti{}, err
		}
		yazilanKayit++
	}

	for _, d := range dallar {
		cm, ok := durum.HashMark["C:"+p.Dallar[d]]
		if !ok {
			continue
		}
		if _, err := fmt.Fprintf(bw, "reset %s%s\nfrom :%d\n", headsOnek, d, cm); err != nil {
			return aktarimOzeti{}, err
		}
	}
	yazilanEtiket := 0
	for _, ad := range etiketAd {
		e := p.Etiketler[ad]
		cm, ok := durum.HashMark["C:"+e.Kayit]
		if !ok {
			continue
		}
		if refOnek == "" && strings.TrimSpace(e.Mesaj) != "" {
			kimlik := gitKimlikSatiri(e.Yazar, "", e.TS)
			if _, err := fmt.Fprintf(bw, "tag %s\nfrom :%d\ntagger %s\ndata %d\n%s\n",
				ad, cm, kimlik, len(e.Mesaj), e.Mesaj); err != nil {
				return aktarimOzeti{}, err
			}
		} else {
			if _, err := fmt.Fprintf(bw, "reset %s%s\nfrom :%d\n", tagsOnek, ad, cm); err != nil {
				return aktarimOzeti{}, err
			}
		}
		yazilanEtiket++
	}

	if _, err := bw.WriteString("done\n"); err != nil {
		return aktarimOzeti{}, err
	}
	if err := bw.Flush(); err != nil {
		return aktarimOzeti{}, err
	}
	return aktarimOzeti{
		KayitSayisi:  yazilanKayit,
		DalSayisi:    len(dallar),
		EtiketSayisi: yazilanEtiket,
		AktifDal:     p.AktifDal,
	}, nil
}

// ─── Git fast-export akışı → DeltaX ─────────────────────────────────────────

func fastExportVeriOku(r *bufio.Reader, line string, maxBytes int64) ([]byte, error) {
	spec := strings.TrimSpace(strings.TrimPrefix(line, "data"))
	if strings.HasPrefix(spec, "<<") {
		sinir := strings.TrimPrefix(spec, "<<")
		var out []byte
		for {
			l, err := r.ReadString('\n')
			trimmed := strings.TrimRight(l, "\r\n")
			if trimmed == sinir {
				return out, nil
			}
			out = append(out, l...)
			if int64(len(out)) > maxBytes {
				return nil, errors.New(dil.T("aktarılan dosya boyutu sınırı aşıyor"))
			}
			if err != nil {
				return nil, err
			}
		}
	}
	n, err := strconv.ParseInt(spec, 10, 64)
	if err != nil || n < 0 {
		return nil, fmt.Errorf(dil.T("geçersiz fast-export veri uzunluğu: %q"), spec)
	}
	if n > maxBytes {
		return nil, errors.New(dil.T("aktarılan dosya boyutu sınırı aşıyor"))
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	// fast-export veri bloğundan sonra isteğe bağlı bir '\n' bırakabilir.
	if b, err := r.ReadByte(); err == nil && b != '\n' {
		_ = r.UnreadByte()
	}
	return buf, nil
}

type fastExportSonuc struct {
	ozet           aktarimOzeti
	guncellenenRef []string
	// reddedilen, push'ta kabul edilmeyen ref'ler ve Git'e bildirilecek
	// nedenleridir ("fetch first", "non-fast forward", "already exists").
	reddedilen map[string]string
}

// fastExportAyar, gitFastExportOku'nun hangi iş için çalıştığını belirtir.
type fastExportAyar struct {
	tercihEdilenAktifDal string
	sinirCoz             sinirEbeveynBulucu
	// push, "git push" demektir: ref'ler tek tek kabul ya da reddedilir.
	// false ise (içe aktarma) bir dal reddedilince hiçbir ref değişmez.
	push bool
	// zorla, "git push --force" demektir: dal geri sarılabilir, etiket taşınabilir.
	zorla bool
}

type sinirEbeveynBulucu func(ts time.Time, mesaj string) []string

// gitUzakSinirBulucu, "git push" (export) sırasında Git'in mark dosyasından
// ötürü "from" satırını atladığı sınır commit'lerinin ebeveynlerini
// Git'in kendi nesne grafiği ve "refs/and/<remote>/..." üzerinden çözer.
func gitUzakSinirBulucu(gitDir, temizRemote string, p Proje, durum *kopruMarkDurumu) sinirEbeveynBulucu {
	if strings.TrimSpace(gitDir) == "" {
		return nil
	}
	gitBin, err := gitIkiliBul()
	if err != nil {
		return nil
	}
	gitToDX := map[string]string{}
	if durum != nil {
		maps.Copy(gitToDX, durum.GitHashDX)
	}
	if showOut, serr := exec.Command(gitBin, "--git-dir="+gitDir, "show-ref").Output(); serr == nil {
		headOnek := "refs/and/" + temizRemote + "/heads/"
		tagOnek := "refs/and/" + temizRemote + "/tags/"
		for _, satir := range strings.Split(string(showOut), "\n") {
			parcalar := strings.Fields(satir)
			if len(parcalar) != 2 {
				continue
			}
			sha, ref := parcalar[0], parcalar[1]
			switch {
			case strings.HasPrefix(ref, headOnek):
				if dal, ok := gitDalAdiTemizle("refs/heads/" + strings.TrimPrefix(ref, headOnek)); ok {
					if dxHash := p.Dallar[dal]; dxHash != "" {
						gitToDX[sha] = dxHash
					}
				}
			case strings.HasPrefix(ref, tagOnek):
				if et, ok := gitEtiketAdiTemizle("refs/tags/" + strings.TrimPrefix(ref, tagOnek)); ok {
					if info, varMi := p.Etiketler[et]; varMi && info.Kayit != "" {
						gitToDX[sha] = info.Kayit
					}
				}
			}
		}
	}
	if len(gitToDX) == 0 {
		return nil
	}

	logOut, lerr := exec.Command(gitBin, "--git-dir="+gitDir, "log", "--all", "--reverse", "--not", "--glob=refs/and/"+temizRemote+"/*", "--format=%H%x00%P%x00%ct%x00%B%x1e").Output()
	if lerr != nil {
		return nil
	}
	type aday struct {
		sha        string
		ebeveynler []string
		ts         int64
		mesaj      string
	}
	var adaylar []aday
	for _, kayit := range strings.Split(string(logOut), "\x1e") {
		kayit = strings.TrimLeft(kayit, "\r\n")
		if kayit == "" {
			continue
		}
		alanlar := strings.SplitN(kayit, "\x00", 4)
		if len(alanlar) != 4 {
			continue
		}
		tsSec, _ := strconv.ParseInt(strings.TrimSpace(alanlar[2]), 10, 64)
		var eb []string
		if strings.TrimSpace(alanlar[1]) != "" {
			eb = strings.Fields(alanlar[1])
		}
		adaylar = append(adaylar, aday{
			sha:        strings.TrimSpace(alanlar[0]),
			ebeveynler: eb,
			ts:         tsSec,
			mesaj:      strings.TrimRight(alanlar[3], "\r\n"),
		})
	}
	if len(adaylar) == 0 {
		return nil
	}
	return func(ts time.Time, mesaj string) []string {
		temizMesaj := strings.TrimRight(mesaj, "\r\n")
		targetTS := ts.UTC().Unix()
		for _, a := range adaylar {
			if a.ts != targetTS || a.mesaj != temizMesaj {
				continue
			}
			var out []string
			for _, gp := range a.ebeveynler {
				if dx, ok := gitToDX[gp]; ok && dx != "" {
					out = append(out, dx)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
		return nil
	}
}

// gitFastExportOku, Git fast-export akışını okuyup DeltaX nesnelerini yazar,
// dalları/etiketleri projeye kaydeder ve çalışma dizinini güncel tutar.
// Grubun imza kuralı uygulanır; mevcut bir dal yalnızca ileri sarılabiliyorsa
// (ya da ayar.zorla ise) güncellenir. Hata dönünce sonuc.guncellenenRef o ana
// kadar görülen ref'leri taşır ki uzak yardımcı her biri için hata bildirebilsin.
func gitFastExportOku(dataDir, projeID string, r *bufio.Reader, durum *kopruMarkDurumu, ayar fastExportAyar) (sonuc fastExportSonuc, err error) {
	if durum == nil {
		durum = yeniKopruMarkDurumu()
	}
	tercihEdilenAktifDal, sinirCoz := ayar.tercihEdilenAktifDal, ayar.sinirCoz
	commitTrees := map[string]map[string]AgacGirdi{}
	guncelDallar := map[string]string{}
	guncelEtiketler := map[string]Etiket{}
	// dalRefleri / etiketRefleri: temizlenmiş ad → akıştaki ham ref (Git'e o adla yanıt verilir).
	dalRefleri := map[string]string{}
	etiketRefleri := map[string]string{}
	var dokunulanRefler []string
	dokunulanGoruldu := map[string]bool{}
	refKaydet := func(rawRef string) {
		if rawRef != "" && !dokunulanGoruldu[rawRef] {
			dokunulanGoruldu[rawRef] = true
			dokunulanRefler = append(dokunulanRefler, rawRef)
		}
	}
	defer func() {
		if err != nil {
			sonuc.guncellenenRef = dokunulanRefler
		}
	}()

	var mevcutP Proje
	if p, err := projeOku(dataDir, projeID); err == nil {
		mevcutP = p
	}

	kayitAgaciGetir := func(commitHash string) (map[string]AgacGirdi, error) {
		if m, ok := commitTrees[commitHash]; ok {
			kopya := make(map[string]AgacGirdi, len(m))
			maps.Copy(kopya, m)
			return kopya, nil
		}
		c, err := commitOku(dataDir, projeID, commitHash)
		if err != nil {
			return nil, err
		}
		m, err := agacHaritala(dataDir, projeID, c.Agac)
		if err != nil {
			return nil, err
		}
		commitTrees[commitHash] = m
		kopya := make(map[string]AgacGirdi, len(m))
		maps.Copy(kopya, m)
		return kopya, nil
	}

	hedefCoz := func(refSpec string) (string, error) {
		refSpec = strings.TrimSpace(refSpec)
		if strings.HasPrefix(refSpec, ":") {
			m, err := strconv.Atoi(refSpec[1:])
			if err != nil {
				return "", fmt.Errorf(dil.T("geçersiz mark: %s"), refSpec)
			}
			k, ok := durum.Marklar[m]
			if !ok || k.Tip != 'C' {
				return "", fmt.Errorf(dil.T("bilinmeyen kayıt mark'ı: %s"), refSpec)
			}
			return k.Hash, nil
		}
		if reHex64.MatchString(refSpec) && nesneVarMi(dataDir, projeID, refSpec) {
			return refSpec, nil
		}
		// Yereldeki mevcut dal adına da düşebilir (ör. boş başlangıç referansı).
		if dalAd, ok := gitDalAdiTemizle(refSpec); ok {
			if h, varMi := guncelDallar[dalAd]; varMi && h != "" {
				return h, nil
			}
			if h, varMi := mevcutP.Dallar[dalAd]; varMi && h != "" {
				return h, nil
			}
		}
		return "", fmt.Errorf(dil.T("hedef kayıt çözülemedi: %s"), refSpec)
	}

	markOku := func(line string) (int, error) {
		s := strings.TrimSpace(strings.TrimPrefix(line, "mark"))
		s = strings.TrimPrefix(s, ":")
		return strconv.Atoi(s)
	}

	satirOku := func() (string, error) {
		l, err := r.ReadString('\n')
		return strings.TrimRight(l, "\r\n"), err
	}

	itildiSay := 0
	var bekleyenSatir string
	var bekleyenVar bool
	sonrakiSatir := func() (string, error) {
		if bekleyenVar {
			s := bekleyenSatir
			bekleyenVar = false
			return s, nil
		}
		return satirOku()
	}

	for {
		line, err := sonrakiSatir()
		if err != nil && errors.Is(err, io.EOF) && line == "" {
			break
		}
		if line == "" || strings.HasPrefix(line, "#") {
			if errors.Is(err, io.EOF) {
				break
			}
			continue
		}
		if line == "done" {
			break
		}
		switch {
		case strings.HasPrefix(line, "feature ") || line == "checkpoint" || strings.HasPrefix(line, "progress "):
			continue

		case line == "blob":
			mark := 0
			for blobTamam := false; !blobTamam; {
				sub, serr := satirOku()
				if serr != nil && !errors.Is(serr, io.EOF) {
					return fastExportSonuc{}, serr
				}
				switch {
				case strings.HasPrefix(sub, "mark :"):
					mark, err = markOku(sub)
					if err != nil {
						return fastExportSonuc{}, err
					}
				case strings.HasPrefix(sub, "original-oid "):
					continue
				case strings.HasPrefix(sub, "data "):
					veri, derr := fastExportVeriOku(r, sub, maxDosyaBoyutu)
					if derr != nil {
						return fastExportSonuc{}, derr
					}
					h, nerr := nesneYaz(dataDir, projeID, 'B', veri)
					if nerr != nil {
						return fastExportSonuc{}, nerr
					}
					if mark > 0 {
						durum.ekle(mark, 'B', h)
					}
					blobTamam = true
				default:
					if serr != nil {
						return fastExportSonuc{}, io.EOF
					}
				}
			}

		case strings.HasPrefix(line, "commit "):
			rawRef := strings.TrimSpace(strings.TrimPrefix(line, "commit "))
			refKaydet(rawRef)
			mark := 0
			var authorAd, committerAd string
			var authorTS, committerTS time.Time
			var mesaj string
			var ebeveynler []string
			deleteAll := false
			type dosyaDegisimi struct {
				tur    byte // 'M', 'D', 'R', 'C'
				yol1   string
				yol2   string
				hash   string
				boyut  int64
				inline []byte
				hasInl bool
			}
			var degisimler []dosyaDegisimi

			for commitTamam := false; !commitTamam; {
				sub, serr := satirOku()
				if serr != nil && sub == "" {
					if errors.Is(serr, io.EOF) {
						break
					}
					return fastExportSonuc{}, serr
				}
				if sub == "" {
					break
				}
				switch {
				case strings.HasPrefix(sub, "mark :"):
					mark, err = markOku(sub)
					if err != nil {
						return fastExportSonuc{}, err
					}
				case strings.HasPrefix(sub, "original-oid "):
					continue
				case strings.HasPrefix(sub, "author "):
					authorAd, authorTS = gitKimlikOku(strings.TrimPrefix(sub, "author "))
				case strings.HasPrefix(sub, "committer "):
					committerAd, committerTS = gitKimlikOku(strings.TrimPrefix(sub, "committer "))
				case strings.HasPrefix(sub, "data "):
					veri, derr := fastExportVeriOku(r, sub, maxDosyaBoyutu)
					if derr != nil {
						return fastExportSonuc{}, derr
					}
					mesaj = strings.TrimRight(string(veri), "\n")
				case strings.HasPrefix(sub, "from "):
					h, herr := hedefCoz(strings.TrimPrefix(sub, "from "))
					if herr != nil {
						return fastExportSonuc{}, herr
					}
					ebeveynler = append([]string{h}, ebeveynler...)
				case strings.HasPrefix(sub, "merge "):
					h, herr := hedefCoz(strings.TrimPrefix(sub, "merge "))
					if herr != nil {
						return fastExportSonuc{}, herr
					}
					ebeveynler = append(ebeveynler, h)
				case sub == "deleteall":
					deleteAll = true
				case strings.HasPrefix(sub, "M "):
					parca := strings.SplitN(sub[2:], " ", 3)
					if len(parca) < 3 {
						continue
					}
					mod, refSpec, hamYol := parca[0], parca[1], parca[2]
					if mod == "160000" {
						// Alt modüller doğrudan dosya nesnesi değildir.
						if refSpec == "inline" {
							_, _ = r.ReadString('\n')
						}
						continue
					}
					temizYol, ok := gitYoluTemizle(hamYol)
					if !ok {
						if refSpec == "inline" {
							if dl, _ := satirOku(); strings.HasPrefix(dl, "data ") {
								_, _ = fastExportVeriOku(r, dl, maxDosyaBoyutu)
							}
						}
						continue
					}
					if refSpec == "inline" {
						dl, derr := satirOku()
						if derr != nil || !strings.HasPrefix(dl, "data ") {
							return fastExportSonuc{}, errors.New(dil.T("inline dosya verisi bekleniyordu"))
						}
						veri, derr := fastExportVeriOku(r, dl, maxDosyaBoyutu)
						if derr != nil {
							return fastExportSonuc{}, derr
						}
						bh, nerr := nesneYaz(dataDir, projeID, 'B', veri)
						if nerr != nil {
							return fastExportSonuc{}, nerr
						}
						degisimler = append(degisimler, dosyaDegisimi{tur: 'M', yol1: temizYol, hash: bh, boyut: int64(len(veri)), hasInl: true})
					} else if strings.HasPrefix(refSpec, ":") {
						bm, merr := strconv.Atoi(refSpec[1:])
						if merr != nil {
							return fastExportSonuc{}, merr
						}
						bk, ok := durum.Marklar[bm]
						if !ok || bk.Tip != 'B' {
							return fastExportSonuc{}, fmt.Errorf(dil.T("bilinmeyen dosya mark'ı: %s"), refSpec)
						}
						_, payload, oerr := nesneOku(dataDir, projeID, bk.Hash)
						if oerr != nil {
							return fastExportSonuc{}, oerr
						}
						degisimler = append(degisimler, dosyaDegisimi{tur: 'M', yol1: temizYol, hash: bk.Hash, boyut: int64(len(payload))})
					}
				case strings.HasPrefix(sub, "D "):
					if temizYol, ok := gitYoluTemizle(sub[2:]); ok {
						degisimler = append(degisimler, dosyaDegisimi{tur: 'D', yol1: temizYol})
					}
				case strings.HasPrefix(sub, "R "):
					y1, y2, ok := gitYolIkilisiAyir(sub[2:])
					if !ok {
						continue
					}
					if t1, ok1 := gitYoluTemizle(y1); ok1 {
						if t2, ok2 := gitYoluTemizle(y2); ok2 {
							degisimler = append(degisimler, dosyaDegisimi{tur: 'R', yol1: t1, yol2: t2})
						}
					}
				case strings.HasPrefix(sub, "C "):
					y1, y2, ok := gitYolIkilisiAyir(sub[2:])
					if !ok {
						continue
					}
					if t1, ok1 := gitYoluTemizle(y1); ok1 {
						if t2, ok2 := gitYoluTemizle(y2); ok2 {
							degisimler = append(degisimler, dosyaDegisimi{tur: 'C', yol1: t1, yol2: t2})
						}
					}
				case sub == "done", strings.HasPrefix(sub, "commit "), strings.HasPrefix(sub, "reset "), strings.HasPrefix(sub, "tag "), sub == "blob":
					bekleyenSatir = sub
					bekleyenVar = true
					commitTamam = true
				}
			}
			agacHarita := map[string]AgacGirdi{}
			if !deleteAll && len(ebeveynler) > 0 {
				var gErr error
				agacHarita, gErr = kayitAgaciGetir(ebeveynler[0])
				if gErr != nil {
					return fastExportSonuc{}, gErr
				}
			}
			for _, deg := range degisimler {
				switch deg.tur {
				case 'M':
					agacHarita[deg.yol1] = AgacGirdi{Yol: deg.yol1, Hash: deg.hash, Boyut: deg.boyut}
				case 'D':
					delete(agacHarita, deg.yol1)
				case 'R':
					if eski, ok := agacHarita[deg.yol1]; ok {
						delete(agacHarita, deg.yol1)
						eski.Yol = deg.yol2
						agacHarita[deg.yol2] = eski
					}
				case 'C':
					if eski, ok := agacHarita[deg.yol1]; ok {
						eski.Yol = deg.yol2
						agacHarita[deg.yol2] = eski
					}
				}
			}
			girdiler := make([]AgacGirdi, 0, len(agacHarita))
			for _, g := range agacHarita {
				girdiler = append(girdiler, g)
			}
			sort.Slice(girdiler, func(i, j int) bool { return girdiler[i].Yol < girdiler[j].Yol })
			agacPayload, merr := json.Marshal(Agac{Girdiler: girdiler})
			if merr != nil {
				return fastExportSonuc{}, merr
			}
			agacHash, nerr := nesneYaz(dataDir, projeID, 'T', agacPayload)
			if nerr != nil {
				return fastExportSonuc{}, nerr
			}

			yazar := authorAd
			if yazar == "" {
				yazar = committerAd
			}
			if yazar == "" {
				yazar = "git"
			}
			ts := authorTS
			if ts.IsZero() {
				ts = committerTS
			}
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			if len(ebeveynler) == 0 && sinirCoz != nil {
				if bulunan := sinirCoz(ts, mesaj); len(bulunan) > 0 {
					ebeveynler = bulunan
					if !deleteAll {
						if ebAgac, gErr := kayitAgaciGetir(ebeveynler[0]); gErr == nil {
							for k, v := range ebAgac {
								if _, varMi := agacHarita[k]; !varMi {
									agacHarita[k] = v
								}
							}
							for _, deg := range degisimler {
								if deg.tur == 'D' {
									delete(agacHarita, deg.yol1)
								}
							}
							var altGirdiler []AgacGirdi
							for _, g := range agacHarita {
								altGirdiler = append(altGirdiler, g)
							}
							sort.Slice(altGirdiler, func(i, j int) bool { return altGirdiler[i].Yol < altGirdiler[j].Yol })
							if yeniPayload, merr2 := json.Marshal(Agac{Girdiler: altGirdiler}); merr2 == nil {
								if yeniAgac, nerr2 := nesneYaz(dataDir, projeID, 'T', yeniPayload); nerr2 == nil {
									agacHash = yeniAgac
								}
							}
						}
					}
				}
			}
			c := Commit{
				Agac:       agacHash,
				Ebeveynler: ebeveynler,
				Yazar:      yazar,
				Mesaj:      mesaj,
				TS:         ts.UTC(),
			}
			commitImzala(&c)
			if c.Imza == "" && projeImzaZorunluMu(dataDir, projeID) {
				return fastExportSonuc{}, imzasizKayitYasak()
			}
			cPayload, merr := json.Marshal(c)
			if merr != nil {
				return fastExportSonuc{}, merr
			}
			cHash, cerr := nesneYaz(dataDir, projeID, 'C', cPayload)
			if cerr != nil {
				return fastExportSonuc{}, cerr
			}
			commitTrees[cHash] = agacHarita
			if mark > 0 {
				durum.ekle(mark, 'C', cHash)
			}
			if dalAd, ok := gitDalAdiTemizle(rawRef); ok {
				guncelDallar[dalAd] = cHash
				dalRefleri[dalAd] = rawRef
			}
			itildiSay++

		case strings.HasPrefix(line, "reset "):
			rawRef := strings.TrimSpace(strings.TrimPrefix(line, "reset "))
			refKaydet(rawRef)
			sub, serr := satirOku()
			if serr != nil && sub == "" {
				continue
			}
			if strings.HasPrefix(sub, "from ") {
				h, herr := hedefCoz(strings.TrimPrefix(sub, "from "))
				if herr != nil {
					return fastExportSonuc{}, herr
				}
				if strings.HasPrefix(rawRef, "refs/tags/") {
					if etAd, ok := gitEtiketAdiTemizle(rawRef); ok {
						guncelEtiketler[etAd] = Etiket{Kayit: h, TS: time.Now().UTC()}
						etiketRefleri[etAd] = rawRef
					}
				} else if dalAd, ok := gitDalAdiTemizle(rawRef); ok {
					guncelDallar[dalAd] = h
					dalRefleri[dalAd] = rawRef
				}
			} else if sub != "" {
				bekleyenSatir = sub
				bekleyenVar = true
			}

		case strings.HasPrefix(line, "tag "):
			etAdHam := strings.TrimSpace(strings.TrimPrefix(line, "tag "))
			refKaydet("refs/tags/" + etAdHam)
			var hedef, taggerAd, mesaj string
			var taggerTS time.Time
			for tagTamam := false; !tagTamam; {
				sub, serr := satirOku()
				if serr != nil && sub == "" {
					break
				}
				if sub == "" {
					break
				}
				switch {
				case strings.HasPrefix(sub, "from "):
					hedef, err = hedefCoz(strings.TrimPrefix(sub, "from "))
					if err != nil {
						return fastExportSonuc{}, err
					}
				case strings.HasPrefix(sub, "tagger "):
					taggerAd, taggerTS = gitKimlikOku(strings.TrimPrefix(sub, "tagger "))
				case strings.HasPrefix(sub, "data "):
					veri, derr := fastExportVeriOku(r, sub, 64*1024)
					if derr != nil {
						return fastExportSonuc{}, derr
					}
					mesaj = strings.TrimSpace(string(veri))
					tagTamam = true
				}
			}
			if etAd, ok := gitEtiketAdiTemizle(etAdHam); ok && hedef != "" {
				if taggerTS.IsZero() {
					taggerTS = time.Now().UTC()
				}
				guncelEtiketler[etAd] = Etiket{
					Kayit: hedef,
					Mesaj: mesaj,
					Yazar: taggerAd,
					TS:    taggerTS,
				}
				etiketRefleri[etAd] = "refs/tags/" + etAdHam
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}

	var eskiAktifHead string
	var guncelP Proje
	birak, err := projeKilitle(dataDir, projeID)
	if err != nil {
		return fastExportSonuc{}, err
	}
	defer birak()

	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return fastExportSonuc{}, err
	}
	eskiAktifHead = p.Dallar[p.AktifDal]
	if p.Dallar == nil {
		p.Dallar = map[string]string{}
	}

	// Mevcut bir dal, yeni uç eski ucu içermiyorsa (ileri sarılamıyorsa) yalnızca
	// zorla güncellenir; yoksa DeltaX'teki kayıtlar daldan sessizce düşerdi.
	reddedilen := map[string]string{}
	var gitinBildikleri map[string]bool
	var cakisanDallar []string
	for d, h := range guncelDallar {
		eski := p.Dallar[d]
		if eski == "" || eski == h || ayar.zorla || atalariTopla(dataDir, projeID, h)[eski] {
			continue
		}
		if gitinBildikleri == nil {
			gitinBildikleri = map[string]bool{}
			for _, k := range durum.Marklar {
				if k.Tip == 'C' {
					gitinBildikleri[k.Hash] = true
				}
			}
		}
		neden := "non-fast forward"
		if !gitinBildikleri[eski] {
			neden = "fetch first" // DeltaX'te Git'in henüz çekmediği kayıtlar var
		}
		reddedilen[dalRefleri[d]] = neden
		cakisanDallar = append(cakisanDallar, d)
	}
	if len(cakisanDallar) > 0 && !ayar.push {
		sort.Strings(cakisanDallar)
		return fastExportSonuc{}, errors.New(dil.F("İçe aktarma durduruldu, hiçbir dal değişmedi: bu dallar projede başka bir geçmişe sahip: %s", strings.Join(cakisanDallar, ", ")))
	}
	for _, d := range cakisanDallar {
		delete(guncelDallar, d)
	}
	// Korunan dallar (bkz. dal_koruma.go) Git'ten de yalnızca kurala uyan
	// kayıtlarla ilerler: doğrudan push reddedilir, içe aktarma durur.
	g, _ := grupOku(dataDir, p.GrupID)
	for _, d := range slices.Sorted(maps.Keys(guncelDallar)) {
		if kerr := dalKorumaDenetle(dataDir, p, g, d, p.Dallar[d], guncelDallar[d]); kerr != nil {
			if !ayar.push {
				return fastExportSonuc{}, errors.New(dil.F("İçe aktarma durduruldu, hiçbir dal değişmedi: %s", kerr.Error()))
			}
			reddedilen[dalRefleri[d]] = "protected branch"
			delete(guncelDallar, d)
		}
	}
	for d, h := range guncelDallar {
		p.Dallar[d] = h
	}

	if p.Etiketler == nil && len(guncelEtiketler) > 0 {
		p.Etiketler = map[string]Etiket{}
	}
	for et, bilgi := range guncelEtiketler {
		if _, dalVar := p.Dallar[et]; dalVar {
			continue
		}
		if mevcut, varMi := p.Etiketler[et]; varMi && mevcut.Kayit != bilgi.Kayit {
			// İçe aktarmada var olan etiket korunur; push'ta yalnızca zorla taşınır.
			if !ayar.push {
				continue
			}
			if !ayar.zorla {
				reddedilen[etiketRefleri[et]] = "already exists"
				continue
			}
		} else if varMi {
			continue
		}
		p.Etiketler[et] = bilgi
	}
	if tercihEdilenAktifDal != "" {
		if cleanHead, ok := gitDalAdiTemizle(tercihEdilenAktifDal); ok && p.Dallar[cleanHead] != "" {
			if p.Dallar[p.AktifDal] == "" {
				delete(p.Dallar, p.AktifDal)
			}
			p.AktifDal = cleanHead
		}
	} else if p.Dallar[p.AktifDal] == "" && len(guncelDallar) > 0 {
		adlar := make([]string, 0, len(guncelDallar))
		for d := range guncelDallar {
			adlar = append(adlar, d)
		}
		sort.Strings(adlar)
		p.AktifDal = adlar[0]
	}

	yeniAktifHead := p.Dallar[p.AktifDal]
	if yeniAktifHead != "" && yeniAktifHead != eskiAktifHead {
		if hazirlikEngeli(dataDir, projeID) == nil {
			eskiAgac, _ := headTreeOf(dataDir, projeID, eskiAktifHead)
			if yeniAgac, aErr := headTreeOf(dataDir, projeID, yeniAktifHead); aErr == nil {
				calisma := p.calismaDizini(dataDir)
				if engeller, eErr := dalGecisEngelleri(dataDir, projeID, calisma, eskiAgac, yeniAgac); eErr == nil && len(engeller) == 0 {
					_ = dalaGec(dataDir, projeID, calisma, eskiAgac, yeniAgac)
				}
			}
		}
	}
	if err := projeKaydet(dataDir, p); err != nil {
		return fastExportSonuc{}, err
	}
	guncelP = p

	return fastExportSonuc{
		ozet: aktarimOzeti{
			KayitSayisi:  itildiSay,
			DalSayisi:    len(guncelDallar),
			EtiketSayisi: len(guncelEtiketler),
			AktifDal:     guncelP.AktifDal,
		},
		guncellenenRef: dokunulanRefler,
		reddedilen:     reddedilen,
	}, nil
}

// ─── Tek seferlik içe / dışa aktarma ─────────────────────────────────────────

// andIceAktar, kaynakGitDir içindeki Git deposunun geçmişini, dallarını ve
// etiketlerini mevcut DeltaX projesine aktarır.
func andIceAktar(dataDir, projeID, kaynakGitDir string) (aktarimOzeti, error) {
	gitBin, err := gitIkiliBul()
	if err != nil {
		return aktarimOzeti{}, err
	}
	mutlak, err := filepath.Abs(kaynakGitDir)
	if err != nil {
		return aktarimOzeti{}, err
	}
	revCmd := exec.Command(gitBin, "-C", mutlak, "rev-parse", "--git-dir")
	if out, rerr := revCmd.CombinedOutput(); rerr != nil {
		return aktarimOzeti{}, fmt.Errorf(dil.T("%s geçerli bir Git deposu değil: %s"), mutlak, strings.TrimSpace(string(out)))
	}

	aktifDal := ""
	if symOut, serr := exec.Command(gitBin, "-C", mutlak, "symbolic-ref", "--short", "HEAD").Output(); serr == nil {
		aktifDal = strings.TrimSpace(string(symOut))
	}

	expCmd := exec.Command(gitBin, "-C", mutlak, "fast-export", "--all", "--signed-tags=strip", "--tag-of-filtered-object=rewrite", "--use-done-feature")
	stdout, err := expCmd.StdoutPipe()
	if err != nil {
		return aktarimOzeti{}, err
	}
	var stderrBuf strings.Builder
	expCmd.Stderr = &stderrBuf
	if err := expCmd.Start(); err != nil {
		return aktarimOzeti{}, err
	}

	sonuc, parseErr := gitFastExportOku(dataDir, projeID, bufio.NewReaderSize(stdout, 64*1024), yeniKopruMarkDurumu(), fastExportAyar{tercihEdilenAktifDal: aktifDal})
	if parseErr != nil {
		// Akış yarıda bırakıldıysa git, dolu boruya yazarken takılı kalmasın.
		_ = expCmd.Process.Kill()
		_ = expCmd.Wait()
		return aktarimOzeti{}, parseErr
	}
	if waitErr := expCmd.Wait(); waitErr != nil {
		return aktarimOzeti{}, fmt.Errorf(dil.T("git fast-export başarısız: %v (%s)"), waitErr, strings.TrimSpace(stderrBuf.String()))
	}
	return sonuc.ozet, nil
}

// andDisaAktar, projenin tüm geçmişini, dallarını ve etiketlerini hedefDir
// altında yeni bir Git deposuna yazar.
func andDisaAktar(dataDir, projeID, hedefDir string, ciplak bool) (aktarimOzeti, error) {
	gitBin, err := gitIkiliBul()
	if err != nil {
		return aktarimOzeti{}, err
	}
	mutlak, err := filepath.Abs(hedefDir)
	if err != nil {
		return aktarimOzeti{}, err
	}
	if entries, rerr := os.ReadDir(mutlak); rerr == nil && len(entries) > 0 {
		return aktarimOzeti{}, fmt.Errorf(dil.T("hedef klasör boş değil: %s"), mutlak)
	}
	if err := os.MkdirAll(mutlak, 0o755); err != nil {
		return aktarimOzeti{}, err
	}

	p, err := projeOku(dataDir, projeID)
	if err != nil {
		return aktarimOzeti{}, err
	}

	initArgs := []string{"init"}
	if ciplak {
		initArgs = append(initArgs, "--bare")
	}
	initArgs = append(initArgs, mutlak)
	if out, ierr := exec.Command(gitBin, initArgs...).CombinedOutput(); ierr != nil {
		return aktarimOzeti{}, fmt.Errorf(dil.T("git init başarısız: %v (%s)"), ierr, strings.TrimSpace(string(out)))
	}

	impCmd := exec.Command(gitBin, "-C", mutlak, "fast-import", "--done", "--quiet")
	stdin, err := impCmd.StdinPipe()
	if err != nil {
		return aktarimOzeti{}, err
	}
	var errOut strings.Builder
	impCmd.Stderr = &errOut
	if err := impCmd.Start(); err != nil {
		return aktarimOzeti{}, err
	}

	ozet, writeErr := deltaxFastImportYaz(dataDir, p, stdin, "", "", nil)
	_ = stdin.Close()
	waitErr := impCmd.Wait()
	if writeErr != nil {
		return aktarimOzeti{}, writeErr
	}
	if waitErr != nil {
		return aktarimOzeti{}, fmt.Errorf(dil.T("git fast-import başarısız: %v (%s)"), waitErr, strings.TrimSpace(errOut.String()))
	}

	if p.AktifDal != "" {
		_ = exec.Command(gitBin, "-C", mutlak, "symbolic-ref", "HEAD", "refs/heads/"+p.AktifDal).Run()
		if !ciplak && p.Dallar[p.AktifDal] != "" {
			if out, cerr := exec.Command(gitBin, "-C", mutlak, "checkout", "-f", p.AktifDal).CombinedOutput(); cerr != nil {
				return aktarimOzeti{}, fmt.Errorf(dil.T("git checkout başarısız: %v (%s)"), cerr, strings.TrimSpace(string(out)))
			}
		}
	}
	return ozet, nil
}

// ─── git-remote-and (canlı and:// köprüsü) ───────────────────────────────────

func gitRemoteAndKomutuMu(arg0 string) bool {
	ad := strings.ToLower(filepath.Base(arg0))
	return ad == gitRemoteAndAdi || ad == gitRemoteAndAdi+".exe"
}

func andProjeURL(g Grup, p Proje) string {
	if strings.TrimSpace(g.Ad) == "" || strings.TrimSpace(p.Ad) == "" {
		return andSemasi + p.ID
	}
	return andSemasi + url.PathEscape(g.Ad) + "/" + url.PathEscape(p.Ad)
}

func andURLProjeBul(dataDir, rawURL string) (Proje, Grup, error) {
	ham := strings.TrimSpace(rawURL)
	rest, ok := strings.CutPrefix(ham, andSemasi)
	if !ok {
		return Proje{}, Grup{}, fmt.Errorf(dil.T("geçersiz and:// adresi: %s"), rawURL)
	}
	rest = strings.Trim(rest, "/")
	if rest == "" {
		return Proje{}, Grup{}, fmt.Errorf(dil.T("geçersiz and:// adresi: %s"), rawURL)
	}
	parcalar := strings.Split(rest, "/")
	grupMap := map[string]Grup{}
	for _, g := range gruplariListele(dataDir) {
		grupMap[g.ID] = g
	}
	projeler := tumProjeler(dataDir)

	if len(parcalar) == 1 {
		hedef, _ := url.PathUnescape(parcalar[0])
		for _, p := range projeler {
			if p.ID == hedef {
				return p, grupMap[p.GrupID], nil
			}
		}
		for _, p := range projeler {
			if strings.EqualFold(p.Ad, hedef) {
				return p, grupMap[p.GrupID], nil
			}
		}
		return Proje{}, Grup{}, fmt.Errorf(dil.T("DeltaX projesi bulunamadı: %s"), hedef)
	}

	grupAd, _ := url.PathUnescape(parcalar[0])
	projeAd, _ := url.PathUnescape(strings.Join(parcalar[1:], "/"))
	for _, p := range projeler {
		g := grupMap[p.GrupID]
		if (g.ID == grupAd || strings.EqualFold(g.Ad, grupAd)) && (p.ID == projeAd || strings.EqualFold(p.Ad, projeAd)) {
			return p, g, nil
		}
	}
	return Proje{}, Grup{}, fmt.Errorf(dil.T("%s/%s DeltaX projesi bulunamadı"), grupAd, projeAd)
}

func gitMarksOku(yol string) (marks map[int]string, maxM int) {
	marks = map[int]string{}
	veri, err := os.ReadFile(yol)
	if err != nil {
		return marks, 0
	}
	for _, satir := range strings.Split(string(veri), "\n") {
		satir = strings.TrimSpace(satir)
		if !strings.HasPrefix(satir, ":") {
			continue
		}
		alanlar := strings.Fields(satir)
		if len(alanlar) < 2 {
			continue
		}
		if m, err := strconv.Atoi(strings.TrimPrefix(alanlar[0], ":")); err == nil && m > 0 {
			marks[m] = alanlar[1]
			if m > maxM {
				maxM = m
			}
		}
	}
	return marks, maxM
}

func gitRemoteAndMain(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, gitRemoteAndAdi+": usage: git-remote-and <remote> <url>")
		return 1
	}
	dataDir := pluginapi.DataDir()
	if dataDir == "" {
		if base, err := os.UserConfigDir(); err == nil {
			dataDir = filepath.Join(base, "and")
		}
	}
	if k, err := kimligiOku(dataDir); err == nil && k.PeerID != "" {
		hc := pluginapi.NewHariciClient(dataDir)
		kayitImzalayicisi = tekDenemeli(k.PeerID, func(veri []byte) ([]byte, string, error) {
			y, err := hc.SignFor(eklentiAdi, veri)
			return y.Imza, y.PeerID, err
		})
	}
	remoteName, remoteURL := args[0], args[1]
	if err := gitRemoteAndCalistir(dataDir, os.Getenv("GIT_DIR"), remoteName, remoteURL, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, gitRemoteAndAdi+":", err)
		return 1
	}
	return 0
}

func gitRemoteAndCalistir(dataDir, gitDir, remoteName, remoteURL string, in io.Reader, out io.Writer) error {
	p, _, err := andURLProjeBul(dataDir, remoteURL)
	if err != nil {
		return err
	}
	temizRemote := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, remoteName)
	if temizRemote == "" {
		temizRemote = "origin"
	}

	var gitMarksYol, deltaxMarksYol string
	if strings.TrimSpace(gitDir) != "" {
		markDir := filepath.Join(gitDir, "and", temizRemote)
		if err := os.MkdirAll(markDir, 0o700); err != nil {
			return err
		}
		gitMarksYol = filepath.Join(markDir, gitKopruMarksDosya)
		if _, statErr := os.Stat(gitMarksYol); os.IsNotExist(statErr) {
			if werr := os.WriteFile(gitMarksYol, nil, 0o600); werr != nil {
				return werr
			}
		}
		deltaxMarksYol = filepath.Join(markDir, andKopruMarksDosya)
	}

	markDurumuYukle := func() *kopruMarkDurumu {
		d := yeniKopruMarkDurumu()
		if deltaxMarksYol != "" {
			d.yukle(deltaxMarksYol)
		}
		if gitMarksYol != "" {
			gitMarks, gm := gitMarksOku(gitMarksYol)
			if gm > d.SonMark {
				d.SonMark = gm
			}
			// git.marks'ta bulunmayan markları (ör. ilk klondan önceki eski kayıtlar)
			// temizle ki fast-import hiç tanımadığı bir ":mark" beklemesin.
			temiz := yeniKopruMarkDurumu()
			temiz.SonMark = d.SonMark
			maps.Copy(temiz.GitHashDX, d.GitHashDX)
			for m, k := range d.Marklar {
				if k.Tip == 'C' && gitMarks[m] != "" {
					temiz.ekle(m, 'C', k.Hash)
					if sha := gitMarks[m]; sha != "" {
						temiz.GitHashDX[sha] = k.Hash
					}
				}
			}
			return temiz
		}
		return d
	}

	r := bufio.NewReaderSize(in, 64*1024)
	bw := bufio.NewWriterSize(out, 64*1024)
	zorla := false // "git push --force" Git'ten "option force true" olarak gelir

	for {
		satir, rerr := r.ReadString('\n')
		if rerr != nil && errors.Is(rerr, io.EOF) && satir == "" {
			break
		}
		cmd := strings.TrimRight(satir, "\r\n")
		switch {
		case cmd == "":
			_ = bw.Flush()
			if errors.Is(rerr, io.EOF) {
				return nil
			}

		case cmd == "capabilities":
			fmt.Fprintln(bw, "import")
			fmt.Fprintln(bw, "export")
			fmt.Fprintln(bw, "option") // yoksa Git "option force" (push --force) göndermez
			fmt.Fprintf(bw, "refspec refs/heads/*:refs/and/%s/heads/*\n", temizRemote)
			fmt.Fprintf(bw, "refspec refs/tags/*:refs/and/%s/tags/*\n", temizRemote)
			if gitMarksYol != "" {
				slash := filepath.ToSlash(gitMarksYol)
				fmt.Fprintf(bw, "import-marks %s\n", slash)
				fmt.Fprintf(bw, "export-marks %s\n", slash)
			}
			fmt.Fprintln(bw)
			if err := bw.Flush(); err != nil {
				return err
			}

		case strings.HasPrefix(cmd, "option "):
			alanlar := strings.Fields(cmd)
			if len(alanlar) >= 2 && (alanlar[1] == "verbosity" || alanlar[1] == "progress") {
				fmt.Fprintln(bw, "ok")
			} else if len(alanlar) == 3 && alanlar[1] == "force" {
				zorla = alanlar[2] == "true"
				fmt.Fprintln(bw, "ok")
			} else {
				fmt.Fprintln(bw, "unsupported")
			}
			if err := bw.Flush(); err != nil {
				return err
			}

		case cmd == "list" || cmd == "list for-push":
			guncel, perr := projeOku(dataDir, p.ID)
			if perr != nil {
				return perr
			}
			dallar := make([]string, 0, len(guncel.Dallar))
			for d, h := range guncel.Dallar {
				if h != "" {
					dallar = append(dallar, d)
				}
			}
			sort.Strings(dallar)
			for _, d := range dallar {
				fmt.Fprintf(bw, "? refs/heads/%s\n", d)
			}
			for _, et := range etiketAdlari(guncel.Etiketler) {
				if guncel.Etiketler[et].Kayit != "" {
					fmt.Fprintf(bw, "? refs/tags/%s\n", et)
				}
			}
			if guncel.AktifDal != "" && guncel.Dallar[guncel.AktifDal] != "" {
				fmt.Fprintf(bw, "@refs/heads/%s HEAD\n", guncel.AktifDal)
			} else if len(dallar) > 0 {
				fmt.Fprintf(bw, "@refs/heads/%s HEAD\n", dallar[0])
			}
			fmt.Fprintln(bw)
			if err := bw.Flush(); err != nil {
				return err
			}

		case strings.HasPrefix(cmd, "import "):
			// Ardışık tüm "import <ref>" satırlarını boş satıra kadar tüket ve tek
			// bir fast-import akışı üret (Git tek fast-import sürecine aktarır).
			for {
				s2, err2 := r.ReadString('\n')
				c2 := strings.TrimRight(s2, "\r\n")
				if c2 == "" || errors.Is(err2, io.EOF) {
					break
				}
				if !strings.HasPrefix(c2, "import ") {
					break
				}
			}
			guncel, perr := projeOku(dataDir, p.ID)
			if perr != nil {
				return perr
			}
			durum := markDurumuYukle()
			if _, werr := deltaxFastImportYaz(dataDir, guncel, bw, "refs/and/"+temizRemote+"/", gitMarksYol, durum); werr != nil {
				return werr
			}
			if deltaxMarksYol != "" {
				_ = durum.kaydet(deltaxMarksYol)
			}
			if err := bw.Flush(); err != nil {
				return err
			}

		case cmd == "export":
			durum := markDurumuYukle()
			guncel, _ := projeOku(dataDir, p.ID)
			sinirCoz := gitUzakSinirBulucu(gitDir, temizRemote, guncel, durum)
			res, perr := gitFastExportOku(dataDir, p.ID, r, durum, fastExportAyar{sinirCoz: sinirCoz, push: true, zorla: zorla})
			if perr != nil {
				// Durum satırı yazmadan çık: Git oturumu yarıda kalmış sayar ve
				// fast-export'un yeni marklarını git.marks'a taşımaz. Ref başına
				// "error" yazılsaydı Git bu push'un kayıtlarını gönderilmiş sayar,
				// sonraki push onları atlar ve DeltaX bilinmeyen bir mark'a takılırdı.
				// Hata metnini kullanıcı stderr'de görür (gitRemoteAndMain).
				return perr
			}
			if deltaxMarksYol != "" {
				_ = durum.kaydet(deltaxMarksYol)
			}
			for _, ref := range res.guncellenenRef {
				if neden := res.reddedilen[ref]; neden != "" {
					fmt.Fprintf(bw, "error %s %s\n", ref, neden)
				} else {
					fmt.Fprintf(bw, "ok %s\n", ref)
				}
			}
			fmt.Fprintln(bw)
			if err := bw.Flush(); err != nil {
				return err
			}

		default:
			if errors.Is(rerr, io.EOF) {
				return nil
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
	}
	return nil
}

func gitRemoteAndKur(hedefDir string) (string, error) {
	kaynak, err := os.Executable()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(hedefDir) == "" {
		hedefDir = filepath.Dir(kaynak)
	}
	mutlakDir, err := filepath.Abs(hedefDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(mutlakDir, 0o755); err != nil {
		return "", err
	}
	ad := gitRemoteAndAdi
	if runtime.GOOS == "windows" {
		ad += ".exe"
	}
	hedef := filepath.Join(mutlakDir, ad)
	veri, err := os.ReadFile(kaynak)
	if err != nil {
		return "", err
	}
	if len(veri) == 0 {
		return "", errors.New(dil.T("boş çalıştırılabilir dosya"))
	}
	if err := dosya.AtomikYaz(hedef, veri, 0o755); err != nil {
		return "", err
	}
	return hedef, nil
}
