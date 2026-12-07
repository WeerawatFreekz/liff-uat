package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// The console joins these lists: a null took the whole page down.
func TestConsoleInterpretationHasNoNullLists(t *testing.T) {
	for _, raw := range []string{
		`{"keywords":["สตาร์บัคส์"],"related":null,"category":"","phase":""}`,
		`{"keywords":null,"related":[],"category":"food","phase":"","intent":"browse"}`,
		`not json`,
	} {
		b, err := json.Marshal(consoleInterpretation([]byte(raw)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "null") {
			t.Errorf("%s: %s", raw, b)
		}
	}
}
