package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type header struct {
	Name  string
	Value string
}

/*
openCommand is an "open" request: ordered headers and, optionally, file contents.
*/
type openCommand struct {
	Headers []header
	HasData bool
	Data    []byte
}

/*
write encodes the command in the rmate wire format. The payload is followed by
a newline unless it already ends with one.
*/
func (c *openCommand) write(w *bufio.Writer) {
	w.WriteString("open\n")
	for _, h := range c.Headers {
		fmt.Fprintf(w, "%s: %s\n", h.Name, h.Value)
	}
	if c.HasData {
		fmt.Fprintf(w, "data: %d\n", len(c.Data))
		w.Write(c.Data)
		if !bytes.HasSuffix(c.Data, []byte("\n")) {
			w.WriteByte('\n')
		}
	}
	w.WriteByte('\n')
}

/*
reply is a command received from the server.
*/
type reply struct {
	command string
	token   string
	data    []byte
}

/*
readReply decodes a single server command: a name line, headers, inline data
blocks announced by "data" headers, and a terminating empty line.
*/
func readReply(r *bufio.Reader) (*reply, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("reading command: %w", err)
	}
	rep := &reply{command: strings.TrimRight(line, "\r\n")}

	var data bytes.Buffer
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("reading %q headers: %w", rep.command, err)
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, _ := strings.Cut(line, ": ")
		switch name {
		case "token":
			rep.token = value
		case "data":
			size, err := strconv.ParseInt(value, 10, 64)
			if err != nil || size < 0 {
				return nil, fmt.Errorf("invalid data size %q", value)
			}
			if _, err := io.CopyN(&data, r, size); err != nil {
				return nil, fmt.Errorf("reading %d bytes of data: %w", size, err)
			}
		}
	}
	rep.data = data.Bytes()
	return rep, nil
}
