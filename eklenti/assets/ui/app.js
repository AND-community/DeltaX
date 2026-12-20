// app.js — DeltaX zengin proje sayfası. Veriyi DeltaX'ten ister (AND.send →
// {tur:"istek"}), yanıtları {tur:"cevap"} ile alır; proje özeti değişince
// {tur:"proje"} gelir. Bütün metinler DeltaX'in çevirileridir (t); sayfa
// hiçbir yerde HTML dizgesi kurmaz, yalnızca DOM düğümleri.
(function () {
  "use strict";

  const A = window.AND;
  let M = {};
  const t = (s) => M[s] || s;
  // cogul: AND'ın dil paketindeki kuralla, "|" ile ayrılmış biçimlerden
  // sayıya uyanın sırası.
  function cogul(kod, n) {
    n = Math.abs(n);
    if (kod === "tr") return 0;
    if (kod === "fr") return n <= 1 ? 0 : 1;
    if (kod === "ru") {
      if (n % 10 === 1 && n % 100 !== 11) return 0;
      if (n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 12 || n % 100 > 14)) return 1;
      return 2;
    }
    return n === 1 ? 0 : 1;
  }
  // tf: çevrilmiş biçimi doldurur (%d, %s, %[2]s); sayılar yerel biçimde
  // yazılır, çoğul biçim ilk sayıya göre seçilir.
  function tf(s, ...a) {
    let metin = t(s);
    if (metin.includes("|")) {
      const n = a.find((x) => typeof x === "number") ?? 0;
      const b = metin.split("|");
      metin = b[Math.min(cogul(dil(), n), b.length - 1)];
    }
    let i = 0;
    return metin.replace(/%(?:\[(\d+)\])?[sd]/g, (_, k) => {
      const v = k ? a[Number(k) - 1] : a[i++];
      return typeof v === "number" ? sayi(v) : String(v ?? "");
    });
  }

  // ── DOM yardımcıları ────────────────────────────────────────────────────
  function el(ad, oz, ...cocuklar) {
    const e = document.createElement(ad);
    if (oz) {
      for (const [k, v] of Object.entries(oz)) {
        if (v == null || v === false) continue;
        if (k === "on") for (const [o, f] of Object.entries(v)) e.addEventListener(o, f);
        else if (k === "class") e.className = v;
        else if (k === "value") e.value = v;
        else e.setAttribute(k, v === true ? "" : v);
      }
    }
    for (const c of cocuklar.flat(Infinity)) if (c != null && c !== false) e.append(c);
    return e;
  }
  const NS = "http://www.w3.org/2000/svg";
  function svg(ad, oz, ...cocuklar) {
    const e = document.createElementNS(NS, ad);
    for (const [k, v] of Object.entries(oz || {})) if (v != null) e.setAttribute(k, v);
    for (const c of cocuklar.flat(Infinity)) if (c != null) e.append(c);
    return e;
  }

  const SIMGELER = {
    kod: "M5.5 4 1.5 8l4 4M10.5 4l4 4-4 4",
    degisiklik: "M8 2v8M4 6h8M4 13.5h8",
    gecmis: "M8 4.5V8l2.5 1.5M2.2 8a5.8 5.8 0 1 0 1.7-4.1M1.8 1.8v2.6h2.6",
    sorun: "M8 1.8a6.2 6.2 0 1 0 0 12.4A6.2 6.2 0 0 0 8 1.8ZM8 7v.01",
    istek: "M4 3.5v9M4 3.5a1.5 1.5 0 1 0 0-.01M4 12.5a1.5 1.5 0 1 0 0 .01M12 12.5a1.5 1.5 0 1 0 0 .01M12 11V6.5a2 2 0 0 0-2-2H7.5M9 3 7.5 4.5 9 6",
    surum: "M1.8 8.8V2.5a.7.7 0 0 1 .7-.7h6.3L14.5 7.5a1 1 0 0 1 0 1.4l-5.6 5.6a1 1 0 0 1-1.4 0ZM5 5v.01",
    etkinlik: "M1.5 8h3l2-5 3 10 2-5h3",
    ayarlar: "M8 5.6a2.4 2.4 0 1 0 0 4.8 2.4 2.4 0 0 0 0-4.8ZM8 1.5v1.6M8 12.9v1.6M1.5 8h1.6M12.9 8h1.6M3.4 3.4l1.1 1.1M11.5 11.5l1.1 1.1M3.4 12.6l1.1-1.1M11.5 4.5l1.1-1.1",
    klasor: "M1.8 4.2v8.3a.7.7 0 0 0 .7.7h11a.7.7 0 0 0 .7-.7V5.8a.7.7 0 0 0-.7-.7H7.6L6 3.5H2.5a.7.7 0 0 0-.7.7Z",
    dosya: "M3.5 1.8h5.7l3.3 3.3v9.1H3.5ZM9 1.8v3.6h3.5",
    kopyala: "M5.5 5.5h7.7v7.7H5.5ZM10.5 5.5V2.8H2.8v7.7h2.7",
    tamam: "M3 8.5 6.5 12 13 4.5",
    ust: "M8 13V3M3.5 7.5 8 3l4.5 4.5",
    dal: "M4.5 2.5v11M4.5 10.5c0-3 7-2 7-5.5v-2.5M11.5 2.5a1.4 1.4 0 1 0 0 .01M4.5 2.5a1.4 1.4 0 1 0 0 .01",
    arti: "M8 3v10M3 8h10",
    kapat: "M4 4l8 8M12 4l-8 8",
    yenile: "M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.8 1.8v3.1h-3.1",
    yorum: "M2.5 3.5h11v7.5H7l-3 2.5V11H2.5Z",
    kisi: "M8 8a2.7 2.7 0 1 0 0-5.4A2.7 2.7 0 0 0 8 8ZM2.8 14c.6-2.6 2.7-4 5.2-4s4.6 1.4 5.2 4",
    indir: "M8 2.5v8M4.5 7 8 10.5 11.5 7M2.5 13.5h11",
    geri: "M5.5 3.5 2.5 6.5l3 3M2.5 6.5h7a3.5 3.5 0 0 1 0 7H7",
    sil: "M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 9h5.6l.7-9",
    kilit: "M4 7.5h8v6H4ZM5.8 7.5V5.2a2.2 2.2 0 0 1 4.4 0v2.3",
  };
  function simge(ad, sinif) {
    return svg("svg", { viewBox: "0 0 16 16", class: "simge " + (sinif || ""), fill: "none", stroke: "currentColor", "stroke-width": "1.4", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" },
      svg("path", { d: SIMGELER[ad] || "" }));
  }

  // ── Biçimler ────────────────────────────────────────────────────────────
  const dil = () => (A.lang && A.lang()) || "tr";
  function goreliZaman(ts) {
    const d = new Date(ts);
    if (isNaN(d)) return "";
    const fark = (d.getTime() - Date.now()) / 1000;
    const birimler = [["year", 31536000], ["month", 2592000], ["week", 604800], ["day", 86400], ["hour", 3600], ["minute", 60]];
    try {
      const rtf = new Intl.RelativeTimeFormat(dil(), { numeric: "auto" });
      for (const [b, s] of birimler) if (Math.abs(fark) >= s) return rtf.format(Math.round(fark / s), b);
      return rtf.format(Math.round(fark), "second");
    } catch { return d.toLocaleString(); }
  }
  function tamZaman(ts) {
    const d = new Date(ts);
    if (isNaN(d)) return "";
    try { return new Intl.DateTimeFormat(dil(), { dateStyle: "medium", timeStyle: "short" }).format(d); } catch { return d.toLocaleString(); }
  }
  function boyut(n) {
    const birim = n >= 1048576 ? ["megabyte", n / 1048576] : n >= 1024 ? ["kilobyte", n / 1024] : ["byte", n];
    try { return new Intl.NumberFormat(dil(), { style: "unit", unit: birim[0], maximumFractionDigits: 1 }).format(birim[1]); } catch { return n + " B"; }
  }
  const sayi = (n) => { try { return Number(n).toLocaleString(dil()); } catch { return String(n); } };
  const kisa = (h) => String(h || "").slice(0, 7);
  const zaman = (ts) => el("span", { title: tamZaman(ts) }, goreliZaman(ts));

  // ── Durum ve iletişim ───────────────────────────────────────────────────
  const yeniKonuDurumu = () => ({ secili: "", durum: "acik", ara: "", etiket: "", kim: "", bolum: "konusma", dosya: "", satirFormu: null });
  const D = {
    proje: null,
    sekme: "kod",
    hazir: false,
    kod: { ref: "", klasor: "", dosya: "" },
    gecmis: { secili: "", dosya: "", liste: null },
    konu: { sorun: yeniKonuDurumu(), istek: yeniKonuDurumu() },
    surum: { secili: "" },
    degisiklik: { secili: "", cozum: null },
    farkGorunum: "yan",
    // taslak: yazılan ama gönderilmemiş metinler (yorum, satır yorumu, kayıt
    // mesajı); sayfa yeniden çizilince alanlara geri konur.
    taslak: {},
  };
  // darEkran: telefon genişliği. Orada yan yana fark okunmaz (her sütun birkaç
  // harf kalır): fark hep birleşik gösterilir, seçim gizlenir (bkz. app.css);
  // ekran genişleyince (telefon yan çevrilince) sayfa seçilen görünümle
  // yeniden çizilir.
  const darEkran = window.matchMedia("(max-width: 700px)");
  const farkGorunumu = () => darEkran.matches ? "birlesik" : D.farkGorunum;
  darEkran.addEventListener("change", () => { if (D.hazir) ciz(); });
  // Verisi DeltaX'te değişebilen sekmeler: proje özetinin veri damgası
  // değişince sessizce yeniden çizilir.
  const VERI_SEKMELERI = new Set(["kod", "gecmis", "degisiklikler", "sorunlar", "istekler", "surumler", "etkinlik", "ayarlar"]);
  let istekNo = 0;
  let gorunumNo = 0; // her yeni çizimde artar: eski yanıtlar atılır
  const bekleyen = new Map();

  function iste(ne, parametre) {
    return new Promise((coz, reddet) => {
      const no = ++istekNo;
      bekleyen.set(no, { coz, reddet });
      A.send(Object.assign({ tur: "istek", no, ne }, parametre || {}));
      setTimeout(() => {
        if (bekleyen.delete(no)) reddet(new Error(t("Yanıt gelmedi.")));
      }, 60000);
    });
  }

  const damga = (p) => p ? JSON.stringify([p.dal, p.uzakYeni, p.dallar, p.etiketler, p.son && p.son.hash, p.korumalar, p.korumaYetkisi, p.imzaKurali, p.uye, p.adres]) : "";
  // Özetler sıra numarasıyla gelir: DeltaX'in mesajları sırasız varabilir,
  // eskisi yenisinin üstüne yazılmaz.
  let ozetSira = 0;
  const yeniOzet = (v) => {
    const sira = Number(v.sira) || 0;
    if (sira < ozetSira) return false;
    ozetSira = sira;
    return true;
  };

  function temaUygula(tema) {
    const deg = (tema && tema.degiskenler) || {};
    const z = (deg["--zemin"] || getComputedStyle(document.documentElement).getPropertyValue("--zemin") || "").trim();
    let acik = false;
    const hex = /^#?([0-9a-f]{6})$/i.exec(z);
    if (hex) {
      const h = hex[1];
      acik = (0.2126 * parseInt(h.slice(0, 2), 16) + 0.7152 * parseInt(h.slice(2, 4), 16) + 0.0722 * parseInt(h.slice(4, 6), 16)) > 140;
    } else if (/^rgb\(/i.test(z)) {
      const m = z.match(/\d+/g);
      if (m && m.length >= 3) acik = (0.2126 * Number(m[0]) + 0.7152 * Number(m[1]) + 0.0722 * Number(m[2])) > 140;
    }
    document.documentElement.dataset.tema = acik ? "acik" : "koyu";
  }

  if (A.onTheme) {
    A.onTheme((tema) => {
      const onceki = document.documentElement.lang;
      temaUygula(tema);
      document.documentElement.lang = dil();
      if (D.hazir && onceki !== document.documentElement.lang) ciz();
    });
  }

  A.onMessage((v) => {
    if (!v || typeof v !== "object") return;
    if (v.tur === "baslat") {
      M = v.metinler || {};
      const ilk = !D.hazir;
      if (yeniOzet(v)) D.proje = v.proje || null;
      D.hazir = true;
      if (ilk && v.sekme) {
        D.sekme = v.sekme;
        const acik = v.acik || {};
        if (acik.konu && (v.sekme === "sorunlar" || v.sekme === "istekler")) D.konu[v.sekme === "sorunlar" ? "sorun" : "istek"].secili = acik.konu;
        if (acik.etiket && v.sekme === "surumler") D.surum.secili = acik.etiket;
      }
      document.documentElement.lang = dil();
      ciz();
      if (D.proje && D.proje.id) sekmeBildir(D.sekme);
    } else if (v.tur === "proje") {
      if (!yeniOzet(v)) return;
      const eski = D.proje;
      D.proje = v.proje || null;
      if (!D.hazir) return;
      if (!eski || eski.id !== (D.proje && D.proje.id)) {
        D.kod = { ref: "", klasor: "", dosya: "" };
        D.gecmis = { secili: "", dosya: "", liste: null };
        D.konu = { sorun: yeniKonuDurumu(), istek: yeniKonuDurumu() };
        D.surum = { secili: "" };
        D.degisiklik = { secili: "", cozum: null };
        D.taslak = {};
        bekleyenTaslak = null;
        ciz();
        if (D.proje && D.proje.id) sekmeBildir(D.sekme);
        return;
      }
      taslakSonucu();
      if (eski && eski.son && D.proje && D.proje.son && eski.son.hash !== D.proje.son.hash && D.gecmis.secili === eski.son.hash) {
        D.gecmis.secili = "";
      }
      ustCiz();
      const veriSekmesi = VERI_SEKMELERI.has(D.sekme);
      if (damga(eski) !== damga(D.proje)) govdeCiz(veriSekmesi);
      else if (veriSekmesi && eski.veri !== D.proje.veri) govdeCiz(true);
    } else if (v.tur === "cevap") {
      const b = bekleyen.get(v.no);
      if (!b) return;
      bekleyen.delete(v.no);
      if (v.hata) b.reddet(new Error(v.hata));
      else b.coz(v.veri);
    }
  });

  function baslat() { A.send({ tur: "hazir" }); }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", baslat);
  else baslat();

  // ── İskelet ─────────────────────────────────────────────────────────────
  let ustKap, govdeKap, mesgulKap;

  const SEKMELER = [
    { id: "kod", ad: () => t("Kod"), simge: "kod" },
    { id: "degisiklikler", ad: () => t("Değişiklikler"), simge: "degisiklik", sayac: (p) => p.degisiklik },
    { id: "gecmis", ad: () => t("Geçmiş"), simge: "gecmis" },
    { id: "sorunlar", ad: () => t("Sorunlar"), simge: "sorun", sayac: (p) => p.acikSorun },
    { id: "istekler", ad: () => t("Çekme İstekleri"), simge: "istek", sayac: (p) => p.acikIstek },
    { id: "surumler", ad: () => t("Sürümler"), simge: "surum", sayac: (p) => p.surum },
    { id: "etkinlik", ad: () => t("Etkinlik"), simge: "etkinlik" },
    { id: "ayarlar", ad: () => t("Ayarlar"), simge: "ayarlar" },
  ];

  function ciz() {
    const kok = document.getElementById("uygulama");
    if (!kok) return;
    kok.className = "";
    if (!D.proje || !D.proje.id) {
      kok.replaceChildren(el("div", { class: "bos" }, el("h3", null, t("Açık proje yok."))));
      return;
    }
    ustKap = el("header", { class: "ust" });
    mesgulKap = el("div");
    govdeKap = el("main", { class: "govde" });
    kok.replaceChildren(ustKap, mesgulKap, govdeKap);
    ustCiz();
    govdeCiz();
  }

  function ustCiz() {
    if (!ustKap) return;
    const p = D.proje;
    const sekmeler = el("nav", { class: "sekmeler", role: "tablist" }, SEKMELER.map((s) => {
      const n = s.sayac ? s.sayac(p) : 0;
      return el("button", { class: "sekme" + (D.sekme === s.id ? " secili" : ""), role: "tab", "aria-selected": String(D.sekme === s.id),
        on: { click: () => sekmeyeGec(s.id) } },
      simge(s.simge), s.ad(), n ? el("span", { class: "sayac" }, sayi(n)) : null);
    }));
    const kok = document.getElementById("uygulama");
    if (kok) kok.classList.toggle("mesgul", !!p.mesgul);
    const eskiSekmeler = ustKap.querySelector(".sekmeler");
    const kaydirma = eskiSekmeler ? eskiSekmeler.scrollLeft : 0;
    ustKap.replaceChildren(
      el("div", { class: "ust-satir" },
        el("div", { class: "baslik" }, simge("klasor", "klasor"), el("span", { class: "grup" }, p.grup || ""), el("span", { class: "ayrac" }, "/"),
          el("span", { class: "proje" }, p.ad)),
        el("div", { class: "bosluk" }),
        p.adres ? adresKutusu(p.adres) : null),
      sekmeler);
    // Dar ekranda sekmeler yana kayar: yeniden çizim kaydırmayı korur, seçili
    // sekme görünmüyorsa görünür yapılır.
    sekmeler.scrollLeft = kaydirma;
    seciliGorunsun(sekmeler);
    mesgulKap.replaceChildren(p.mesgul ? el("div", { class: "cizgi-ust", role: "progressbar" }) : el("div", { style: "height:2px" }));
    bildirimCiz();
  }

  // seciliGorunsun: yana kayan bir sekme şeridinde seçili sekme görünür alanda
  // değilse şeridi ona kaydırır.
  function seciliGorunsun(serit) {
    const s = serit.querySelector(".secili");
    if (!s || serit.scrollWidth <= serit.clientWidth) return;
    const a = s.getBoundingClientRect(), b = serit.getBoundingClientRect();
    if (a.left < b.left) serit.scrollLeft -= b.left - a.left + 16;
    else if (a.right > b.right) serit.scrollLeft += a.right - b.right + 16;
  }

  function bildirimCiz() {
    if (!govdeKap) return;
    const p = D.proje;
    let b = govdeKap.querySelector(":scope > .bildirim");
    if (p.bildirim) {
      const yeni = el("div", { class: "bildirim " + (p.hata ? "hata" : "iyi"), role: p.hata ? "alert" : "status" }, p.bildirim);
      if (b) b.replaceWith(yeni); else govdeKap.prepend(yeni);
    } else if (b) b.remove();
  }

  function adresKutusu(adres) {
    const girdi = el("input", { readonly: true, value: adres, "aria-label": t("Proje adresi"), spellcheck: "false", on: { focus: (e) => e.target.select() } });
    const dugme = el("button", { title: t("Adresi kopyala"), "aria-label": t("Adresi kopyala"), on: { click: () => kopyala(adres, dugme, girdi) } }, simge("kopyala"));
    return el("div", { class: "adres" }, girdi, dugme);
  }

  // kopyala: korumalı sayfanın pano izni yoktur; panoya AND yazar (AND.copy,
  // AND bildirimi kendisi gösterir). Eski AND'da sayfa kendisi dener.
  async function kopyala(metin, dugme, secilecek) {
    const tamam = () => {
      if (!dugme) return;
      const eski = [...dugme.childNodes];
      dugme.replaceChildren(simge("tamam"));
      setTimeout(() => dugme.replaceChildren(...eski), 1400);
    };
    if (typeof A.copy === "function") {
      A.copy(metin);
      tamam();
      return;
    }
    let ok = false;
    try { await navigator.clipboard.writeText(metin); ok = true; } catch { /* sandbox: izin yok */ }
    if (!ok) {
      const ta = el("textarea", { style: "position:fixed;left:-9999px;top:0", readonly: true });
      ta.value = metin;
      document.body.append(ta);
      ta.select();
      try { ok = document.execCommand("copy"); } catch { ok = false; }
      ta.remove();
    }
    if (ok) {
      tamam();
      A.notify(t("Kopyalandı."), "iyi");
    } else {
      if (secilecek) { secilecek.focus(); secilecek.select(); }
      A.notify(t("Kopyalanamadı: metni seçip Ctrl+C ile kopyala."), "uyari");
    }
  }

  // sekmeyeGec: sekmeyi açar; açık sekmeye yeniden basmak ayrıntıdan
  // listesine döner. DeltaX'e de bildirilir (bkz. webSekmesi).
  function sekmeyeGec(id) {
    if (D.sekme === id) {
      const konu = { sorunlar: D.konu.sorun, istekler: D.konu.istek }[id];
      if (konu && konu.secili) konu.secili = "";
      else if (id === "surumler" && D.surum.secili) D.surum.secili = "";
      else if (id === "kod" && (D.kod.klasor || D.kod.dosya)) { D.kod.klasor = ""; D.kod.dosya = ""; }
      else return;
      govdeCiz();
      return;
    }
    D.sekme = id;
    sekmeBildir(id);
    ustCiz();
    govdeCiz();
  }

  // govdeCiz: açık sekmeyi çizer. sessiz: eski içerik yenisi hazır olana
  // dek yerinde kalır (veri yenilenirken sayfa kıpırdamaz; yazılan metin ve
  // odak korunur).
  function govdeCiz(sessiz) {
    if (!govdeKap) return;
    const eski = govdeKap.querySelector(":scope > .sekme-icerik");
    if (sessiz && eski && eski.querySelector(".duzenleyici:not([data-gonderildi]), .onay-sor:not([data-gonderildi])")) return;
    const no = ++gorunumNo;
    const kap = el("div", { class: "sekme-icerik" });
    const yerinde = sessiz && eski;
    if (!yerinde) {
      govdeKap.replaceChildren();
      bildirimCiz();
      govdeKap.append(kap);
    }
    const ciziciler = {
      kod: kodCiz, gecmis: gecmisCiz, etkinlik: etkinlikCiz, ayarlar: ayarlarCiz,
      degisiklikler: degisikliklerCiz, sorunlar: konularCiz, istekler: konularCiz, surumler: surumlerCiz,
    };
    const f = ciziciler[D.sekme] || kodCiz;
    const guncel = () => no === gorunumNo;
    const yerlestir = () => {
      if (!yerinde || !guncel()) return;
      const geri = alanlariTasi(eski, kap);
      if (eski.isConnected) eski.replaceWith(kap); else govdeKap.append(kap);
      geri();
    };
    Promise.resolve(f(kap, guncel)).then(yerlestir, (e) => {
      if (!guncel()) return;
      kap.replaceChildren(hataKutusu(e));
      yerlestir();
    });
  }

  // alanlariTasi: sessiz yenilemede eski içerikteki alanların (data-odak)
  // değerlerini yenisine taşır; dönen işlev odağı ve seçimi geri verir.
  function alanlariTasi(eski, yeni) {
    const sec = (kok, anahtar) => kok.querySelector('[data-odak="' + CSS.escape(anahtar) + '"]');
    for (const a of eski.querySelectorAll("[data-odak]")) {
      const b = sec(yeni, a.dataset.odak);
      if (b && "value" in b && b.value !== a.value) b.value = a.value;
    }
    const aktif = document.activeElement;
    if (!aktif || !eski.contains(aktif) || !aktif.dataset || !aktif.dataset.odak) return () => {};
    const anahtar = aktif.dataset.odak;
    let bas = null, son = null;
    try { bas = aktif.selectionStart; son = aktif.selectionEnd; } catch { /* seçimi olmayan alan */ }
    return () => {
      const b = sec(yeni, anahtar);
      if (!b) return;
      b.focus({ preventScroll: true });
      try { if (bas != null) b.setSelectionRange(bas, son); } catch { /* seçimi olmayan alan */ }
    };
  }

  // ── İşlemler ve taslaklar ───────────────────────────────────────────────
  function sekmeBildir(sekme, yenile) { A.send({ tur: "sekme", sekme, yenile: !!yenile }); }

  // islem: sayfadaki bir işlemi DeltaX'e masaüstü bileşen olayı olarak
  // gönderir (oge: olayın kimliği; konu, etiket, yol: bağlamı). taslak
  // verilirse o alanın metni işlem başarılı olunca silinir; sonra da o zaman
  // çağrılır (ör. açık formu kapatmak için).
  let bekleyenTaslak = null;
  function islem(oge, ek, taslak, sonra) {
    if (taslak) bekleyenTaslak = { anahtar: taslak, sonra };
    A.send(Object.assign({ tur: "olay", oge }, ek || {}));
  }

  // taslakSonucu: işlemden sonraki ilk (meşgul olmayan) proje özeti
  // sonucudur: hata yoksa gönderilen taslak silinir, varsa yerinde kalır.
  function taslakSonucu() {
    const b = bekleyenTaslak;
    if (!b || !D.proje || D.proje.mesgul) return;
    bekleyenTaslak = null;
    if (D.proje.hata) return;
    delete D.taslak[b.anahtar];
    for (const a of document.querySelectorAll('[data-odak="' + CSS.escape(b.anahtar) + '"]')) a.value = "";
    if (b.sonra) b.sonra();
  }

  // taslakAlani: metni D.taslak'ta tutulan bir metin alanı (ya da tek
  // satırlık girdi).
  function taslakAlani(anahtar, oz, tek, ilkDeger) {
    const a = el(tek ? "input" : "textarea", Object.assign({ "data-odak": anahtar, spellcheck: "true" }, oz || {}));
    a.value = anahtar in D.taslak && (D.taslak[anahtar] !== "" || !ilkDeger) ? D.taslak[anahtar] : (ilkDeger || "");
    a.addEventListener("input", () => { D.taslak[anahtar] = a.value; });
    return a;
  }

  // ctrlEnter: alanda Ctrl+Enter (tek satırda Enter) gönderir.
  function ctrlEnter(alan, f, tek) {
    alan.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && (tek || e.ctrlKey || e.metaKey) && !e.isComposing) { e.preventDefault(); f(); }
    });
    return alan;
  }

  const yukleniyor = () => el("div", { class: "yuk" }, el("div", { class: "donen" }));
  const hataKutusu = (e) => el("div", { class: "kutu" }, el("div", { class: "bos" }, el("h3", null, t("Gösterilemedi")), el("div", { class: "hata-yazi" }, String(e && e.message || e))));

  // ── Kod ─────────────────────────────────────────────────────────────────
  function refSecimi(secili, degisince) {
    const p = D.proje;
    const s = el("select", { class: "secim", "aria-label": t("Dal ya da etiket"), on: { change: (e) => degisince(e.target.value) } });
    const grup1 = el("optgroup", { label: t("Dallar") }, p.dallar.map((d) => el("option", { value: d.ad }, "⎇ " + d.ad + (d.ad === p.dal ? " · " + t("etkin") : ""))));
    s.append(grup1);
    if (p.etiketler.length) s.append(el("optgroup", { label: t("Etiketler") }, p.etiketler.map((e) => el("option", { value: e.ad }, "◆ " + e.ad))));
    const bilinen = p.dallar.some((d) => d.ad === secili) || p.etiketler.some((e) => e.ad === secili);
    if (!bilinen && secili) s.append(el("option", { value: secili }, kisa(secili)));
    s.value = secili || p.dal;
    return s;
  }

  function yolIzi(klasor, dosya, git) {
    const parcalar = (dosya || klasor).split("/").filter(Boolean);
    const out = [el("button", { on: { click: () => git("", "") } }, D.proje.ad)];
    parcalar.forEach((p, i) => {
      out.push(el("span", { class: "ayrac" }, "/"));
      const yol = parcalar.slice(0, i + 1).join("/");
      if (i === parcalar.length - 1) out.push(el("span", { class: "son" }, p));
      else out.push(el("button", { on: { click: () => git(yol, "") } }, p));
    });
    return el("nav", { class: "yol-izi", "aria-label": t("Konum") }, out);
  }

  async function kodCiz(kap, guncel) {
    const k = D.kod;
    const git = (klasor, dosya) => { k.klasor = klasor; k.dosya = dosya; govdeCiz(); };
    const ust = el("div", { class: "kod-ust" },
      refSecimi(k.ref || D.proje.dal, (v) => { k.ref = v === D.proje.dal ? "" : v; govdeCiz(); }),
      yolIzi(k.klasor, k.dosya, git));
    kap.replaceChildren(ust, yukleniyor());
    if (!D.proje.son && !D.proje.dallar.some((d) => d.kayit)) {
      kap.replaceChildren(ust, el("div", { class: "kutu" }, el("div", { class: "bos" }, el("h3", null, t("Henüz kayıt yok.")),
        el("div", null, t("İlk kaydı Değişiklikler sekmesinden yapabilirsin.")))));
      return;
    }
    try {
      if (k.dosya) {
        const d = await iste("dosya", { ref: k.ref, yol: k.dosya });
        if (!guncel()) return;
        kap.replaceChildren(ust, dosyaKutusu(d));
        return;
      }
      const a = await iste("agac", { ref: k.ref, klasor: k.klasor });
      if (!guncel()) return;
      const satirlar = [];
      if (a.klasor) {
        const ustYol = a.klasor.split("/").slice(0, -1).join("/");
        satirlar.push(el("tr", null, el("td", { class: "ad", colspan: "3" }, el("button", { on: { click: () => git(ustYol, "") } }, simge("ust"), el("span", null, "..")))));
      }
      for (const g of a.girdiler) {
        satirlar.push(el("tr", null,
          el("td", { class: "ad" }, el("button", { title: g.yol, on: { click: () => (g.klasor ? git(g.yol, "") : git(k.klasor, g.yol)) } },
            simge(g.klasor ? "klasor" : "dosya", g.klasor ? "klasor" : ""), el("span", null, g.ad))),
          el("td", { class: "ileti", title: g.son ? g.son.mesaj : "" }, g.son ? g.son.mesaj : ""),
          el("td", { class: "zaman" }, g.son ? zaman(g.son.ts) : (g.klasor ? "" : boyut(g.boyut)))));
      }
      const ka = a.kayit;
      const kutu = el("section", { class: "kutu" },
        el("div", { class: "kutu-ust" },
          el("div", { class: "son-kayit" }, el("strong", null, ka.yazar), el("span", { class: "mesaj soluk", title: ka.mesaj }, ka.mesaj)),
          el("button", { class: "hash", title: t("Kaydı geçmişte göster"), on: { click: () => kayidaGit(ka.hash) } }, kisa(ka.hash)),
          el("span", { class: "soluk" }, zaman(ka.ts))),
        a.girdiler.length || a.klasor
          ? el("table", { class: "dosyalar" }, el("tbody", null, satirlar))
          : el("div", { class: "bos" }, t("Bu klasör boş.")));
      const parcalar = [ust, kutu];
      if (a.readme) parcalar.push(readmeKutusu(a.readme));
      kap.replaceChildren(...parcalar);
    } catch (e) {
      if (!guncel()) return;
      kap.replaceChildren(ust, hataKutusu(e),
        k.klasor || k.dosya ? el("div", { class: "dugme-satiri" }, el("button", { class: "dugme eylem", on: { click: () => git("", "") } }, simge("kod"), t("Kök klasöre dön"))) : null);
    }
  }

  function kayidaGit(hash) {
    D.sekme = "gecmis";
    D.gecmis.secili = hash;
    D.gecmis.dosya = "";
    sekmeBildir("gecmis");
    ustCiz();
    govdeCiz();
  }

  function kodSatirlari(metin, yol) {
    const dilAdi = Vurgu.dilBul(yol);
    const satirlar = Vurgu.vurgula(metin, dilAdi);
    const govde = el("tbody");
    satirlar.forEach((parcalar, i) => {
      const td = el("td", { class: "satir" });
      for (const [s, m] of parcalar) td.append(s ? el("span", { class: "v-" + s }, m) : m);
      govde.append(el("tr", null, el("td", { class: "no" }, String(i + 1)), td));
    });
    return el("div", { class: "kod-kap" }, el("table", { class: "kod-tablo" }, govde));
  }

  function dosyaKutusu(d) {
    const ust = el("div", { class: "kutu-ust" }, simge("dosya"), el("strong", { class: "kod-yazi" }, d.yol), el("span", { class: "soluk" }, boyut(d.boyut)),
      el("div", { class: "bosluk" }), d.kayit ? el("button", { class: "hash", title: t("Kaydı geçmişte göster"), on: { click: () => kayidaGit(d.kayit) } }, kisa(d.kayit)) : null);
    let icerik;
    if (d.ikili) icerik = el("div", { class: "bos" }, t("İkili dosya: içeriği gösterilmez."));
    else if (d.neden) icerik = el("div", { class: "bos" }, d.neden);
    else if (/\.(md|markdown)$/i.test(d.yol)) icerik = mdCiz(d.metin);
    else icerik = kodSatirlari(d.metin || "", d.yol);
    return el("section", { class: "kutu" }, ust, icerik, d.kirpildi ? el("div", { class: "uyari-satir" }, t("Dosya çok büyük: yalnızca başı gösteriliyor.")) : null);
  }

  function mdCiz(metin) {
    return MD.ciz(metin || "", (kod, dilAdi) => {
      const f = document.createDocumentFragment();
      const d = Vurgu.dilBul("x." + (dilAdi || "").toLowerCase()) || (dilAdi || "").toLowerCase();
      Vurgu.vurgula(kod, d).forEach((parcalar, i) => {
        if (i) f.append("\n");
        for (const [s, m] of parcalar) f.append(s ? el("span", { class: "v-" + s }, m) : m);
      });
      return f;
    });
  }

  function readmeKutusu(r) {
    const ad = r.yol.split("/").pop();
    let icerik;
    if (r.ikili || r.neden) icerik = el("div", { class: "bos" }, r.neden || t("İkili dosya: içeriği gösterilmez."));
    else if (/\.(md|markdown)$/i.test(ad)) icerik = mdCiz(r.metin);
    else icerik = el("div", { class: "md" }, el("pre", { style: "white-space:pre-wrap;border:0;background:none;padding:0" }, r.metin));
    return el("section", { class: "kutu" }, el("div", { class: "kutu-ust" }, simge("dosya"), el("strong", null, ad)), icerik);
  }

  // ── Geçmiş ──────────────────────────────────────────────────────────────
  const SATIR_Y = 44;
  const SERIT_G = 14;
  const RENKLER = ["#7c6cf2", "#3fb950", "#58a6ff", "#d29922", "#f778ba", "#39c5cf", "#f0883e", "#a371f7", "#56d364", "#ff7b72"];

  // seritler: her kaydın grafikteki şeridini ve satırının üst/alt
  // yarısındaki çizgileri hesaplar (kayıtlar çocuklardan önce gelir).
  function seritler(kayitlar) {
    const serit = [];
    const out = [];
    for (const k of kayitlar) {
      const once = serit.slice();
      let i = serit.indexOf(k.hash);
      if (i < 0) { i = serit.indexOf(null); if (i < 0) { i = serit.length; serit.push(null); } }
      const gelen = [];
      serit.forEach((h, j) => { if (h === k.hash) gelen.push(j); });
      for (const j of gelen) serit[j] = null;
      const ebeveynler = k.ebeveynler || [];
      const giden = [];
      if (ebeveynler.length) {
        const var0 = serit.indexOf(ebeveynler[0]);
        if (var0 >= 0 && var0 !== i) giden.push(var0); else { serit[i] = ebeveynler[0]; giden.push(i); }
        for (const e of ebeveynler.slice(1)) {
          let j = serit.indexOf(e);
          if (j < 0) { j = serit.indexOf(null); if (j < 0) { j = serit.length; serit.push(null); } serit[j] = e; }
          giden.push(j);
        }
      }
      while (serit.length && serit[serit.length - 1] === null) serit.pop();
      out.push({ i, once, sonra: serit.slice(), gelen, giden });
    }
    return out;
  }

  function grafikSvg(satirlar) {
    let enGenis = 1;
    for (const s of satirlar) enGenis = Math.max(enGenis, s.once.length, s.sonra.length, s.i + 1);
    enGenis = Math.min(enGenis, 16);
    const x = (j) => 10 + j * SERIT_G;
    const yollar = [];
    satirlar.forEach((s, r) => {
      const y0 = r * SATIR_Y;
      const yo = y0 + SATIR_Y / 2;
      const y1 = y0 + SATIR_Y;
      s.once.forEach((h, j) => {
        if (h == null || j >= 16) return;
        const renk = RENKLER[j % RENKLER.length];
        if (s.gelen.includes(j)) yollar.push(svg("path", { d: `M${x(j)} ${y0} C${x(j)} ${yo - 8} ${x(s.i)} ${yo - 12} ${x(s.i)} ${yo}`, stroke: renk }));
        else if (s.sonra[j] === h) yollar.push(svg("path", { d: `M${x(j)} ${y0} V${y1}`, stroke: renk }));
      });
      s.giden.forEach((j) => {
        if (j >= 16) return;
        const renk = RENKLER[j % RENKLER.length];
        yollar.push(svg("path", { d: j === s.i ? `M${x(j)} ${yo} V${y1}` : `M${x(s.i)} ${yo} C${x(s.i)} ${yo + 12} ${x(j)} ${y1 - 8} ${x(j)} ${y1}`, stroke: renk }));
      });
      s.sonra.forEach((h, j) => {
        if (h == null || j >= 16 || s.giden.includes(j) || s.once[j] === h) return;
        // ara satırda yeni açılan (sonraki kayıtları bekleyen) şerit
        yollar.push(svg("path", { d: `M${x(j)} ${yo} V${y1}`, stroke: RENKLER[j % RENKLER.length] }));
      });
    });
    const noktalar = satirlar.map((s, r) => svg("circle", { cx: x(Math.min(s.i, 15)), cy: r * SATIR_Y + SATIR_Y / 2, r: 4.5, fill: "var(--zemin)", stroke: RENKLER[s.i % RENKLER.length], "stroke-width": "2.2" }));
    const g = 20 + (enGenis - 1) * SERIT_G;
    const s = svg("svg", { class: "grafik", width: g, height: satirlar.length * SATIR_Y, fill: "none", "stroke-width": "2", "stroke-linecap": "round" }, yollar, noktalar);
    return { svg: s, genislik: g };
  }

  async function gecmisCiz(kap, guncel) {
    const G = D.gecmis;
    kap.replaceChildren(yukleniyor());
    const veri = await iste("grafik", { sinir: 400 });
    if (!guncel()) return;
    G.liste = veri.kayitlar;
    if (!veri.kayitlar.length) {
      kap.replaceChildren(el("div", { class: "kutu" }, el("div", { class: "bos" }, el("h3", null, t("Henüz kayıt yok.")))));
      return;
    }
    if (!G.secili || !veri.kayitlar.some((k) => k.hash === G.secili)) {
      if (G.secili) {
        // Grafikte olmayan (eski) bir kayıt: ayrıntısı yine gösterilir.
      } else G.secili = veri.kayitlar[0].hash;
    }
    const p = D.proje;
    const rozetler = (h) => [
      ...p.dallar.filter((d) => d.kayit === h).map((d) => el("span", { class: "rozet dal" + (d.ad === p.dal ? " etkin" : "") }, "⎇ " + d.ad)),
      ...p.etiketler.filter((e) => e.kayit === h).map((e) => el("span", { class: "rozet etiket" }, "◆ " + e.ad)),
    ];
    const hesap = seritler(veri.kayitlar);
    const { svg: grafik, genislik } = grafikSvg(hesap);
    const ayrintiKap = el("div");
    const satirlar = veri.kayitlar.map((k) => {
      const imza = k.imza === "gecerli" ? el("span", { class: "imza-iyi", title: t("İmza geçerli") }, "✓") : k.imza === "gecersiz" ? el("span", { class: "imza-kotu", title: t("İmza geçersiz") }, "✗") : null;
      const satir = el("div", { class: "kayit-satiri" + (k.hash === G.secili ? " secili" : ""), role: "button", tabindex: "0", "data-hash": k.hash,
        on: { click: () => sec(k.hash), keydown: (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); sec(k.hash); } } } },
      el("div", { class: "grafik-yer", style: `width:${genislik}px` }),
      el("div", { class: "bilgi" },
        el("div", { class: "ust-yazi" }, rozetler(k.hash), el("span", { class: "mesaj", title: k.mesaj }, k.mesaj)),
        el("div", { class: "alt-yazi" }, imza, imza ? " " : null, k.yazar, " · ", el("span", { class: "kod-yazi" }, kisa(k.hash)), " · ", zaman(k.ts))));
      return satir;
    });
    const liste = el("div", { class: "kayit-listesi" }, grafik, satirlar);
    function sec(hash) {
      G.secili = hash;
      G.dosya = "";
      for (const s of satirlar) s.classList.toggle("secili", s.dataset.hash === hash);
      ayrintiCiz(ayrintiKap, guncel);
    }
    kap.replaceChildren(el("div", { class: "gecmis" },
      el("section", { class: "kutu" },
        el("div", { class: "kutu-ust" }, simge("gecmis"), el("strong", null, t("Kayıtlar")), el("span", { class: "soluk" }, sayi(veri.kayitlar.length) + (veri.sinirli ? "+" : "")),
          el("div", { class: "bosluk" }), el("span", { class: "soluk" }, t("Bütün dallar"))),
        liste),
      ayrintiKap));
    const secili = liste.querySelector(".kayit-satiri.secili");
    if (secili) secili.scrollIntoView({ block: "nearest" });
    await ayrintiCiz(ayrintiKap, guncel);
  }

  async function ayrintiCiz(kap, guncel) {
    const G = D.gecmis;
    const hash = G.secili;
    kap.replaceChildren(yukleniyor());
    const k = await iste("kayit", { kayit: hash });
    if (!guncel() || G.secili !== hash) return;
    // Açıklama ✓/✗ işaretini kendisi taşır (bkz. imzaDurumAciklamasi).
    const imza = el("span", { class: k.imza === "gecerli" ? "imza-iyi" : k.imza === "gecersiz" ? "imza-kotu" : "soluk" }, k.imzaAciklama);
    const ebeveynler = (k.ebeveynler || []).map((e, i) => [i ? " " : null, el("button", { class: "hash", on: { click: () => { G.secili = e; G.dosya = ""; govdeCiz(); } } }, kisa(e))]);
    const farkKap = el("div");
    const dosyaDugmeleri = k.dosyalar.map((d) => {
      const [harf, sinif] = d.tip === "+" ? ["A", "tip-ekle"] : d.tip === "-" ? ["D", "tip-sil"] : ["M", "tip-deg"];
      return el("button", { class: G.dosya === d.yol ? "secili" : "", "data-yol": d.yol, on: { click: () => dosyaSec(d.yol) } },
        el("span", { class: "tip " + sinif }, harf), el("span", { class: "kod-yazi" }, d.yol));
    });
    function dosyaSec(yol) {
      G.dosya = yol;
      for (const b of dosyaDugmeleri) b.classList.toggle("secili", b.dataset.yol === yol);
      farkCiz(farkKap, hash, yol, guncel);
    }
    kap.replaceChildren(
      el("section", { class: "kutu kayit-ayrinti" },
        el("div", { class: "baslik-satir" }, el("h2", null, k.baslik), k.govde ? el("pre", { class: "govde-mesaj" }, k.govde) : null),
        el("dl", { class: "kv" },
          el("dt", null, t("Kayıt")), el("dd", null, el("button", { class: "hash", title: t("Kopyala"), on: { click: (e) => kopyala(k.hash, null, null) } }, k.hash)),
          el("dt", null, t("Yazar")), el("dd", null, k.yazar),
          el("dt", null, t("Tarih")), el("dd", null, tamZaman(k.ts)),
          ebeveynler.length ? [el("dt", null, t("Ebeveynler")), el("dd", null, ebeveynler)] : null,
          el("dt", null, t("İmza")), el("dd", null, imza)),
        el("div", { class: "kutu-ust" }, el("strong", null, t("Değişen dosyalar")), el("span", { class: "soluk" }, sayi(k.dosyalar.length)),
          el("div", { class: "bosluk" }),
          el("button", { class: "dugme", on: { click: () => kodaGit(k.hash) } }, simge("kod"), t("Bu kayıtta gözat"))),
        k.dosyalar.length ? el("div", { class: "dosya-listesi" }, dosyaDugmeleri) : el("div", { class: "bos" }, t("Bu kayıt dosya değiştirmedi."))),
      farkKap);
    if (G.dosya && k.dosyalar.some((d) => d.yol === G.dosya)) await farkCiz(farkKap, hash, G.dosya, guncel);
    else if (k.dosyalar.length === 1) dosyaSec(k.dosyalar[0].yol);
  }

  async function farkCiz(kap, hash, yol, guncel) {
    const G = D.gecmis;
    kap.replaceChildren(el("div", { class: "kutu", style: "margin-top:16px" }, yukleniyor()));
    const f = await iste("fark", { kayit: hash, yol });
    if (!guncel() || G.secili !== hash || G.dosya !== yol) return;
    const kutu = farkKutusu(f, yol);
    kutu.style.marginTop = "16px";
    kap.replaceChildren(kutu);
  }

  // farkKutusu: bir dosyanın farkı (yan yana ya da birleşik). ek.yorumlar
  // (yeni satır no → yorumlar), ek.yorumYaz(satir) ve ek.form (açık satır
  // yorumu formu: satir, eleman) birleştirme isteklerinin satır yorumlarıdır;
  // ek.ust farkın üstüne konur.
  function farkKutusu(f, yol, ek) {
    ek = ek || {};
    let ekl = 0, sil = 0;
    for (const s of f.satirlar) { if (s.t === "+") ekl++; else if (s.t === "-") sil++; }
    const tablo = el("div", { class: "kod-kap" });
    const ciz = () => tablo.replaceChildren(f.ikili ? el("div", { class: "bos" }, t("İkili dosya: içeriği gösterilmez."))
      : !f.satirlar.length ? el("div", { class: "bos" }, t("Değişiklik yok."))
      : farkGorunumu() === "yan" ? yanYanaFark(f.satirlar, yol, ek) : birlesikFark(f.satirlar, yol, ek));
    const secim = el("div", { class: "dugme-grubu fark-secimi" },
      ["yan", "birlesik"].map((g) => el("button", { class: "dugme" + (D.farkGorunum === g ? " secili" : ""), "data-g": g,
        on: { click: () => { D.farkGorunum = g; for (const b of secim.children) b.classList.toggle("secili", b.dataset.g === g); ciz(); } } },
      g === "yan" ? t("Yan yana") : t("Birleşik"))));
    ciz();
    return el("section", { class: "kutu" },
      el("div", { class: "kutu-ust" }, simge("dosya"), el("strong", { class: "kod-yazi kirp" }, yol),
        el("span", { class: "fark-ozet" }, el("span", { class: "ekle" }, "+" + ekl), " ", el("span", { class: "sil" }, "−" + sil)),
        el("div", { class: "bosluk" }), secim),
      ek.ust || null,
      tablo,
      f.kirpildi ? el("div", { class: "uyari-satir" }, t("Fark çok büyük: yalnızca başı gösteriliyor.")) : null);
  }

  // gorunurSatirlar: değişmeyen uzun bölümleri katlanacak biçimde işaretler
  // (değişen satırlar, çevreleri ve ac(i) doğru olan satırlar görünür).
  function gorunurSatirlar(satirlar, baglam, ac) {
    const n = satirlar.length;
    const goster = new Uint8Array(n);
    satirlar.forEach((s, i) => {
      if (s.t !== " ") for (let j = Math.max(0, i - baglam); j <= Math.min(n - 1, i + baglam); j++) goster[j] = 1;
      if (ac && ac(i)) goster[i] = 1;
    });
    return goster;
  }

  // Satır yorumları: yeni satır no'su n olan satırın altına yorumları ve
  // açık formu koyan satırlar.
  function satirEkleri(ek, n, sutun) {
    if (!n) return [];
    const out = [];
    const yorumlar = ek.yorumlar && ek.yorumlar.get(n);
    if (yorumlar) out.push(el("tr", { class: "yorum-satiri" }, el("td", { colspan: String(sutun) }, yorumlar.map((y) => satirYorumu(y)))));
    if (ek.form && ek.form.satir === n) out.push(el("tr", { class: "yorum-satiri" }, el("td", { colspan: String(sutun) }, ek.form.eleman)));
    return out;
  }

  // noHucresi: yeni satırın numarası; yorumlanabiliyorsa tıklanınca satır
  // yorumu formu açılır.
  function noHucresi(n, sinif, ek) {
    if (!n || !ek.yorumYaz) return el("td", { class: "no " + (sinif || "") }, n ? String(n) : "");
    return el("td", { class: "no yorumlanir " + (sinif || "") },
      el("button", { title: t("Satıra yorum yaz"), "aria-label": t("Satıra yorum yaz"), on: { click: () => ek.yorumYaz(n) } }, String(n)));
  }

  function satirParcalari(metin, dilAdi) {
    const p = Vurgu.vurgula(metin, dilAdi)[0] || [];
    return p.map(([s, m]) => (s ? el("span", { class: "v-" + s }, m) : m));
  }

  function katliSatir(sayisi, sutun, ac) {
    return el("tr", { class: "katli", on: { click: ac } }, el("td", { colspan: String(sutun) }, "⋯ " + tf("%d değişmeyen satır", sayisi)));
  }

  function birlesikFark(satirlar, yol, ek) {
    ek = ek || {};
    const dilAdi = Vurgu.dilBul(yol);
    const govde = el("tbody");
    let eski = 0, yeni = 0;
    const satirlarNo = satirlar.map((s) => {
      if (s.t !== "+") eski++;
      if (s.t !== "-") yeni++;
      return [s.t === "+" ? "" : eski, s.t === "-" ? "" : yeni];
    });
    const ekli = (i) => { const n = satirlarNo[i][1]; return !!n && ((ek.yorumlar && ek.yorumlar.has(n)) || (ek.form && ek.form.satir === n)); };
    const goster = gorunurSatirlar(satirlar, 3, ekli);
    const satirCiz = (i) => {
      const s = satirlar[i];
      const sinif = s.t === "+" ? "ekle" : s.t === "-" ? "sil" : "";
      return [el("tr", { class: sinif }, el("td", { class: "no" }, String(satirlarNo[i][0])), noHucresi(satirlarNo[i][1], "", ek),
        el("td", { class: "isaret" }, s.t === " " ? "" : s.t === "-" ? "−" : "+"), el("td", null, satirParcalari(s.m, dilAdi))),
      ...satirEkleri(ek, satirlarNo[i][1], 4)];
    };
    let i = 0;
    while (i < satirlar.length) {
      if (goster[i] || satirlar.length < 12) { govde.append(...satirCiz(i)); i++; continue; }
      let j = i;
      while (j < satirlar.length && !goster[j]) j++;
      const bas = i, son = j;
      const k = katliSatir(son - bas, 4, () => { const parca = []; for (let x = bas; x < son; x++) parca.push(...satirCiz(x)); k.replaceWith(...parca); });
      govde.append(k);
      i = j;
    }
    return el("table", { class: "fark-tablo" }, el("colgroup", null, el("col", { style: "width:52px" }), el("col", { style: "width:52px" }), el("col", { style: "width:18px" }), el("col")), govde);
  }

  function yanYanaFark(satirlar, yol, ek) {
    ek = ek || {};
    const dilAdi = Vurgu.dilBul(yol);
    // Satırları sıralara çevir: değişmeyen satır iki yanda; bir silme bloğu
    // ardından gelen ekleme bloğuyla yan yana eşlenir.
    const siralar = [];
    let eski = 0, yeni = 0, i = 0;
    while (i < satirlar.length) {
      const s = satirlar[i];
      if (s.t === " ") { eski++; yeni++; siralar.push({ sol: [eski, s.m], sag: [yeni, s.m], degisti: false }); i++; continue; }
      const silinen = [], eklenen = [];
      while (i < satirlar.length && satirlar[i].t === "-") silinen.push(satirlar[i++].m);
      while (i < satirlar.length && satirlar[i].t === "+") eklenen.push(satirlar[i++].m);
      for (let j = 0; j < Math.max(silinen.length, eklenen.length); j++) {
        siralar.push({
          sol: j < silinen.length ? [++eski, silinen[j]] : null,
          sag: j < eklenen.length ? [++yeni, eklenen[j]] : null,
          degisti: true,
        });
      }
    }
    const ekli = (i) => { const n = siralar[i].sag && siralar[i].sag[0]; return !!n && ((ek.yorumlar && ek.yorumlar.has(n)) || (ek.form && ek.form.satir === n)); };
    const goster = gorunurSatirlar(siralar.map((r) => ({ t: r.degisti ? "~" : " " })), 3, ekli);
    const yan = (h, sinif, yeniMi) => h
      ? [yeniMi ? noHucresi(h[0], sinif, ek) : el("td", { class: "no " + sinif }, String(h[0])), el("td", { class: sinif }, satirParcalari(h[1], dilAdi))]
      : [el("td", { class: "no bos-hucre" }), el("td", { class: "bos-hucre" })];
    const siraCiz = (r) => {
      const sol = yan(r.sol, r.degisti && r.sol ? "sil" : "", false);
      const sag = yan(r.sag, r.degisti && r.sag ? "ekle" : "", true);
      sag[0].classList.add("orta");
      return [el("tr", null, sol, sag), ...satirEkleri(ek, r.sag && r.sag[0], 4)];
    };
    const govde = el("tbody");
    let k = 0;
    while (k < siralar.length) {
      if (goster[k] || siralar.length < 12) { govde.append(...siraCiz(siralar[k])); k++; continue; }
      let j = k;
      while (j < siralar.length && !goster[j]) j++;
      const bas = k, son = j;
      const kat = katliSatir(son - bas, 4, () => { const parca = []; for (let x = bas; x < son; x++) parca.push(...siraCiz(siralar[x])); kat.replaceWith(...parca); });
      govde.append(kat);
      k = j;
    }
    return el("table", { class: "fark-tablo" }, el("colgroup", null, el("col", { style: "width:52px" }), el("col"), el("col", { style: "width:52px" }), el("col")), govde);
  }

  // ── Etkinlik ────────────────────────────────────────────────────────────
  async function etkinlikCiz(kap, guncel) {
    kap.replaceChildren(yukleniyor());
    const e = await iste("etkinlik");
    if (!guncel()) return;
    const yil = e.gunler.reduce((a, b) => a + b, 0);
    const kart = (n, ad) => el("div", { class: "kart" }, el("div", { class: "sayi" }, sayi(n)), el("div", { class: "ad" }, ad));
    const kartlar = el("div", { class: "kartlar" },
      kart(e.toplamKayit, t("Kayıt")), kart(e.katkilar.length, t("Katkıda bulunan")), kart(e.dal, t("Dal")), kart(e.etiket, t("Etiket")),
      kart(e.acikSorun, t("Açık sorun")), kart(e.acikIstek, t("Açık istek")), kart(e.surum, t("Sürüm")));
    const isi = el("section", { class: "kutu" },
      el("div", { class: "kutu-ust" }, simge("etkinlik"), el("strong", null, tf("Son bir yılda %d kayıt", yil))),
      el("div", { class: "isi-kap" }, isiHaritasi(e.baslangic, e.gunler)),
      el("div", { class: "isi-alt" }, t("Az"), [0, 1, 2, 3, 4].map((d) => el("i", { style: "background:" + isiRengi(d) })), t("Çok")));
    const enCok = Math.max(1, ...e.katkilar.map((k) => k.kayit));
    const katkilar = el("section", { class: "kutu" },
      el("div", { class: "kutu-ust" }, el("strong", null, t("Katkıda bulunanlar"))),
      e.katkilar.length ? e.katkilar.map((k) => el("div", { class: "katki" },
        el("div", { style: "min-width:0" }, el("div", null, el("strong", null, k.ad)),
          el("div", { class: "soluk ozet" }, tf("%d kayıt", k.kayit) + " · " + tf("%d dosya", k.dosya), " · ", zaman(k.son))),
        el("span", { class: "soluk kod-yazi" }, sayi(k.kayit)),
        el("div", { class: "cubuk" }, el("span", { style: `width:${Math.round(100 * k.kayit / enCok)}%` })))) : el("div", { class: "bos" }, t("Henüz kayıt yok.")));
    const simgeTuru = { kayit: "gecmis", sorun: "sorun", istek: "istek", surum: "surum" };
    const akis = el("section", { class: "kutu" },
      el("div", { class: "kutu-ust" }, el("strong", null, t("Son etkinlik"))),
      e.akis.length ? e.akis.map((a) => el("div", { class: "akis-satiri" }, simge(simgeTuru[a.tur] || "etkinlik"),
        el("div", { class: "metin" }, a.tur === "kayit" ? el("button", { class: "hash", on: { click: () => kayidaGit(a.kimlik) } }, kisa(a.kimlik)) : null, a.tur === "kayit" ? " " : null, a.metin),
        el("span", { class: "zaman" }, zaman(a.ts)))) : el("div", { class: "bos" }, t("Henüz etkinlik yok.")));
    kap.replaceChildren(kartlar, isi, el("div", { class: "iki-sutun", style: "margin-top:16px" }, akis, katkilar),
      e.sinirli ? el("p", { class: "soluk" }, t("Çok sayıda kayıt var: sayılar en yeni kayıtlardan.")) : null);
  }

  function isiRengi(d) {
    return d === 0 ? "var(--yuzey-2)" : `color-mix(in srgb, var(--iyi) ${[0, 35, 55, 78, 100][d]}%, var(--yuzey-2))`;
  }

  function isiHaritasi(baslangic, gunler) {
    const [y, a, g] = baslangic.split("-").map(Number);
    const bas = new Date(y, a - 1, g);
    const enCok = Math.max(0, ...gunler);
    const duzey = (n) => (n <= 0 ? 0 : enCok <= 4 ? Math.min(4, n) : Math.min(4, Math.ceil((n / enCok) * 4)));
    const H = 11, B = 3, SOL = 30, UST = 16;
    const haftalar = Math.ceil(gunler.length / 7);
    let ay;
    let gunAd;
    try {
      ay = new Intl.DateTimeFormat(dil(), { month: "short" });
      gunAd = new Intl.DateTimeFormat(dil(), { weekday: "short" });
    } catch { ay = { format: (d) => String(d.getMonth() + 1) }; gunAd = { format: () => "" }; }
    const tarih = (() => { try { return new Intl.DateTimeFormat(dil(), { dateStyle: "medium" }); } catch { return { format: (d) => d.toDateString() }; } })();
    const ogeler = [];
    let sonAy = -1;
    for (let w = 0; w < haftalar; w++) {
      const ilk = new Date(bas.getFullYear(), bas.getMonth(), bas.getDate() + w * 7);
      if (ilk.getMonth() !== sonAy && (w === 0 ? ilk.getDate() <= 7 : true)) {
        if (w < haftalar - 1 || sonAy === -1) ogeler.push(svg("text", { x: SOL + w * (H + B), y: 10 }, ay.format(ilk)));
        sonAy = ilk.getMonth();
      }
      for (let d = 0; d < 7; d++) {
        const i = w * 7 + d;
        if (i >= gunler.length) break;
        const gun = new Date(bas.getFullYear(), bas.getMonth(), bas.getDate() + i);
        ogeler.push(svg("rect", { class: "gun", x: SOL + w * (H + B), y: UST + d * (H + B), width: H, height: H, rx: 2, fill: isiRengi(duzey(gunler[i])) },
          svg("title", null, tf("%d kayıt", gunler[i]) + " · " + tarih.format(gun))));
      }
    }
    [0, 2, 4].forEach((d) => {
      const gun = new Date(bas.getFullYear(), bas.getMonth(), bas.getDate() + d);
      ogeler.push(svg("text", { x: 0, y: UST + d * (H + B) + 9 }, gunAd.format(gun)));
    });
    return svg("svg", { class: "isi", width: SOL + haftalar * (H + B), height: UST + 7 * (H + B), role: "img", "aria-label": t("Kayıt ısı haritası") }, ogeler);
  }

  // ── Ayarlar ──────────────────────────────────────────────────────────────
  function klasigeGec(sekme) { A.send({ tur: "klasik", sekme }); }

  function ayarlarCiz(kap) {
    const p = D.proje;
    const tr = dil() === "tr";
    const kur = tr ? "deltax and-uzak kur" : "deltax and-remote install";
    const satir = (ad, deger) => el("div", { class: "ayar-satiri" }, el("div", { class: "ad" }, ad), el("div", { class: "deger" }, deger));
    const komut = (metin) => {
      const pre = el("pre", { class: "komut" }, metin);
      const d = el("button", { class: "dugme", title: t("Kopyala"), on: { click: () => kopyala(metin, d, null) } }, simge("kopyala"));
      return el("div", { style: "display:flex;gap:8px;align-items:flex-start" }, el("div", { style: "flex:1;min-width:0" }, pre), d);
    };
    kap.replaceChildren(
      el("section", { class: "kutu" },
        el("div", { class: "kutu-ust" }, el("strong", null, t("Proje"))),
        satir(t("Proje adresi"), p.adres ? komut(p.adres) : "—"),
        satir(t("Etkin dal"), el("span", { class: "rozet dal etkin" }, "⎇ " + p.dal)),
        satir(t("Dallar"), sayi(p.dallar.length)),
        satir(t("Etiketler"), sayi(p.etiketler.length)),
        satir(t("Üyeler"), sayi(p.uye)),
        satir(t("İmza kuralı"), p.imzaKurali ? t("Grupta yalnızca imzalı kayıtlar kabul edilir.") : t("İmzasız kayıtlar da kabul edilir."))),
      dalKorumaBolumu(p, satir),
      el("section", { class: "kutu" },
        el("div", { class: "kutu-ust" }, el("strong", null, t("Git ile çalış"))),
        el("div", { class: "ayar-satiri" }, el("div", { class: "deger" },
          el("p", { style: "margin:0 0 8px" }, t("Projeyi git ile klonlamak için önce git köprüsünü kur, sonra adresi kullan:")),
          komut(kur), el("div", { style: "height:8px" }), komut("git clone " + (p.adres || ""))))),
      el("section", { class: "kutu" },
        el("div", { class: "kutu-ust" }, el("strong", null, t("Yönet"))),
        el("div", { class: "ayar-satiri" }, el("div", { class: "deger" }, t("Dalları, uzakları ve çalışma klasöründeki dosyaları klasik görünümde yönetebilirsin.")),
          el("div", { class: "dugme-satiri", style: "margin:0" },
            el("button", { class: "dugme", on: { click: () => klasigeGec("dallar") } }, simge("dal"), t("Dallar")),
            el("button", { class: "dugme", on: { click: () => klasigeGec("uzak") } }, t("Uzak")),
            el("button", { class: "dugme", on: { click: () => klasigeGec("dosyalar") } }, simge("dosya"), t("Dosyalar"))))));
  }

  // dalKorumaBolumu: korunan dallar ve (yetkiliyse) yeni koruma. Düğmeler
  // AND diyaloğunu açar (bkz. dal_koruma_ekran.go).
  function dalKorumaBolumu(p, satir) {
    const korunan = new Set(p.korumalar.map((k) => k.dal));
    const korumasiz = p.dallar.filter((d) => !korunan.has(d.ad));
    let secilen = korumasiz.length ? korumasiz[0].ad : "";
    const ac = (dal) => islem("dalKoruma", { deger: dal });
    const satirlar = p.korumalar.length
      ? p.korumalar.map((k) => satir(el("span", { class: "rozet dal" }, "⎇ " + k.dal),
        el("div", { style: "display:flex;gap:8px;align-items:center;flex-wrap:wrap" },
          el("span", { style: "flex:1;min-width:0" }, k.metin),
          el("button", { class: "dugme kucuk eylem", on: { click: () => ac(k.dal) } }, simge("kilit"), p.korumaYetkisi ? t("Düzenle") : t("Ayrıntı")))))
      : [el("div", { class: "ayar-satiri" }, el("div", { class: "deger" }, t("Korunan dal yok. Korunan dal silinemez ve geçmişi yeniden yazılamaz; istersen değişiklikler ona yalnızca onaylı birleştirme istekleriyle girer.")))];
    const yeni = p.korumaYetkisi && korumasiz.length ? el("div", { class: "ayar-satiri" },
      el("div", { class: "ad" }, t("Dalı koru")),
      el("div", { class: "deger", style: "display:flex;gap:8px;align-items:center;flex-wrap:wrap" },
        el("select", { class: "secim", "aria-label": t("Dal"), on: { change: (e) => { secilen = e.target.value; } } },
          korumasiz.map((d) => el("option", { value: d.ad }, "⎇ " + d.ad))),
        el("button", { class: "dugme eylem", on: { click: () => ac(secilen) } }, simge("kilit"), t("Koru")))) : null;
    return el("section", { class: "kutu" }, el("div", { class: "kutu-ust" }, el("strong", null, t("Dal koruması"))), satirlar, yeni);
  }

  // ── Ortak parçalar (konular, sürümler) ───────────────────────────────────
  // ton: bir adın her yerde aynı kalan rengi (etiket ve avatar).
  function ton(s) {
    let h = 0;
    for (const c of String(s || "")) h = (h * 31 + c.codePointAt(0)) >>> 0;
    return h % 360;
  }
  const avatar = (ad) => el("span", { class: "avatar", style: "--ton:" + ton(ad), "aria-hidden": "true" },
    (String(ad || "?").trim().charAt(0) || "?").toLocaleUpperCase(dil()));
  const etiketCipi = (ad) => el("span", { class: "cip", style: "--ton:" + ton(ad) }, ad);
  const imzaIsareti = (imza) => imza === "gecerli" ? el("span", { class: "imza-iyi", title: t("İmza geçerli") }, "✓")
    : imza === "gecersiz" ? el("span", { class: "imza-kotu", title: t("İmza geçersiz") }, "✗") : null;
  const hashDugmesi = (h) => el("button", { class: "hash", title: t("Kaydı geçmişte göster"), on: { click: () => kayidaGit(h) } }, kisa(h));
  const durumAdi = (d) => (d === "kapali" ? t("kapalı") : d === "birlesti" ? t("birleşti") : t("açık"));
  function durumSimgesi(k) {
    const ad = k.durum === "birlesti" ? "istek" : k.durum === "kapali" ? (k.tur === "istek" ? "kapat" : "tamam") : (k.tur === "istek" ? "istek" : "sorun");
    return simge(ad, "durum-simge durum-" + k.durum + " tur-" + k.tur);
  }
  const durumRozeti = (k) => el("span", { class: "durum-rozeti durum-" + k.durum + " tur-" + k.tur }, durumSimgesi(k), durumAdi(k.durum));
  const geriBaglanti = (ad, f) => el("button", { class: "geri-baglanti", on: { click: f } }, "← ", ad);
  const bosKutu = (...satirlar) => el("section", { class: "kutu" }, el("div", { class: "bos" }, satirlar));

  function kodaGit(ref) {
    D.kod = { ref, klasor: "", dosya: "" };
    D.sekme = "kod";
    sekmeBildir("kod");
    ustCiz();
    govdeCiz();
  }

  function kayitListesi(kayitlar) {
    return el("div", { class: "kayit-ozetleri" }, kayitlar.map((k) => el("div", { class: "kayit-ozeti" },
      hashDugmesi(k.hash), el("span", { class: "mesaj", title: k.mesaj }, k.mesaj),
      el("span", { class: "soluk" }, k.yazar, " · ", zaman(k.ts)))));
  }

  // ── Değişiklikler ───────────────────────────────────────────────────────
  async function degisikliklerCiz(kap, guncel) {
    const S = D.degisiklik;
    if (!kap.firstChild) kap.replaceChildren(yukleniyor());
    const v = await iste("degisiklikler");
    if (!guncel()) return;
    if (!v.yuklendi) {
      // Durum hesaplanıyor: gelince proje özeti değişir, sekme yenilenir.
      kap.replaceChildren(yukleniyor());
      return;
    }
    const p = D.proje;
    if (S.secili && !v.dosyalar.some((d) => d.yol === S.secili)) S.secili = "";
    if (!S.secili && v.dosyalar.length) S.secili = v.dosyalar[0].yol;
    const satirlar = v.dosyalar.map((d) => {
      const [harf, sinif] = d.tip === "+" ? ["A", "tip-ekle"] : d.tip === "-" ? ["D", "tip-sil"] : ["M", "tip-deg"];
      return el("div", { class: "degisiklik-satiri" + (S.secili === d.yol ? " secili" : "") },
        el("button", { class: "dosya-adi", title: d.yol, on: { click: () => { S.secili = d.yol; govdeCiz(true); } } },
          el("span", { class: "tip " + sinif }, harf), el("span", { class: "kod-yazi kirp" }, d.yol)),
        d.hazir ? el("span", { class: "rozet iyi" }, t("hazır")) : null,
        d.cakisma ? el("span", { class: "rozet " + (d.isaretli ? "hata" : "uyari") }, t("çakışma")) : null,
        el("div", { class: "satir-dugmeleri" },
          d.isaretli ? el("button", { class: "dugme kucuk birincil eylem", on: { click: () => { S.secili = d.yol; govdeCiz(true); } } }, t("Çöz")) : null,
          d.cakisma ? el("button", { class: "dugme kucuk eylem", on: { click: () => islem("uzaktakiniAl", { deger: d.yol }) } }, t("Uzaktakini al")) : null,
          el("button", { class: "dugme kucuk eylem", on: { click: () => islem(d.hazir ? "hazirliktanCikar" : "hazirla", { deger: d.yol }) } },
            d.hazir ? t("Çıkar") : t("Hazırla")),
          el("button", { class: "simge-dugme tehlike eylem", title: t("Geri al"), "aria-label": t("Geri al"), on: { click: () => islem("geriAl", { deger: d.yol }) } }, simge("geri"))));
    });
    const notlar = [];
    if (v.birlesme) {
      notlar.push(el("div", { class: "bildirim " + (v.birlesmeHata ? "hata" : "iyi") }, v.birlesme,
        el("div", { class: "dugme-satiri" }, el("button", { class: "dugme tehlike eylem", on: { click: () => islem("birlesmeIptal") } }, t("İşlemi iptal et")))));
    }
    if (p.uzakYeni) notlar.push(el("div", { class: "bildirim" }, tf("Uzaklarda %d yeni kayıt var.", p.uzakYeni)));
    const liste = el("section", { class: "kutu" },
      el("div", { class: "kutu-ust" }, simge("degisiklik"), el("strong", null, t("Değişiklikler")), el("span", { class: "sayac" }, sayi(v.dosyalar.length)),
        el("div", { class: "bosluk" }),
        el("button", { class: "dugme kucuk eylem", on: { click: () => sekmeBildir("degisiklikler", true) } }, simge("yenile"), t("Yenile"))),
      v.dosyalar.length ? el("div", { class: "degisiklik-listesi" }, satirlar) : el("div", { class: "bos" }, t("Kaydedilecek değişiklik yok.")),
      v.sinirli ? el("div", { class: "uyari-satir" }, t("Çok sayıda değişiklik var: listenin başı gösteriliyor.")) : null,
      v.hazir ? el("div", { class: "ipucu" }, tf("%d dosya kayda hazır: kaydet yalnız bunları kaydeder.", v.hazir)) : null);
    const mesaj = taslakAlani("mesaj", { placeholder: t("Bu kayıtta ne değişti?"), "aria-label": t("Kayıt mesajı"), maxlength: "200" }, true, v.mesaj);
    const kaydet = () => islem("commitFormu", { degerler: { mesaj: mesaj.value } }, "mesaj");
    ctrlEnter(mesaj, kaydet, true);
    const kayit = el("section", { class: "kutu" },
      el("div", { class: "kutu-ust" }, el("strong", null, t("Kayıt mesajı")), el("span", { class: "rozet dal etkin" }, "⎇ " + v.dal)),
      el("div", { class: "kayit-formu" }, mesaj,
        el("div", { class: "dugme-satiri" },
          el("button", { class: "dugme birincil eylem", disabled: !v.dosyalar.length && !v.birlesme, on: { click: kaydet } }, simge("tamam"), t("Kaydet")),
          el("button", { class: "dugme eylem", disabled: !v.dosyalar.length, on: { click: () => islem("sakla") } }, t("Sakla")),
          el("button", { class: "dugme eylem", disabled: !v.saklanan, on: { click: () => islem("geriGetir") } }, tf("Saklananı geri getir (%d)", v.saklanan)))));
    let sag;
    if (!S.secili) sag = bosKutu(el("h3", null, t("Bir dosya seç")), el("div", null, t("Seçtiğin dosyanın son kayda göre farkı burada görünür.")));
    else {
      try {
        const yol = S.secili;
        const secilen = v.dosyalar.find((d) => d.yol === yol);
        if (secilen && secilen.isaretli) {
          const c = await iste("cakisma", { yol });
          if (!guncel()) return;
          sag = cakismaKutusu(S, c);
        } else {
          const f = await iste("calismaFarki", { yol });
          if (!guncel()) return;
          sag = farkKutusu(f, yol);
        }
      } catch (e) {
        if (!guncel()) return;
        sag = hataKutusu(e);
      }
    }
    kap.replaceChildren(...notlar, el("div", { class: "bolmeli" }, el("div", { class: "sol-sutun" }, liste, kayit), sag));
  }

  // cakismaKutusu, işaretli bir dosyanın görsel çakışma çözücüsüdür: her
  // çakışmada yerel ve uzak hâl yan yana; bir tarafı ya da ikisini seç, sonra
  // çözümü kaydet. Seçimler dosya ve bölge sayısı değişmedikçe korunur;
  // seçilmeyen çakışmalar işaretleriyle kalır.
  function cakismaKutusu(S, c) {
    if (!S.cozum || S.cozum.yol !== c.yol || S.cozum.secimler.length !== c.bolge) S.cozum = { yol: c.yol, secimler: new Array(c.bolge).fill("") };
    const sec = S.cozum.secimler;
    const kap = el("div");
    const ciz = () => {
      const cozulen = sec.filter(Boolean).length;
      let i = 0;
      const parcalar = c.parcalar.map((p, j) => {
        if (!p.cakisma) {
          // Uzun düz bölümlerin yalnızca çakışmalara komşu satırları görünür.
          const once = j > 0, sonra = j < c.parcalar.length - 1;
          const s = p.metin || [];
          const bas = sonra ? s.slice(-3) : [], son = once ? s.slice(0, 3) : [];
          const gizli = s.length - bas.length - son.length;
          const satirlar = gizli > 0 ? [...son, null, ...bas] : s;
          return el("div", { class: "cakisma-baglam kod-yazi" }, satirlar.map((x) => x === null
            ? el("div", { class: "soluk" }, tf("⋯ %d satır", gizli)) : el("div", null, x || "\u00a0")));
        }
        const n = i++;
        const secim = sec[n];
        const taraf = (ad, satirlar, deger) => el("div", { class: "cakisma-taraf" + (secim === deger || secim === "ikisi" ? " secili" : "") },
          el("div", { class: "cakisma-taraf-ust" }, el("strong", null, ad), el("div", { class: "bosluk" }),
            el("button", { class: "dugme kucuk eylem", "aria-pressed": String(secim === deger), on: { click: () => { sec[n] = secim === deger ? "" : deger; ciz(); } } }, t("Bunu al"))),
          el("div", { class: "kod-yazi cakisma-satirlar" }, satirlar.length ? satirlar.map((x) => el("div", null, x || "\u00a0")) : el("div", { class: "soluk" }, t("(boş)"))));
        return el("div", { class: "cakisma-bolge" + (secim ? " cozuldu" : "") },
          el("div", { class: "cakisma-bolge-ust" }, simge("sorun"), " ", el("strong", null, tf("Çakışma %d", n + 1)), el("div", { class: "bosluk" }),
            el("button", { class: "dugme kucuk eylem", "aria-pressed": String(secim === "ikisi"), on: { click: () => { sec[n] = secim === "ikisi" ? "" : "ikisi"; ciz(); } } }, t("İkisini de al"))),
          el("div", { class: "cakisma-yanyana" }, taraf(p.yerelAd, p.yerel || [], "yerel"), taraf(p.uzakAd, p.uzak || [], "uzak")));
      });
      kap.replaceChildren(el("section", { class: "kutu cakisma-kutusu" },
        el("div", { class: "kutu-ust" }, simge("sorun"), el("strong", { class: "kod-yazi kirp" }, c.yol), el("div", { class: "bosluk" }),
          el("span", { class: "soluk" }, tf("Çözülen çakışma: %d/%d", cozulen, c.bolge))),
        el("div", { class: "ipucu" }, t("Her çakışma için bir taraf seç; seçmediklerin işaretleriyle kalır. Bütün dosyalar çözülünce kaydet.")),
        parcalar,
        el("div", { class: "dugme-satiri" }, el("div", { class: "bosluk" }),
          el("button", { class: "dugme birincil eylem", disabled: !cozulen, on: { click: () => islem("cakismaFormu", { degerler: { yol: c.yol, bolge: String(c.bolge), secimler: sec.join(",") } }) } }, simge("tamam"), t("Çözümü kaydet")))));
    };
    ciz();
    return kap;
  }

  // ── Sorunlar ve çekme istekleri ─────────────────────────────────────────
  const konuTuru = () => (D.sekme === "istekler" ? "istek" : "sorun");

  function konuyuAc(tur, id) {
    const S = D.konu[tur];
    Object.assign(S, { secili: id, bolum: "konusma", dosya: "", satirFormu: null });
    A.send({ tur: "ac", konu: id });
    govdeCiz();
  }

  async function konularCiz(kap, guncel) {
    const tur = konuTuru();
    const S = D.konu[tur];
    if (S.secili) return konuCiz(kap, guncel, tur);
    if (!kap.firstChild) kap.replaceChildren(yukleniyor());
    const v = await iste("konular", { konuTuru: tur });
    if (!guncel()) return;
    const listeKap = el("div");
    const ara = taslakAlani("ara:" + tur, { type: "search", class: "arama", placeholder: t("Ara…"), "aria-label": t("Ara…") }, true, S.ara);
    ara.addEventListener("input", () => { S.ara = ara.value; listeCiz(); });
    const etiketSec = el("select", { class: "secim", "aria-label": t("Tüm etiketler"), on: { change: (e) => { S.etiket = e.target.value; listeCiz(); } } },
      el("option", { value: "" }, t("Tüm etiketler")), v.etiketler.map((e) => el("option", { value: e }, e)));
    if (!v.etiketler.includes(S.etiket)) S.etiket = "";
    etiketSec.value = S.etiket;
    const kimSec = el("select", { class: "secim", "aria-label": t("Herkes"), on: { change: (e) => { S.kim = e.target.value; listeCiz(); } } },
      el("option", { value: "" }, t("Herkes")), el("option", { value: "bana" }, t("Bana atananlar")), el("option", { value: "benim" }, t("Benim açtıklarım")));
    kimSec.value = S.kim;
    const yeni = el("button", { class: "dugme birincil eylem", on: { click: () => islem(tur === "istek" ? "yeniIstek" : "yeniSorun") } },
      simge("arti"), tur === "istek" ? t("Yeni istek") : t("Yeni sorun"));
    function listeCiz() {
      const ara = S.ara.trim().toLocaleLowerCase(dil());
      const uygun = v.konular.filter((k) => (!S.etiket || k.etiketler.includes(S.etiket)) &&
        (S.kim !== "bana" || k.bana) && (S.kim !== "benim" || k.benim) &&
        (!ara || [k.baslik, k.no, k.yazar, k.kaynak || "", ...k.etiketler].join(" ").toLocaleLowerCase(dil()).includes(ara)));
      const acik = uygun.filter((k) => k.durum === "acik");
      const kapali = uygun.filter((k) => k.durum !== "acik");
      const liste = S.durum === "kapali" ? kapali : acik;
      const durumDugmesi = (d, metin, simgeAdi) => el("button", { class: "durum-sec" + (S.durum === d ? " secili" : ""), "aria-pressed": String(S.durum === d),
        on: { click: () => { S.durum = d; listeCiz(); } } }, simge(simgeAdi), metin);
      let govde;
      if (!v.konular.length) {
        govde = el("div", { class: "bos" }, tur === "istek"
          ? t("Henüz birleştirme isteği yok. Bir dalda çalışıp isteğini aç; grup üyeleri inceler, onaylar ve birleştirir.")
          : t("Henüz sorun yok. Bir hata ya da istek kaydı aç; grup üyeleri görür ve yorumlar."));
      } else if (!liste.length) govde = el("div", { class: "bos" }, t("Burada gösterilecek bir şey yok."));
      else govde = el("div", { class: "konu-listesi" }, liste.map(konuSatiri));
      listeKap.replaceChildren(el("section", { class: "kutu" },
        el("div", { class: "kutu-ust" }, durumDugmesi("acik", tf("%d açık", acik.length), tur === "istek" ? "istek" : "sorun"),
          durumDugmesi("kapali", tf("%d kapalı", kapali.length), "tamam")),
        govde));
    }
    listeCiz();
    kap.replaceChildren(el("div", { class: "arac-satiri" }, ara, etiketSec, kimSec, el("div", { class: "bosluk" }), yeni), listeKap);
  }

  function konuSatiri(k) {
    const meta = [k.no, " · ", tf("%s açtı", k.yazar), " · ", zaman(k.acilis)];
    if (k.tur === "istek") meta.push(" · ", el("span", { class: "kod-yazi" }, "⎇ " + k.kaynak + " → " + k.hedef));
    if (k.onay) meta.push(" · ", el("span", { class: "imza-iyi" }, tf("%d onay", k.onay)));
    if (k.kontrol) {
      const gecti = k.kontrol === "gecti";
      meta.push(" · ", el("span", { class: gecti ? "imza-iyi" : "imza-kotu" }, gecti ? t("✓ kontroller geçti") : t("✗ kontroller kaldı")));
    }
    if (k.atananlar.length) meta.push(" · ", simge("kisi", "satir-ici"), " ", k.atananlar.join(", "));
    return el("div", { class: "konu-satiri" },
      durumSimgesi(k),
      el("div", { class: "konu-bilgi" },
        el("div", { class: "konu-basligi" },
          el("button", { class: "baglanti-dugme", on: { click: () => konuyuAc(k.tur, k.id) } }, k.baslik),
          k.etiketler.map(etiketCipi),
          k.yeni ? el("span", { class: "rozet uyari" }, t("yeni")) : null),
        el("div", { class: "konu-meta" }, meta)),
      k.yorum ? el("span", { class: "yorum-sayisi", title: tf("%d yorum", k.yorum) }, simge("yorum"), sayi(k.yorum)) : null);
  }

  async function konuCiz(kap, guncel, tur) {
    const S = D.konu[tur];
    if (!kap.firstChild) kap.replaceChildren(yukleniyor());
    const k = await iste("konu", { konu: S.secili });
    if (!guncel()) return;
    const geri = geriBaglanti(tur === "istek" ? t("Çekme İstekleri") : t("Sorunlar"), () => { S.secili = ""; govdeCiz(); });
    const ust = el("div", { class: "konu-ust" },
      el("h1", null, k.baslik, " ", el("span", { class: "soluk" }, k.no)),
      el("div", { class: "konu-alt" }, durumRozeti(k),
        el("span", { class: "soluk" }, tf("%s açtı", k.yazar), " · ", zaman(k.acilis), k.yorum ? [" · ", tf("%d yorum", k.yorum)] : null),
        k.istek ? el("span", { class: "dallar" }, el("span", { class: "rozet dal" }, "⎇ " + k.kaynak), " → ", el("span", { class: "rozet dal" }, "⎇ " + k.hedef)) : null));
    const parcalar = [geri, ust];
    let icerik, icSekmeler = null;
    if (k.istek) {
      const ia = k.istek;
      if (!["konusma", "kayitlar", "dosyalar"].includes(S.bolum)) S.bolum = "konusma";
      const bolum = (b, ad, n) => el("button", { class: "ic-sekme" + (S.bolum === b ? " secili" : ""), role: "tab", "aria-selected": String(S.bolum === b),
        on: { click: () => { if (S.bolum !== b) { S.bolum = b; govdeCiz(true); } } } }, ad, el("span", { class: "sayac" }, sayi(n)));
      icSekmeler = el("nav", { class: "ic-sekmeler", role: "tablist" },
        bolum("konusma", t("Konuşma"), k.yorum), bolum("kayitlar", t("Kayıtlar"), ia.kayitlar.length), bolum("dosyalar", t("Değişen dosyalar"), ia.dosyalar.length));
      parcalar.push(icSekmeler);
      if (S.bolum === "kayitlar") {
        icerik = ia.eksik ? bosKutu(t("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste."))
          : ia.tabanBilinmiyor ? bosKutu(t("Bu istek ileri sarılarak birleşti; hedef dalın birleşmeden önceki hâli bu bilgisayarda bilinmediği için değişiklikleri gösterilemiyor."))
          : ia.kayitlar.length ? el("section", { class: "kutu" }, kayitListesi(ia.kayitlar)) : bosKutu(t("Hedef dalda olmayan kayıt yok."));
      } else if (S.bolum === "dosyalar") {
        icerik = await istekDosyalari(k, guncel);
        if (!icerik || !guncel()) return;
      }
    }
    if (!icerik) icerik = el("div", { class: "iki-sutun" }, zamanCizelgesi(k), yanPanel(k));
    kap.replaceChildren(...parcalar, icerik);
    if (icSekmeler) seciliGorunsun(icSekmeler);
  }

  function yorumKarti(yazar, ts, imza, metin, ilk) {
    return el("div", { class: "yorum-karti" + (ilk ? " ilk" : "") },
      el("div", { class: "yorum-ust" }, avatar(yazar), el("strong", null, yazar), el("span", { class: "soluk" }, zaman(ts)), imzaIsareti(imza)),
      metin ? mdCiz(metin) : el("div", { class: "md soluk" }, el("em", null, t("Açıklama yok."))));
  }

  const OLAY_SIMGELERI = { kapat: "kapat", yeniden_ac: "yenile", onay: "tamam", guncelle: "gecmis", birlesti: "istek", etiketle: "surum", ata: "kisi", kontrol: "tamam" };

  function zamanCizelgesi(k) {
    const ogeler = [yorumKarti(k.yazar, k.acilis, k.imza, k.metin, true)];
    for (const e of k.gecmis) {
      if (e.tur === "yorum" && !e.yol) ogeler.push(yorumKarti(e.yazar, e.ts, e.imza, e.metin));
      else if (e.tur === "yorum") ogeler.push(satirYorumKarti(k, e));
      else {
        const kontrolKaldi = e.tur === "kontrol" && e.gecti === false;
        const ikonAd = kontrolKaldi ? "kapat" : (OLAY_SIMGELERI[e.tur] || "etkinlik");
        ogeler.push(el("div", { class: "olay-satiri olay-" + e.tur + (kontrolKaldi ? " kontrol-kaldi" : "") },
          el("span", { class: "olay-simge" }, simge(ikonAd)),
          el("span", { class: "metin" }, e.aciklama, e.kayit ? [" ", hashDugmesi(e.kayit)] : null, el("span", { class: "soluk" }, " · ", zaman(e.ts)))));
      }
    }
    if (k.istek) ogeler.push(birlesmeKutusu(k));
    ogeler.push(yorumFormu(k));
    return el("div", { class: "zaman-cizelgesi" }, ogeler);
  }

  function satirYorumKarti(k, e) {
    const goster = k.istek ? el("button", { class: "baglanti-dugme kucuk", on: { click: () => {
      Object.assign(D.konu.istek, { bolum: "dosyalar", dosya: e.yol, satirFormu: null });
      govdeCiz(true);
    } } }, t("Dosyada göster")) : null;
    return el("div", { class: "yorum-karti" },
      el("div", { class: "yorum-ust" }, avatar(e.yazar), el("strong", null, e.yazar),
        el("span", { class: "kod-yazi soluk kirp" }, e.yol + ":" + e.satir), el("span", { class: "soluk" }, zaman(e.ts)), imzaIsareti(e.imza),
        el("div", { class: "bosluk" }), goster),
      e.alinti ? el("pre", { class: "alinti" }, e.alinti) : null,
      e.metin ? mdCiz(e.metin) : null);
  }

  // satirYorumu: farkın içinde bir satırın altındaki yorum.
  function satirYorumu(y) {
    return el("div", { class: "yorum-karti satirda" },
      el("div", { class: "yorum-ust" }, avatar(y.yazar), el("strong", null, y.yazar), el("span", { class: "soluk" }, zaman(y.ts)), imzaIsareti(y.imza)),
      mdCiz(y.metin));
  }

  // Birleştirme yöntemi: son seçilen hatırlanır; istekte kullanılamıyorsa
  // ilk yöntem (birleştirme kaydı) seçilir.
  let sonYontem = "birlestir";
  function secilenYontem(ia) {
    const y = ia.yontemler || [];
    return y.some((s) => s.deger === sonYontem) ? sonYontem : (y[0] ? y[0].deger : "birlestir");
  }
  function yontemSecimi(ia) {
    const y = ia.yontemler || [];
    if (y.length < 2) return null;
    const secili = secilenYontem(ia);
    const s = el("select", { class: "secim", "aria-label": t("Birleştirme yöntemi"), on: { change: (e) => { sonYontem = e.target.value; s.title = aciklama(); } } },
      y.map((o) => el("option", { value: o.deger, selected: o.deger === secili }, o.ad)));
    const aciklama = () => (y.find((o) => o.deger === s.value) || {}).aciklama || "";
    s.title = aciklama();
    return s;
  }

  function birlesmeKutusu(k) {
    const ia = k.istek;
    if (k.durum === "birlesti") {
      return el("div", { class: "birlesme-kutusu birlesti" }, durumSimgesi(k),
        el("div", null, el("strong", null, durumAdi(k.durum)), ia.birlesenKayit ? [" · ", hashDugmesi(ia.birlesenKayit)] : null));
    }
    if (k.durum !== "acik") return null;
    const satirlar = [];
    if (ia.onaylayanlar.length) satirlar.push(el("div", { class: "imza-iyi" }, tf("Onaylayanlar: %s", ia.onaylayanlar.join(", "))));
    if (ia.onayDurumu) satirlar.push(el("div", { class: ia.onayEksik ? "uyari-yazi" : "imza-iyi" }, simge("kilit"), " ", ia.onayDurumu));
    if (ia.kapanacak.length) satirlar.push(el("div", null, tf("Birleşince kapanacak sorunlar: %s", ia.kapanacak.map((s) => s.no + " " + s.baslik).join(", "))));
    if (ia.eksik) satirlar.push(el("div", { class: "uyari-yazi" }, t("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste.")));
    else if (!ia.hedefte) {
      satirlar.push(el("div", null, tf("Birleştirmek için önce isteğin hedef dalına geç: %s", k.hedef), " ",
        el("button", { class: "dugme kucuk eylem", on: { click: () => islem("hedefDalaGec", { konu: k.id }) } }, tf("⎇ %s dalına geç", k.hedef))));
    } else if (!ia.onayEksik) satirlar.push(el("div", { class: "imza-iyi" }, t("Bu istek birleştirilebilir.")));
    const kontrolAlani = [];
    const ktl = ia.kontrol;
    if (ktl) {
      if (ktl.suruyor) {
        satirlar.push(el("div", { class: "kontrol-ilerleme" },
          el("div", null, ktl.ilerlemeMetin || ""),
          el("progress", { value: String(ktl.simdiki || 0), max: String(Math.max(ktl.toplam || 1, 1)) })));
      } else if (ktl.durum) {
        satirlar.push(el("div", { class: ktl.durum === "gecti" ? "imza-iyi" : "imza-kotu" }, ktl.metin));
      } else if (ktl.hata) {
        satirlar.push(el("div", { class: "uyari-yazi" }, ktl.hata));
      } else if (ktl.varMi) {
        satirlar.push(el("div", { class: "soluk" }, t("Kontroller isteğin son kaydında henüz çalışmadı.")));
      }
      if (ktl.degisiyor && ktl.degisiyorMetin) {
        satirlar.push(el("div", { class: "uyari-yazi" }, ktl.degisiyorMetin));
      }
      if (ktl.rapor && ktl.rapor.adimlar && ktl.rapor.adimlar.length) {
        satirlar.push(el("div", { class: "kontrol-rapor" },
          el("div", { class: "soluk kucuk" }, ktl.rapor.baslik),
          ktl.rapor.adimlar.map((adim) => el("div", { class: "kontrol-adim" },
            el("span", { class: adim.sonuc === "gecti" ? "imza-iyi" : "imza-kotu" }, (adim.sonuc === "gecti" ? "✓ " : "✗ ") + adim.ad), " ",
            el("code", { class: "kod-yazi soluk" }, adim.komut), " ",
            el("span", { class: "soluk" }, adim.sure ? adim.sonucAd + " · " + adim.sure : adim.sonucAd),
            adim.cikti ? el("pre", { class: "komut" }, adim.cikti) : null))));
      }
      if (ktl.suruyor) {
        kontrolAlani.push(el("button", { class: "dugme eylem", on: { click: () => islem("kontrolDurdur", { konu: k.id }) } }, simge("kapat"), t("Kontrolleri durdur")));
      } else if (ktl.gomuluUyari) {
        satirlar.push(el("div", { class: "soluk" }, ktl.gomuluUyari));
      } else if (ktl.varMi && !ktl.hata && ktl.ozet) {
        const onayKap = el("span");
        const calistirDugme = () => el("button", {
          class: "dugme eylem",
          disabled: !!ktl.calisiyor || !!(D.proje && D.proje.mesgul),
          on: {
            click: () => {
              if (ktl.guvenli) {
                islem("kontrolCalistir/" + ktl.ozet, { konu: k.id });
                return;
              }
              const kutu = el("div", { class: "onay-sor" },
                el("strong", null, ktl.onayBaslik || t("Kontrolleri çalıştır")),
                el("pre", { class: "komut" }, ktl.onayMetin || ""),
                el("div", { class: "dugme-satiri" },
                  el("button", { class: "dugme birincil eylem", on: { click: () => { kutu.dataset.gonderildi = "1"; islem("kontrolCalistir/" + ktl.ozet, { konu: k.id }); } } }, t("Onayla ve çalıştır")),
                  el("button", { class: "dugme", on: { click: () => onayKap.replaceChildren(calistirDugme()) } }, t("Vazgeç"))));
              onayKap.replaceChildren(kutu);
            },
          },
        }, simge("kilit"), t("Kontrolleri çalıştır"));
        onayKap.append(calistirDugme());
        kontrolAlani.push(onayKap);
      }
    }
    return el("div", { class: "birlesme-kutusu" }, durumSimgesi(k), el("div", { class: "icerik" }, satirlar,
      el("div", { class: "dugme-satiri" }, yontemSecimi(ia),
        el("button", { class: "dugme birincil eylem", disabled: !k.yetki.birlestir, on: { click: () => islem("istekBirlestir", { konu: k.id, deger: secilenYontem(ia) }) } }, simge("istek"), t("Birleştir")),
        k.yetki.onayla ? el("button", { class: "dugme eylem", on: { click: () => islem("istekOnayla", { konu: k.id }) } }, simge("tamam"), t("Onayla")) : null,
        kontrolAlani)));
  }

  function yorumFormu(k) {
    const anahtar = "yorum:" + k.id;
    const alan = taslakAlani(anahtar, { rows: "4", placeholder: t("Yorumun…"), "aria-label": t("Yorum"), maxlength: "20000" });
    const gonder = () => { if (alan.value.trim()) islem("yorumFormu", { konu: k.id, degerler: { metin: alan.value } }, anahtar); };
    ctrlEnter(alan, gonder);
    const durumTuru = k.tur === "istek" ? "istekDurumu" : "sorunDurumu";
    const durum = k.yetki.kapat
      ? el("button", { class: "dugme eylem", on: { click: () => islem(durumTuru, { konu: k.id }) } }, simge("kapat"), k.tur === "istek" ? t("İsteği kapat") : t("Sorunu kapat"))
      : k.yetki.yenidenAc ? el("button", { class: "dugme eylem", on: { click: () => islem(durumTuru, { konu: k.id }) } }, simge("yenile"), t("Yeniden aç")) : null;
    return el("div", { class: "yorum-formu" }, alan,
      el("div", { class: "dugme-satiri" }, el("div", { class: "bosluk" }), durum,
        el("button", { class: "dugme birincil eylem", on: { click: gonder } }, simge("yorum"), t("Yorum yap"))));
  }

  function yanPanel(k) {
    const bolum = (baslik, duzen, icerik) => el("div", { class: "yan-bolum" }, el("div", { class: "yan-baslik" }, el("span", null, baslik), duzen), icerik);
    const yok = () => el("div", { class: "soluk" }, t("Yok"));
    const etiketKap = el("div", null, k.etiketler.length ? el("div", { class: "cipler" }, k.etiketler.map(etiketCipi)) : yok());
    const ataKap = el("div", null, k.atananlar.length ? k.atananlar.map((a) => el("div", { class: "kisi" }, avatar(a), a)) : yok());
    const duzen = (kap, ne) => k.yetki.bilgi ? el("button", { class: "simge-dugme eylem", title: t("Düzenle"), "aria-label": t("Düzenle"),
      on: { click: () => kap.replaceChildren(bilgiDuzenleyici(k, ne, () => govdeCiz(true))) } }, simge("ayarlar")) : null;
    const yan = [bolum(t("Konu etiketleri"), duzen(etiketKap, "etiket"), etiketKap), bolum(t("Atananlar"), duzen(ataKap, "ata"), ataKap)];
    if (k.istek) {
      yan.push(bolum(t("Kaynak dal"), null, el("span", { class: "rozet dal" }, "⎇ " + k.kaynak)),
        bolum(t("Hedef dal"), null, el("span", { class: "rozet dal" + (k.istek.hedefte ? " etkin" : "") }, "⎇ " + k.hedef)));
    }
    yan.push(bolum(t("İmza"), null, el("div", { class: k.imza === "gecerli" ? "imza-iyi" : k.imza === "gecersiz" ? "imza-kotu" : "soluk" }, k.imzaAciklama)));
    return el("aside", { class: "yan-panel" }, yan);
  }

  // bilgiDuzenleyici: konunun etiketlerini ya da atananlarını değiştiren
  // küçük form; ikisi birlikte kaydedilir (öbürü olduğu gibi gider).
  function bilgiDuzenleyici(k, ne, vazgec) {
    const etiketler = new Set(k.etiketler);
    const atananlar = new Set(k.atananPeer);
    const kutu = (secili, etiket, f) => {
      const g = el("input", { type: "checkbox", on: { change: (e) => f(e.target.checked) } });
      g.checked = secili;
      return el("label", { class: "secenek" }, g, etiket);
    };
    let yeni = null;
    let secenekler;
    if (ne === "etiket") {
      const hepsi = [...new Set([...k.kullanilan, ...k.etiketler])];
      secenekler = hepsi.map((e) => kutu(etiketler.has(e), etiketCipi(e), (v) => (v ? etiketler.add(e) : etiketler.delete(e))));
      yeni = el("input", { class: "girdi", placeholder: t("Virgülle ayır (ör. hata, öneri)."), "aria-label": t("Konu etiketleri"), maxlength: "400" });
    } else {
      secenekler = k.uyeler.map((u) => kutu(atananlar.has(u.peer), [avatar(u.ad), u.ad], (v) => (v ? atananlar.add(u.peer) : atananlar.delete(u.peer))));
    }
    let duzenKap = null;
    const kaydet = () => {
      if (duzenKap) duzenKap.dataset.gonderildi = "1";
      const liste = [...etiketler];
      if (yeni) for (const e of yeni.value.split(",")) if (e.trim() && !liste.includes(e.trim())) liste.push(e.trim());
      const degerler = { etiketler: liste.join(", ") };
      for (const u of k.uyeler) if (atananlar.has(u.peer)) degerler["ata:" + u.peer] = "1";
      islem("konuBilgiFormu", { konu: k.id, degerler });
    };
    if (yeni) ctrlEnter(yeni, kaydet, true);
    duzenKap = el("div", { class: "duzenleyici" }, secenekler, yeni,
      el("div", { class: "dugme-satiri" },
        el("button", { class: "dugme kucuk birincil eylem", on: { click: kaydet } }, t("Değişiklikleri kaydet")),
        el("button", { class: "dugme kucuk", on: { click: vazgec } }, t("Vazgeç"))));
    return duzenKap;
  }

  async function istekDosyalari(k, guncel) {
    const ia = k.istek;
    const S = D.konu.istek;
    if (ia.eksik) return bosKutu(t("Bu isteğin kayıtları henüz bu bilgisayara gelmedi; isteği açan üyeden çek iste."));
    if (ia.tabanBilinmiyor) return bosKutu(t("Bu istek ileri sarılarak birleşti; hedef dalın birleşmeden önceki hâli bu bilgisayarda bilinmediği için değişiklikleri gösterilemiyor."));
    if (!ia.dosyalar.length) return bosKutu(t("Bu istek dosya değiştirmiyor."));
    if (!ia.dosyalar.some((d) => d.yol === S.dosya)) { S.dosya = ia.dosyalar[0].yol; S.satirFormu = null; }
    const yol = S.dosya;
    const liste = el("div", { class: "dosya-listesi" }, ia.dosyalar.map((d) => {
      const [harf, sinif] = d.tip === "+" ? ["A", "tip-ekle"] : d.tip === "-" ? ["D", "tip-sil"] : ["M", "tip-deg"];
      return el("button", { class: d.yol === yol ? "secili" : "", title: d.yol, on: { click: () => { if (S.dosya !== d.yol) { S.dosya = d.yol; S.satirFormu = null; govdeCiz(true); } } } },
        el("span", { class: "tip " + sinif }, harf), el("span", { class: "kod-yazi kirp" }, d.yol),
        d.yorum ? el("span", { class: "yorum-sayisi" }, simge("yorum"), sayi(d.yorum)) : null);
    }));
    let sag;
    try {
      const f = await iste("istekFark", { konu: k.id, yol });
      if (!guncel()) return null;
      sag = istekFarkKutusu(k, f, yol);
    } catch (e) {
      if (!guncel()) return null;
      sag = hataKutusu(e);
    }
    return el("div", { class: "bolmeli" },
      el("section", { class: "kutu" }, el("div", { class: "kutu-ust" }, el("strong", null, t("Değişen dosyalar")), el("span", { class: "sayac" }, sayi(ia.dosyalar.length))), liste),
      sag);
  }

  function istekFarkKutusu(k, f, yol) {
    const S = D.konu.istek;
    const yorumlar = new Map();
    const eskiler = [];
    for (const y of f.yorumlar) {
      if (!y.guncel) { eskiler.push(y); continue; }
      if (!yorumlar.has(y.satir)) yorumlar.set(y.satir, []);
      yorumlar.get(y.satir).push(y);
    }
    const ek = { yorumlar };
    if (f.yorumlanabilir) {
      ek.yorumYaz = (n) => { S.satirFormu = { yol, satir: n }; govdeCiz(true); };
      const form = S.satirFormu;
      if (form && form.yol === yol) ek.form = { satir: form.satir, eleman: satirYorumFormu(k, yol, form.satir) };
    }
    const ust = [];
    if (eskiler.length) {
      ust.push(el("div", { class: "eski-yorumlar" }, el("div", { class: "soluk" }, t("Önceki bir hâline yazılan yorumlar")),
        eskiler.map((y) => el("div", { class: "yorum-karti satirda" },
          el("div", { class: "yorum-ust" }, avatar(y.yazar), el("strong", null, y.yazar), el("span", { class: "kod-yazi soluk" }, tf("satır %d", y.satir)),
            el("span", { class: "soluk" }, zaman(y.ts)), imzaIsareti(y.imza)),
          y.alinti ? el("pre", { class: "alinti" }, y.alinti) : null, mdCiz(y.metin)))));
    }
    if (f.yorumlanabilir) ust.push(el("div", { class: "ipucu" }, t("Bir satıra yorum yazmak için satır numarasına tıkla.")));
    ek.ust = ust.length ? el("div", null, ust) : null;
    return farkKutusu(f, yol, ek);
  }

  function satirYorumFormu(k, yol, satir) {
    const S = D.konu.istek;
    const anahtar = "satir:" + k.id + ":" + yol + ":" + satir;
    const alan = taslakAlani(anahtar, { rows: "3", placeholder: t("Yorumun…"), "aria-label": t("Satıra yorum"), maxlength: "20000" });
    const gonder = () => {
      if (!alan.value.trim()) return;
      islem("satirYorumFormu", { konu: k.id, yol, degerler: { satir: String(satir), metin: alan.value } }, anahtar, () => {
        const f = S.satirFormu;
        if (f && f.yol === yol && f.satir === satir) S.satirFormu = null;
      });
    };
    ctrlEnter(alan, gonder);
    setTimeout(() => { if (alan.isConnected && !alan.value) alan.focus({ preventScroll: true }); }, 0);
    return el("div", { class: "yorum-formu satirda" }, el("div", { class: "soluk kucuk" }, tf("satır %d", satir)), alan,
      el("div", { class: "dugme-satiri" }, el("div", { class: "bosluk" }),
        el("button", { class: "dugme", on: { click: () => { S.satirFormu = null; govdeCiz(true); } } }, t("Vazgeç")),
        el("button", { class: "dugme birincil eylem", on: { click: gonder } }, simge("yorum"), t("Satıra yorum yaz"))));
  }

  // ── Sürümler ────────────────────────────────────────────────────────────
  function surumuAc(etiket) {
    D.surum.secili = etiket;
    A.send({ tur: "ac", etiket });
    govdeCiz();
  }

  async function surumlerCiz(kap, guncel) {
    if (D.surum.secili) return surumCiz(kap, guncel);
    if (!kap.firstChild) kap.replaceChildren(yukleniyor());
    const v = await iste("surumler");
    if (!guncel()) return;
    const ust = el("div", { class: "arac-satiri" },
      el("h2", { class: "bolum-basligi" }, t("Sürümler"), " ", el("span", { class: "sayac" }, sayi(v.surumler.length))),
      el("div", { class: "bosluk" }),
      el("button", { class: "dugme birincil eylem", on: { click: () => islem("yeniSurum") } }, simge("arti"), t("Yeni sürüm")));
    if (!v.surumler.length) {
      kap.replaceChildren(ust, bosKutu(t("Henüz sürüm yok. Bir etikete sürüm yayınla: başlık, notlar ve kaynak kodu arşivi grup üyelerine gider.")));
      return;
    }
    kap.replaceChildren(ust, ...v.surumler.map((s) => surumKarti(s, false)));
  }

  async function surumCiz(kap, guncel) {
    if (!kap.firstChild) kap.replaceChildren(yukleniyor());
    let s;
    try {
      s = await iste("surum", { etiket: D.surum.secili });
    } catch {
      if (!guncel()) return;
      D.surum.secili = "";
      return surumlerCiz(kap, guncel);
    }
    if (!guncel()) return;
    const baslik = s.onceki ? tf("%d kayıt (%s sürümünden bu yana)", s.kayitlar.length, s.onceki) : tf("Kayıtlar (%d)", s.kayitlar.length);
    kap.replaceChildren(geriBaglanti(t("Sürümler"), () => { D.surum.secili = ""; govdeCiz(); }),
      surumKarti(s, true),
      el("section", { class: "kutu" }, el("div", { class: "kutu-ust" }, simge("gecmis"), el("strong", null, baslik)),
        s.kayitlar.length ? kayitListesi(s.kayitlar) : el("div", { class: "bos" }, t("Henüz kayıt yok."))));
  }

  function surumKarti(s, ayrinti) {
    const baslik = s.baslik || s.etiket;
    const yan = el("div", { class: "surum-yan" },
      el("div", { class: "surum-etiket" }, simge("surum"), el("span", { class: "kirp" }, s.etiket)),
      el("div", null, hashDugmesi(s.kayit)), el("div", { class: "soluk kucuk" }, zaman(s.kayitTs)));
    const notlar = s.notlar ? mdCiz(s.notlar) : el("div", { class: "md soluk" }, el("em", null, t("Bu sürüm için not yazılmadı.")));
    const silKap = el("span");
    const silDugmesi = () => el("button", { class: "dugme tehlike eylem", on: { click: () => {
      const onay = el("span", { class: "onay-sor" }, el("span", null, t("Bu sürüm herkes için silinsin mi?")),
        el("button", { class: "dugme tehlike-dolu eylem", on: { click: () => {
          onay.dataset.gonderildi = "1";
          if (D.surum.secili === s.etiket) D.surum.secili = "";
          islem("surumSil", { etiket: s.etiket });
        } } }, t("Sil")),
        el("button", { class: "dugme", on: { click: () => silKap.replaceChildren(silDugmesi()) } }, t("Vazgeç")));
      silKap.replaceChildren(onay);
    } } }, simge("sil"), t("Sürümü sil"));
    if (s.duzenleyebilir) silKap.append(silDugmesi());
    const dugmeler = el("div", { class: "dugme-satiri" },
      // Telefonda yazılacak bir dışa aktarma klasörü yok.
      D.proje && D.proje.telefon ? null
        : el("button", { class: "dugme eylem", on: { click: () => islem("surumArsiv", { etiket: s.etiket }) } }, simge("indir"), t("Kaynak kodu (.zip)")),
      el("button", { class: "dugme", on: { click: () => kodaGit(s.etiket) } }, simge("kod"), t("Bu sürümde gözat")),
      s.duzenleyebilir ? el("button", { class: "dugme eylem", on: { click: () => islem("surumDuzenle", { etiket: s.etiket }) } }, simge("ayarlar"), t("Düzenle")) : null,
      silKap);
    return el("section", { class: "kutu surum-karti" }, el("div", { class: "surum-ic" }, yan,
      el("div", { class: "surum-govde" },
        el("div", { class: "surum-baslik-satiri" },
          ayrinti ? el("h1", null, baslik) : el("button", { class: "baglanti-dugme surum-basligi", on: { click: () => surumuAc(s.etiket) } }, baslik),
          s.enSon ? el("span", { class: "rozet iyi" }, t("en son")) : null,
          s.yeni ? el("span", { class: "rozet uyari" }, t("yeni")) : null),
        el("div", { class: "soluk kucuk" }, tf("%s yayınladı", s.yazar), " · ", zaman(s.ts), " ", imzaIsareti(s.imza)),
        notlar,
        s.kirpildi && !ayrinti ? el("button", { class: "baglanti-dugme", on: { click: () => surumuAc(s.etiket) } }, t("Devamını göster")) : null,
        dugmeler)));
  }
})();
