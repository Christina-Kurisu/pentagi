package platform

import (
	"bytes"
	"fmt"
	"net"
)

type boundedListener struct{ net.Listener }
type boundedConn struct {
	net.Conn
	header []byte
	done   bool
	failed bool
}

func BoundedListener(listener net.Listener) net.Listener { return &boundedListener{listener} }
func (l *boundedListener) Accept() (net.Conn, error) {
	conn, e := l.Listener.Accept()
	if e != nil {
		return nil, e
	}
	return &boundedConn{Conn: conn}, nil
}
func (c *boundedConn) Read(b []byte) (int, error) {
	if c.failed {
		return 0, fmt.Errorf("header_budget")
	}
	n, e := c.Conn.Read(b)
	if c.done || n == 0 {
		return n, e
	}
	remaining := 8193 - len(c.header)
	take := n
	if take > remaining {
		take = remaining
	}
	c.header = append(c.header, b[:take]...)
	if end := bytes.Index(c.header, []byte("\r\n\r\n")); end >= 0 && end+4 <= 8192 {
		seen := map[string]bool{}
		for _, line := range bytes.Split(c.header[:end], []byte("\r\n"))[1:] {
			colon := bytes.IndexByte(line, ':')
			if colon < 0 {
				continue
			}
			name := string(bytes.ToLower(line[:colon]))
			if name == "content-length" || name == "authorization" {
				if seen[name] {
					c.failed = true
					return 0, fmt.Errorf("duplicate_control_header")
				}
				seen[name] = true
			}
		}
		c.done = true
		c.header = nil
		return n, e
	}
	if len(c.header) >= 8193 {
		c.failed = true
		return 0, fmt.Errorf("header_budget")
	}
	return n, e
}
