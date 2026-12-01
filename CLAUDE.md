# einfach-kündigen

Erzeugt Kündigungsschreiben nach DIN 5008 (Form B) als A4-PDF und Word-Datei. Einstieg: `/cancellation <Vertrag>` (`.claude/skills/cancellation/`).

## Aufbau

- `cmd/kuendigen` – CLI: `render`, `docx`, `sign`, `mail` (Ausgaben landen neben der `letter.json`)
- `internal/letter` – Eingabemodell + Validierung (`letter.json`, unbekannte Felder werden abgelehnt)
- `internal/render` – DIN-5008-Layout mit gopdf; alle Maße in `layout.go` (mm)
- `internal/docx` – Word-Export mit demselben Layout (reines OOXML, keine Abhängigkeit)
- `internal/signui` – lokale Einmal-Webseite (127.0.0.1 + Token) zum Zeichnen der Unterschrift
- `internal/mail` – E-Mail-Entwurf + OpenPGP-Signatur über `gpg`
- `.claude/skills/cancellation/legal.md` – Fristen und Formvorschriften
- `.claude/skills/cancellation/email.md` – Regeln für das E-Mail-Anschreiben (`email`-Block in letter.json)
- `examples/` – öffentliches Beispiel mit Fantasiedaten und Wegwerf-GPG-Schlüssel

## Daten

- `data/profile.json` – Absenderdaten, gitignored. Vorlage: `data/profile.example.json`
- `out/<datum>-<slug>/` – ein Ordner pro Kündigung, gitignored (enthält personenbezogene Daten)

## Entwicklung

```bash
go test -race -cover ./...
RENDER_OUT=/tmp go test ./internal/render/   # Test-PDFs zum Ansehen schreiben
```

Layoutänderungen immer mit `pdftotext -bbox` gegen die Maße in `layout.go` prüfen.
