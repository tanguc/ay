package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/tanguc/ay/internal/config"
)

// ay mcp is an MCP server on stdin and stdout, one JSON-RPC message a line.
// Its tools reach the statusline block of the config and nothing else.

const mcpUsage = "usage: ay mcp   (an MCP client starts it: claude mcp add ay -- ay mcp)"

var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const maxMessage = 1 << 20

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcReply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`

	run func(*app, json.RawMessage) (any, error)
}

func mcpTools() []mcpTool {
	look := map[string]any{
		"items":     map[string]any{"type": "array", "minItems": 1, "uniqueItems": true, "items": map[string]any{"enum": config.StatusItems}},
		"separator": map[string]any{"type": "string", "minLength": 1, "maxLength": 10},
	}
	all := map[string]any{
		"enabled": map[string]any{"type": "boolean"},
		"replace": map[string]any{"type": "boolean", "description": "true: use ay's line although the user has their own; false: keep theirs"},
	}
	for k, v := range look {
		all[k] = v
	}
	schema := func(props map[string]any) map[string]any {
		return map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	}
	reads := map[string]any{"readOnlyHint": true}
	return []mcpTool{
		{"statusline_get", "Settings of ay's status line in Claude Code, and whether the user has a line of their own.", schema(map[string]any{}), reads,
			func(a *app, raw json.RawMessage) (any, error) {
				if err := strict(raw, &struct{}{}); err != nil {
					return nil, err
				}
				return a.statuslineState(false)
			}},
		{"statusline_set", "Change ay's status line. Only the given fields change. Returns the new settings with a preview.", schema(all),
			map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true},
			func(a *app, raw json.RawMessage) (any, error) {
				e, err := mcpEdit(raw, true)
				if err != nil {
					return nil, err
				}
				if e.Enabled == nil && e.Replace == nil && e.Items == nil && e.Separator == nil {
					return nil, errors.New("nothing to change: give enabled, items, separator or replace")
				}
				if err := a.editStatusline(e); err != nil {
					return nil, err
				}
				return a.statuslineState(false)
			}},
		{"statusline_preview", "Show the status line with sample data. Saves nothing.", schema(look), reads,
			func(a *app, raw json.RawMessage) (any, error) {
				e, err := mcpEdit(raw, false)
				if err != nil {
					return nil, err
				}
				line, err := a.previewStatusline(e, false)
				return map[string]string{"preview": line}, err
			}},
		{"status", "The ay profile, provider and account of this session, and whether its gateway answers.", schema(map[string]any{}), reads,
			func(a *app, raw json.RawMessage) (any, error) {
				if err := strict(raw, &struct{}{}); err != nil {
					return nil, err
				}
				return a.mcpStatus()
			}},
	}
}

// strict refuses every argument a tool does not have.
func strict(raw json.RawMessage, into any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return errors.New("bad arguments: " + strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

func mcpEdit(raw json.RawMessage, save bool) (config.StatuslineEdit, error) {
	var look struct {
		Items     []string `json:"items"`
		Separator *string  `json:"separator"`
	}
	var all struct {
		Enabled   *bool    `json:"enabled"`
		Replace   *bool    `json:"replace"`
		Items     []string `json:"items"`
		Separator *string  `json:"separator"`
	}
	if !save {
		err := strict(raw, &look)
		return config.StatuslineEdit{Items: look.Items, Separator: look.Separator}, err
	}
	err := strict(raw, &all)
	return config.StatuslineEdit{Enabled: all.Enabled, Replace: all.Replace, Items: all.Items, Separator: all.Separator}, err
}

type sessionStatus struct {
	Session  bool   `json:"started_by_ay"`
	Profile  string `json:"profile"`
	Provider string `json:"provider"`
	Account  string `json:"account"`
	Label    string `json:"label"`
	Gateway  bool   `json:"gateway_reachable"`
}

// mcpStatus names what the session runs on, without the email of the
// account, an address or a key.
func (a *app) mcpStatus() (any, error) {
	c, err := a.load()
	if err != nil {
		return nil, err
	}
	name := a.env["AY_PROFILE"]
	s := sessionStatus{Session: name != ""}
	if name == "" {
		name, _ = c.DefaultProfile()
	}
	p := c.Profiles[name]
	if p == nil {
		return s, nil
	}
	s.Profile, s.Label = noEmail(name), noEmail(p.Label)
	if x := c.Accounts[p.Account]; x != nil {
		s.Provider, s.Account = x.Provider, noEmail(config.AccountName(p.Account, x.Provider))
	}
	if g := c.Gateways[c.GatewayFor(p)]; g != nil {
		s.Gateway = answers(g.URL)
	}
	return s, nil
}

func noEmail(s string) string {
	if strings.Contains(s, "@") {
		return "(hidden)"
	}
	return s
}

func answers(url string) bool {
	cl := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Get(url)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

func (a *app) mcp(args []string) error {
	if len(args) > 0 {
		return config.Usagef("%s", mcpUsage)
	}
	in := bufio.NewScanner(a.input())
	in.Buffer(make([]byte, 64<<10), maxMessage)
	out := json.NewEncoder(a.stdout)
	out.SetEscapeHTML(false)
	for in.Scan() {
		if len(bytes.TrimSpace(in.Bytes())) == 0 {
			continue
		}
		if r := a.mcpAnswer(in.Bytes()); r != nil {
			if err := out.Encode(r); err != nil {
				return err
			}
		}
	}
	if err := in.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// mcpRun keeps what an error of the config or of a file could carry, a
// path or an email, away from the agent.
func (a *app) mcpRun(t mcpTool, args json.RawMessage) (any, error) {
	if _, err := a.load(); err != nil {
		return nil, errors.New("the ay config does not load; ay doctor tells the user why")
	}
	v, err := t.run(a, args)
	var file *fs.PathError
	switch {
	case err == nil:
		return v, nil
	case errors.As(err, &file), errors.Is(err, config.ErrChanged):
		return nil, errors.New("the ay config could not be written, try again")
	}
	return nil, err
}

func (a *app) mcpAnswer(line []byte) *rpcReply {
	r := &rpcReply{JSONRPC: "2.0", ID: json.RawMessage("null")}
	var q rpcRequest
	if err := json.Unmarshal(line, &q); err != nil {
		r.Error = &rpcError{-32700, "not a JSON-RPC message"}
		if json.Valid(line) {
			r.Error = &rpcError{-32600, "not a single JSON-RPC request"}
		}
		return r
	}
	if len(q.ID) == 0 {
		return nil // a notification
	}
	r.ID = q.ID
	switch q.Method {
	case "initialize":
		var p struct {
			Version string `json:"protocolVersion"`
		}
		json.Unmarshal(q.Params, &p)
		if !slices.Contains(mcpVersions, p.Version) {
			p.Version = mcpVersions[0]
		}
		r.Result = map[string]any{
			"protocolVersion": p.Version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "ay", "version": versionString()},
		}
	case "ping":
		r.Result = map[string]any{}
	case "tools/list":
		r.Result = map[string]any{"tools": mcpTools()}
	case "tools/call":
		var p struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"arguments"`
		}
		json.Unmarshal(q.Params, &p)
		tools := mcpTools()
		i := slices.IndexFunc(tools, func(t mcpTool) bool { return t.Name == p.Name })
		if i < 0 {
			r.Error = &rpcError{-32602, "unknown tool"}
			return r
		}
		v, err := a.mcpRun(tools[i], p.Args)
		text := ""
		if err != nil {
			text = err.Error()
		} else {
			var b bytes.Buffer
			enc := json.NewEncoder(&b)
			enc.SetEscapeHTML(false)
			enc.Encode(v)
			text = strings.TrimSpace(b.String())
		}
		r.Result = map[string]any{"content": []map[string]string{{"type": "text", "text": text}}, "isError": err != nil}
	default:
		r.Error = &rpcError{-32601, "unknown method"}
	}
	return r
}
