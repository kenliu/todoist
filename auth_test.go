package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"
)

func TestIsAuthCommand(t *testing.T) {
	assert.True(t, isAuthCommand([]string{"auth"}))
	assert.True(t, isAuthCommand([]string{"auth", "login"}))
	assert.False(t, isAuthCommand([]string{"list"}))
	assert.False(t, isAuthCommand([]string{"add", "auth"}))
	assert.False(t, isAuthCommand([]string{}))
}

func TestReadConfigFile_MissingOrEmpty(t *testing.T) {
	dir := t.TempDir()

	settings, err := readConfigFile(filepath.Join(dir, "missing.json"))
	require.NoError(t, err)
	assert.Empty(t, settings)

	empty := filepath.Join(dir, "empty.json")
	require.NoError(t, os.WriteFile(empty, nil, 0600))
	settings, err = readConfigFile(empty)
	require.NoError(t, err)
	assert.Empty(t, settings)
}

func TestReadConfigFile_Malformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0600))

	_, err := readConfigFile(path)
	assert.Error(t, err)
}

func TestSaveToken_PreservesOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"token":"old","color":true,"shortdateformat":"01/02"}`), 0600))

	require.NoError(t, saveToken(path, "new"))

	settings, err := readConfigFile(path)
	require.NoError(t, err)
	assert.Equal(t, "new", settings["token"])
	assert.Equal(t, true, settings["color"])
	assert.Equal(t, "01/02", settings["shortdateformat"])
}

func TestSaveToken_CreatesFileAndDirWith0600(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")

	require.NoError(t, saveToken(path, "tok"))

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), fi.Mode().Perm())
}

func TestSaveToken_FixesLoosePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{}`), 0644))
	require.NoError(t, os.Chmod(path, 0644))

	require.NoError(t, saveToken(path, "tok"))

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), fi.Mode().Perm())
}

func TestRemoveToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"token":"tok","color":true}`), 0600))

	removed, err := removeToken(path)
	require.NoError(t, err)
	assert.True(t, removed)

	settings, err := readConfigFile(path)
	require.NoError(t, err)
	assert.NotContains(t, settings, "token")
	assert.Equal(t, true, settings["color"])

	removed, err = removeToken(path)
	require.NoError(t, err)
	assert.False(t, removed)
}

func TestRemoveToken_MissingFileDoesNotCreateIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	removed, err := removeToken(path)
	require.NoError(t, err)
	assert.False(t, removed)
	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err))
}

func TestRemoveCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	require.NoError(t, os.WriteFile(path, []byte(`{}`), 0600))

	require.NoError(t, removeCache(path))
	_, err := os.Stat(path)
	assert.True(t, os.IsNotExist(err))

	// Already gone is fine.
	assert.NoError(t, removeCache(path))
}

func TestMaskToken(t *testing.T) {
	assert.Equal(t, "********cdef", maskToken("0123456789abcdef"))
	assert.Equal(t, "****", maskToken("abcd"))
	assert.Equal(t, "", maskToken(""))
}

func TestReadTokenLine(t *testing.T) {
	tests := map[string]string{
		"tok\n":          "tok",
		"  tok  \n":      "tok",
		"tok":            "tok",
		"tok\r\nextra\n": "tok",
		"":               "",
	}
	for in, want := range tests {
		got, err := readTokenLine(strings.NewReader(in))
		assert.NoError(t, err, "input %q", in)
		assert.Equal(t, want, got, "input %q", in)
	}
}

func TestAuthCommands_RejectArgs(t *testing.T) {
	for name, fn := range map[string]func(*cli.Context) error{
		"login":  AuthLogin,
		"logout": AuthLogout,
		"status": AuthStatus,
	} {
		err := fn(newTestContext(nil, []string{"extra"}))
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "Usage: todoist auth "+name)
	}
}
