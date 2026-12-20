package pipely

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	// Older versions saved repo, branch and a pipeline selection. Those keys
	// are ignored now that fetched data lives in the cache.
	legacy := `{"org":"TestOrg","project":"TestProject","pat":"test-pat","repo":"TestRepo","branch":"main","pipelines":[{"id":1,"name":"Pipeline1"}]}`
	tmpFile := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(tmpFile, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(tmpFile)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if got.Org != "TestOrg" || got.Project != "TestProject" || got.PAT != "test-pat" || got.LegacyPATOrg != "TestOrg" {
		t.Fatalf("LoadConfig() = %+v", got)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"repo"`, `"branch"`, `"pipelines"`} {
		if strings.Contains(string(data), key) {
			t.Errorf("saved config still contains %s: %s", key, data)
		}
	}
}

func TestLoadConfigFileNotFound(t *testing.T) {
	_, err := LoadConfig("/nonexistent/path/config.json")
	if err == nil {
		t.Error("LoadConfig() expected error for non-existent file, got nil")
	}
}

func BenchmarkLoadConfig(b *testing.B) {
	config := Config{
		Org:      "TestOrg",
		Project:  "TestProject",
		PAT:      "test-pat-12345",
		Contexts: []Context{{"TestOrg", "TestProject"}, {"TestOrg", "Other"}},
	}

	tmpDir := b.TempDir()
	tmpFile := filepath.Join(tmpDir, "config.json")

	data, _ := json.Marshal(config)
	os.WriteFile(tmpFile, data, 0644)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		LoadConfig(tmpFile)
	}
}
