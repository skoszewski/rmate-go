package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func TestOpenCommandWrite(t *testing.T) {
	headers := []header{{"token", "f"}}
	tests := []struct {
		name string
		cmd  openCommand
		want string
	}{
		{"no payload", openCommand{Headers: headers}, "open\ntoken: f\n\n"},
		{"empty payload", openCommand{Headers: headers, HasData: true}, "open\ntoken: f\ndata: 0\n\n\n"},
		{"with newline", openCommand{Headers: headers, HasData: true, Data: []byte("abc\n")}, "open\ntoken: f\ndata: 4\nabc\n\n"},
		{"without newline", openCommand{Headers: headers, HasData: true, Data: []byte("abc")}, "open\ntoken: f\ndata: 3\nabc\n\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			w := bufio.NewWriter(&out)
			tt.cmd.write(w)
			w.Flush()
			if out.String() != tt.want {
				t.Errorf("got %q, want %q", out.String(), tt.want)
			}
		})
	}
}

func TestReadReply(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("save\ntoken: a b\ndata: 7\nx\n\ny: z\nclose\ntoken: a b\n\n"))
	rep, err := readReply(r)
	if err != nil {
		t.Fatal(err)
	}
	if rep.command != "save" || rep.token != "a b" || string(rep.data) != "x\n\ny: z" {
		t.Fatalf("got %q %q %q", rep.command, rep.token, rep.data)
	}
	rep, err = readReply(r)
	if err != nil {
		t.Fatal(err)
	}
	if rep.command != "close" || rep.token != "a b" {
		t.Fatalf("got %q %q", rep.command, rep.token)
	}
}

func TestReadReplyErrors(t *testing.T) {
	for _, input := range []string{"save\ndata: -1\n\n", "save\ndata: x\n\n", "save\ndata: 10\nshort", "save\ntoken: a\n"} {
		if _, err := readReply(bufio.NewReader(strings.NewReader(input))); err == nil {
			t.Errorf("%q: expected an error", input)
		}
	}
}
