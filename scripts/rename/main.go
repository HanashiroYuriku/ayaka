// Command rename turns the template into a new project: it changes the module
// path in every import and the project name in configuration, Docker, the CLI
// and the docs.
//
//	go run ./scripts/rename -module github.com/acme/shop-api -dry-run
//	go run ./scripts/rename -module github.com/acme/shop-api -title "Shop"
//
// It only uses the standard library, so it runs the same on Windows, macOS and
// Linux. Commit or stash first: with a clean tree the result is easy to undo.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Names used by the template.
const (
	oldModule = "be-ayaka"
	oldSlug   = "ayaka"
	oldTitle  = "Ayaka"
)

var (
	skipDirs = []string{".git", ".idea", ".vscode", "bin", "logs", "node_modules", "scripts/rename", "tmp", "vendor"}
	// CHANGELOG.md and LICENSE describe the template itself; .env is private.
	skipFiles = []string{".env", "CHANGELOG.md", "LICENSE", "go.sum"}

	moduleRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~-]*(/[A-Za-z0-9][A-Za-z0-9._~-]*)*$`)
	majorRe  = regexp.MustCompile(`^v[0-9]+$`)
	slugRe   = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	titleRe  = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]*$`)
)

type names struct {
	module string // Go module path: github.com/acme/shop-api
	slug   string // binary, CLI and container names: shop-api
	title  string // human-readable name: Shop Api
}

func main() {
	var n names
	flag.StringVar(&n.module, "module", "", "new Go module path, e.g. github.com/acme/shop-api (required)")
	flag.StringVar(&n.slug, "name", "", "binary, database and container name (default: last part of the module path)")
	flag.StringVar(&n.title, "title", "", `display name, e.g. "Shop" (default: derived from -name)`)
	dryRun := flag.Bool("dry-run", false, "list the files that would change without writing them")
	force := flag.Bool("force", false, "run even when there are uncommitted changes")
	flag.Parse()

	if err := run(".", n, *dryRun, *force); err != nil {
		fmt.Fprintln(os.Stderr, "rename:", err)
		os.Exit(1)
	}
}

func run(root string, n names, dryRun, force bool) error {
	n, err := n.complete()
	if err != nil {
		return err
	}
	if err := checkRoot(root, n); err != nil {
		return err
	}
	if !dryRun && !force {
		if err := checkClean(root); err != nil {
			return err
		}
	}

	changed, err := rewrite(root, n, dryRun)
	if err != nil {
		return err
	}
	for _, f := range changed {
		fmt.Println("  " + f)
	}
	fmt.Printf("\nmodule: %s\nname:   %s\ntitle:  %s\n", n.module, n.slug, n.title)
	if dryRun {
		fmt.Printf("\ndry run: %d files would change\n", len(changed))
		return nil
	}

	fmt.Printf("\n%d files changed, checking that the project builds...\n", len(changed))
	build := exec.CommandContext(context.Background(), "go", "build", "./...")
	build.Dir, build.Stdout, build.Stderr = root, os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("the renamed project does not build: %w", err)
	}
	fmt.Print(`build ok. Next:
  1. update your .env (APP_NAME, DATABASE_NAME); it was not touched
  2. replace the ASCII banner in cmd/server.go
  3. review README.md, CHANGELOG.md and LICENSE for your project
  4. delete scripts/rename and the "rename" target in the Makefile
`)
	return nil
}

// complete fills in defaults and validates the names.
func (n names) complete() (names, error) {
	if n.module == "" {
		return n, errors.New("-module is required, e.g. -module github.com/acme/shop-api")
	}
	if !moduleRe.MatchString(n.module) {
		return n, fmt.Errorf("invalid module path %q", n.module)
	}
	if n.slug == "" {
		base := path.Base(n.module)
		if majorRe.MatchString(base) { // github.com/acme/shop/v2 -> shop
			base = path.Base(path.Dir(n.module))
		}
		n.slug = strings.ToLower(strings.NewReplacer("_", "-", ".", "-").Replace(base))
	}
	if !slugRe.MatchString(n.slug) || len(n.slug) > 40 {
		return n, fmt.Errorf("invalid name %q: use lowercase letters, digits and single dashes, starting with a letter (set it with -name)", n.slug)
	}
	if n.title == "" {
		words := strings.Split(n.slug, "-")
		for i, w := range words {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
		n.title = strings.Join(words, " ")
	}
	if !titleRe.MatchString(n.title) {
		return n, fmt.Errorf("invalid title %q: use letters, digits, spaces, dots, dashes and underscores", n.title)
	}
	return n, nil
}

func checkRoot(root string, n names) error {
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return fmt.Errorf("run this from the project root: %w", err)
	}
	if !regexp.MustCompile(`(?m)^module ` + regexp.QuoteMeta(oldModule) + `\r?$`).Match(mod) {
		return fmt.Errorf("go.mod does not declare module %s: the project was already renamed", oldModule)
	}
	// .gitignore ignores a root binary with this name, which would hide the directory.
	if info, err := os.Stat(filepath.Join(root, n.slug)); err == nil && info.IsDir() {
		return fmt.Errorf("name %q is already a directory in the project, choose another with -name", n.slug)
	}
	return nil
}

func checkClean(root string) error {
	cmd := exec.CommandContext(context.Background(), "git", "status", "--porcelain")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return errors.New("cannot read the git status, so the rename could not be undone; use -force to continue anyway")
	}
	if len(bytes.TrimSpace(out)) > 0 {
		return errors.New("there are uncommitted changes; commit or stash them first, or use -force")
	}
	return nil
}

// rewrite updates every text file under root and returns the changed paths.
func rewrite(root string, n names, dryRun bool) ([]string, error) {
	var changed []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if slices.Contains(skipDirs, rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || slices.Contains(skipFiles, rel) {
			return nil
		}

		old, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.IndexByte(old, 0) >= 0 { // binary
			return nil
		}
		updated := replace(rel, string(old), n)
		if updated == string(old) {
			return nil
		}
		changed = append(changed, rel)
		if dryRun {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(p, []byte(updated), info.Mode().Perm())
	})
	return changed, err
}

// replace renames the template inside one file. It works in a single pass, so
// new names that contain an old one (e.g. "my-ayaka") are safe.
func replace(rel, content string, n names) string {
	moduleName := n.slug // prose, directory tree, .gitignore
	if rel == "go.mod" || rel == ".golangci.yml" || strings.HasSuffix(rel, ".go") {
		moduleName = n.module
	}
	r := strings.NewReplacer(
		oldModule, moduleName,
		oldSlug+"_", strings.ReplaceAll(n.slug, "-", "_")+"_", // SQL and Docker identifiers
		oldSlug, n.slug,
		oldTitle, n.title,
	)

	// The credits and disclaimer are about the template: keep them as they are.
	if rel == "README.md" {
		if i := strings.Index(content, "## Credits"); i >= 0 {
			return r.Replace(content[:i]) + content[i:]
		}
	}
	return r.Replace(content)
}
