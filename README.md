# einfach-kündigen

Kündigungen schreiben lassen – von einem KI-Agenten, mit sauberem Ergebnis: DIN-5008-Brief als A4-PDF (und Word-Datei), Frist nach deutschem Recht geprüft, Unterschrift im Browser gezeichnet, E-Mail-Anschreiben und OpenPGP-Signatur über E-Mail und PDF.

Beispiel: [`examples/vodafone-festnetz/`](examples/vodafone-festnetz/) – [PDF](examples/vodafone-festnetz/kuendigung.pdf), [Word](examples/vodafone-festnetz/kuendigung.docx), [E-Mail](examples/vodafone-festnetz/email.txt), [signierte E-Mail](examples/vodafone-festnetz/email-body.asc).

> Keine Rechtsberatung. Bei Streit oder Unklarheit: Mieterverein, Verbraucherzentrale oder Anwalt.

## Voraussetzungen

- [Go](https://go.dev/dl/) ≥ 1.26
- Ein Agent, der Skills lesen und Shell-Befehle ausführen kann – am einfachsten [Claude Code](https://claude.com/claude-code)
- Optional: `gpg` (Signatur), `pdftotext`/`pdftoppm` aus Poppler (Agent prüft damit das PDF)

## Nutzung mit dem Agenten

```bash
git clone https://github.com/posixpascal/einfach-kuendigen.git
cd einfach-kuendigen
claude
```

Dann im Chat:

```
/cancellation Fitnessstudio FitX, Mitgliedsnummer 4711, nächstmöglich
/cancellation Mietvertrag Musterstraße 12 zum 28.02.2027
/cancellation Vodafone Festnetz
```

Der Agent arbeitet die Schritte aus [`.claude/skills/cancellation/SKILL.md`](.claude/skills/cancellation/SKILL.md) ab:

1. **Profil** – fragt beim ersten Mal Name und Anschrift ab und speichert sie in `data/profile.json`.
2. **Rechtslage** – Form (Schriftform/Textform), Frist und spätester Zugangstermin nach [`legal.md`](.claude/skills/cancellation/legal.md). Wird es knapp, sagt er das.
3. **Vertragsdaten** – fragt gesammelt nur ab, was fehlt.
4. **Brief** – schreibt `out/<datum>-<slug>/letter.json` und erzeugt `kuendigung.pdf`; auf Wunsch `kuendigung.docx`.
5. **Unterschrift** – öffnet eine lokale Seite zum Zeichnen (nur 127.0.0.1, Einmal-Token).
6. **E-Mail** – kurzes Anschreiben (Regeln: [`email.md`](.claude/skills/cancellation/email.md)), mit GPG signiert; das PDF bekommt eine detached Signatur `kuendigung.pdf.asc`.

Du prüfst und gibst frei, der Agent ändert `letter.json` und rendert neu.

**Andere Agenten** (Codex, Cursor, Aider …): Gib ihm die Anweisung „Lies `.claude/skills/cancellation/SKILL.md` und folge den Schritten für: <Vertrag>". Die Skill-Datei ist reines Markdown, alle Befehle laufen über die CLI.

## CLI direkt

```bash
go run ./cmd/kuendigen render <letter.json>                 # kuendigung.pdf
go run ./cmd/kuendigen docx   <letter.json>                 # kuendigung.docx (gleiches Layout)
go run ./cmd/kuendigen sign   <letter.json> [-signer 2]     # Unterschrift zeichnen → signature-N.png, PDF neu
go run ./cmd/kuendigen mail   <letter.json> [-no-gpg] [-key ID]
```

Alle Ausgaben landen neben der `letter.json`. `mail` schreibt `email.txt`, mit GPG zusätzlich `email-body.asc` (clearsigned Text zum Einfügen) und `kuendigung.pdf.asc`. Einen anderen Keyring wählst du über `GNUPGHOME`.

Signatur prüfen:

```bash
gpg --import examples/vodafone-festnetz/beispiel-public-key.asc
gpg --verify examples/vodafone-festnetz/kuendigung.pdf.asc examples/vodafone-festnetz/kuendigung.pdf
```

Das Schema von `letter.json` steht in der Skill-Datei, ein vollständiges Beispiel in [`examples/vodafone-festnetz/letter.json`](examples/vodafone-festnetz/letter.json). Unbekannte Felder werden abgelehnt, Layoutgrenzen (Anschrift 6 Zeilen, max. 2 Unterzeichner …) mit klarer Fehlermeldung geprüft.

## Was rechtlich gilt (kurz)

- **Schriftform** (Wohnungsmiete, Arbeitsvertrag): Original mit eigenhändiger Unterschrift muss zugehen. E-Mail, Scan, gezeichnete Unterschrift im PDF und GPG reichen **nicht**. Bei Miete ersetzt eine qualifizierte elektronische Signatur (QES) die Schriftform, beim Arbeitsvertrag nicht.
- **Textform** (Abos, Telko, Fitness, Versicherung, Strom): E-Mail mit PDF genügt.
- **Zugang zählt**, nicht Absendung. Für Briefe Einschreiben Einwurf oder Bote mit Zeugen.

Details: [`legal.md`](.claude/skills/cancellation/legal.md).

## Datenschutz

`data/profile.json` und `out/` sind in `.gitignore` und werden mit Rechten `0600`/`0700` angelegt. Nichts verlässt den Rechner – außer dem, was du selbst verschickst. Die Unterschriftenseite lauscht nur auf `127.0.0.1` und ist nach einer Unterschrift oder 10 Minuten zu.

## Entwicklung

```bash
go test -race -cover ./...
RENDER_OUT=/tmp go test ./internal/render/   # Test-PDFs zum Ansehen
```

Aufbau: `cmd/kuendigen` (CLI), `internal/letter` (Modell + Validierung), `internal/render` (PDF, Maße in `layout.go`), `internal/docx` (Word), `internal/signui` (Unterschriftenseite), `internal/mail` (E-Mail + GPG).
