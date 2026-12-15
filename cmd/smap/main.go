// Command smap generates static struct mapping code from smap registration
// declarations.
//
// Run it through go generate:
//
//	//go:generate go run github.com/janghanul090801/smap/cmd/smap
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/janghanul090801/smap"
	"github.com/janghanul090801/smap/generator"
)

func main() {
	var (
		dir      string
		pattern  string
		output   string
		scan     string
		smapPath string
	)
	flag.StringVar(&dir, "dir", ".", "directory used for package loading")
	flag.StringVar(&pattern, "pattern", ".", "go/packages pattern for the declaration package")
	flag.StringVar(&output, "output", "smap_gen.go", "generated file name or path")
	flag.StringVar(&scan, "scan", "module", "call-site scan scope: module, package, or none")
	flag.StringVar(&smapPath, "smap-path", smap.ImportPath, "smap library import path")
	flag.Parse()

	err := generator.Run(generator.Options{
		Dir:      dir,
		Pattern:  pattern,
		Output:   output,
		Scan:     scan,
		SmapPath: smapPath,
		Warn:     os.Stderr,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
