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
  const D = {
    proje: null,
    sekme: "kod",
    hazir: false,
    kod: { ref: "", klasor: "", dosya: "" },
    gecmis: { secili: "", dosya: "", gorunum: "yan", liste: null },
  };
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

  const damga = (p) => p ? JSON.stringify([p.dallar, p.etiketler, p.son && p.son.hash]) : "";
  // Özetler sıra numarasıyla gelir: DeltaX'in mesajları sırasız varabilir,
  // eskisi yenisinin üstüne yazılmaz.
  let ozetSira = 0;
  const yeniOzet = (v) => {
    const sira = Number(v.sira) || 0;
    if (sira < ozetSira) return false;
    ozetSira = sira;
    return true;
  };

  A.onMessage((v) => {
    if (!v || typeof v !== "object") return;
    if (v.tur === "baslat") {
      M = v.metinler || {};
      const ilk = !D.hazir;
      if (yeniOzet(v)) D.proje = v.proje || null;
      D.hazir = true;
      if (ilk && v.sekme) D.sekme = v.sekme;
      document.documentElement.lang = dil();
      ciz();
    } else if (v.tur === "proje") {
      if (!yeniOzet(v)) return;
      const eski = D.proje;
      D.proje = v.proje || null;
      if (!D.hazir) return;
      if (!eski || eski.id !== (D.proje && D.proje.id)) {
        D.kod = { ref: "", klasor: "", dosya: "" };
        D.gecmis = { secili: "", dosya: "", gorunum: D.gecmis.gorunum, liste: null };
        ciz();
        return;
      }
      ustCiz();
      if (damga(eski) !== damga(D.proje)) govdeCiz();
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
        on: { click: () => { if (D.sekme !== s.id) { D.sekme = s.id; ustCiz(); govdeCiz(); } } } },
      simge(s.simge), s.ad(), n ? el("span", { class: "sayac" }, sayi(n)) : null);
    }));
    ustKap.replaceChildren(
      el("div", { class: "ust-satir" },
        el("div", { class: "baslik" }, simge("klasor", "klasor"), el("span", { class: "grup" }, p.grup || ""), el("span", { class: "ayrac" }, "/"),
          el("span", { class: "proje" }, p.ad)),
        el("div", { class: "bosluk" }),
        p.adres ? adresKutusu(p.adres) : null),
      sekmeler);
    mesgulKap.replaceChildren(p.mesgul ? el("div", { class: "cizgi-ust", role: "progressbar" }) : el("div", { style: "height:2px" }));
    bildirimCiz();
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

  function govdeCiz() {
    if (!govdeKap) return;
    const no = ++gorunumNo;
    govdeKap.replaceChildren();
    bildirimCiz();
    const kap = el("div");
    govdeKap.append(kap);
    const ciziciler = { kod: kodCiz, gecmis: gecmisCiz, etkinlik: etkinlikCiz, ayarlar: ayarlarCiz };
    const f = ciziciler[D.sekme] || klasikSekme;
    Promise.resolve(f(kap, () => no === gorunumNo)).catch((e) => {
      if (no === gorunumNo) kap.replaceChildren(hataKutusu(e));
    });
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
  }

  function kayidaGit(hash) {
    D.sekme = "gecmis";
    D.gecmis.secili = hash;
    D.gecmis.dosya = "";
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
    const imza = k.imza === "gecerli" ? el("span", { class: "imza-iyi" }, "✓ ", k.imzaAciklama) : k.imza === "gecersiz" ? el("span", { class: "imza-kotu" }, "✗ ", k.imzaAciklama) : el("span", { class: "soluk" }, k.imzaAciklama);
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
          el("button", { class: "dugme", on: { click: () => { D.kod = { ref: k.hash, klasor: "", dosya: "" }; D.sekme = "kod"; ustCiz(); govdeCiz(); } } }, simge("kod"), t("Bu kayıtta gözat"))),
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
    let ekl = 0, sil = 0;
    for (const s of f.satirlar) { if (s.t === "+") ekl++; else if (s.t === "-") sil++; }
    const tablo = el("div", { class: "kod-kap" });
    const ciz = () => tablo.replaceChildren(f.ikili ? el("div", { class: "bos" }, t("İkili dosya: içeriği gösterilmez."))
      : !f.satirlar.length ? el("div", { class: "bos" }, t("Değişiklik yok."))
      : G.gorunum === "yan" ? yanYanaFark(f.satirlar, yol) : birlesikFark(f.satirlar, yol));
    const secim = el("div", { class: "dugme-grubu" },
      ["yan", "birlesik"].map((g) => el("button", { class: "dugme" + (G.gorunum === g ? " secili" : ""), "data-g": g,
        on: { click: (e) => { G.gorunum = g; for (const b of secim.children) b.classList.toggle("secili", b.dataset.g === g); ciz(); } } },
      g === "yan" ? t("Yan yana") : t("Birleşik"))));
    ciz();
    kap.replaceChildren(el("section", { class: "kutu", style: "margin-top:16px" },
      el("div", { class: "kutu-ust" }, simge("dosya"), el("strong", { class: "kod-yazi" }, yol),
        el("span", { class: "fark-ozet" }, el("span", { class: "ekle" }, "+" + ekl), " ", el("span", { class: "sil" }, "−" + sil)),
        el("div", { class: "bosluk" }), secim),
      tablo,
      f.kirpildi ? el("div", { class: "uyari-satir" }, t("Fark çok büyük: yalnızca başı gösteriliyor.")) : null));
  }

  // farkBloklari: değişmeyen uzun bölümleri katlanacak biçimde işaretler.
  function gorunurSatirlar(satirlar, baglam) {
    const n = satirlar.length;
    const goster = new Uint8Array(n);
    satirlar.forEach((s, i) => {
      if (s.t !== " ") for (let j = Math.max(0, i - baglam); j <= Math.min(n - 1, i + baglam); j++) goster[j] = 1;
    });
    return goster;
  }

  function satirParcalari(metin, dilAdi) {
    const p = Vurgu.vurgula(metin, dilAdi)[0] || [];
    return p.map(([s, m]) => (s ? el("span", { class: "v-" + s }, m) : m));
  }

  function katliSatir(sayisi, sutun, ac) {
    return el("tr", { class: "katli", on: { click: ac } }, el("td", { colspan: String(sutun) }, "⋯ " + tf("%d değişmeyen satır", sayisi)));
  }

  function birlesikFark(satirlar, yol) {
    const dilAdi = Vurgu.dilBul(yol);
    const goster = gorunurSatirlar(satirlar, 3);
    const govde = el("tbody");
    let eski = 0, yeni = 0;
    const satirlarNo = satirlar.map((s) => {
      if (s.t !== "+") eski++;
      if (s.t !== "-") yeni++;
      return [s.t === "+" ? "" : eski, s.t === "-" ? "" : yeni];
    });
    const satirCiz = (i) => {
      const s = satirlar[i];
      const sinif = s.t === "+" ? "ekle" : s.t === "-" ? "sil" : "";
      return el("tr", { class: sinif }, el("td", { class: "no" }, String(satirlarNo[i][0])), el("td", { class: "no" }, String(satirlarNo[i][1])),
        el("td", { class: "isaret" }, s.t === " " ? "" : s.t === "-" ? "−" : "+"), el("td", null, satirParcalari(s.m, dilAdi)));
    };
    let i = 0;
    while (i < satirlar.length) {
      if (goster[i] || satirlar.length < 12) { govde.append(satirCiz(i)); i++; continue; }
      let j = i;
      while (j < satirlar.length && !goster[j]) j++;
      const bas = i, son = j;
      const k = katliSatir(son - bas, 4, () => { const parca = []; for (let x = bas; x < son; x++) parca.push(satirCiz(x)); k.replaceWith(...parca); });
      govde.append(k);
      i = j;
    }
    return el("table", { class: "fark-tablo" }, el("colgroup", null, el("col", { style: "width:52px" }), el("col", { style: "width:52px" }), el("col", { style: "width:18px" }), el("col")), govde);
  }

  function yanYanaFark(satirlar, yol) {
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
    const goster = gorunurSatirlar(siralar.map((r) => ({ t: r.degisti ? "~" : " " })), 3);
    const yan = (h, sinif) => h
      ? [el("td", { class: "no " + sinif }, String(h[0])), el("td", { class: sinif }, satirParcalari(h[1], dilAdi))]
      : [el("td", { class: "no bos-hucre" }), el("td", { class: "bos-hucre" })];
    const siraCiz = (r) => {
      const sol = yan(r.sol, r.degisti && r.sol ? "sil" : "");
      const sag = yan(r.sag, r.degisti && r.sag ? "ekle" : "");
      sag[0].classList.add("orta");
      return el("tr", null, sol, sag);
    };
    const govde = el("tbody");
    let k = 0;
    while (k < siralar.length) {
      if (goster[k] || siralar.length < 12) { govde.append(siraCiz(siralar[k])); k++; continue; }
      let j = k;
      while (j < siralar.length && !goster[j]) j++;
      const bas = k, son = j;
      const kat = katliSatir(son - bas, 4, () => { const parca = []; for (let x = bas; x < son; x++) parca.push(siraCiz(siralar[x])); kat.replaceWith(...parca); });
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

  // ── Ayarlar ve klasik sekmeler ───────────────────────────────────────────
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

  function klasikSekme(kap) {
    const p = D.proje;
    const bilgi = {
      degisiklikler: [p.degisiklik ? tf("Çalışma klasöründe %d değişiklik var.", p.degisiklik) : t("Kaydedilecek değişiklik yok."), "degisiklik"],
      sorunlar: [tf("Açık sorun: %d", p.acikSorun), "sorun"],
      istekler: [tf("Açık istek: %d", p.acikIstek), "istek"],
      surumler: [tf("Sürüm: %d", p.surum), "surum"],
    }[D.sekme] || ["", "kod"];
    kap.replaceChildren(el("section", { class: "kutu" }, el("div", { class: "bos" },
      el("h3", null, bilgi[0]),
      p.uzakYeni && D.sekme === "degisiklikler" ? el("div", null, tf("Uzaklarda %d yeni kayıt var.", p.uzakYeni)) : null,
      el("div", { style: "margin-top:6px" }, t("Bu bölüm şimdilik klasik görünümde.")),
      el("div", { class: "dugme-satiri", style: "justify-content:center" },
        el("button", { class: "dugme birincil", on: { click: () => klasigeGec(D.sekme) } }, simge(bilgi[1]), t("Klasik görünümde aç"))))));
  }
})();
