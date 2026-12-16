package main

import (
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// backgroundEnv marks a process as the background child of an rmate invocation.
const backgroundEnv = "RMATE_INTERNAL_BACKGROUND"

/*
startBackground re-executes the current binary and hands the session over to
it on stdin. It returns as soon as the child has received the session.
*/
func startBackground(s *session) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locating executable: %w", err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), backgroundEnv+"=1")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("creating pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting background process: %w", err)
	}
	if err := errors.Join(gob.NewEncoder(stdin).Encode(s), stdin.Close()); err != nil {
		return fmt.Errorf("passing session to background process: %w", err)
	}
	return cmd.Process.Release()
}

/*
runBackground receives a session from the parent process and runs it.
*/
func runBackground() error {
	var s session
	if err := gob.NewDecoder(os.Stdin).Decode(&s); err != nil {
		return fmt.Errorf("receiving session: %w", err)
	}
	return s.run(os.Stderr)
}
