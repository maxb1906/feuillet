// Package trust charge la liste de confiance européenne embarquée (LOTL +
// listes nationales, générée par tools/gendb trust) et sert de magasin de
// confiance hors ligne pour la vérification des signatures (eIDAS, eID belge).
package trust

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/casse/feuillet/internal/pki"
)

//go:embed data/eu-tl.json.gz
var tlGz []byte

type service struct {
	Country string      `json:"c"`
	TSP     string      `json:"tsp"`
	Name    string      `json:"n"`
	Type    string      `json:"t"`
	Status  string      `json:"s"`
	Since   string      `json:"since"`
	History [][2]string `json:"h"`
	Certs   []string    `json:"x"`
}

type entry struct {
	cert *pki.Certificate
	svc  *service
}

// Store est le magasin de confiance UE.
type Store struct {
	Generated string
	LOTLIssue string
	Services  int
	bySubject map[string][]entry
	bySHA     map[string][]entry
}

var (
	once  sync.Once
	store *Store
)

// EU renvoie le magasin embarqué (chargé une seule fois).
func EU() *Store {
	once.Do(func() { store = load(tlGz) })
	return store
}

func load(gz []byte) *Store {
	s := &Store{bySubject: map[string][]entry{}, bySHA: map[string][]entry{}}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return s
	}
	var meta struct {
		Generated string    `json:"generated"`
		LOTLIssue string    `json:"lotl_issue"`
		Services  []service `json:"services"`
	}
	if err := json.NewDecoder(zr).Decode(&meta); err != nil {
		return s
	}
	s.Generated, s.LOTLIssue, s.Services = meta.Generated, meta.LOTLIssue, len(meta.Services)
	for i := range meta.Services {
		sv := &meta.Services[i]
		for _, b64 := range sv.Certs {
			der, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				continue
			}
			c, err := pki.ParseCertificate(der)
			if err != nil {
				continue
			}
			e := entry{cert: c, svc: sv}
			s.bySubject[string(c.Subject.Raw)] = append(s.bySubject[string(c.Subject.Raw)], e)
			s.bySHA[c.SHA256] = append(s.bySHA[c.SHA256], e)
		}
	}
	return s
}

// Candidates implémente pki.TrustStore.
func (s *Store) Candidates(c *pki.Certificate) []*pki.Certificate {
	var out []*pki.Certificate
	for _, e := range s.bySubject[string(c.Issuer.Raw)] {
		out = append(out, e.cert)
	}
	return out
}

func okStatus(st string) bool {
	switch st {
	case "granted", "accredited", "undersupervision", "supervisionincessation", "setbynationallaw", "recognisedatnationallevel":
		return true
	}
	return false
}

// statusAt renvoie le statut d'un service à l'instant t (historique compris).
func statusAt(sv *service, t time.Time) string {
	type st struct {
		status string
		since  time.Time
	}
	parse := func(s string) time.Time {
		tm, _ := time.Parse(time.RFC3339, strings.TrimSpace(s))
		return tm
	}
	all := []st{{sv.Status, parse(sv.Since)}}
	for _, h := range sv.History {
		all = append(all, st{h[0], parse(h[1])})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].since.After(all[j].since) })
	for _, x := range all {
		if !x.since.After(t) {
			return x.status
		}
	}
	return "unknown"
}

// Anchor implémente pki.TrustStore : le certificat est celui d'un service
// de confiance, avec son statut à l'instant t.
func (s *Store) Anchor(c *pki.Certificate, t time.Time) (*pki.Anchor, bool) {
	es := s.bySHA[c.SHA256]
	if len(es) == 0 {
		return nil, false
	}
	best := es[0]
	for _, e := range es {
		if okStatus(statusAt(e.svc, t)) {
			best = e
			break
		}
	}
	st := statusAt(best.svc, t)
	return &pki.Anchor{Country: best.svc.Country, TSP: best.svc.TSP, Service: best.svc.Name, Type: best.svc.Type, Status: st,
		Qualified: okStatus(st) && (best.svc.Type == "CA/QC" || best.svc.Type == "TSA/QTST"), Source: "eu-tl"}, true
}

// Multi combine plusieurs magasins (ex. UE + PKI de l'organisation).
type Multi []pki.TrustStore

// Candidates implémente pki.TrustStore.
func (m Multi) Candidates(c *pki.Certificate) []*pki.Certificate {
	var out []*pki.Certificate
	for _, s := range m {
		out = append(out, s.Candidates(c)...)
	}
	return out
}

// Anchor implémente pki.TrustStore.
func (m Multi) Anchor(c *pki.Certificate, t time.Time) (*pki.Anchor, bool) {
	for _, s := range m {
		if a, ok := s.Anchor(c, t); ok {
			return a, true
		}
	}
	return nil, false
}
