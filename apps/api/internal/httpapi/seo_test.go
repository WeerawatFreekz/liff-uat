package httpapi

import (
	"bytes"
	"strings"
	"testing"
)

func TestSEOHead(t *testing.T) {
	v := seoView{SiteURL: "https://app.example.com", seoSettings: seoSettings{Title: `A "b" </title><script>x</script>`, Description: `d" onload="x`}}
	var b bytes.Buffer
	if err := seoHead.Execute(&b, v); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{`content="https://app.example.com/og.png"`, `<link rel="canonical" href="https://app.example.com/">`, `content="noindex"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
	for _, bad := range []string{"<script", `" onload`, "ZgotmplZ"} {
		if strings.Contains(got, bad) {
			t.Errorf("%s in\n%s", bad, got)
		}
	}
	v.Indexed, v.ImageURL = true, "https://img.example.com/a.jpg"
	b.Reset()
	_ = seoHead.Execute(&b, v)
	if got = b.String(); strings.Contains(got, "noindex") || !strings.Contains(got, `content="https://img.example.com/a.jpg"`) {
		t.Error(got)
	}
}

func TestSEOClean(t *testing.T) {
	in := seoSettings{Title: " SLUXPOP \n x ", Description: "d", GoogleVerification: `<meta name="google-site-verification" content="abcDEF_123-456" />`}
	if msg := in.clean(); msg != "" || in.Title != "SLUXPOP x" || in.GoogleVerification != "abcDEF_123-456" {
		t.Errorf("%q %+v", msg, in)
	}
	for _, bad := range []seoSettings{{Description: "d"}, {Title: "t"}, {Title: "t", Description: "d", GoogleVerification: "a b"}} {
		if bad.clean() == "" {
			t.Errorf("taken: %+v", bad)
		}
	}
}
