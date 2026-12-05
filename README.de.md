# Feuillet

**Ihre PDFs und Bürodokumente, auf Ihrem eigenen Computer bearbeitet — nie im Internet.**

[Français](README.md) · [Nederlands](README.nl.md) · [English](README.en.md) · Lizenz [GPL-3.0](LICENSE) · Windows 10 und 11 (x64 und ARM)

Zwei PDFs zusammenführen, einen zu großen Scan verkleinern, eine Nationalregisternummer vor dem Versand entfernen: Das geschieht oft auf einer kostenlosen Website… die dann eine Kopie Ihrer Dokumente erhält. Bei einer Patientenakte, einem Ausweis oder einem Personaldokument ist das eine **Datenpanne** im Sinne der DSGVO.

Feuillet erledigt all das **auf dem Computer, ohne Verbindung**: Keine Daten verlassen den Rechner.

## Was Feuillet kann

| Bedarf | Funktion |
|---|---|
| Zusammenstellen, aufteilen | Zusammenführen, Aufteilen, Extrahieren und Umordnen von Seiten, Drehen, Bilder (Scans, Fotos) → PDF |
| Schützen | AES-256-Verschlüsselung mit Kennwort, Entfernen eines bekannten Kennworts, Wasserzeichen „KOPIE“ |
| Verkleinern | Komprimierung der Bilder eines PDF, Größenänderung |
| **Wirklich schwärzen** | Der Text wird aus dem PDF **entfernt** (nicht nur schwarz überdeckt): Nationalregisternummer, IBAN, E-Mail, Telefon, gewählte Begriffe; Prüfbericht |
| **Vor dem Versand prüfen** | in einem ganzen Ordner: Autoren, Kommentare, nachverfolgte Änderungen, ausgeblendete Excel-Blätter, **GPS-Position von Fotos**; „Bereinigen“ erzeugt saubere Kopien |
| **eID-Signatur prüfen** | Integrität eines mit dem **belgischen Personalausweis** signierten PDF, Zertifikatskette, Stufe „qualifiziert“ laut EU-Vertrauensliste (eIDAS) |
| **Mit der eID signieren** | PAdES-Signatur eines PDF mit dem **belgischen Personalausweis** (PIN wird von Windows abgefragt), ohne Fremdsoftware und ohne Internet |
| Formular ausfüllen | Felder eines PDF-Formulars auflisten und ausfüllen (Oberfläche oder JSON-Datei) |
| Vergleichen | zwei Fassungen eines PDF: Text Seite für Seite, Seiten, Bilder, Metadaten, Signaturen |
| Umwandeln | Word-, Excel-, PowerPoint-, OpenDocument-Dokumente → PDF mit dem optionalen Modul LibreOffice |
| Archivieren | Umwandlung in PDF/A-2b; OCR (durchsuchbarer Text) mit dem optionalen Modul Tesseract |
| Suchen | Textextraktion, Suche in mehreren PDFs |

## Die Versprechen

- **Kein Netzwerk, nachgeprüft**: Das Programm enthält keinen Netzwerkcode; das wird bei jeder Version automatisch geprüft und lässt sich mit Process Monitor nachvollziehen. Das Abzeichen „Offline“ ist immer sichtbar.
- **Nie überschreiben**: Jeder Vorgang erstellt eine **neue Datei**; Ihre Originale werden nie verändert.
- **Nichts zu installieren, kein Konto**: eine einzige `feuillet.exe`, auch vom USB-Stick nutzbar.
- **Signaturen: ehrlich über die Grenzen** — offline kann der Widerruf eines Zertifikats (OCSP/CRL) nicht geprüft werden. Feuillet sagt das deutlich („Signatur intakt, Kette gültig, Widerruf nicht geprüft“) und zeigt nie ein bloßes „gültig“.

## Erste Schritte

1. Laden Sie `feuillet-<version>-windows-amd64.zip` (normaler PC) oder `…-arm64.zip` (ARM-PC) von der Release-Seite herunter.
2. Entpacken und `feuillet.exe` doppelklicken. Die Oberfläche öffnet sich in der Sprache von Windows (Französisch, Niederländisch, Englisch oder Deutsch).
3. Ziehen Sie Ihre Dateien auf das Fenster (oder „Dateien hinzufügen…“), wählen Sie den Vorgang, prüfen Sie die Zusammenfassung, bestätigen Sie.

Integrität: `certutil -hashfile feuillet.exe SHA256`, mit `SHA256SUMS` vergleichen. **OCR (optional)**: **Tesseract** (Apache-2.0) in einen Ordner `tesseract\` neben `feuillet.exe` legen. **Office → PDF (optional)**: **LibreOffice portable** (MPL-2.0) in einen Ordner `libreoffice\` neben `feuillet.exe` legen (eigener Prozess, temporäres Profil, Makros deaktiviert). Feuillet lädt nie etwas herunter.

**Signatur mit der eID**: Stecken Sie die Karte in das Lesegerät (Windows erkennt die belgische eID, sonst die offizielle eID-Software installieren). Der Schlüssel verlässt nie die Karte, **Windows fragt die PIN ab**, nach Ihrer Bestätigung. Unsichtbare Signatur (PAdES B-B) ohne Zeitstempel (der Internet bräuchte): Es gilt die Uhrzeit des Computers.

## Befehlszeile

```bat
feuillet.exe merge a.pdf b.pdf -o c.pdf --yes
feuillet.exe redact vertrag.pdf --preset rrn,iban
feuillet.exe check "C:\Zu versendender Ordner" --recursive
feuillet.exe sign vertrag.pdf --raison "Genehmigt" --lieu Eupen
feuillet.exe --lang de --help
```

Rückgabecodes: 0 OK · 1 Warnungen · 2 Probleme · 3 Fehler · 4 unterbrochen · 6 abgelehnt · 7 Bedienungsfehler (auch: eine Ausgabe, die eine vorhandene Datei überschreiben würde).

Feuillet ist ein **eigenständiges Produkt**; die Konsolen **Casse** und **Établi** starten es, wenn es in ihrem Ordner `outils\` liegt.

*Deutsche Übersetzung erstellt ohne Muttersprachler: Hinweise auf Fehler sind willkommen.*
