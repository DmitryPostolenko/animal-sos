package application

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/deletion/internal/domain"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
)

const cleanupWindow = 30 * 24 * time.Hour

type Receipt = contract.Receipt
type Case struct {
	ID, Region                         value.ID
	Authored, Assigned, Open, Messages bool
}

type Journal interface {
	Find(value.ID) (domain.Record, bool, error)
	Write(domain.Record) error
}

type IntakeStore interface {
	LockAccount(context.Context, value.ID) (string, error)
	Receipt(context.Context, value.ID, value.ID) (Receipt, error)
	Cases(context.Context, value.ID) ([]Case, error)
	Region(context.Context, value.ID) (value.ID, error)
	LockCase(context.Context, value.ID) (Case, error)
	Now(context.Context) (time.Time, error)
	Create(ctx context.Context, account, incident, region value.ID, out Receipt) error
	ActiveAssignment(context.Context, value.ID) (value.ID, error)
	Revoke(ctx context.Context, incident, assignment, actor value.ID, at time.Time) error
	HideCase(context.Context, value.ID, time.Time, bool) error
	UpdateRevision(context.Context, value.ID) error
	DisableAccount(context.Context, value.ID) error
	TrackMedia(ctx context.Context, job, account, incident value.ID) error
	Record(context.Context, domain.Record) error
}

type Intake struct {
	Store   IntakeStore
	Journal Journal
}

func (s Intake) StartAccount(ctx context.Context, account value.ID) (Receipt, error) {
	return s.startAccount(ctx, account, domain.Record{})
}

func (s Intake) StartCase(ctx context.Context, id, actor value.ID) error {
	return s.startCase(ctx, id, actor, domain.Record{})
}

func (s Intake) startAccount(ctx context.Context, account value.ID, prior domain.Record) (Receipt, error) {
	status, err := s.Store.LockAccount(ctx, account)
	if err != nil {
		return Receipt{}, err
	}
	existing, err := s.Store.Receipt(ctx, account, value.ID{})
	if err != nil || existing.ID.Valid {
		return existing, err
	}
	if status != "active" && status != "suspended" {
		return Receipt{}, contract.ErrNotDeletable
	}
	items, err := s.Store.Cases(ctx, account)
	if err != nil {
		return Receipt{}, err
	}
	region, err := s.requestRegion(ctx, account, items)
	if err != nil {
		return Receipt{}, err
	}
	record, result, err := s.createJob(ctx, "delete_account", account, value.ID{}, region, prior)
	if err != nil {
		return Receipt{}, err
	}
	for _, item := range items {
		if item.Authored || item.Assigned {
			if err = s.releaseCoordination(ctx, account, item, result.RequestedAt); err != nil {
				return Receipt{}, err
			}
		}
		if item.Messages {
			if err = s.Store.UpdateRevision(ctx, item.ID); err != nil {
				return Receipt{}, err
			}
		}
	}
	if err = s.Store.DisableAccount(ctx, account); err != nil {
		return Receipt{}, err
	}
	if err = s.Store.TrackMedia(ctx, result.ID, account, value.ID{}); err != nil {
		return Receipt{}, err
	}
	if err = s.persistRecord(ctx, record, prior.ID.Valid); err != nil {
		return Receipt{}, err
	}
	return result, nil
}

func (s Intake) startCase(ctx context.Context, id, actor value.ID, prior domain.Record) error {
	item, err := s.Store.LockCase(ctx, id)
	if err != nil {
		return err
	}
	existing, err := s.Store.Receipt(ctx, value.ID{}, id)
	if err != nil || existing.ID.Valid {
		return err
	}
	record, result, err := s.createJob(ctx, "delete_case", value.ID{}, id, item.Region, prior)
	if err != nil {
		return err
	}
	if err = s.releaseCoordination(ctx, actor, item, result.RequestedAt); err != nil {
		return err
	}
	if err = s.Store.TrackMedia(ctx, result.ID, value.ID{}, id); err != nil {
		return err
	}
	return s.persistRecord(ctx, record, prior.ID.Valid)
}

func (s Intake) releaseCoordination(ctx context.Context, actor value.ID, item Case, at time.Time) error {
	assignment, err := s.Store.ActiveAssignment(ctx, item.ID)
	if err != nil {
		return err
	}
	if assignment.Valid {
		if err = s.Store.Revoke(ctx, item.ID, assignment, actor, at); err != nil {
			return err
		}
	}
	if item.Authored {
		return s.Store.HideCase(ctx, item.ID, at, item.Open)
	}
	return nil
}

func (s Intake) persistRecord(ctx context.Context, record domain.Record, replay bool) error {
	if s.Journal == nil {
		return errors.New("deletion journal is unavailable")
	}
	if err := s.Store.Record(ctx, record); err != nil {
		return err
	}
	if replay {
		return nil
	}
	return s.Journal.Write(record)
}

func (s Intake) requestRegion(ctx context.Context, account value.ID, items []Case) (value.ID, error) {
	var region value.ID
	for _, item := range items {
		if !item.Authored && !item.Assigned {
			continue
		}
		if region.Valid && region != item.Region {
			return value.ID{}, nil
		}
		region = item.Region
	}
	if region.Valid {
		return region, nil
	}
	return s.Store.Region(ctx, account)
}

func (s Intake) createJob(ctx context.Context, kind string, account, id, region value.ID, prior domain.Record) (domain.Record, Receipt, error) {
	record := prior
	target := account
	if !target.Valid {
		target = id
	}
	if !record.ID.Valid {
		if s.Journal == nil {
			return record, Receipt{}, errors.New("deletion journal is unavailable")
		}
		// The same target must reuse its durable intent after ambiguous SQL commit.
		digest := sha256.Sum256([]byte("animal-sos/deletion/v1/" + kind + "/" + target.String()))
		id := value.ID{Valid: true}
		copy(id.Bytes[:], digest[:16])
		id.Bytes[6] = (id.Bytes[6] & 0x0f) | 0x80
		id.Bytes[8] = (id.Bytes[8] & 0x3f) | 0x80
		saved, found, err := s.Journal.Find(id)
		switch {
		case err != nil:
			return record, Receipt{}, err
		case found:
			if saved.Target != target || saved.Kind != kind || saved.Job != id {
				return record, Receipt{}, errors.New("deletion journal intent differs")
			}
			record = saved
		default:
			record = domain.Record{Version: domain.Version, ID: id, Job: id, Target: target, Kind: kind}
			if record.At, err = s.Store.Now(ctx); err != nil {
				return record, Receipt{}, err
			}

		}
	}
	record.At = record.At.UTC().Truncate(time.Microsecond)
	result := Receipt{ID: record.Job, Status: "requested", RequestedAt: record.At,
		CleanupDueAt: record.At.Add(cleanupWindow), ExceptionCodes: []string{}}
	return record, result, s.Store.Create(ctx, account, id, region, result)
}
