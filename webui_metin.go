package main

// webui_metin.go — zengin proje sayfasının (assets/ui/app.js) metinleri. Sayfa
// metinleri kendisi çevirmez: açılışta bu tabloyu AND'ın dilinde alır
// (anahtar Türkçe metindir). Sayı içeren metinler (%d) çoğul biçimleriyle
// gelir: biçimler "|" ile ayrılır, sayfa AND'ın kuralıyla birini seçer.
// Tablonun sayfadaki t("…") / tf("…") çağrılarıyla birebir örtüştüğünü
// TestWebUIMetinleri denetler.

import (
	"strconv"
	"strings"

	"github.com/lucian95511/and/dil"
)

// webSayiYeri, çoğul biçimleri çıkarırken sayının yerine konan sayıdır.
const webSayiYeri = 987654321

// webCogul, bir sayı metninin tekil/çoğul biçimlerini (1, 2 ve 5 için; ru'da
// üç biçim) "%d"li ve "|" ile ayrılmış olarak verir.
func webCogul(bicim func(n int) string) string {
	b := make([]string, 0, 3)
	for _, n := range []int{1, 2, 5} {
		b = append(b, strings.ReplaceAll(bicim(n), strconv.Itoa(webSayiYeri), "%d"))
	}
	return strings.Join(b, "|")
}

// webMetinleri, sayfanın metinlerinin etkin dildeki karşılıklarıdır.
func webMetinleri() map[string]string {
	return map[string]string{
		"%d değişmeyen satır": webCogul(func(n int) string { return dil.N(n, "%d değişmeyen satır", webSayiYeri) }),
		"%d dosya":            webCogul(func(n int) string { return dil.N(n, "%d dosya", webSayiYeri) }),
		"%d kayıt":            webCogul(func(n int) string { return dil.N(n, "%d kayıt", webSayiYeri) }),
		"Açık istek":          dil.T("Açık istek"),
		"Açık istek: %d":      webCogul(func(n int) string { return dil.N(n, "Açık istek: %d", webSayiYeri) }),
		"Açık proje yok.":     dil.T("Açık proje yok."),
		"Açık sorun":          dil.T("Açık sorun"),
		"Açık sorun: %d":      webCogul(func(n int) string { return dil.N(n, "Açık sorun: %d", webSayiYeri) }),
		"Adresi kopyala":      dil.T("Adresi kopyala"),
		"Ayarlar":             dil.T("Ayarlar"),
		"Az":                  dil.T("Az"),
		"Birleşik":            dil.T("Birleşik"),
		"Bu bölüm şimdilik klasik görünümde.":   dil.T("Bu bölüm şimdilik klasik görünümde."),
		"Bu kayıt dosya değiştirmedi.":          dil.T("Bu kayıt dosya değiştirmedi."),
		"Bu kayıtta gözat":                      dil.T("Bu kayıtta gözat"),
		"Bu klasör boş.":                        dil.T("Bu klasör boş."),
		"Bütün dallar":                          dil.T("Bütün dallar"),
		"Çalışma klasöründe %d değişiklik var.": webCogul(func(n int) string { return dil.N(n, "Çalışma klasöründe %d değişiklik var.", webSayiYeri) }),
		"Çekme İstekleri":                       dil.T("Çekme İstekleri"),
		"Çok":                                   dil.T("Çok"),
		"Çok sayıda kayıt var: sayılar en yeni kayıtlardan.": dil.T("Çok sayıda kayıt var: sayılar en yeni kayıtlardan."),
		"Dal":              dil.T("Dal"),
		"Dal ya da etiket": dil.T("Dal ya da etiket"),
		"Dallar":           dil.T("Dallar"),
		"Dalları, uzakları ve çalışma klasöründeki dosyaları klasik görünümde yönetebilirsin.": dil.T("Dalları, uzakları ve çalışma klasöründeki dosyaları klasik görünümde yönetebilirsin."),
		"Değişen dosyalar": dil.T("Değişen dosyalar"),
		"Değişiklik yok.":  dil.T("Değişiklik yok."),
		"Değişiklikler":    dil.T("Değişiklikler"),
		"Dosya çok büyük: yalnızca başı gösteriliyor.": dil.T("Dosya çok büyük: yalnızca başı gösteriliyor."),
		"Dosyalar":   dil.T("Dosyalar"),
		"Ebeveynler": dil.T("Ebeveynler"),
		"Etiket":     dil.T("Etiket"),
		"Etiketler":  dil.T("Etiketler"),
		"etkin":      dil.T("etkin"),
		"Etkin dal":  dil.T("Etkin dal"),
		"Etkinlik":   dil.T("Etkinlik"),
		"Fark çok büyük: yalnızca başı gösteriliyor.": dil.T("Fark çok büyük: yalnızca başı gösteriliyor."),
		"Geçmiş":        dil.T("Geçmiş"),
		"Git ile çalış": dil.T("Git ile çalış"),
		"Gösterilemedi": dil.T("Gösterilemedi"),
		"Grupta yalnızca imzalı kayıtlar kabul edilir.":     dil.T("Grupta yalnızca imzalı kayıtlar kabul edilir."),
		"Henüz etkinlik yok.":                               dil.T("Henüz etkinlik yok."),
		"Henüz kayıt yok.":                                  dil.T("Henüz kayıt yok."),
		"İkili dosya: içeriği gösterilmez.":                 dil.T("İkili dosya: içeriği gösterilmez."),
		"İlk kaydı Değişiklikler sekmesinden yapabilirsin.": dil.T("İlk kaydı Değişiklikler sekmesinden yapabilirsin."),
		"İmza":                              dil.T("İmza"),
		"İmza geçerli":                      dil.T("İmza geçerli"),
		"İmza geçersiz":                     dil.T("İmza geçersiz"),
		"İmza kuralı":                       dil.T("İmza kuralı"),
		"İmzasız kayıtlar da kabul edilir.": dil.T("İmzasız kayıtlar da kabul edilir."),
		"Katkıda bulunan":                   dil.T("Katkıda bulunan"),
		"Katkıda bulunanlar":                dil.T("Katkıda bulunanlar"),
		"Kaydedilecek değişiklik yok.":      dil.T("Kaydedilecek değişiklik yok."),
		"Kaydı geçmişte göster":             dil.T("Kaydı geçmişte göster"),
		"Kayıt":                             dil.T("Kayıt"),
		"Kayıt ısı haritası":                dil.T("Kayıt ısı haritası"),
		"Kayıtlar":                          dil.T("Kayıtlar"),
		"Klasik görünümde aç":               dil.T("Klasik görünümde aç"),
		"Kod":                               dil.T("Kod"),
		"Konum":                             dil.T("Konum"),
		"Kopyala":                           dil.T("Kopyala"),
		"Kopyalanamadı: metni seçip Ctrl+C ile kopyala.": dil.T("Kopyalanamadı: metni seçip Ctrl+C ile kopyala."),
		"Kopyalandı.":  dil.T("Kopyalandı."),
		"Proje":        dil.T("Proje"),
		"Proje adresi": dil.T("Proje adresi"),
		"Projeyi git ile klonlamak için önce git köprüsünü kur, sonra adresi kullan:": dil.T("Projeyi git ile klonlamak için önce git köprüsünü kur, sonra adresi kullan:"),
		"Son bir yılda %d kayıt":       webCogul(func(n int) string { return dil.N(n, "Son bir yılda %d kayıt", webSayiYeri) }),
		"Son etkinlik":                 dil.T("Son etkinlik"),
		"Sorunlar":                     dil.T("Sorunlar"),
		"Sürüm":                        dil.T("Sürüm"),
		"Sürüm: %d":                    webCogul(func(n int) string { return dil.N(n, "Sürüm: %d", webSayiYeri) }),
		"Sürümler":                     dil.T("Sürümler"),
		"Tarih":                        dil.T("Tarih"),
		"Uzak":                         dil.T("Uzak"),
		"Uzaklarda %d yeni kayıt var.": webCogul(func(n int) string { return dil.N(n, "Uzaklarda %d yeni kayıt var.", webSayiYeri) }),
		"Üyeler":                       dil.T("Üyeler"),
		"Yan yana":                     dil.T("Yan yana"),
		"Yanıt gelmedi.":               dil.T("Yanıt gelmedi."),
		"Yazar":                        dil.T("Yazar"),
		"Yönet":                        dil.T("Yönet"),
	}
}
