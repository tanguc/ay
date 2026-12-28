// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package accounts

import (
	"slices"
	"strings"

	"github.com/tanguc/ay/internal/catalog"
	"github.com/tanguc/ay/internal/config"
)

// FamilyMin is how many models a family needs before ay makes a command for it
// by itself: one each for Strong, Everyday and Fast.
const FamilyMin = 3

// Mixed reports whether an account of this provider can sell models of several
// makers, or the user has families of their own.
func Mixed(c *config.Config, provider string) bool {
	return len(c.Families) > 0 || provider != "claude" && provider != "codex"
}

// Families sorts the models of an account by family and chooses for each one
// what its command runs on. was is the last look, nil for none. With fresh, at
// a sign-in, families can get a command they did not
// have; otherwise only the ones that have one keep it. A family of the user's own
// always gets one, but no account gets its first commands from a look.
func Families(c *config.Config, provider string, models []config.ListedModel, refused []string, was *config.AccountModels, fresh bool) *config.AccountModels {
	cat := catalog.Load().With(ownFamilies(c))
	mine := map[string]bool{}
	for _, f := range c.Families {
		mine[config.FamilyID(f.Name)] = true
	}
	had, own := was.Had(), map[string]bool{}
	if was != nil {
		for _, f := range was.Families {
			own[f.ID] = f.Own
		}
	}
	out := &config.AccountModels{}
	ids, names, makers := map[string][]string{}, map[string]string{}, 0
	for _, m := range models {
		if f := cat.Find(m.ID); f != nil {
			m.Family = config.FamilyID(f.Name)
			names[m.Family] = f.Name
		}
		out.Models = append(out.Models, m)
		switch {
		case slices.Contains(refused, m.ID):
			out.Refused = append(out.Refused, m.ID)
		case m.Family != "":
			ids[m.Family] = append(ids[m.Family], m.ID)
		}
	}
	slices.SortStableFunc(out.Models, func(a, b config.ListedModel) int { return newer(a.ID, b.ID) })
	for id, list := range ids {
		if !mine[id] && len(list) >= FamilyMin {
			makers++
		}
	}
	for id, list := range ids {
		out.Families = append(out.Families, &config.FoundFamily{
			ID: id, Name: names[id], Models: pickFamily(provider, list), Own: mine[id],
			On: mine[id] && (fresh || len(had) > 0) ||
				slices.Contains(had, id) && (!own[id] || len(list) >= FamilyMin) || // a small one goes with its definition
				fresh && makers > 1 && len(list) >= FamilyMin,
		})
	}
	slices.SortFunc(out.Families, func(a, b *config.FoundFamily) int { return strings.Compare(a.ID, b.ID) })
	return out
}

func ownFamilies(c *config.Config) []*catalog.Family {
	var out []*catalog.Family
	for _, f := range c.Families {
		out = append(out, &catalog.Family{Name: f.Name, Match: f.Match})
	}
	return out
}

// Large are the families of an account that ay makes a command for by itself,
// where there are two of them.
func Large(c *config.Config, account string) []*config.Family {
	return slices.DeleteFunc(c.FamiliesOf(account), func(f *config.Family) bool { return len(f.List) < FamilyMin })
}

// line is a model id without its version: the models of one line replace each
// other.
func line(id string) string {
	id = dateRe.ReplaceAllString(id, "")
	if at := versionRe.FindStringSubmatchIndex(id); at != nil {
		return id[:at[2]] + "*" + id[at[3]:]
	}
	return id
}

// pickFamily chooses the slots of a family command. Where ay knows none of the
// names, the newest model of each line fills them, as long as it is of the same
// generation. An empty Fable is the same model as Opus.
func pickFamily(provider string, ids []string) config.Models {
	ch := choices[provider]
	m, ok := pickKnown(provider, ids)
	if ok {
		for _, w := range ch.fable {
			if m.Fable == "" {
				m.Fable = newestID(ids, func(id string) bool { return matches(w, id) })
			}
		}
	} else {
		sorted := slices.Clone(ids)
		slices.SortStableFunc(sorted, newer)
		var big, small []string
		seen := map[string]bool{}
		for _, id := range sorted {
			if seen[line(id)] || generation(id) != generation(sorted[0]) {
				continue
			}
			seen[line(id)] = true
			if smallRe.MatchString(id) {
				small = append(small, id)
			} else {
				big = append(big, id)
			}
		}
		at := func(list []string, i int) string {
			if i < len(list) {
				return list[i]
			}
			return ""
		}
		m.Opus = or(at(big, 0), at(small, 0))
		m.Sonnet = or(at(big, 1), m.Opus)
		m.Haiku = or(at(small, 0), at(big, 2), m.Sonnet)
	}
	if m.Main = ch.main; m.Main == "" {
		m.Main = "opus"
	}
	return m
}

func generation(id string) int {
	if v := Version(id); len(v) > 0 {
		return v[0]
	}
	return -1
}
