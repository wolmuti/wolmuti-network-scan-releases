# Controlli svolti · Checks done

Nota datata dei controlli prima di ogni pubblicazione. Per segnalare un problema: [SECURITY.md](../SECURITY.md).

## 0.1.0-beta.7 · 31 dicembre 2026

Cambiano solo i nomi dei file, della cartella e dei pacchetti. Valgono i controlli della beta.6, ripetuti dove il cambio conta:

| Controllo | Esito |
|---|---|
| Prove automatiche del codice (`go test ./...`) | Superate. |
| Linux x64: aggiornamento da beta.5 e beta.6, .deb e portatile | Superato, con i dati conservati e senza file vecchi rimasti. |
| Windows x64 simulato (Wine): installazione, disinstallazione, aggiornamento da beta.5 e beta.6, installata e portatile | Superate, con i dati conservati e senza file vecchi rimasti. |
| Windows vero (Windows 11 ARM, Server 2022 e più recente x64): installazione, disinstallazione, aggiornamento da beta.5 e beta.6 | Superate. |
| Linux vero x64 e ARM: .deb, .rpm (Fedora), portatile, aggiornamento da beta.5 e beta.6 | Superate. |
| Antivirus Microsoft Defender sui pacchetti | Nessuna minaccia. |
| Vulnerabilità note e chiavi dimenticate | Nessuna. |
| macOS su un Mac vero (Apple Silicon): avvio, firma locale dell'app, aggiornamento da beta.5 e beta.6 | Superate. |

## 0.1.0-beta.6 · 30 dicembre 2026

| Controllo | Esito |
|---|---|
| Vulnerabilità note (`govulncheck`) | Nessuna che riguardi il codice usato. Una in un pacchetto importato, in una parte che il programma non chiama. |
| Password, chiavi e indirizzi privati nel codice | Nessuno. La chiave che firma gli aggiornamenti non è nel repository. |
| Prove automatiche del codice (`go test ./...`) | Superate. |
| Prova completa del programma su una rete finta (scansione, SSH, SFTP, VNC, condivisioni, clienti, cifratura, segnalazioni) | Superata su Linux x64. |
| Accessibilità WCAG 2.1 A e AA, tema chiaro e scuro, ingrandimento 200%, uso da tastiera | Superata. |
| Aggiornamento automatico dalla beta.5 | Superato su Linux x64, installato (.deb) e portatile, con i dati conservati. |
| Windows x64 simulato (Wine) | Superate: installazione, disinstallazione con i dati conservati, aggiornamento dalla beta.5 installata e portatile. |
| Windows vero x64 e ARM, controllo antivirus | Superati, dopo la pubblicazione. |
| Nome «Wolmuti Network Scan» | Ricerca sul web, su GitHub e nei negozi di app: nessun altro lo usa. Le banche dati ufficiali dei marchi non sono state consultate. |

Non ancora provato: apparati di rete veri di marche diverse e le finestre di autorizzazione del sistema durante l'aggiornamento.

Il controllo delle vulnerabilità e le prove su Windows, macOS e Linux si ripetono ogni settimana e a ogni modifica: [risultati](https://github.com/wolmuti/wolmuti-network-scan-releases/actions).
