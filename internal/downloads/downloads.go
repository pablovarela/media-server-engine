package downloads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/pablovarela/media-server-engine/internal/installation"
	"github.com/pablovarela/media-server-engine/internal/paint"
	"github.com/pablovarela/media-server-engine/internal/secrets"
)

const (
	flag  = "Found executable file"
	noKey = "no API key in the installation's secrets, skipped"
)

var (
	ErrNotAllRemoved = errors.New("some flagged downloads could not be removed")
	ErrNotRead       = errors.New("a queue could not be read")
	apps             = []struct {
		name, title string
		port        int
		key         string
		missing     string
		search      map[string]any
	}{
		{"sonarr", "Sonarr", 8989, "SONARR_API_KEY", "episodes", map[string]any{"name": "MissingEpisodeSearch", "monitored": true}},
		{"radarr", "Radarr", 7878, "RADARR_API_KEY", "movies", map[string]any{"name": "MissingMoviesSearch"}},
	}
)

type record struct {
	ID             int    `json:"id"`
	DownloadID     string `json:"downloadId"`
	Title          string `json:"title"`
	StatusMessages []struct {
		Messages []string `json:"messages"`
	} `json:"statusMessages"`
}

func Clean(ctx context.Context, client *http.Client, i *installation.Installation, pageSize int, out, errOut io.Writer) error {
	keys, err := installedKeys(i)
	if err != nil {
		_, _ = fmt.Fprintln(out, "could not read the installation's secrets, no queue checked")
		return ErrNotRead
	}
	allRemoved, allRead := true, true
	for _, app := range apps {
		q := queue{client: client, base: fmt.Sprintf("http://localhost:%d/api/v3/queue", app.port), title: app.title, key: keys[app.key]}
		if q.key == "" {
			_, _ = fmt.Fprintf(out, "%s: %s\n", app.name, noKey)
			continue
		}
		found, total, err := q.flagged(ctx, pageSize)
		if err != nil {
			_, _ = fmt.Fprintf(out, "%s: queue not reachable, skipped\n", app.name)
			allRead = false
			continue
		}
		downloads := oncePerDownload(found)
		_, _ = fmt.Fprintf(out, "%s: %s\n", app.name, checked(total, len(downloads)))
		for _, r := range downloads {
			if err := q.remove(ctx, r.ID); err != nil {
				_, _ = fmt.Fprintln(errOut, paint.Stderr.Failure(fmt.Sprintf("%s: could not remove %s: %v", app.name, r.Title, err)))
				allRemoved = false
				continue
			}
			_, _ = fmt.Fprintln(out, paint.Stdout.Success(fmt.Sprintf("%s: removed and blocklisted %s", app.name, r.Title)))
		}
	}
	if !allRemoved {
		return ErrNotAllRemoved
	}
	if !allRead {
		return ErrNotRead
	}
	return nil
}

func oncePerDownload(records []record) []record {
	seen := map[string]bool{}
	var downloads []record
	for _, r := range records {
		id := r.DownloadID
		if id == "" {
			id = fmt.Sprint(r.ID)
		}
		if !seen[id] {
			seen[id] = true
			downloads = append(downloads, r)
		}
	}
	return downloads
}

func checked(total, flagged int) string {
	if total == 0 {
		return "the queue is empty"
	}
	items := "items"
	if total == 1 {
		items = "item"
	}
	if flagged == 0 {
		return fmt.Sprintf("checked %d queued %s, none flagged as executable", total, items)
	}
	return fmt.Sprintf("checked %d queued %s, %d flagged as executable", total, items, flagged)
}

func installedKeys(i *installation.Installation) (map[string]string, error) {
	text, err := os.ReadFile(filepath.Join(i.State, ".secrets", "apps.env")) //nolint:gosec // the installation's decrypted secrets
	if err != nil {
		return nil, fmt.Errorf("could not read the installation's secrets: %w", err)
	}
	return secrets.Dotenv(text), nil
}

type queue struct {
	client *http.Client
	base   string
	title  string
	key    string
}

func (q queue) flagged(ctx context.Context, pageSize int) ([]record, int, error) {
	var found []record
	for page := 1; ; page++ {
		var listed struct {
			TotalRecords int      `json:"totalRecords"`
			Records      []record `json:"records"`
		}
		if err := q.call(ctx, http.MethodGet, fmt.Sprintf("%s?page=%d&pageSize=%d", q.base, page, pageSize), nil, &listed); err != nil {
			return nil, 0, err
		}
		for _, r := range listed.Records {
			if isFlagged(r) {
				found = append(found, r)
			}
		}
		if page*pageSize >= listed.TotalRecords {
			return found, listed.TotalRecords, nil
		}
	}
}

func isFlagged(r record) bool {
	for _, status := range r.StatusMessages {
		for _, message := range status.Messages {
			if strings.Contains(message, flag) {
				return true
			}
		}
	}
	return false
}

func (q queue) remove(ctx context.Context, id int) error {
	return q.call(ctx, http.MethodDelete, fmt.Sprintf("%s/%d?removeFromClient=true&blocklist=true&skipRedownload=false", q.base, id), nil, nil)
}

func (q queue) call(ctx context.Context, method, url string, body, into any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, payload)
	if err != nil {
		return err
	}
	request.Header.Set("X-Api-Key", q.key)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := q.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return &answeredError{title: q.title, status: response.StatusCode}
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(into)
}

type answeredError struct {
	title  string
	status int
}

func (e *answeredError) Error() string {
	return fmt.Sprintf("%s answered %d %s", e.title, e.status, http.StatusText(e.status))
}
