package modelscope

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const pageSize = 100

type entry struct {
	Path, Type, Sha256  string
	Size, CommittedDate int64
}

func (d *ModelScope) get(ctx context.Context, target string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	for attempt := 0; ; attempt++ {
		resp, err := d.client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == 200 {
			return resp.Body, nil
		}
		resp.Body.Close()
		if resp.StatusCode != 429 || attempt >= 2 {
			return nil, fmt.Errorf("ModelScope HTTP %d", resp.StatusCode)
		}
		seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
		if err != nil || seconds < 0 {
			seconds = attempt + 1
		}
		if seconds > 10 {
			return nil, errors.New("ModelScope HTTP 429: retry later")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(seconds) * time.Second):
		}
	}
}

// Read the Git server's advertised HEAD without requiring a Git executable.
func (d *ModelScope) defaultBranch(ctx context.Context, id string) (string, error) {
	body, err := d.get(ctx, "https://modelscope.cn/"+id+".git/info/refs?service=git-upload-pack")
	if err != nil {
		return "", err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, 65536))
	if err != nil {
		return "", err
	}
	for _, field := range strings.Fields(string(data)) {
		if branch, ok := strings.CutPrefix(field, "symref=HEAD:refs/heads/"); ok && branch != "" {
			return branch, nil
		}
	}
	return "", errors.New("ModelScope did not advertise HEAD; set revision explicitly")
}

func (d *ModelScope) page(ctx context.Context, root string, page int) ([]entry, *int, error) {
	q := url.Values{"Revision": {d.branch}, "Recursive": {"False"}}
	if root != "" {
		q.Set("Root", root)
	}
	endpoint := "/files"
	if d.RepoType == "dataset" {
		endpoint = "/tree"
		q.Set("PageNumber", strconv.Itoa(page))
		q.Set("PageSize", strconv.Itoa(pageSize))
	}
	body, err := d.get(ctx, d.repoURL+endpoint+"?"+q.Encode())
	if err != nil {
		return nil, nil, err
	}
	defer body.Close()
	var response struct {
		Code       int64
		Data       json.RawMessage
		TotalCount *int
	}
	if err = json.NewDecoder(body).Decode(&response); err != nil {
		return nil, nil, err
	}
	if response.Code != 200 {
		return nil, nil, fmt.Errorf("ModelScope API code %d", response.Code)
	}
	var result struct {
		Files      []entry
		TotalCount *int
	}
	if len(response.Data) > 0 && response.Data[0] == '[' {
		err = json.Unmarshal(response.Data, &result.Files)
	} else {
		err = json.Unmarshal(response.Data, &result)
	}
	if err != nil {
		return nil, nil, err
	}
	if result.Files == nil {
		return nil, nil, errors.New("missing ModelScope files")
	}
	if result.TotalCount == nil {
		result.TotalCount = response.TotalCount
	}
	return result.Files, result.TotalCount, nil
}
