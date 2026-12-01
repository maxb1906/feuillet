package main

import (
	"compress/gzip"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// Structure minimale d'une liste de confiance ETSI TS 119 612.
type tsl struct {
	Scheme struct {
		Territory string `xml:"SchemeTerritory"`
		Issue     string `xml:"ListIssueDateTime"`
		Pointers  []struct {
			Location string   `xml:"TSLLocation"`
			Mime     []string `xml:"AdditionalInformation>OtherInformation>MimeType"`
			Terr     []string `xml:"AdditionalInformation>OtherInformation>SchemeTerritory"`
		} `xml:"PointersToOtherTSL>OtherTSLPointer"`
	} `xml:"SchemeInformation"`
	TSPs []struct {
		Name     []string `xml:"TSPInformation>TSPName>Name"`
		Services []struct {
			Info    svcInfo   `xml:"ServiceInformation"`
			History []svcInfo `xml:"ServiceHistory>ServiceHistoryInstance"`
		} `xml:"TSPServices>TSPService"`
	} `xml:"TrustServiceProviderList>TrustServiceProvider"`
}

type svcInfo struct {
	Type   string   `xml:"ServiceTypeIdentifier"`
	Names  []string `xml:"ServiceName>Name"`
	Status string   `xml:"ServiceStatus"`
	Start  string   `xml:"StatusStartingTime"`
	Certs  []string `xml:"ServiceDigitalIdentity>DigitalId>X509Certificate"`
}

// TrustService est l'entrée compacte embarquée dans Feuillet.
type TrustService struct {
	Country string      `json:"c"`
	TSP     string      `json:"tsp"`
	Name    string      `json:"n"`
	Type    string      `json:"t"` // CA/QC, TSA/QTST…
	Status  string      `json:"s"` // granted, withdrawn…
	Since   string      `json:"since"`
	History [][2]string `json:"h,omitempty"` // [statut, depuis]
	Certs   []string    `json:"x"`
}

func last(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func svcType(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "http://uri.etsi.org/TrstSvc/Svctype/")
	return s
}

func fetchTSL(c *http.Client, url string) (*tsl, error) {
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	var t tsl
	if err := xml.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

var keepTypes = map[string]bool{"CA/QC": true, "TSA/QTST": true, "TSA": true, "CA/PKC": true, "NationalRootCA-QC": true, "TSA/TSS-QC": true}

func genTrust(dst string) error {
	c := &http.Client{Timeout: 60 * time.Second}
	lotl, err := fetchTSL(c, "https://ec.europa.eu/tools/lotl/eu-lotl.xml")
	if err != nil {
		return fmt.Errorf("LOTL : %w", err)
	}
	var out []TrustService
	seen := map[string]bool{}
	for _, p := range lotl.Scheme.Pointers {
		xmlTL := false
		for _, m := range p.Mime {
			if strings.Contains(m, "tsl+xml") {
				xmlTL = true
			}
		}
		if !xmlTL || seen[p.Location] {
			continue
		}
		seen[p.Location] = true
		t, err := fetchTSL(c, strings.TrimSpace(p.Location))
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s : %v\n", p.Location, err)
			continue
		}
		n := 0
		for _, tsp := range t.TSPs {
			name := ""
			if len(tsp.Name) > 0 {
				name = tsp.Name[0]
			}
			for _, s := range tsp.Services {
				ty := svcType(s.Info.Type)
				if !keepTypes[ty] || len(s.Info.Certs) == 0 {
					continue
				}
				e := TrustService{Country: t.Scheme.Territory, TSP: name, Type: ty, Status: last(s.Info.Status), Since: s.Info.Start}
				if len(s.Info.Names) > 0 {
					e.Name = s.Info.Names[0]
				}
				for _, h := range s.History {
					e.History = append(e.History, [2]string{last(h.Status), h.Start})
				}
				for _, x := range s.Info.Certs {
					e.Certs = append(e.Certs, strings.Join(strings.Fields(x), ""))
				}
				out = append(out, e)
				n++
			}
		}
		fmt.Printf("  %s : %d services\n", t.Scheme.Territory, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Country+out[i].Name < out[j].Country+out[j].Name })
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	zw.ModTime = time.Time{}
	meta := map[string]any{"generated": time.Now().UTC().Format("2006-01-02"), "lotl_issue": lotl.Scheme.Issue, "services": out}
	if err := json.NewEncoder(zw).Encode(meta); err != nil {
		return err
	}
	fmt.Printf("liste de confiance : %d services\n", len(out))
	return zw.Close()
}
