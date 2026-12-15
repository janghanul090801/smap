// Command smap generates static struct mapping code from smap registration
// declarations.
//
// Run it through go generate:
//
//	//go:generate go run github.com/janghanul090801/smap/cmd/smap
//
// Use "smap init" to create a starter smap package with a go:generate
// directive.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/janghanul090801/smap/generator"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "init":
			return runInit(args[1:])
		case "generate":
			return runGenerate(args[1:])
		case "help":
			printUsage(os.Stdout)
			return nil
		}
	}
	return runGenerate(args)
}

func runGenerate(args []string) error {
	fs := flag.NewFlagSet("smap generate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var opts generator.Options
	fs.StringVar(&opts.Dir, "dir", ".", "directory used for package loading")
	fs.StringVar(&opts.Pattern, "pattern", ".", "go/packages pattern for the declaration package")
	fs.StringVar(&opts.Output, "output", "smap_gen.go", "generated file name or path")
	fs.StringVar(&opts.Scan, "scan", "module", "call-site scan scope: module, package, or none")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: smap [generate] [flags]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Generate static struct mapping code from smap declarations.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("smap generate: unexpected arguments: %v", fs.Args())
	}

	opts.Warn = os.Stderr
	return generator.Run(opts)
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  smap [generate] [flags]   generate static mapping code")
	fmt.Fprintln(w, "  smap init [flags]         create a starter smap package")
	fmt.Fprintln(w, "  smap help                 show this message")
	fmt.Fprintln(w)
	fmt.Fprintln(w, `Run "smap generate -h" or "smap init -h" for command flags.`)
}
