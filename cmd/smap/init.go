package main

import (
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/janghanul090801/smap"
)

const (
	initDirName  = "smap"
	initFileName = "smap.go"
)

type initOptions struct {
	Dir   string
	Force bool
}

func runInit(args []string) error {
	fs := flag.NewFlagSet("smap init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var opts initOptions
	fs.StringVar(&opts.Dir, "dir", ".", "project directory")
	fs.BoolVar(&opts.Force, "force", false, "overwrite an existing starter file")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: smap init [flags]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Create a starter smap package with a go:generate directive.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("smap init: unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	return initProject(opts, os.Stdout)
}

func initProject(opts initOptions, out io.Writer) error {
	if opts.Dir == "" {
		opts.Dir = "."
	}

	baseDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	smapDir := filepath.Join(baseDir, initDirName)

	packageName, err := existingPackageName(smapDir)
	if err != nil {
		return err
	}
	if packageName == "" {
		packageName = packageNameFromDir(smapDir)
	}
	if !token.IsIdentifier(packageName) {
		return fmt.Errorf("smap init: %q is not a valid Go package name", packageName)
	}

	target := filepath.Join(smapDir, initFileName)
	if _, err := os.Stat(target); err == nil {
		if !opts.Force {
			return fmt.Errorf("smap init: %s already exists; use -force to overwrite", target)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", target, err)
	}

	if err := os.MkdirAll(smapDir, 0o755); err != nil {
		return fmt.Errorf("create smap directory: %w", err)
	}
	if err := os.WriteFile(target, []byte(starterSource(packageName)), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	fmt.Fprintf(out, "created %s\n", target)

	// Pin the generator and its dependencies for go mod tidy. Existing
	// tools.go files are left untouched because they may import other tools.
	toolsPath := filepath.Join(smapDir, "tools.go")
	if _, err := os.Stat(toolsPath); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(toolsPath, []byte(toolsSource(packageName)), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", toolsPath, err)
		}
		fmt.Fprintf(out, "created %s\n", toolsPath)
	} else if err != nil {
		return fmt.Errorf("stat %s: %w", toolsPath, err)
	}

	fmt.Fprintln(out)
	fmt.Fprintln(out, "Next steps:")
	fmt.Fprintf(out, "  1. Add mapping declarations to %s\n", target)
	fmt.Fprintln(out, "  2. Run go mod tidy to add the smap generator dependency")
	fmt.Fprintln(out, "  3. Run go generate ./...")
	fmt.Fprintf(out, "  4. Blank-import the %s package where you call smap.Map or smap.MapE\n", packageName)
	return nil
}

// existingPackageName returns the package name already used in dir, or an
// empty string when dir does not exist or contains no non-test Go files.
func existingPackageName(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("read %s: %w", dir, err)
	}

	var name string
	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, entry.Name()), nil, parser.PackageClauseOnly)
		if err != nil {
			continue
		}
		if name == "" {
			name = file.Name.Name
			continue
		}
		if name != file.Name.Name {
			return "", fmt.Errorf("smap init: directory %s contains multiple packages (%s, %s)", dir, name, file.Name.Name)
		}
	}
	return name, nil
}

func packageNameFromDir(dir string) string {
	base := filepath.Base(filepath.Clean(dir))
	var b strings.Builder
	for i, r := range base {
		switch {
		case r == '_' || unicode.IsLetter(r):
			b.WriteRune(r)
		case unicode.IsDigit(r) && i > 0:
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	name := b.String()
	if name == "" || !token.IsIdentifier(name) {
		return initDirName
	}
	return name
}

func toolsSource(packageName string) string {
	return fmt.Sprintf(`//go:build tools

package %[1]s

import _ "%[2]s/generator"
`, packageName, smap.ImportPath)
}

func starterSource(packageName string) string {
	return fmt.Sprintf(`//go:generate go run %[1]s/cmd/smap

// Package %[2]s contains smap mapping declarations and generated dispatchers.
//
// Add mapping declarations as ordinary Go code in this package, then run:
//
//	go generate ./...
package %[2]s

// Declare mapping rules in this package. For example:
//
//	import (
//		"strconv"
//
//		%[1]s
//	)
//
//	func init() {
//		smap.Register[Source, Destination](toDestination)
//		smap.RegisterField[Source, Destination]("Name", resolveName)
//		smap.RegisterFieldPath[Source, Destination]("Profile", "Edges.Profile")
//		smap.RegisterType[int, string](strconv.Itoa)
//	}
`, smap.ImportPath, packageName)
}
