# Wolmuti Network Scan

Regole di prodotto: Policy Wolmuti (31 policy). In breve, per ogni modifica:
- testi in cinque lingue: `web/lang/*.json`, `legal/`, `docs/manual/`, installer, `scripts/packaging/readme.json`, `CHANGELOG.md`, `README.md`; `go test .` si ferma se manca qualcosa
- negli esempi scrivere «Cliente», mai «Comune»; nessun marchio altrui nelle immagini
- modifiche applicate a Windows, macOS, Linux e ai manuali; ogni errore corretto lascia un test
- nei test mai contattare wolmuti.com: usare `test/lab/mockapi.py`
- la chiave privata degli aggiornamenti non entra mai nel repository

Nomi interni da non cambiare: codice app `universal-network-scan` (sito), cartella dati `UniversalNetworkScan` e chiave di disinstallazione di Windows, dove stanno i dati e le installazioni di chi ha già il programma.

Fino alla beta.6 anche i file avevano quel nome. Finché qualcuno usa quelle versioni, il loro pulsante «Aggiorna ora» ha bisogno di: `UniversalNetworkScan_<versione>_update.json`, i pacchetti `…_update.zip` e `…_update.tar.gz`, `internal/selfupdate/rename.go`, il collegamento `/usr/bin/universal-network-scan`.
