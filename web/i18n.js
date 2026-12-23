// Texts are written next to where they are used, as t('italiano', 'english').
let lang = 'en';
export const getLang = () => lang;
export function setLang(l) {
  lang = l || ((navigator.language || 'en').toLowerCase().startsWith('it') ? 'it' : 'en');
  document.documentElement.lang = lang;
}
export const t = (it, en) => (lang === 'it' ? it : en);

const tables = {
  type: {
    router: ['Router', 'Router'], printer: ['Stampante', 'Printer'], camera: ['Telecamera', 'Camera'], nas: ['NAS', 'NAS'],
    voip: ['Telefono VoIP', 'VoIP phone'], phone: ['Smartphone', 'Smartphone'], media: ['TV e multimedia', 'TV and media'],
    network: ['Apparato di rete', 'Network device'], iot: ['Dispositivo smart', 'Smart device'], computer: ['Computer', 'Computer'],
    server: ['Server', 'Server'], unknown: ['Sconosciuto', 'Unknown'],
  },
  profile: {
    fast: ['Veloce', 'Fast'], standard: ['Standard', 'Standard'], deep: ['Approfondita', 'Deep'],
  },
};
export const label = (table, key) => { const v = tables[table]?.[key]; return v ? t(...v) : key; };
export const keys = (table) => Object.keys(tables[table]);

// Messages of the backend, in English, shown in Italian.
const errors = [
  [/^administrator permission denied/, 'autorizzazione di amministratore non concessa'],
  [/^empty range/, 'Scrivi un intervallo da scansionare'],
  [/^invalid (address|network|range) (.*)/, 'Indirizzo non valido: $2'],
  [/^invalid address/, 'Indirizzo non valido'],
  [/range too large \(max (\d+).*/, 'Intervallo troppo grande (massimo $1 indirizzi)'],
  [/range end precedes start/, 'La fine dell\'intervallo precede l\'inizio'],
  [/^cannot resolve (.*)/, 'Nome non trovato: $1'], [/^invalid host/, 'Indirizzo o nome non valido'],
  [/^invalid port.*/, 'Porta non valida'], [/^invalid MAC address/, 'Indirizzo MAC non valido:'],
  [/^scan already running/, 'Una scansione è già in corso'], [/^device already saved/, 'Dispositivo già salvato'],
  [/unable to authenticate.*/, 'accesso rifiutato, controlla utente e password'],
  [/^(dial tcp|ssh: dial|read tcp).*(refused|timeout|no route|unreachable).*/s, 'Il dispositivo non risponde su questa porta'],
  [/connection refused|actively refused/, 'connessione rifiutata'], [/i\/o timeout/, 'nessuna risposta in tempo'],
  [/^no SNMP answer/, 'Nessuna risposta SNMP: servizio spento o community errata'],
  [/no such host/, 'nome non trovato'], [/^session closed/, 'Sessione chiusa'], [/^file already exists/, 'Il file esiste già'],
  [/permission denied/i, 'permesso negato'], [/is not installed/, 'non è installato'], [/^private key:/, 'Chiave privata:'],
  [/^cannot reach wolmuti: .*/s, 'Impossibile raggiungere wolmuti'], [/^message too short/, 'Scrivi almeno qualche parola'],
  [/^invalid mask/, 'Maschera non valida'],
  [/^invalid IPv4 address/, 'Indirizzo IPv4 non valido'], [/^no active network interface/, 'Nessuna rete attiva'],
  [/^SecureOn password.*/, 'La password SecureOn è composta da 6 byte esadecimali'], [/^invalid user name/, 'Nome utente non valido'],
  [/^client name missing/, 'Scrivi il nome del cliente'], [/^site name missing/, 'Scrivi il nome di ogni sede'], [/^a client needs at least one site/, 'Serve almeno una sede'],
  [/^wrong password/, 'Password errata'], [/^password too short/, 'La password deve avere almeno 8 caratteri'], [/^archive locked/, 'I clienti sono protetti: scrivi prima la password'],
  [/^site in use/, 'La sede è aperta: chiudila prima di eliminarla'], [/^unknown client/, 'Cliente non trovato'],
  [/^pkexec is missing: .*/, 'manca pkexec: avvia il programma con sudo'],
  [/^pktmon is missing: .*/, 'manca pktmon: la cattura completa richiede Windows 10 versione 2004 o successiva'],
  [/^capture stopped:?/, 'la cattura si è interrotta:'], [/^unsupported capture format/, 'formato della cattura non riconosciuto'],
  [/^the update is not signed by wolmuti/, 'L\'aggiornamento non è firmato da wolmuti: non è stato installato'], [/^download interrupted:?.*/s, 'Scaricamento interrotto: riprova'],
  [/^no automatic update for this system/, 'Aggiornamento automatico non disponibile per questa copia'], [/^already up to date/, 'Il programma è già aggiornato'],
  [/^update already running/, 'Un aggiornamento è già in corso'], [/^the program folder is read-only: /, 'La cartella del programma è in sola lettura: '],
  [/^move the app to Applications first/, 'Sposta prima l\'app in Applicazioni'], [/^installation failed: /, 'Installazione non riuscita: '], [/^damaged app: /, 'App danneggiata: '],
  [/The attempted logon is invalid.*/i, 'Accesso rifiutato: utente o password errati'],
];
export function errText(e) {
  let s = String(e?.message ?? e);
  if (lang === 'it') for (const [re, it] of errors) s = s.replace(re, it);
  return s;
}
