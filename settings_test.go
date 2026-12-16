package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"RMATE_HOST", "RMATE_PORT", "RMATE_UNIXSOCKET", "SSH_CONNECTION"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
}

func TestSettingsPrecedence(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	first := filepath.Join(dir, "first.rc")
	second := filepath.Join(dir, "second.rc")
	os.WriteFile(first, []byte("host: first\nport: 1111\nunixsocket: /first.sock\n"), 0o600)
	os.WriteFile(second, []byte("port: 2222\n"), 0o600)
	files := []string{first, filepath.Join(dir, "missing.rc"), second}

	check := func(args []string, host string, port int, socket string) {
		t.Helper()
		s, err := loadSettings(args, files, &bytes.Buffer{})
		if err != nil {
			t.Fatal(err)
		}
		if s.Host != host || s.Port != port || s.UnixSocket != socket {
			t.Errorf("got %s %d %s, want %s %d %s", s.Host, s.Port, s.UnixSocket, host, port, socket)
		}
	}

	check(nil, "first", 2222, "/first.sock")
	t.Setenv("RMATE_PORT", "3333")
	t.Setenv("RMATE_UNIXSOCKET", "/env.sock")
	check(nil, "first", 3333, "/env.sock")
	check([]string{"-p", "4444", "--host=cli", "-s", "/cli.sock"}, "cli", 4444, "/cli.sock")
	check([]string{"--host", "auto"}, "localhost", 3333, "/env.sock")
	t.Setenv("SSH_CONNECTION", "10.0.0.7 51000 10.0.0.1 22")
	check([]string{"--host", "auto"}, "10.0.0.7", 3333, "/env.sock")
}

func TestSettingsArguments(t *testing.T) {
	clearEnv(t)
	tests := []struct {
		args                       []string
		paths, lines, names, types []string
		wait, force, reactivate    bool
	}{
		{args: []string{"a", "-w", "b"}, paths: []string{"a", "b"}, wait: true, reactivate: true},
		{args: []string{"-wf", "a"}, paths: []string{"a"}, wait: true, force: true, reactivate: true},
		{args: []string{"-w", "--no-wait", "a"}, paths: []string{"a"}, reactivate: true},
		{args: []string{"-k", "a"}, paths: []string{"a"}},
		{args: []string{"-k", "--no-keep-focus", "a"}, paths: []string{"a"}, reactivate: true},
		{args: []string{"-l", "5", "a"}, paths: []string{"a"}, lines: []string{"5"}, reactivate: true},
		{args: []string{"-l5", "a"}, paths: []string{"a"}, lines: []string{"5"}, reactivate: true},
		{args: []string{"-wl", "5", "a"}, paths: []string{"a"}, lines: []string{"5"}, wait: true, reactivate: true},
		{args: []string{"a", "-l"}, paths: []string{"a"}, lines: []string{""}, reactivate: true},
		{args: []string{"-l", "-w", "a"}, paths: []string{"a"}, lines: []string{""}, wait: true, reactivate: true},
		{args: []string{"-m", "one,two", "--name=three", "a"}, paths: []string{"a"}, names: []string{"one,two", "three"}, reactivate: true},
		{args: []string{"--type", "-f", "a"}, paths: []string{"a"}, types: []string{""}, force: true, reactivate: true},
		{args: []string{"--", "-l", "-"}, paths: []string{"-l", "-"}, reactivate: true},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			s, err := loadSettings(tt.args, nil, &bytes.Buffer{})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(s.paths, tt.paths) || !slices.Equal(s.lines, tt.lines) ||
				!slices.Equal(s.names, tt.names) || !slices.Equal(s.types, tt.types) ||
				s.wait != tt.wait || s.force != tt.force || s.reactivate != tt.reactivate {
				t.Errorf("got %+v", *s)
			}
		})
	}
}

func TestSettingsValueRejected(t *testing.T) {
	clearEnv(t)
	for _, arg := range []string{
		"--keep-focus=false", "--keep-focus=true", "--no-keep-focus=false", "--no-wait=false", "--no-wait=",
		"-k=false", "-wk=false",
	} {
		if _, err := loadSettings([]string{arg, "a"}, nil, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: expected an error", arg)
		}
	}
}

func TestSettingsHelpAndVersion(t *testing.T) {
	clearEnv(t)
	saved := buildVersion
	buildVersion = "v1.2.3"
	t.Cleanup(func() { buildVersion = saved })
	for arg, want := range map[string]string{"--help": "Usage: rmate", "-h": "Usage: rmate", "--version": "rmate-go version 1.2.3\n"} {
		var out bytes.Buffer
		if _, err := loadSettings([]string{arg}, nil, &out); !errors.Is(err, errExit) {
			t.Fatalf("%s: got error %v", arg, err)
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s: output %q lacks %q", arg, out.String(), want)
		}
	}
}
