# Universal Network Scan (BETA) · by wolmuti

Scanner di rete con strumenti integrati per Windows, macOS e Linux, in italiano e inglese.
Network scanner with built-in tools for Windows, macOS and Linux, in Italian and English.

- Scansione: IP, MAC, produttore, nome, sistema, servizi (ICMP, ARP, TCP, DNS, NetBIOS, mDNS, LLMNR, SSDP, WS-Discovery, SNMP)
- Altre classi IP: ascolto della rete come Wireshark (ARP, DHCP, LLDP, CDP, mDNS, UPnP, MikroTik, Ubiquiti)
- Clienti con più sedi, archivi separati e cifratura con password
- Strumenti: terminale SSH e Telnet, file SFTP, schermo VNC, Wake-on-LAN, ping, traceroute, porte, DNS, TLS, SNMP, sottoreti
- PuTTY e WinSCP inclusi su Windows; apertura con FileZilla, VNC Viewer e desktop remoto, se installati
- Versione portatile e installabile

> **BETA**: versione di prova gratuita, senza garanzie. Non è ancora firmata digitalmente. Licenza in `LICENZA-LICENSE.txt`. Usare solo su reti proprie o autorizzate.

Assistenza / Support: support@wolmuti.com · wolmuti.com

## Sviluppo

Un solo programma in Go con l'interfaccia web incorporata (`web/`, senza compilazione).

```
go run . -no-window                 # stampa l'indirizzo da aprire nel browser
go test ./...
node docs/manual/build.mjs VERSIONE # manuali PDF (Playwright, pdftotext)
scripts/build.sh                    # tutti i pacchetti in dist/ (da Linux)
```

Le versioni che finiscono con `-dev` non contattano wolmuti.com. Con `WOLMUTI_API` si usa un altro indirizzo, per esempio `test/lab/mockapi.py`.

| Cartella | Contenuto |
|---|---|
| `internal/scan` | ricerca dei dispositivi e riconoscimento dei servizi |
| `internal/listen` | ascolto della rete e cattura dei pacchetti |
| `internal/selfupdate` | aggiornamento automatico firmato |
| `internal/tools` | SSH, SFTP, VNC, ping, traceroute, Wake-on-LAN, programmi esterni |
| `internal/server` | API locale, dati, esportazioni, assistenza |
| `legal`, `licenses` | licenza d'uso e licenze dei componenti |
| `docs/manual` | sorgenti dei manuali |
| `test/lab` | rete di prova e test completi |

## Pubblicare una versione

1. Aggiorna `VERSION` e `CHANGELOG.md`, poi rigenera i manuali.
2. In GitHub apri **Actions › Installer › Run workflow**, oppure pubblica un tag `v…`.
3. I pacchetti per il pulsante "Aggiorna ora" vanno creati con `UPDATE_KEY=chiave.pem scripts/build.sh`: firma l'elenco `…_update.json`, da pubblicare con gli altri file.
4. Il workflow crea i pacchetti, li prova su Windows, macOS e Linux e prepara una release in bozza.
5. In WordPress, **Bacheca › Software wolmuti › Impostazioni**, aggiorna la voce `universal-network-scan`; il file `…_update.json` ha `"os": "aggiornamento"`, così non compare nella pagina.
