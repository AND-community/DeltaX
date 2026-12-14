package eklenti

import (
	"strconv"
	"strings"
	"testing"

	"github.com/lucian95511/and/arayuz"
)

// mdOzet, öğeleri karşılaştırılabilir kısa satırlara çevirir: B2/B3 başlık,
// M metin ([stil:parça]…), K kod, T tablo, — ayraç.
func mdOzet(ogeler []arayuz.Oge) []string {
	var out []string
	parcalar := func(p []arayuz.Parca) string {
		var b strings.Builder
		for _, x := range p {
			b.WriteString("[")
			if x.Stil != "" {
				b.WriteString(x.Stil + ":")
			}
			b.WriteString(x.Metin + "]")
		}
		return b.String()
	}
	for _, o := range ogeler {
		switch o.Tur {
		case arayuz.TurBaslik:
			out = append(out, "B"+strconv.Itoa(o.Duzey)+" "+o.Metin)
		case arayuz.TurMetin:
			if len(o.Parcalar) == 0 {
				out = append(out, "M "+o.Metin)
			} else {
				out = append(out, "M "+parcalar(o.Parcalar))
			}
		case arayuz.TurKod:
			out = append(out, "K "+o.Metin)
		case arayuz.TurAyrac:
			out = append(out, "—")
		case arayuz.TurTablo:
			var s []string
			for _, c := range o.Sutunlar {
				s = append(s, c.Baslik+"/"+c.Hizala)
			}
			satir := "T " + strings.Join(s, ",")
			for _, r := range o.Satirlar {
				var h []string
				for _, c := range r.Hucreler {
					h = append(h, parcalar(c))
				}
				satir += " | " + strings.Join(h, ",")
			}
			out = append(out, satir)
		default:
			out = append(out, o.Tur)
		}
	}
	return out
}

func TestMarkdown_Bloklar(t *testing.T) {
	girdi := strings.Join([]string{
		"# Proje başlığı #",
		"Bu **önemli** bir `deltax durum`, komutudur;",
		"ikinci satır *eğik* ve ~~eski~~.",
		"",
		"Alt başlık",
		"----------",
		"### Üçüncü",
		"#### Dördüncü",
		"",
		"- bir",
		"- [x] iki",
		"  devamı",
		"  1. alt",
		"* [ ] üç",
		"",
		"```go",
		"func main() {",
		"\treturn",
		"}",
		"```",
		"",
		"| Ad | Sayı | Not |",
		"|:---|----:|:---:|",
		"| a \\| b | 1 | **k** |",
		"| c |",
		"| ~~eski~~ yeni, `kod` | | |",
		"",
		"> alıntı **kalın**",
		"> sürer",
		"",
		"***",
		"<p align=\"center\"><img src=\"x.png\"></p>",
		"",
		"[Site](https://example.com \"başlık\") ve [yerel](docs/a.md), ![logo](logo.png) <https://and.dev>",
		"",
		"snake_case_adi ve 5 * 3 = 15, `<br>` etiketi<br>yeni satır",
		"",
		"    girintili kod",
		"    ikinci",
	}, "\n")
	got := mdOzet(mdOgeleri(girdi, mdSecenek{kimlik: "md"}))
	beklenen := []string{
		"B2 Proje başlığı",
		"M [Bu][kalin:önemli][bir][kod:deltax durum,][komutudur; ikinci satır eğik ve][soluk:eski.]",
		"B2 Alt başlık",
		"B3 Üçüncü",
		"M [kalin:Dördüncü]",
		"M [soluk:•][bir]",
		"M [soluk:☑][iki devamı]",
		"M [soluk:\u00a0\u00a0\u00a01.][alt]",
		"M [soluk:☐][üç]",
		"K func main() {\n\treturn\n}",
		"T Ad/,Sayı/son,Not/orta | [a | b],[1],[kalin:k] | [c],[],[] | [soluk:eski][ yeni, ][kod:kod],[],[]",
		"M [soluk:▎][soluk:alıntı][kalin:kalın][soluk:sürer]",
		"—",
		"M [vurgu:Site][soluk:(https://example.com)][ve][vurgu:yerel,][soluk:🖼 logo][vurgu:https://and.dev]",
		"M [snake_case_adi ve 5 * 3 = 15,][kod:<br>][etiketi\nyeni satır]",
		"K girintili kod\nikinci",
	}
	if strings.Join(got, "\n") != strings.Join(beklenen, "\n") {
		t.Errorf("çıktı:\n%s\n\nbeklenen:\n%s", strings.Join(got, "\n"), strings.Join(beklenen, "\n"))
	}
}

// TestMarkdown_SatirSonu: yorumlarda paragraf içindeki satır sonları korunur;
// blok sınırı aşılınca kesilir.
func TestMarkdown_SatirSonu(t *testing.T) {
	got := mdOzet(mdOgeleri("bir\niki\n\nüç", mdSecenek{satirSonu: true}))
	if strings.Join(got, "|") != "M [bir\niki]|M [üç]" {
		t.Errorf("satır sonu: %q", got)
	}
	uzun := strings.Repeat("paragraf\n\n", 50)
	if got := mdOgeleri(uzun, mdSecenek{enCok: 10}); len(got) != 11 || got[10].Metin == "" {
		t.Errorf("sınır: %d öğe", len(got))
	}
	if got := mdOgeleri("", mdSecenek{}); len(got) != 0 {
		t.Errorf("boş metin: %v", mdOzet(got))
	}
}
