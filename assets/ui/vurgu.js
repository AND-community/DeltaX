// vurgu.js — DeltaX sayfasının küçük sözdizimi renklendiricisi. Metni
// satırlara ve [sınıf, metin] parçalarına ayırır; sayfa parçaları yalnızca
// metin düğümü olarak çizer (HTML üretilmez). Sınıflar: k anahtar sözcük,
// t tür/yerleşik, f işlev, s dizge, n sayı, c yorum, o işaret, e etiket adı.
(function () {
  "use strict";

  const K = (s) => new Set(s.split(/\s+/).filter(Boolean));

  const C_TURLERI = "void char short int long float double signed unsigned bool size_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t NULL true false nullptr";
  const DILLER = {
    go: {
      k: K("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var"),
      t: K("bool byte complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr any comparable true false nil iota append cap clear close complex copy delete imag len make max min new panic print println real recover"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'", "`"], ham: ["`"],
    },
    js: {
      k: K("async await break case catch class const continue debugger default delete do else export extends finally for from function get if import in instanceof let new of return set static super switch this throw try typeof var void while with yield"),
      t: K("true false null undefined NaN Infinity Array Object String Number Boolean Promise Map Set WeakMap Symbol JSON Math Date RegExp Error console window document globalThis"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'", "`"], cok: ["`"],
    },
    py: {
      k: K("and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield match case"),
      t: K("True False None self cls int float str bool list dict set tuple bytes object print len range type isinstance super open enumerate zip map filter sorted"),
      sc: ["#"], q: ['"', "'"], uclu: ['"""', "'''"],
    },
    rs: {
      k: K("as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait type unsafe use where while"),
      t: K("bool char str String i8 i16 i32 i64 i128 isize u8 u16 u32 u64 u128 usize f32 f64 Option Some None Result Ok Err Vec Box true false"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"'],
    },
    c: {
      k: K("auto break case const continue default do else enum extern for goto if inline register restrict return sizeof static struct switch typedef union volatile while #include #define #ifdef #ifndef #endif #if #else #elif #pragma"),
      t: K(C_TURLERI), sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'"],
    },
    cpp: {
      k: K("alignas alignof auto break case catch class const constexpr continue decltype default delete do else enum explicit export extern for friend goto if inline mutable namespace new noexcept operator private protected public return sizeof static static_cast struct switch template this throw try typedef typename union using virtual volatile while #include #define #ifdef #ifndef #endif #if #else #pragma"),
      t: K(C_TURLERI + " std string vector map auto"), sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'"],
    },
    java: {
      k: K("abstract assert break case catch class const continue default do else enum extends final finally for goto if implements import instanceof interface native new package private protected public return static strictfp super switch synchronized this throw throws transient try var void volatile while record"),
      t: K("boolean byte char double float int long short String Object Integer List Map true false null"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'"],
    },
    cs: {
      k: K("abstract as async await base break case catch class const continue default delegate do else enum event explicit extern finally fixed for foreach goto if implicit in interface internal is lock namespace new operator out override params private protected public readonly ref return sealed sizeof static struct switch this throw try typeof unsafe using var virtual void volatile while"),
      t: K("bool byte char decimal double float int long object sbyte short string uint ulong ushort true false null"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'"],
    },
    kt: {
      k: K("as break class continue do else for fun if in interface is object package return super this throw try typealias val var when while import private public internal protected override open data sealed suspend"),
      t: K("Int Long Double Float Boolean String Char Unit Any List Map true false null"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'"],
    },
    swift: {
      k: K("class deinit enum extension func import init let protocol struct subscript typealias var break case continue default defer do else fallthrough for guard if in repeat return switch where while as catch is rethrows throw throws try public private internal static self"),
      t: K("Int Double Float Bool String Character Array Dictionary Optional true false nil"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"'],
    },
    php: {
      k: K("abstract and array as break case catch class const continue declare default do echo else elseif empty endif extends final finally fn for foreach function global if implements include interface isset namespace new or private protected public require return static switch throw trait try use var while yield"),
      t: K("true false null int string bool float self parent"),
      sc: ["//", "#"], bc: [["/*", "*/"]], q: ['"', "'"],
    },
    rb: {
      k: K("alias and begin break case class def defined? do else elsif end ensure for if in module next not or redo rescue retry return self super then undef unless until when while yield require"),
      t: K("true false nil puts print attr_accessor attr_reader"),
      sc: ["#"], q: ['"', "'"],
    },
    lua: {
      k: K("and break do else elseif end for function goto if in local not or repeat return then until while"),
      t: K("true false nil print pairs ipairs require table string math"),
      sc: ["--"], q: ['"', "'"],
    },
    dart: {
      k: K("abstract as async await break case catch class const continue default do else enum export extends final finally for if import in is late library new operator part required return static super switch this throw try var void while with yield"),
      t: K("int double num String bool List Map Set Future Stream dynamic true false null"),
      sc: ["//"], bc: [["/*", "*/"]], q: ['"', "'"],
    },
    sh: {
      k: K("if then else elif fi for while until do done case esac in function return local export readonly declare unset shift exit set source alias"),
      t: K("echo cd ls cat grep sed awk printf test true false read"),
      sc: ["#"], q: ['"', "'"], degisken: true,
    },
    ps1: {
      k: K("begin break catch class continue data do dynamicparam else elseif end exit filter finally for foreach from function if in param process return switch throw trap try until while"),
      t: K("$true $false $null Write-Host Write-Output Get-ChildItem Set-Location"),
      sc: ["#"], bc: [["<#", "#>"]], q: ['"', "'"], degisken: true, buyukKucuk: true,
    },
    bat: { k: K("echo set if else goto call exit for in do not exist defined errorlevel rem setlocal endlocal"), sc: ["::", "rem "], q: ['"'], buyukKucuk: true },
    sql: {
      k: K("select from where and or not insert into values update set delete create table drop alter add index primary key foreign references join left right inner outer on as group by order having limit offset union distinct case when then else end null is in like between exists default unique"),
      t: K("int integer bigint smallint text varchar char boolean date timestamp real float numeric blob true false"),
      sc: ["--"], bc: [["/*", "*/"]], q: ["'", '"'], buyukKucuk: true,
    },
    css: { k: K("@media @import @font-face @keyframes @supports !important"), sc: [], bc: [["/*", "*/"]], q: ['"', "'"], css: true },
    json: { k: K("true false null"), sc: [], q: ['"'], json: true },
    yaml: { k: K("true false null yes no on off"), sc: ["#"], q: ['"', "'"], yaml: true },
    toml: { k: K("true false"), sc: ["#", ";"], q: ['"', "'"], yaml: true },
    gomod: { k: K("module go require replace exclude retract toolchain"), sc: ["//"], q: ['"', "`"] },
    make: { k: K("ifeq ifneq ifdef ifndef else endif include define endef export override"), sc: ["#"], q: ['"', "'"], degisken: true },
  };
  DILLER.ts = Object.assign({}, DILLER.js, { t: new Set([...DILLER.js.t, ...K("string number boolean any unknown never void object interface type enum implements namespace declare readonly public private protected abstract keyof")]) });

  const UZANTILAR = {
    go: "go", js: "js", mjs: "js", cjs: "js", jsx: "js", ts: "ts", tsx: "ts", mts: "ts", py: "py", pyw: "py", rs: "rs",
    c: "c", h: "c", cc: "cpp", cpp: "cpp", cxx: "cpp", hpp: "cpp", hh: "cpp", java: "java", cs: "cs", kt: "kt", kts: "kt",
    swift: "swift", php: "php", rb: "rb", lua: "lua", dart: "dart", sh: "sh", bash: "sh", zsh: "sh", ps1: "ps1", psm1: "ps1",
    bat: "bat", cmd: "bat", sql: "sql", css: "css", scss: "css", less: "css", json: "json", jsonc: "js", yml: "yaml", yaml: "yaml",
    toml: "toml", ini: "toml", cfg: "toml", html: "html", htm: "html", xml: "html", svg: "html", vue: "html", xaml: "html",
    csproj: "html", md: "md", markdown: "md", mod: "gomod", gradle: "kt",
  };
  const ADLAR = { makefile: "make", "gnumakefile": "make", dockerfile: "sh", ".bashrc": "sh", ".profile": "sh", "go.mod": "gomod", "go.work": "gomod" };

  function dilBul(yol) {
    const ad = String(yol || "").split("/").pop().toLowerCase();
    if (ADLAR[ad]) return ADLAR[ad];
    const i = ad.lastIndexOf(".");
    if (i < 0) return "";
    return UZANTILAR[ad.slice(i + 1)] || "";
  }

  const KIMLIK_BAS = /[A-Za-z_$@#À-￿]/;
  const KIMLIK = /[A-Za-z0-9_$À-￿?!-]/;
  const SAYI = /^(0[xX][0-9a-fA-F_]+|0[bB][01_]+|0[oO][0-7_]+|(\d[\d_]*\.?[\d_]*|\.\d[\d_]*)([eE][+-]?\d+)?)[a-zA-Z%]*/;

  // satirlariVurgula: genel (C benzeri) diller için; durum (blok yorum ya da
  // çok satırlı dizge) satırdan satıra taşınır.
  function genel(satirlar, d) {
    const out = [];
    let blok = null; // kapanacak blok yorum sonu
    let dizge = null; // kapanacak çok satırlı dizge sınırlayıcısı
    for (const satir of satirlar) {
      const p = [];
      const ekle = (s, m) => { if (m) { const son = p[p.length - 1]; if (son && son[0] === s) son[1] += m; else p.push([s, m]); } };
      let i = 0;
      if (satir.length > 4000) { out.push([["", satir]]); continue; }
      while (i < satir.length) {
        if (blok) {
          const j = satir.indexOf(blok, i);
          if (j < 0) { ekle("c", satir.slice(i)); i = satir.length; break; }
          ekle("c", satir.slice(i, j + blok.length)); i = j + blok.length; blok = null; continue;
        }
        if (dizge) {
          let j = i;
          let bitti = false;
          while (j < satir.length) {
            if (satir[j] === "\\" && dizge !== "`") { j += 2; continue; }
            if (satir.startsWith(dizge, j)) { j += dizge.length; bitti = true; break; }
            j++;
          }
          ekle("s", satir.slice(i, j)); i = j;
          if (bitti) dizge = null;
          continue;
        }
        const ch = satir[i];
        const kalan = satir.slice(i);
        if ((d.sc || []).some((s) => kalan.startsWith(s) || (d.buyukKucuk && kalan.toLowerCase().startsWith(s)))) {
          ekle("c", kalan); break;
        }
        const bc = (d.bc || []).find(([b]) => kalan.startsWith(b));
        if (bc) { blok = bc[1]; ekle("c", bc[0]); i += bc[0].length; continue; }
        const uc = (d.uclu || []).find((q) => kalan.startsWith(q));
        if (uc) { dizge = uc; ekle("s", uc); i += uc.length; continue; }
        if ((d.q || []).includes(ch)) {
          let j = i + 1;
          const ham = (d.ham || []).includes(ch);
          let kapandi = false;
          while (j < satir.length) {
            if (!ham && satir[j] === "\\") { j += 2; continue; }
            if (satir[j] === ch) { j++; kapandi = true; break; }
            j++;
          }
          const metin = satir.slice(i, Math.min(j, satir.length));
          let sinif = "s";
          if (d.json || d.yaml) {
            const sonra = satir.slice(j).trimStart();
            if (sonra.startsWith(":")) sinif = "t";
          }
          ekle(sinif, metin); i = Math.min(j, satir.length);
          if (!kapandi && ((d.cok || []).includes(ch) || ham)) dizge = ch;
          continue;
        }
        if (d.degisken && ch === "$") {
          const m = /^\$(\{[^}]*\}|\(|[A-Za-z_][\w:]*|\d|[@*#?$!-])/.exec(kalan);
          if (m) { ekle("t", m[0]); i += m[0].length; continue; }
        }
        if (/[0-9]/.test(ch) || (ch === "." && /[0-9]/.test(satir[i + 1] || ""))) {
          const onceki = satir[i - 1] || "";
          if (!KIMLIK.test(onceki)) {
            const m = SAYI.exec(kalan);
            if (m) { ekle("n", m[0]); i += m[0].length; continue; }
          }
        }
        if (KIMLIK_BAS.test(ch)) {
          let j = i + 1;
          while (j < satir.length && /[A-Za-z0-9_$À-￿]/.test(satir[j])) j++;
          if (d.css && ch !== "@") {
            // CSS: özellik adı (":"dan önce) ya da seçici.
            while (j < satir.length && /[\w-]/.test(satir[j])) j++;
          }
          if (d.buyukKucuk || d.sql) {
            while (j < satir.length && satir[j] === "-" && /[A-Za-z]/.test(satir[j + 1] || "")) { j++; while (j < satir.length && /[A-Za-z0-9_]/.test(satir[j])) j++; }
          }
          const kelime = satir.slice(i, j);
          const anahtar = d.buyukKucuk ? kelime.toLowerCase() : kelime;
          let sinif = "";
          if (d.k && (d.k.has(anahtar) || (d.buyukKucuk && d.k.has(kelime)))) sinif = "k";
          else if (d.t && (d.t.has(anahtar) || d.t.has(kelime))) sinif = "t";
          else if (d.css) { if (/^\s*:/.test(satir.slice(j)) && /^\s*[\w-]+\s*$/.test(satir.slice(0, j))) sinif = "t"; }
          else if (d.yaml) { if (/^\s*:/.test(satir.slice(j)) && /^\s*(- )?[\w.-]+$/.test(satir.slice(0, j))) sinif = "t"; }
          else if (/^\s*\(/.test(satir.slice(j))) sinif = "f";
          else if (/^[A-Z][A-Za-z0-9]*[a-z][A-Za-z0-9]*$/.test(kelime) && !d.buyukKucuk) sinif = "t";
          ekle(sinif, kelime); i = j; continue;
        }
        if (/[+\-*/%=<>!&|^~?:]/.test(ch)) { ekle("o", ch); i++; continue; }
        ekle("", ch); i++;
      }
      out.push(p);
    }
    return out;
  }

  function isaretleme(satirlar) {
    const out = [];
    let yorum = false;
    for (const satir of satirlar) {
      const p = [];
      const ekle = (s, m) => { if (m) p.push([s, m]); };
      let i = 0;
      while (i < satir.length) {
        if (yorum) {
          const j = satir.indexOf("-->", i);
          if (j < 0) { ekle("c", satir.slice(i)); break; }
          ekle("c", satir.slice(i, j + 3)); i = j + 3; yorum = false; continue;
        }
        if (satir.startsWith("<!--", i)) { yorum = true; ekle("c", "<!--"); i += 4; continue; }
        if (satir[i] === "<") {
          const m = /^<\/?[A-Za-z][\w:.-]*/.exec(satir.slice(i));
          if (m) {
            ekle("o", m[0][1] === "/" ? "</" : "<"); ekle("e", m[0].replace(/^<\/?/, "")); i += m[0].length;
            // nitelikler
            while (i < satir.length && satir[i] !== ">") {
              const a = /^\s+|^[\w:.-]+|^=|^"[^"]*"?|^'[^']*'?|^\/|^[^>]/.exec(satir.slice(i));
              const t = a[0];
              if (t[0] === '"' || t[0] === "'") ekle("s", t);
              else if (/^[\w:.-]+$/.test(t)) ekle("t", t);
              else ekle(t === "=" || t === "/" ? "o" : "", t);
              i += t.length;
            }
            if (satir[i] === ">") { ekle("o", ">"); i++; }
            continue;
          }
        }
        if (satir[i] === "&") {
          const m = /^&#?\w+;/.exec(satir.slice(i));
          if (m) { ekle("n", m[0]); i += m[0].length; continue; }
        }
        const j = satir.slice(i + 1).search(/[<&]/);
        const son = j < 0 ? satir.length : i + 1 + j;
        ekle("", satir.slice(i, son)); i = son;
      }
      out.push(p);
    }
    return out;
  }

  function markdown(satirlar) {
    const out = [];
    let cit = false;
    for (const satir of satirlar) {
      if (/^\s*(```|~~~)/.test(satir)) { cit = !cit; out.push([["o", satir]]); continue; }
      if (cit) { out.push([["s", satir]]); continue; }
      if (/^#{1,6}\s/.test(satir)) { out.push([["k", satir]]); continue; }
      if (/^\s*>/.test(satir)) { out.push([["c", satir]]); continue; }
      const p = [];
      const m = /^(\s*)([-*+]|\d+[.)])(\s+)/.exec(satir);
      let geri = satir;
      if (m) { p.push(["", m[1]]); p.push(["o", m[2]]); p.push(["", m[3]]); geri = satir.slice(m[0].length); }
      const parcalar = geri.split(/(`[^`]*`|\*\*[^*]+\*\*|\[[^\]]*\]\([^)]*\))/);
      for (const x of parcalar) {
        if (!x) continue;
        if (x[0] === "`") p.push(["s", x]);
        else if (x.startsWith("**")) p.push(["f", x]);
        else if (x[0] === "[") p.push(["t", x]);
        else p.push(["", x]);
      }
      out.push(p);
    }
    return out;
  }

  // vurgula: metni satırlara böler ve her satırın parçalarını döner. Dil
  // tanınmazsa ya da metin çok büyükse parçalar düz metindir.
  function vurgula(metin, dil) {
    const satirlar = String(metin).replace(/\r\n?/g, "\n").split("\n");
    if (satirlar.length > 1 && satirlar[satirlar.length - 1] === "") satirlar.pop();
    if (!dil || satirlar.length > 30000 || metin.length > 2_000_000) return satirlar.map((s) => [["", s]]);
    if (dil === "html") return isaretleme(satirlar);
    if (dil === "md") return markdown(satirlar);
    const d = DILLER[dil];
    if (!d) return satirlar.map((s) => [["", s]]);
    return genel(satirlar, d);
  }

  window.Vurgu = Object.freeze({ dilBul, vurgula });
})();
