package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestStudioTextStream(t *testing.T) {
	text := studioRequest("ahab-qwen38", studioFlows()["ahab-qwen38"]).CapabilityConfig.Text
	if text.Streaming == nil || !*text.Streaming {
		t.Fatal("missing streaming capability")
	}
	for _, mode := range []string{"agent", "plain", "disconnect", "unavailable", "rejected", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			var posts atomic.Int32
			var got strings.Builder
			type peer struct {
				id   string
				conn *websocket.Conn
			}
			connected := make(chan peer, 1)
			closed := make(chan struct{})
			deltas := make(chan string, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/ws":
					if mode == "unavailable" {
						http.NotFound(w, r)
						return
					}
					ws, err := websocket.Accept(w, r, nil)
					if err != nil {
						t.Error(err)
						return
					}
					defer close(closed)
					defer ws.CloseNow()
					connected <- peer{r.URL.Query().Get("clientId"), ws}
					_, _, _ = ws.Read(ctx)
				case r.URL.Path == "/prompt":
					posts.Add(1)
					var job map[string]any
					if err := json.NewDecoder(r.Body).Decode(&job); err != nil {
						t.Error(err)
						return
					}
					id := job["prompt_id"].(string)
					sid := job["client_id"].(string)
					if mode == "unavailable" {
						if strings.HasPrefix(sid, "ahab-text-") {
							t.Error("requested streaming without a socket")
						}
					} else {
						var p peer
						select {
						case p = <-connected:
						case <-ctx.Done():
							t.Error("no websocket before prompt")
							return
						}
						if p.id != sid || !strings.HasSuffix(sid, "-"+id) {
							t.Error("sid mismatch")
						}
						if mode == "rejected" {
							http.Error(w, "rejected", 400)
							return
						}
						send := func(prompt string, n int, delta string) {
							b := fmt.Sprintf(`{"type":"ahab_text_delta","data":{"prompt_id":%q,"seq":%d,"delta":%q}}`, prompt, n, delta)
							if err := p.conn.Write(ctx, websocket.MessageText, []byte(b)); err != nil {
								t.Error(err)
							}
						}
						send("unrelated", 1, "串线")
						send(id, 1, "创")
						send(id, 1, "重复")
						send(id, 2, "作")
						for range 2 {
							select {
							case d := <-deltas:
								got.WriteString(d)
							case <-ctx.Done():
								t.Error("not streamed before history")
								return
							}
						}
						if mode == "disconnect" {
							send(id, 4, "缺失片段之后")
						}
						if mode == "cancel" {
							cancel()
							return
						}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"prompt_id": id})
				case strings.HasPrefix(r.URL.Path, "/history/"):
					fmt.Fprintf(w, `{%q:{"status":{"completed":true},"outputs":{"8":{"text":["创作台"]}}}}`, strings.TrimPrefix(r.URL.Path, "/history/"))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			in := canvasGenerationInput{Mode: "text", StreamText: true, OnTextDelta: func(d string) { deltas <- d }}
			if mode == "agent" {
				in.AgentRequests = &agentToolRequests{}
			}
			result, err := (&Service{}).executeStudioGraph(ctx, studioComfy{server.URL, server.Client()}, studioGraph{}, in)
			if mode == "rejected" || mode == "cancel" {
				if err == nil {
					t.Fatal("expected failure")
				}
			} else if err != nil || result["text"] != "创作台" {
				t.Fatalf("final: %v %v", result, err)
			}
			if mode != "unavailable" {
				select {
				case <-closed:
				case <-time.After(time.Second):
					t.Fatal("leaked socket")
				}
				if mode != "rejected" && got.String() != "创作" {
					t.Errorf("unexpected draft %q", got.String())
				}
			}
			if posts.Load() != 1 || len(deltas) != 0 {
				t.Error("replay or duplicate submission")
			}
		})
	}
}

func TestStudioTextStreamDisabled(t *testing.T) {
	ctx := context.Background()
	for _, in := range []canvasGenerationInput{
		{Mode: "text"},
		{Mode: "video", StreamText: true},
		{Mode: "text", StreamText: true, Metadata: map[string]any{"dramaJobKind": "script"}},
	} {
		in.OnTextDelta = func(string) { t.Error("unexpected delta") }
		if stop := (studioComfy{}).openTextStream(ctx, studioSubmission(ctx, nil, in), in); stop != nil {
			stop()
			t.Error("unexpected connection")
		}
	}
	p := newTaskTextStreamPublisher(nil, "", "")
	p.Publish("\n")
	p.flush()
	if p.buffer.String() != "\n" || p.disabled {
		t.Error("whitespace lost or streaming disabled")
	}
	p.Close()
}
