package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

/*
session is everything needed to talk to TextMate: connection settings, the
commands to send and the tokens for which saves are accepted.
*/
type session struct {
	Settings settings
	Commands []openCommand
	Files    []string
}

/*
run connects to the server, sends the open commands and handles replies until
the server closes the connection.
*/
func (s *session) run(log io.Writer) error {
	if !s.Settings.Verbose {
		log = io.Discard
	}

	conn, err := s.dial(log)
	if err != nil {
		return err
	}
	defer conn.Close()

	r := bufio.NewReader(conn)
	info, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("reading server greeting: %w", err)
	}
	fmt.Fprintf(log, "Connect: '%s'\n", strings.TrimRight(info, "\r\n"))

	w := bufio.NewWriter(conn)
	for _, cmd := range s.Commands {
		cmd.write(w)
	}
	w.WriteString(".\n")
	if err := w.Flush(); err != nil {
		return fmt.Errorf("sending commands: %w", err)
	}

	for {
		if _, err := r.Peek(1); errors.Is(err, io.EOF) {
			break
		}
		rep, err := readReply(r)
		if err != nil {
			return err
		}
		switch rep.command {
		case "save":
			// Only files opened by this invocation may be written; stdin is never among them.
			if !slices.Contains(s.Files, rep.token) {
				fmt.Fprintf(log, "Skipping save, %q was not opened as a file.\n", rep.token)
				continue
			}
			save(rep.token, rep.data, log)
		case "close":
			fmt.Fprintf(log, "Closed %s\n", rep.token)
		default:
			return fmt.Errorf("received unknown command %q, exiting", rep.command)
		}
	}
	fmt.Fprintln(log, "Done")
	return nil
}

/*
dial prefers the UNIX socket if its path exists and falls back to TCP otherwise.
*/
func (s *session) dial(log io.Writer) (net.Conn, error) {
	if s.Settings.UnixSocket != "" {
		path, err := expandPath(s.Settings.UnixSocket)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(path); err == nil {
			fmt.Fprintf(log, "Using UNIX socket to connect: '%s'\n", path)
			conn, err := net.Dial("unix", path)
			if err != nil {
				return nil, fmt.Errorf("error connecting to '%s': %w", path, err)
			}
			return conn, nil
		}
	}

	addr := net.JoinHostPort(s.Settings.Host, strconv.Itoa(s.Settings.Port))
	fmt.Fprintf(log, "Using TCP socket to connect: '%s'\n", addr)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("error connecting to '%s': %w", addr, err)
	}
	return conn, nil
}

/*
save writes data to path, keeping a backup copy of the previous contents for
the duration of the write. The backup is left in place if the write fails.
Failures are logged and do not end the session.
*/
func save(path string, data []byte, log io.Writer) {
	info, statErr := os.Stat(path)
	exists := statErr == nil
	if exists && unix.Access(path, unix.W_OK) != nil {
		fmt.Fprintln(log, "Skipping save, file not writable.")
		return
	}
	fmt.Fprintf(log, "Saving %s\n", path)

	backup := path + "~"
	for {
		if _, err := os.Stat(backup); err != nil {
			break
		}
		backup += "~"
	}

	if exists {
		if err := copyPreserving(path, backup, info); err != nil {
			fmt.Fprintf(log, "Save failed! %v\n", err)
			return
		}
	}
	if err := os.WriteFile(path, data, 0o666); err != nil {
		fmt.Fprintf(log, "Save failed! %v\n", err)
		return
	}
	if exists {
		if err := os.Remove(backup); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(log, "Removing backup failed! %v\n", err)
		}
	}
}

/*
copyPreserving copies src to a new file dst with the mode and modification time from info.
*/
func copyPreserving(src, dst string, info fs.FileInfo) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Chmod(info.Mode()), out.Close()); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}
