<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/coverstack-logo-light.svg">
    <img src="docs/assets/coverstack-logo.svg" alt="Coverstack" width="420">
  </picture>
</p>

<p align="center"><b>Deine Versicherungen, Verträge und Monatsfinanzen an einem verschlüsselten Ort. Auf deinem eigenen Server.</b></p>

<p align="center"><a href="README.md">English</a> · <a href="docs/security.md">Sicherheit</a> (englisch)</p>

Welche Versicherung habe ich, und was deckt sie ab? Wen rufe ich nach einem Schaden an? Was wird im März abgebucht?
Coverstack beantwortet das, ohne dass du in Ordnern wühlst.

![Übersicht mit frei verfügbarem Geld, Ausgaben, Versicherungen, Vermögen und den nächsten 12 Monaten](docs/screenshots/dashboard.jpg)

## Was es kann

- **Versicherungen** mit Leistungen, Selbstbeteiligung, Ansprechpartner, Schaden-Hotline und verschlüsselten Dokumenten.
- **Kündigungsfristen:** Coverstack rechnet aus, bis wann du kündigen musst.
- **Monatsplan:** Gehalt, feste Kosten und Sparraten mit ihrem Intervall eintragen, bis zu 36 Monate vorausschauen.
- **Urlaub und Pläne** mit mehreren Zahlungen, jede in ihrem Monat.
- **Konten und Anlagen** mit Nettovermögen und voraussichtlichem Kontostand.

Coverstack rechnet mit dem, was du einträgst. Es verbindet sich nicht mit deiner Bank und berät dich nicht.

## Sicherheit zuerst

- Jedes Konto hat seinen eigenen Schlüssel, geschützt durch dein Passwort. In der Datenbank steht kein Vertrag und kein Betrag im Klartext.
- Admins laden ein, sperren und löschen. Deine Daten sehen sie nicht.
- Zwei-Faktor-Anmeldung ist Pflicht. Für den Notfall gibt es einen Wiederherstellungsschlüssel.
- Keine Telemetrie, keine Verbindungen nach außen, wenige und geprüfte Abhängigkeiten.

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

Alle Einstellungen stehen in der [englischen README](README.md#configuration).

## Lizenz

[AGPL-3.0](LICENSE). Coverstack ist ein Projekt von [Horizon Labs](https://hlabs.biz).
