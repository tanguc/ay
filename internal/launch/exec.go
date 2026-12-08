package launch

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// LookPath finds name on the PATH from env.
func LookPath(name string, env map[string]string) (string, error) {
	for _, dir := range filepath.SplitList(env["PATH"]) {
		if dir == "" {
			dir = "."
		}
		p := filepath.Join(dir, name)
		st, err := os.Stat(p)
		if err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s not found on PATH", name)
}

// EnvList turns an env map into sorted KEY=value pairs.
func EnvList(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

// Exec replaces the current process with claude.
func Exec(plan *Plan) error {
	path, err := LookPath(plan.Argv[0], plan.Env)
	if err != nil {
		return err
	}
	err = syscall.Exec(path, plan.Argv, EnvList(plan.Env))
	return fmt.Errorf("exec %s: %w", path, err)
}

var secretVars = map[string]bool{
	"ANTHROPIC_AUTH_TOKEN":    true,
	"ANTHROPIC_API_KEY":       true,
	"CLAUDE_CODE_OAUTH_TOKEN": true,
}

func redact(k, v string) string {
	if secretVars[k] {
		return "<redacted>"
	}
	if k == "ANTHROPIC_CUSTOM_HEADERS" {
		lines := strings.Split(v, "\n")
		for i, l := range lines {
			name, _, ok := strings.Cut(l, ":")
			if ok && strings.EqualFold(strings.TrimSpace(name), "x-api-key") {
				lines[i] = name + ": <redacted>"
			}
		}
		return strings.Join(lines, "\n")
	}
	return v
}

// Format renders what run would change in the environment, then argv,
// with secrets redacted.
func Format(plan *Plan, inherited map[string]string) string {
	var b strings.Builder
	keys := make([]string, 0, len(plan.Env))
	for k := range plan.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := plan.Env[k]
		if old, ok := inherited[k]; ok && old == v {
			continue
		}
		fmt.Fprintf(&b, "%s=%s\n", k, shellQuote(redact(k, v)))
	}
	var gone []string
	for k := range inherited {
		if _, ok := plan.Env[k]; !ok {
			gone = append(gone, k)
		}
	}
	sort.Strings(gone)
	for _, k := range gone {
		fmt.Fprintf(&b, "unset %s\n", k)
	}
	q := make([]string, len(plan.Argv))
	for i, a := range plan.Argv {
		q[i] = shellQuote(a)
	}
	fmt.Fprintf(&b, "argv: %s\n", strings.Join(q, " "))
	return b.String()
}

func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=@,+%") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
