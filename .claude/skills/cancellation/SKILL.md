---
name: cancellation
description: Guides through cancelling a German contract (Mietvertrag, Arbeitsvertrag, Handy, Internet, Fitnessstudio, Versicherung, Strom, Abo …). Checks form and deadline under German law, asks for missing personal and contract data, renders a DIN 5008 A4 PDF and an editable Word file, optionally captures a drawn signature, drafts a short cover e-mail and signs e-mail and PDF with OpenPGP. Use for "/cancellation <Vertrag>", "kündigen", "Kündigung schreiben".
argument-hint: <Vertragsart, z. B. Mietvertrag, Fitnessstudio, Vodafone>
---

# /cancellation – Kündigung erstellen

Ziel: Am Ende liegt ein druckfertiges, unterschreibbares A4-PDF in `out/<datum>-<slug>/kuendigung.pdf` (auf Wunsch zusätzlich `kuendigung.docx`), dazu ein E-Mail-Anschreiben zum Kopieren und – mit GPG – signierte Fassungen von E-Mail und PDF. Sprache mit dem Nutzer: Deutsch, knapp, duzen.

Argument: `$ARGUMENTS` (Vertragsart / Anbieter). Fehlt es, frag danach.

Alle Befehle laufen im Projektroot mit `go run ./cmd/kuendigen …`.

## 1. Profil laden

Lies `data/profile.json` (Vorlage: `data/profile.example.json`). Pflicht: `sender.name`, `sender.street`, `sender.zip`, `sender.city`. Optional: `email`, `phone`, `gpg_key`.

Fehlt die Datei oder ein Pflichtfeld: frag genau die fehlenden Felder ab (eine Nachricht, nicht Feld für Feld) und schreib die Antworten zurück nach `data/profile.json`. Frag nie erneut, was schon im Profil steht; zeig es nur kurz zur Bestätigung, wenn es älter wirken könnte (z. B. Umzug bei Mietvertrag-Kündigung).

## 2. Rechtslage klären

Lies den passenden Abschnitt in [legal.md](legal.md). Bestimme daraus:

- **Form**: `schriftform` oder `textform`. Im Zweifel `schriftform` – ein unterschriebener Brief ist auch bei Textform gültig, umgekehrt nicht.
- **Frist und Kündigungstermin**: Rechne den frühesten Termin ausgehend vom **voraussichtlichen Zugang** (heute + Postlaufzeit; bei Einschreiben 2 Werktage ansetzen). Zeig die Rechnung in einem Satz (z. B. „Zugang bis Do 3.12. = 3. Werktag → Ende 28.02.2027"). Ist der Termin knapp (≤ 3 Werktage Puffer), sag das deutlich und empfiehl Einwurf per Bote.
- **Sonderkündigungsrecht?** Frag kurz nach dem Anlass, wenn einer naheliegt (Umzug, Preiserhöhung, Mieterhöhung, Schadensfall).

## 3. Vertragsdaten abfragen

Prüfe zuerst `out/*/letter.json` auf frühere Briefe an denselben Empfänger und übernimm dessen Adresse.

Frag dann gesammelt (eine Nachricht, nur was fehlt) – typische Felder je Vertragsart:

| Vertrag | Abfragen |
|---|---|
| alle | Empfänger-Anschrift (Firma, ggf. z. Hd., Straße, PLZ Ort), Empfänger-E-Mail, Kunden-/Vertragsnummer, gewünschter Termin oder „nächstmöglich" |
| Mietvertrag | Datum des Mietvertrags, Mietobjekt (Adresse, Lage), **alle** Mieter (alle müssen unterschreiben), alle Vermieter, IBAN für Kaution, Vorschlag Übergabetermin, neue Anschrift |
| Arbeitsvertrag | Arbeitgeber, Personalnummer, Probezeit ja/nein, vertragliche Frist, Bitte um Zeugnis, Resturlaub |
| Abo / Telko / Fitness | Vertragsbeginn (vor/nach 01.03.2022), Mindestlaufzeit, Grund bei Sonderkündigung, SEPA-Mandat widerrufen? |
| Versicherung | Versicherungsnummer, Ablauf Versicherungsjahr, Anlass (ordentlich / Beitragserhöhung / Schadensfall) |

Nutze `AskUserQuestion` nur für echte Auswahlentscheidungen (z. B. Termin A vs. „nächstmöglich", Zustellweg). Freitextdaten einfach im Chat erfragen.

## 4. letter.json schreiben

Verzeichnis: `out/<YYYY-MM-DD>-<slug>/letter.json` (slug z. B. `mietvertrag-musterstrasse`). Schema (unbekannte Felder werden abgelehnt):

```json
{
  "form": "schriftform | textform",
  "sender": { "name": "", "street": "", "zip": "", "city": "", "email": "", "phone": "" },
  "recipient": { "address": ["Firma", "z. Hd. …", "Straße Nr", "PLZ Ort"], "email": "" },
  "notation": ["Einschreiben Einwurf"],
  "references": [{ "label": "Kundennummer", "value": "" }],
  "date": "YYYY-MM-DD",
  "subject": "Kündigung …",
  "salutation": "Sehr geehrte Damen und Herren,",
  "body": ["Absatz 1", "Absatz 2 mit\nZeilenumbruch"],
  "closing": "Mit freundlichen Grüßen",
  "signers": ["Name 1", "Name 2"],
  "enclosures": [],
  "gpg_key": "",
  "email": { "to": "", "cc": [], "salutation": "Sehr geehrter Herr …,", "body": ["Absatz 1", "Absatz 2"] }
}
```

`email` ist optional (siehe Schritt 7) und ersetzt im E-Mail-Text Anrede und Absätze des Briefs durch ein kurzes Anschreiben; `to` überschreibt `recipient.email`.

Grenzen (der Renderer bricht sonst mit klarer Fehlermeldung ab – dann kürzen, nicht umgehen):
- Anschrift max. 6 Zeilen à ~40 Zeichen (Fensterbreite 80 mm). Lange Firmennamen sinnvoll auf zwei Zeilen verteilen.
- `notation` max. 2, `signers` max. 4 (je 2 nebeneinander, Namen ~35 Zeichen), `references` max. 7, Werte kurz (~20 Zeichen).
- Rücksendezeile (Name · Straße · PLZ Ort) muss in 80 mm passen; bei sehr langen Namen `sender.name` kürzen.
- `closing` einzeilig. Einzeilige Felder dürfen kein `\n` enthalten; nur `body`-Absätze dürfen umbrechen.

Personenbezogene Daten: Verzeichnis mit `mkdir -m 700 -p out/<dir>` anlegen, nach dem Schreiben `chmod 600` auf `letter.json` und `data/profile.json`.

Textregeln (siehe Bausteine in legal.md):
- Betreff nennt Vertrag + Nummer; Anrede ohne Komma-Fehler, erster Absatz klein weiter.
- Erster Absatz: „hiermit kündige ich … fristgerecht zum <Datum>, hilfsweise zum nächstmöglichen Zeitpunkt."
- Immer: Bitte um schriftliche Bestätigung mit Beendigungsdatum.
- Je nach Vertrag: Widerspruch § 545 BGB (Miete), Kaution, Übergabe, SEPA-Widerruf, Löschung der Daten nach Art. 17 DSGVO (nur bei Abos/Telko), keine Rückwerbeanrufe.
- Keine Begründung bei ordentlicher Kündigung. Bei Sonderkündigung: Grund + Norm in einem Satz.
- `notation`: bei Schriftform `"Einschreiben Einwurf"`, wenn der Nutzer so versendet; sonst leer.

## 5. PDF erzeugen und prüfen

```bash
go run ./cmd/kuendigen render out/<dir>/letter.json
```

Prüfe das PDF selbst: `pdftotext -layout out/<dir>/kuendigung.pdf -` und, wenn verfügbar, `pdftoppm -r 70 -png -singlefile … ` + Bild ansehen. Zeig dem Nutzer den Text kompakt (Betreff + Absätze) und frag nach Änderungen. Änderungen → letter.json anpassen → neu rendern.

## 6. Unterschrift (optional)

- **Schriftform**: Empfiehl ausdrücklich Ausdruck + eigenhändige Unterschrift aller Unterzeichner. Eine gezeichnete Unterschrift im PDF ist nur für die Vorab-E-Mail-Kopie sinnvoll – biete sie nur dafür an.
- **Textform**: Biete an, im Browser zu unterschreiben:

```bash
go run ./cmd/kuendigen sign out/<dir>/letter.json            # Unterzeichner 1
go run ./cmd/kuendigen sign -signer 2 out/<dir>/letter.json  # Unterzeichner 2
```

Der Befehl öffnet eine lokale Seite (127.0.0.1, Einmal-Token), wartet bis zu 10 min, speichert `signature-N.png` und rendert das PDF neu. Lauf ihn im Vordergrund mit ausreichendem Timeout (`timeout: 600000`).

## 7. Word-Datei (optional)

Wenn der Nutzer den Brief in Word weiterbearbeiten will:

```bash
go run ./cmd/kuendigen docx out/<dir>/letter.json   # → kuendigung.docx, gleiches Layout, inkl. signature-N.png
```

Die Word-Datei ist eine Arbeitskopie. Verbindlich ist das PDF; nach Änderungen in Word das PDF daraus exportieren oder die Änderung in `letter.json` nachziehen.

## 8. E-Mail-Anschreiben

Nicht den Brieftext in die E-Mail kopieren, sondern ein kurzes Anschreiben schreiben – Regeln und Beispiel in [email.md](email.md). Entwurf dem Nutzer zeigen, nach Freigabe als `email`-Block in `letter.json` speichern. Ohne `email`-Block wiederholt die E-Mail den Brieftext (fallback).

```bash
go run ./cmd/kuendigen mail out/<dir>/letter.json          # mit GPG (gpg_key aus letter.json oder Standardschlüssel)
go run ./cmd/kuendigen mail -no-gpg out/<dir>/letter.json  # ohne Signatur
```

Prüfe vorher `gpg --list-secret-keys`. Ohne Schlüssel: `-no-gpg` nutzen und einmalig erwähnen, wie man einen anlegt (`gpg --quick-gen-key "Name <mail>" ed25519 sign 2y`), dann `gpg_key` ins Profil schreiben. Nie selbst einen Schlüssel erzeugen.

Ergebnis: `email.txt` (An/CC/Betreff/Text), bei GPG zusätzlich `email-body.asc` (clearsigned Text zum Einfügen) und `kuendigung.pdf.asc` (detached Signatur über das PDF, als zweiter Anhang). Signatur prüfen: `gpg --verify out/<dir>/kuendigung.pdf.asc out/<dir>/kuendigung.pdf`. Nach jeder Änderung am PDF `mail` erneut ausführen, sonst passt die Signatur nicht mehr.

Passt die E-Mail-Adresse im GPG-Schlüssel nicht zum Absender (`sender.email`), einmal darauf hinweisen.

## 9. Abschluss

Gib genau das aus:

1. Pfad zum PDF (absolut) und ggf. `open <pfad>` als Vorschlag.
2. **Form & Versand** in 1–2 Sätzen: Schriftform → ausdrucken, alle unterschreiben, Einschreiben Einwurf (Einlieferungs- und Auslieferungsbeleg aufheben) oder Bote mit Zeugen; E-Mail ist nur Vorab-Info. Textform → E-Mail mit PDF reicht, Kündigungsbutton nutzen falls vorhanden, Bestätigung abwarten.
3. **Spätester Zugangstermin** und Kündigungstermin.
4. Den E-Mail-Text in einem Codeblock (An, Betreff, dann Body bzw. den clearsigned Block), fertig zum Kopieren.
5. Ein Satz: keine Rechtsberatung; bei Streitwert/Unklarheit Mieterverein/Anwalt.

Biete am Ende optional an, eine Erinnerung im Kalender zu setzen (Bestätigung prüfen, ca. 14 Tage), über die calendar-Skill – nur auf Ja.
