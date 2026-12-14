package eklenti

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lucian95511/and/arayuz/arayuztest"
)

// TestDuzenlemeyeHazirla: yerleşik düzenleyicinin gösterimi dosyaya birebir
// geri döner; birebir korunamayacak dosyalar açılmaz.
func TestDuzenlemeyeHazirla(t *testing.T) {
	gidisDonus := []string{
		"",
		"tek satır",
		"func f() {\n\treturn\n}\n",
		"func f() {\r\n\treturn\r\n}\r\n",
		string(rune(0xFEFF)) + "BOM'lu, ğüşiöç\n\t\tiki sekme\n",
		"son satır sonsuz\r\nikinci",
	}
	for _, terminal := range []bool{true, false} {
		for _, icerik := range gidisDonus {
			metin, b, err := duzenlemeyeHazirla(icerik, terminal)
			if err != nil {
				t.Errorf("terminal=%v %q açılmadı: %v", terminal, icerik, err)
				continue
			}
			if strings.Contains(metin, "\r") || (terminal && strings.Contains(metin, "\t")) {
				t.Errorf("terminal=%v %q gösterimi: %q", terminal, icerik, metin)
			}
			if geri := b.geriCevir(metin); geri != icerik {
				t.Errorf("terminal=%v %q geri döndü: %q", terminal, icerik, geri)
			}
		}
	}
	// Düzenlenen metne eklenen satırlar dosyanın satır sonunu alır.
	metin, b, _ := duzenlemeyeHazirla("a\r\nb\r\n", true)
	if geri := b.geriCevir(metin + string(sekmeIsareti) + "c\n"); geri != "a\r\nb\r\n\tc\r\n" {
		t.Errorf("eklenen satır: %q", geri)
	}

	reddedilir := []struct {
		icerik   string
		terminal bool
		neden    string
	}{
		{"PNG\x00\x01\x02", true, "denetim"},
		{"geçersiz \xff bayt", false, "UTF-8"},
		{"a\r\nb\n", true, "satır sonları"},
		{"a\rb", false, "satır sonları"},
		{"renk \x1b[31m", false, "denetim"},
		{"ok " + string(sekmeIsareti), true, "işaret"},
		{"sağdan sola " + string(rune(0x200F)) + " işaret", false, "denetim"},
		{strings.Repeat("x\n", terminalSatirSiniri+1), true, "satır açar"},
	}
	for _, v := range reddedilir {
		if _, _, err := duzenlemeyeHazirla(v.icerik, v.terminal); err == nil || !strings.Contains(err.Error(), v.neden) {
			t.Errorf("terminal=%v %.20q reddedilmeli (%s): %v", v.terminal, v.icerik, v.neden, err)
		}
	}
	// Masaüstü yön işaretlerini atar ama terminal tutar; masaüstünde satır
	// sınırı yoktur.
	if _, _, err := duzenlemeyeHazirla("sağdan sola "+string(rune(0x200F))+" işaret", true); err != nil {
		t.Errorf("terminalde yön işareti açılmalı: %v", err)
	}
	if _, _, err := duzenlemeyeHazirla(string(sekmeIsareti), false); err != nil {
		t.Errorf("masaüstünde %c açılmalı: %v", sekmeIsareti, err)
	}
	if _, _, err := duzenlemeyeHazirla(strings.Repeat("x\n", terminalSatirSiniri+1), false); err != nil {
		t.Errorf("masaüstünde uzun dosya açılmalı: %v", err)
	}
}

// dosyayiTerminaldeAc, dosya listesinde ad'ı seçip enter'a basar.
func dosyayiTerminaldeAc(t *testing.T, m model, ad string) model {
	t.Helper()
	m = bas(t, m, "f")
	i := slices.Index(m.dosyaListesi, ad)
	if m.ekran != ekDosyaListesi || i < 0 {
		t.Fatalf("dosya listesi: %v %v", m.ekran, m.dosyaListesi)
	}
	for range len(m.dosyaListesi) {
		m = bas(t, m, "up")
	}
	for range i {
		m = bas(t, m, "down")
	}
	return bas(t, m, "enter")
}

func tusGonder(t *testing.T, m model, msg tea.KeyMsg) model {
	t.Helper()
	mm, cmd := m.Update(msg)
	return isle(t, mm.(model), cmd)
}

// TestTerminalDuzenleyici_DosyayiKorur: terminal düzenleyicisi sekmeleri ve
// CRLF satır sonlarını korur, 99 satırdan uzun dosyada yeni satır açar, sekme
// tuşu ve yapıştırılan sekmeler sekme olarak kaydedilir; ikili dosya açılmaz.
func TestTerminalDuzenleyici_DosyayiKorur(t *testing.T) {
	m, _, _ := ornekProje(t, 110, 30)
	calisma := m.calismaDir()
	ozgun := strings.Repeat("func f() {\r\n\treturn\r\n}\r\n", 50) // 150 satır, CRLF, sekmeli
	yazDosya(t, calisma, "kod.go", ozgun)
	yazDosya(t, calisma, "resim.png", "\x89PNG\r\n\x1a\n\x00\x00")

	m = dosyayiTerminaldeAc(t, m, "kod.go")
	if m.ekran != ekDosyaDuzenle {
		t.Fatalf("düzenleyici açılmadı: %v %q", m.ekran, m.notice)
	}
	if v := m.dosyaDuzenleTA.Value(); strings.Contains(v, "    return") || !strings.Contains(v, string(sekmeIsareti)+"return") {
		t.Fatalf("sekmeler gösterilmiyor: %.60q", v)
	}
	// İmleç sonda: yeni satır (150 satırdan sonra), sekme tuşu, yapıştırma.
	m = bas(t, m, "enter")
	m = tusGonder(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = bas(t, m, "x")
	m = tusGonder(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("\ty\r\nz"), Paste: true})
	m = tusGonder(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.isErr {
		t.Fatalf("kaydedilemedi: %q", m.notice)
	}
	b, err := os.ReadFile(filepath.Join(calisma, "kod.go"))
	if err != nil {
		t.Fatal(err)
	}
	if beklenen := ozgun + "\r\n\tx\ty\r\nz"; string(b) != beklenen {
		t.Errorf("kaydedilen dosya farklı:\nson: %q\nbeklenen son: %q", string(b)[max(0, len(b)-30):], beklenen[len(beklenen)-30:])
	}

	m = bas(t, m, "esc")
	m = bas(t, m, "esc")
	m = dosyayiTerminaldeAc(t, m, "resim.png")
	if m.ekran == ekDosyaDuzenle || !m.isErr || !strings.Contains(m.notice, "güvenle açılamaz") {
		t.Errorf("ikili dosya açılmamalı: %v %q", m.ekran, m.notice)
	}
}

// TestArayuz_DuzenleyiciSatirSonu: masaüstü düzenleyicisi CRLF dosyayı CRLF
// kaydeder (tarayıcı ve AND "\r"yi atar); ikili dosyayı açmaz.
func TestArayuz_DuzenleyiciSatirSonu(t *testing.T) {
	s := arayuzSurucusu(t)
	dir := projeKur(t, s)
	dosyaYaz(t, dir, "win.txt", "bir\r\niki\r\n")
	dosyaYaz(t, dir, "veri.bin", "\x00\x01\x02\xff")
	s.Yurut(s.SekmeSec("projeSekmeleri", "dosyalar"), 6)
	s.Yurut(s.Ac("dosyalar", "win.txt"), 6)
	d, ok := arayuztest.Bul(s.Ekran(), "icerik")
	if !ok || d.Deger != "bir\niki\n" {
		t.Fatalf("düzenleyici: %v %q", ok, d.Deger)
	}
	s.Yurut(s.FormGonder("duzenleyici", map[string]string{"icerik": "bir\niki\nüç\n"}), 6)
	if b := dosyaIcerigiBekle(filepath.Join(dir, "win.txt"), "bir\r\niki\r\nüç\r\n"); b != "bir\r\niki\r\nüç\r\n" {
		t.Errorf("kaydedilen: %q", b)
	}
	s.Tikla("duzenleyiciKapat")
	s.Yurut(s.Ac("dosyalar", "veri.bin"), 6)
	if _, ok := arayuztest.Bul(s.Ekran(), "duzenleyici"); ok {
		t.Fatal("ikili dosya düzenleyicide açıldı")
	}
	if !ekrandaVar(s.Ekran(), "güvenle açılamaz") {
		t.Errorf("ileti yok: %v", arayuztest.Metinler(s.Ekran()))
	}
	arayuztest.Denetle(t, s.Ekran())
}
