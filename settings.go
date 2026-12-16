package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"
)

// buildVersion is the release tag, set at link time with -X main.buildVersion.
var buildVersion string

var defaultRCFiles = []string{"/etc/rmate.rc", "/usr/local/etc/rmate.rc", "~/.rmate.rc"}

// errExit signals that help or version output was printed and nothing else is to be done.
var errExit = errors.New("exit requested")

/*
settings holds the effective configuration of a single invocation.
*/
type settings struct {
	Host       string
	Port       int
	UnixSocket string
	Verbose    bool

	wait       bool
	force      bool
	reactivate bool
	lines      []string
	names      []string
	types      []string
	paths      []string
}

/*
loadSettings merges defaults, rc files, environment variables and command line
arguments, in increasing order of precedence. Help and version text is written
to out, in which case errExit is returned.
*/
func loadSettings(args []string, rcFiles []string, out io.Writer) (*settings, error) {
	s := &settings{
		Host:       "localhost",
		Port:       52698,
		UnixSocket: "~/.rmate.socket",
		reactivate: true,
	}

	for _, name := range rcFiles {
		path, err := expandPath(name)
		if err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		var rc struct {
			Host       *string `yaml:"host"`
			Port       *int    `yaml:"port"`
			UnixSocket *string `yaml:"unixsocket"`
		}
		if err := yaml.Unmarshal(raw, &rc); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}
		if rc.Host != nil {
			s.Host = *rc.Host
		}
		if rc.Port != nil {
			s.Port = *rc.Port
		}
		if rc.UnixSocket != nil {
			s.UnixSocket = *rc.UnixSocket
		}
	}

	if v, ok := os.LookupEnv("RMATE_HOST"); ok {
		s.Host = v
	}
	if v, ok := os.LookupEnv("RMATE_PORT"); ok {
		port, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid RMATE_PORT %q", v)
		}
		s.Port = port
	}
	if v, ok := os.LookupEnv("RMATE_UNIXSOCKET"); ok {
		s.UnixSocket = v
	}

	var help, version bool
	flags := pflag.NewFlagSet("rmate", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.SortFlags = false
	flags.StringVar(&s.Host, "host", s.Host, "Connect to host. Use 'auto' to detect the host from SSH.")
	flags.StringVarP(&s.UnixSocket, "unixsocket", "s", s.UnixSocket, "UNIX socket path. Takes precedence over host/port if the file exists.")
	flags.IntVarP(&s.Port, "port", "p", s.Port, "Port number to use for connection.")
	flags.BoolVarP(&s.wait, "wait", "w", false, "Wait for file to be closed by TextMate.")
	flags.BoolFunc("no-wait", "Do not wait for file to be closed by TextMate.", func(string) error {
		s.wait = false
		return nil
	})
	flags.StringArrayVarP(&s.lines, "line", "l", nil, "Place caret on line after loading file.")
	flags.StringArrayVarP(&s.names, "name", "m", nil, "The display name shown in TextMate.")
	flags.StringArrayVarP(&s.types, "type", "t", nil, "Treat file as having specified type.")
	flags.BoolVarP(&s.force, "force", "f", false, "Open even if the file is not writable.")
	flags.BoolFuncP("keep-focus", "k", "Have TextMate retain window focus after file is closed.", func(string) error {
		s.reactivate = false
		return nil
	})
	flags.BoolFunc("no-keep-focus", "Have TextMate reactivate the terminal after file is closed.", func(string) error {
		s.reactivate = true
		return nil
	})
	flags.BoolVarP(&s.Verbose, "verbose", "v", false, "Verbose logging messages.")
	flags.BoolVarP(&help, "help", "h", false, "Show this message.")
	flags.BoolVar(&version, "version", false, "Show version.")

	// Reject values on the function flags, and supply an empty value where --line, --name or --type has none.
	valueless := []string{"keep-focus", "no-keep-focus", "no-wait"}
	var argv []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		argv = append(argv, arg)
		if arg == "--" {
			argv = append(argv, args[i+1:]...)
			break
		}
		var flag *pflag.Flag
		if long, ok := strings.CutPrefix(arg, "--"); ok {
			name, _, hasValue := strings.Cut(long, "=")
			if hasValue && slices.Contains(valueless, name) {
				return nil, fmt.Errorf("option --%s does not take a value", name)
			}
			flag = flags.Lookup(long)
		} else if len(arg) > 1 && arg[0] == '-' {
			for j := 1; j < len(arg); j++ {
				f := flags.ShorthandLookup(arg[j : j+1])
				if f == nil {
					break
				}
				if slices.Contains(valueless, f.Name) && j+1 < len(arg) && arg[j+1] == '=' {
					return nil, fmt.Errorf("option -%s does not take a value", f.Shorthand)
				}
				if f.NoOptDefVal == "" {
					if j == len(arg)-1 {
						flag = f
					}
					break
				}
			}
		}
		if flag == nil || flag.NoOptDefVal != "" {
			continue
		}
		optional := slices.Contains([]string{"line", "name", "type"}, flag.Name)
		hasNext := i+1 < len(args)
		switch {
		case optional && (!hasNext || (len(args[i+1]) > 1 && args[i+1][0] == '-')):
			argv = append(argv, "")
		case hasNext:
			i++
			argv = append(argv, args[i])
		}
	}

	if err := flags.Parse(argv); err != nil {
		return nil, err
	}
	if help {
		fmt.Fprintf(out, "Usage: rmate [options] [file ...]\n%s", flags.FlagUsages())
		return nil, errExit
	}
	if version {
		// The release tag takes precedence over the module version recorded by Go.
		v := buildVersion
		if info, ok := debug.ReadBuildInfo(); v == "" && ok && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
		if v == "" {
			v = "dev"
		}
		fmt.Fprintf(out, "rmate-go version %s\n", strings.TrimPrefix(v, "v"))
		return nil, errExit
	}
	s.paths = flags.Args()

	if s.Host == "auto" {
		s.Host = "localhost"
		if fields := strings.Fields(os.Getenv("SSH_CONNECTION")); len(fields) > 0 {
			s.Host = fields[0]
		}
	}
	return s, nil
}

/*
expandPath returns the absolute form of path, resolving a leading "~" to the
user's home directory.
*/
func expandPath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("expanding %s: %w", path, err)
		}
		path = filepath.Join(home, path[1:])
	}
	return filepath.Abs(path)
}
