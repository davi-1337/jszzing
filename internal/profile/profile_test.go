package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAppliesDefaults(t *testing.T) {
	path := writeProfile(t, `
name: smoke
`)

	p, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if p.Target.TimeoutMS != DefaultTimeoutMS {
		t.Fatalf("timeout default = %d, want %d", p.Target.TimeoutMS, DefaultTimeoutMS)
	}
	if p.Coverage.Mode != CoverageSanitizerPCGuard {
		t.Fatalf("coverage default = %q", p.Coverage.Mode)
	}
	if len(p.Campaign.Generators) == 0 || len(p.Campaign.Mutators) == 0 {
		t.Fatalf("campaign defaults were not populated")
	}
}

func TestLoadRejectsUnknownGenerator(t *testing.T) {
	path := writeProfile(t, `
name: bad
campaign:
  generators: ["numeric", "missing"]
`)

	_, err := Load(path)
	if err == nil {
		t.Fatal("Load succeeded, want error")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("error %q does not mention bad generator", err)
	}
}

func writeProfile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
