# Rete di prova

Una rete finta di 9 dispositivi (NAS, PC, stampante, telecamera, telefono…) fatta con i network namespace di Linux, usata per provare il programma dal vero: SSH, SFTP, VNC, Telnet, SMB, SNMP, mDNS, Wake-on-LAN.

- `lab.sh` crea la rete, `labup.sh` avvia i servizi, `mockapi.py` sostituisce wolmuti.com (i test non devono mai contattare il sito vero).
- `run.sh` compila e avvia il programma con dati vuoti, `e2e.mjs` esegue i controlli nel browser, `capture.mjs` rifà le schermate dei manuali.

Servono root, un utente di prova `labuser` e i pacchetti iproute2, openssh-server, tigervnc-scraping-server, samba, snmpd, busybox, tcpdump e Playwright. Gli script usano percorsi fissi in `/tmp` e modificano la rete del computer: usarli solo in una macchina virtuale.
