# Wolmuti Network Scan (BETA)

**Download: [wolmuti.com](https://wolmuti.com)** · © 2026 Fly System di Toto Alex – wolmuti · support@wolmuti.com

[Italiano](#italiano) · [English](#english) · [Français](#français) · [Português](#português) · [Español](#español) · [Sviluppo / Development](#sviluppo--development)

## Italiano
Scopri chi è collegato alla tua rete e raggiungi ogni dispositivo: scansione IP e MAC, terminale SSH, file SFTP, schermo VNC, desktop remoto, Wake-on-LAN, clienti con sedi separate. Per Windows, macOS e Linux.

Scarica i file dalla pagina del programma su wolmuti.com: qui, nella cartella `v…`, trovi pacchetti, manuali, `SHA256.txt` e `LICENZA-LICENSE.txt`. Versione di prova gratuita, senza garanzie e non ancora firmata digitalmente. Usala solo su reti tue o autorizzate. Il codice è pubblicato per trasparenza: vale la licenza d'uso in `legal/`.

I nomi di altri prodotti sono citati solo per indicare la compatibilità e appartengono ai rispettivi titolari. Wolmuti non è collegata a loro né approvata da loro.

## English
See who is connected to your network and reach every device: IP and MAC scan, SSH terminal, SFTP files, VNC screen, remote desktop, Wake-on-LAN, clients with separate sites. For Windows, macOS and Linux.

Download the files from the program page on wolmuti.com: here, in the `v…` folder, you find packages, guides, `SHA256.txt` and `LICENZA-LICENSE.txt`. Free test version, without warranty and not digitally signed yet. Use it only on your own or authorised networks. The code is published for transparency: the licence in `legal/` applies.

The names of other products are mentioned only to indicate compatibility and belong to their respective owners. Wolmuti is not connected to them or approved by them.

## Français
Découvre qui est connecté à ton réseau et atteins chaque appareil : analyse IP et MAC, terminal SSH, fichiers SFTP, écran VNC, bureau à distance, Wake-on-LAN, clients avec sites séparés. Pour Windows, macOS et Linux.

Télécharge les fichiers depuis la page du programme sur wolmuti.com : ici, dans le dossier `v…`, tu trouves les paquets, les manuels, `SHA256.txt` et `LICENZA-LICENSE.txt`. Version d'essai gratuite, sans garantie et pas encore signée numériquement. Utilise-la seulement sur tes réseaux ou avec une autorisation. Le code est publié par transparence : la licence dans `legal/` s'applique.

Les noms d'autres produits sont cités seulement pour indiquer la compatibilité et appartiennent à leurs propriétaires respectifs. Wolmuti n'est ni liée à eux ni approuvée par eux.

## Português
Descobre quem está ligado à tua rede e chega a cada dispositivo: análise IP e MAC, terminal SSH, ficheiros SFTP, ecrã VNC, ambiente de trabalho remoto, Wake-on-LAN, clientes com locais separados. Para Windows, macOS e Linux.

Transfere os ficheiros da página do programa em wolmuti.com: aqui, na pasta `v…`, encontras pacotes, manuais, `SHA256.txt` e `LICENZA-LICENSE.txt`. Versão de teste gratuita, sem garantias e ainda não assinada digitalmente. Usa-a só em redes tuas ou autorizadas. O código é publicado por transparência: aplica-se a licença em `legal/`.

Os nomes de outros produtos são citados apenas para indicar a compatibilidade e pertencem aos respetivos titulares. A Wolmuti não está ligada a eles nem é aprovada por eles.

## Español
Descubre quién está conectado a tu red y llega a cada dispositivo: análisis IP y MAC, terminal SSH, archivos SFTP, pantalla VNC, escritorio remoto, Wake-on-LAN, clientes con sedes separadas. Para Windows, macOS y Linux.

Descarga los archivos desde la página del programa en wolmuti.com: aquí, en la carpeta `v…`, encuentras paquetes, manuales, `SHA256.txt` y `LICENZA-LICENSE.txt`. Versión de prueba gratuita, sin garantías y todavía sin firma digital. Úsala solo en redes tuyas o autorizadas. El código se publica por transparencia: se aplica la licencia de `legal/`.

Los nombres de otros productos se citan solo para indicar la compatibilidad y pertenecen a sus respectivos titulares. Wolmuti no está vinculada a ellos ni aprobada por ellos.

## Sviluppo / Development
Un solo programma in Go con l'interfaccia web incorporata (`web/`, senza compilazione).

```
go run . -no-window                 # stampa l'indirizzo da aprire nel browser
go test ./...                       # comprende il controllo delle traduzioni
node docs/manual/build.mjs VERSIONE # manuali PDF (Playwright, pdftotext)
scripts/build.sh                    # tutti i pacchetti in dist/ (da Linux)
```

Le versioni che finiscono con `-dev` non contattano wolmuti.com. Con `WOLMUTI_API` si usa un altro indirizzo, per esempio `test/lab/mockapi.py`.

| Cartella | Contenuto |
|---|---|
| `internal/scan`, `internal/listen` | ricerca dei dispositivi, ascolto della rete |
| `internal/tools` | SSH, SFTP, VNC, ping, traceroute, Wake-on-LAN, programmi esterni |
| `internal/server`, `internal/selfupdate` | API locale, dati, esportazioni; aggiornamento firmato |
| `web`, `web/lang` | interfaccia e testi in cinque lingue |
| `legal`, `licenses` | licenza d'uso, licenze dei componenti |
| `docs/manual` | sorgenti dei manuali |
| `test/lab` | rete di prova e test completi |

### Pubblicare una versione
1. Aggiorna `VERSION` e `CHANGELOG.md`, rifai immagini (`test/lab/capture.mjs`) e manuali.
2. `UPDATE_KEY=chiave.pem scripts/build.sh`: la chiave firma l'elenco del pulsante «Aggiorna ora» e non va mai nel repository.
3. Copia `dist/` nella cartella `v<versione>/` e fai push: **Actions › Pacchetti** prova i file su Windows, macOS e Linux veri, x64 e ARM.
4. In WordPress, **Bacheca › Software wolmuti › Impostazioni**, aggiorna la voce `universal-network-scan` (modello in `docs/sito/impostazioni.json`); `…_update.json`, `…_update.zip` e `…_update.tar.gz` hanno `"os": "aggiornamento"`.
5. Novità e testi della pagina: snippet «Wolmuti – Pagina Network Scan», copia in `docs/sito/pagina.php`.
