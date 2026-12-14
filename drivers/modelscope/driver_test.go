package modelscope

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
)

func TestPublicRepositories(t *testing.T) {
	if os.Getenv("MODELSCOPE_LIVE") != "1" {
		t.Skip("requires ModelScope network access")
	}
	for kind, id := range map[string]string{"model": "Qwen/Qwen2.5-0.5B", "dataset": "AI-ModelScope/alpaca-gpt4-data-zh"} {
		d := ModelScope{Addition: Addition{RepoType: kind, RepoID: id}}
		if err := d.Init(t.Context()); err != nil {
			t.Errorf("%s: %v", kind, err)
			continue
		}
		t.Log(kind, d.branch)
	}
	nested := ModelScope{Addition: Addition{RepoType: "model", RepoID: "BAAI/bge-m3", Revision: "master", RootPath: driver.RootPath{RootFolderPath: "/1_Pooling"}}}
	if err := nested.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyAndInvalidListings(t *testing.T) {
	for _, id := range []string{"https://host/x", "a/..", "a/b/c", "a/%2e"} {
		if repoID.MatchString(id) {
			t.Error(id)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("Revision") {
		case "empty":
			fmt.Fprint(w, `{"Code":200,"Data":{"Files":[]}}`)
		case "missing":
			fmt.Fprint(w, `{"Code":200,"Data":{"Files":null}}`)
		default:
			fmt.Fprint(w, `{"Code":10020000400,"Data":null}`)
		}
	}))
	defer server.Close()
	d := ModelScope{Addition: Addition{RepoType: "model"}, client: server.Client(), repoURL: server.URL}
	for _, revision := range []string{"empty", "missing", "invalid"} {
		d.branch = revision
		files, err := d.list(t.Context(), "/")
		if (err == nil) != (revision == "empty") || len(files) != 0 {
			t.Error(revision, files, err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	if _, err := d.list(ctx, "/"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestModelDownloadFilename(t *testing.T) {
	d := ModelScope{Addition: Addition{RepoType: "model", RepoID: "owner/model", RootPath: driver.RootPath{RootFolderPath: "/"}}, branch: "master"}
	file := &model.Object{Path: "/voices/voice #1.zip"}
	link, err := d.Link(t.Context(), file, model.LinkArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if link.URL != "https://modelscope.cn/models/owner/model/resolve/master/voices/voice%20%231.zip" {
		t.Fatal(link.URL)
	}
}

func TestDatasetPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("Root") != "子" || q.Get("Revision") != "v+" || q.Get("Recursive") != "False" {
			t.Error(q)
		}
		switch q.Get("PageNumber") {
		case "1":
			fmt.Fprint(w, `{"Code":200,"Data":{"files":[{"Type":"tree","Path":"子/a"}],"TotalCount":2}}`)
		case "2":
			fmt.Fprint(w, `{"Code":200,"Data":[{"Type":"blob","Path":"子/文 +%#","Size":4}],"TotalCount":2}`)
		default:
			t.Error(q)
		}
	}))
	defer server.Close()
	d := ModelScope{Addition: Addition{RepoType: "dataset", RepoID: "owner/data", RootPath: driver.RootPath{RootFolderPath: "/子"}}, client: server.Client(), repoURL: server.URL, branch: "v+"}
	files, err := d.list(t.Context(), "/子")
	if err != nil || len(files) != 2 || !files[0].IsDir() || files[1].GetSize() != 4 {
		t.Fatal(files, err)
	}
	link, err := d.Link(t.Context(), files[1], model.LinkArgs{})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.Path != "/datasets/owner/data/resolve/v+/子/文 +%#" || u.RawQuery != "" || u.Fragment != "" {
		t.Fatal(link.URL)
	}
	for _, p := range []string{"/子2/a", "/子/../x", "/子/a\\b"} {
		if _, err := d.relative(p); err == nil {
			t.Error(p)
		}
	}
}

func TestListingErrors(t *testing.T) {
	for _, status := range []int{401, 403, 404, 429, 200} {
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(status)
			fmt.Fprint(w, `{"Code":200,"Data":[{"Type":"blob","Path":"a"}],"TotalCount":2}`)
		}))
		d := ModelScope{Addition: Addition{RepoType: "dataset"}, client: server.Client(), repoURL: server.URL}
		_, err := d.list(t.Context(), "/")
		server.Close()
		want := 1
		if status == 429 {
			want = 3
		} else if status == 200 {
			want = 2
		}
		if err == nil || calls != want {
			t.Fatal(status, err, calls)
		}
	}
}

func TestModelLimits(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"Code":200,"Data":[%s]}`, strings.TrimSuffix(strings.Repeat("{},", 3000), ","))
	}))
	defer server.Close()
	d := ModelScope{Addition: Addition{RepoType: "model"}, client: server.Client(), repoURL: server.URL}
	if _, err := d.list(t.Context(), "/"); err == nil || !strings.Contains(err.Error(), "3000") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.list(ctx, "/"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
