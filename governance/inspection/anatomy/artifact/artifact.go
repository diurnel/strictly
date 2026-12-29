// Package artifact is the inspection model: the normalized form of a source file, free of the
// syntax of its language, that the axioms judge.
package artifact

import (
	"iter"
	"slices"
)

// FieldSpec describes a field declared in a type.
type FieldSpec struct {
	Name      string
	Type      Reference // Structural shape of the field's declared type
	Primitive string    // Name of the declared primitive, also behind a pointer (*int => int); empty when it is not one
	Kind      FieldKind // How the field is declared: with an exported name, with an unexported name or embedded
	At        Location
}

// FieldKind says how a field is declared. An embedded field has no name of its own: it is known
// by the name of its type, and what it exposes is decided by the embedded type.
type FieldKind string

// Ways of declaring a field.
const (
	FieldExported   FieldKind = "EXPORTED"   // With a name of its own, visible outside the package
	FieldUnexported FieldKind = "UNEXPORTED" // With a name of its own, visible only inside the package
	FieldEmbedded   FieldKind = "EMBEDDED"   // Without a name of its own (embedded field)
)

// IsExported reports whether the field has a name of its own visible outside the package.
func (k FieldKind) IsExported() bool {
	return k == FieldExported
}

// IsEmbedded reports whether the field is embedded, without a name of its own.
func (k FieldKind) IsEmbedded() bool {
	return k == FieldEmbedded
}

// Fields are the direct possessions of a type, in the order they were declared.
type Fields []FieldSpec

// All walks the fields in declaration order.
func (f Fields) All() iter.Seq[FieldSpec] {
	return slices.Values(f)
}

// Named returns the field declared with the given name.
func (f Fields) Named(name string) (FieldSpec, bool) {
	at := slices.IndexFunc(f, func(field FieldSpec) bool { return field.Name == name })
	if at < 0 {
		return FieldSpec{}, false
	}
	return f[at], true
}

// anyEmbedded reports whether any embedded field satisfies the condition.
func (f Fields) anyEmbedded(matches func(FieldSpec) bool) bool {
	return slices.ContainsFunc(f, func(field FieldSpec) bool { return field.Kind.IsEmbedded() && matches(field) })
}

// Names returns a quick index of the name of each field.
func (f Fields) Names() map[string]bool {
	names := make(map[string]bool, len(f))
	for _, field := range f {
		names[field.Name] = true
	}
	return names
}

// TypeSpec describes a declared type: its name, its visibility, where it is and what it is.
type TypeSpec struct {
	Name       string
	IsExported bool       // Visible outside the package
	Definition Definition // What the type is: the underlying shape, the type parameters and the possessions
	LineCount  int        // Lines of code of the declaration (ncloc): comments and blank lines are left out
	At         Location
}

// Definition is what a declared type is: a structure/class with its direct possessions (fields),
// an interface with its methods, or a defined type/alias over another type.
type Definition struct {
	Underlying Reference  // Shape of the underlying type (STRUCT, COLLECTION, NAMED or OPAQUE)
	IsAlias    bool       // true for a transparent alias (e.g. type Items = []Item)
	Parameters Parameters // Type parameters of a generic type (type Stack[T any])
	Fields     Fields
	Methods    Methods // Methods declared by an interface
}

// fieldCount returns how many fields the definition declares, embedded ones included.
func (d Definition) fieldCount() int {
	return len(d.Fields)
}

// embedsAny reports whether any embedded field satisfies the condition.
func (d Definition) embedsAny(matches func(FieldSpec) bool) bool {
	return d.Fields.anyEmbedded(matches)
}

// field returns the direct possession with the given name.
func (d Definition) field(name string) (FieldSpec, bool) {
	return d.Fields.Named(name)
}

// fieldNames returns a quick index of the direct possessions.
func (d Definition) fieldNames() map[string]bool {
	return d.Fields.Names()
}

// allFields walks the direct possessions in declaration order.
func (d Definition) allFields() iter.Seq[FieldSpec] {
	return d.Fields.All()
}

// allMethods walks the methods declared by an interface.
func (d Definition) allMethods() iter.Seq[MethodSpec] {
	return d.Methods.All()
}

// adopting returns the definition with the fields of another (e.g. type Special Cart).
func (d Definition) adopting(inner Definition) Definition {
	d.Fields = inner.Fields
	return d
}

// asReceiver returns the type as the receiver of the methods it declares, with its type parameters.
func (t TypeSpec) asReceiver() Receiver {
	return Receiver{Type: t.Name, Parameters: t.Definition.Parameters}
}

// FieldCount returns how many fields the type declares, embedded ones included.
func (t TypeSpec) FieldCount() int {
	return t.Definition.fieldCount()
}

// EmbedsAny reports whether any embedded field of the type satisfies the condition.
func (t TypeSpec) EmbedsAny(matches func(FieldSpec) bool) bool {
	return t.Definition.embedsAny(matches)
}

// AllFields walks the direct possessions of the type.
func (t TypeSpec) AllFields() iter.Seq[FieldSpec] {
	return t.Definition.allFields()
}

// Field returns the direct possession with the given name.
func (t TypeSpec) Field(name string) (FieldSpec, bool) {
	return t.Definition.field(name)
}

// FieldNames returns a quick index of the direct possessions of the type.
func (t TypeSpec) FieldNames() map[string]bool {
	return t.Definition.fieldNames()
}

// MethodSpec describes a method declared by an interface: it has no body, only what it returns.
type MethodSpec struct {
	Name   string
	Result Reference // Shape of the first returned value
}

// Methods are the methods declared by an interface.
type Methods []MethodSpec

// All walks the methods in declaration order.
func (m Methods) All() iter.Seq[MethodSpec] {
	return slices.Values(m)
}

// AllMethods walks the methods the type declares as an interface.
func (t TypeSpec) AllMethods() iter.Seq[MethodSpec] {
	return t.Definition.allMethods()
}

// VariableSpec describes a package-level variable.
type VariableSpec struct {
	Name string
	Type Reference // Shape of the type, written or inferred from the initial value
	At   Location
}

// Variables are the package-level variables declared in an Artifact.
type Variables []VariableSpec

// All walks the variables in declaration order.
func (v Variables) All() iter.Seq[VariableSpec] {
	return slices.Values(v)
}

// Types are the types declared in an Artifact.
type Types []TypeSpec

// All walks the types in declaration order.
func (t Types) All() iter.Seq[TypeSpec] {
	return slices.Values(t)
}

// Named returns the type declared with the given name.
func (t Types) Named(name string) (TypeSpec, bool) {
	at := slices.IndexFunc(t, func(spec TypeSpec) bool { return spec.Name == name })
	if at < 0 {
		return TypeSpec{}, false
	}
	return t[at], true
}

// Import records an imported package and the optional local name given to it.
type Import struct {
	Alias string
	Path  string
}

// Imports are the packages imported by an Artifact.
type Imports []Import

// All walks the imported packages in declaration order.
func (i Imports) All() iter.Seq[Import] {
	return slices.Values(i)
}

// pathBehind returns the path of the package the file cites by the given local name.
func (i Imports) pathBehind(qualifier string, declared packageNames) (string, bool) {
	at := slices.IndexFunc(i, func(imported Import) bool {
		return imported.localName(declared[imported.Path]) == qualifier
	})
	if at < 0 {
		return "", false
	}
	return i[at].Path, true
}

// Artifact is the Aggregate Root that represents a normalized unit of code.
type Artifact struct {
	Path        string
	Package     string   // Identity of the package inside the Project (e.g. import path)
	PackageName string   // Declared name of the package
	Role        Role     // What the file is to the project
	Contents    Contents // What the file imports and declares
}

// Role says what a file is to the project: written by a program or by someone on the project,
// a test or code the project ships.
type Role struct {
	Generated bool // Written by a program, not by someone on the project
	Test      bool // Test file
}

// counted reports whether the file counts toward the size of its package and of its types: written
// by someone on the project and not a test.
func (r Role) counted() bool {
	return !r.Generated && !r.Test
}

// Contents is what a file imports and declares: imported packages, types, package-level variables
// and behaviors.
type Contents struct {
	Imports   Imports
	Types     Types
	Variables Variables
	Behaviors Behaviors
}

// allImports walks the imported packages in declaration order.
func (c Contents) allImports() iter.Seq[Import] {
	return c.Imports.All()
}

// allTypes walks the declared types in declaration order.
func (c Contents) allTypes() iter.Seq[TypeSpec] {
	return c.Types.All()
}

// allVariables walks the package-level variables in declaration order.
func (c Contents) allVariables() iter.Seq[VariableSpec] {
	return c.Variables.All()
}

// allBehaviors walks the behaviors in declaration order.
func (c Contents) allBehaviors() iter.Seq[Behavior] {
	return c.Behaviors.All()
}

// fieldsOwnedBy returns a quick index of the direct possessions of a type declared in the file.
func (c Contents) fieldsOwnedBy(typeName string) map[string]bool {
	owner, _ := c.Types.Named(typeName)
	return owner.FieldNames()
}

// fluentMethods returns a quick index of the Fluent Interface methods declared in the file.
func (c Contents) fluentMethods() map[string]bool {
	return c.Behaviors.FluentMethods()
}

// importedAs returns the path of the package the file cites by the given local name.
func (c Contents) importedAs(qualifier string, declared packageNames) (string, bool) {
	return c.Imports.pathBehind(qualifier, declared)
}

// IsGenerated reports whether the file was written by a program, and not by someone on the project.
func (a *Artifact) IsGenerated() bool {
	return a.Role.Generated
}

// counted reports whether the file counts toward the size of its package and of its types.
func (a *Artifact) counted() bool {
	return a.Role.counted()
}

// AllVariables walks the package-level variables declared in the Artifact.
func (a *Artifact) AllVariables() iter.Seq[VariableSpec] {
	return a.Contents.allVariables()
}

// AllImports walks the packages imported by the Artifact.
func (a *Artifact) AllImports() iter.Seq[Import] {
	return a.Contents.allImports()
}

// AllTypes walks the types declared in the Artifact.
func (a *Artifact) AllTypes() iter.Seq[TypeSpec] {
	return a.Contents.allTypes()
}

// AllBehaviors walks the behaviors declared in the Artifact.
func (a *Artifact) AllBehaviors() iter.Seq[Behavior] {
	return a.Contents.allBehaviors()
}

// FieldsOwnedBy returns a quick index of the direct possessions of a type.
func (a *Artifact) FieldsOwnedBy(typeName string) map[string]bool {
	return a.Contents.fieldsOwnedBy(typeName)
}

// FluentMethods returns a quick index of the Fluent Interface methods declared in the Artifact.
func (a *Artifact) FluentMethods() map[string]bool {
	return a.Contents.fluentMethods()
}

// Origin returns the identity of a type from another package cited by the Reference: the import
// path of the package and the name of the type. False when the Reference does not name a
// qualified type or the package is not imported by the Artifact.
func (a *Artifact) Origin(ref Reference) (Identity, bool) {
	if !ref.IsNamed() || ref.Qualifier == "" {
		return Identity{}, false
	}
	importPath, found := a.importedAs(ref.Qualifier, nil)
	return Identity{Package: importPath, Name: ref.Name}, found
}

// importedAs returns the path of the package the Artifact cites by the given local name.
func (a *Artifact) importedAs(qualifier string, declared packageNames) (string, bool) {
	return a.Contents.importedAs(qualifier, declared)
}
