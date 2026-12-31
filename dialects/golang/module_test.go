package golang_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/diurnel/strictly/dialects/golang"
)

func TestModuleOf(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "internal", "cart")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	goMod := "// the shop\nmodule example.com/shop // main module\n\ngo 1.27\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	module := golang.ModuleOf(nested)
	if module.Root != root || module.Path != "example.com/shop" {
		t.Fatalf("got %+v, want root %s and path example.com/shop", module, root)
	}
	if got := module.PackageAt(nested); got != "example.com/shop/internal/cart" {
		t.Errorf("got package %q", got)
	}
	if got := module.PackageAt(root); got != "example.com/shop" {
		t.Errorf("got root package %q", got)
	}
	if dir, ok := module.DirOf("example.com/shop/internal/cart"); !ok || dir != nested {
		t.Errorf("got dir (%q, %v), want %q", dir, ok, nested)
	}
	if dir, ok := module.DirOf("example.com/shop"); !ok || dir != root {
		t.Errorf("got root dir (%q, %v)", dir, ok)
	}
	for _, external := range []string{"fmt", "example.com/shopping/cart", "example.com/other"} {
		assertOutside(t, module, external)
	}
}

// assertOutside checks that the module finds no directory for the import path external.
func assertOutside(t *testing.T, module golang.Module, external string) {
	t.Helper()
	if _, ok := module.DirOf(external); ok {
		t.Errorf("%s is not part of the module", external)
	}
}

func TestModuleOf_OutsideAModule(t *testing.T) {
	dir := t.TempDir()
	module := golang.ModuleOf(dir)
	if module.Path != "" {
		t.Skipf("temporary directory lives inside module %s", module.Path)
	}
	if got := module.PackageAt(dir); got != filepath.ToSlash(dir) {
		t.Errorf("got package %q, want the directory itself", got)
	}
	if _, ok := module.DirOf("example.com/shop"); ok {
		t.Error("nothing is importable outside a module")
	}
}

func TestIsSource(t *testing.T) {
	for name, want := range map[string]bool{"cart.go": true, "cart_test.go": false, "cart.md": false, "go": false} {
		assertIsSource(t, name, want)
	}
}

// assertIsSource checks whether IsSource takes the file name for source.
func assertIsSource(t *testing.T, name string, want bool) {
	t.Helper()
	if golang.IsSource(name) != want {
		t.Errorf("IsSource(%q) = %v, want %v", name, !want, want)
	}
}
