#!/usr/bin/env python3
"""Génère le corpus de test de Feuillet avec des outils PDF indépendants
(reportlab, pikepdf/qpdf, pypdf, pyHanko, Pillow). Ces outils ne servent
qu'aux tests ; aucun n'est embarqué dans Feuillet.

Usage : <venv>/bin/python tools/genpdfcorpus/gen.py casse/feuillet/internal/testdata
"""
import datetime, io, os, sys, zipfile
from reportlab.pdfgen import canvas
from reportlab.lib.pagesizes import A4
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
import reportlab
import pikepdf
from PIL import Image, ImageDraw

out = sys.argv[1]
os.makedirs(out, exist_ok=True)
P = lambda n: os.path.join(out, n)

# 1. Document simple, 3 pages, métadonnées.
c = canvas.Canvas(P("simple.pdf"), pagesize=A4)
c.setAuthor("Jean Dupont"); c.setTitle("Dossier patient 4711"); c.setCreator("Logiciel X"); c.setSubject("Confidentiel")
for i in range(1, 4):
    c.setFont("Helvetica", 14)
    c.drawString(72, 760, f"Page {i} de 3")
    c.drawString(72, 740, "Numéro de registre national : 85.07.30-033.28")
    c.drawString(72, 720, "Élève à Liège — 12,50 €")
    c.showPage()
c.save()

# 2. Police TrueType incorporée (Type0 Identity-H + ToUnicode).
pdfmetrics.registerFont(TTFont("Vera", os.path.join(os.path.dirname(reportlab.__file__), "fonts", "Vera.ttf")))
c = canvas.Canvas(P("type0.pdf"), pagesize=A4)
c.setFont("Vera", 12)
c.drawString(72, 760, "Unicode : œuvre, Ærø, ∑ ≤ ≥, Łódź")
c.drawString(72, 740, "Deuxième ligne de texte")
c.showPage(); c.save()

# 3. Flux d'objets et xref en flux (qpdf), linéarisé.
with pikepdf.open(P("simple.pdf")) as pdf:
    pdf.save(P("objstm.pdf"), object_stream_mode=pikepdf.ObjectStreamMode.generate, compress_streams=True)
    pdf.save(P("linearized.pdf"), linearize=True)

# 4. Chiffrements.
for name, R, aes in [("rc4-40", 2, False), ("rc4-128", 3, False), ("aes128", 4, True), ("aes256", 6, True)]:
    with pikepdf.open(P("simple.pdf")) as pdf:
        pdf.save(P(name + ".pdf"), encryption=pikepdf.Encryption(user="utilisateur", owner="proprietaire", R=R, aes=aes, metadata=(R >= 4),
                 allow=pikepdf.Permissions(print_highres=False, modify_other=False, extract=False)))
with pikepdf.open(P("simple.pdf")) as pdf:
    pdf.save(P("aes256-nouser.pdf"), encryption=pikepdf.Encryption(user="", owner="proprietaire", R=6))

# 5. Mise à jour incrémentale (ajout d'une page).
with pikepdf.open(P("simple.pdf"), allow_overwriting_input=True) as pdf:
    pass
import shutil
shutil.copy(P("simple.pdf"), P("incremental.pdf"))
from pypdf import PdfWriter, PdfReader
w = PdfWriter(P("incremental.pdf"), incremental=True)
w.add_blank_page(width=595, height=842)
w.add_metadata({"/Title": "Titre modifié"})
with open(P("incremental.pdf"), "ab") as f:
    pass
w.write(P("incremental.pdf"))

# 6. xref cassée (décalage startxref faux).
data = open(P("simple.pdf"), "rb").read()
i = data.rfind(b"startxref")
data = data[:i] + b"startxref\n123\n%%EOF\n"
open(P("broken-xref.pdf"), "wb").write(data)

# 7. Images JPEG et PNG avec transparence + photo avec EXIF/GPS.
img = Image.new("RGB", (400, 300), (200, 30, 30)); d = ImageDraw.Draw(img); d.rectangle([50, 50, 350, 250], fill=(30, 30, 200))
exif = Image.Exif()
exif[0x010F] = "Fabricant Téléphone"; exif[0x0110] = "Modèle X"; exif[0x0131] = "Logiciel Photo"; exif[0x013B] = "Marie Martin"
gps = exif.get_ifd(0x8825)
gps[1] = "N"; gps[2] = (50.0, 37.0, 57.0); gps[3] = "E"; gps[4] = (5.0, 34.0, 12.0)
img.save(P("photo-gps.jpg"), quality=90, exif=exif)
rgba = Image.new("RGBA", (200, 200), (0, 128, 0, 0)); ImageDraw.Draw(rgba).ellipse([20, 20, 180, 180], fill=(0, 128, 0, 200))
rgba.save(P("alpha.png"))
c = canvas.Canvas(P("images.pdf"), pagesize=A4)
c.drawImage(P("photo-gps.jpg"), 72, 400, width=400, height=300)
c.drawImage(P("alpha.png"), 72, 100, width=200, height=200, mask="auto")
c.showPage(); c.save()

# 8. JavaScript et pièce jointe (contrôle « avant envoi »).
with pikepdf.open(P("simple.pdf")) as pdf:
    pdf.Root.OpenAction = pikepdf.Dictionary(S=pikepdf.Name.JavaScript, JS=pikepdf.String("app.alert('bonjour');"))
    pdf.attachments["note.txt"] = pikepdf.AttachedFileSpec(pdf, b"contenu cache", mime_type="text/plain")
    pdf.save(P("js-attach.pdf"))

# 9. Signatures (pyHanko) avec une PKI de test générée.
from cryptography import x509
from cryptography.x509.oid import NameOID, ExtendedKeyUsageOID
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import rsa, ec
now = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(days=1)

def mk(subject, issuer_name, issuer_key, key, ca, days=3650, eku=None, qc=False):
    b = (x509.CertificateBuilder().subject_name(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, subject), x509.NameAttribute(NameOID.COUNTRY_NAME, "BE")]))
         .issuer_name(issuer_name).public_key(key.public_key()).serial_number(x509.random_serial_number())
         .not_valid_before(now).not_valid_after(now + datetime.timedelta(days=days))
         .add_extension(x509.BasicConstraints(ca=ca, path_length=None), critical=True)
         .add_extension(x509.SubjectKeyIdentifier.from_public_key(key.public_key()), critical=False))
    if issuer_key is not key:
        b = b.add_extension(x509.AuthorityKeyIdentifier.from_issuer_public_key(issuer_key.public_key()), critical=False)
    if ca:
        b = b.add_extension(x509.KeyUsage(digital_signature=False, content_commitment=False, key_encipherment=False, data_encipherment=False,
                 key_agreement=False, key_cert_sign=True, crl_sign=True, encipher_only=False, decipher_only=False), critical=True)
    else:
        b = b.add_extension(x509.KeyUsage(digital_signature=True, content_commitment=True, key_encipherment=False, data_encipherment=False,
                 key_agreement=False, key_cert_sign=False, crl_sign=False, encipher_only=False, decipher_only=False), critical=True)
    if eku:
        b = b.add_extension(x509.ExtendedKeyUsage(eku), critical=True)
    if qc:
        # qcStatements : QcCompliance + QcSSCD (ETSI EN 319 412-5)
        der = bytes.fromhex("3014" "3008" "0606040081975e0101" "3008" "0606040081975e0104")
        b = b.add_extension(x509.UnrecognizedExtension(x509.ObjectIdentifier("1.3.6.1.5.5.7.1.3"), der), critical=False)
    return b.sign(issuer_key, hashes.SHA256())

rk = rsa.generate_private_key(public_exponent=65537, key_size=2048)
root = mk("Casse Test Root CA", x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "Casse Test Root CA"), x509.NameAttribute(NameOID.COUNTRY_NAME, "BE")]), rk, rk, True)
ik = rsa.generate_private_key(public_exponent=65537, key_size=2048)
inter = mk("Casse Test Citizen CA", root.subject, rk, ik, True)
sk = rsa.generate_private_key(public_exponent=65537, key_size=2048)
signer = mk("Jean Dupont (Signature)", inter.subject, ik, sk, False, days=1500, qc=True)
ek = ec.generate_private_key(ec.SECP256R1())
signer_ec = mk("Marie Martin (Signature)", inter.subject, ik, ek, False, days=1500)
tk = rsa.generate_private_key(public_exponent=65537, key_size=2048)
tsa = mk("Casse Test TSA", inter.subject, ik, tk, False, eku=[ExtendedKeyUsageOID.TIME_STAMPING])
pem = lambda c: c.public_bytes(serialization.Encoding.PEM)
open(P("pki-root.pem"), "wb").write(pem(root))
open(P("pki-intermediate.pem"), "wb").write(pem(inter))

from pyhanko.sign import signers, timestamps, fields as sigfields
from pyhanko.sign.fields import SigFieldSpec
from pyhanko.pdf_utils.incremental_writer import IncrementalPdfFileWriter
from pyhanko_certvalidator.registry import SimpleCertificateStore
from asn1crypto import x509 as ax509, keys as akeys

def ak(c): return ax509.Certificate.load(c.public_bytes(serialization.Encoding.DER))
def akey(k): return akeys.PrivateKeyInfo.load(k.private_bytes(serialization.Encoding.DER, serialization.PrivateFormat.PKCS8, serialization.NoEncryption()))

def sign(src, dst, cert, key, ts=False, field="Signature1"):
    s = signers.SimpleSigner(signing_cert=ak(cert), signing_key=akey(key), cert_registry=SimpleCertificateStore.from_certs([ak(inter)]))
    tst = timestamps.DummyTimeStamper(tsa_cert=ak(tsa), tsa_key=akey(tk), certs_to_embed=SimpleCertificateStore.from_certs([ak(inter)])) if ts else None
    with open(src, "rb") as inf:
        w = IncrementalPdfFileWriter(inf)
        meta = signers.PdfSignatureMetadata(field_name=field, subfilter=sigfields.SigSeedSubFilter.PADES, md_algorithm="sha256")
        out = signers.PdfSigner(meta, signer=s, timestamper=tst, new_field_spec=SigFieldSpec(field)).sign_pdf(w)
        open(dst, "wb").write(out.getvalue())

sign(P("simple.pdf"), P("signed.pdf"), signer, sk)
sign(P("simple.pdf"), P("signed-ts.pdf"), signer, sk, ts=True)
sign(P("simple.pdf"), P("signed-ecdsa.pdf"), signer_ec, ek)
# Altération dans la plage signée.
d = bytearray(open(P("signed.pdf"), "rb").read())
# Altère un octet au milieu du premier flux (contenu de page), structure intacte.
s0 = d.find(b"stream", d.find(b"/Length"))
s0 = d.find(b"\n", s0) + 1
e0 = d.find(b"endstream", s0)
d[(s0 + e0) // 2] ^= 0x01
open(P("signed-tampered.pdf"), "wb").write(bytes(d))
# Modification incrémentale après signature.
w = PdfWriter(P("signed.pdf"), incremental=True)
w.add_blank_page(width=595, height=842)
w.write(P("signed-modified.pdf"))
# Double signature.
sign(P("signed.pdf"), P("signed-twice.pdf"), signer_ec, ek, field="Signature2")

# 10. Documents Office (docx avec auteur, commentaire, révision ; xlsx avec feuille masquée).
def docx(path):
    z = zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED)
    z.writestr("[Content_Types].xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/comments.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/><Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>')
    z.writestr("_rels/.rels", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/><Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/></Relationships>')
    z.writestr("word/_rels/document.xml.rels", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="comments.xml"/></Relationships>')
    z.writestr("word/document.xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t xml:space="preserve">Rapport </w:t></w:r><w:commentRangeStart w:id="0"/><w:r><w:t>confidentiel</w:t></w:r><w:commentRangeEnd w:id="0"/><w:r><w:commentReference w:id="0"/></w:r></w:p><w:p><w:ins w:id="1" w:author="Paul Durand" w:date="2026-11-02T10:00:00Z"><w:r><w:t>Texte ajouté.</w:t></w:r></w:ins><w:del w:id="2" w:author="Paul Durand" w:date="2026-11-02T10:01:00Z"><w:r><w:delText>Salaire : 4200 euros.</w:delText></w:r></w:del></w:p></w:body></w:document>')
    z.writestr("word/comments.xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:comments xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:comment w:id="0" w:author="Sophie Lambert" w:date="2026-11-01T09:00:00Z" w:initials="SL"><w:p><w:r><w:t>Ne pas transmettre à la famille.</w:t></w:r></w:p></w:comment></w:comments>')
    z.writestr("docProps/core.xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>Rapport RH</dc:title><dc:creator>Jean Dupont</dc:creator><cp:lastModifiedBy>Paul Durand</cp:lastModifiedBy><cp:revision>7</cp:revision><dcterms:created xsi:type="dcterms:W3CDTF">2026-10-01T08:00:00Z</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">2026-11-02T10:01:00Z</dcterms:modified></cp:coreProperties>')
    z.writestr("docProps/app.xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Company>Hôpital Saint-Exemple</Company><Manager>Directeur RH</Manager><Template>Normal.dotm</Template><TotalTime>95</TotalTime></Properties>')
    z.close()
docx(P("rapport.docx"))

def xlsx(path):
    z = zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED)
    z.writestr("[Content_Types].xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>')
    z.writestr("_rels/.rels", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>')
    z.writestr("xl/_rels/workbook.xml.rels", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/></Relationships>')
    z.writestr("xl/workbook.xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Budget" sheetId="1" r:id="rId1"/><sheet name="Salaires" sheetId="2" state="hidden" r:id="rId2"/></sheets></workbook>')
    sheet = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData/></worksheet>'
    z.writestr("xl/worksheets/sheet1.xml", sheet); z.writestr("xl/worksheets/sheet2.xml", sheet)
    z.writestr("docProps/core.xml", '<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:creator>Comptable</dc:creator><cp:lastModifiedBy>Comptable</cp:lastModifiedBy></cp:coreProperties>')
    z.close()
xlsx(P("budget.xlsx"))
print("corpus généré dans", out)
