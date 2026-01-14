package deepgram

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
)

type Client struct {
	apiKey string
	conn   *websocket.Conn
}

func NewClient(apiKey string) *Client {
	return &Client{apiKey: apiKey}
}

func (c *Client) Connect(ctx context.Context) error {
	u := url.URL{Scheme: "wss", Host: "api.deepgram.com", Path: "/v1/listen"}
	q := u.Query()
	q.Add("model", "nova-3")
	q.Add("smart_format", "true")
	q.Add("punctuate", "true")
	u.RawQuery = q.Encode()

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	header := map[string][]string{"Authorization": {"Token " + c.apiKey}}

	conn, _, err := dialer.DialContext(ctx, u.String(), header)
	if err != nil {
		return err
	}
	c.conn = conn
	return nil
}

func (c *Client) SendAudio(data []byte) error {
	if c.conn == nil {
		return fmt.Errorf("no connection")
	}
	return c.conn.WriteMessage(websocket.BinaryMessage, data)
}

func (c *Client) Listen() chan Response {
	ch := make(chan Response)
	go func() {
		defer close(ch)
		for {
			if c.conn == nil {
				return
			}
			_, msg, err := c.conn.ReadMessage()
			if err != nil {
				return
			}

			var resp Response
			if err := json.Unmarshal(msg, &resp); err == nil {
				ch <- resp
			}
		}
	}()
	return ch
}

func (c *Client) Close() {
	if c.conn != nil {
		c.conn.WriteMessage(websocket.CloseMessage, []byte{})
		c.conn.Close()
	}
}
