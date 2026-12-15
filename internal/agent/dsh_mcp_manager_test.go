package agent

import (
	"path/filepath"
	"testing"
)

// DshUsesMcpManagerRows: dsh 0.2.3-alpha.3 is the first whose manager exports
// the server row the Connectors page lists. Every dsh that reads the home has
// to be at least that, and a version not known keeps the client rows (an old
// dsh would fail the unknown plugin's row).
func TestDshUsesMcpManagerRows(t *testing.T) {
	for _, c := range []struct {
		name, cli, app string
		want           bool
	}{
		{"older CLI", "0.2.3-alpha.2", "", false},
		{"first with manager rows", "0.2.3-alpha.3", "", true},
		{"rc", "0.3.0-rc.2", "", true},
		{"no version", "", "", false},
		{"older app", "", "0.2.2-rc.5", false},
		{"new CLI, older app", "0.3.0-rc.2", "0.2.3-alpha.2", false},
		{"app with no version", "0.3.0-rc.2", "unknown", false},
		{"both new", "0.3.0-rc.2", "0.3.0-rc.2", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dshSays(t, c.cli, c.app)
			if got := DshUsesMcpManagerRows(filepath.Join(t.TempDir(), ".dsh")); got != c.want {
				t.Fatalf("%q/%q: got %v, want %v", c.cli, c.app, got, c.want)
			}
		})
	}
}

// A dsh home in a WSL distro is read by the distro's dsh, by the version its
// probe found, never this machine's; DS Bot's runs a dsh of its own whose
// version magpie doesn't read.
func TestDshUsesMcpManagerRowsByTheDshReadingTheHome(t *testing.T) {
	dshSays(t, "0.3.0-rc.2", "")
	root := t.TempDir()
	newer, older := filepath.Join(root, "new", ".dsh"), filepath.Join(root, "old", ".dsh")
	dshDistros.Store(filepath.Clean(newer), "0.2.3-alpha.3")
	dshDistros.Store(filepath.Clean(older), "0.2.3-alpha.2")
	bot := filepath.Join(root, "dsbot")
	dshApps.Store(filepath.Clean(bot), dsbotID)
	t.Cleanup(func() {
		dshDistros.Delete(filepath.Clean(newer))
		dshDistros.Delete(filepath.Clean(older))
		dshApps.Delete(filepath.Clean(bot))
	})
	for path, want := range map[string]bool{
		newer: true,
		filepath.Join(newer, "profiles", "web", "cordis.patch.yml"): true,
		older: false,
		filepath.Join(older, "profiles", "web", "cordis.patch.yml"): false,
		filepath.Join(root, "here", ".dsh"):                         true, // this machine's 0.3.0-rc.2
		bot:                                                         false,
		"":                                                          false,
	} {
		if got := DshUsesMcpManagerRows(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}
