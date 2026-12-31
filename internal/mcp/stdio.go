package mcp

import (
	"bufio"
	"fmt"
	"io"
	"os"
)

// ServeStdio reads newline-delimited JSON-RPC messages from in and writes
// responses to out. Logs belong on stderr; stdout is reserved for MCP messages.
func (s *Server) ServeStdio(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	// Allow large tool payloads such as base64 uploads.
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	w := bufio.NewWriter(out)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		resp := s.Handle(append([]byte(nil), line...))
		if len(resp) == 0 {
			continue
		}
		if _, err := w.Write(resp); err != nil {
			return err
		}
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
		if err := w.Flush(); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "mcp stdio: %v\n", err)
		return err
	}
	return nil
}
