# E-Mail-Anschreiben

Die E-Mail begleitet das PDF. Sie wiederholt den Brief nicht, sondern sagt in wenigen Sätzen, was anliegt, und bittet um die Bestätigungen, die der Nutzer braucht.

## Regeln

- **Siezen**, außer der Nutzer duzt den Empfänger nachweislich. Anrede mit Namen und Titel wie im Brief („Sehr geehrter Herr Dr. Beispiel,"), bei Firmen „Sehr geehrte Damen und Herren,".
- **Ein Gedanke pro Absatz**, 3–6 kurze Absätze, insgesamt unter ~120 Wörtern.
- **Erster Absatz**: Bezug + Kündigung + Termin. Gab es ein Telefonat, darauf verweisen („wie telefonisch angekündigt").
- **Bestätigung**: immer Eingang **und** Beendigungsdatum erbitten – bei Schriftform-Verträgen, die nur per E-Mail gehen, ist diese Antwort der einzige Nachweis.
- **Nebenabreden** (Kulanz, Mietverzicht, Übergabe, Rückgabe von Geräten): je ein Absatz mit Grund in einem Satz und der Bitte um **schriftliche** Bestätigung. Mündliche Zusagen sind später nicht beweisbar.
- **Termine** aus dem Brief übernehmen, nicht neu erfinden. Wochentag + Datum (`Montag, den 18.01.2027`) und Wochentag gegen den Kalender prüfen.
- Kein Business-Speak („diesbezüglich", „im Nachgang"), keine Floskeln („Ich hoffe, es geht Ihnen gut"), keine Begründung der Kündigung selbst.
- Optional als letzter Absatz „Vielen Dank". Grußformel, Name, Kontaktblock, Hinweis auf das PDF und SHA-256 fügt `kuendigen mail` selbst an – nicht in `email.body` schreiben.
- Bei `form: schriftform` hängt `kuendigen mail` automatisch an, dass das Original per Post folgt. Will der Nutzer **nur** per E-Mail kündigen, darauf hinweisen, dass das Original dann trotzdem nachgeschickt werden sollte (§ 568 BGB / § 623 BGB).
- Mehrere Empfänger (z. B. zwei Vermieter): Hauptansprechpartner in `email.to`, die anderen in `email.cc`.

## Beispiel (`email`-Block)

```json
"email": {
  "to": "vermieter@example.com",
  "cc": ["mitvermieterin@example.com"],
  "salutation": "Sehr geehrter Herr Dr. Beispiel,",
  "body": [
    "wie telefonisch angekündigt, erhalten Sie anbei meine Kündigung des Mietvertrags für die Wohnung Musterstraße 12 (2. OG links) zum 28.02.2027.",
    "Bitte bestätigen Sie mir kurz den fristgerechten Eingang und das Mietende zum 28.02.2027.",
    "Für die Wohnungsübergabe schlage ich Samstag, den 16.01.2027, oder Montag, den 18.01.2027, vormittags vor. Passt Ihnen einer der Termine?",
    "Außerdem hatte ich Sie am Telefon gebeten, aus Kulanz auf die Miete für Februar 2027 zu verzichten. Grund ist der Wasserschaden im Bad zu Beginn des Mietverhältnisses. Können Sie mir bitte schriftlich bestätigen, ob das möglich ist?",
    "Vielen Dank"
  ]
}
```
