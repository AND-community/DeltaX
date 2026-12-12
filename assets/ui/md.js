// md.js — README'ler için küçük, güvenli bir Markdown çizicisi. Yalnızca DOM
// düğümleri kurar (innerHTML yok); bağlantılar sandbox'ta açılamadığından
// metin olarak gösterilir, adresleri title'da durur. Resimler gösterilmez
// (sayfa ağa çıkamaz), yerlerinde alt metinleri durur.
(function () {
  "use strict";

  function el(ad, sinif, ...cocuklar) {
    const e = document.createElement(ad);
    if (sinif) e.className = sinif;
    for (const c of cocuklar) if (c != null) e.append(c);
    return e;
  }

  // satirIci: satır içi biçimler (kod, kalın, eğik, bağlantı, resim).
  function satirIci(metin, hedef) {
    const re = /(`+)([\s\S]*?)\1|!\[([^\]]*)\]\(([^)\s]*)[^)]*\)|\[([^\]]+)\]\(([^)\s]*)[^)]*\)|\*\*([^*]+)\*\*|__([^_]+)__|\*([^*\s][^*]*)\*|(?<![\w])_([^_\s][^_]*)_(?![\w])|~~([^~]+)~~|<(https?:\/\/[^>\s]+)>/g;
    let son = 0;
    let m;
    while ((m = re.exec(metin))) {
      if (m.index > son) hedef.append(metin.slice(son, m.index));
      if (m[1]) hedef.append(el("code", "", m[2]));
      else if (m[4] !== undefined && m[0][0] === "!") hedef.append(el("span", "cok-soluk", "🖼 " + (m[3] || m[4])));
      else if (m[5] !== undefined) { const a = el("span", "baglanti"); a.title = m[6]; satirIci(m[5], a); hedef.append(a); }
      else if (m[7] !== undefined || m[8] !== undefined) { const b = el("strong"); satirIci(m[7] || m[8], b); hedef.append(b); }
      else if (m[9] !== undefined || m[10] !== undefined) { const i = el("em"); satirIci(m[9] || m[10], i); hedef.append(i); }
      else if (m[11] !== undefined) { const s = el("del"); satirIci(m[11], s); hedef.append(s); }
      else if (m[12] !== undefined) { const a = el("span", "baglanti", m[12]); a.title = m[12]; hedef.append(a); }
      son = re.lastIndex;
    }
    if (son < metin.length) hedef.append(metin.slice(son));
    return hedef;
  }

  function hucreler(satir) {
    let s = satir.trim();
    if (s.startsWith("|")) s = s.slice(1);
    if (s.endsWith("|")) s = s.slice(0, -1);
    return s.split("|").map((x) => x.trim());
  }

  // ciz: Markdown metnini bir DOM parçasına çevirir. kodCiz(metin, dil) bir
  // kod bloğunun içini (renklendirilmiş) döndürür.
  function ciz(metin, kodCiz) {
    const kok = el("div", "md");
    const satirlar = String(metin).replace(/\r\n?/g, "\n").split("\n");
    let i = 0;
    const bosMu = (s) => /^\s*$/.test(s);
    while (i < satirlar.length) {
      const s = satirlar[i];
      if (bosMu(s)) { i++; continue; }
      const cit = /^\s*(```+|~~~+)\s*([\w+#.-]*)/.exec(s);
      if (cit) {
        const govde = [];
        i++;
        while (i < satirlar.length && !satirlar[i].trimStart().startsWith(cit[1])) govde.push(satirlar[i++]);
        i++;
        const kod = el("code");
        kod.append(kodCiz ? kodCiz(govde.join("\n"), cit[2]) : govde.join("\n"));
        kok.append(el("pre", "", kod));
        continue;
      }
      const bas = /^(#{1,6})\s+(.*?)\s*#*\s*$/.exec(s);
      if (bas) { kok.append(satirIci(bas[2], el("h" + bas[1].length))); i++; continue; }
      if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(s)) { kok.append(el("hr")); i++; continue; }
      if (/^\s*>/.test(s)) {
        const alinti = [];
        while (i < satirlar.length && /^\s*>/.test(satirlar[i])) alinti.push(satirlar[i++].replace(/^\s*>\s?/, ""));
        const b = el("blockquote");
        b.append(ciz(alinti.join("\n"), kodCiz));
        kok.append(b);
        continue;
      }
      if (s.includes("|") && i + 1 < satirlar.length && /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(satirlar[i + 1])) {
        const tablo = el("table");
        const ust = el("tr");
        for (const h of hucreler(s)) ust.append(satirIci(h, el("th")));
        tablo.append(el("thead", "", ust));
        const govde = el("tbody");
        i += 2;
        while (i < satirlar.length && satirlar[i].includes("|") && !bosMu(satirlar[i])) {
          const tr = el("tr");
          for (const h of hucreler(satirlar[i])) tr.append(satirIci(h, el("td")));
          govde.append(tr);
          i++;
        }
        tablo.append(govde);
        kok.append(tablo);
        continue;
      }
      const liste = /^(\s*)([-*+]|\d+[.)])\s+/.exec(s);
      if (liste) {
        const sirali = /\d/.test(liste[2]);
        const l = el(sirali ? "ol" : "ul");
        while (i < satirlar.length) {
          const m = /^(\s*)([-*+]|\d+[.)])\s+(.*)$/.exec(satirlar[i]);
          if (!m) {
            if (!bosMu(satirlar[i]) && /^\s{2,}/.test(satirlar[i]) && l.lastChild) { l.lastChild.append(" "); satirIci(satirlar[i].trim(), l.lastChild); i++; continue; }
            break;
          }
          const li = el("li");
          let govde = m[3];
          const kutu = /^\[([ xX])\]\s+(.*)$/.exec(govde);
          if (kutu) { li.append(kutu[1] === " " ? "☐ " : "☑ "); govde = kutu[2]; }
          satirIci(govde, li);
          if (m[1].length >= 2 && l.lastChild) {
            let alt = l.lastChild.querySelector(":scope > ul, :scope > ol");
            if (!alt) { alt = el(sirali ? "ol" : "ul"); l.lastChild.append(alt); }
            alt.append(li);
          } else l.append(li);
          i++;
        }
        kok.append(l);
        continue;
      }
      const paragraf = [];
      while (i < satirlar.length && !bosMu(satirlar[i]) && !/^(#{1,6}\s|\s*(```|~~~)|\s*>|\s*([-*+]|\d+[.)])\s+)/.test(satirlar[i])) {
        paragraf.push(satirlar[i++].trim());
      }
      if (!paragraf.length) { paragraf.push(s.trim()); i++; }
      kok.append(satirIci(paragraf.join(" "), el("p")));
    }
    return kok;
  }

  window.MD = Object.freeze({ ciz });
})();
