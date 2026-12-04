// Package diff compare deux suites de lignes (plus longue sous-suite
// commune) et renvoie les opérations d'édition.
package diff

// Kind est le type d'une ligne du résultat.
type Kind int

// Types de ligne.
const (
	Same Kind = iota
	Del       // présente seulement dans A
	Add       // présente seulement dans B
)

// Line est une ligne du résultat.
type Line struct {
	Kind Kind
	Text string
}

// MaxCells borne la table LCS (lignes A × lignes B) ; au-delà, les lignes
// sont comparées en bloc après retrait du préfixe et du suffixe communs.
const MaxCells = 4_000_000

// Lines renvoie la différence ligne à ligne de a vers b.
func Lines(a, b []string) []Line {
	var out []Line
	// Préfixe et suffixe communs.
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		out = append(out, Line{Same, a[p]})
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	ma, mb := a[p:len(a)-s], b[p:len(b)-s]
	if len(ma)*len(mb) > MaxCells {
		for _, x := range ma {
			out = append(out, Line{Del, x})
		}
		for _, x := range mb {
			out = append(out, Line{Add, x})
		}
	} else {
		out = append(out, lcs(ma, mb)...)
	}
	for _, x := range a[len(a)-s:] {
		out = append(out, Line{Same, x})
	}
	return out
}

func lcs(a, b []string) []Line {
	n, m := len(a), len(b)
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	var out []Line
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, Line{Same, a[i]})
			i++
			j++
		case t[i+1][j] >= t[i][j+1]:
			out = append(out, Line{Del, a[i]})
			i++
		default:
			out = append(out, Line{Add, b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, Line{Del, a[i]})
	}
	for ; j < m; j++ {
		out = append(out, Line{Add, b[j]})
	}
	return out
}

// Changed compte les lignes supprimées et ajoutées.
func Changed(d []Line) (del, add int) {
	for _, l := range d {
		switch l.Kind {
		case Del:
			del++
		case Add:
			add++
		}
	}
	return
}
