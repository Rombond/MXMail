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

var (
	ErrLogin    = errors.New("login refused")
	ErrNoFolder = errors.New("folder refused")
)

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

// Watch opens a folder and calls onMail when it holds or receives messages, until ctx ends or the
// connection fails. The server announces new mail itself (IMAP IDLE), so nothing is polled.
// onMail runs on this goroutine: what arrives meanwhile is announced when it returns.
func (c *Client) Watch(ctx context.Context, folder string, renew time.Duration, onReady, onMail func()) error {
	stop := context.AfterFunc(ctx, func() { c.conn.Close() })
	defer stop()
	lines, ok, err := c.command(fmt.Sprintf(`SELECT "%s"`, quoter.Replace(folder)))
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoFolder
	}
	count := 0
	for _, l := range lines {
		count, _ = track(count, l)
	}
	pending := count > 0
	for {
		c.n++
		tag := fmt.Sprintf("a%d ", c.n)
		_ = c.conn.SetDeadline(time.Now().Add(30 * time.Second))
		if _, err := fmt.Fprintf(c.conn, "%sIDLE\r\n", tag); err != nil {
			return err
		}
		done := false // DONE sent, waiting for the tagged answer
		for finished := false; !finished; {
			line, err := c.r.ReadString('\n')
			var timeout net.Error
			switch {
			case err != nil && !done && line == "" && errors.As(err, &timeout) && timeout.Timeout():
				// Renew before the server (30 min) or a router forgets the connection.
				_ = c.conn.SetDeadline(time.Now().Add(30 * time.Second))
				if _, err := fmt.Fprint(c.conn, "DONE\r\n"); err != nil {
					return err
				}
				done = true
				continue
			case err != nil:
				return err
			case strings.HasPrefix(line, "+"):
				onReady()
				_ = c.conn.SetDeadline(time.Now().Add(renew))
			case strings.HasPrefix(line, tag):
				if !done || !strings.HasPrefix(line, tag+"OK") {
					return fmt.Errorf("IDLE refused: %s", strings.TrimSpace(line))
				}
				finished = true
			case strings.HasPrefix(line, "* BYE"):
				return errors.New("server closed the connection")
			default:
				var more bool
				count, more = track(count, line)
				pending = pending || more
			}
			// A burst is announced line by line: read what is already here, then sync once.
			if pending && !done && !finished && c.r.Buffered() == 0 {
				pending = false
				onMail()
				_ = c.conn.SetDeadline(time.Now().Add(renew))
			}
		}
	}
}

// track follows the message count from "* 3 EXISTS" and "* 1 EXPUNGE"; more means mail arrived.
func track(count int, line string) (int, bool) {
	f := strings.Fields(line)
	if len(f) != 3 || f[0] != "*" {
		return count, false
	}
	n, err := strconv.Atoi(f[1])
	switch {
	case err != nil:
		return count, false
	case f[2] == "EXISTS":
		return n, n > count
	case f[2] == "EXPUNGE":
		return max(count-1, 0), false
	}
	return count, false
}
