//go:build !wasm

package emigo

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"strings"
	"sync"

	"github.com/joho/godotenv"
)

// The env files of the process. Each is read once, the variables it puts into the environment are
// remembered (so they can be told apart from the real environment), and a save goes back to the file
// which was read.
var envFiles struct {
	sync.Mutex
	done     map[string]bool   // files which were read, or could not be and were reported
	injected map[string]string // variables which came from a file, with the value set
	active   string            // the file settings are read from, and saved to
}

// EnvFileName is the env file of the current directory: .env, or .env.<ENV>.
func EnvFileName() string {
	if env := os.Getenv("ENV"); env != "" {
		return ".env." + env
	}
	return ".env"
}

// ActiveEnvFile is where a save of ".env" goes: the file which was read, else EnvFileName.
func ActiveEnvFile() string {
	envFiles.Lock()
	defer envFiles.Unlock()
	return activeEnvFileLocked()
}

func activeEnvFileLocked() string {
	if envFiles.active != "" {
		return envFiles.active
	}
	return EnvFileName()
}

// UseEnvFile reads the file (once) into the environment, without replacing variables which are
// already set, and makes it the file settings are saved to.
func UseEnvFile(path string) {
	envFiles.Lock()
	defer envFiles.Unlock()
	if loadEnvFileLocked(path) {
		envFiles.active = path
	}
}

// loadEnvFileLocked answers false when the file is not there or can not be read. A missing file is
// normal and silent; any other failure is reported once.
func loadEnvFileLocked(path string) bool {
	if ok, seen := envFiles.done[path]; seen {
		return ok
	}
	values, err := godotenv.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	if envFiles.done == nil {
		envFiles.done = map[string]bool{}
	}
	envFiles.done[path] = err == nil
	if err != nil {
		log.Printf("environment variable file %s was not loaded. Error: %v", path, err)
		return false
	}
	for key, value := range values {
		if _, set := os.LookupEnv(key); !set {
			setFileEnvLocked(key, value)
		}
	}
	return true
}

func setFileEnvLocked(key, value string) {
	if os.Setenv(key, value) != nil {
		return
	}
	if envFiles.injected == nil {
		envFiles.injected = map[string]string{}
	}
	envFiles.injected[key] = value
}

// fromFileLocked says the variable still holds what a file put there.
func fromFileLocked(key string) bool {
	value, ok := envFiles.injected[key]
	return ok && os.Getenv(key) == value
}

// ExternalEnviron is os.Environ without what came from env files: what a child process has to get, so
// that it reads the files itself and sees their current content.
func ExternalEnviron() []string {
	envFiles.Lock()
	defer envFiles.Unlock()
	var out []string
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		if !fromFileLocked(key) {
			out = append(out, pair)
		}
	}
	return out
}

// ForgetEnvFiles takes the variables of the env files out of the environment, so the files are read
// again by the next HandleEnvVars / UseEnvFile.
func ForgetEnvFiles() {
	envFiles.Lock()
	defer envFiles.Unlock()
	for key := range envFiles.injected {
		if fromFileLocked(key) {
			os.Unsetenv(key)
		}
	}
	envFiles.injected, envFiles.done, envFiles.active = nil, nil, ""
}

// SnapshotEnvFiles remembers what the env files put into the environment; restore brings that back
// after ForgetEnvFiles and a new read which is not wanted.
func SnapshotEnvFiles() (restore func()) {
	envFiles.Lock()
	defer envFiles.Unlock()
	injected, done, active := maps.Clone(envFiles.injected), maps.Clone(envFiles.done), envFiles.active

	return func() {
		ForgetEnvFiles()
		envFiles.Lock()
		defer envFiles.Unlock()
		for key, value := range injected {
			if _, set := os.LookupEnv(key); !set {
				os.Setenv(key, value)
			}
		}
		envFiles.injected, envFiles.done, envFiles.active = injected, done, active
	}
}

// savedEnvLocked keeps the environment in step with a file which was just written, so that reading the
// config again does not bring the old values back.
func savedEnvLocked(path string, saved map[string]string) {
	if path != activeEnvFileLocked() {
		return
	}
	for key, value := range saved {
		_, set := os.LookupEnv(key)
		switch {
		case set && !fromFileLocked(key):
			// the real environment wins over the file
		case value == "":
			os.Unsetenv(key)
			delete(envFiles.injected, key)
		default:
			setFileEnvLocked(key, value)
		}
	}
	if envFiles.done == nil {
		envFiles.done = map[string]bool{}
	}
	envFiles.done[path] = true
	envFiles.active = path
}

// formatEnvLine writes key=value so that reading it gives value back exactly. Plain is preferred;
// quotes are used for what plain can not hold (line breaks, " #", quotes, ...).
func formatEnvLine(key, value string) (string, error) {
	candidates := []string{key + "=" + value}
	if !strings.ContainsAny(value, "'\r") {
		candidates = append(candidates, key+"='"+value+"'")
	}
	if quoted, err := godotenv.Marshal(map[string]string{key: value}); err == nil {
		candidates = append(candidates, quoted)
	}
	for _, line := range candidates {
		if read, err := godotenv.Unmarshal(line); err == nil && len(read) == 1 && read[key] == value {
			return line, nil
		}
	}
	return "", fmt.Errorf("the value of %s can not be written to an env file", key)
}
