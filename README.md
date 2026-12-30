# Universal Network Scan (BETA) · by wolmuti

Pacchetti di **Universal Network Scan**, lo scanner di rete gratuito con strumenti integrati (Windows, macOS, Linux; italiano e inglese).
Packages of **Universal Network Scan**, the free network scanner with built-in tools (Windows, macOS, Linux; Italian and English).

**Scarica dal sito / Download from: https://wolmuti.com/it/universal-network-scan/**

I file di ogni versione sono nella cartella con il suo numero, per esempio `v0.1.0-beta.5`. / Each version's files are in the folder with its number, for example `v0.1.0-beta.5`.

> **BETA**: versione di prova gratuita, fornita senza garanzie; può contenere errori. Il programma non è ancora firmato digitalmente: la firma arriverà con la versione ufficiale. Usalo solo su reti tue o che sei autorizzato a controllare. Licenza e condizioni nel file `LICENZA-LICENSE.txt` di ogni versione e al primo avvio.
>
> **BETA**: free test version, provided without warranty; it may contain bugs. The program is not digitally signed yet: signing will come with the official release. Use it only on networks you own or are authorised to check. License and terms in each version's `LICENZA-LICENSE.txt` and on first launch.

I pacchetti per Windows includono PuTTY (licenza MIT) e WinSCP (licenza GPL). I sorgenti di WinSCP sono in `WinSCP-6.7.2-Source.zip`, nella stessa cartella.
The Windows packages include PuTTY (MIT license) and WinSCP (GPL license). The WinSCP source code is in `WinSCP-6.7.2-Source.zip`, in the same folder.

Assistenza / Support: support@wolmuti.com

## Codice sorgente / Source code

Il codice è pubblico perché chiunque possa controllare che cosa fa il programma. Non è però software libero: l'uso resta regolato dalla licenza in `legal/`. I componenti di altri autori mantengono la loro licenza, in `licenses/`.
The code is public so that anyone can check what the program does. It is not free software: its use is governed by the licence in `legal/`. Components by other authors keep their own licence, in `licenses/`.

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
