package accounts

import (
	"strconv"
	"strings"
)

// webmail are mail providers anyone can sign up with: the domain says
// nothing about the account, so the name comes from the local part.
var webmail = map[string]bool{
	"aol": true, "fastmail": true, "gmail": true, "gmx": true, "googlemail": true,
	"hey": true, "hotmail": true, "icloud": true, "live": true, "mac": true,
	"mail": true, "me": true, "msn": true, "outlook": true, "pm": true,
	"proton": true, "protonmail": true, "tuta": true, "tutanota": true,
	"yahoo": true, "yandex": true, "ymail": true, "zoho": true,
}

// second-level labels some countries put under their TLD (acme.co.uk)
var secondLevel = map[string]bool{"ac": true, "co": true, "com": true, "edu": true, "gov": true, "ne": true, "net": true, "or": true, "org": true}

// orgLabel is the domain label that names the organization: acme for
// acme.com, eu.acme.com and acme.co.uk.
func orgLabel(domain string) string {
	labels := strings.Split(strings.Trim(domain, "."), ".")
	if len(labels) < 2 {
		return labels[0]
	}
	labels = labels[:len(labels)-1]
	if len(labels) >= 2 && secondLevel[labels[len(labels)-1]] {
		labels = labels[:len(labels)-1]
	}
	return labels[len(labels)-1]
}

// sanitize lowers s and turns every run of other characters than a-z
// and 0-9 into one dash, trimmed at both ends, at most 40 characters.
func sanitize(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			continue
		}
		dash = true
	}
	out := b.String()
	if len(out) > 40 {
		out = strings.TrimRight(out[:40], "-")
	}
	return out
}

// BaseName is the account name an identity suggests, before clashes: the
// organization label of a company domain, the first word of the local
// part on a webmail domain, a copilot user name as is. Falls back to the
// provider.
func BaseName(identity, provider string) string {
	local, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(identity)), "@")
	name := ""
	switch {
	case !ok:
		name = sanitize(local)
	case webmail[orgLabel(domain)]:
		local, _, _ = strings.Cut(local, "+")
		words := strings.FieldsFunc(local, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
		// a lone initial (j.doe) says too little, keep the whole local part
		if len(words) > 0 && len(sanitize(words[0])) >= 2 {
			name = sanitize(words[0])
		} else {
			name = sanitize(local)
		}
	default:
		name = sanitize(orgLabel(domain))
	}
	if name == "" {
		name = provider
	}
	return name
}

// ProposeName is BaseName with -2, -3... appended while taken says the
// name is in use.
func ProposeName(identity, provider string, taken func(string) bool) string {
	base := BaseName(identity, provider)
	name := base
	for i := 2; taken(name); i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	return name
}
