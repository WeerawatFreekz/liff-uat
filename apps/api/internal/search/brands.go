package search

import (
	"strings"
	"unicode/utf8"
)

// Brand is an entry of the brand dictionary the admin keeps: the brand's
// other names, and what it sells. It is known whether or not the brand has
// campaigns here: "สตาบัค" with no Starbucks campaign still says "coffee".
type Brand struct {
	Name     string
	Aliases  []string // other ways to write it: สตาบัค, starbucks
	Sells    []string // what it offers: กาแฟ, คาเฟ่
	Category string
}

// BrandGroups: the word groups a dictionary adds to search. A brand's names
// are the same thing (a Starbucks campaign is a match for "สตาบัค"); with
// what it sells they are related (other coffee is "ที่ใกล้เคียง").
func BrandGroups(brands []Brand) []Group {
	var out []Group
	for _, b := range brands {
		names := append([]string{b.Name}, b.Aliases...)
		if len(names) > 1 {
			out = append(out, Group{Words: names})
		}
		if len(b.Sells) > 0 {
			// Every name with what it sells: groups are not chained, so
			// "สตาบัค" must itself be in the group with กาแฟ.
			out = append(out, Group{Words: append(names[:len(names):len(names)], b.Sells...), Related: true})
		}
	}
	return out
}

// brandNames: one brand's name and aliases, normalized and without spaces.
type brandNames struct {
	name  string // as the dictionary (or the model) writes it
	names []string
}

// SetBrands gives the snapshot the dictionary, to tell which brands a
// search names. Their word groups come in with NewSnapshotGroups.
func (s *Snapshot) SetBrands(brands []Brand) {
	s.brands = s.brands[:0]
	for _, b := range brands {
		e := brandNames{name: b.Name}
		for _, n := range append([]string{b.Name}, b.Aliases...) {
			if c := compact(Normalize(n)); c != "" {
				e.names = append(e.names, c)
			}
		}
		if len(e.names) > 0 {
			s.brands = append(s.brands, e)
		}
	}
}

// names reports whether the text names one of these: a long name anywhere in
// it (not inside another syllable), a short one ("mk") only as a word.
func (e brandNames) in(text string) bool {
	ct := compact(text)
	words := strings.Fields(text)
	for _, n := range e.names {
		if utf8.RuneCountInString(n) >= 3 && inside(ct, n) {
			return true
		}
		for _, w := range words {
			if w == n {
				return true
			}
		}
	}
	return false
}

// mentioned: the brands the text or the model names. A brand the model
// names that the dictionary does not know is kept by the model's name.
func (s *Snapshot) mentioned(text string, hint *Interpretation) []brandNames {
	var out []brandNames
	seen := map[string]bool{}
	add := func(e brandNames) {
		if !seen[e.name] {
			seen[e.name] = true
			out = append(out, e)
		}
	}
	for _, e := range s.brands {
		if e.in(text) {
			add(e)
		}
	}
	if hint != nil {
	next:
		for _, b := range hint.Brands {
			for _, e := range s.brands {
				if e.in(b) {
					add(e)
					continue next
				}
			}
			if c := compact(b); c != "" {
				add(brandNames{name: b, names: []string{c}})
			}
		}
	}
	return out
}

// ownedBy: the campaign is the brand's own (the shop or the title names it).
func (d *Doc) ownedBy(e brandNames) bool {
	shop := compact(d.shop)
	for _, n := range e.names {
		if shop == n || (utf8.RuneCountInString(n) >= 3 && (inside(shop, n) || inside(compact(d.title), n))) {
			return true
		}
	}
	return false
}
