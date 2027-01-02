<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/coverstack-logo-light.svg">
    <img src="docs/assets/coverstack-logo.svg" alt="Coverstack" width="420">
  </picture>
</p>

<p align="center"><b>Deine Versicherungen, Altersvorsorge und Monatsfinanzen an einem verschlüsselten Ort. Auf deinem eigenen Server.</b></p>

<p align="center">
  <a href="https://github.com/Horizon-Labs-hlabs/coverstack/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/Horizon-Labs-hlabs/coverstack/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/Horizon-Labs-hlabs/coverstack/releases"><img alt="Aktuelle Version" src="https://img.shields.io/github/v/tag/Horizon-Labs-hlabs/coverstack?sort=semver&label=version"></a>
  <a href="LICENSE"><img alt="Lizenz: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-blue"></a>
  <a href="https://github.com/Horizon-Labs-hlabs/coverstack/pkgs/container/coverstack"><img alt="Container-Image auf ghcr.io" src="https://img.shields.io/badge/image-ghcr.io-2496ED?logo=docker&logoColor=white"></a>
</p>

<p align="center"><a href="https://hlabs.biz/coverstack.html">Website</a> · <a href="README.md">English</a> · <a href="docs/security.md">Sicherheit</a> · <a href="docs/kubernetes.md">Kubernetes</a> · <a href="docs/oidc.md">OIDC</a> (englisch)</p>

Welche Versicherung habe ich, und was deckt sie ab? Wen rufe ich nach einem Schaden an? Was wird im März abgebucht?
Coverstack beantwortet das, ohne dass du in Ordnern wühlst.

![Übersicht mit frei verfügbarem Geld, Ausgaben, Versicherungen, Vermögen und den nächsten 12 Monaten](docs/screenshots/dashboard.jpg)

## Was es kann

- **Versicherungen:** dreizehn [Arten](#versicherungsarten) mit eigenen Feldern, dazu Leistungen, Selbstbeteiligung, Ansprechpartner, Schaden-Hotline und verschlüsselten Dokumenten.
- **Kombi-Verträge** mit mehreren Versicherungen, auch mit Altersvorsorge, zum Beispiel Rürup mit BU. Ein Ansprechpartner, zum Beispiel dein Makler, gilt für beliebig viele Verträge.
- **Ausnahmen:** Bonus fällt aus, weniger Gehalt wegen unbezahltem Urlaub? Trag es nur für diese Monate ein.
- **Stände mit Verlauf:** Neuer Kontostand in Sekunden, dazu interaktive Grafiken mit Zuwachs und Abnahme, je Zeitraum und Konto.
- **Dashboard:** Vermögen, Vorsorge und Absicherung auf einer Seite, im Vollbild und mit Details per Klick.
- **[Altersvorsorge](#altersvorsorge-und-geldanlage):** Riester, Rürup, das neue Altersvorsorgedepot, Betriebsrente und private Rente.
- **Verweise auf Dokumente** in Paperless-ngx oder einem anderen Archiv.
- **Kündigungsfristen:** Coverstack rechnet aus, bis wann du kündigen musst.
- **Monatsplan:** Gehalt, feste Kosten und Sparraten mit ihrem Intervall eintragen, bis zu 36 Monate am Stück ansehen, voraus und zurück.
- **Urlaub und Pläne** mit mehreren Zahlungen, jede in ihrem Monat.
- **Konten und Anlagen** mit Nettovermögen und voraussichtlichem Kontostand.
- **Fürs Handy gemacht:** als App auf den Home-Bildschirm legen, 7 Tage angemeldet bleiben und einmal im Monat an die Kontostände erinnern lassen.
- **Haushalt:** gemeinsame Kosten und Budgets. In deinem Plan zählt nur dein Anteil, und Coverstack rechnet aus, wer wem was schuldet.
- **Freigaben:** Lass andere einzelne Bereiche lesen, zum Beispiel nur Versicherungen oder nur Anlagen. Du kannst das jederzeit beenden.

![Haushalt mit gemeinsamen Kosten, eigenem Anteil, Budgets und Ausgleich](docs/screenshots/household.jpg)

Coverstack rechnet mit dem, was du einträgst. Es verbindet sich nicht mit deiner Bank und berät dich nicht.

| | |
|---|---|
| ![Altersvorsorgedepot mit Grund- und Kinderzulage und möglicher Entwicklung](docs/screenshots/pension.jpg) | ![Dashboard mit Nettovermögen, Sparraten, Versicherungen und Verlauf](docs/screenshots/review.jpg) |
| Altersvorsorge mit Zulagen | Dashboard |
| ![Vermögen über ein Jahr mit dem Stand jedes Kontos an einem Tag, dazu Zuwachs und Abnahme je Monat](docs/screenshots/wealth.jpg) | <img src="docs/screenshots/phone.jpg" alt="Coverstack auf dem Handy: Übersicht mit Kennzahlen, geplanten Ausgaben und der Leiste unten" width="220"> |
| Vermögen zum Erkunden | Auf dem Handy |

## Versicherungsarten

Jede Art hat ihre eigenen Felder. Typische Leistungen fügst du mit einem Klick hinzu, eigene kannst du ergänzen.

| Art | Felder, zum Beispiel |
|---|---|
| Haftpflicht | Versicherungssumme, Tarif für Single, Paar oder Familie |
| Hausrat, Wohngebäude | Versicherungssumme oder Wert 1914, Wohnfläche, Elementarschäden, grobe Fahrlässigkeit, Unterversicherungsverzicht |
| Kfz | Haftpflicht, Teil- oder Vollkasko, SF-Klassen, Selbstbeteiligungen, Fahrleistung, wer fahren darf |
| Berufsunfähigkeit | monatliche Rente, Versicherungs- und Leistungsdauer, jährliche Steigerungen, Karenzzeit, Bruttobeitrag |
| Leben | Risikoleben, Kapitalleben oder Rentenversicherung, Summe im Todesfall, garantierte und voraussichtliche Auszahlung, Rückkaufswert, Bezugsrecht |
| Kranken | gesetzlich, privat oder Zusatz, Erstattungen, Krankentagegeld, Zuschuss vom Arbeitgeber |
| Pflegezusatz | Tagegeld, Kosten oder Rente, Betrag je Pflegegrad, Wartezeit, staatliche Förderung |
| Zahnzusatz | Erstattung für Zahnersatz und Behandlung, Zahnreinigung, Höchstbetrag in den ersten Jahren |
| Rechtsschutz | Versicherungssumme, Wartezeit |
| Unfall | Grundsumme, Progression mit Auszahlung bei Vollinvalidität, Summe im Todesfall, Rente |
| Reise | Versicherungssumme, höchste Reisedauer, Region |
| Tier | Tierhalterhaftpflicht, OP- oder Krankenvollschutz, Höchstbetrag pro Jahr, Erstattung und GOT-Satz |

Dazu kommen „Sonstiges“ für alles andere und der Kombi-Vertrag für mehrere Versicherungen in einem Vertrag. Er kann auch eine Altersvorsorge enthalten: Ihr Anteil am Beitrag zählt als Sparen, der Rest als Versicherung.

## Altersvorsorge und Geldanlage

| Vertrag | Was Coverstack ausrechnet |
|---|---|
| Altersvorsorgedepot (ab 2027) | Grund- und Kinderzulage, Beitrag für die volle Zulage |
| Riester | Zulagen nach Einkommen und Kindern, auf Wunsch ab 2027 mit den neuen Regeln |
| Rürup (Basisrente) | höchste Steuerersparnis im Jahr mit deinem Grenzsteuersatz |
| Betriebsrente, private Rente | Zuschuss vom Arbeitgeber, garantierte und voraussichtliche Werte laut Anbieter |

Auch ETF-Sparpläne, Rücklagen und Bausparverträge haben eigene Felder, mit Sparziel und Zieljahr.

Die mögliche Entwicklung rechnet mit der Rendite, die du annimmst, vor Steuern und Inflation. Das ist eine Rechenhilfe, keine Zusage.

## Sicherheit zuerst

- Jeder Bereich hat seinen eigenen Schlüssel, geschützt durch dein Passwort. Nur wer Zugriff hat, kann ihn öffnen. In der Datenbank steht kein Vertrag und kein Betrag im Klartext.
- Admins laden ein, sperren und löschen. Deine Daten sehen sie nicht.
- Zwei-Faktor-Anmeldung ist Pflicht, per App oder über deinen [Identity Provider](docs/oidc.md) (OIDC). Für den Notfall gibt es einen Wiederherstellungsschlüssel.
- Keine Telemetrie, keine Verbindungen nach außen außer zu deinem Identity Provider und zu den Mitteilungsdiensten der Browser, auf denen Mitteilungen eingeschaltet sind, wenige und geprüfte Abhängigkeiten.

Was Coverstack **nicht** leisten kann, steht ebenfalls in der [Sicherheitsarchitektur](docs/security.md).

## Starten

```sh
git clone https://github.com/Horizon-Labs-hlabs/coverstack.git
cd coverstack/deploy
./gen-secrets.sh
docker compose up -d --build
docker compose logs app | grep setup_token
```

Öffne <http://localhost:8080> und lege mit dem Token das erste Konto an. Sichere danach die Datenbank und
`deploy/secrets/encryption_key` an verschiedenen Orten. Ohne den Schlüssel kann sich niemand anmelden.

**Lieber das fertige Image?** Es liegt für amd64 und arm64 unter `ghcr.io/horizon-labs-hlabs/coverstack`. Trage in
`deploy/.env` die Zeile `CS_IMAGE=ghcr.io/horizon-labs-hlabs/coverstack:latest` ein und starte mit
`docker compose pull app && docker compose up -d`, ohne `--build`.

Für Kubernetes gibt es ein Helm-Chart mit [Rancher Fleet](docs/kubernetes.md).

Alle Einstellungen stehen in der [englischen README](README.md#configuration).

## Lizenz

[AGPL-3.0](LICENSE). [Coverstack](https://hlabs.biz/coverstack.html) ist ein Projekt von [Horizon Labs](https://hlabs.biz).
