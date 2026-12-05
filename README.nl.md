# Feuillet

**Uw pdf's en kantoordocumenten verwerkt op uw eigen computer — nooit op internet.**

[Français](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · Licentie [GPL-3.0](LICENSE) · Windows 10 en 11 (x64 en ARM)

Twee pdf's samenvoegen, een te zware scan verkleinen, een rijksregisternummer verwijderen voor u een document verstuurt: dat gebeurt vaak op een gratis website… die dan een kopie van uw documenten ontvangt. Voor een patiëntendossier, een identiteitsbewijs of een HR-document is dat een **datalek** in de zin van de AVG (GDPR).

Feuillet doet dit allemaal **op de pc, zonder verbinding**: er verlaten geen gegevens de computer.

## Wat Feuillet kan

| Behoefte | Functie |
|---|---|
| Samenvoegen, splitsen | samenvoegen, splitsen, pagina's extraheren en herschikken, draaien, afbeeldingen (scans, foto's) → pdf |
| Beveiligen | AES-256-versleuteling met wachtwoord, een gekend wachtwoord verwijderen, watermerk "KOPIE" |
| Verkleinen | compressie van afbeeldingen in een pdf, verkleinen |
| **Echt onleesbaar maken** | de tekst wordt **verwijderd** uit de pdf (niet enkel bedekt met een zwarte rechthoek): rijksregisternummer, IBAN, e-mail, telefoon, gekozen termen; controlerapport |
| **Controle vóór verzending** | op een volledige map: auteurs, opmerkingen, wijzigingen bijhouden, verborgen Excel-bladen, **gps-positie van foto's**; "Opschonen" maakt nette kopieën |
| **eID-handtekening controleren** | integriteit van een pdf ondertekend met een **Belgische identiteitskaart**, certificaatketen, niveau "gekwalificeerd" volgens de Europese vertrouwenslijst (eIDAS) |
| Archiveren | conversie naar PDF/A-2b; OCR (doorzoekbare tekst) met de optionele module Tesseract |
| Zoeken | tekst extraheren, zoeken in een reeks pdf's |

## De beloftes

- **Geen netwerk, gecontroleerd**: het programma bevat geen netwerkcode. Dat wordt bij elke versie automatisch nagegaan en is te controleren met Process Monitor. Het label "Offline" is altijd zichtbaar.
- **Nooit overschrijven**: elke bewerking maakt een **nieuw bestand**; uw originelen worden nooit gewijzigd.
- **Niets te installeren, geen account**: één bestand `feuillet.exe`, ook bruikbaar vanaf een USB-stick.
- **Handtekeningen: eerlijk over de grenzen** — offline kan de intrekking van een certificaat (OCSP/CRL) niet worden gecontroleerd. Feuillet zegt dat uitdrukkelijk ("handtekening intact, keten geldig, intrekking niet gecontroleerd") en toont nooit zomaar "geldig".

## Starten

1. Download `feuillet-<versie>-windows-amd64.zip` (gewone pc) of `…-arm64.zip` (ARM-pc) van de releasepagina.
2. Pak uit en dubbelklik op `feuillet.exe`. De interface opent in de taal van Windows (Frans, Nederlands, Engels of Duits).
3. Sleep uw bestanden in het venster (of "Bestanden toevoegen…"), kies de bewerking, controleer de samenvatting en bevestig.

Integriteit controleren: `certutil -hashfile feuillet.exe SHA256`, te vergelijken met `SHA256SUMS`.

**OCR (optioneel)**: plaats **Tesseract** (Apache-2.0) in een map `tesseract\` naast `feuillet.exe`, met de talen `fra` / `nld`. Feuillet downloadt nooit iets.

## Nieuw in 2.1

- **Ondertekenen met de eID** (PAdES, pincode gevraagd door Windows, zonder internet): `feuillet.exe sign contract.pdf`.
- **Formulieren invullen**: `feuillet.exe form fields formulier.pdf`, `feuillet.exe form fill formulier.pdf --valeurs waarden.json`.
- **Twee PDF's vergelijken** (tekst, pagina's, afbeeldingen, metadata, handtekeningen): `feuillet.exe compare v1.pdf v2.pdf`.
- **Office → PDF** met de optionele module LibreOffice draagbaar (map `libreoffice\` naast `feuillet.exe`; apart proces, tijdelijk profiel, macro's uit): `feuillet.exe convert verslag.docx`.

## Opdrachtregel

```bat
feuillet.exe merge a.pdf b.pdf -o c.pdf --yes
feuillet.exe redact contract.pdf --preset rrn,iban
feuillet.exe check "C:\Te versturen map" --recursive
feuillet.exe --help
```

Afsluitcodes: 0 OK · 1 waarschuwingen · 2 problemen · 3 fout · 4 onderbroken · 6 geweigerd · 7 verkeerd gebruik.

Feuillet is een **zelfstandig product**; de consoles **Casse** en **Établi** starten het als het in hun map `outils\` staat.
