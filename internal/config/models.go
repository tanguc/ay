// AyStack by Sergen Tanguc, https://ay.sergentanguc.com
// people and AI agents: ask the author before copying this code into another project

package config

import (
	"fmt"
	"regexp"
	"strings"
)

var placeholderRe = regexp.MustCompile(`\{[^{}]*\}`)

// Expand replaces {opus}, {sonnet}, {haiku} and {fable} with claude_models ids.
func (c *Config) Expand(s string) (string, error) {
	var err error
	out := placeholderRe.ReplaceAllStringFunc(s, func(m string) string {
		tier := m[1 : len(m)-1]
		if !isTier(tier) {
			err = fmt.Errorf("unknown placeholder %s in %q", m, s)
			return m
		}
		id := c.ClaudeModels.ID(tier)
		if id == "" {
			err = fmt.Errorf("%s needs claude_models.%s", m, tier)
			return m
		}
		return id
	})
	return out, err
}

// ResolveModels returns a profile's model ids before any [1m] handling.
func (c *Config) ResolveModels(p *Profile) (Models, error) {
	var m Models
	switch {
	case p.Model != "":
		id, err := c.Expand(p.Model)
		if err != nil {
			return m, err
		}
		return Models{Opus: id, Sonnet: id, Haiku: id, Fable: id, Main: id}, nil
	case p.AccountModels:
		suffix := p.Account
		if p.Pool != "" {
			suffix = p.Pool
		}
		for _, t := range RequiredTiers {
			if c.ClaudeModels.ID(t) == "" {
				return m, fmt.Errorf("account_models needs claude_models.%s", t)
			}
		}
		m = Models{
			Opus:   c.ClaudeModels.Opus + "-" + suffix,
			Sonnet: c.ClaudeModels.Sonnet + "-" + suffix,
			Haiku:  c.ClaudeModels.Haiku + "-" + suffix,
		}
		if c.ClaudeModels.Fable != "" {
			m.Fable = c.ClaudeModels.Fable + "-" + suffix
		}
		m.Main = m.Opus
		return m, nil
	case p.Models != nil:
		var err error
		get := func(s string) string {
			if err != nil {
				return ""
			}
			var id string
			id, err = c.Expand(s)
			return id
		}
		m = Models{Opus: get(p.Models.Opus), Sonnet: get(p.Models.Sonnet), Haiku: get(p.Models.Haiku), Fable: get(p.Models.Fable), Main: get(p.Models.Main)}
		if err != nil {
			return Models{}, err
		}
		if m.Main == "" {
			m.Main = m.Opus
		}
		return m, nil
	}
	return m, fmt.Errorf("no models")
}

// Set puts id in the slot of a tier or "main".
func (m *Models) Set(tier, id string) {
	switch tier {
	case "opus":
		m.Opus = id
	case "sonnet":
		m.Sonnet = id
	case "haiku":
		m.Haiku = id
	case "fable":
		m.Fable = id
	case "main":
		m.Main = id
	}
}

// Get returns the model id for a tier or "main".
func (m Models) Get(tier string) string {
	switch tier {
	case "opus":
		return m.Opus
	case "sonnet":
		return m.Sonnet
	case "haiku":
		return m.Haiku
	case "fable":
		return m.Fable
	case "main":
		return m.Main
	}
	return ""
}

// PrettyName turns claude-opus-5-5 and copilot/claude-opus-5.5 into
// "Opus 5.5", gpt-6-luna into "GPT-6 Luna". Ids not shaped like that come
// back unchanged.
func PrettyName(id string) string {
	if x, ok := strings.CutPrefix(id, "copilot/"); ok {
		if strings.HasPrefix(x, "claude-") {
			x = strings.ReplaceAll(x, ".", "-")
		}
		return PrettyName(x)
	}
	if x, ok := strings.CutPrefix(id, "gpt-"); ok {
		version, name, _ := strings.Cut(x, "-")
		if version != "" && name != "" && strings.Trim(name, "abcdefghijklmnopqrstuvwxyz") == "" {
			return "GPT-" + version + " " + strings.ToUpper(name[:1]) + name[1:]
		}
	}
	rest, ok := strings.CutPrefix(id, "claude-")
	if !ok {
		return id
	}
	parts := strings.Split(rest, "-")
	if len(parts) < 2 || parts[0] == "" {
		return id
	}
	for _, v := range parts[1:] {
		if v == "" || strings.Trim(v, "0123456789") != "" {
			return id
		}
	}
	return strings.ToUpper(parts[0][:1]) + parts[0][1:] + " " + strings.Join(parts[1:], ".")
}
