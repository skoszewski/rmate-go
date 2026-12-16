// Command rmate opens files from a remote machine in TextMate.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func main() {
	var err error
	if os.Getenv(backgroundEnv) != "" {
		err = runBackground()
	} else {
		err = run(os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

/*
run executes a foreground invocation of rmate with the given arguments.
*/
func run(args []string) error {
	cfg, err := loadSettings(args, defaultRCFiles, os.Stdout)
	if errors.Is(err, errExit) {
		return nil
	}
	if err != nil {
		return err
	}

	stdinIsTerminal := term.IsTerminal(int(os.Stdin.Fd()))
	if len(cfg.paths) == 0 && (!stdinIsTerminal || cfg.wait) {
		cfg.paths = []string{"-"}
	}

	s, err := newSession(cfg, os.Stdin, stdinIsTerminal, os.Stderr)
	if err != nil {
		return err
	}
	if cfg.wait {
		return s.run(os.Stderr)
	}
	return startBackground(s)
}

/*
newSession validates the paths in cfg and builds one open command per path,
reading file contents and, for "-", standard input.
*/
func newSession(cfg *settings, stdin io.Reader, stdinIsTerminal bool, stderr io.Writer) (*session, error) {
	for _, values := range [][]string{cfg.paths, cfg.names, cfg.types, cfg.lines} {
		for _, v := range values {
			if strings.ContainsAny(v, "\r\n") {
				return nil, fmt.Errorf("%q contains a line break, aborting", v)
			}
		}
	}

	host, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("reading hostname: %w", err)
	}

	s := &session{Settings: *cfg}
	for i, path := range cfg.paths {
		var cmd openCommand
		add := func(name, value string) {
			cmd.Headers = append(cmd.Headers, header{name, value})
		}

		displayName, fileType := host+":"+path, ""
		exists := false
		if path == "-" {
			if stdinIsTerminal {
				fmt.Fprintln(stderr, "Reading from stdin, press ^D to stop")
			}
			displayName, fileType = host+":untitled (stdin)", "txt"
		} else {
			info, err := os.Stat(path)
			exists = err == nil
			if exists && info.IsDir() {
				return nil, fmt.Errorf("'%s' is a directory! Aborting.", path)
			}
			if exists && unix.Access(path, unix.W_OK) != nil {
				if !cfg.force {
					return nil, fmt.Errorf("File %s is not writable! Use -f/--force to open anyway.", path)
				}
				if cfg.Verbose {
					fmt.Fprintf(stderr, "File %s is not writable. Opening anyway.\n", path)
				}
			}
		}
		if i < len(cfg.names) {
			displayName = cfg.names[i]
		}

		add("display-name", displayName)
		if path != "-" {
			realPath, err := expandPath(path)
			if err != nil {
				return nil, err
			}
			if strings.ContainsAny(realPath, "\r\n") {
				return nil, fmt.Errorf("%q contains a line break, aborting", realPath)
			}
			add("real-path", realPath)
			s.Files = append(s.Files, path)
		}
		add("data-on-save", "yes")
		if cfg.reactivate {
			add("re-activate", "yes")
		} else {
			add("re-activate", "false")
		}
		add("token", path)
		if i < len(cfg.lines) {
			add("selection", cfg.lines[i])
		}
		if i < len(cfg.types) {
			add("file-type", cfg.types[i])
		} else if fileType != "" {
			add("file-type", fileType)
		}

		switch {
		case path == "-":
			cmd.HasData = true
			if cmd.Data, err = io.ReadAll(stdin); err != nil {
				return nil, fmt.Errorf("reading stdin: %w", err)
			}
		case exists:
			cmd.HasData = true
			if cmd.Data, err = os.ReadFile(path); err != nil {
				return nil, err
			}
		default:
			add("data", "0")
		}
		s.Commands = append(s.Commands, cmd)
	}
	return s, nil
}
