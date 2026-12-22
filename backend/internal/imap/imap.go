// Package imap is a tiny IMAP client: log in, and count what a mailbox holds.
package imap

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ErrLogin = errors.New("login refused")

type Client struct {
	conn net.Conn
	r    *bufio.Reader
	n    int
}

var quoter = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

// Login connects over TLS and authenticates. Close the client afterwards.
func Login(ctx context.Context, host string, conf *tls.Config, user, password string) (*Client, error) {
	if strings.ContainsAny(user+password, "\r\n\x00") {
		return nil, ErrLogin
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, err := (&tls.Dialer{Config: conf}).DialContext(ctx, "tcp", net.JoinHostPort(host, "993"))
	if err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	c := &Client{conn: conn, r: bufio.NewReader(conn)}
	if _, err = c.r.ReadString('\n'); err == nil {
		var ok bool
		if _, ok, err = c.command(fmt.Sprintf(`LOGIN "%s" "%s"`, quoter.Replace(user), quoter.Replace(password))); err == nil && !ok {
			err = ErrLogin
		}
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) command(cmd string) (lines []string, ok bool, err error) {
	c.n++
	tag := fmt.Sprintf("a%d ", c.n)
	if _, err := fmt.Fprintf(c.conn, "%s%s\r\n", tag, cmd); err != nil {
		return nil, false, err
	}
	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			return nil, false, err
		}
		if rest, done := strings.CutPrefix(line, tag); done {
			return lines, strings.HasPrefix(rest, "OK"), nil
		}
		lines = append(lines, line)
	}
}

func (c *Client) Close() {
	_, _ = fmt.Fprint(c.conn, "z LOGOUT\r\n")
	c.conn.Close()
}

type Usage struct{ Messages, Bytes int64 }

var statusLine = regexp.MustCompile(`\(MESSAGES (\d+) SIZE (\d+)\)\s*$`)

// Usage adds up every folder.
func (c *Client) Usage() (Usage, error) {
	lines, ok, err := c.command(`LIST "" "*" RETURN (STATUS (MESSAGES SIZE))`)
	if err != nil {
		return Usage{}, err
	}
	if !ok {
		return Usage{}, errors.New("LIST-STATUS refused")
	}
	return sum(lines), nil
}

func sum(lines []string) (u Usage) {
	for _, l := range lines {
		if m := statusLine.FindStringSubmatch(l); m != nil && strings.HasPrefix(l, "* STATUS ") {
			n, _ := strconv.ParseInt(m[1], 10, 64)
			b, _ := strconv.ParseInt(m[2], 10, 64)
			u.Messages += n
			u.Bytes += b
		}
	}
	return u
}
