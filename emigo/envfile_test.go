//go:build !wasm

package emigo

import (
	"os"
	"slices"
	"testing"

	"github.com/joho/godotenv"
)

type envTestPort struct {
	Dsn  string `envconfig:"TEST_DSN"`
	Port int64  `envconfig:"TEST_PORT"`
}

func cleanEnv(t *testing.T) {
	ForgetEnvFiles()
	for _, key := range []string{"ENV", "TEST_DSN", "TEST_PORT"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	t.Chdir(t.TempDir())
	t.Cleanup(ForgetEnvFiles)
}

func TestSaveEnvFileKeepsAnyValue(t *testing.T) {
	cleanEnv(t)
	for _, value := range []string{
		"host=localhost user=a", "p@ss #1", "pa$word", "${HOME}", `"abc`, `it's`, `a\nb`, "007", " padded ",
		"-----BEGIN KEY-----\nMIGT+Ag/EA\n-----END KEY-----", "{\n  \"a\": \"it's\"\n}",
	} {
		os.Remove(".env")
		if err := SaveEnvFile(&envTestPort{Dsn: value}, ".env"); err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		got, err := godotenv.Read(".env")
		if err != nil || got["TEST_DSN"] != value {
			t.Errorf("%q read back as %q (%v)", value, got["TEST_DSN"], err)
		}
	}
}

func TestSavedValueIsNotReverted(t *testing.T) {
	cleanEnv(t)
	os.WriteFile(".env", []byte("TEST_PORT=4500\n"), 0o644)
	var config envTestPort
	HandleEnvVars(&config)
	config.Port = 7000
	SaveEnvFile(&config, ".env")
	HandleEnvVars(&config)
	if config.Port != 7000 {
		t.Fatal("reverted to", config.Port)
	}
}

func TestSaveGoesToTheFileWhichWasRead(t *testing.T) {
	cleanEnv(t)
	t.Setenv("ENV", "prod")
	os.WriteFile(".env.prod", []byte("TEST_PORT=1\n"), 0o644)
	var config envTestPort
	HandleEnvVars(&config)
	SaveEnvFile(&envTestPort{Port: 2}, ".env")
	got, _ := godotenv.Read(".env.prod")
	if _, err := os.Stat(".env"); err == nil || got["TEST_PORT"] != "2" {
		t.Fatal("not saved to .env.prod", got)
	}
}

func TestExternalEnvironAndForget(t *testing.T) {
	cleanEnv(t)
	t.Setenv("TEST_DSN", "real")
	os.WriteFile(".env", []byte("TEST_DSN=file\nTEST_PORT=1\n"), 0o644)
	var config envTestPort
	HandleEnvVars(&config)
	external := ExternalEnviron()
	if !slices.Contains(external, "TEST_DSN=real") || slices.Contains(external, "TEST_PORT=1") {
		t.Fatal("wrong external environment")
	}
	os.WriteFile(".env", []byte("TEST_PORT=2\n"), 0o644)
	ForgetEnvFiles()
	HandleEnvVars(&config)
	if config.Port != 2 || os.Getenv("TEST_DSN") != "real" {
		t.Fatal("not reloaded", config)
	}
}
