package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStudioHardware(t *testing.T) {
	m := SystemPerformanceMemory{TotalBytes: 503 << 30}
	if !limitInstanceMemory(&m, "96636764160", "2147483648") || m.TotalBytes != 90<<30 || m.UsedBytes != 2<<30 || m.AvailableBytes != 88<<30 {
		t.Fatalf("memory scope: %+v", m)
	}
	if limitInstanceMemory(&m, "max", "120") || limitInstanceMemory(&m, "3", "?") || m.TotalBytes != 90<<30 {
		t.Fatal("invalid cgroup replaced usable metrics")
	}
	rows := parseGPUs([]byte("0, NVIDIA GeForce RTX 4080 SUPER, 0, 570, 32760, 34, 28.20\n1, GPU B, N/A, 10, 1024, [N/A], N/A\n"))
	if len(rows) != 2 || *rows[0].MemoryTotalMiB != 32760 || *rows[0].Utilization != 0 || rows[1].PowerWatts != nil || rows[1].Temperature != nil || rows[1].Utilization != nil {
		t.Fatal(rows)
	}
}

func TestStudioCatalog(t *testing.T) {
	for _, address := range []string{"http://127.0.0.1:1234/other", "https://example.org", "http://localhost:8188", "http://192.0.2.1:8188"} {
		if _, err := scanStudioCatalog(context.Background(), address); err == nil {
			t.Fatal(address)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error(r.Method)
		}
		switch r.URL.Path {
		case "/models/LLM":
			fmt.Fprint(w, `["b.gguf","a.gguf"]`)
		case "/models/vae":
			http.Redirect(w, r, "/models/LLM", 302)
		case "/userdata":
			if r.URL.Query().Get("dir") != "workflows" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `["视频工作流/1.json"]`)
		default:
			fmt.Fprint(w, "[]")
		}
	}))
	defer server.Close()
	result, err := scanStudioCatalog(context.Background(), server.URL)
	if err != nil || len(result.Unavailable) != 1 || result.Unavailable[0] != "vae" || result.Entries["LLM"][0] != "a.gguf" || len(result.Entries["workflows"]) != 1 {
		t.Fatal(result, err)
	}
}
