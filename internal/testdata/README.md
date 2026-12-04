# Corpus de test de Feuillet

Généré par `tools/genpdfcorpus/gen.py` avec des outils PDF indépendants de Feuillet (reportlab, qpdf via
pikepdf, pypdf, pyHanko, Pillow) afin que les tests ne soient pas circulaires. La PKI des signatures est
une PKI de test générée à chaque exécution (`pki-root.pem`, `pki-intermediate.pem`) ; elle n'a aucune
valeur hors des tests. La police Vera (type0.pdf) est la Bitstream Vera distribuée avec reportlab.

Mots de passe des fichiers chiffrés : utilisateur `utilisateur`, propriétaire `proprietaire`.
- `formulaire.pdf` : formulaire AcroForm (texte, case, radio, liste, lecture seule, signature, champ imbriqué), généré par `FEUILLET_GEN=1 go test ./internal/form -run WriteSample`.
