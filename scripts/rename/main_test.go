package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	require.NoError(t, err)
	return string(b)
}

func TestComplete(t *testing.T) {
	tests := []struct {
		in   names
		want names
	}{
		{names{module: "github.com/acme/shop-api"}, names{"github.com/acme/shop-api", "shop-api", "Shop Api"}},
		{names{module: "github.com/acme/Shop_API/v2"}, names{"github.com/acme/Shop_API/v2", "shop-api", "Shop Api"}},
		{names{module: "shop", title: "Toko Kita"}, names{"shop", "shop", "Toko Kita"}},
	}
	for _, tt := range tests {
		got, err := tt.in.complete()
		require.NoError(t, err)
		assert.Equal(t, tt.want, got)
	}

	for _, bad := range []names{
		{}, {module: "has space"}, {module: "a//b"}, {module: "/abs"}, {module: "a\"b"},
		{module: "acme/123"}, {module: "acme/x", slug: "Bad_Name"}, {module: "acme/x", title: `x" + "y`},
	} {
		_, err := bad.complete()
		assert.Error(t, err, "%+v", bad)
	}
}

func TestRewrite(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"go.mod":        "module be-ayaka\n",
		"cmd/root.go":   "import \"be-ayaka/config\"\n// Ayaka CLI\nconst use = \"ayaka\"\n",
		"compose.yml":   "container_name: ayaka_postgres\nname: ayaka_db\ntitle: Ayaka Backend\n",
		".gitignore":    "/be-ayaka\n/ayaka\n",
		"README.md":     "# Ayaka\nbe-ayaka/\n## Credits\nThe name Ayaka is from a game.\n",
		"CHANGELOG.md":  "Ayaka v1\n",
		".env":          "DATABASE_NAME=ayaka_db\n",
		".git/config":   "ayaka\n",
		"logo.bin":      "ayaka\x00",
		"unrelated.txt": "nothing here\n",
	})
	// The new names contain an old one: they must not be replaced twice.
	n := names{module: "github.com/acme/my-ayaka", slug: "my-ayaka", title: "My Ayaka"}

	planned, err := rewrite(root, n, true)
	require.NoError(t, err)
	assert.Equal(t, "module be-ayaka\n", read(t, root, "go.mod"), "a dry run writes nothing")

	changed, err := rewrite(root, n, false)
	require.NoError(t, err)
	assert.Equal(t, planned, changed)
	assert.ElementsMatch(t, []string{"go.mod", "cmd/root.go", "compose.yml", ".gitignore", "README.md"}, changed)

	assert.Equal(t, "module github.com/acme/my-ayaka\n", read(t, root, "go.mod"))
	assert.Equal(t, "import \"github.com/acme/my-ayaka/config\"\n// My Ayaka CLI\nconst use = \"my-ayaka\"\n", read(t, root, "cmd/root.go"))
	assert.Equal(t, "container_name: my_ayaka_postgres\nname: my_ayaka_db\ntitle: My Ayaka Backend\n", read(t, root, "compose.yml"))
	assert.Equal(t, "/my-ayaka\n/my-ayaka\n", read(t, root, ".gitignore"))
	assert.Equal(t, "# My Ayaka\nmy-ayaka/\n## Credits\nThe name Ayaka is from a game.\n", read(t, root, "README.md"))
}

func TestCheckRoot(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": "module be-ayaka\n", "config/config.go": "package config\n"})

	assert.NoError(t, checkRoot(root, names{slug: "shop"}))
	assert.ErrorContains(t, checkRoot(root, names{slug: "config"}), "already a directory")

	write(t, root, map[string]string{"go.mod": "module github.com/acme/shop\n"})
	assert.ErrorContains(t, checkRoot(root, names{slug: "shop"}), "already renamed")
}
