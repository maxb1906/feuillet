#!/usr/bin/env python3
"""Vérification indépendante d'un PDF produit par Feuillet (qpdf via pikepdf).
Usage : verify.py fichier.pdf [mot_de_passe] → JSON {pages, encrypted, errors, text}"""
import json, sys, pikepdf
path = sys.argv[1]
pw = sys.argv[2] if len(sys.argv) > 2 else ""
try:
    with pikepdf.open(path, password=pw) as pdf:
        errs = [str(e) for e in pdf.check_pdf_syntax()]
        info = {k: str(v) for k, v in pdf.docinfo.items()} if pdf.docinfo else {}
        enc = pdf.is_encrypted
        method = str(pdf.encryption.stream_method) if enc else ""
        print(json.dumps({"pages": len(pdf.pages), "encrypted": enc, "method": method, "errors": errs, "info": info,
                          "rotate": [int(p.obj.get("/Rotate", 0)) for p in pdf.pages]}))
except Exception as e:
    print(json.dumps({"fatal": str(e)}))
