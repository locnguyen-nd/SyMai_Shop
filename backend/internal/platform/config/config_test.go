package config

import "testing"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":8080" || !c.CookieSecure || c.AccessTTL.Minutes() != 15 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestLoadRequiresDB(t *testing.T) {
	if _, err := Load(env(nil)); err == nil {
		t.Fatal("want error")
	}
}

func TestLoadBadBool(t *testing.T) {
	if _, err := Load(env(map[string]string{"DATABASE_URL": "x", "COOKIE_SECURE": "maybe"})); err == nil {
		t.Fatal("want error")
	}
}

func TestValidateServe(t *testing.T) {
	if err := (Config{JWTSecret: "short"}).ValidateServe(); err == nil {
		t.Fatal("want error")
	}
	if err := (Config{JWTSecret: "0123456789abcdef0123456789abcdef"}).ValidateServe(); err != nil {
		t.Fatal(err)
	}
}
