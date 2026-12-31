package naming

import (
	"strings"
	"testing"
)

func TestWordsOf(t *testing.T) {
	tests := map[string]string{
		"order":       "order",
		"orderID":     "order id",
		"HTTPServer":  "http server",
		"max_len":     "max len",
		"__private__": "private",
		"URL":         "url",
		"parseURL2x":  "parse url2x",
		"A":           "a",
		"":            "",
	}
	for name, want := range tests {
		assertWords(t, name, want)
	}
}

// assertWords checks that the words of name, joined by a space, read want.
func assertWords(t *testing.T, name, want string) {
	t.Helper()
	if got := strings.Join(wordsOf(name), " "); got != want {
		t.Errorf("%q: got %q, want %q", name, got, want)
	}
}

func TestGlossary_Judge(t *testing.T) {
	glossary := Adopt(0, []string{"tx", "Cfg"}, []string{"qty"})
	tests := map[string]string{
		"order":     "",
		"id":        "",
		"tx":        "",
		"x":         "too short",
		"fs":        "too short",
		"userCfg":   "",
		"usrConfig": "abbreviates 'user'",
		"itemQty":   "forbids",
		"Quantity":  "",
	}
	for name, want := range tests {
		assertJudged(t, glossary, name, want)
	}
}

// assertJudged checks that the glossary refuses name with a reason holding want, or admits it
// when want is empty.
func assertJudged(t *testing.T, glossary Glossary, name, want string) {
	t.Helper()
	objection, refused := glossary.judge(name)
	if refused != (want != "") || !strings.Contains(objection.reason, want) {
		t.Errorf("%q: got (%q, %v), want a reason containing %q", name, objection.reason, refused, want)
	}
}
