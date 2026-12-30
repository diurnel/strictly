package golang

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Module is the Go module a directory belongs to. It gives every package of the project
// an identity (its import path) and tells project packages apart from external libraries.
type Module struct {
	Root string // Directory that holds go.mod; empty outside a module
	Path string // Module path declared in go.mod; empty outside a module
}

// ModuleOf finds the module that owns an absolute directory by walking up to the nearest go.mod.
func ModuleOf(dir string) Module {
	if path, found := declaredModulePath(filepath.Join(dir, "go.mod")); found {
		return Module{Root: dir, Path: path}
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return Module{}
	}
	return ModuleOf(parent)
}

// PackageAt returns the import path of the package in a directory of the module.
// Outside a module the directory itself is the only identity available.
func (m Module) PackageAt(dir string) string {
	if m.Path == "" {
		return filepath.ToSlash(dir)
	}
	rel, err := filepath.Rel(m.Root, dir)
	if err != nil || rel == "." {
		return m.Path
	}
	return m.Path + "/" + filepath.ToSlash(rel)
}

// DirOf returns the directory of an import path, when the module declares that package.
func (m Module) DirOf(importPath string) (string, bool) {
	if m.Path == "" {
		return "", false
	}
	if importPath == m.Path {
		return m.Root, true
	}
	rel, inside := strings.CutPrefix(importPath, m.Path+"/")
	if !inside {
		return "", false
	}
	return filepath.Join(m.Root, filepath.FromSlash(rel)), true
}

func declaredModulePath(goMod string) (string, bool) {
	raw, err := os.ReadFile(goMod)
	if err != nil {
		return "", false
	}
	lines := strings.Split(string(raw), "\n")
	directive := slices.IndexFunc(lines, declaresModule)
	if directive < 0 {
		return "", false
	}
	return strings.Trim(strings.Fields(lines[directive])[1], "\"`"), true
}

func declaresModule(line string) bool {
	fields := strings.Fields(line)
	return len(fields) >= 2 && fields[0] == "module"
}

// IsSource reports whether a file name is Go source other than a test.
func IsSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !IsTest(name)
}

// IsTest reports whether a file name is a Go test file.
func IsTest(name string) bool {
	return strings.HasSuffix(name, "_test.go")
}

// externalTestSuffix ends the name of the package a directory may hold next to its own, for
// tests that see only what the package exports.
const externalTestSuffix = "_test"

// PackageOf returns the identity of the package a source file of the directory declares. The
// external test package of a directory (package cart_test) is a package of its own: it may
// declare the same names as the package it tests.
func (m Module) PackageOf(dir string, source *artifact.Artifact) string {
	if strings.HasSuffix(source.PackageName, externalTestSuffix) {
		return m.PackageAt(dir) + externalTestSuffix
	}
	return m.PackageAt(dir)
}
