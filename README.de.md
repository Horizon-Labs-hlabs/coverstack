<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/coverstack-logo-light.svg">
    <img src="docs/assets/coverstack-logo.svg" alt="Coverstack" width="420">
  </picture>
</p>

<p align="center"><b>Deine Versicherungen, Verträge und Monatsfinanzen an einem verschlüsselten Ort. Auf deinem eigenen Server.</b></p>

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

- **Versicherungen** mit den Werten, die zur Art passen, Leistungen, Selbstbeteiligung, Ansprechpartner, Schaden-Hotline und verschlüsselten Dokumenten.
- **Kombi-Verträge** mit mehreren Versicherungen. Ein Ansprechpartner, zum Beispiel dein Makler, gilt für beliebig viele Verträge.
- **Ausnahmen:** Bonus fällt aus, weniger Gehalt wegen unbezahltem Urlaub? Trag es nur für diese Monate ein.
- **Stände mit Verlauf:** Neuer Kontostand in Sekunden, dazu die Entwicklung deines Vermögens.
- **Dashboard:** Vermögen, Vorsorge und Absicherung auf einer Seite, im Vollbild und mit Details per Klick.
- **Altersvorsorge:** Riester, Rürup und das neue Altersvorsorgedepot mit Zulagen und möglicher Entwicklung.
- **Verweise auf Dokumente** in Paperless-ngx oder einem anderen Archiv.
- **Kündigungsfristen:** Coverstack rechnet aus, bis wann du kündigen musst.
- **Monatsplan:** Gehalt, feste Kosten und Sparraten mit ihrem Intervall eintragen, bis zu 36 Monate vorausschauen.
- **Urlaub und Pläne** mit mehreren Zahlungen, jede in ihrem Monat.
- **Konten und Anlagen** mit Nettovermögen und voraussichtlichem Kontostand.
- **Haushalt:** gemeinsame Kosten und Budgets. In deinem Plan zählt nur dein Anteil, und Coverstack rechnet aus, wer wem was schuldet.
- **Freigaben:** Lass andere einzelne Bereiche lesen, zum Beispiel nur Versicherungen oder nur Anlagen. Du kannst das jederzeit beenden.

![Haushalt mit gemeinsamen Kosten, eigenem Anteil, Budgets und Ausgleich](docs/screenshots/household.jpg)

Coverstack rechnet mit dem, was du einträgst. Es verbindet sich nicht mit deiner Bank und berät dich nicht.

## Sicherheit zuerst

- Jeder Bereich hat seinen eigenen Schlüssel, geschützt durch dein Passwort. Nur wer Zugriff hat, kann ihn öffnen. In der Datenbank steht kein Vertrag und kein Betrag im Klartext.
- Admins laden ein, sperren und löschen. Deine Daten sehen sie nicht.
- Zwei-Faktor-Anmeldung ist Pflicht, per App oder über deinen [Identity Provider](docs/oidc.md) (OIDC). Für den Notfall gibt es einen Wiederherstellungsschlüssel.
- Keine Telemetrie, keine Verbindungen nach außen außer zu deinem Identity Provider, wenige und geprüfte Abhängigkeiten.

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
