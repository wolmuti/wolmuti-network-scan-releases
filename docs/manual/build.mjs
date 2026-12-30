// Builds the PDF manuals. usage: node docs/manual/build.mjs VERSION
// Needs Playwright with Chromium, and pdftotext for the page numbers.
import { createRequire } from 'module';
import { execFileSync } from 'child_process';
import fs from 'fs';
import path from 'path';
import { fileURLToPath, pathToFileURL } from 'url';

const here = path.dirname(fileURLToPath(import.meta.url)), out = path.join(here, '../pdf'), version = process.argv[2] || 'dev';
const { chromium } = createRequire(process.env.NODE_PATH ? process.env.NODE_PATH + '/' : import.meta.url)('playwright');
const langs = {
  it: { kind: 'MANUALE D\'USO', toc: 'Indice', date: 'Dicembre 2026', ver: 'Versione del programma', title: 'Manuale d\'uso',
    text: 'Scopri chi è collegato alla tua rete e raggiungi ogni dispositivo: scansione IP e MAC, SSH, SFTP, VNC, desktop remoto e Wake-on-LAN.' },
  en: { kind: 'USER GUIDE', toc: 'Contents', date: 'December 2026', ver: 'Program version', title: 'User guide',
    text: 'See who is connected to your network and reach every device: IP and MAC scan, SSH, SFTP, VNC, remote desktop and Wake-on-LAN.' },
  fr: { kind: 'MANUEL D\'UTILISATION', toc: 'Sommaire', date: 'Décembre 2026', ver: 'Version du programme', title: 'Manuel d\'utilisation',
    text: 'Découvre qui est connecté à ton réseau et atteins chaque appareil : analyse IP et MAC, SSH, SFTP, VNC, bureau à distance et Wake-on-LAN.' },
  pt: { kind: 'MANUAL DE UTILIZAÇÃO', toc: 'Índice', date: 'Dezembro de 2026', ver: 'Versão do programa', title: 'Manual de utilização',
    text: 'Descobre quem está ligado à tua rede e chega a cada dispositivo: análise IP e MAC, SSH, SFTP, VNC, ambiente de trabalho remoto e Wake-on-LAN.' },
  es: { kind: 'MANUAL DE USO', toc: 'Índice', date: 'Diciembre de 2026', ver: 'Versión del programa', title: 'Manual de uso',
    text: 'Descubre quién está conectado a tu red y llega a cada dispositivo: análisis IP y MAC, SSH, SFTP, VNC, escritorio remoto y Wake-on-LAN.' },
};
const text = JSON.parse(fs.readFileSync(path.join(here, 'alt.json'), 'utf8')); // what the pictures show
fs.mkdirSync(out, { recursive: true });
const b = await chromium.launch();
for (const [lang, l] of Object.entries(langs)) {
  const titles = [];
  const body = fs.readFileSync(path.join(here, lang + '.html'), 'utf8')
    .replace(/<h1>(.*?)<\/h1>/g, (_, x) => { titles.push(x); return `<h1 id="c${titles.length}">${x}</h1>`; })
    .replace(/<img src="(\w+)">/g, (_, n) => { const f = path.join(here, 'img', lang, n + '.jpg'); if (!fs.existsSync(f) || !text[lang][n]) throw new Error('missing ' + f); return `<img class="shot" alt="${text[lang][n]}" src="img/${lang}/${n}.jpg">`; });
  const page = await b.newPage(), pdf = path.join(out, `Manual-${lang}.pdf`), tmp = path.join(here, `.${lang}.tmp.html`);
  let pages = [];
  for (let pass = 0; pass < 2; pass++) { // the second pass knows the page numbers
    fs.writeFileSync(tmp, `<!doctype html><html lang="${lang}"><meta charset="utf-8"><title>Wolmuti Network Scan BETA - ${l.title}</title><link rel="stylesheet" href="style.css">
<div class="cover"><img class="logo" alt="" src="../../web/logo-dark.png"><div class="kind">${l.kind}</div><h1>Wolmuti Network Scan <span class="beta">BETA</span></h1><p>${l.text}</p><div class="foot">${l.ver} ${version} · ${l.date}<br>Windows · macOS · Linux · Italiano · English · Français · Português · Español<br><br>© 2026 Fly System di Toto Alex – wolmuti · wolmuti.com · support@wolmuti.com</div></div>
<h1 class="plain" style="break-before:auto">${l.toc}</h1><ul class="toc">${titles.map((x, i) => `<li><a href="#c${i + 1}">${x}<span>${pages[i] || ''}</span></a></li>`).join('')}</ul>${body}</html>`);
    await page.goto(pathToFileURL(tmp).href);
    await page.pdf({ path: pdf, preferCSSPageSize: true, printBackground: true, displayHeaderFooter: true, tagged: true, outline: true, headerTemplate: '<span></span>',
      footerTemplate: `<div style="font:8px sans-serif;color:#4F5B70;width:100%;padding:0 17mm;display:flex;justify-content:space-between"><span>Wolmuti Network Scan BETA ${version} · wolmuti.com</span><span class="pageNumber"></span></div>` });
    const pdfText = execFileSync('pdftotext', ['-layout', pdf, '-'], { encoding: 'utf8', maxBuffer: 1e8 }).split('\f');
    const plain = (x) => x.replace(/&amp;/g, '&').replace(/\s+/g, ' ');
    pages = titles.map((x, i) => pdfText.findIndex((s, n) => n > 1 && plain(s).trimStart().startsWith(`${i + 1} ${plain(x)}`)) + 1);
    if (pages.includes(0)) throw new Error('chapter not found: ' + titles[pages.indexOf(0)]);
  }
  fs.unlinkSync(tmp);
  console.log(lang, pages.join(' '));
}
await b.close();
