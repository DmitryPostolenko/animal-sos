package cases

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/infrastructure/cryptoimpl"
	transport "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/transport/http"
)

type Config struct {
	ReportsEnabled                                bool
	TermsVersion, PrivacyVersion, UGCRulesVersion string
	CreateKey                                     [32]byte
}

type Module struct {
	read          transport.Reader
	edit          transport.Editor
	coordination  transport.Coordination
	participation transport.Participation
}

// Work supplies the existing independent read, mutation and public snapshot ports.
type Work struct {
	Search      query.SearchReader
	Snapshot    application.Work[query.SearchReader]
	Reads       application.Work[query.Reader]
	Publication application.Work[command.PublicationStore]
	Edit        application.Work[command.EditStore]
	Assignment  application.Work[command.AssignmentStore]
	Lifecycle   application.Work[command.LifecycleStore]
	Follow      application.Work[command.FollowStore]
	Block       application.Work[command.BlockStore]
}

func New(work Work, cfg Config) (*Module, error) {
	digest := cryptoimpl.Digests(cfg.CreateKey)
	cursor, err := cryptoimpl.NewCursor(digest("case-cursor-key-v1", nil))
	if err != nil {
		return nil, err
	}
	policy := command.Policy{
		ReportsEnabled: cfg.ReportsEnabled,
		TermsVersion:   cfg.TermsVersion, PrivacyVersion: cfg.PrivacyVersion,
		UGCRulesVersion: cfg.UGCRulesVersion,
	}
	search := query.Search{Reader: work.Search, Snapshot: work.Snapshot, Cursor: cursor}
	reads := query.Cases{
		Work:   work.Reads,
		Cursor: cursor,
	}
	publish := command.Publish{
		Work:   work.Publication,
		Digest: digest, Policy: policy,
	}
	edit := command.Edit{
		Work:   work.Edit,
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	assignment := command.ChangeAssignment{
		Work:   work.Assignment,
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	life := command.Lifecycle{
		Work:   work.Lifecycle,
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	follow := command.FollowUp{
		Work:   work.Follow,
		Digest: digest, ReportsEnabled: cfg.ReportsEnabled,
	}
	block := command.Block{
		Work:   work.Block,
		Digest: digest,
	}
	return &Module{
		read:          transport.Reader{Cases: reads, Search: search.List},
		edit:          transport.Editor{Publish: publish.Execute, Edit: edit.Execute},
		coordination:  transport.Coordination{Assignment: assignment.Execute, Lifecycle: life.Execute},
		participation: transport.Participation{Follow: follow.Execute, Block: block.Execute},
	}, nil
}

func Rules() contract.Rules { return command.Rules{} }
