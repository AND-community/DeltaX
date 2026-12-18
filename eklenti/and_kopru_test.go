package eklenti

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func gitCalisiyorMu(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git bulunamadı; köprü testi atlanıyor")
	}
	return bin
}

// gitRemoteAndOrtami, git-remote-and'i geçici bir klasöre derler ve git'in onu
// bulup dataDir'deki DeltaX deposunu kullanması için gereken ortamı döndürür.
func gitRemoteAndOrtami(t *testing.T, dataDir string) []string {
	t.Helper()
	binDir := t.TempDir()
	hedefAd := gitRemoteAndAdi
	if runtime.GOOS == "windows" {
		hedefAd += ".exe"
	}
	// Program kökteki main paketidir (bu klasörün bir üstü).
	buildCmd := exec.Command("go", "build", "-o", filepath.Join(binDir, hedefAd), "..")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("git-remote-and derlenemedi: %v\n%s", err, string(out))
	}
	return []string{
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"AND_DATA_DIR=" + dataDir,
		"GIT_CONFIG_GLOBAL=",
		"GIT_CONFIG_SYSTEM=",
	}
}

// gitAndKlonla, projeyi and:// adresinden klonlar ve kimliği ayarlar.
func gitAndKlonla(t *testing.T, dataDir string, p Proje, ortam []string) string {
	t.Helper()
	g, err := grupOku(dataDir, p.GrupID)
	if err != nil {
		t.Fatal(err)
	}
	klonDir := filepath.Join(t.TempDir(), "klon")
	cloneCmd := exec.Command("git", "clone", andProjeURL(g, p), klonDir)
	cloneCmd.Env = append(os.Environ(), ortam...)
	if out, err := cloneCmd.CombinedOutput(); err != nil {
		t.Fatalf("git clone: %v\n%s", err, string(out))
	}
	gitKomutu(t, klonDir, ortam, "config", "user.name", "Git Uye")
	gitKomutu(t, klonDir, ortam, "config", "user.email", "gituye@example.com")
	gitKomutu(t, klonDir, ortam, "config", "pull.rebase", "false")
	return klonDir
}

// gitDene, hata verebilecek bir git komutunu çalıştırır; çıktıyı ve hatayı döndürür.
func gitDene(dir string, extraEnv []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func gitKomutu(t *testing.T, dir string, extraEnv []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s (%s): %v\n%s", strings.Join(args, " "), dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestAndKopru_GuvenlikYolVeDalTemizleme(t *testing.T) {
	if got, ok := gitYoluTemizle(`"klasor/dosya \"1\".txt"`); !ok || got != `klasor/dosya "1".txt` {
		t.Fatalf("tırnaklı yol çözülmedi: got=%q ok=%v", got, ok)
	}
	for _, kotu := range []string{"../gizli", "a/../../x", "/etc/passwd", `C:\windows\win.ini`, ".git", ".git/config", "a/.git/hooks"} {
		if got, ok := gitYoluTemizle(kotu); ok {
			t.Errorf("güvensiz yol %q reddedilmeliydi (%q döndü)", kotu, got)
		}
	}
	if d, ok := gitDalAdiTemizle("refs/heads/feature/ui"); !ok || d != "feature-ui" {
		t.Fatalf("dal adı = %q ok=%v", d, ok)
	}
	if et, ok := gitEtiketAdiTemizle("refs/tags/v1.0/rc1"); !ok || et != "v1.0-rc1" {
		t.Fatalf("etiket adı = %q ok=%v", et, ok)
	}
}

func TestAndKopru_IceVeDisaAktar(t *testing.T) {
	gitCalisiyorMu(t)
	dataDir, _, p := cliKur(t)

	// Zengin geçmişli bir Git deposu kur (çoklu commit, alt klasör, silme, dal, merge, etiket).
	srcGit := filepath.Join(t.TempDir(), "kaynak-git")
	if err := os.MkdirAll(srcGit, 0o755); err != nil {
		t.Fatal(err)
	}
	gitKomutu(t, srcGit, nil, "init", "-b", "main")
	gitKomutu(t, srcGit, nil, "config", "user.name", "Ali Geliştirici")
	gitKomutu(t, srcGit, nil, "config", "user.email", "ali@example.com")

	yazDosya(t, srcGit, "README.md", "# Merhaba DeltaX\n")
	yazDosya(t, srcGit, "src/app.txt", "v1\n")
	yazDosya(t, srcGit, "silinecek.txt", "gecici\n")
	gitKomutu(t, srcGit, nil, "add", ".")
	gitKomutu(t, srcGit, nil, "commit", "-m", "ilk commit")

	gitKomutu(t, srcGit, nil, "checkout", "-b", "ozellik/arayuz")
	yazDosya(t, srcGit, "src/ui.txt", "yeni buton\n")
	gitKomutu(t, srcGit, nil, "add", ".")
	gitKomutu(t, srcGit, nil, "commit", "-m", "arayuz eklendi")

	gitKomutu(t, srcGit, nil, "checkout", "main")
	_ = os.Remove(filepath.Join(srcGit, "silinecek.txt"))
	yazDosya(t, srcGit, "src/app.txt", "v2\n")
	gitKomutu(t, srcGit, nil, "add", "-A")
	gitKomutu(t, srcGit, nil, "commit", "-m", "v2 guncellemesi")

	gitKomutu(t, srcGit, nil, "merge", "--no-ff", "ozellik/arayuz", "-m", "arayuz birlestirildi")
	gitKomutu(t, srcGit, nil, "tag", "-a", "v1.0.0", "-m", "Ilk surum")

	ozet, err := andIceAktar(dataDir, p.ID, srcGit)
	if err != nil {
		t.Fatalf("andIceAktar: %v", err)
	}
	if ozet.KayitSayisi != 4 || ozet.EtiketSayisi != 1 || ozet.AktifDal != "main" {
		t.Fatalf("beklenmeyen aktarım özeti: %+v", ozet)
	}

	guncel, err := projeOku(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if guncel.Dallar["main"] == "" || guncel.Dallar["ozellik-arayuz"] == "" {
		t.Fatalf("dallar eksik: %+v", guncel.Dallar)
	}
	if guncel.Etiketler["v1.0.0"].Kayit != guncel.Dallar["main"] {
		t.Fatalf("etiket hedefi yanlış: %+v", guncel.Etiketler)
	}
	// Çalışma dizini de main ucuna göre güncellenmiş olmalı.
	if veri, err := os.ReadFile(filepath.Join(guncel.calismaDizini(dataDir), "src", "ui.txt")); err != nil || string(veri) != "yeni buton\n" {
		t.Fatalf("çalışma dizini güncellenmedi: veri=%q err=%v", string(veri), err)
	}
	if _, err := os.Stat(filepath.Join(guncel.calismaDizini(dataDir), "silinecek.txt")); !os.IsNotExist(err) {
		t.Fatal("silinen dosya çalışma dizininden kaldırılmalıydı")
	}

	// Şimdi DeltaX'ten yeni bir Git deposuna dışa aktar (export-and).
	outGit := filepath.Join(t.TempDir(), "disa-git")
	disaOzet, err := andDisaAktar(dataDir, p.ID, outGit, false)
	if err != nil {
		t.Fatalf("andDisaAktar: %v", err)
	}
	if disaOzet.KayitSayisi != 4 || disaOzet.EtiketSayisi != 1 {
		t.Fatalf("beklenmeyen dışa aktarım özeti: %+v", disaOzet)
	}
	dallari := gitKomutu(t, outGit, nil, "branch", "--format=%(refname:short)")
	if !strings.Contains(dallari, "main") || !strings.Contains(dallari, "ozellik-arayuz") {
		t.Fatalf("dışa aktarılan dallar eksik: %q", dallari)
	}
	etiketleri := gitKomutu(t, outGit, nil, "tag")
	if !strings.Contains(etiketleri, "v1.0.0") {
		t.Fatalf("dışa aktarılan etiket eksik: %q", etiketleri)
	}
	gunluk := gitKomutu(t, outGit, nil, "log", "--oneline", "--all")
	if !strings.Contains(gunluk, "ilk commit") || !strings.Contains(gunluk, "arayuz birlestirildi") {
		t.Fatalf("dışa aktarılan log eksik:\n%s", gunluk)
	}
	if veri, err := os.ReadFile(filepath.Join(outGit, "src", "app.txt")); err != nil || strings.ReplaceAll(string(veri), "\r\n", "\n") != "v2\n" {
		t.Fatalf("dışa aktarılan çalışma dosyası yanlış: veri=%q err=%v", string(veri), err)
	}
}

func TestAndKopru_GitRemoteAndUctanUca(t *testing.T) {
	gitCalisiyorMu(t)
	dataDir, klasor, p := cliKur(t)

	yazDosya(t, klasor, "ana.txt", "baslangic\n")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "ilk deltax kaydi"); err != nil {
		t.Fatal(err)
	}

	// git-remote-and çalıştırılabilirini geçici bin dizinine derle.
	ortam := gitRemoteAndOrtami(t, dataDir)

	g, err := grupOku(dataDir, p.GrupID)
	if err != nil {
		t.Fatal(err)
	}
	andURL := andProjeURL(g, p)

	// 1. git clone and://<grup>/<proje>
	klonDir := filepath.Join(t.TempDir(), "klon")
	cloneCmd := exec.Command("git", "clone", andURL, klonDir)
	cloneCmd.Env = append(os.Environ(), ortam...)
	if cloneOut, err := cloneCmd.CombinedOutput(); err != nil {
		t.Fatalf("git clone %s: %v\n%s", andURL, err, string(cloneOut))
	}
	if veri, err := os.ReadFile(filepath.Join(klonDir, "ana.txt")); err != nil || string(veri) != "baslangic\n" {
		t.Fatalf("klonlanan dosya hatalı: %q (%v)", string(veri), err)
	}

	// 2. Git tarafında yeni kayıt ve yeni dal oluşturup and:// üzerine git push yap.
	gitKomutu(t, klonDir, ortam, "config", "user.name", "Git Uye")
	gitKomutu(t, klonDir, ortam, "config", "user.email", "gituye@example.com")
	yazDosya(t, klonDir, "ana.txt", "git uzerinden guncellendi\n")
	yazDosya(t, klonDir, "ek.txt", "yeni dosya\n")
	gitKomutu(t, klonDir, ortam, "add", ".")
	gitKomutu(t, klonDir, ortam, "commit", "-m", "git tarafi guncelleme")
	gitKomutu(t, klonDir, ortam, "push", "origin", "HEAD:ana")

	gitKomutu(t, klonDir, ortam, "checkout", "-b", "deney")
	yazDosya(t, klonDir, "deney.txt", "deneysel\n")
	gitKomutu(t, klonDir, ortam, "add", ".")
	gitKomutu(t, klonDir, ortam, "commit", "-m", "deney dali")
	gitKomutu(t, klonDir, ortam, "push", "origin", "deney")

	// DeltaX projesi yeni commit ve deney dalını önceki ebeveyn üzerinde almış olmalı.
	sonP, err := projeOku(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sonP.Dallar["ana"] == "" || sonP.Dallar["deney"] == "" {
		t.Fatalf("push sonrası dallar eksik: %+v", sonP.Dallar)
	}
	cAna, err := commitOku(dataDir, p.ID, sonP.Dallar["ana"])
	if err != nil || cAna.Mesaj != "git tarafi guncelleme" || len(cAna.Ebeveynler) != 1 {
		t.Fatalf("push sonrası ana ucu geçersiz: %+v err=%v", cAna, err)
	}
	// Artımlı push yeni kök oluşturmamalı: ebeveyn ilk DeltaX kaydı olmalı.
	ebCommit, err := commitOku(dataDir, p.ID, cAna.Ebeveynler[0])
	if err != nil || ebCommit.Mesaj != "ilk deltax kaydi" {
		t.Fatalf("ebeveyn zinciri koptu: %+v err=%v", ebCommit, err)
	}

	// 3. DeltaX tarafında yeni bir kayıt oluştur ve Git deposunda git pull ile çek.
	gitKomutu(t, klonDir, ortam, "checkout", "ana")
	yazDosya(t, klasor, "deltax_yenilik.txt", "deltax tarafindan\n")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "deltax uzerinden ekleme"); err != nil {
		t.Fatal(err)
	}
	gitKomutu(t, klonDir, ortam, "pull", "origin", "ana")
	if veri, err := os.ReadFile(filepath.Join(klonDir, "deltax_yenilik.txt")); err != nil || strings.ReplaceAll(string(veri), "\r\n", "\n") != "deltax tarafindan\n" {
		t.Fatalf("git pull DeltaX kaydını alamadı: %q (%v)", string(veri), err)
	}

	// 4. CLI üzerinden and-remote adres çıktısı doğrulanır.
	urlOut := cliTamam(t, dataDir, klasor, "and-remote")
	icerir(t, urlOut, andSemasi)
}

// Git tarafı DeltaX'teki yeni kayıtları çekmeden push ederse dal ezilmemeli;
// çekip birleştirince push kabul edilmeli; --force ise bilerek geri sarabilmeli.
func TestAndKopru_IleriSarilmayanPushReddedilir(t *testing.T) {
	gitCalisiyorMu(t)
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "ana.txt", "baslangic\n")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "ilk deltax kaydi"); err != nil {
		t.Fatal(err)
	}
	ortam := gitRemoteAndOrtami(t, dataDir)
	klonDir := gitAndKlonla(t, dataDir, p, ortam)

	// DeltaX'te Git'in bilmediği bir kayıt.
	yazDosya(t, klasor, "deltax.txt", "deltax\n")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "deltax yenisi"); err != nil {
		t.Fatal(err)
	}
	dxUc := projeUcu(t, dataDir, p.ID, "ana")

	// Git'te çekmeden yapılan farklı bir kayıt: push reddedilmeli, dal değişmemeli.
	yazDosya(t, klonDir, "git.txt", "git\n")
	gitKomutu(t, klonDir, ortam, "add", ".")
	gitKomutu(t, klonDir, ortam, "commit", "-m", "git yenisi")
	out, err := gitDene(klonDir, ortam, "push", "origin", "HEAD:ana")
	if err == nil {
		t.Fatalf("ileri sarılamayan push kabul edildi:\n%s", out)
	}
	if !strings.Contains(out, "rejected") || !strings.Contains(out, "fetch first") {
		t.Fatalf("push reddi açıklanmadı:\n%s", out)
	}
	if uc := projeUcu(t, dataDir, p.ID, "ana"); uc != dxUc {
		t.Fatalf("reddedilen push dalı değiştirdi: %s → %s", dxUc, uc)
	}

	// Çek, birleştir, yeniden push et: kabul edilir ve iki taraf da dalda kalır.
	gitKomutu(t, klonDir, ortam, "pull", "--no-edit", "origin", "ana")
	gitKomutu(t, klonDir, ortam, "push", "origin", "HEAD:ana")
	birlesik := projeUcu(t, dataDir, p.ID, "ana")
	atalar := atalariTopla(dataDir, p.ID, birlesik)
	if !atalar[dxUc] {
		t.Fatal("birleştirilmiş push DeltaX kaydını içermiyor")
	}
	c, err := commitOku(dataDir, p.ID, birlesik)
	if err != nil || len(c.Ebeveynler) != 2 {
		t.Fatalf("birleştirme kaydı bekleniyordu: %+v err=%v", c, err)
	}

	// --force: bilerek geri sarma kabul edilir.
	gitKomutu(t, klonDir, ortam, "reset", "--hard", "HEAD~1")
	if out, err := gitDene(klonDir, ortam, "push", "origin", "HEAD:ana"); err == nil {
		t.Fatalf("geri saran push --force olmadan kabul edildi:\n%s", out)
	} else if !strings.Contains(out, "non-fast-forward") {
		t.Fatalf("geri saran push için non-fast-forward bekleniyordu:\n%s", out)
	}
	gitKomutu(t, klonDir, ortam, "push", "--force", "origin", "HEAD:ana")
	geri := projeUcu(t, dataDir, p.ID, "ana")
	if geri == birlesik || atalariTopla(dataDir, p.ID, geri)[dxUc] {
		t.Fatalf("--force push dalı geri sarmadı: %s", geri)
	}
}

// İçe aktarma, projede başka geçmişi olan bir dalın üzerine yazmamalı ve
// yarıda kalınca hiçbir dalı değiştirmemeli.
func TestAndKopru_IceAktarFarkliGecmisiEzmez(t *testing.T) {
	gitCalisiyorMu(t)
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "ana.txt", "deltax\n")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "deltax kaydi"); err != nil {
		t.Fatal(err)
	}
	once, err := projeOku(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}

	srcGit := filepath.Join(t.TempDir(), "kaynak-git")
	if err := os.MkdirAll(srcGit, 0o755); err != nil {
		t.Fatal(err)
	}
	gitKomutu(t, srcGit, nil, "init", "-b", "ana")
	gitKomutu(t, srcGit, nil, "config", "user.name", "Ali")
	gitKomutu(t, srcGit, nil, "config", "user.email", "ali@example.com")
	yazDosya(t, srcGit, "git.txt", "git\n")
	gitKomutu(t, srcGit, nil, "add", ".")
	gitKomutu(t, srcGit, nil, "commit", "-m", "git kaydi")
	gitKomutu(t, srcGit, nil, "branch", "yan")

	_, err = andIceAktar(dataDir, p.ID, srcGit)
	if err == nil || !strings.Contains(err.Error(), "ana") {
		t.Fatalf("çakışan dal için hata bekleniyordu: %v", err)
	}
	sonra, err := projeOku(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sonra.Dallar["ana"] != once.Dallar["ana"] || sonra.Dallar["yan"] != "" || sonra.AktifDal != once.AktifDal {
		t.Fatalf("yarıda kalan içe aktarma projeyi değiştirdi: önce=%+v sonra=%+v", once.Dallar, sonra.Dallar)
	}
}

func projeUcu(t *testing.T, dataDir, projeID, dal string) string {
	t.Helper()
	p, err := projeOku(dataDir, projeID)
	if err != nil {
		t.Fatal(err)
	}
	return p.Dallar[dal]
}

// Grubun imza kuralı git push'ta da uygulanır; reddedilen push'tan sonra
// (kural kapatılınca) aynı kayıtlar yeniden gönderilebilmeli.
func TestAndKopru_ImzaKuraliPushtaUygulanir(t *testing.T) {
	gitCalisiyorMu(t)
	dataDir, klasor, p := cliKur(t)
	yazDosya(t, klasor, "ana.txt", "baslangic\n")
	if _, err := kayitOlustur(dataDir, p.ID, "ayşe", "ilk deltax kaydi"); err != nil {
		t.Fatal(err)
	}
	ortam := gitRemoteAndOrtami(t, dataDir)
	klonDir := gitAndKlonla(t, dataDir, p, ortam)
	ilkUc := projeUcu(t, dataDir, p.ID, "ana")

	g, err := grupOku(dataDir, p.GrupID)
	if err != nil {
		t.Fatal(err)
	}
	g.ImzaZorunlu = true
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}

	yazDosya(t, klonDir, "git.txt", "git\n")
	gitKomutu(t, klonDir, ortam, "add", ".")
	gitKomutu(t, klonDir, ortam, "commit", "-m", "imzasiz git kaydi")
	out, err := gitDene(klonDir, ortam, "push", "origin", "HEAD:ana")
	if err == nil {
		t.Fatalf("imza kuralı açıkken imzasız push kabul edildi:\n%s", out)
	}
	if !strings.Contains(out, imzasizKayitYasak().Error()) {
		t.Fatalf("push reddinin nedeni görünmüyor:\n%s", out)
	}
	if uc := projeUcu(t, dataDir, p.ID, "ana"); uc != ilkUc {
		t.Fatalf("reddedilen push dalı değiştirdi: %s → %s", ilkUc, uc)
	}

	g.ImzaZorunlu = false
	if err := grupKaydet(dataDir, g); err != nil {
		t.Fatal(err)
	}
	gitKomutu(t, klonDir, ortam, "push", "origin", "HEAD:ana")
	c, err := commitOku(dataDir, p.ID, projeUcu(t, dataDir, p.ID, "ana"))
	if err != nil || c.Mesaj != "imzasiz git kaydi" || len(c.Ebeveynler) != 1 || c.Ebeveynler[0] != ilkUc {
		t.Fatalf("yeniden push yanlış kayıt yazdı: %+v err=%v", c, err)
	}
}

// Aynı depoyu yeniden içe aktarmak çakışma sayılmamalı; Git'teki yeni
// kayıtlar dalı ileri taşımalı.
func TestAndKopru_IceAktarYenidenCalisinca(t *testing.T) {
	gitCalisiyorMu(t)
	dataDir, _, p := cliKur(t)
	srcGit := filepath.Join(t.TempDir(), "kaynak-git")
	if err := os.MkdirAll(srcGit, 0o755); err != nil {
		t.Fatal(err)
	}
	gitKomutu(t, srcGit, nil, "init", "-b", "main")
	gitKomutu(t, srcGit, nil, "config", "user.name", "Ali")
	gitKomutu(t, srcGit, nil, "config", "user.email", "ali@example.com")
	yazDosya(t, srcGit, "a.txt", "1\n")
	gitKomutu(t, srcGit, nil, "add", ".")
	gitKomutu(t, srcGit, nil, "commit", "-m", "bir")
	if _, err := andIceAktar(dataDir, p.ID, srcGit); err != nil {
		t.Fatal(err)
	}
	ilk := projeUcu(t, dataDir, p.ID, "main")

	if _, err := andIceAktar(dataDir, p.ID, srcGit); err != nil {
		t.Fatalf("değişmemiş depoyu yeniden içe aktarma: %v", err)
	}
	if uc := projeUcu(t, dataDir, p.ID, "main"); uc != ilk {
		t.Fatalf("değişmemiş depo dalı değiştirdi: %s → %s", ilk, uc)
	}

	yazDosya(t, srcGit, "a.txt", "2\n")
	gitKomutu(t, srcGit, nil, "commit", "-am", "iki")
	if _, err := andIceAktar(dataDir, p.ID, srcGit); err != nil {
		t.Fatalf("yeni kayıtla yeniden içe aktarma: %v", err)
	}
	c, err := commitOku(dataDir, p.ID, projeUcu(t, dataDir, p.ID, "main"))
	if err != nil || c.Mesaj != "iki" || len(c.Ebeveynler) != 1 || c.Ebeveynler[0] != ilk {
		t.Fatalf("dal yeni kayda ileri taşınmadı: %+v err=%v", c, err)
	}
}

func TestAndKopru_SinirKayittaYenidenAdlandirmaVeKopyalama(t *testing.T) {
	dataDir, _, p := cliKur(t)
	calisma := p.calismaDizini(dataDir)
	dosyaYaz(t, calisma, "eski.txt", "merhaba\n")
	dosyaYaz(t, calisma, "kaynak.txt", "kopya\n")
	c1, err := kayitOlustur(dataDir, p.ID, "Ali", "temel")
	if err != nil {
		t.Fatal(err)
	}

	akis := strings.Join([]string{
		"commit refs/heads/ana",
		"mark :1",
		"author Ali <ali@example.com> 1700000100 +0000",
		"committer Ali <ali@example.com> 1700000100 +0000",
		"data 9",
		"sinir-rc\n",
		"R eski.txt yeni.txt",
		"C kaynak.txt kopya.txt",
		"",
		"done",
		"",
	}, "\n")

	res, err := gitFastExportOku(dataDir, p.ID, bufio.NewReader(strings.NewReader(akis)), nil, fastExportAyar{
		push: true,
		sinirCoz: func(time.Time, string) []string {
			return []string{c1.hash}
		},
	})
	if err != nil {
		t.Fatalf("gitFastExportOku hata: %v (red=%+v)", err, res.reddedilen)
	}
	guncel, err := projeOku(dataDir, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := commitOku(dataDir, p.ID, guncel.Dallar["ana"])
	if err != nil || len(c2.Ebeveynler) != 1 || c2.Ebeveynler[0] != c1.hash {
		t.Fatalf("yeni kayıt ebeveyni c1 olmalıydı: %+v err=%v", c2, err)
	}
	agac, err := kayitAgacHaritasi(dataDir, p.ID, guncel.Dallar["ana"])
	if err != nil {
		t.Fatal(err)
	}
	if _, eskiVar := agac["eski.txt"]; eskiVar {
		t.Fatalf("yeniden adlandırılan eski.txt ağaçtan silinmeliydi: %+v", agac)
	}
	for _, beklenen := range []string{"yeni.txt", "kaynak.txt", "kopya.txt"} {
		if _, ok := agac[beklenen]; !ok {
			t.Fatalf("%s ağaçta bulunamadı: %+v", beklenen, agac)
		}
	}
}
