//go:build !wasm

// Everything in this file needs either a real filesystem (.env files,
// SaveEnvFile) or a real terminal (promptui's interactive prompts), neither
// of which exist in a browser sandbox, so it's excluded from wasm builds.
// HandleEnvVars itself still exists under wasm - see ConfigWasm.go - it's
// just this file's !wasm version (adds .env/.env.<ENV> file loading via
// godotenv on top of the same envconfig.MustProcess call).

package emigo

import (
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
	"github.com/manifoldco/promptui"
	"github.com/urfave/cli/v3"
)

func structToEnvMap(config interface{}) (map[string]string, error) {
	envMap := make(map[string]string)
	val := reflect.ValueOf(config).Elem()
	typ := val.Type()

	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		envKey := field.Tag.Get("envconfig")

		if envKey != "" {
			value := val.Field(i).Interface()

			switch v := value.(type) {
			case string:
				envMap[envKey] = v
			case bool:
				envMap[envKey] = strconv.FormatBool(v)
			case int, int64:
				envMap[envKey] = strconv.FormatInt(reflect.ValueOf(v).Int(), 10)
			case float64:
				envMap[envKey] = strconv.FormatFloat(reflect.ValueOf(v).Float(), 'f', -1, 64)
			default:
				return nil, fmt.Errorf("unsupported type: %s", reflect.TypeOf(v))
			}
		}
	}

	return envMap, nil
}

// SaveEnvFile writes config's `envconfig`-tagged fields into filename.
//
// Several independent config structs (the app's own, each module's, ...) share one .env file,
// and each only knows its own keys - so this MERGES into whatever the file already holds
// rather than recreating it: keys of other structs are kept exactly as they are, this
// struct's non-empty values are written, and its empty ones are removed (an empty value
// means "unset"; the file never holds "KEY="). Before this was a merge, saving one module's
// config (e.g. `fakepayment config base-url set`) silently dropped every other key from
// .env - the database DSN, the CLI token, the port, ... Keys are written sorted, so saving
// twice produces byte-identical files.
// A filename of ".env" means the config file of the application: the save goes to the file which was
// read (ActiveEnvFile: .env.<ENV>, CONFIG_PATH, ...). A failure is also logged, many callers ignore it.
func SaveEnvFile(config interface{}, filename string) error {
	envFiles.Lock()
	defer envFiles.Unlock()

	if filename == ".env" {
		filename = activeEnvFileLocked()
	}
	if err := saveEnvFileLocked(config, filename); err != nil {
		log.Printf("settings were NOT saved to %s: %v", filename, err)
		return err
	}
	return nil
}

func saveEnvFileLocked(config interface{}, filename string) error {

	envMap, err := structToEnvMap(config)

	if err != nil {
		return err
	}

	merged := map[string]string{}
	if existing, readErr := godotenv.Read(filename); readErr == nil {
		merged = existing
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}

	for key, value := range envMap {
		if value == "" {
			delete(merged, key)
			continue
		}
		merged[key] = value
	}

	keys := make([]string, 0, len(merged))
	for key := range merged {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var out strings.Builder
	for _, key := range keys {
		line, err := formatEnvLine(key, merged[key])
		if err != nil {
			return err
		}
		out.WriteString(line + "\n")
	}

	if err := os.WriteFile(filename, []byte(out.String()), 0o644); err != nil {
		return err
	}
	savedEnvLocked(filename, envMap)
	return nil
}

// HandleEnvVars fills spec from the environment, after reading EnvFileName (once per process).
// Having no such file is normal: the variables may come from the environment, or nothing is
// configured yet.
func HandleEnvVars(spec interface{}) {
	envFiles.Lock()
	name := EnvFileName()
	if loadEnvFileLocked(name) && envFiles.active == "" {
		envFiles.active = name
	}
	envFiles.Unlock()

	envconfig.MustProcess("", spec)
}

func ConfigSetBoolean(c *cli.Command, currentValue bool, setValue func(value bool)) error {
	if c.Args().Len() > 0 {
		var value bool = false
		read := c.Args().First()
		if read == "true" || read == "1" || read == "yes" {
			value = true
		} else if read == "false" || read == "0" || read == "no" {
			value = false
		} else {
			return errors.New("the value for boolean needs to be true, false, 0, 1, yes, no")
		}

		setValue(value)
	} else {
		curr := "unknown"
		if currentValue {
			curr = "true"
		} else {
			curr = "false"
		}
		result := AskForSelect("Set the value to? Current value: "+curr, []string{"true", "false"})

		if result == "true" {
			setValue(true)
		}
		if result == "false" {
			setValue(false)
		}
	}

	return nil
}

func ConfigSetString(c *cli.Command, currentValue string, setValue func(value string)) error {
	if c.Args().Len() > 0 {
		var value string = c.Args().First()
		setValue(value)
	} else {
		result := AskForInput("Set the value to?", currentValue)
		setValue(result)
	}

	return nil
}

func ConfigSetInt64(c *cli.Command, currentValue int64, setValue func(value int64)) error {
	if c.Args().Len() > 0 {
		var value string = c.Args().First()

		intValue, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			fmt.Println("Error:", err)
		} else {
			setValue(intValue)
		}

	} else {
		result := AskForInput("Set the value to?", strconv.FormatInt(currentValue, 10))
		intValue, err := strconv.ParseInt(result, 10, 64)

		if err != nil {
			fmt.Println("Error:", err)
		} else {
			setValue(intValue)
		}
	}

	return nil
}

func ConfigSetInt(c *cli.Command, currentValue int, setValue func(value int)) error {
	if c.Args().Len() > 0 {
		var value string = c.Args().First()
		intValue, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			fmt.Println("Error:", err)
		} else {
			setValue(int(intValue))
		}

	} else {
		result := AskForInput("Set the value to?", strconv.FormatInt(int64(currentValue), 10))
		intValue, err := strconv.ParseInt(result, 10, 64)

		if err != nil {
			fmt.Println("Error:", err)
		} else {
			setValue(int(intValue))
		}
	}

	return nil
}

func ConfigSetFloat64(c *cli.Command, currentValue float64, setValue func(value float64)) error {
	if c.Args().Len() > 0 {
		var value string = c.Args().First()

		floatValue, err := strconv.ParseFloat(value, 64)
		if err != nil {
			fmt.Println("Error:", err)
		} else {
			setValue(floatValue)
		}

	} else {
		result := AskForInput("Set the value to?", fmt.Sprintf("%f", currentValue))
		floatValue, err := strconv.ParseFloat(result, 64)

		if err != nil {
			fmt.Println("Error:", err)
		} else {
			setValue(floatValue)
		}
	}

	return nil
}

func AskForSelect(label string, items []string) string {
	prompt := promptui.Select{
		Label: label,
		Items: items,
	}

	_, result, err := prompt.Run()

	if err != nil {
		if err.Error() == "^C" {
			os.Exit(35)
			return ""
		}
		return ""
	}

	index := strings.Index(result, ">>>")
	if index <= 0 {
		return result
	}
	return strings.Trim(result[0:index], " ")

}

func AskForInput(label string, defaultV string) string {
	validate := func(input string) error {
		if input == "" {
			return errors.New("this is necessary")
		}
		return nil
	}

	promptVariable := promptui.Prompt{
		Label:    label,
		Validate: validate,
		Default:  defaultV,
	}

	value, err := promptVariable.Run()
	if err != nil {
		if err.Error() == "^C" {
			os.Exit(35)
			return ""
		}
		return ""
	}

	return value
}
