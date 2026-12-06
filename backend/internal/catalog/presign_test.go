package catalog

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func testR2() R2Config {
	return R2Config{AccountID: "acc", Bucket: "bkt", AccessKeyID: "AKIDEXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
}

func TestPresignPut_Deterministic(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	a, err := testR2().PresignPut("p/1/x-400.webp", "image/webp", now, PresignTTL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := testR2().PresignPut("p/1/x-400.webp", "image/webp", now, PresignTTL)
	if a != b {
		t.Fatal("not deterministic")
	}
	u, err := url.Parse(a)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "acc.r2.cloudflarestorage.com" || u.Path != "/bkt/p/1/x-400.webp" {
		t.Fatalf("url=%s", a)
	}
	q := u.Query()
	if q.Get("X-Amz-Expires") != "300" || q.Get("X-Amz-Date") != "20261206T030000Z" ||
		q.Get("X-Amz-Credential") != "AKIDEXAMPLE/20261206/auto/s3/aws4_request" ||
		q.Get("X-Amz-SignedHeaders") != "content-type;host" || len(q.Get("X-Amz-Signature")) != 64 {
		t.Fatalf("query=%v", q)
	}
	if strings.Contains(a, "wJalr") {
		t.Fatal("secret leaked")
	}
}

func TestPresignPut_SignatureVaries(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	base, _ := testR2().PresignPut("k.webp", "image/webp", now, PresignTTL)
	other, _ := testR2().PresignPut("k2.webp", "image/webp", now, PresignTTL)
	ct, _ := testR2().PresignPut("k.webp", "image/png", now, PresignTTL)
	later, _ := testR2().PresignPut("k.webp", "image/webp", now.Add(time.Second), PresignTTL)
	sig := func(s string) string { u, _ := url.Parse(s); return u.Query().Get("X-Amz-Signature") }
	for _, o := range []string{other, ct, later} {
		if sig(o) == sig(base) {
			t.Fatal("signature must change with key/content-type/time")
		}
	}
	c2 := testR2()
	c2.SecretKey = "different"
	d, _ := c2.PresignPut("k.webp", "image/webp", now, PresignTTL)
	if sig(d) == sig(base) {
		t.Fatal("signature must depend on secret")
	}
}

func TestPresignPut_Unconfigured(t *testing.T) {
	if _, err := (R2Config{}).PresignPut("k", "image/webp", time.Now(), PresignTTL); err == nil {
		t.Fatal("want error")
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Sữa Mẹ Đẹp 900g": "sua-me-dep-900g", "  Bỉm  Bobby!! ": "bim-bobby", "ĐƯỜNG": "duong", "!!!": "", "a/b_c": "a-b-c",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q)=%q want %q", in, got, want)
		}
	}
	if got := uniqueSlug("a", map[string]bool{"a": true, "a-2": true}); got != "a-3" {
		t.Fatal(got)
	}
}
