# Changelog

## 1.0.0 - 2026-12-16 08:57:36 +0100

feature: Go port of rmate, the TextMate remote editing client.

- Files and standard input of a remote machine are opened in TextMate over TCP or a UNIX socket.
- Options, rmate.rc files and RMATE_* environment variables follow rmate 1.5.10.
- Saves are accepted only for files opened by the running invocation; saves of a standard input
  buffer are ignored.
- File names and --name, --type and --line values containing line breaks are rejected.
- Release archives are built for Linux and macOS, amd64 and arm64.
- The program is installed with go install github.com/skoszewski/rmate-go@latest.
