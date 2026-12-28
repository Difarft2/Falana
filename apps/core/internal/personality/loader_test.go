package personality

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadFromFileUnconfiguredWhenEmptyOrMissing(t *testing.T) {
	loader, err := LoadFromFile("")
	if err != nil {
		t.Fatalf("expected no error for empty path, got %v", err)
	}
	st := loader.Status()
	if st.Loaded || st.VersionOrHash != "" || st.SourcePath != "" || loader.Content() != "" {
		t.Fatalf("expected neutral unconfigured status, got %+v", st)
	}

	missing := filepath.Join(t.TempDir(), "does-not-exist.md")
	loader, err = LoadFromFile(missing)
	if err != nil {
		t.Fatalf("expected no error for missing file, got %v", err)
	}
	st = loader.Status()
	if st.Loaded || st.VersionOrHash != "" || st.SourcePath != missing || loader.Content() != "" {
		t.Fatalf("expected loaded=false with source_path preserved, got %+v", st)
	}
}

func TestLoadFromFileTreatsUnconfiguredTemplateAsNotLoaded(t *testing.T) {
	tplPath := filepath.Join(t.TempDir(), "PERSONALITY_SPEC.example.md")
	tpl := UnconfiguredTemplateMarker + "\n# Template\nPaste Owner specification here.\n"
	if err := os.WriteFile(tplPath, []byte(tpl), 0o600); err != nil {
		t.Fatalf("write template: %v", err)
	}

	loader, err := LoadFromFile(tplPath)
	if err != nil {
		t.Fatalf("expected no error for template, got %v", err)
	}
	if loader.Status().Loaded || loader.Content() != "" {
		t.Fatalf("expected template file to remain loaded=false, got %+v", loader.Status())
	}
}

func TestLoadFromFileLoadsOwnerSpecAndComputesSHA256(t *testing.T) {
	specPath := filepath.Join(t.TempDir(), "owner_spec.md")
	// Neutral fixture content (not Fala traits) solely for testing file loading & hashing.
	fixture := "# Spec Fixture\nOwner-supplied content for loader verification.\n"
	if err := os.WriteFile(specPath, []byte(fixture), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	loader, err := LoadFromFile(specPath)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	st := loader.Status()
	if !st.Loaded {
		t.Fatal("expected loaded=true")
	}
	if !strings.HasPrefix(st.VersionOrHash, "sha256:") || len(st.VersionOrHash) != len("sha256:")+64 {
		t.Fatalf("unexpected digest format: %q", st.VersionOrHash)
	}
	if st.SourcePath != specPath {
		t.Fatalf("expected source_path %q, got %q", specPath, st.SourcePath)
	}
	if loader.Content() != fixture {
		t.Fatalf("loaded content mismatch")
	}
}

func TestLoadFromFileRejectsDirectory(t *testing.T) {
	if _, err := LoadFromFile(t.TempDir()); err == nil {
		t.Fatal("expected error when FALA_PERSONALITY_FILE is a directory")
	}
}
