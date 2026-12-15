package library

// DeepSeek Harness has no MCP file: a server is a row of a plugin in a
// profile's patch list (cordis.patch.yml, or config.yaml before profiles),
// one row a server, which a top-level insert adds. A dsh from 0.2.3-alpha.3
// on (agent.DshUsesMcpManagerRows) takes rows of
// @deepseek-ai/dsh-mcp-manager/server, which its MCP manager mounts and its
// Connectors page lists and switches; before that, and for a dsh whose
// version is not known, the row is @deepseek-ai/dsh-mcp-client:
//
//	- insert: # magpie
//	    - id: magpie-mcp-fs
//	      name: "@deepseek-ai/dsh-mcp-manager/server"
//	      config:
//	        serverName: fs
//	        transport: stdio
//	        command: npx
//
// magpie writes each server as an insert of its own, marked; a row the
// user inserted (of either plugin) is read like any other agent's entry, and
// one by a name magpie writes is taken out of the user's insert for magpie's.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/lazyre"
)

const dshMCPPlugin = "@deepseek-ai/dsh-mcp-client"

// dshMCPManagerPlugin is the server row's plugin from dsh 0.2.3-alpha.3 on:
// one server the manager mounts for the row's lifetime (dsh-mcp-manager's
// ./server export). The Connectors page lists these rows, not dsh-mcp-client's.
const dshMCPManagerPlugin = "@deepseek-ai/dsh-mcp-manager/server"

// dshMcpManagerRows says whether the dsh reading a home takes MCP servers as
// manager rows; a var for tests.
var dshMcpManagerRows = agent.DshUsesMcpManagerRows

// dshManagerBundles are the installation bundles that add the mcp-manager
// row (dsh 0.2.3-alpha.3 through 0.3.0-rc.2): @deepseek-ai/dsh-web-app (the
// web and desktop profiles) and @deepseek-ai/dsh-sdk-app. A profile built
// from other bundles (headless, acp-app, sdk-minimal) has no mcpManager
// service: a manager/server row there waits for it and starts nothing, where
// dsh-mcp-client needs only tools.
var dshManagerBundles = map[string]bool{
	"@deepseek-ai/dsh-web-app": true,
	"@deepseek-ai/dsh-sdk-app": true,
}

// dshProfileTakesManagerRows says whether the profile whose patch list is
// path mounts the MCP manager: its package.json lists such a bundle under
// dsh.profile.bundles (as dsh writes it). A profile with no package.json, or
// one that can't be read or names no such bundle, keeps dsh-mcp-client rows.
func dshProfileTakesManagerRows(path string) bool {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(path), "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Dsh struct {
			Profile struct {
				Bundles []string `json:"bundles"`
			} `json:"profile"`
		} `json:"dsh"`
	}
	if json.Unmarshal(b, &pkg) != nil {
		return false
	}
	for _, name := range pkg.Dsh.Profile.Bundles {
		if dshManagerBundles[name] {
			return true
		}
	}
	return false
}

// dshRowPluginFor is the plugin of the server row for the profile at path:
// the manager's when the home's dsh knows manager rows (DshManagerRows) and
// the profile mounts the manager; the client's otherwise.
func dshRowPluginFor(f *mcpFile, path string) string {
	if f.DshManagerRows && dshProfileTakesManagerRows(path) {
		return dshMCPManagerPlugin
	}
	return dshMCPPlugin
}

const dshMark = "- insert: # magpie"

// dshServerName is what dsh-mcp-client takes as a serverName.
var dshServerName = lazyre.New(`^[A-Za-z0-9_-]{1,32}$`)

// errDshName is what the page says of a server whose name dsh can't take.
var errDshName = errors.New("DeepSeek Harness takes a server name of at most 32 letters, digits, - and _")

// dshJS is a value dsh works out when it loads (a !!js expression).
type dshJS string

func hasJS(v any) bool {
	switch x := v.(type) {
	case dshJS:
		return true
	case []any:
		return slices.ContainsFunc(x, hasJS)
	case map[string]any:
		for _, e := range x {
			if hasJS(e) {
				return true
			}
		}
	}
	return false
}

// dshPatches is a patch list, as its lines: what comes before the first
// entry, and each entry.
type dshPatches struct {
	head  []string
	items [][]string
}

// dshRow is a server row an insert adds: its item and its lines in it, the
// plugin it names, and its config.
type dshRow struct {
	item, from, to int
	alone, magpie  bool
	plugin         string
	config         map[string]any
}

func dshRead(path string) (*dshPatches, error) {
	raw, err := edit.Read(path)
	if err != nil {
		return nil, err
	}
	p := &dshPatches{}
	if b, ok := edit.BlockList(string(raw)); ok { // [ {...} ]: read, and written back, as a block list
		raw = []byte(b)
	}
	s := strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if s == "" {
		return p, nil
	}
	opened := false // a "---" or "[]" came before the first entry
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "- ") || l == "-":
			p.items = append(p.items, []string{l})
		case len(p.items) == 0:
			// "---" is YAML's document start marker: a patch list may open
			// with one (#2667), and it stays in the head it is written back
			// with, so the file keeps it. Only at the left edge and before
			// anything but comments: a second one starts a second
			// document, which is no list magpie can edit.
			marker := dshDocStart(l) && !opened
			if t != "" && !strings.HasPrefix(t, "#") && t != "[]" && !marker {
				return nil, fmt.Errorf("%s is not a list of entries magpie can edit", path)
			}
			if t != "" && !strings.HasPrefix(t, "#") {
				opened = true
			}
			if t != "[]" {
				p.head = append(p.head, l)
			}
		case t != "" && !strings.HasPrefix(t, "#") && !strings.HasPrefix(l, " "):
			return nil, fmt.Errorf("%s is not a list of entries magpie can edit", path)
		default:
			p.items[len(p.items)-1] = append(p.items[len(p.items)-1], l)
		}
	}
	return p, nil
}

func (p *dshPatches) write(path string) error {
	out := append([]string{}, p.head...)
	for _, it := range p.items {
		out = append(out, it...)
	}
	if len(p.items) == 0 {
		if _, err := os.Stat(path); err != nil {
			return nil
		}
		out = append(out, "[]") // dsh wants a list, even an empty one
	}
	return edit.WriteAtomic(path, []byte(strings.Join(out, "\n")+"\n"))
}

func mapKey(m *yaml.Node, k string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == k {
			return m.Content[i+1]
		}
	}
	return nil
}

// dshValue is the node as Go values, a !!js expression as a dshJS.
func dshValue(n *yaml.Node) any {
	switch n.Kind {
	case yaml.MappingNode:
		m := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			m[n.Content[i].Value] = dshValue(n.Content[i+1])
		}
		return m
	case yaml.SequenceNode:
		a := []any{}
		for _, c := range n.Content {
			a = append(a, dshValue(c))
		}
		return a
	case yaml.ScalarNode:
		if n.Tag == "!!js" || n.Tag == "tag:yaml.org,2002:js" {
			return dshJS(n.Value)
		}
	}
	var v any
	n.Decode(&v)
	return v
}

// rows are the server rows of the list's top-level inserts, by serverName:
// dsh-mcp-manager's and dsh-mcp-client's alike, so that a profile holding
// either is read, and a server moves between the two plugins in place.
func (p *dshPatches) rows() map[string]dshRow {
	out := map[string]dshRow{}
	for i, it := range p.items {
		var doc yaml.Node
		if yaml.Unmarshal([]byte(strings.Join(it, "\n")), &doc) != nil || len(doc.Content) == 0 {
			continue
		}
		seq := doc.Content[0]
		if seq.Kind != yaml.SequenceNode || len(seq.Content) != 1 {
			continue
		}
		patch := seq.Content[0]
		ins := mapKey(patch, "insert")
		if ins == nil || ins.Kind != yaml.SequenceNode || mapKey(patch, "id") != nil {
			continue
		}
		for j, r := range ins.Content {
			name, cfg := mapKey(r, "name"), mapKey(r, "config")
			if name == nil || (name.Value != dshMCPPlugin && name.Value != dshMCPManagerPlugin) || cfg == nil || cfg.Kind != yaml.MappingNode {
				continue
			}
			sn := mapKey(cfg, "serverName")
			if sn == nil || sn.Value == "" {
				continue
			}
			row := dshRow{item: i, from: r.Line - 1, to: len(it), alone: len(ins.Content) == 1,
				magpie: strings.TrimSpace(it[0]) == dshMark, plugin: name.Value}
			if j+1 < len(ins.Content) {
				row.to = ins.Content[j+1].Line - 1
			}
			// a row that starts on the insert's line or shares one is written
			// flow style: only taken out whole
			if !row.alone && (row.from <= 0 || row.to <= row.from) {
				row.from, row.to = -1, -1
			}
			row.config, _ = dshValue(cfg).(map[string]any)
			out[sn.Value] = row
		}
	}
	return out
}

// dshRowPlugin is the plugin of the row by that name in the patch list
// path: dshMCPPlugin, dshMCPManagerPlugin, or "" when there is no such row.
func dshRowPlugin(path, name string) string {
	p, err := dshRead(path)
	if err != nil {
		return ""
	}
	return p.rows()[name].plugin
}

// take takes the row out: its insert with it when it was the only one.
func (p *dshPatches) take(r dshRow, name string) error {
	switch {
	case r.alone:
		p.items = slices.Delete(p.items, r.item, r.item+1)
	case r.from < 0:
		return fmt.Errorf("the insert with DeepSeek Harness's server %s is written on one line; take it out there", name)
	default:
		p.items[r.item] = slices.Delete(p.items[r.item], r.from, r.to)
	}
	return nil
}

func dshEntries(path string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	p, err := dshRead(path)
	if err != nil {
		return nil, err
	}
	for name, r := range p.rows() {
		if r.config != nil {
			out[name] = r.config
		}
	}
	return out, nil
}

// dshPut writes the server as magpie's insert, in place of magpie's one
// by that name, or of the user's row, which leaves the user's insert.
// plugin is the row's plugin: dshMCPManagerPlugin for a dsh that lists
// manager rows, dshMCPPlugin for an older one. A row already there (of either
// plugin) is replaced in place, so an older client row becomes a manager row.
func dshPut(path, name string, o ordered, plugin string) error {
	p, err := dshRead(path)
	if err != nil {
		return err
	}
	lines := []string{
		dshMark,
		"    - id: magpie-mcp-" + name,
		"      name: " + dshScalar(plugin),
		"      config:",
	}
	for _, e := range o {
		lines = append(lines, dshYAML("        ", e.k, e.v)...)
	}
	r, ok := p.rows()[name]
	switch {
	case ok && r.magpie && r.alone:
		p.items[r.item] = lines
	case ok:
		if err := p.take(r, name); err != nil {
			return err
		}
		fallthrough
	default:
		p.items = append(p.items, lines)
	}
	return p.write(path)
}

func dshDel(path, name string) error {
	p, err := dshRead(path)
	if err != nil {
		return err
	}
	r, ok := p.rows()[name]
	if !ok {
		return nil
	}
	if err := p.take(r, name); err != nil {
		return err
	}
	return p.write(path)
}

// dshScalar is a string as YAML reads it back: JSON's quoting, which YAML
// shares.
func dshScalar(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return strings.TrimSpace(b.String())
}

var dshPlain = lazyre.New(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// dshKey is a key bare where YAML reads it so, quoted where not.
func dshKey(k string) string {
	if dshPlain.MatchString(k) && !slices.Contains([]string{"true", "false", "null", "yes", "no", "on", "off", "y", "n"}, strings.ToLower(k)) {
		return k
	}
	return dshScalar(k)
}

// dshYAML is k: v at the indent, in block style so that a !!js value the
// user gave can be written back as one.
func dshYAML(indent, k string, v any) []string {
	key := indent + dshKey(k) + ":"
	switch x := v.(type) {
	case dshJS:
		// a variable whole bare, as dsh-mcp-client's README has it; the
		// rest quoted, which dsh's YAML reads as the same expression
		if dshEnvRef.MatchString(string(x)) {
			return []string{key + " !!js " + string(x)}
		}
		return []string{key + " !!js " + dshScalar(string(x))}
	case string:
		return []string{key + " " + dshScalar(x)}
	case map[string]string:
		m := map[string]any{}
		for k, s := range x {
			m[k] = s
		}
		return dshYAML(indent, k, m)
	case map[string]any:
		if len(x) == 0 {
			return []string{key + " {}"}
		}
		out := []string{key}
		for _, sub := range slices.Sorted(maps.Keys(x)) {
			out = append(out, dshYAML(indent+"  ", sub, x[sub])...)
		}
		return out
	case []any:
		if !hasJS(x) {
			break
		}
		out := []string{key}
		for _, e := range x {
			if js, ok := e.(dshJS); ok {
				out = append(out, indent+"  - !!js "+dshScalar(string(js)))
			} else {
				b, _ := json.Marshal(e)
				out = append(out, indent+"  - "+string(b))
			}
		}
		return out
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	return []string{key + " " + strings.TrimSpace(b.String())}
}

// dshDocStart says whether l is YAML's document start marker, "---" at the
// left edge with at most a comment after it.
func dshDocStart(l string) bool {
	r, ok := strings.CutPrefix(l, "---")
	if !ok {
		return false
	}
	if r == "" {
		return true
	}
	if r[0] != ' ' && r[0] != '\t' {
		return false
	}
	r = strings.TrimSpace(r)
	return r == "" || strings.HasPrefix(r, "#")
}
