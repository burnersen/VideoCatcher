<div align="center">

# VideoCatcher

[English](README.md) · **Deutsch**

### Videos von fast jeder Seite laden

**VideoCatcher ist eine moderne Seite mit Download-Verwaltung für [yt-dlp](https://github.com/yt-dlp/yt-dlp).** Link einfügen, Qualität und Untertitel wählen und der Liste zusehen. Eine Datei für Windows oder Linux, oder ein eigener Server für alle deine Geräte. VideoCatcher holt yt-dlp selbst und hält es aktuell.

[![CI](https://github.com/burnersen/VideoCatcher/actions/workflows/ci.yml/badge.svg)](https://github.com/burnersen/VideoCatcher/actions/workflows/ci.yml)
[![Windows x64 | ARM64](https://img.shields.io/badge/Windows-10%2F11%20x64%20%7C%20ARM64-0078D6?logo=windows)](#-voraussetzungen)
[![Linux x86_64 | ARM64](https://img.shields.io/badge/Linux-x86__64%20%7C%20ARM64-E95420?logo=linux&logoColor=white)](#-voraussetzungen)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go)](MANUAL.md#-building-it-yourself)
[![License: AGPLv3](https://img.shields.io/badge/License-AGPLv3-blue)](#-lizenz)

**[⬇️ Neuestes Release herunterladen](https://github.com/burnersen/VideoCatcher/releases/latest)** · **[☕ Spendier mir einen Kaffee](https://ko-fi.com/burnersen)**

*Kostenlos für alle, privat und im Beruf. Open Source unter der [AGPLv3](#-lizenz).*

<img src="docs/screenshot.png" alt="Die Seite von VideoCatcher: oben ein Feld für den Link, darunter die Tabelle der Downloads mit Größe, Fortschritt und Tempo, die laufenden zuerst, und unten der Tempo-Regler" width="860">

<sub>Die echte Seite, mit erfundenen Beispiel-Downloads.</sub>

</div>

> 💜 **Gefällt dir VideoCatcher?** Ein ⭐ auf GitHub ist die einfachste Art, mir das zu sagen, und bringt mehr, als man denkt: Mit genug Sternen bekommen kleine Projekte wie dieses eine kostenlose Code-Signatur, und dann verschwindet die Windows-Warnung für alle. Oder [erzähl mir, wofür du es nutzt](https://github.com/burnersen/VideoCatcher/issues/new), ich lese jede Nachricht. Schön, dass du da bist!

---

> **Neuer Name:** Bis 1.0.0-beta.29 hieß dieses Programm **VideoCatcher-v2**. Jetzt ist es VideoCatcher, und **Jetzt aktualisieren** auf seiner Seite nimmt alles mit: Einstellungen, Liste, Anmeldungen und Passwort, am PC und auf dem Server. Nur die Browser-Erweiterung muss einmal neu installiert werden ([so geht es](MANUAL.md#-from-videocatcher-v2), Englisch). Es löst auch das erste VideoCatcher (bis 0.13) ab, das als [VideoCatcher-v1](https://github.com/burnersen/VideoCatcher-v1) ohne neue Versionen stehen bleibt.

## ⚡ 30 Sekunden, ohne Anleitung

1. Hol dir das Programm für dein System aus dem [neuesten Release](https://github.com/burnersen/VideoCatcher/releases/latest), eine einzelne Datei:
   - **Windows:** `videocatcher.exe` (`videocatcher-arm64.exe` für Windows auf ARM). Starten.
   - **Linux-Desktop:** ein Befehl, als normaler Benutzer:
     ```bash
     curl -fLo videocatcher https://github.com/burnersen/VideoCatcher/releases/latest/download/videocatcher-linux-$(uname -m) && chmod +x videocatcher && ./videocatcher install
     ```
   - **Linux-Server,** erreichbar von jedem Gerät: [docs/server.md](docs/server.md) (Englisch).
2. Die Seite öffnet sich in deinem Browser. Beim ersten Start holt VideoCatcher yt-dlp, FFmpeg und Deno (100 bis 330 MB, einmalig).
3. Link einfügen, VideoCatcher sieht von selbst nach, was es gibt. Dann auf **Herunterladen** klicken. Das Video landet in `VideoCatcher` in deinem Download-Ordner.

## ✨ Was es kann

- **Fast jede Seite:** alles, was [yt-dlp unterstützt](https://github.com/yt-dlp/yt-dlp/blob/master/supportedsites.md), von YouTube bis zu kleinen Videoportalen, auch Videos, die man nur angemeldet sieht (mit den Anmeldungen deines Browsers).
- **Erst ansehen, dann laden:** Titel, Länge, jedes Format mit seiner Größe, Untertitel in allen Sprachen, die Einträge einer Playlist und der genaue Dateiname.
- **Die Einstellungen, auf die es ankommt, verständlich benannt:** Qualität (beste, 4K bis 360p, nur Ton), Dateiformat, Tonformat und Tonqualität, Untertitel (im Video, als Datei oder beides), Playlists (alles oder nur einzelne Einträge), Muster für Dateinamen oder ein eigener Name für ein Video, Titelbild, Kapitel, Sponsor-Abschnitte bei YouTube, Tempolimit.
- **Eine richtige Download-Verwaltung:** eine Tabelle mit Größe, Fortschritt, Tempo und Restzeit, mehrere Downloads gleichzeitig, anhalten und neu versuchen (einen oder alle fehlgeschlagenen zusammen), einen wartenden Download mit **Als Nächstes** nach vorn holen, und die Liste übersteht einen Neustart. Der Titel des Browser-Tabs zeigt, wie weit die Downloads sind.
- **Die Liste in der Reihenfolge, in der man denkt:** Der Download, der zuerst angefangen hat, steht immer ganz oben, darunter kommt, was wartet, und von den fertigen steht der neueste vorn. Ein Klick auf eine Spalte (am Handy über das Sortier-Menü) sortiert nach Name, Größe, Webseite oder Status, was lädt, bleibt oben. Die Reiter zeigen nur, was lädt, wartet, fertig oder fehlgeschlagen ist, und die Suche findet den Rest.
- **Mehrere auf einmal:** Downloads ankreuzen und mit den Knöpfen über der Liste zusammen pausieren, fortsetzen, speichern oder entfernen.
- **Was du geladen hast, nur einen Klick entfernt:** Ein fertiger Download zeigt Größe, Dauer und wann er fertig war. **Abspielen** öffnet ihn, **Im Ordner zeigen** findet ihn, eine Playlist listet alle ihre Dateien, und ein Klick auf den Namen der Webseite kopiert den Link.
- **Liest Seiten, die yt-dlp nicht kennt:** Hat yt-dlp für eine Seite nichts Passendes, sieht VideoCatcher genauer hin: Links in Scripten und Einstellungen der Seite (auch gepackte), eingebettete Player und was diese laden.
- **Mehr als ein Weg zum Video:** Ein abgelehnter Link ist nicht das Ende. VideoCatcher antwortet wie ein Browser, nimmt die Kopie der Streamliste aus dem Player, probiert den nächsten Link desselben Videos, wenn der Browser mehrere kannte, sucht eine andere Qualität oder geht auf die Seite, auf der das Video gefunden wurde. Eins nach dem anderen, und es sagt dabei, was es gerade versucht.
- **Streams mit Lücken:** Fehlen auf dem Server ein paar Teile eines Streams, wird das Video ohne sie gespeichert, und die Seite sagt es dir.
- **Livestreams:** **Beenden und speichern** behält das bisher Aufgenommene als fertige Datei, auch wenn der Stream abbricht.
- **Repariert Videos, ohne sie umzuwandeln:** Kommt ein Download mit einem Fehler an, zum Beispiel Bilder in falscher Reihenfolge (das ruckelt auf jedem Gerät), falsches Tempo (Bild und Ton laufen auseinander) oder Kennzeichen, bei denen ein iPhone kein Bild zeigt, wird er von selbst repariert. **Videos reparieren** oben macht dasselbe mit Videos, die du schon hast, einzeln oder ganze Ordner: Es sagt, was jeweils nicht stimmt, und legt das reparierte Video als neue Datei daneben. An der Qualität geht nichts verloren, und deine Datei bleibt, wie sie ist.
- **Versucht es von selbst noch einmal:** Reißt die Verbindung ab, wartet ein Download eine halbe Minute, dann zwei Minuten, und macht mit dem weiter, was er hat, statt gleich aufzugeben. Liegt es am Video selbst (Anmeldung, DRM, gelöscht), wird nicht noch einmal probiert.
- **Playlists mit Lücken:** Lassen sich einzelne Videos einer Playlist nicht laden (privat, gelöscht, gesperrt), wird der Rest trotzdem fertig, und du erfährst, wie viele fehlen und warum.
- **Bleibt wach:** Solange Downloads laufen oder warten, geht der Computer nicht von selbst in den Standby. Du kannst ihn trotzdem schlafen legen.
- **Pausieren und weitermachen:** Halte einen Download (oder alle) an und mach später an derselben Stelle weiter, auch nach einem Neustart. Beendest du VideoCatcher während eines Downloads, pausiert er und läuft beim nächsten Start weiter. Ob sich ein halber Download fortsetzen lässt, hängt von der Seite ab. Ist ein Link abgelaufen, beginnt der Download von vorn.
- **Tempo-Regler, immer im Blick:** unten auf der Seite, 1 bis 100 % deiner Leitung, für alle Downloads zusammen, und er wirkt sofort, auch auf laufende Downloads. 100 % ist das höchste Tempo, das VideoCatcher ohne Limit gemessen hat ([so funktioniert es](MANUAL.md#-what-it-does-on-the-network)).
- **Läuft auch ohne seine Seite:** VideoCatcher ist ein Programm im Hintergrund, die Seite im Browser zeigt es nur an. Mach die Seite zu oder lass den Browser abstürzen: Die Downloads gehen weiter. Das Symbol im Infobereich (oder ein erneuter Start von VideoCatcher) holt die Seite zurück. Sie öffnet sich auch in jedem anderen Browser auf diesem Computer unter `http://127.0.0.1:47924/`, auch als Lesezeichen. In den Einstellungen wählst du, welchen Browser ein Klick auf das Symbol öffnet, oder keinen (dann kopiert er die Adresse). Ist keine Seite im Vordergrund, sagt dir das Symbol, wenn ein Download fehlschlägt und wenn alle fertig sind.
- **Auf einem Server, für jedes Gerät:** Ein Linux-Server kann VideoCatcher Tag und Nacht laufen lassen, erreichbar von PC und Handy unter einem eigenen Namen, über HTTPS und mit Passwort, auf Wunsch zusätzlich mit einem Code vom Handy (2FA) oder einfach mit Face ID, Fingerabdruck oder Windows Hello (Passkey). Ein fertiges Video kommt mit **Auf dieses Gerät** auf das Gerät in deiner Hand oder spielt direkt dort ([so funktioniert es](docs/server.md)).
- **Das Handy mit der Adresse des Servers:** Verbinde dein Handy über einen QR-Code mit deinem Server (WireGuard), dann lassen sich auch Links laden, die nur für eine einzige Internetadresse gelten. Aus, bis du es benutzt.
- **Vom iPhone aus:** Ein Knopf in Safari (mit der kostenlosen App Userscripts), das Teilen-Menü oder ein Lesezeichen schickt die Seite, auf der du bist, samt den Videos, die es dort sieht, an deinen Server. Ein Passwort steckt nicht darin.
- **Anmeldungen bei Webseiten:** Gib VideoCatcher einmal die Cookies einer Seite (eingefügt oder als Datei), und es benutzt sie nur für Downloads von dieser Seite.
- **Wenn alles fertig ist:** VideoCatcher beenden, den Computer in den Standby oder Ruhezustand schicken oder herunterfahren, nach einem Countdown von 60 Sekunden, den du abbrechen kannst. Das gilt nur für dieses eine Mal.
- **Ordentliche Dateinamen:** Buchstaben und Ziffern bleiben, alles andere wird zum Punkt, nie zwei hintereinander: Aus `Holiday 2026 (Part #2) - Sea.mp4` wird `Holiday.2026.Part.Nr2.Sea.mp4`. Buchstaben jeder Schrift bleiben. Untertitel und Titelbilder neben dem Video werden mit umbenannt. Von Haus aus an, mit einem Haken abschaltbar.
- **Hineinziehen oder Strg+V:** Zieh einen Link auf die Seite oder drück irgendwo darin Strg+V. Ein einzelner Link wird nachgeschlagen, mehrere erscheinen als Liste zum Abhaken, bis zu 200 auf einmal (auch über den Knopf **Linkliste**), und laden mit deinem gespeicherten Standard. Hineingezogene `.txt`-Dateien mit Links und Internetverknüpfungen (`.url`) gehen auch. Steht ein Link schon in der Liste, sagt es dir das, bevor er ein zweites Mal dazukommt.
- **yt-dlp hält sich selbst aktuell,** und zwar sicher: Ein neues yt-dlp wird nur benutzt, wenn sein Release mit dem Schlüssel von yt-dlp signiert ist, der in VideoCatcher eingebaut ist.
- **VideoCatcher selbst auch, mit einem Klick:** Gibt es eine neuere Version, sagt die Seite es oben, mit **Jetzt aktualisieren**. Die Datei wird gegen die Prüfsummen des Releases geprüft und einmal gestartet, bevor sie die alte ersetzt, die als `.bak` daneben liegen bleibt. Auf einem Server ist es derselbe Knopf. Mit dem Haken **Neue Versionen selbst installieren** braucht es keinen Klick: Dann aktualisiert es sich, wenn nichts lädt und keine Seite im Vordergrund ist. Die Browser-Erweiterung gehört nicht dazu, das Release sagt, wann es eine neue braucht.
- **Fehler in klaren Worten:** „Die Seite zeigt dieses Video nur angemeldeten Benutzern“ statt einer Python-Fehlermeldung, und dazu, was du tun kannst. Was yt-dlp gesagt hat, ist einen Klick entfernt, und **Details kopieren** legt alles, was ein Fehlerbericht braucht, in die Zwischenablage.
- **Direkt aus dem Browser:** Die Erweiterung von VideoCatcher für Firefox, Chrome und Edge sieht, welche Videos eine Seite lädt, auch in eingebetteten Playern, sagt, in welcher Qualität es sie gibt und ob sie sich laden lassen, und schickt das beste mit einem Klick. Gibt ein Player nichts her, nimmt sie das Video auf, in voller Qualität und so schnell, wie es lädt, macht von selbst weiter, wenn ein Player hängt, und holt später nach, was fehlt ([mehr dazu](MANUAL.md#-browser-extension)). Sie kann Videos auch direkt an VideoCatcher auf [deinem Server](docs/server.md) schicken, der sie dann selbst lädt.
- **Links von außen:** `videocatcher.exe --add <Link>`, `videocatcher://`-Links und ein Bookmarklet ([so funktioniert es](docs/browser-bridge.md)).
- **Deutsch und Englisch,** hell oder dunkel wie dein System.

### Was es mit Absicht nicht tut

- Es überschreibt nie eine Datei, die schon in deinem Download-Ordner liegt, und schreibt nie außerhalb des Ordners, den du gewählt hast.
- Es lässt nie halbe Downloads in deinem Ordner liegen: Unfertige Teile liegen im eigenen Ordner von VideoCatcher. Sie bleiben, solange ein Download pausiert, und verschwinden, wenn er endet, egal wie.
- Ein Link von einer Webseite startet nie von selbst einen Download. Er wartet in der Liste, bis du auf **Herunterladen** klickst.
- Die Anmeldungen deines Browsers (Cookies und Anmeldungen, die eine Seite in den Kopfzeilen der Anfragen mitschickt) landen nie in der Liste, im Protokoll oder in einer Befehlszeile. Dateien, die daraus für einen Download entstehen, sind verschlüsselt, solange er wartet, und werden gelöscht, wenn er endet.
- Niemand sonst in deinem Netzwerk kann die Seite öffnen, außer du richtest einen Server ein, und dann nur mit deinem Passwort.
- Keine Telemetrie, kein Konto bei uns, keine Werbung.

## 💻 Voraussetzungen

Windows 10 oder 11 oder Linux (getestet unter Ubuntu 24.04), auf x64 oder ARM64, und ein aktueller Browser: Firefox, Chrome, Edge oder Safari.

<a id="smartscreen"></a>
**Windows SmartScreen** warnt vielleicht, weil die Dateien noch nicht digital signiert sind. Wähle „Weitere Informationen“ und dann „Trotzdem ausführen“. Jedes Release wird von GitHub Actions aus diesem Repository gebaut, nie auf einem privaten PC, und in `SHA256SUMS.txt` im Release steht die Prüfsumme jeder Datei.

Lade nur herunter, was du darfst: Videos, die du selbst gemacht hast, die frei sind oder die du nach den Regeln der Seite und dem Gesetz behalten darfst. Videos mit DRM-Schutz kann VideoCatcher nicht laden.

## 📖 Mehr

**[Ausführliche Anleitung](MANUAL.md) (Englisch):** die Browser-Erweiterung für Firefox, Chrome und Edge, alle Einstellungen, Linux, wo die Dateien liegen, was es im Netz macht und wie du es selbst baust.

**Passwort deines Servers vergessen oder das Handy mit den Codes verloren?** Öffne `http://127.0.0.1:47924` in einem Browser auf dem Server selbst, dann **Einstellungen**, **Konto und Sicherheit**, **Benutzername und Passwort ändern**. Das alte Passwort brauchst du dort nicht. Ohne Desktop: `sudo videocatcher setup password`. [Schritt für Schritt](docs/server.md#forgotten-the-password-or-the-phone-is-gone) (Englisch).

## ☕ Unterstützen

VideoCatcher ist kostenlos und entsteht in meiner Freizeit. Wenn es dir geholfen hat, freue ich mich über einen ⭐ oder einen [Kaffee auf Ko-fi](https://ko-fi.com/burnersen), beides ist völlig freiwillig.

## ⚠️ Haftungsausschluss

VideoCatcher ist kostenlose Hobby-Software, bereitgestellt wie sie ist, ohne jede Gewähr, auf eigene Gefahr. Du bist selbst dafür verantwortlich, was du herunterlädst: Achte die Rechte anderer und die Bedingungen der Seiten, die du nutzt. Soweit das Gesetz es erlaubt, haftet der Autor nicht für Schäden oder Datenverlust. Siehe Abschnitte 15 und 16 der [Lizenz](LICENSE).

## 📜 Lizenz

AGPL-3.0-only, siehe [LICENSE](LICENSE), mit ein paar Zusätzen zu Name und Herkunft: [NOTICE.md](NOTICE.md). Kostenlos nutzbar, privat und im Beruf. Wer es weitergibt oder eine geänderte Version für andere betreibt, behält die Lizenz, zeigt den Quellcode, sagt, woher es kommt, und gibt ihm einen eigenen Namen. yt-dlp (Unlicense), FFmpeg (GPL) und Deno (MIT) sind eigene Programme aus eigenen Projekten, siehe [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## 💬 Rückmeldung

Fehler gefunden oder eine Idee? [Schreib ein Issue](https://github.com/burnersen/VideoCatcher/issues). Häng bitte die Protokolldatei an ([wo sie liegt](MANUAL.md#-where-its-files-live)) und schreib dazu, was du gemacht hast und was passiert ist. [docs/troubleshooting.md](docs/troubleshooting.md) (Englisch) erklärt die Meldungen der Seite.
