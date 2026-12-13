package app

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// The local catalog validates a loopback HTTP endpoint. Subscribe before
// /prompt so the first tokens cannot race the connection. /history remains
// authoritative even when this optional connection disappears mid-turn.
func (c studioComfy) openTextStream(ctx context.Context, submission map[string]any, in canvasGenerationInput) func() {
	if in.Mode != "text" || !in.StreamText || in.OnTextDelta == nil {
		return nil
	}
	promptID := submission["prompt_id"].(string)
	// Restrict previews to assistant and plain text jobs, never structured plans.
	if !strings.HasPrefix(promptID, "a4ab9100-") && !strings.HasPrefix(promptID, "a4ab9101-") {
		return nil
	}
	sid := "ahab-text-" + submission["client_id"].(string) + "-" + promptID
	endpoint := "ws" + strings.TrimPrefix(c.endpoint, "http") + "/ws?clientId=" + url.QueryEscape(sid)
	dialCtx, stopDial := context.WithTimeout(ctx, 1500*time.Millisecond)
	conn, _, err := websocket.Dial(dialCtx, endpoint, &websocket.DialOptions{HTTPClient: c.client})
	stopDial()
	if err != nil {
		return nil
	}
	submission["client_id"] = sid
	streamCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer conn.CloseNow()
		conn.SetReadLimit(64 << 10)
		var last int
		for {
			kind, raw, err := conn.Read(streamCtx)
			if err != nil {
				return
			}
			if kind != websocket.MessageText {
				continue
			}
			var event struct {
				Type string `json:"type"`
				Data struct {
					ID    string `json:"prompt_id"`
					Seq   int    `json:"seq"`
					Delta string `json:"delta"`
				} `json:"data"`
			}
			if json.Unmarshal(raw, &event) != nil || event.Type != "ahab_text_delta" || event.Data.ID != promptID {
				continue
			}
			if event.Data.Seq <= last {
				continue
			}
			if event.Data.Seq != last+1 || streamCtx.Err() != nil {
				return // Don't concatenate fragments across a gap.
			}
			last = event.Data.Seq
			in.OnTextDelta(event.Data.Delta)
		}
	}()
	// Join the reader before the publisher flushes, also on failed submission,
	// cancellation, timeout, and malformed tool retries.
	return func() { cancel(); <-done }
}
