# Feuillet

**Your PDFs and office documents, processed on your own computer — never on the Internet.**

[Français](README.md) · [Nederlands](README.nl.md) · [Deutsch](README.de.md) · [GPL-3.0](LICENSE) licence · Windows 10 and 11 (x64 and ARM)

Merging two PDFs, shrinking a heavy scan, removing a national register number before sending a document: these are often done on a free website… which then receives a copy of your documents. For a patient file, an ID card or an HR document, that is a **data breach** under the GDPR.

Feuillet does all of this **on the computer, offline**: no data ever leaves the machine.

## What Feuillet does

| Need | Feature |
|---|---|
| Combine, split | merge, split, extract and reorder pages, rotate, images (scans, photos) → PDF |
| Protect | AES-256 password encryption, removal of a known password, "COPY" watermark |
| Shrink | compression of the images inside a PDF, resizing |
| **Real redaction** | text is **removed** from the PDF (not just covered by a black box): national register number, IBAN, e-mail, phone, chosen terms; verification report |
| **Pre-send check** | on a whole folder: authors, comments, tracked changes, hidden Excel sheets, **GPS location in photos**; "Clean" produces clean copies |
| **Verify an eID signature** | integrity of a PDF signed with a **Belgian identity card**, certificate chain, "qualified" level according to the EU trusted list (eIDAS) |
| Archive | PDF/A-2b conversion; OCR (searchable text) with the optional Tesseract module |
| Search | text extraction, search across a batch of PDFs |

## The promises

- **Zero network, verified**: the program contains no networking code; this is checked automatically for every version and can be verified with Process Monitor. The "Offline" badge is always shown.
- **Never overwrites**: every operation creates a **new file**; your originals are never changed.
- **Nothing to install, no account**: a single `feuillet.exe`, usable from a USB stick.
- **Signatures: honest about limits** — offline, certificate revocation (OCSP/CRL) cannot be checked. Feuillet says so plainly ("signature intact, chain valid, revocation not checked") and never shows a bare "valid".

## Getting started

1. Download `feuillet-<version>-windows-amd64.zip` (regular PC) or `…-arm64.zip` (ARM PC) from the releases page.
2. Unzip and double-click `feuillet.exe`. The interface opens in the Windows language (French, Dutch, English or German).
3. Drop your files on the window (or "Add files…"), choose the operation, review the summary, confirm.

Integrity: `certutil -hashfile feuillet.exe SHA256`, compare with `SHA256SUMS`. **OCR (optional)**: put **Tesseract** (Apache-2.0) in a `tesseract\` folder next to `feuillet.exe`. Feuillet never downloads anything.

## New in 2.1

- **Sign with the eID** (PAdES, PIN asked by Windows, no Internet): `feuillet.exe sign contract.pdf`.
- **Fill forms**: `feuillet.exe form fields form.pdf`, `feuillet.exe form fill form.pdf --valeurs values.json`.
- **Compare two PDFs** (text, pages, images, metadata, signatures): `feuillet.exe compare v1.pdf v2.pdf`.
- **Office → PDF** with the optional portable LibreOffice module (`libreoffice\` folder next to `feuillet.exe`; separate process, temporary profile, macros off): `feuillet.exe convert report.docx`.

## Command line

```bat
feuillet.exe merge a.pdf b.pdf -o c.pdf --yes
feuillet.exe redact contract.pdf --preset rrn,iban
feuillet.exe check "C:\Folder to send" --recursive
feuillet.exe --help
```

Exit codes: 0 OK · 1 warnings · 2 problems · 3 error · 4 interrupted · 6 refused · 7 usage error (including an output that would overwrite an existing file).

Feuillet is a **standalone product**; the **Casse** and **Établi** consoles launch it when it is present in their `outils\` folder.
