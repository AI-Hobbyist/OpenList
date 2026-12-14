package handles

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OpenListTeam/OpenList/v4/drivers/modelscope"
	"github.com/OpenListTeam/OpenList/v4/internal/conf"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
	"github.com/OpenListTeam/OpenList/v4/internal/sign"
	"github.com/OpenListTeam/OpenList/v4/pkg/utils"
	"github.com/OpenListTeam/OpenList/v4/server/common"
	"github.com/OpenListTeam/OpenList/v4/server/middlewares"
	"github.com/gin-gonic/gin"
)

func TestModelScopePolicy(t *testing.T) {
	d := &modelscope.ModelScope{}
	d.WebProxy = true
	old := conf.SlicesMap[conf.ProxyTypes]
	defer func() { conf.SlicesMap[conf.ProxyTypes] = old }()
	conf.SlicesMap[conf.ProxyTypes] = []string{"md"}
	if common.ShouldProxy(d, "README.md") || !d.Config().NoUpload {
		t.Fatal("expected read-only direct downloads")
	}
	for _, field := range op.GetDriverInfoMap()["ModelScope"].Additional {
		if field.Name == "repo_type" && field.Type == "select" && field.Options == "model,dataset" && field.Required {
			return
		}
	}
	t.Fatal("missing repository selector")
}

func TestModelScopeDownloads(t *testing.T) {
	if os.Getenv("MODELSCOPE_LIVE") != "1" {
		t.Skip("requires public ModelScope repositories")
	}
	if err := op.SaveSettingItem(&model.SettingItem{Key: conf.ForwardDirectLinkParams, Value: "true"}); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(middlewares.PathParse, middlewares.Down(sign.Verify))
	router.GET("/d/*path", Down)
	router.GET("/p/*path", Proxy)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	first := http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, repo := range []struct{ kind, id, lfs string }{
		{"model", "BAAI/bge-m3", "colbert_linear.pt"},
		{"dataset", "AI-ModelScope/alpaca-gpt4-data-zh", "train.csv"},
	} {
		mount := "/ms-" + repo.kind
		_, err := op.CreateStorage(t.Context(), model.Storage{
			MountPath: mount, Driver: "ModelScope", EnableSign: true,
			Proxy:    model.Proxy{WebProxy: true},
			Addition: fmt.Sprintf(`{"repo_type":%q,"repo_id":%q,"revision":"master"}`, repo.kind, repo.id),
		})
		if err != nil {
			t.Fatal(err)
		}
		storage, err := op.GetStorageByMountPath(mount)
		if err != nil {
			t.Fatal(err)
		}
		readme := mount + "/README.md"
		resp, err := first.Get(server.URL + "/d" + readme)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 || resp.Header.Get("Location") != "" {
			t.Fatal("unsigned download", resp.StatusCode)
		}
		resp, err = first.Get(server.URL + "/p" + readme + "?force=1&sign=" + url.QueryEscape(sign.Sign(readme)))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Fatal(resp.StatusCode)
		}
		for _, name := range []string{"README.md", repo.lfs} {
			t.Run(repo.kind+"/"+name, func(t *testing.T) {
				t.Parallel()
				file, err := op.Get(t.Context(), storage, "/"+name)
				if err != nil {
					t.Fatal(err)
				}
				path := mount + "/" + name
				resp, err := first.Get(server.URL + "/d" + path + "?FilePath=wrong&extra=1&sign=" + url.QueryEscape(sign.Sign(path)))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				u, err := resp.Location()
				want := "https://modelscope.cn/" + repo.kind + "s/" + repo.id + "/resolve/master/" + name
				if resp.StatusCode != 302 || err != nil || u.String() != want || !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
					t.Fatal(resp.StatusCode, err)
				}
				client := http.Client{Timeout: 2 * time.Minute}
				download, err := client.Get(u.String())
				if err != nil {
					t.Fatal(err)
				}
				defer download.Body.Close()
				h := sha256.New()
				n, err := io.Copy(h, download.Body)
				if err != nil || download.StatusCode != 200 || n != file.GetSize() || fmt.Sprintf("%x", h.Sum(nil)) != file.GetHash().GetHash(utils.SHA256) {
					t.Fatal(download.StatusCode, n, file.GetSize(), err)
				}
				t.Log("verified bytes", n)
				if name == repo.lfs {
					req, _ := http.NewRequest("GET", u.String(), nil)
					req.Header.Set("Range", "bytes=0-15")
					part, err := client.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					defer part.Body.Close()
					size, err := io.Copy(io.Discard, io.LimitReader(part.Body, 17))
					if err != nil || part.StatusCode != 206 || size != 16 || part.Header.Get("Content-Range") != fmt.Sprintf("bytes 0-15/%d", n) {
						t.Fatal(part.StatusCode, size, err)
					}
				}
			})
		}
	}
}
