package library

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/agent"
)

// dshManagerRowsFor makes the dsh in the test take MCP servers as rows of
// @deepseek-ai/dsh-mcp-manager/server, as a dsh from 0.2.3-alpha.3 does,
// whatever dsh this machine has.
func dshManagerRowsFor(t *testing.T) {
	t.Helper()
	was := dshMcpManagerRows
	dshMcpManagerRows = func(string) bool { return true }
	t.Cleanup(func() { dshMcpManagerRows = was })
}

// dshProfileBundles writes the bundle list of a dsh profile beside its patch
// list, as dsh does: a bundle that adds the MCP manager is what lets a
// manager server row start there.
func dshProfileBundles(t *testing.T, patch string, bundles ...string) {
	t.Helper()
	b, err := json.Marshal(bundles)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(filepath.Dir(patch), "package.json"), `{"name":"dsh-profile-test","private":true,"dsh":{"profile":{"bundles":`+string(b)+`}}}`+"\n")
}

// dshManagerProfile is dshProfileBundles for a web profile, which mounts the
// MCP manager.
func dshManagerProfile(t *testing.T, patch string) {
	t.Helper()
	dshProfileBundles(t, patch, "@deepseek-ai/dsh-base", "@deepseek-ai/dsh-web-app")
}

// The gate a sync reads is the agent's check of the dsh's version, never a
// constant put in its place: the tests above pin dshMcpManagerRows, and the
// real one is DshUsesMcpManagerRows.
func TestDshManagerRowsGateIsTheDshVersion(t *testing.T) {
	if reflect.ValueOf(dshMcpManagerRows).Pointer() != reflect.ValueOf(agent.DshUsesMcpManagerRows).Pointer() {
		t.Fatal("dshMcpManagerRows is not agent.DshUsesMcpManagerRows")
	}
}

// A dsh that knows the MCP manager gets its servers as manager rows, which
// the Connectors page of the Plugins page lists and switches, not as the
// client rows magpie wrote before.
func TestDshManagerRowsWritten(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	p := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	dshManagerProfile(t, p)
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "@mcp/fs"}, Env: map[string]string{"K": "V"}, Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	s := read(t, p)
	for _, want := range []string{
		"- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-manager/server\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n",
		"env:\n          K: \"V\"\n",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, dshMCPPlugin) {
		t.Fatalf("a client row beside the manager row:\n%s", s)
	}
	// the row reads back as the server magpie wrote
	got, err := (&mcpFile{Path: p, Format: fmtDsh}).read()
	if err != nil {
		t.Fatal(err)
	}
	if g := got["fs"]; g == nil || !g.same(&fs) {
		t.Fatalf("fs read back as %+v\n%s", g, s)
	}
	// the round after leaves the manager row as it is
	ok(t)(SaveServer("fs", fs))
	if again := read(t, p); again != s {
		t.Fatalf("written again:\n%s", again)
	}
	// taking the server back out takes the manager row out
	ok(t)(RemoveServer("fs"))
	if s := read(t, p); strings.Contains(s, "magpie-mcp-fs") || strings.Contains(s, dshMCPManagerPlugin) {
		t.Fatalf("after RemoveServer:\n%s", s)
	}
}

// A profile that holds client rows from before, magpie's own and the user's,
// is moved to manager rows when dsh is new enough: magpie's row is replaced
// in place even though its config is already the server's (that is all the
// sync used to look at), the user's own rows of either plugin stay as they
// were.
func TestDshManagerRowsMoveMagpieClientRow(t *testing.T) {
	h := sandbox(t)
	p := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	dshManagerProfile(t, p)
	write(t, p, "- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-client\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n        command: \"npx\"\n        args: [\"-y\", \"@mcp/fs\"]\n\n- insert:\n    - id: mcp-server-mine\n      name: \"@deepseek-ai/dsh-mcp-manager/server\"\n      config:\n        serverName: \"mine\"\n        transport: \"streamable-http\"\n        url: \"https://example.com/mcp\"\n\n- insert:\n    - id: user-client\n      name: \"@deepseek-ai/dsh-mcp-client\"\n      config:\n        serverName: \"user-client\"\n        transport: \"stdio\"\n        command: \"uvx\"\n")
	dshManagerRowsFor(t)
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "@mcp/fs"}, Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	s := read(t, p)
	for _, want := range []string{
		"- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-manager/server\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n        command: \"npx\"\n        args: [\"-y\",\"@mcp/fs\"]\n",
		"    - id: mcp-server-mine\n      name: \"@deepseek-ai/dsh-mcp-manager/server\"\n      config:\n        serverName: \"mine\"\n        transport: \"streamable-http\"\n        url: \"https://example.com/mcp\"\n",
		"    - id: user-client\n      name: \"@deepseek-ai/dsh-mcp-client\"\n      config:\n        serverName: \"user-client\"\n        transport: \"stdio\"\n        command: \"uvx\"\n",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in\n%s", want, s)
		}
	}
	if n := strings.Count(s, "magpie-mcp-fs"); n != 1 {
		t.Fatalf("magpie-mcp-fs appears %d times:\n%s", n, s)
	}
	// the only client row left is the user's own
	if n := strings.Count(s, dshMCPPlugin); n != 1 {
		t.Fatalf("client rows left: %d\n%s", n, s)
	}
	// every row is found: the user's manager row and client row included
	got, err := (&mcpFile{Path: p, Format: fmtDsh}).read()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fs", "mine", "user-client"} {
		if got[name] == nil {
			t.Errorf("%s not read: %+v\n%s", name, got, s)
		}
	}
}

// A dsh older than 0.2.3-alpha.3, and one whose version magpie doesn't know,
// is given dsh-mcp-client rows: one the manager wrote stays as the server
// magpie has it, under the plugin the dsh reads.
func TestDshClientRowsKeptForAnOlderDsh(t *testing.T) {
	h := sandbox(t)
	p := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	dshManagerProfile(t, p)
	write(t, p, "- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-manager/server\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n        command: \"npx\"\n")
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: []string{"dsh"}}))
	s := read(t, p)
	if !strings.Contains(s, "name: \"@deepseek-ai/dsh-mcp-client\"") || strings.Contains(s, dshMCPManagerPlugin) {
		t.Fatalf("not a client row for an older dsh:\n%s", s)
	}
}

// A profile whose bundles don't mount the MCP manager (headless, acp-app,
// sdk-minimal) keeps dsh-mcp-client rows, which need no mcpManager service,
// while a web profile in the same home gets manager rows: the plugin is
// chosen for each profile, not for the whole home.
func TestDshManagerRowsArePerProfile(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	web := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	head := filepath.Join(h, ".dsh/profiles/headless/cordis.patch.yml")
	dshManagerProfile(t, web)
	dshProfileBundles(t, head, "@deepseek-ai/dsh-base", "@deepseek-ai/dsh-headless")
	write(t, head, "# Your patch layer for this dsh profile\n[]\n")
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "@mcp/fs"}, Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	if s := read(t, web); !strings.Contains(s, "name: \"@deepseek-ai/dsh-mcp-manager/server\"") || !strings.Contains(s, "serverName: \"fs\"") {
		t.Fatalf("web profile lacks the manager row:\n%s", s)
	}
	if s := read(t, head); !strings.Contains(s, "name: \"@deepseek-ai/dsh-mcp-client\"") || strings.Contains(s, dshMCPManagerPlugin) || !strings.Contains(s, "serverName: \"fs\"") {
		t.Fatalf("headless profile not given a client row:\n%s", s)
	}
	// a round after changes nothing in either profile
	ok(t)(SaveServer("fs", fs))
	if again := read(t, head); !strings.Contains(again, "name: \"@deepseek-ai/dsh-mcp-client\"") || strings.Contains(again, dshMCPManagerPlugin) {
		t.Fatalf("headless written again:\n%s", again)
	}
}

// A profile made after the servers were written (a new desktop profile, say)
// gets them on the next sync: a profile of the target without the row is
// behind too.
func TestDshManagerRowsFillANewProfile(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	web := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	dshManagerProfile(t, web)
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	desk := filepath.Join(h, ".dsh/profiles/desktop/cordis.patch.yml")
	dshManagerProfile(t, desk)
	write(t, desk, "# Your patch layer for this dsh profile\n[]\n")
	ok(t)(SaveServer("fs", fs))
	if s := read(t, desk); !strings.Contains(s, "name: \"@deepseek-ai/dsh-mcp-manager/server\"") || !strings.Contains(s, "serverName: \"fs\"") {
		t.Fatalf("new desktop profile not given the manager row:\n%s", s)
	}
}

// A dsh-mcp-client row an older dsh was fine with may carry an enabled key
// (copied from the manager's servers map, say); dsh-mcp-manager/server
// refuses that field, so a manager row written over it doesn't keep it.
func TestDshManagerRowsDropEnabled(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	p := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	dshManagerProfile(t, p)
	write(t, p, "- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-client\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n        command: \"npx\"\n        enabled: false\n")
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	s := read(t, p)
	if !strings.Contains(s, "name: \"@deepseek-ai/dsh-mcp-manager/server\"") || strings.Contains(s, "enabled") {
		t.Fatalf("manager row keeps enabled, or is not manager:\n%s", s)
	}
}

// A second profile whose row is not what the server is (edited by hand, or
// left from an earlier server) is written again in the same sync, though
// the first profile already matches: has() looks at every profile.
func TestDshManagerRowsFixStaleProfile(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	web := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	head := filepath.Join(h, ".dsh/profiles/headless/cordis.patch.yml")
	dshManagerProfile(t, web)
	dshProfileBundles(t, head, "@deepseek-ai/dsh-base", "@deepseek-ai/dsh-headless")
	write(t, head, "# Your patch layer for this dsh profile\n[]\n")
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "@mcp/fs"}, Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	stale := strings.Replace(read(t, head), "command: \"npx\"", "command: \"uvx\"", 1)
	if stale == read(t, head) {
		t.Fatal("helper did not edit the headless row")
	}
	write(t, head, stale)
	// the web profile still matches, so nothing but has() notices the other
	ok(t)(SaveServer("fs", fs))
	if s := read(t, head); strings.Contains(s, "uvx") || !strings.Contains(s, "command: \"npx\"") {
		t.Fatalf("headless profile still stale:\n%s", s)
	}
}

// An sdk-app profile mounts the manager too, and gets manager rows as a
// web-app profile does.
func TestDshManagerRowsForSdkAppProfile(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	p := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	dshProfileBundles(t, p, "@deepseek-ai/dsh-base", "@deepseek-ai/dsh-sdk-app")
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	if s := read(t, p); !strings.Contains(s, "name: \"@deepseek-ai/dsh-mcp-manager/server\"") || !strings.Contains(s, "serverName: \"fs\"") {
		t.Fatalf("sdk-app profile not given the manager row:\n%s", s)
	}
}

// A profile that still has a client row is moved to a manager row although
// the first profile already has one with the same config: behind() checks
// the plugin in every profile, not only in the first.
func TestDshManagerRowsMoveClientRowInEveryProfile(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	web := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	desk := filepath.Join(h, ".dsh/profiles/desktop/cordis.patch.yml")
	dshManagerProfile(t, web)
	dshManagerProfile(t, desk)
	write(t, web, "- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-manager/server\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n        command: \"npx\"\n")
	write(t, desk, "- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-client\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n        command: \"npx\"\n")
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: []string{"dsh"}}
	ok(t)(SaveServer("", fs))
	if s := read(t, desk); !strings.Contains(s, "name: \"@deepseek-ai/dsh-mcp-manager/server\"") || strings.Contains(s, dshMCPPlugin) {
		t.Fatalf("desktop profile kept its client row:\n%s", s)
	}
}

// behind() and has() both look at every profile: one with the server and no
// row in another is behind, and the one without the row doesn't have it.
func TestDshManagerRowsBehindMissingProfileRow(t *testing.T) {
	h := sandbox(t)
	dshManagerRowsFor(t)
	web := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	desk := filepath.Join(h, ".dsh/profiles/desktop/cordis.patch.yml")
	dshManagerProfile(t, web)
	dshManagerProfile(t, desk)
	write(t, desk, "[]\n")
	write(t, web, "- insert: # magpie\n    - id: magpie-mcp-fs\n      name: \"@deepseek-ai/dsh-mcp-manager/server\"\n      config:\n        serverName: \"fs\"\n        transport: \"stdio\"\n        command: \"npx\"\n")
	fs := Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: []string{"dsh"}}
	f := &mcpFile{Path: web, Also: []string{desk}, Format: fmtDsh, DshManagerRows: true}
	es, err := f.entries()
	if err != nil {
		t.Fatal(err)
	}
	if !f.behind(&fs, es["fs"]) {
		t.Fatal("behind() didn't see the profile without a row")
	}
	if f.has(&fs) {
		t.Fatal("has() said a profile without the row has the server")
	}
}

// A server the user keeps only in another DSH profile is read as the
// agent's own, not only the servers of the first profile (#6858); a name
// both profiles hold reads as the first profile has it.
func TestDshReadsAUsersServerInAnotherProfile(t *testing.T) {
	h := sandbox(t)
	web := filepath.Join(h, ".dsh/profiles/web/cordis.patch.yml")
	desk := filepath.Join(h, ".dsh/profiles/desktop/cordis.patch.yml")
	write(t, web, "[]\n")
	write(t, desk, "- insert:\n    - id: mcp-server-engram\n      name: \"@deepseek-ai/dsh-mcp-client\"\n      config:\n        serverName: \"engram\"\n        transport: \"stdio\"\n        command: \"engram\"\n")
	f := &mcpFile{Path: web, Also: []string{desk}, Format: fmtDsh}
	got, err := f.read()
	if err != nil {
		t.Fatal(err)
	}
	if s := got["engram"]; s == nil || s.Command != "engram" {
		t.Fatalf("engram, held by the desktop profile only, read as %+v", s)
	}
	write(t, web, "- insert:\n    - id: mcp-server-engram\n      name: \"@deepseek-ai/dsh-mcp-client\"\n      config:\n        serverName: \"engram\"\n        transport: \"stdio\"\n        command: \"webcmd\"\n")
	got, err = f.read()
	if err != nil {
		t.Fatal(err)
	}
	if s := got["engram"]; s == nil || s.Command != "webcmd" {
		t.Fatalf("engram in both profiles read as %+v, not the first profile's", s)
	}
}
