package modelscope

import (
	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

type Addition struct {
	driver.RootPath
	RepoType string `json:"repo_type" type:"select" options:"model,dataset" required:"true" default:"model"`
	RepoID   string `json:"repo_id" required:"true" help:"Public repository: owner/name"`
	Revision string `json:"revision" help:"Leave empty for the default branch"`
}

func init() {
	op.RegisterDriver(func() driver.Driver { return &ModelScope{} })
}
