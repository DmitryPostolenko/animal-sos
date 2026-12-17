package media

import (
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/transport/http"
)

type Module struct{ handler transport.Handler }

// Work binds each mobile operation to its own transaction-scoped port.
type Work struct {
	Uploads     application.Work[command.Uploads]
	Completions application.Work[command.Completions]
	Grants      application.Work[command.Grants]
	Streams     application.Work[query.Grants]
	Deletions   application.Work[command.Deletions]
}

func New(work Work, objects contract.ObjectStore, key [32]byte, enabled bool) *Module {
	limits := application.Limits{Key: key}
	return &Module{handler: transport.Handler{
		Reserve: command.Reserve{
			Work:    work.Uploads,
			Enabled: enabled, Limits: limits, NewID: newID, Sign: objects.SignUpload,
		},
		Complete: command.Complete{
			Work:    work.Completions,
			Enabled: enabled, Limits: limits, NewID: newID, Objects: objects,
		},
		Open: command.Open{
			Work:   work.Grants,
			Limits: limits, Now: time.Now, Sign: objects.SignRead,
		},
		Stream: query.Stream{Work: work.Streams, Objects: objects},
		Remove: command.Remove{Work: work.Deletions, Enabled: enabled},
	}}
}
