package httpapi

import (
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestCodeSettingsNormalize(t *testing.T) {
	ok := []codeSettings{
		{Mode: ptr("random"), Prefix: ptr(" sale- "), Length: ptr(6)},
		{Mode: ptr("shared"), Shared: ptr(" NEWSHOP50 ")},
		{Mode: ptr("import"), Codes: []string{"A-001", " b_002 ", "x#3!"}},
		{Display: ptr("barcode")},
	}
	for i := range ok {
		if msg := ok[i].normalize(); msg != "" {
			t.Errorf("ok[%d]: %s", i, msg)
		}
	}
	if p := *ok[0].Prefix; p != "SALE-" {
		t.Errorf("prefix = %q, want SALE-", p)
	}
	if s := *ok[1].Shared; s != "NEWSHOP50" {
		t.Errorf("shared = %q", s)
	}
	if ok[2].Codes[1] != "b_002" {
		t.Errorf("imported codes are trimmed, case kept: %q", ok[2].Codes[1])
	}

	bad := map[string]codeSettings{
		"mode":           {Mode: ptr("lottery")},
		"prefix chars":   {Prefix: ptr("ลด")},
		"prefix long":    {Prefix: ptr("ABCDEFGHIJKLM")},
		"length short":   {Length: ptr(5)},
		"length long":    {Length: ptr(17)},
		"shared space":   {Shared: ptr("NEW SHOP")},
		"display":        {Display: ptr("nfc")},
		"empty import":   {Codes: []string{}},
		"thai code":      {Codes: []string{"A1", "รหัส"}},
		"comma":          {Codes: []string{"A,1"}},
		"quote":          {Codes: []string{`A"1`}},
		"too long":       {Codes: []string{strings.Repeat("A", 65)}},
		"duplicate":      {Codes: []string{"A1", "B2", "A1"}},
		"blank in list":  {Codes: []string{"A1", "  "}},
		"too many codes": {Codes: make([]string, maxPoolCodes+1)},
	}
	for name, c := range bad {
		if msg := c.normalize(); msg == "" {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRandomSpace(t *testing.T) {
	if !randomSpaceOK(6, 1000) || randomSpaceOK(6, 2_000_000) || !randomSpaceOK(10, maxPoolCodes) {
		t.Fatal("randomSpaceOK thresholds")
	}
}
