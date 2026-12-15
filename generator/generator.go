// Package generator loads Go packages, discovers smap declarations, and emits
// the static mapping file.
package generator

import (
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/janghanul090801/smap"
	"github.com/janghanul090801/smap/diagnostics"
	"github.com/janghanul090801/smap/emitter"
	sparser "github.com/janghanul090801/smap/parser"
	"github.com/janghanul090801/smap/resolver"
	"golang.org/x/tools/go/packages"
)

// Options configures a generator run.
type Options struct {
	// Dir is the directory used for package loading. It defaults to ".".
	Dir string
	// Pattern is the go/packages pattern for the declaration package. It
	// defaults to ".".
	Pattern string
	// Output is the generated file name. Relative paths are resolved against
	// Dir. It defaults to "smap_gen.go".
	Output string
	// Scan controls call-site discovery:
	//   "module"  - scan every package in the current module (default)
	//   "package" - scan only the declaration package
	//   "none"    - only registration declarations
	Scan string
	// SmapPath is the import path of the smap library.
	SmapPath string
	// Warn receives non-fatal diagnostics. It defaults to io.Discard.
	Warn io.Writer
}

// Run performs generation.
func Run(opts Options) error {
	opts = normalize(opts)

	outputPath := opts.Output
	if !filepath.IsAbs(outputPath) {
		absDir, err := filepath.Abs(opts.Dir)
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		outputPath = filepath.Join(absDir, outputPath)
	}

	overlay := make(map[string][]byte)
	if name := packageNameFromFile(outputPath); name != "" {
		overlay[outputPath] = []byte("package " + name + "\n")
	} else if _, statErr := os.Stat(outputPath); statErr == nil {
		if name := packageNameFromDir(filepath.Dir(outputPath), filepath.Base(outputPath)); name != "" {
			overlay[outputPath] = []byte("package " + name + "\n")
		}
	}

	declPkgs, err := loadPackages(opts.Dir, opts.Pattern, overlay)
	if err != nil {
		return err
	}
	if len(declPkgs) != 1 {
		return fmt.Errorf("smap: pattern %q matched %d packages; expected exactly one", opts.Pattern, len(declPkgs))
	}
	declPkg := declPkgs[0]
	if err := packageErrors(declPkg); err != nil {
		return err
	}

	var diag diagnostics.List
	scanCalls := opts.Scan != "none"
	decls, discoveryDiag := sparser.Discover(declPkg, opts.SmapPath, sparser.Options{
		Registrations: true,
		MapCalls:      scanCalls,
	})
	diag.Append(discoveryDiag)

	if opts.Scan == "module" {
		moduleCalls, moduleDiag := discoverModuleCalls(opts, declPkg, overlay)
		diag.Append(moduleDiag)
		decls = append(decls, moduleCalls...)
	}

	if diag.HasErrors() {
		return diag.Err()
	}

	plan := resolver.Build(declPkg.Types, decls, &diag)
	if diag.HasErrors() {
		return diag.Err()
	}
	if len(plan.Dispatchers) == 0 {
		diag.Warn(token.Position{}, "no destination mappings discovered; generated file contains no dispatchers")
	}

	existing := make(map[string]bool)
	scope := declPkg.Types.Scope()
	for _, name := range scope.Names() {
		existing[name] = true
	}

	source, err := emitter.Render(plan, emitter.Options{
		PackageName:    declPkg.Name,
		PackagePath:    declPkg.PkgPath,
		SmapImportPath: opts.SmapPath,
		ExistingNames:  existing,
	})
	if err != nil {
		return fmt.Errorf("smap: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(outputPath, source, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outputPath, err)
	}

	reportWarnings(opts.Warn, diag)
	return nil
}

func normalize(opts Options) Options {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.Pattern == "" {
		opts.Pattern = "."
	}
	if opts.Output == "" {
		opts.Output = "smap_gen.go"
	}
	if opts.Scan == "" {
		opts.Scan = "module"
	}
	switch opts.Scan {
	case "module", "package", "none":
	default:
		opts.Scan = "module"
	}
	if opts.SmapPath == "" {
		opts.SmapPath = smap.ImportPath
	}
	if opts.Warn == nil {
		opts.Warn = io.Discard
	}
	return opts
}

const loadMode = packages.NeedName |
	packages.NeedFiles |
	packages.NeedCompiledGoFiles |
	packages.NeedSyntax |
	packages.NeedTypes |
	packages.NeedTypesInfo |
	packages.NeedTypesSizes |
	packages.NeedImports |
	packages.NeedModule

func loadPackages(dir, pattern string, overlay map[string][]byte) ([]*packages.Package, error) {
	cfg := &packages.Config{
		Mode:    loadMode,
		Dir:     dir,
		Tests:   false,
		Overlay: overlay,
	}
	pkgs, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", err)
	}
	return pkgs, nil
}

func discoverModuleCalls(opts Options, declPkg *packages.Package, overlay map[string][]byte) ([]sparser.Declaration, diagnostics.List) {
	var diag diagnostics.List

	root := moduleRoot(declPkg, opts.Dir)
	if root == "" {
		diag.Warn(token.Position{}, "could not determine the module root; call-site discovery is limited to the declaration package")
		return nil, diag
	}

	pkgs, err := loadPackages(root, "./...", overlay)
	if err != nil {
		diag.Warn(token.Position{}, "module-wide call-site discovery failed: %v", err)
		return nil, diag
	}

	var out []sparser.Declaration
	for _, pkg := range pkgs {
		if pkg == nil || pkg.PkgPath == declPkg.PkgPath {
			continue
		}
		if pkg.Types == nil || pkg.TypesInfo == nil || pkg.Fset == nil || len(pkg.Syntax) == 0 {
			continue
		}
		if len(pkg.Errors) > 0 {
			// Packages that do not type-check cannot contribute reliable
			// call-site information. Generated mappings for registrations are
			// still available.
			continue
		}
		calls, callDiag := sparser.Discover(pkg, opts.SmapPath, sparser.Options{Registrations: false, MapCalls: true})
		out = append(out, calls...)
		diag.Append(callDiag)
	}

	return out, diag
}

func moduleRoot(pkg *packages.Package, dir string) string {
	if pkg != nil && pkg.Module != nil && pkg.Module.Dir != "" {
		return pkg.Module.Dir
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(abs, "go.mod")); err == nil {
			return abs
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return ""
		}
		abs = parent
	}
}

func packageNameFromFile(path string) string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly)
	if err != nil || f.Name == nil {
		return ""
	}
	return f.Name.Name
}

func packageNameFromDir(dir, exclude string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == exclude || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		if name := packageNameFromFile(filepath.Join(dir, entry.Name())); name != "" {
			return name
		}
	}
	return ""
}

func packageErrors(pkg *packages.Package) error {
	if len(pkg.Errors) == 0 {
		return nil
	}
	var diag diagnostics.List
	for _, e := range pkg.Errors {
		msg := strings.TrimSpace(e.Error())
		diag.Errorf("%s", msg)
	}
	return diag.Err()
}

func reportWarnings(w io.Writer, diag diagnostics.List) {
	if w == nil {
		return
	}
	all := diag.All()
	sort.SliceStable(all, func(i, j int) bool {
		return diagnostics.Format(all[i]) < diagnostics.Format(all[j])
	})
	for _, d := range all {
		if d.Severity == diagnostics.SeverityWarning {
			fmt.Fprintln(w, diagnostics.Format(d))
		}
	}
}
