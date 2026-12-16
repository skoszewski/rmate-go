package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary act as rmate for the end-to-end tests.
func TestMain(m *testing.M) {
	if os.Getenv("RMATE_TEST_MAIN") != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	os.WriteFile(path, []byte("old"), 0o640)
	os.WriteFile(path+"~", []byte("unrelated"), 0o600)

	save(path, []byte("new"), io.Discard)

	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Errorf("file contains %q", got)
	}
	if got, _ := os.ReadFile(path + "~"); string(got) != "unrelated" {
		t.Errorf("existing backup-named file contains %q", got)
	}
	if _, err := os.Stat(path + "~~"); !os.IsNotExist(err) {
		t.Errorf("backup was not removed: %v", err)
	}
}

func TestCopyPreserving(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	os.WriteFile(src, []byte("content"), 0o600)
	os.Chmod(src, 0o640)
	mtime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(src, mtime, mtime)
	info, _ := os.Stat(src)

	if err := copyPreserving(src, dst, info); err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode() != info.Mode() || !got.ModTime().Equal(mtime) {
		t.Errorf("got %v %v", got.Mode(), got.ModTime())
	}
}

func TestLineBreaksRejected(t *testing.T) {
	for _, cfg := range []*settings{
		{paths: []string{"a\nb"}},
		{names: []string{"a\rb"}},
		{types: []string{"a\nb"}},
		{lines: []string{"1\ntoken: x"}},
	} {
		if _, err := newSession(cfg, strings.NewReader(""), false, io.Discard); err == nil {
			t.Errorf("%+v: expected an error", *cfg)
		}
	}
}

/*
TestEndToEnd runs rmate against a fake TextMate server which answers with a
save for the opened token, a save for a path that was never opened and a close.
*/
func TestEndToEnd(t *testing.T) {
	for _, network := range []string{"tcp", "unix"} {
		for _, wait := range []bool{true, false} {
			for _, stdin := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/wait=%v/stdin=%v", network, wait, stdin), func(t *testing.T) {
					clearEnv(t)
					dir, err := os.MkdirTemp("", "rm")
					if err != nil {
						t.Fatal(err)
					}
					defer os.RemoveAll(dir)

					args := []string{}
					var ln net.Listener
					if network == "unix" {
						socket := filepath.Join(dir, "s")
						ln, err = net.Listen("unix", socket)
						args = append(args, "-s", socket)
					} else {
						ln, err = net.Listen("tcp", "127.0.0.1:0")
						if err == nil {
							args = append(args, "-s", filepath.Join(dir, "none"), "--host", "127.0.0.1",
								"-p", strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
						}
					}
					if err != nil {
						t.Fatal(err)
					}
					defer ln.Close()

					token := filepath.Join(dir, "file")
					os.WriteFile(token, []byte("before\n"), 0o600)
					victim := filepath.Join(dir, "victim")
					os.WriteFile(victim, []byte("safe\n"), 0o600)
					if stdin {
						token = "-"
					}
					args = append(args, token)
					if wait {
						args = append(args, "-w")
					}

					served := make(chan error, 1)
					go func() {
						conn, err := ln.Accept()
						if err != nil {
							served <- err
							return
						}
						defer conn.Close()
						conn.SetDeadline(time.Now().Add(10 * time.Second))
						fmt.Fprint(conn, "fake TextMate\n")
						r := bufio.NewReader(conn)
						for {
							line, err := r.ReadString('\n')
							if err != nil {
								served <- err
								return
							}
							if line == ".\n" {
								break
							}
						}
						_, err = fmt.Fprintf(conn, "save\ntoken: %s\ndata: 6\nafter\n\nsave\ntoken: %s\ndata: 6\npwned\n\nclose\ntoken: %s\n\n", token, victim, token)
						if err != nil {
							served <- err
							return
						}
						// Half-close, then wait for the client to finish handling the replies.
						conn.(interface{ CloseWrite() error }).CloseWrite()
						_, err = io.Copy(io.Discard, r)
						served <- err
					}()

					cmd := exec.Command(os.Args[0], args...)
					cmd.Dir = dir
					cmd.Env = append(os.Environ(), "RMATE_TEST_MAIN=1", "HOME="+dir)
					cmd.Stdin = strings.NewReader("from stdin\n")
					// Capture the output of rmate and its background child in a file.
					log, err := os.Create(filepath.Join(dir, "log"))
					if err != nil {
						t.Fatal(err)
					}
					defer log.Close()
					cmd.Stdout, cmd.Stderr = log, log
					if err := cmd.Run(); err != nil {
						out, _ := os.ReadFile(log.Name())
						t.Fatalf("rmate: %v\n%s", err, out)
					}
					select {
					case err := <-served:
						if err != nil {
							t.Fatal(err)
						}
					case <-time.After(15 * time.Second):
						t.Fatal("session did not finish")
					}

					if got, _ := os.ReadFile(victim); string(got) != "safe\n" {
						t.Errorf("file that was not opened contains %q", got)
					}
					if stdin {
						if _, err := os.Stat(filepath.Join(dir, "-")); !os.IsNotExist(err) {
							t.Errorf("a file named - was created: %v", err)
						}
					} else if got, _ := os.ReadFile(token); string(got) != "after\n" {
						t.Errorf("opened file contains %q", got)
					}
				})
			}
		}
	}
}
