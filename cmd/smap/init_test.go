package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janghanul090801/smap"
)

func TestInitProjectCreatesStarter(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer

	if err := initProject(initOptions{Dir: dir}, &out); err != nil {
		t.Fatalf("initProject: %v", err)
	}

	target := filepath.Join(dir, "smap", "smap.go")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read starter: %v", err)
	}
	source := string(data)
	for _, want := range []string{
		"//go:generate go run " + smap.ImportPath + "/cmd/smap",
		"package smap",
		"smap.RegisterFieldPath",
	} {
		if !strings.Contains(source, want) {
			t.Errorf("starter does not contain %q\n%s", want, source)
		}
	}
	if !strings.Contains(out.String(), target) {
		t.Errorf("output does not mention %s\n%s", target, out.String())
	}

	toolsPath := filepath.Join(dir, "smap", "tools.go")
	tools, err := os.ReadFile(toolsPath)
	if err != nil {
		t.Fatalf("read tools file: %v", err)
	}
	for _, want := range []string{
		"//go:build tools",
		"package smap",
		`_ "` + smap.ImportPath + `/generator"`,
	} {
		if !strings.Contains(string(tools), want) {
			t.Errorf("tools file does not contain %q\n%s", want, tools)
		}
	}
}

func TestInitProjectKeepsExistingToolsFile(t *testing.T) {
	dir := t.TempDir()
	smapDir := filepath.Join(dir, "smap")
	if err := os.MkdirAll(smapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	toolsPath := filepath.Join(smapDir, "tools.go")
	const existing = `//go:build tools

package smap

import _ "example.com/other/tool"
`
	if err := os.WriteFile(toolsPath, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := initProject(initOptions{Dir: dir}, &bytes.Buffer{}); err != nil {
		t.Fatalf("initProject: %v", err)
	}

	data, err := os.ReadFile(toolsPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != existing {
		t.Errorf("existing tools.go was overwritten\n%s", data)
	}
}

func TestInitProjectDetectsExistingPackageName(t *testing.T) {
	dir := t.TempDir()
	smapDir := filepath.Join(dir, "smap")
	if err := os.MkdirAll(smapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(smapDir, "doc.go"), []byte("package domainmap\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := initProject(initOptions{Dir: dir}, &bytes.Buffer{}); err != nil {
		t.Fatalf("initProject: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(smapDir, "smap.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "package domainmap") {
		t.Errorf("starter did not use existing package name\n%s", data)
	}
}

func TestInitProjectRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	smapDir := filepath.Join(dir, "smap")
	if err := os.MkdirAll(smapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(smapDir, "smap.go")
	if err := os.WriteFile(target, []byte("package smap\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := initProject(initOptions{Dir: dir}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected an overwrite error")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := initProject(initOptions{Dir: dir, Force: true}, &bytes.Buffer{}); err != nil {
		t.Fatalf("initProject with force: %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "//go:generate") {
		t.Errorf("force did not overwrite starter\n%s", data)
	}
}

func TestRunInitRejectsUnexpectedArguments(t *testing.T) {
	if err := runInit([]string{"extra"}); err == nil {
		t.Fatal("expected an unexpected argument error")
	}
}

func TestRunInitRejectsRemovedFlags(t *testing.T) {
	for _, flag := range []string{"-mapping", "-package", "-file", "-smap-path"} {
		if err := runInit([]string{flag, "value"}); err == nil {
			t.Errorf("expected %s to be rejected", flag)
		}
	}
}
