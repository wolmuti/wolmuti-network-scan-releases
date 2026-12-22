// Support and feedback, terms of use, statistics: same behaviour as the other
// wolmuti programs.
import { t, getLang, errText } from './i18n.js';
import { h, fill, icon, api, guard, field, toast } from './util.js';
import { app, settings } from './state.js';
import { openURL } from './actions.js';

const SUPPORT = 'support@wolmuti.com';
export const locale = () => { let region = ''; try { region = new Intl.Locale(navigator.language).region || ''; } catch { /* unknown */ } return { lang: getLang(), region }; };

const installInfo = () => t('A ogni installazione o aggiornamento il programma invia a wolmuti un messaggio anonimo per le statistiche interne: versione, sistema operativo, lingua e paese impostato sul computer. Nessun dato della tua rete, nessun indirizzo IP registrato. Si disattiva in Impostazioni › Statistiche.',
  'On every installation or update the program sends wolmuti an anonymous message for internal statistics: version, operating system, language and country set on the computer. No data about your network, no IP address recorded. Turn it off in Settings › Statistics.');
const dailyInfo = () => t('Un messaggio al giorno con un codice casuale, versione, sistema e paese. Mai dati della tua rete.', 'One message a day with a random code, version, system and country. Never any data about your network.');

export const betaBar = () => h('div.beta-bar', {}, h('span.beta.dark', {}, 'BETA'), h('span', {}, t('Versione di prova gratuita: può contenere errori.', 'Free test version: it may contain bugs.')),
  h('button.link', { onclick: () => app.go('support') }, t('Segnala un problema', 'Report a problem')));

// terms shows the licence at the first start, and again when it changes.
export function terms(done) {
  const a = h('input', { type: 'checkbox', onchange: () => check() }), b = h('input', { type: 'checkbox', onchange: () => check() }), c = h('input', { type: 'checkbox' }), err = h('div');
  const go = h('button.primary', { disabled: true, onclick: async () => {
    try { await api('POST', '/api/terms', { ...locale(), accept: a.checked, approve: b.checked, daily: c.checked }); done(); } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); }
  } }, t('Accetto e continuo', 'Accept and continue'));
  const check = () => { go.disabled = !(a.checked && b.checked); };
  return h('div.gate', {}, h('div.panel', {},
    h('div.row', {}, h('img', { src: 'icon.svg', alt: '', width: 40 }), h('h1', {}, t('Benvenuto nella beta di Universal Network Scan', 'Welcome to the Universal Network Scan beta')), h('span.beta', {}, 'BETA')),
    h('p', { style: { marginTop: '12px' } }, t('Questa è una versione BETA gratuita: può contenere errori. Leggi e accetta le condizioni d\'uso per continuare.', 'This is a free BETA version: it may contain bugs. Read and accept the terms of use to continue.')),
    h('div.eula', { tabIndex: 0 }, app.state.terms[getLang()]),
    h('div.note', {}, h('p', {}, t('Il programma non è ancora firmato digitalmente: Windows o macOS possono mostrare un avviso. Verrà firmato con la versione ufficiale.', 'The program is not digitally signed yet: Windows or macOS may show a warning. It will be signed with the official release.')), h('p', {}, installInfo())),
    h('label.check', {}, a, t('Ho letto e accetto la licenza d\'uso e le condizioni della versione beta.', 'I have read and accept the license and the beta terms.')),
    h('label.check', {}, b, t('Approvo specificamente, ai sensi degli artt. 1341 e 1342 c.c., le clausole 3, 4, 5, 6, 8, 11, 12 e 13.', 'I specifically approve, under articles 1341 and 1342 of the Italian Civil Code, clauses 3, 4, 5, 6, 8, 11, 12 and 13.')),
    h('label.check', {}, c, h('span', {}, t('Facoltativo: invia anche statistiche d\'uso anonime giornaliere. ', 'Optional: also send daily anonymous usage statistics. '), h('span.muted', {}, dailyInfo()))), err,
    h('div.row', {}, go, h('button', { onclick: guard(async () => { await api('POST', '/api/quit'); window.close(); fill(document.getElementById('app'), h('div.empty', { style: { margin: 'auto' } }, t('Puoi chiudere questa finestra.', 'You can close this window.'))); }) }, t('Non accetto, esci', 'Decline and quit')))));
}

export function view() {
  const f = { kind: 'problema', withLog: true }, seg = h('div.seg'), what = h('span'), out = h('div'), logBox = h('div');
  const s = settings(), name = h('input', { value: s.userName || '' }), email = h('input', { type: 'email', value: s.userEmail || '', placeholder: t('nome@azienda.it', 'name@company.com') }), msg = h('textarea', { rows: 7, maxLength: 10000, oninput: () => { for (const b of [send, mail, file]) b.disabled = msg.value.trim().length < 5; } });
  const log = h('input', { type: 'checkbox', checked: true });
  const kinds = () => { fill(seg, [['problema', t('Problema o errore', 'Problem or bug')], ['feedback', t('Opinione', 'Feedback')], ['idea', t('Idea o richiesta', 'Idea or request')]].map(([k, n]) => h('button', { 'aria-pressed': String(f.kind === k), onclick: () => { f.kind = k; kinds(); } }, n)));
    what.textContent = f.kind === 'problema' ? t('Cosa è successo? Cosa stavi facendo e cosa ti aspettavi?', 'What happened? What were you doing and what did you expect?') : t('Il tuo messaggio', 'Your message'); };
  const get = () => ({ kind: f.kind, message: msg.value, name: name.value.trim(), email: email.value.trim(), withLog: log.checked, lang: getLang() });
  const say = (cls, text) => fill(out, h('div.note' + cls, { role: 'status' }, text));
  const send = h('button.primary', { disabled: true, onclick: async () => {
    send.disabled = true; send.textContent = t('Invio…', 'Sending…');
    try {
      await api('POST', '/api/feedback/send', get());
      say('.good', t('Grazie! La segnalazione è arrivata a wolmuti. Se hai lasciato l\'email ti risponderemo lì.', 'Thank you! Your report reached wolmuti. If you left your email we will reply there.'));
      msg.value = '';
      const now = settings(), who = { userName: name.value.trim(), userEmail: email.value.trim() };
      if (now.userName !== who.userName || now.userEmail !== who.userEmail) await api('PUT', '/api/settings', Object.assign(now, who));
    } catch (e) { say('.bad', errText(e) + '. ' + t('Puoi inviarla con il tuo programma di posta.', 'You can send it with your email program.')); }
    send.textContent = t('Invia a wolmuti', 'Send to wolmuti'); send.disabled = mail.disabled = file.disabled = msg.value.trim().length < 5;
  } }, t('Invia a wolmuti', 'Send to wolmuti'));
  const mail = h('button', { disabled: true, onclick: guard(async () => {
    const r = await api('POST', '/api/feedback/report', get()), body = r.text.length > 1800 ? r.text.slice(0, 1800) + '\n[…]' : r.text; // mailto links have a length limit
    await openURL(`mailto:${SUPPORT}?subject=${encodeURIComponent(r.subject)}&body=${encodeURIComponent(body)}`);
  }) }, t('Invia con il mio programma di posta', 'Send with my email program'));
  const file = h('button', { disabled: true, onclick: guard(async () => {
    const r = await api('POST', '/api/feedback/report', get()), url = URL.createObjectURL(new Blob([`${r.subject}\n\n${r.text}`], { type: 'text/plain' }));
    h('a', { href: url, download: t('segnalazione-network-scan.txt', 'network-scan-report.txt') }).click(); setTimeout(() => URL.revokeObjectURL(url), 5000);
    say('', t(`File salvato. Allegalo a un'email per ${SUPPORT}.`, `File saved. Attach it to an email to ${SUPPORT}.`));
  }) }, t('Salva su file', 'Save to file'));
  kinds();
  return h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('Assistenza e feedback', 'Support & feedback'))),
    h('p.muted', {}, t('Il programma è in versione BETA: ogni segnalazione ci aiuta a migliorarlo. Scrivici problemi, errori, opinioni o idee: arrivano al team wolmuti all\'indirizzo ', 'The program is in BETA: every report helps us improve it. Tell us about problems, bugs, opinions or ideas: they reach the wolmuti team at '), h('b', {}, SUPPORT), '.'),
    h('div.panel', { style: { display: 'grid', gap: '13px' } }, h('div', {}, seg), h('div.grid', {}, field(t('Il tuo nome (facoltativo)', 'Your name (optional)'), name), field(t('Email per la risposta (facoltativa)', 'Email for our reply (optional)'), email)),
      h('label.field', {}, what, msg), h('label.check', {}, log, t('Allega il registro degli errori (log): contiene messaggi tecnici del programma, non le password.', 'Attach the error log: it contains technical messages from the program, not your passwords.')),
      h('p.muted', { style: { margin: 0, fontSize: '12.5px' } }, t('Insieme al messaggio inviamo versione, sistema operativo e lingua del programma. Usiamo questi dati solo per risponderti e correggere il programma.', 'Together with your message we send the program version, operating system and language. We use this data only to reply and fix the program.')), out,
      h('div.row', {}, send, mail, file)),
    h('div.panel', {}, h('h2', {}, t('Registro degli errori', 'Error log')), h('p.muted', {}, t('Il programma annota qui gli errori, per aiutarci a capire i problemi.', 'The program records errors here, to help us understand problems.')),
      h('button', { onclick: guard(async () => { fill(logBox, h('div.out', {}, await api('GET', '/api/log') || t('Il registro è vuoto.', 'The log is empty.'))); }) }, t('Mostra registro', 'Show log')), logBox));
}

export function statistics() {
  const box = h('div.panel');
  const draw = () => {
    const s = settings(), set = (o) => guard(async () => { app.state.settings = await api('PUT', '/api/statistics', { install: s.installStats, daily: s.dailyStats, ...o }); draw(); toast(t('Impostazioni salvate', 'Settings saved')); })();
    fill(box, h('h2', {}, t('Statistiche', 'Statistics')), h('label.check', {}, h('input', { type: 'checkbox', checked: s.installStats, onchange: (e) => set({ install: e.target.checked }) }), t('Installazioni e aggiornamenti', 'Installations and updates')), h('p.muted', {}, installInfo()),
      h('label.check', {}, h('input', { type: 'checkbox', checked: s.dailyStats, onchange: (e) => set({ daily: e.target.checked }) }), t('Statistiche d\'uso giornaliere (facoltative)', 'Daily usage statistics (optional)')), h('p.muted', { style: { marginBottom: 0 } }, dailyInfo(), ' ', t('Disattivandole chiediamo anche la cancellazione dei dati già inviati da questo computer.', 'Turning them off also asks us to delete the data already sent from this computer.')));
  };
  draw();
  return box;
}

export function about() {
  const st = app.state;
  return h('div.panel', {}, h('h2', {}, t('Informazioni', 'About'), ' · Universal Network Scan ', h('span.beta', {}, 'BETA')),
    h('p', {}, t('Versione ', 'Version '), h('b', {}, st.version), ' · by ', h('b', {}, 'wolmuti'), ' · © 2026 wolmuti · ', h('button.link', { onclick: () => openURL('https://wolmuti.com') }, 'wolmuti.com'), ` · ${SUPPORT}`),
    h('p.muted', {}, t('Versione BETA gratuita, fornita senza garanzie: wolmuti non è responsabile di problemi o danni al computer, alla rete o ai dati, nei limiti previsti dalla legge. Il programma non è ancora firmato digitalmente: la firma arriverà con la versione ufficiale.',
      'Free BETA version provided without warranty: wolmuti is not liable for problems or damage to your computer, network or data, within the limits set by law. The program is not digitally signed yet: signing will come with the official release.')),
    h('details', {}, h('summary', {}, t('Leggi licenza e condizioni beta', 'Read license and beta terms')), h('div.eula', { tabIndex: 0, style: { marginTop: '10px' } }, st.terms[getLang()])));
}

// newer compares versions such as 0.5.0 and 0.4.0-beta.1; at equal numbers the
// final version wins over the beta.
export function newer(a, b) {
  const p = (v) => { const [m, pre = ''] = v.trim().replace(/^v/, '').split('-', 2); return [m.split('.').map((n) => parseInt(n, 10) || 0), pre]; };
  const [x, xp] = p(a), [y, yp] = p(b);
  for (let i = 0; i < 3; i++) if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) > (y[i] || 0);
  if (xp === yp || !xp || !yp) return !xp && !!yp;
  return xp.localeCompare(yp, undefined, { numeric: true }) > 0;
}
export async function checkUpdate() {
  try {
    const u = await api('GET', '/api/update');
    if (!u.versione || !newer(u.versione, app.state.version)) return;
    const bar = h('div.beta-bar.update', {}, h('span', {}, t('È disponibile la versione ', 'New version available: '), h('b', {}, u.versione), '.'), /^https:/.test(u.pagina) && h('button.link', { onclick: () => openURL(u.pagina) }, t('Scaricala da wolmuti.com', 'Download it from wolmuti.com')), h('div.grow'), h('button.link', { onclick: () => bar.remove() }, t('Chiudi', 'Close')));
    document.querySelector('.beta-bar')?.after(bar);
  } catch { /* offline: try again at the next start */ }
}
