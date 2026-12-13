package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/model"
)

// The studio can operate without ComfyUI. Catalog and startup share the same
// loopback discovery. Never accept a destination, path or proxy from the client.
type StudioCatalog struct {
	Endpoint    string              `json:"endpoint"`
	Entries     map[string][]string `json:"entries"`
	Unavailable []string            `json:"unavailable"`
}

var studioFolders = []string{"diffusion_models", "LLM", "checkpoints", "text_encoders", "loras", "vae", "workflows"}

// Only the image's server-side loopback configuration enables the local studio.
// Request parameters and client-side model labels cannot select this mode.
func studioLocalMode() bool {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(os.Getenv("AHAB_COMFYUI_URL")), "/"))
	return err == nil && studioLoopbackURL(u)
}

func studioLoopbackURL(u *url.URL) bool {
	return u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback() && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && u.Port() != ""
}

func (s *Service) studioUnmetered(channelID string) bool {
	if channelID != studioChannelID || !studioLocalMode() {
		return false
	}
	channel, err := s.repo.SystemChannel(channelID)
	return err == nil && channel.Enabled && channel.BaseURL == studioInternalURL
}

func (s *Service) StudioCatalog(ctx context.Context, actor *model.User) (*StudioCatalog, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	c, err := scanStudioCatalog(ctx, strings.TrimSpace(os.Getenv("AHAB_COMFYUI_URL")))
	if err != nil {
		return nil, err
	}
	return c, s.syncStudioCatalog(actor, c)
}

func scanStudioCatalog(ctx context.Context, endpoint string) (*StudioCatalog, error) {
	result := &StudioCatalog{Endpoint: strings.TrimRight(endpoint, "/"), Entries: map[string][]string{}, Unavailable: []string{}}
	if endpoint == "" {
		return result, nil
	}
	u, err := url.Parse(result.Endpoint)
	if err != nil || !studioLoopbackURL(u) {
		return nil, errors.New("invalid local ComfyUI endpoint")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, folder := range studioFolders {
		wg.Go(func() {
			path := "/models/" + folder
			if folder == "workflows" {
				path = "/userdata?dir=workflows&recurse=true"
			}
			files, err := studioFileList(ctx, client, result.Endpoint+path)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				result.Unavailable = append(result.Unavailable, folder)
				return
			}
			result.Entries[folder] = files
		})
	}
	wg.Wait()
	sort.Strings(result.Unavailable)
	return result, nil
}

func studioFileList(ctx context.Context, client *http.Client, address string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("ComfyUI list unavailable")
	}
	var files []string
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&files); err != nil || files == nil {
		return nil, errors.New("invalid ComfyUI list")
	}
	sort.Strings(files)
	return files, nil
}
