// Package naming judges the axiom calisthenics/no-abbreviations: declared names are written
// in full.
package naming

import (
	"strings"
	"unicode"
)

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/no-abbreviations"

// DefaultLength is the shortest name accepted without being on the allowed list.
const DefaultLength = 3

// words is a set of lowercase words.
type words map[string]bool

// with returns the set with the given words added, in lowercase.
func (w words) with(added []string) words {
	grown := make(words, len(w)+len(added))
	for word := range w {
		grown[word] = true
	}
	for _, word := range added {
		grown[strings.ToLower(word)] = true
	}
	return grown
}

// shortWords are the short names that are whole words or universally used acronyms.
var shortWords = words{
	"id": true, "ok": true, "io": true, "ip": true, "os": true, "db": true, "to": true, "of": true,
	"at": true, "in": true, "on": true, "by": true, "is": true, "as": true, "up": true, "go": true,
	"no": true, "or": true, "do": true,
}

// abbreviations are the known abbreviations, each with the word it shortens.
var abbreviations = map[string]string{
	"cfg": "configuration", "conf": "configuration", "msg": "message", "req": "request",
	"resp": "response", "tmp": "temporary", "buf": "buffer", "str": "string", "num": "number",
	"idx": "index", "cnt": "count", "mgr": "manager", "svc": "service", "srv": "server",
	"impl": "implementation", "util": "utility", "utils": "utilities", "btn": "button",
	"usr": "user", "pwd": "password", "addr": "address", "calc": "calculate", "desc": "description",
	"dst": "destination", "src": "source", "fn": "function", "obj": "object", "val": "value",
	"ptr": "pointer", "arr": "array", "elem": "element", "prev": "previous", "curr": "current",
	"cur": "current", "param": "parameter", "params": "parameters", "args": "arguments",
	"attr": "attribute", "attrs": "attributes", "ret": "result", "acc": "accumulator",
	"pkg": "package", "proc": "process", "ctrl": "control",
}

// Glossary governs which names are accepted: the minimum length, what the project allows and what
// it forbids beyond the known abbreviations.
type Glossary struct {
	minLength int
	allowed   words
	forbidden words
}

// Adopt sets the Glossary: the minimum length of a name and the words the project adds
// to the allowed and to the forbidden ones.
func Adopt(minLength int, allowed, forbidden []string) Glossary {
	if minLength <= 0 {
		minLength = DefaultLength
	}
	return Glossary{
		minLength: minLength,
		allowed:   shortWords.with(allowed),
		forbidden: words{}.with(forbidden),
	}
}

// verdict is what the Glossary says of a name: the refused word and the reason, or nothing.
type verdict struct {
	word   string
	reason string
}

// judge returns the first objection to a name: too short, or with an abbreviated word.
func (g Glossary) judge(name string) (verdict, bool) {
	whole := strings.ToLower(name)
	if g.allowed[whole] {
		return verdict{}, false
	}
	if len([]rune(name)) < g.minLength {
		return verdict{word: name, reason: "is too short to say what it holds"}, true
	}
	return g.refuseAny(wordsOf(name))
}

// refuseAny returns the objection to the first refused word among those of a name.
func (g Glossary) refuseAny(written []string) (verdict, bool) {
	if len(written) == 0 {
		return verdict{}, false
	}
	if objection, refused := g.refuse(written[0]); refused {
		return objection, true
	}
	return g.refuseAny(written[1:])
}

// refuse returns the objection to an abbreviated word the project did not allow.
func (g Glossary) refuse(word string) (verdict, bool) {
	if g.allowed[word] {
		return verdict{}, false
	}
	if full, known := abbreviations[word]; known {
		return verdict{word: word, reason: "abbreviates '" + full + "'"}, true
	}
	if g.forbidden[word] {
		return verdict{word: word, reason: "is an abbreviation the project forbids"}, true
	}
	return verdict{}, false
}

// wordsOf splits a name into its words, in lowercase: orderID => order, id;
// HTTPServer => http, server; max_len => max, len.
func wordsOf(name string) []string {
	var found []string
	runes := []rune(name)
	start := 0
	for at := 1; at < len(runes); at++ {
		found, start = cut(found, runes, start, at)
	}
	return appendWord(found, runes[start:])
}

// cut closes the word that ends where another begins, and returns where the next one begins.
func cut(found []string, runes []rune, start, at int) ([]string, int) {
	if !startsWord(runes, at) {
		return found, start
	}
	return appendWord(found, runes[start:at]), at
}

// appendWord appends the word, without separators and in lowercase, when anything is left.
func appendWord(found []string, written []rune) []string {
	word := strings.ToLower(strings.Trim(string(written), "_"))
	if word == "" {
		return found
	}
	return append(found, word)
}

// startsWord reports whether a word begins at the given position: after a separator, at an
// uppercase letter that follows a lowercase letter or a digit, or at the last uppercase letter
// of an acronym (the S of HTTPServer).
func startsWord(runes []rune, at int) bool {
	previous, current := runes[at-1], runes[at]
	if previous == '_' {
		return current != '_'
	}
	if !unicode.IsUpper(current) {
		return false
	}
	if !unicode.IsUpper(previous) {
		return true
	}
	return at+1 < len(runes) && unicode.IsLower(runes[at+1])
}
