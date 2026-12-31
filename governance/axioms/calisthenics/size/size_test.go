package size_test

import (
	"fmt"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/size"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

func fileOf(path string, behaviors ...artifact.Behavior) *artifact.Artifact {
	return declaring(path, nil, behaviors...)
}

// declaring returns a file of the package shop that declares the given types and behaviors.
func declaring(path string, types artifact.Types, behaviors ...artifact.Behavior) *artifact.Artifact {
	return &artifact.Artifact{Path: path, Package: "example.com/shop", PackageName: "shop", Contents: artifact.Contents{Types: types, Behaviors: behaviors}}
}

func TestDetect(t *testing.T) {
	cart := declaring("shop/cart.go", artifact.Types{{Name: "Cart", LineCount: 5}, {Name: "Item", LineCount: 4}}, artifact.Behavior{Name: "Add", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Body: artifact.Body{Lines: 30}})
	more := fileOf("shop/more.go",
		artifact.Behavior{Name: "Total", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Body: artifact.Body{Lines: 20}},
		artifact.Behavior{Name: "Helper", Body: artifact.Body{Lines: 400}},
	)
	test := fileOf("shop/cart_test.go", artifact.Behavior{Name: "Fake", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Body: artifact.Body{Lines: 90}})
	test.Role = artifact.Role{Test: true}
	project := artifact.Assemble([]*artifact.Artifact{cart, more, test})

	found := size.Detect(size.Allow(size.Maximums{}), project, cart)
	if len(found) != 0 {
		t.Errorf("default limits: got %+v, want nothing for a type with its methods at 55 lines", found)
	}
	t.Run("SIZE-03 the default limit reports a type at 101 lines of code and not one at 100", func(t *testing.T) {
		long := declaring("shop/long.go", artifact.Types{{Name: "Long", LineCount: 5}, {Name: "Even", LineCount: 5}},
			artifact.Behavior{Name: "Fill", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Long"}}, Body: artifact.Body{Lines: 96}},
			artifact.Behavior{Name: "Fill", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Even"}}, Body: artifact.Body{Lines: 95}},
		)
		reported := size.Detect(size.Allow(size.Maximums{}), artifact.Assemble([]*artifact.Artifact{long}), long)
		if len(reported) != 1 || reported[0].Guidance() != "type 'Long' with its methods has 101 lines (max 100); split it along its responsibilities" {
			t.Errorf("got %+v, want only the type Long, at 101 lines", reported)
		}
	})

	found = size.Detect(size.Allow(size.Maximums{Lines: 100, Files: 1}), project, cart)
	if len(found) != 1 || found[0].Guidance() != "package 'shop' has 2 files (max 1); split it along its responsibilities" {
		t.Errorf("one file per package: got %+v, want the package, reported in its first file", found)
	}
	if found := size.Detect(size.Allow(size.Maximums{Lines: 100, Files: 1}), project, more); len(found) != 0 {
		t.Errorf("the package is reported once, got %+v in its second file", found)
	}
	if size.Detect(size.Allow(size.Maximums{}), nil, nil) != nil {
		t.Error("a nil artifact has no breach")
	}
}

func TestDetect_ReportsTheLinesOfCodeOfAType(t *testing.T) {
	t.Run("SIZE-09 a type past max_lines is reported with its lines of code and the limit", func(t *testing.T) {
		cart := declaring("shop/cart.go", artifact.Types{{Name: "Cart", LineCount: 5}}, artifact.Behavior{Name: "Add", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Body: artifact.Body{Lines: 7}})
		found := size.Detect(size.Allow(size.Maximums{Lines: 10}), artifact.Assemble([]*artifact.Artifact{cart}), cart)
		want := "type 'Cart' with its methods has 12 lines (max 10); split it along its responsibilities"
		if len(found) != 1 || found[0].Guidance() != want {
			t.Errorf("got %+v, want %q", found, want)
		}
	})
}

// packageOf returns a package shop with the given number of files, none of them a test or generated.
func packageOf(files int) []*artifact.Artifact {
	arts := make([]*artifact.Artifact, 0, files)
	for i := range files {
		arts = append(arts, fileOf(fmt.Sprintf("shop/f%02d.go", i)))
	}
	return arts
}

func TestDetect_JudgesAPackageByTheDefaultNumberOfFiles(t *testing.T) {
	t.Run("SIZE-04 without max_files a package with 11 files is reported", func(t *testing.T) {
		crowded := packageOf(11)
		found := size.Detect(size.Allow(size.Maximums{}), artifact.Assemble(crowded), crowded[0])
		want := "package 'shop' has 11 files (max 10); split it along its responsibilities"
		if len(found) != 1 || found[0].Guidance() != want {
			t.Errorf("got %+v, want %q", found, want)
		}
	})
	t.Run("SIZE-04 without max_files a package with 10 files is not reported", func(t *testing.T) {
		even := packageOf(10)
		if found := size.Detect(size.Allow(size.Maximums{}), artifact.Assemble(even), even[0]); len(found) != 0 {
			t.Errorf("got %+v, want nothing for a package with 10 files", found)
		}
	})
}

func TestDetect_CountsTheMethodsOfTheWholePackage(t *testing.T) {
	cart := declaring("shop/cart.go", artifact.Types{{Name: "Cart", LineCount: 3}})
	more := fileOf("shop/more.go", artifact.Behavior{Name: "Add", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Body: artifact.Body{Lines: 8}})
	test := fileOf("shop/cart_test.go", artifact.Behavior{Name: "Fake", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Body: artifact.Body{Lines: 40}})
	test.Role = artifact.Role{Test: true}
	generated := fileOf("shop/stub.go", artifact.Behavior{Name: "Stub", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Body: artifact.Body{Lines: 40}})
	generated.Role = artifact.Role{Generated: true}
	want := "type 'Cart' with its methods has 11 lines (max 10); split it along its responsibilities"

	t.Run("SIZE-06 a method declared in another file of the package counts", func(t *testing.T) {
		found := size.Detect(size.Allow(size.Maximums{Lines: 10}), artifact.Assemble([]*artifact.Artifact{cart, more}), cart)
		if len(found) != 1 || found[0].Guidance() != want {
			t.Errorf("got %+v, want %q", found, want)
		}
	})
	t.Run("SIZE-06 methods declared in a test file or in a generated file do not count", func(t *testing.T) {
		found := size.Detect(size.Allow(size.Maximums{Lines: 10}), artifact.Assemble([]*artifact.Artifact{cart, more, test, generated}), cart)
		if len(found) != 1 || found[0].Guidance() != want {
			t.Errorf("got %+v, want %q", found, want)
		}
	})
}
