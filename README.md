# rmate-go

`rmate` opens files from a remote machine in TextMate over an SSH tunnel or a UNIX socket. This is a Go version of the original Ruby program, [textmate/rmate](https://github.com/textmate/rmate) 1.5.10, and builds into a single binary for Linux and macOS.

> **Disclaimer:** The conversion from Ruby to Go, including the tests and the build system, was made by AI. Review it before relying on it.

## Install

Requires Go 1.27. Install the latest release as `rmate-go` in the Go bin directory:

```sh
go install github.com/skoszewski/rmate-go@latest
```

Or build `rmate` from a checkout:

```sh
go build -o rmate .
```

## Usage

Forward the TextMate port when connecting to the remote machine:

```sh
ssh -R 52698:localhost:52698 user@example.com
```

Open a file from the remote machine:

```sh
rmate file.txt
```

Run `rmate --help` for all options.

## Releasing

`release.py` releases the newest entry of `CHANGELOG.md`:

```sh
./release.py -n        # print what a release would do
./release.py           # commit with the entry's summary as the message
./release.py --push    # commit if needed, tag the version and push, which starts the build
./release.py --no-tag  # commit an internal release, without a tag
```

## License

[MIT](LICENSE), the license of the original project.
