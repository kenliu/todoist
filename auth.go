package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	todoist "github.com/sachaos/todoist/lib"
	"github.com/urfave/cli/v2"
	"golang.org/x/term"
)

// tokenEnvVar is the environment variable viper reads the token from
// (SetEnvPrefix("todoist") + AutomaticEnv). It overrides the config file.
const tokenEnvVar = "TODOIST_TOKEN"

const tokenSettingsURL = "https://todoist.com/app/settings/integrations/developer"

func configFilePath() string {
	return filepath.Join(configPath, configName+"."+configType)
}

// isAuthCommand reports whether the invocation is an `auth` subcommand.
// These skip the token setup and initial sync in app.Before, so that a
// missing, revoked, or mistyped token can still be replaced.
func isAuthCommand(cliArgs []string) bool {
	return len(cliArgs) > 0 && cliArgs[0] == "auth"
}

// readConfigFile reads the config file as a generic map so that settings
// this code doesn't know about are preserved on rewrite. A missing or empty
// file yields an empty map.
func readConfigFile(path string) (map[string]interface{}, error) {
	settings := map[string]interface{}{}
	buf, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(buf))) == 0 {
		return settings, nil
	}
	if err := json.Unmarshal(buf, &settings); err != nil {
		return nil, fmt.Errorf("could not parse config file %s: %w", path, err)
	}
	return settings, nil
}

// writeConfigFile writes settings to path with 0600 permissions, since the
// file holds the API token.
func writeConfigFile(path string, settings map[string]interface{}) error {
	if err := AssureExists(path); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, buf, 0600); err != nil {
		return err
	}
	// WriteFile only applies the mode when creating the file.
	return os.Chmod(path, 0600)
}

// saveToken stores token in the config file, keeping all other settings.
func saveToken(path, token string) error {
	settings, err := readConfigFile(path)
	if err != nil {
		return err
	}
	settings["token"] = token
	return writeConfigFile(path, settings)
}

// removeToken deletes the token from the config file, keeping all other
// settings. It reports whether a token was present.
func removeToken(path string) (bool, error) {
	settings, err := readConfigFile(path)
	if err != nil {
		return false, err
	}
	if _, ok := settings["token"]; !ok {
		return false, nil
	}
	delete(settings, "token")
	return true, writeConfigFile(path, settings)
}

// removeCache deletes the cache file. A missing file is not an error.
func removeCache(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("could not delete cache %s: %w", path, err)
	}
	return nil
}

// maskToken shows only the last four characters of a token.
func maskToken(token string) string {
	if len(token) <= 4 {
		return strings.Repeat("*", len(token))
	}
	return strings.Repeat("*", 8) + token[len(token)-4:]
}

// readToken reads a token from in. When in is a terminal, input is hidden
// and the prompt is shown; otherwise one line is read, so a token can be
// piped in (e.g. from a password manager).
func readToken(in *os.File, out io.Writer) (string, error) {
	fd := int(in.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(out, "Todoist API Token: ")
		buf, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(buf)), nil
	}
	return readTokenLine(in)
}

func readTokenLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// promptForToken prints instructions for finding a token and reads it.
func promptForToken() (string, error) {
	fmt.Println("You can find your token in the Todoist Settings under Integrations > Developer:")
	fmt.Printf("%s\n\n", color.CyanString(tokenSettingsURL))
	token, err := readToken(os.Stdin, os.Stdout)
	if err != nil {
		return "", err
	}
	if token == "" {
		return "", errors.New("no token entered")
	}
	return token, nil
}

func verifyToken(c *cli.Context, token string) (todoist.User, error) {
	client := todoist.NewClient(&todoist.Config{AccessToken: token, DebugMode: c.Bool("debug")})
	return client.FetchUser(context.Background())
}

func describeUser(u todoist.User) string {
	if u.FullName != "" && u.Email != "" {
		return fmt.Sprintf("%s <%s>", u.FullName, u.Email)
	}
	if u.Email != "" {
		return u.Email
	}
	return u.FullName
}

func warnIfEnvTokenSet() {
	if os.Getenv(tokenEnvVar) != "" {
		fmt.Fprintf(os.Stderr, "Warning: %s is set in your environment and overrides the config file.\n"+
			"Unset it for this change to take effect.\n", tokenEnvVar)
	}
}

// AuthLogin prompts for a new API token, checks it against the API, saves
// it to the config file, and clears the cache so the next command does a
// fresh sync for the (possibly different) account.
func AuthLogin(c *cli.Context) error {
	if c.Args().Len() > 0 {
		return fmt.Errorf("auth login takes no arguments; the token is read from the prompt or stdin\n" +
			"Usage: todoist auth login")
	}

	token, err := promptForToken()
	if err != nil {
		return err
	}

	user, err := verifyToken(c, token)
	if todoist.IsAuthError(err) {
		return fmt.Errorf("token was rejected by Todoist, config not changed: %w", err)
	} else if err != nil {
		return fmt.Errorf("could not check token with Todoist, config not changed: %w", err)
	}

	if err := saveToken(configFilePath(), token); err != nil {
		return fmt.Errorf("could not save token: %w", err)
	}
	if err := removeCache(cachePath); err != nil {
		return err
	}

	fmt.Printf("Logged in as %s. Token saved to %s\n", describeUser(user), configFilePath())
	warnIfEnvTokenSet()
	return nil
}

// AuthLogout removes the token from the config file and deletes the cache.
func AuthLogout(c *cli.Context) error {
	if c.Args().Len() > 0 {
		return fmt.Errorf("auth logout takes no arguments\nUsage: todoist auth logout")
	}

	removed, err := removeToken(configFilePath())
	if err != nil {
		return fmt.Errorf("could not remove token: %w", err)
	}
	if err := removeCache(cachePath); err != nil {
		return err
	}

	if removed {
		fmt.Printf("Token removed from %s and cache cleared.\n", configFilePath())
	} else {
		fmt.Println("No token was stored in the config file. Cache cleared.")
	}
	warnIfEnvTokenSet()
	return nil
}

// AuthStatus shows where the active token comes from and which account it
// belongs to.
func AuthStatus(c *cli.Context) error {
	if c.Args().Len() > 0 {
		return fmt.Errorf("auth status takes no arguments\nUsage: todoist auth status")
	}

	var token, source string
	if env := os.Getenv(tokenEnvVar); env != "" {
		token, source = env, tokenEnvVar+" environment variable"
	} else {
		settings, err := readConfigFile(configFilePath())
		if err != nil {
			return err
		}
		if t, ok := settings["token"].(string); ok && t != "" {
			token, source = t, configFilePath()
		}
	}

	if token == "" {
		return errors.New("not logged in\nRun `todoist auth login` to set a token")
	}

	fmt.Printf("Token:   %s\n", maskToken(token))
	fmt.Printf("Source:  %s\n", source)

	user, err := verifyToken(c, token)
	switch {
	case err == nil:
		fmt.Printf("Status:  %s\n", color.GreenString("valid"))
		fmt.Printf("Account: %s\n", describeUser(user))
		return nil
	case todoist.IsAuthError(err):
		fmt.Printf("Status:  %s\n", color.RedString("invalid (rejected by Todoist)"))
		return fmt.Errorf("token is not valid: %w\nRun `todoist auth login` to replace it", err)
	default:
		fmt.Printf("Status:  %s\n", color.YellowString("unknown (could not reach Todoist)"))
		return fmt.Errorf("could not check token: %w", err)
	}
}
