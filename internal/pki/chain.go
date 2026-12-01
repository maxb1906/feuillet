package pki

import (
	"bytes"
	"fmt"
	"time"
)

// Anchor décrit une ancre de confiance (service d'une liste de confiance ou
// racine embarquée).
type Anchor struct {
	Country   string `json:"country,omitempty"`
	TSP       string `json:"tsp,omitempty"`
	Service   string `json:"service"`
	Type      string `json:"type"`   // CA/QC, TSA/QTST…
	Status    string `json:"status"` // statut au moment évalué
	Qualified bool   `json:"qualified"`
	Source    string `json:"source"` // liste de confiance UE, racines eID…
}

// TrustStore fournit les certificats de confiance.
type TrustStore interface {
	// Candidates renvoie les certificats de confiance pouvant être émetteurs de c.
	Candidates(c *Certificate) []*Certificate
	// Anchor indique si un certificat est une ancre et son statut à l'instant t.
	Anchor(c *Certificate, t time.Time) (*Anchor, bool)
}

// Chain est une chaîne construite.
type Chain struct {
	Certs    []*Certificate `json:"certs"`
	Anchor   *Anchor        `json:"anchor,omitempty"`
	Complete bool           `json:"complete"` // jusqu'à une ancre de confiance
	Problems []string       `json:"problems,omitempty"`
}

// BuildChain construit la chaîne de leaf jusqu'à une ancre, en vérifiant
// chaque signature et la validité à l'instant at.
func BuildChain(leaf *Certificate, pool []*Certificate, ts TrustStore, at time.Time) *Chain {
	ch := &Chain{Certs: []*Certificate{leaf}}
	cur := leaf
	seen := map[string]bool{leaf.SHA256: true}
	for depth := 0; depth < 10; depth++ {
		if at.Before(cur.NotBefore) || at.After(cur.NotAfter) {
			ch.Problems = append(ch.Problems, fmt.Sprintf("expired:%s", cur.Subject.CommonName))
		}
		if ts != nil {
			if a, ok := ts.Anchor(cur, at); ok {
				ch.Anchor, ch.Complete = a, true
				return ch
			}
		}
		if cur.SelfSigned() {
			if cur.CheckSignatureFrom(cur) != nil {
				ch.Problems = append(ch.Problems, "badsig:"+cur.Subject.CommonName)
			}
			ch.Problems = append(ch.Problems, "untrusted-root:"+cur.Subject.CommonName)
			return ch
		}
		var cands []*Certificate
		for _, c := range pool {
			if bytes.Equal(c.Subject.Raw, cur.Issuer.Raw) && (len(cur.AKI) == 0 || len(c.SKI) == 0 || bytes.Equal(cur.AKI, c.SKI)) {
				cands = append(cands, c)
			}
		}
		if ts != nil {
			cands = append(cands, ts.Candidates(cur)...)
		}
		var next *Certificate
		for _, c := range cands {
			if seen[c.SHA256] {
				continue
			}
			if cur.CheckSignatureFrom(c) == nil {
				next = c
				break
			}
		}
		if next == nil {
			if len(cands) > 0 {
				ch.Problems = append(ch.Problems, "badsig:"+cur.Subject.CommonName)
			} else {
				ch.Problems = append(ch.Problems, "missing-issuer:"+cur.Issuer.String())
			}
			return ch
		}
		seen[next.SHA256] = true
		ch.Certs = append(ch.Certs, next)
		cur = next
	}
	ch.Problems = append(ch.Problems, "too-long")
	return ch
}

// PoolStore est un magasin simple de racines de confiance (tests, PKI locale).
type PoolStore struct {
	Certs  []*Certificate
	Source string
}

// Candidates implémente TrustStore.
func (p *PoolStore) Candidates(c *Certificate) []*Certificate {
	var out []*Certificate
	for _, x := range p.Certs {
		if bytes.Equal(x.Subject.Raw, c.Issuer.Raw) {
			out = append(out, x)
		}
	}
	return out
}

// Anchor implémente TrustStore.
func (p *PoolStore) Anchor(c *Certificate, _ time.Time) (*Anchor, bool) {
	for _, x := range p.Certs {
		if x.SHA256 == c.SHA256 {
			return &Anchor{Service: c.Subject.String(), Type: "root", Status: "trusted", Source: p.Source}, true
		}
	}
	return nil, false
}
