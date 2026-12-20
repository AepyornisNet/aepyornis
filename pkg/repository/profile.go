package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type Profile interface {
	GetByID(ctx context.Context, id uint64) (*model.Profile, error)
	GetByUserID(ctx context.Context, userID uint64) (*model.Profile, error)
	GetByURL(ctx context.Context, url string) (*model.Profile, error)
	GetByUsername(ctx context.Context, username, domain string) (*model.Profile, error)
	Save(ctx context.Context, profile *model.Profile) error
	UpsertRemote(ctx context.Context, profile *model.Profile) (*model.Profile, error)
	ListRemoteByDomain(ctx context.Context, domain string, limit, offset int) ([]model.Profile, error)
	UpdatePublicKey(ctx context.Context, profileID uint64, publicKey, keyID string, fetchedAt time.Time) error
	MarkWorkoutsDirty(ctx context.Context, profileID uint64) error
	UpsertAvatar(ctx context.Context, profileID uint64, content []byte, contentType string) (time.Time, error)
	GetAvatarByUsername(ctx context.Context, username string) ([]byte, string, time.Time, error)
	DeleteAvatar(ctx context.Context, profileID uint64) error
}

type profileRepository struct {
	queries *sqlc.Queries
	txm     db.TxManager
}

func NewProfile(injector do.Injector) (Profile, error) {
	return &profileRepository{
		queries: do.MustInvoke[*sqlc.Queries](injector),
		txm:     do.MustInvoke[db.TxManager](injector),
	}, nil
}

func (r *profileRepository) GetByID(ctx context.Context, id uint64) (*model.Profile, error) {
	row, err := r.queries.GetProfileByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapProfileFromSQLC(row), nil
}

func (r *profileRepository) GetByUserID(ctx context.Context, userID uint64) (*model.Profile, error) {
	row, err := r.queries.GetProfileByUserID(ctx, uint64PtrToInt64Ptr(&userID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapProfileFromSQLC(row), nil
}

func (r *profileRepository) GetByURL(ctx context.Context, rawURL string) (*model.Profile, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, ErrNotFound
	}
	row, err := r.queries.GetProfileByURL(ctx, &trimmed)
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapProfileFromSQLC(row), nil
}

func (r *profileRepository) GetByUsername(ctx context.Context, username, domain string) (*model.Profile, error) {
	d := strings.TrimSpace(domain)
	row, err := r.queries.GetProfileByUsernameAndDomain(ctx, sqlc.GetProfileByUsernameAndDomainParams{
		Username: strings.TrimSpace(username),
		Domain:   &d,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapProfileFromSQLC(row), nil
}

func (r *profileRepository) Save(ctx context.Context, profile *model.Profile) error {
	if profile == nil {
		return ErrInvalidInput
	}

	profile.Normalize()
	now := time.Now().UTC()

	if profile.ID == 0 {
		row, err := r.queries.CreateProfile(ctx, profileCreateParams(profile, now))
		if err != nil {
			return mapDBError(err)
		}
		*profile = *mapProfileFromSQLC(row)
		return nil
	}

	row, err := r.queries.UpdateProfile(ctx, profileUpdateParams(profile, now))
	if err != nil {
		return mapDBError(err)
	}
	*profile = *mapProfileFromSQLC(row)
	return nil
}

func (r *profileRepository) UpsertRemote(ctx context.Context, profile *model.Profile) (*model.Profile, error) {
	if profile != nil && profile.IsLocal() {
		return profile, nil
	}
	if err := profile.ValidateRemoteUpsert(); err != nil {
		return nil, err
	}

	profile.EnsureRemoteDisplayName()
	profile.Normalize()

	var result *model.Profile
	err := r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		existing, findErr := findExistingRemoteProfileSQLC(txCtx, q, profile)
		now := time.Now().UTC()

		if errors.Is(findErr, ErrNotFound) {
			created, createErr := q.CreateProfile(txCtx, profileCreateParams(profile, now))
			if createErr != nil {
				return mapDBError(createErr)
			}
			result = mapProfileFromSQLC(created)
			return nil
		}
		if findErr != nil {
			return findErr
		}

		existing.MergeRemote(profile)
		existing.Normalize()

		updated, updateErr := q.UpdateProfile(txCtx, profileUpdateParams(existing, now))
		if updateErr != nil {
			return mapDBError(updateErr)
		}
		result = mapProfileFromSQLC(updated)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (r *profileRepository) MarkWorkoutsDirty(ctx context.Context, profileID uint64) error {
	if profileID == 0 {
		return model.ErrNoUser
	}
	now := time.Now().UTC()
	return mapDBError(r.queries.MarkProfileWorkoutsDirty(ctx, sqlc.MarkProfileWorkoutsDirtyParams{
		ProfileID: uint64ToInt64(profileID),
		UpdatedAt: &now,
	}))
}

func (r *profileRepository) ListRemoteByDomain(ctx context.Context, domain string, limit, offset int) ([]model.Profile, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	d := strings.TrimSpace(domain)
	rows, err := r.queries.ListRemoteProfilesByDomain(ctx, sqlc.ListRemoteProfilesByDomainParams{
		Domain: &d,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]model.Profile, 0, len(rows))
	for _, row := range rows {
		out = append(out, *mapProfileFromSQLC(row))
	}
	return out, nil
}

func (r *profileRepository) UpdatePublicKey(ctx context.Context, profileID uint64, publicKey, keyID string, fetchedAt time.Time) error {
	if profileID == 0 || strings.TrimSpace(publicKey) == "" {
		return ErrInvalidInput
	}
	return mapDBError(r.queries.UpdateProfilePublicKey(ctx, sqlc.UpdateProfilePublicKeyParams{
		ID:                 uint64ToInt64(profileID),
		PublicKey:          ptrString(publicKey),
		Column3:            keyID,
		PublicKeyFetchedAt: &fetchedAt,
	}))
}

func (r *profileRepository) UpsertAvatar(ctx context.Context, profileID uint64, content []byte, contentType string) (time.Time, error) {
	if profileID == 0 || len(content) == 0 || strings.TrimSpace(contentType) == "" {
		return time.Time{}, ErrInvalidInput
	}
	now := time.Now().UTC().Truncate(time.Second)
	err := r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.UpsertProfileAvatar(txCtx, sqlc.UpsertProfileAvatarParams{
			ProfileID:   uint64ToInt64(profileID),
			Content:     content,
			ContentType: strings.TrimSpace(contentType),
			UpdatedAt:   now,
		}); err != nil {
			return err
		}
		return q.UpdateProfileAvatarTimestamp(txCtx, sqlc.UpdateProfileAvatarTimestampParams{
			ID:              uint64ToInt64(profileID),
			AvatarUpdatedAt: &now,
			UpdatedAt:       &now,
		})
	})
	if err != nil {
		return time.Time{}, mapDBError(err)
	}
	return now, nil
}

func (r *profileRepository) GetAvatarByUsername(ctx context.Context, username string) ([]byte, string, time.Time, error) {
	trimmed := strings.TrimSpace(username)
	if trimmed == "" {
		return nil, "", time.Time{}, ErrNotFound
	}
	row, err := r.queries.GetProfileAvatarByUsername(ctx, trimmed)
	if err != nil {
		return nil, "", time.Time{}, mapDBError(err)
	}
	return row.Content, row.ContentType, row.UpdatedAt, nil
}

func (r *profileRepository) DeleteAvatar(ctx context.Context, profileID uint64) error {
	if profileID == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	return mapDBError(r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.DeleteProfileAvatar(txCtx, uint64ToInt64(profileID)); err != nil {
			return err
		}
		return q.UpdateProfileAvatarTimestamp(txCtx, sqlc.UpdateProfileAvatarTimestampParams{
			ID:              uint64ToInt64(profileID),
			AvatarUpdatedAt: nil,
			UpdatedAt:       &now,
		})
	}))
}

func findExistingRemoteProfileSQLC(ctx context.Context, q *sqlc.Queries, p *model.Profile) (*model.Profile, error) {
	if p.URL != nil && strings.TrimSpace(*p.URL) != "" {
		u := strings.TrimSpace(*p.URL)
		row, err := q.GetProfileByURL(ctx, &u)
		if err == nil {
			return mapProfileFromSQLC(row), nil
		}
		if !errors.Is(mapDBError(err), ErrNotFound) {
			return nil, mapDBError(err)
		}
	}

	if strings.TrimSpace(p.Username) != "" && p.Domain != nil && strings.TrimSpace(*p.Domain) != "" {
		d := strings.TrimSpace(*p.Domain)
		row, err := q.GetProfileByUsernameAndDomain(ctx, sqlc.GetProfileByUsernameAndDomainParams{
			Username: strings.TrimSpace(p.Username),
			Domain:   &d,
		})
		if err != nil {
			return nil, mapDBError(err)
		}
		return mapProfileFromSQLC(row), nil
	}

	return nil, ErrNotFound
}

func profileCreateParams(p *model.Profile, now time.Time) sqlc.CreateProfileParams {
	return sqlc.CreateProfileParams{
		CreatedAt:                 &now,
		UpdatedAt:                 &now,
		UserID:                    uint64PtrToInt64Ptr(p.UserID),
		Local:                     ptrBool(p.Local),
		Username:                  p.Username,
		Domain:                    p.Domain,
		DisplayName:               p.DisplayName,
		Birthdate:                 modelDatePtrToTimePtr(p.Birthdate),
		Url:                       p.URL,
		InboxUrl:                  p.InboxURL,
		OutboxUrl:                 p.OutboxURL,
		FollowersUrl:              p.FollowersURL,
		SharedInboxUrl:            p.SharedInboxURL,
		FollowingUrl:              p.FollowingURL,
		Summary:                   p.Summary,
		AvatarRemoteUrl:           p.AvatarRemoteURL,
		AvatarUpdatedAt:           p.AvatarUpdatedAt,
		PublicKey:                 ptrString(p.PublicKey),
		PrivateKey:                ptrString(p.PrivateKey),
		KeyID:                     p.KeyID,
		ManuallyApprovesFollowers: p.ManuallyApprovesFollowers,
		LastFetchedAt:             p.LastFetchedAt,
		PublicKeyFetchedAt:        p.PublicKeyFetchedAt,
	}
}

func profileUpdateParams(p *model.Profile, now time.Time) sqlc.UpdateProfileParams {
	return sqlc.UpdateProfileParams{
		ID:                        uint64ToInt64(p.ID),
		UpdatedAt:                 &now,
		UserID:                    uint64PtrToInt64Ptr(p.UserID),
		Local:                     ptrBool(p.Local),
		Username:                  p.Username,
		Domain:                    p.Domain,
		DisplayName:               p.DisplayName,
		Birthdate:                 modelDatePtrToTimePtr(p.Birthdate),
		Url:                       p.URL,
		InboxUrl:                  p.InboxURL,
		OutboxUrl:                 p.OutboxURL,
		FollowersUrl:              p.FollowersURL,
		SharedInboxUrl:            p.SharedInboxURL,
		FollowingUrl:              p.FollowingURL,
		Summary:                   p.Summary,
		AvatarRemoteUrl:           p.AvatarRemoteURL,
		AvatarUpdatedAt:           p.AvatarUpdatedAt,
		PublicKey:                 ptrString(p.PublicKey),
		PrivateKey:                ptrString(p.PrivateKey),
		KeyID:                     p.KeyID,
		ManuallyApprovesFollowers: p.ManuallyApprovesFollowers,
		LastFetchedAt:             p.LastFetchedAt,
		PublicKeyFetchedAt:        p.PublicKeyFetchedAt,
	}
}

func mapProfileFromSQLC(row sqlc.Profile) *model.Profile {
	return &model.Profile{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		UserID:                    int64PtrToUint64Ptr(row.UserID),
		Local:                     derefBool(row.Local),
		Username:                  row.Username,
		Domain:                    row.Domain,
		DisplayName:               row.DisplayName,
		Birthdate:                 timePtrToModelDatePtr(row.Birthdate),
		URL:                       row.Url,
		InboxURL:                  row.InboxUrl,
		OutboxURL:                 row.OutboxUrl,
		FollowersURL:              row.FollowersUrl,
		SharedInboxURL:            row.SharedInboxUrl,
		FollowingURL:              row.FollowingUrl,
		Summary:                   row.Summary,
		AvatarRemoteURL:           row.AvatarRemoteUrl,
		AvatarUpdatedAt:           row.AvatarUpdatedAt,
		PublicKey:                 derefString(row.PublicKey),
		PrivateKey:                derefString(row.PrivateKey),
		KeyID:                     row.KeyID,
		ManuallyApprovesFollowers: row.ManuallyApprovesFollowers,
		LastFetchedAt:             row.LastFetchedAt,
		PublicKeyFetchedAt:        row.PublicKeyFetchedAt,
	}
}
