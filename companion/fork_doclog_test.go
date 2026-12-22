package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func Test_ENG_12_SessionLogHoldsNoSecret(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("documentsDir is the real Documents folder")
	}
	engConfig(t)
	secrets := []string{"dev-bridge-secret-1", "provider-secret-12", "eleven-secret-123", "hugging-secret-1234"}
	updateConfig(func(c *Config) {
		c.DevBridgeToken, c.Providers[0].APIKey, c.ElevenLabsKey, c.HFToken = secrets[0], secrets[1], secrets[2], secrets[3]
	})
	docs := t.TempDir()
	t.Setenv("VICENET_DOCS", docs)
	oldDir, oldSession := docDir, docSession
	initDocLog()
	t.Cleanup(func() {
		closeDocLog()
		docDir, docSession = oldDir, oldSession
	})
	b, err := os.ReadFile(filepath.Join(docDir, docSession+"-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range secrets {
		if bytes.Contains(b, []byte(s)) {
			t.Errorf("%q is in the log", s)
		}
	}
	if !strings.HasPrefix(docDir, docs) {
		t.Fatalf("log folder %s is outside the test's", docDir)
	}
}
