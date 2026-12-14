package modelscope

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
	"github.com/OpenListTeam/OpenList/v4/pkg/utils"
)

type ModelScope struct {
	model.Storage
	Addition
	client  *http.Client
	repoURL string
	branch  string
}

func (d *ModelScope) Config() driver.Config {
	return driver.Config{
		Name: "ModelScope", DefaultRoot: "/", NoUpload: true,
		NoCache: true, CheckStatus: true, DirectOnly: true,
	}
}
func (d *ModelScope) GetAddition() driver.Additional { return &d.Addition }
func (d *ModelScope) Drop(context.Context) error     { return nil }

var repoID = regexp.MustCompile(`^[\pL\pN_-][\pL\pN_.-]*/[\pL\pN_-][\pL\pN_.-]*$`)

func validPath(p string) bool {
	return strings.HasPrefix(p, "/") && path.Clean(p) == p && !strings.ContainsAny(p, "\\\x00")
}

func (d *ModelScope) Init(ctx context.Context) error {
	if !repoID.MatchString(d.RepoID) || (d.RepoType != "model" && d.RepoType != "dataset") {
		return errors.New("expected model or dataset and repository owner/name")
	}
	if d.RootFolderPath == "" {
		d.RootFolderPath = "/"
	}
	if !validPath(d.RootFolderPath) {
		return errors.New("expected an absolute repository root without traversal")
	}
	if d.client == nil {
		d.client = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	owner, name, _ := strings.Cut(d.RepoID, "/")
	id := url.PathEscape(owner) + "/" + url.PathEscape(name)
	d.repoURL = "https://modelscope.cn/api/v1/" + d.RepoType + "s/" + id + "/repo"
	d.branch = d.Revision
	if d.branch == "" {
		if d.RepoType == "dataset" {
			id = "datasets/" + id
		}
		branch, err := d.defaultBranch(ctx, id)
		if err != nil {
			return err
		}
		d.branch = branch
	}
	_, err := d.list(ctx, d.RootFolderPath)
	return err
}

func (d *ModelScope) relative(p string) (string, error) {
	if !validPath(p) || (p != d.RootFolderPath && !strings.HasPrefix(p, strings.TrimSuffix(d.RootFolderPath, "/")+"/")) {
		return "", errors.New("path outside ModelScope root")
	}
	return strings.TrimPrefix(p, "/"), nil
}

func (d *ModelScope) List(ctx context.Context, dir model.Obj, _ model.ListArgs) ([]model.Obj, error) {
	return d.list(ctx, dir.GetPath())
}

func (d *ModelScope) list(ctx context.Context, dir string) ([]model.Obj, error) {
	root, err := d.relative(dir)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var objects []model.Obj
	for page := 1; ; page++ {
		files, total, err := d.page(ctx, root, page)
		if err != nil {
			return nil, err
		}
		if d.RepoType == "model" && len(files) >= 3000 {
			return nil, errors.New("ModelScope may truncate 3000 entries; mount a subdirectory")
		}
		for _, f := range files {
			p := "/" + f.Path
			if !validPath(p) || p == "/" || path.Dir(p) != dir || seen[p] || (f.Type != "tree" && f.Type != "blob") {
				return nil, errors.New("invalid or duplicate ModelScope entry")
			}
			seen[p] = true
			obj := &model.Object{Name: path.Base(p), Path: p, Size: f.Size, IsFolder: f.Type == "tree"}
			if f.CommittedDate > 0 {
				obj.Modified = time.Unix(f.CommittedDate, 0)
			}
			if f.Sha256 != "" {
				obj.HashInfo = utils.NewHashInfo(utils.SHA256, f.Sha256)
			}
			objects = append(objects, obj)
		}
		if d.RepoType == "model" || (total == nil && len(files) < pageSize) || (total != nil && len(objects) == *total) {
			return objects, nil
		}
		if len(files) == 0 || (total != nil && len(objects) > *total) {
			return nil, errors.New("inconsistent ModelScope pagination")
		}
	}
}

func (d *ModelScope) Link(_ context.Context, file model.Obj, _ model.LinkArgs) (*model.Link, error) {
	p, err := d.relative(file.GetPath())
	if err != nil {
		return nil, err
	}
	if file.IsDir() || file.GetPath() == d.RootFolderPath {
		return nil, errors.New("expected a repository file")
	}
	// Keep the filename in the URL when the response omits Content-Disposition.
	base := "https://modelscope.cn/" + d.RepoType + "s/" + d.RepoID + "/resolve/"
	return &model.Link{URL: base + url.PathEscape(d.branch) + "/" + (&url.URL{Path: p}).EscapedPath()}, nil
}
