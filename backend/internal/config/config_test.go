package config

import (
	"os"
	"path/filepath"
	"testing"
)

// The dotenv file is a convenience, and the thing to get right about a
// convenience is that it never surprises: what is exported for a run has to
// beat what is written down for every run, and a file nobody put there has to
// be no file at all.

func TestEnvFileFillsWhatTheEnvironmentDoesNot(t *testing.T) {
	dir := t.TempDir()
	writeEnvFile(t, dir, "GSL_DATABASE_URL=postgres://written/in/the/file\n")

	t.Chdir(dir)
	unsetAfter(t, "GSL_DATABASE_URL")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Database.URL != "postgres://written/in/the/file" {
		t.Errorf("database url = %q, want the one from the file", cfg.Database.URL)
	}
	if cfg.EnvFile != defaultEnvFile {
		t.Errorf("env file = %q, want %q", cfg.EnvFile, defaultEnvFile)
	}
}

func TestExportedValueBeatsTheFile(t *testing.T) {
	dir := t.TempDir()
	writeEnvFile(t, dir, "GSL_DATABASE_URL=postgres://written/in/the/file\nGSL_ADDR=:1\n")

	t.Chdir(dir)
	t.Setenv("GSL_DATABASE_URL", "postgres://exported/for/this/run")
	unsetAfter(t, "GSL_ADDR")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Database.URL != "postgres://exported/for/this/run" {
		t.Errorf("database url = %q, want the exported one", cfg.Database.URL)
	}
	// The rest of the file still applies: overriding one variable is not
	// asking for the file to be ignored.
	if cfg.Addr != ":1" {
		t.Errorf("addr = %q, want the one from the file", cfg.Addr)
	}
}

func TestNoEnvFileIsFine(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GSL_DATABASE_URL", "postgres://exported/for/this/run")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.EnvFile != "" {
		t.Errorf("env file = %q, want none", cfg.EnvFile)
	}
}

func TestNamedEnvFileMustExist(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(envFileKey, filepath.Join(dir, "nowhere.env"))
	t.Setenv("GSL_DATABASE_URL", "postgres://exported/for/this/run")

	if _, err := Load(); err == nil {
		t.Fatal("Load with a missing named file: want an error, got none")
	}
}

func TestUnparseableEnvFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	writeEnvFile(t, dir, "this line is not a variable\n")

	t.Chdir(dir)
	t.Setenv("GSL_DATABASE_URL", "postgres://exported/for/this/run")

	if _, err := Load(); err == nil {
		t.Fatal("Load with a malformed file: want an error, got none")
	}
}

func writeEnvFile(t *testing.T, dir, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, defaultEnvFile), []byte(contents), 0o600); err != nil {
		t.Fatalf("writing %s: %v", defaultEnvFile, err)
	}
}

// unsetAfter clears a variable the file under test will set, since a file that
// sets one leaves it set for whatever runs next in this process.
func unsetAfter(t *testing.T, keys ...string) {
	t.Helper()
	for _, key := range keys {
		if _, ok := os.LookupEnv(key); ok {
			t.Fatalf("%s is already set, which is not what this test is testing", key)
		}
	}
	t.Cleanup(func() {
		for _, key := range keys {
			_ = os.Unsetenv(key)
		}
	})
}
