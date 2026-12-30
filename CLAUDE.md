# Wolmuti Network Scan

Regole di prodotto: Policy Wolmuti (31 policy). In breve, per ogni modifica:
- testi in cinque lingue: `web/lang/*.json`, `legal/`, `docs/manual/`, installer, `scripts/packaging/readme.json`, `CHANGELOG.md`, `README.md`; `go test .` si ferma se manca qualcosa
- negli esempi scrivere «Cliente», mai «Comune»; nessun marchio altrui nelle immagini
- modifiche applicate a Windows, macOS, Linux e ai manuali; ogni errore corretto lascia un test
- nei test mai contattare wolmuti.com: usare `test/lab/mockapi.py`
- la chiave privata degli aggiornamenti non entra mai nel repository

Nomi interni da non cambiare, perché li cerca il pulsante «Aggiorna ora» delle versioni fino alla beta.5: codice app, cartella dati e pacchetto `universal-network-scan`, `UniversalNetworkScan.exe`, `UniversalNetworkScan_<versione>_update.json`, cartella `UniversalNetworkScan` nei pacchetti portatili, `…_macOS_universal_update.zip`.
