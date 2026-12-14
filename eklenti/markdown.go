package eklenti

// markdown.go — README'lerin, sürüm notlarının, sorun/istek açıklamalarının
// ve yorumların masaüstünde biçimli gösterimi. Tam bir CommonMark değildir:
// en çok kullanılan bloklar (başlık, paragraf, liste, görev listesi, alıntı,
// çitli ve girintili kod, tablo, yatay çizgi) ile satır içi kod, kalın, eğik,
// üstü çizili, bağlantı ve resim tanınır; HTML etiketleri atılır (içlerindeki
// metin kalır). Terminal görünümü metni olduğu gibi gösterir.
//
// Masaüstünde zengin metnin her parçası ayrı bir kutudur ve ardışık parçalar
// arasında bir boşluk kadar ara vardır; bu yüzden parça sınırlarındaki
// boşluklar kırpılır, biçimli parçaya bitişik noktalama (ör. "`kod`,")
// parçanın içine alınır.

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lucian95511/and/Eklentiler/DeltaX/internal/dil"
	"github.com/lucian95511/and/arayuz"
)

// mdSecenek, markdown gösteriminin ayarlarıdır.
type mdSecenek struct {
	// satirSonu: paragraf içindeki satır sonları korunur (yorumlar ve
	// sürüm notları, GitHub'daki gibi); README'de boşluk sayılır.
	satirSonu bool
	// enCok: en çok blok sayısı; fazlası kesilir (ekran öğe sınırı).
	enCok int
	// kimlik: tablo kimliklerinin öneki.
	kimlik string
}

// mdDosyasiMi, dosya adının markdown olarak gösterileceğidir.
func mdDosyasiMi(ad string) bool {
	ad = strings.ToLower(ad)
	return strings.HasSuffix(ad, ".md") || strings.HasSuffix(ad, ".markdown")
}

var (
	reMdBaslik    = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	reMdCizgi     = regexp.MustCompile(`^ {0,3}(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	reMdListe     = regexp.MustCompile(`^([ \t]*)([-*+]|\d{1,9}[.)])(?:[ \t]+(.*))?$`)
	reMdGorev     = regexp.MustCompile(`^\[([ xX])\][ \t]+`)
	reMdTabloAyir = regexp.MustCompile(`^[ \t]*\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
	reMdCit       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})[ \t]*([^`]*)$")
	reMdEtiket    = regexp.MustCompile(`^(?:</?([A-Za-z][A-Za-z0-9-]*)(?:\s[^<>]*)?/?>|<!--[\s\S]*?-->)`)
)

// mdOgeleri, markdown metnini masaüstü öğelerine çevirir.
func mdOgeleri(metin string, s mdSecenek) []arayuz.Oge {
	if s.enCok <= 0 {
		s.enCok = 400
	}
	satirlar := strings.Split(strings.ReplaceAll(safe(metin), "\r\n", "\n"), "\n")
	var out []arayuz.Oge
	var paragraf []string
	tablo := 0
	ekle := func(o arayuz.Oge) {
		// Yalnızca HTML etiketinden oluşan satırlar boş paragraf bırakır.
		if o.Tur == arayuz.TurMetin && len(o.Parcalar) == 1 && o.Parcalar[0].Metin == "" {
			return
		}
		out = append(out, o)
	}
	bosalt := func() {
		if len(paragraf) > 0 {
			ekle(mdParagraf(paragraf, s, ""))
			paragraf = nil
		}
	}
	for i := 0; i < len(satirlar); i++ {
		if len(out) >= s.enCok {
			bosalt()
			out = append(out, arayuz.Metin(dil.T("(devamı burada gösterilmiyor)"), arayuz.Soluk))
			return out
		}
		satir := satirlar[i]
		duz := strings.TrimSpace(satir)
		switch {
		case duz == "":
			bosalt()
		case reMdCit.MatchString(satir):
			bosalt()
			m := reMdCit.FindStringSubmatch(satir)
			cit := m[1]
			var govde []string
			for i++; i < len(satirlar); i++ {
				if d := strings.TrimSpace(satirlar[i]); strings.HasPrefix(d, cit) && strings.Trim(d, cit[:1]) == "" {
					break
				}
				govde = append(govde, satirlar[i])
			}
			out = append(out, arayuz.Kod(metinKirp(strings.Join(govde, "\n"), 60<<10)))
		case reMdBaslik.MatchString(satir):
			bosalt()
			m := reMdBaslik.FindStringSubmatch(satir)
			out = append(out, mdBaslik(len(m[1]), m[2]))
		case len(paragraf) > 0 && strings.Trim(duz, "=") == "" && !strings.HasPrefix(satir, "    "):
			out = append(out, mdBaslik(1, strings.Join(paragraf, " ")))
			paragraf = nil
		case len(paragraf) > 0 && strings.Trim(duz, "-") == "" && !strings.HasPrefix(satir, "    "):
			out = append(out, mdBaslik(2, strings.Join(paragraf, " ")))
			paragraf = nil
		case reMdCizgi.MatchString(satir):
			bosalt()
			out = append(out, arayuz.Ayrac())
		case strings.HasPrefix(duz, ">"):
			bosalt()
			var ic []string
			for ; i < len(satirlar); i++ {
				d := strings.TrimSpace(satirlar[i])
				if !strings.HasPrefix(d, ">") {
					i--
					break
				}
				ic = append(ic, strings.TrimPrefix(strings.TrimPrefix(d, ">"), " "))
			}
			// Alıntının paragrafları soluk ve çizgiyle gösterilir.
			var p []string
			for _, d := range append(ic, "") {
				if strings.TrimSpace(d) == "" {
					if len(p) > 0 {
						o := mdParagraf(p, s, "soluk")
						o.Parcalar = append([]arayuz.Parca{{Metin: "▎", Stil: "soluk"}}, o.Parcalar...)
						ekle(o)
						p = nil
					}
					continue
				}
				p = append(p, d)
			}
		case reMdListe.MatchString(satir) && (len(paragraf) == 0 || listeOgesiMi(satir)):
			bosalt()
			i = mdListe(satirlar, i, s, &out) - 1
		case len(paragraf) == 0 && strings.Contains(satir, "|") && i+1 < len(satirlar) && reMdTabloAyir.MatchString(satirlar[i+1]) &&
			len(mdHucreler(satir)) == len(mdHucreler(satirlar[i+1])):
			tablo++
			i = mdTablo(satirlar, i, s.kimlik+":tablo"+strconv.Itoa(tablo), &out) - 1
		case len(paragraf) == 0 && (strings.HasPrefix(satir, "    ") || strings.HasPrefix(satir, "\t")):
			var govde []string
			for ; i < len(satirlar); i++ {
				l := satirlar[i]
				if strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "    ") && !strings.HasPrefix(l, "\t") {
					break
				}
				govde = append(govde, strings.TrimPrefix(strings.TrimPrefix(l, "\t"), "    "))
			}
			i--
			for len(govde) > 0 && strings.TrimSpace(govde[len(govde)-1]) == "" {
				govde = govde[:len(govde)-1]
			}
			out = append(out, arayuz.Kod(metinKirp(strings.Join(govde, "\n"), 60<<10)))
		default:
			paragraf = append(paragraf, satir)
		}
	}
	bosalt()
	return out
}

// listeOgesiMi, bir paragrafın ortasındaki satırın yeni bir liste başlattığı
// durumlardır: CommonMark'taki gibi yalnızca "-", "*", "+" ya da "1." ile.
func listeOgesiMi(satir string) bool {
	m := reMdListe.FindStringSubmatch(satir)
	return m != nil && m[1] == "" && m[3] != "" && (len(m[2]) == 1 || m[2] == "1." || m[2] == "1)")
}

// mdBaslik, # sayısına göre bir başlıktır: masaüstünde iki başlık düzeyi
// vardır; daha küçükleri kalın metindir.
func mdBaslik(duzey int, metin string) arayuz.Oge {
	metin = strings.TrimSpace(mdDuzMetin(metin))
	switch {
	case duzey <= 2:
		return arayuz.Baslik(2, metin)
	case duzey == 3:
		return arayuz.Baslik(3, metin)
	}
	return arayuz.Zengin(arayuz.Parca{Metin: metin, Stil: "kalin"})
}

// mdParagraf, bir paragrafın satırlarını tek bir zengin metne çevirir.
func mdParagraf(satirlar []string, s mdSecenek, stil string) arayuz.Oge {
	ayrac := " "
	if s.satirSonu {
		ayrac = "\n"
	}
	for i, l := range satirlar {
		l = strings.TrimSpace(l)
		// Sonda iki boşluk ya da "\" zorunlu satır sonudur.
		if strings.HasSuffix(satirlar[i], "  ") || strings.HasSuffix(l, `\`) {
			l = strings.TrimSuffix(l, `\`) + "\n"
		}
		satirlar[i] = l
	}
	metin := strings.Join(satirlar, ayrac)
	metin = strings.ReplaceAll(metin, "\n"+ayrac, "\n")
	return arayuz.Zengin(mdSatirIci(metin, stil)...)
}

// mdListe, satirlar[i]'den başlayan listeyi öğelere çevirir ve listeden
// sonraki satırın sırasını döndürür. Girinti düzeyi işaretle gösterilir.
func mdListe(satirlar []string, i int, s mdSecenek, out *[]arayuz.Oge) int {
	type oge struct {
		duzey  int
		isaret string
		metin  []string
	}
	var ogeler []oge
	bosSatir := false
	for ; i < len(satirlar); i++ {
		satir := satirlar[i]
		if strings.TrimSpace(satir) == "" {
			bosSatir = true
			continue
		}
		if m := reMdListe.FindStringSubmatch(satir); m != nil && !reMdCizgi.MatchString(satir) {
			girinti := len(strings.ReplaceAll(m[1], "\t", "    "))
			isaret := m[2]
			if len(isaret) == 1 {
				isaret = []string{"•", "◦", "▪"}[min(girinti/2, 2)]
			}
			metin := m[3]
			if g := reMdGorev.FindStringSubmatch(metin); g != nil {
				isaret = "☐"
				if g[1] != " " {
					isaret = "☑"
				}
				metin = metin[len(g[0]):]
			}
			ogeler = append(ogeler, oge{duzey: min(girinti/2, 4), isaret: isaret, metin: []string{metin}})
			bosSatir = false
			continue
		}
		// Girintili satır önceki öğenin devamıdır; girintisiz satır boş
		// satırdan sonra gelirse liste biter (tembel devam: boş satırsız).
		if len(ogeler) == 0 || (bosSatir && !strings.HasPrefix(satir, "  ") && !strings.HasPrefix(satir, "\t")) ||
			reMdBaslik.MatchString(satir) || reMdCit.MatchString(satir) || strings.HasPrefix(strings.TrimSpace(satir), ">") {
			break
		}
		son := &ogeler[len(ogeler)-1]
		son.metin = append(son.metin, satir)
		bosSatir = false
	}
	for _, o := range ogeler {
		p := mdParagraf(o.metin, s, "")
		bas := strings.Repeat("\u00a0\u00a0\u00a0", o.duzey) + o.isaret
		p.Parcalar = append([]arayuz.Parca{{Metin: bas, Stil: "soluk"}}, p.Parcalar...)
		*out = append(*out, p)
	}
	return i
}

// mdTablo, satirlar[i]'deki (başlık satırı, ayraç satırı, gövde) GFM
// tablosunu bir tabloya çevirir ve tablodan sonraki satırın sırasını
// döndürür.
func mdTablo(satirlar []string, i int, kimlik string, out *[]arayuz.Oge) int {
	basliklar := mdHucreler(satirlar[i])
	hizalar := mdHucreler(satirlar[i+1])
	sutunlar := make([]arayuz.Sutun, len(basliklar))
	for j, b := range basliklar {
		sutunlar[j].Baslik = mdDuzMetin(b)
		if j < len(hizalar) {
			h := strings.TrimSpace(hizalar[j])
			switch {
			case strings.HasPrefix(h, ":") && strings.HasSuffix(h, ":"):
				sutunlar[j].Hizala = "orta"
			case strings.HasSuffix(h, ":"):
				sutunlar[j].Hizala = "son"
			}
		}
	}
	var satirlarOut []arayuz.TabloSatiri
	for i += 2; i < len(satirlar) && strings.TrimSpace(satirlar[i]) != "" && strings.Contains(satirlar[i], "|"); i++ {
		if len(satirlarOut) >= 500 {
			continue
		}
		hucreler := mdHucreler(satirlar[i])
		r := arayuz.TabloSatiri{ID: strconv.Itoa(len(satirlarOut))}
		for j := range sutunlar {
			h := ""
			if j < len(hucreler) {
				h = hucreler[j]
			}
			r.Hucreler = append(r.Hucreler, mdHucre(h))
		}
		satirlarOut = append(satirlarOut, r)
	}
	*out = append(*out, arayuz.Tablo(kimlik, sutunlar, satirlarOut))
	return i
}

// mdHucreler, bir tablo satırını hücrelerine böler ("\|" kaçırılmış ayraçtır).
func mdHucreler(satir string) []string {
	satir = strings.TrimSpace(satir)
	satir = strings.TrimPrefix(satir, "|")
	if strings.HasSuffix(satir, "|") && !strings.HasSuffix(satir, `\|`) {
		satir = satir[:len(satir)-1]
	}
	var hucreler []string
	var b strings.Builder
	for j := 0; j < len(satir); j++ {
		switch {
		case satir[j] == '\\' && j+1 < len(satir) && satir[j+1] == '|':
			b.WriteByte('|')
			j++
		case satir[j] == '|':
			hucreler = append(hucreler, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteByte(satir[j])
		}
	}
	return append(hucreler, strings.TrimSpace(b.String()))
}

// mdDuzMetin, satır içi biçimi atılmış metindir (başlıklar, tablo başlıkları).
func mdDuzMetin(s string) string {
	var b strings.Builder
	for _, p := range mdSatirIci(s, "") {
		b.WriteString(p.Metin)
	}
	return b.String()
}

// mdSatirIci, satır içi markdown'u biçimli parçalara çevirir; temel, biçimsiz
// metnin stilidir (alıntıda "soluk").
func mdSatirIci(metin, temel string) []arayuz.Parca {
	var parcalar []arayuz.Parca
	mdAyristir(metin, temel, &parcalar)
	return mdParcalariDuzenle(parcalar)
}

// mdHucre, bir tablo hücresinin parçalarıdır. Tablo hücresinde parçalar
// arasında ara olmadığından boşluklar olduğu gibi kalır; yalnızca aynı
// stildeki komşular birleşir.
func mdHucre(metin string) []arayuz.Parca {
	var parcalar, out []arayuz.Parca
	mdAyristir(metin, "", &parcalar)
	for _, x := range parcalar {
		if n := len(out); n > 0 && out[n-1].Stil == x.Stil {
			out[n-1].Metin += x.Metin
		} else if x.Metin != "" {
			out = append(out, x)
		}
	}
	if len(out) == 0 {
		return []arayuz.Parca{{Metin: ""}}
	}
	return out
}

// mdAyristir, metni stil ile parçalara ayırır (iç içe biçimler için özyinelemeli).
func mdAyristir(metin, stil string, out *[]arayuz.Parca) {
	var duz strings.Builder
	yaz := func() {
		if duz.Len() > 0 {
			*out = append(*out, arayuz.Parca{Metin: duz.String(), Stil: stil})
			duz.Reset()
		}
	}
	ic := func(stilIc string) string {
		if stil == "kod" || stilIc == "" {
			return stil
		}
		return stilIc
	}
	for i := 0; i < len(metin); {
		c := metin[i]
		switch {
		case c == '\\' && i+1 < len(metin) && strings.ContainsRune("\\`*_{}[]()#+-.!|~<>", rune(metin[i+1])):
			duz.WriteByte(metin[i+1])
			i += 2
			continue
		case c == '`':
			n := len(metin[i:]) - len(strings.TrimLeft(metin[i:], "`"))
			cit := metin[i : i+n]
			if j := strings.Index(metin[i+n:], cit); j >= 0 {
				yaz()
				kod := metin[i+n : i+n+j]
				if strings.HasPrefix(kod, " ") && strings.HasSuffix(kod, " ") && strings.TrimSpace(kod) != "" {
					kod = kod[1 : len(kod)-1]
				}
				*out = append(*out, arayuz.Parca{Metin: strings.ReplaceAll(kod, "\n", " "), Stil: "kod"})
				i += n + j + n
				continue
			}
			duz.WriteString(cit)
			i += n
			continue
		case c == '!' && strings.HasPrefix(metin[i:], "!["):
			if yazi, _, son, ok := mdBaglanti(metin, i+1); ok {
				yaz()
				mdAyristir("🖼 "+yazi, ic("soluk"), out)
				i = son
				continue
			}
		case c == '[':
			if yazi, adres, son, ok := mdBaglanti(metin, i); ok {
				yaz()
				mdAyristir(yazi, ic("vurgu"), out)
				if (strings.HasPrefix(adres, "http://") || strings.HasPrefix(adres, "https://")) && adres != yazi {
					// Baştaki boşluk: adres bağlantı yazısına katılmasın.
					*out = append(*out, arayuz.Parca{Metin: " (" + adres + ")", Stil: "soluk"})
				}
				i = son
				continue
			}
		case c == '<':
			if j := strings.IndexByte(metin[i:], '>'); j > 0 {
				if adres := metin[i+1 : i+j]; (strings.HasPrefix(adres, "http://") || strings.HasPrefix(adres, "https://")) && !strings.ContainsAny(adres, " <") {
					yaz()
					*out = append(*out, arayuz.Parca{Metin: adres, Stil: ic("vurgu")})
					i += j + 1
					continue
				}
			}
			// HTML etiketi atılır, içindeki metin kalır; <br> satır sonudur.
			if m := reMdEtiket.FindStringSubmatch(metin[i:]); m != nil {
				if strings.EqualFold(m[1], "br") {
					duz.WriteByte('\n')
				}
				i += len(m[0])
				continue
			}
		case c == '*' || c == '_' || c == '~':
			n := len(metin[i:]) - len(strings.TrimLeft(metin[i:], string(c)))
			if c == '~' && n != 2 {
				break
			}
			n = min(n, 2)
			cit := metin[i : i+n]
			if j := mdKapanis(metin, i+n, cit); j >= 0 {
				yaz()
				yeni := map[string]string{"**": "kalin", "__": "kalin", "~~": "soluk"}[cit]
				mdAyristir(metin[i+n:j], ic(yeni), out)
				i = j + n
				continue
			}
			duz.WriteString(cit)
			i += n
			continue
		}
		_, w := utf8.DecodeRuneInString(metin[i:])
		duz.WriteString(metin[i : i+w])
		i += w
	}
	yaz()
}

// mdBaglanti, metin[i]'deki "[yazı](adres)"yı çözer; son, bağlantıdan
// sonraki konumdur.
func mdBaglanti(metin string, i int) (yazi, adres string, son int, ok bool) {
	derinlik := 0
	for j := i; j < len(metin); j++ {
		switch metin[j] {
		case '\\':
			j++
		case '[':
			derinlik++
		case ']':
			derinlik--
			if derinlik == 0 {
				if j+1 >= len(metin) || metin[j+1] != '(' {
					return "", "", 0, false
				}
				k := strings.IndexByte(metin[j+2:], ')')
				if k < 0 {
					return "", "", 0, false
				}
				adres = strings.TrimSpace(metin[j+2 : j+2+k])
				if sp := strings.IndexAny(adres, " \t"); sp >= 0 {
					adres = adres[:sp] // "adres "başlık""
				}
				return metin[i+1 : j], strings.Trim(adres, "<>"), j + 3 + k, true
			}
		}
	}
	return "", "", 0, false
}

// mdKapanis, bas'tan sonra cit'in kapanışını arar. "_" ve "__" yalnızca
// sözcük sınırında açılıp kapanır (snake_case adlar eğik olmaz); açılışın
// ardından ve kapanıştan önce boşluk olmaz.
func mdKapanis(metin string, bas int, cit string) int {
	if bas >= len(metin) || metin[bas] == ' ' || metin[bas] == '\n' {
		return -1
	}
	altCizgi := cit[0] == '_'
	if altCizgi && bas-len(cit) > 0 {
		if r, _ := utf8.DecodeLastRuneInString(metin[:bas-len(cit)]); unicode.IsLetter(r) || unicode.IsDigit(r) {
			return -1
		}
	}
	for j := bas + 1; j+len(cit) <= len(metin); j++ {
		if metin[j] == '`' {
			// Kod içindeki işaretler kapatmaz.
			if k := strings.IndexByte(metin[j+1:], '`'); k >= 0 {
				j += k + 1
				continue
			}
		}
		if !strings.HasPrefix(metin[j:], cit) || metin[j-1] == ' ' || metin[j-1] == '\n' {
			continue
		}
		// "**" ararken tek "*" ile, "*" ararken "**" ile karışmasın.
		if len(cit) == 1 && j+1 < len(metin) && metin[j+1] == cit[0] {
			j++
			continue
		}
		if altCizgi && j+len(cit) < len(metin) {
			if r, _ := utf8.DecodeRuneInString(metin[j+len(cit):]); unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue
			}
		}
		return j
	}
	return -1
}

// mdParcalariDuzenle, aynı stildeki komşu parçaları birleştirir ve parça
// sınırlarını masaüstüne göre düzenler: sınırdaki boşluk kırpılır (parçalar
// arasında zaten ara vardır); boşluksuz sınırda biçimsiz taraftaki bitişik
// sözcük parçası (ör. noktalama) biçimli parçaya katılır.
func mdParcalariDuzenle(p []arayuz.Parca) []arayuz.Parca {
	var out []arayuz.Parca
	for _, x := range p {
		if x.Metin == "" {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Stil == x.Stil {
			out[n-1].Metin += x.Metin
			continue
		}
		out = append(out, x)
	}
	for i := 1; i < len(out); i++ {
		a, b := &out[i-1], &out[i]
		if a.Metin == "" || b.Metin == "" {
			// Kırpılınca boşalan parça yalnızca boşluktu: sınırda ara zaten var.
			continue
		}
		aBosluk, bBosluk := strings.HasSuffix(a.Metin, " "), strings.HasPrefix(b.Metin, " ")
		switch {
		case aBosluk || bBosluk:
			a.Metin = strings.TrimRight(a.Metin, " ")
			b.Metin = strings.TrimLeft(b.Metin, " ")
		case strings.HasSuffix(a.Metin, "\n") || strings.HasPrefix(b.Metin, "\n"):
		case b.Stil == "" || b.Stil == "soluk" && a.Stil != "soluk":
			// "`kod`," → "kod," : virgül biçimli parçaya katılır.
			k := strings.IndexAny(b.Metin, " \n")
			if k < 0 {
				k = len(b.Metin)
			}
			a.Metin += b.Metin[:k]
			b.Metin = strings.TrimLeft(b.Metin[k:], " ")
		default:
			// "(`kod`" → "(kod" : açılış biçimli parçaya katılır.
			k := strings.LastIndexAny(a.Metin, " \n") + 1
			b.Metin = a.Metin[k:] + b.Metin
			a.Metin = strings.TrimRight(a.Metin[:k], " ")
		}
	}
	sonuc := out[:0]
	for _, x := range out {
		if strings.TrimSpace(x.Metin) != "" {
			sonuc = append(sonuc, x)
		}
	}
	if len(sonuc) == 0 {
		return []arayuz.Parca{{Metin: ""}}
	}
	return sonuc
}
