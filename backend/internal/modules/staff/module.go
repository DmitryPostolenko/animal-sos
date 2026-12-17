package staff

import (
	"time"

	cases "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	media "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/infrastructure/authkey"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/staff/transport/http"
)

type Module struct{ routes transport.Routes }

// Work supplies separately scoped transaction participants for staff operations.
type Work struct {
	Sessions   application.Work[application.SessionsStore]
	Grants     application.Work[application.GrantsStore]
	Directory  application.Work[application.DirectoryStore]
	Profiles   application.Work[application.ProfilesStore]
	Casework   application.Work[application.CaseworkStore]
	Operations application.Work[application.OperationsStore]
	Reviews    application.Work[application.ReviewsStore]
	Moderation application.Work[application.ModerationStore]
	Media      application.Work[application.MediaStore]
	Deletion   application.Work[application.DeletionStore]
}

// Config supplies the HTTP policy and the existing owner contracts.
type Config struct {
	Origin string
	Key    [32]byte
	Start  identity.StartStaff
	Media  media.Reader
	Rules  cases.Rules
}

func New(work Work, cfg Config) (*Module, error) {
	keys, err := authkey.New(cfg.Key)
	if err != nil {
		return nil, err
	}
	access := application.Access{Digest: keys.Digest}
	return &Module{routes: transport.Routes{
		Origin: cfg.Origin, Access: access, Rules: cfg.Rules,
		Sessions: application.Sessions{
			Access: access,
			Work:   work.Sessions,
			Start:  cfg.Start, Keys: keys, Now: time.Now,
		},
		Grants: application.Grants{
			Access: access,
			Work:   work.Grants,
		},
		Directory: application.Directory{
			Access: access,
			Work:   work.Directory,
		},
		Profiles: application.Profiles{
			Access: access,
			Work:   work.Profiles,
		},
		Casework: application.Casework{
			Access: access,
			Work:   work.Casework,
		},
		Operations: application.Operations{
			Access: access,
			Work:   work.Operations,
		},
		Reviews: application.Reviews{
			Access: access,
			Work:   work.Reviews,
		},
		Moderation: application.Moderation{
			Access: access,
			Work:   work.Moderation,
		},
		Media: application.Media{
			Access: access,
			Work:   work.Media,
			Reader: cfg.Media, Token: keys.Token,
		},
		Deletion: application.Deletion{
			Access: access,
			Work:   work.Deletion,
		},
	}}, nil
}
