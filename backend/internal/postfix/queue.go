// Package postfix reads the mail waiting to be sent. The Postfix container answers each connection on the
// private Docker network with the output of `postqueue -j`, and accepts no command.
package postfix

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

type Recipient struct {
	Address string `json:"address"`
	Reason  string `json:"reason" doc:"Why it was not sent yet; empty when not tried"`
}

type Message struct {
	ID         string      `json:"id"`
	Queue      string      `json:"queue" doc:"active, deferred, incoming, hold..."`
	ArrivedAt  int64       `json:"arrivedAt" doc:"Unix seconds"`
	Bytes      int64       `json:"bytes"`
	Sender     string      `json:"sender" doc:"Empty for a bounce"`
	Recipients []Recipient `json:"recipients"`
}

func Queue(ctx context.Context, addr string) ([]Message, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	end, _ := ctx.Deadline()
	_ = c.SetDeadline(end)
	return parse(c)
}

// parse reads one JSON object per message.
func parse(r io.Reader) ([]Message, error) {
	out := []Message{}
	for dec := json.NewDecoder(r); ; {
		var m struct {
			Queue      string `json:"queue_name"`
			ID         string `json:"queue_id"`
			Arrival    int64  `json:"arrival_time"`
			Size       int64  `json:"message_size"`
			Sender     string `json:"sender"`
			Recipients []struct {
				Address string `json:"address"`
				Reason  string `json:"delay_reason"`
			} `json:"recipients"`
		}
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("mail queue: %w", err)
		}
		msg := Message{m.ID, m.Queue, m.Arrival, m.Size, m.Sender, []Recipient{}}
		for _, x := range m.Recipients {
			msg.Recipients = append(msg.Recipients, Recipient{x.Address, x.Reason})
		}
		out = append(out, msg)
	}
}
