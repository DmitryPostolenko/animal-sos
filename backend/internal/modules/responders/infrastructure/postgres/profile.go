package postgres

import (
	"context"
	"errors"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	geo "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/geo/contract"
	identity "github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/responders/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/dbtx"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/platform/unitofwork"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	q       *sqlc.Queries
	account identity.ActiveAccount
	area    geo.AreaCheck
}

func Work[S application.Reader](pool *pgxpool.Pool, account func(pgx.Tx) identity.ActiveAccount, area func(pgx.Tx) geo.AreaCheck, ports func(Store) S) application.Work[S] {
	return func(ctx context.Context, fn func(context.Context, S) error) error {
		err := unitofwork.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			if err := dbtx.SetLockTimeout(ctx, tx); err != nil {
				return err
			}
			return fn(ctx, ports(Store{q: sqlc.New(tx), account: account(tx), area: area(tx)}))
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			return application.ErrBusy
		}
		return err
	}
}

func (s Store) Account(ctx context.Context, c identity.Credentials) (value.ID, error) {
	return s.account(ctx, c)
}

func (s Store) Area(ctx context.Context, region value.ID, p geo.Point, radius int32) (bool, error) {
	return s.area(ctx, region, p, radius)
}

func (s Store) Previous(ctx context.Context, actor value.ID, operation string, key []byte) ([]byte, error) {
	digest, err := s.q.FindResponderRequest(ctx, sqlc.FindResponderRequestParams{AccountID: pgtype.UUID(actor), Operation: operation, KeyDigest: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return digest, err
}

func (s Store) Save(ctx context.Context, actor value.ID, operation string, key, digest []byte) error {
	return s.q.RecordResponderRequest(ctx, sqlc.RecordResponderRequestParams{AccountID: pgtype.UUID(actor), Operation: operation, KeyDigest: key, CommandDigest: digest})
}

func (s Store) Lock(ctx context.Context, actor value.ID) (*command.State, error) {
	row, err := s.q.LockResponderProfileStatus(ctx, pgtype.UUID(actor))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &command.State{Status: row.VerificationStatus, Region: value.ID(row.RegionID), Ordinary: row.OrdinaryAccess}, nil
}

// LockForCaseClaim acquires the existing profile lock without exposing its state.
func LockForCaseClaim(ctx context.Context, tx pgx.Tx, actor value.ID) error {
	_, err := (Store{q: sqlc.New(tx)}).Lock(ctx, actor)
	return err
}

func (s Store) Profile(ctx context.Context, actor value.ID) (*application.Profile, error) {
	row, err := s.q.ReadResponderProfile(ctx, pgtype.UUID(actor))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := &application.Profile{
		ID: actor, VerificationStatus: row.VerificationStatus, OrdinaryAccess: row.OrdinaryAccess,
		RegionID: value.ID(row.RegionID), AnimalTypes: row.AnimalTypes, RequestedCapabilities: row.RequestedCapabilities,
		ApprovedCapabilities: row.ApprovedCapabilities, Availability: row.Availability,
		Preferences: application.Preferences{NewCasePush: &row.NewCasePush},
	}
	if row.OrganizationName.Valid {
		result.OrganizationName = &row.OrganizationName.String
	}
	if row.DisplayName.Valid {
		result.DisplayName = &row.DisplayName.String
	}
	if row.VerificationContactType.Valid && row.VerificationContactValue.Valid {
		result.Contact = &application.Contact{Type: row.VerificationContactType.String, Value: row.VerificationContactValue.String}
	}
	if row.RadiusM.Valid {
		result.RadiusM = &row.RadiusM.Int32
		result.AreaCenter = &geo.Point{Lat: row.AreaLat, Lon: row.AreaLon}
	}
	if row.RequestedAreaID.Valid {
		result.RequestedArea = &application.Proposal{ID: value.ID(row.RequestedAreaID), Center: geo.Point{Lat: row.RequestedLat, Lon: row.RequestedLon}, RadiusM: row.RequestedRadiusM.Int32}
	}
	return result, nil
}
