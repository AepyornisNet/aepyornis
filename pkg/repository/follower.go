package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type Follower interface {
	UpsertFollowerRequest(ctx context.Context, profileID uint64, followerProfile *model.Profile) (*model.Follower, error)
	UpsertFollowingRequest(ctx context.Context, profileID uint64, followingProfile *model.Profile) (*model.Follower, error)
	UpsertFollowerRequestWithActivity(ctx context.Context, profileID uint64, followerProfile *model.Profile, activityID string) (*model.Follower, error)
	UpsertFollowingRequestWithActivity(ctx context.Context, profileID uint64, followingProfile *model.Profile, activityID string) (*model.Follower, error)
	GetByID(ctx context.Context, id uint64) (*model.Follower, error)
	ListFollowerRequests(ctx context.Context, profileID uint64) ([]model.Follower, error)
	ListApprovedFollowers(ctx context.Context, profileID uint64) ([]model.Follower, error)
	ListApprovedFollowersPaginated(ctx context.Context, profileID uint64, limit, offset int) ([]model.Follower, error)
	ListApprovedFollowing(ctx context.Context, profileID uint64) ([]model.Follower, error)
	ListApprovedFollowingPaginated(ctx context.Context, profileID uint64, limit, offset int) ([]model.Follower, error)
	ListFollowingAllPaginated(ctx context.Context, profileID uint64, limit, offset int) ([]model.Follower, error)
	ApproveFollowerRequest(ctx context.Context, profileID uint64, requestID uint64) (*model.Follower, error)
	RejectFollowerRequest(ctx context.Context, profileID uint64, requestID uint64) (*model.Follower, error)
	RemoveFollower(ctx context.Context, profileID uint64, followerRowID uint64) error
	DeleteFollower(ctx context.Context, profileID, followingProfileID uint64) error
	DeleteFollowerByURL(ctx context.Context, profileID uint64, followingProfileURL string) error
	DeleteFollowing(ctx context.Context, profileID, followingProfileID uint64) error
	DeleteFollowingByURL(ctx context.Context, profileID uint64, followingProfileURL string) error
	CountApprovedFollowers(ctx context.Context, profileID uint64) (int64, error)
	CountApprovedFollowing(ctx context.Context, profileID uint64) (int64, error)
	IsFollowingApproved(ctx context.Context, profileID, followingProfileID uint64) (bool, error)
	IsFollowingActive(ctx context.Context, profileID, followingProfileID uint64) (bool, error)
	IsFollowingActiveByURL(ctx context.Context, profileID uint64, followingProfileURL string) (bool, error)
	MarkFollowingApprovedByURL(ctx context.Context, profileID uint64, followingProfileURL string) (*model.Follower, error)
	MarkFollowingRejectedByURL(ctx context.Context, profileID uint64, followingProfileURL string) (*model.Follower, error)
}

type followerRepository struct {
	queries     *sqlc.Queries
	profileRepo Profile
}

func NewFollower(injector do.Injector) (Follower, error) {
	return &followerRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *followerRepository) UpsertFollowerRequest(ctx context.Context, profileID uint64, followerProfile *model.Profile) (*model.Follower, error) {
	return r.UpsertFollowerRequestWithActivity(ctx, profileID, followerProfile, "")
}

func (r *followerRepository) UpsertFollowerRequestWithActivity(ctx context.Context, profileID uint64, followerProfile *model.Profile, activityID string) (*model.Follower, error) {
	resolved, err := r.ensureRelatedProfile(ctx, followerProfile)
	if err != nil {
		return nil, err
	}
	return r.upsertFollowEntry(ctx, resolved.ID, profileID, resolved, nil, activityID)
}

func (r *followerRepository) UpsertFollowingRequest(ctx context.Context, profileID uint64, followingProfile *model.Profile) (*model.Follower, error) {
	return r.UpsertFollowingRequestWithActivity(ctx, profileID, followingProfile, "")
}

func (r *followerRepository) UpsertFollowingRequestWithActivity(ctx context.Context, profileID uint64, followingProfile *model.Profile, activityID string) (*model.Follower, error) {
	resolved, err := r.ensureRelatedProfile(ctx, followingProfile)
	if err != nil {
		return nil, err
	}
	return r.upsertFollowEntry(ctx, profileID, resolved.ID, nil, resolved, activityID)
}

func (r *followerRepository) GetByID(ctx context.Context, id uint64) (*model.Follower, error) {
	row, err := r.queries.GetFollowerByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	f := mapFollowerFromSQLC(row)
	if p, pErr := r.profileRepo.GetByID(ctx, f.ProfileID); pErr == nil {
		f.Profile = p
	}
	if p, pErr := r.profileRepo.GetByID(ctx, f.FollowingProfileID); pErr == nil {
		f.FollowingProfile = p
	}
	return &f, nil
}

func (r *followerRepository) ListFollowerRequests(ctx context.Context, profileID uint64) ([]model.Follower, error) {
	rows, err := r.queries.ListFollowerRequests(ctx, uint64ToInt64(profileID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateFollowers(ctx, rows, true, false)
}

func (r *followerRepository) ListApprovedFollowers(ctx context.Context, profileID uint64) ([]model.Follower, error) {
	rows, err := r.queries.ListApprovedFollowers(ctx, uint64ToInt64(profileID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateFollowers(ctx, rows, true, false)
}

func (r *followerRepository) ListApprovedFollowersPaginated(ctx context.Context, profileID uint64, limit, offset int) ([]model.Follower, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.queries.ListApprovedFollowersPaginated(ctx, sqlc.ListApprovedFollowersPaginatedParams{
		FollowingProfileID: uint64ToInt64(profileID),
		Limit:              int32(limit),
		Offset:             int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateFollowers(ctx, rows, true, false)
}

func (r *followerRepository) ListApprovedFollowing(ctx context.Context, profileID uint64) ([]model.Follower, error) {
	rows, err := r.queries.ListApprovedFollowing(ctx, uint64ToInt64(profileID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateFollowers(ctx, rows, false, true)
}

func (r *followerRepository) ListApprovedFollowingPaginated(ctx context.Context, profileID uint64, limit, offset int) ([]model.Follower, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.queries.ListApprovedFollowingPaginated(ctx, sqlc.ListApprovedFollowingPaginatedParams{
		ProfileID: uint64ToInt64(profileID),
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateFollowers(ctx, rows, false, true)
}

func (r *followerRepository) ListFollowingAllPaginated(ctx context.Context, profileID uint64, limit, offset int) ([]model.Follower, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.queries.ListFollowingAllPaginated(ctx, sqlc.ListFollowingAllPaginatedParams{
		ProfileID: uint64ToInt64(profileID),
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateFollowers(ctx, rows, false, true)
}

func (r *followerRepository) ApproveFollowerRequest(ctx context.Context, profileID uint64, requestID uint64) (*model.Follower, error) {
	now := time.Now().UTC()
	row, err := r.queries.ApproveFollowerRequestByID(ctx, sqlc.ApproveFollowerRequestByIDParams{
		ID:                 uint64ToInt64(requestID),
		FollowingProfileID: uint64ToInt64(profileID),
		ApprovedAt:         &now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	f := mapFollowerFromSQLC(row)
	if prof, pErr := r.profileRepo.GetByID(ctx, f.ProfileID); pErr == nil {
		f.Profile = prof
	}
	return &f, nil
}

func (r *followerRepository) RejectFollowerRequest(ctx context.Context, profileID uint64, requestID uint64) (*model.Follower, error) {
	now := time.Now().UTC()
	row, err := r.queries.RejectFollowerRequestByID(ctx, sqlc.RejectFollowerRequestByIDParams{
		ID:                 uint64ToInt64(requestID),
		FollowingProfileID: uint64ToInt64(profileID),
		RejectedAt:         &now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	f := mapFollowerFromSQLC(row)
	if prof, pErr := r.profileRepo.GetByID(ctx, f.ProfileID); pErr == nil {
		f.Profile = prof
	}
	return &f, nil
}

func (r *followerRepository) RemoveFollower(ctx context.Context, profileID uint64, followerRowID uint64) error {
	rows, err := r.queries.DeleteFollowerByIDAndFollowingProfile(ctx, sqlc.DeleteFollowerByIDAndFollowingProfileParams{
		ID:                 uint64ToInt64(followerRowID),
		FollowingProfileID: uint64ToInt64(profileID),
	})
	if err != nil {
		return mapDBError(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *followerRepository) DeleteFollower(ctx context.Context, profileID, followingProfileID uint64) error {
	_, err := r.queries.DeleteFollower(ctx, sqlc.DeleteFollowerParams{
		ProfileID:          uint64ToInt64(profileID),
		FollowingProfileID: uint64ToInt64(followingProfileID),
	})
	return mapDBError(err)
}

func (r *followerRepository) DeleteFollowerByURL(ctx context.Context, profileID uint64, followerProfileURL string) error {
	followerProfile, err := r.profileRepo.GetByURL(ctx, strings.TrimSpace(followerProfileURL))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	return r.DeleteFollower(ctx, followerProfile.ID, profileID)
}

func (r *followerRepository) DeleteFollowing(ctx context.Context, profileID, followingProfileID uint64) error {
	return r.DeleteFollower(ctx, profileID, followingProfileID)
}

func (r *followerRepository) DeleteFollowingByURL(ctx context.Context, profileID uint64, followingProfileURL string) error {
	targetProfile, err := r.profileRepo.GetByURL(ctx, strings.TrimSpace(followingProfileURL))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	return r.DeleteFollower(ctx, profileID, targetProfile.ID)
}

func (r *followerRepository) CountApprovedFollowers(ctx context.Context, profileID uint64) (int64, error) {
	count, err := r.queries.CountApprovedFollowers(ctx, uint64ToInt64(profileID))
	return count, mapDBError(err)
}

func (r *followerRepository) CountApprovedFollowing(ctx context.Context, profileID uint64) (int64, error) {
	count, err := r.queries.CountApprovedFollowing(ctx, uint64ToInt64(profileID))
	return count, mapDBError(err)
}

func (r *followerRepository) IsFollowingApproved(ctx context.Context, profileID, followingProfileID uint64) (bool, error) {
	ok, err := r.queries.IsFollowingApproved(ctx, sqlc.IsFollowingApprovedParams{
		ProfileID:          uint64ToInt64(profileID),
		FollowingProfileID: uint64ToInt64(followingProfileID),
	})
	return ok, mapDBError(err)
}

func (r *followerRepository) IsFollowingActive(ctx context.Context, profileID, followingProfileID uint64) (bool, error) {
	ok, err := r.queries.IsFollowingActive(ctx, sqlc.IsFollowingActiveParams{
		ProfileID:          uint64ToInt64(profileID),
		FollowingProfileID: uint64ToInt64(followingProfileID),
	})
	return ok, mapDBError(err)
}

func (r *followerRepository) IsFollowingActiveByURL(ctx context.Context, profileID uint64, followingProfileURL string) (bool, error) {
	targetProfile, err := r.profileRepo.GetByURL(ctx, strings.TrimSpace(followingProfileURL))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return r.IsFollowingActive(ctx, profileID, targetProfile.ID)
}

func (r *followerRepository) MarkFollowingApprovedByURL(ctx context.Context, profileID uint64, followingProfileURL string) (*model.Follower, error) {
	targetProfile, err := r.profileRepo.GetByURL(ctx, strings.TrimSpace(followingProfileURL))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	row, err := r.queries.ApproveFollowerRequest(ctx, sqlc.ApproveFollowerRequestParams{
		ProfileID:          uint64ToInt64(profileID),
		FollowingProfileID: uint64ToInt64(targetProfile.ID),
		ApprovedAt:         &now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	f := mapFollowerFromSQLC(row)
	f.FollowingProfile = targetProfile
	return &f, nil
}

func (r *followerRepository) MarkFollowingRejectedByURL(ctx context.Context, profileID uint64, followingProfileURL string) (*model.Follower, error) {
	targetProfile, err := r.profileRepo.GetByURL(ctx, strings.TrimSpace(followingProfileURL))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	row, err := r.queries.RejectFollowerRequest(ctx, sqlc.RejectFollowerRequestParams{
		ProfileID:          uint64ToInt64(profileID),
		FollowingProfileID: uint64ToInt64(targetProfile.ID),
		RejectedAt:         &now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	f := mapFollowerFromSQLC(row)
	f.FollowingProfile = targetProfile
	return &f, nil
}

func (r *followerRepository) upsertFollowEntry(
	ctx context.Context,
	profileID, followingProfileID uint64,
	profile, followingProfile *model.Profile,
	activityID string,
) (*model.Follower, error) {
	if profileID == 0 || followingProfileID == 0 {
		return nil, errors.New("profile ids are required")
	}
	now := time.Now().UTC()
	approved := false
	state := model.FollowerStatePending
	existing, err := r.queries.GetFollowerPair(ctx, sqlc.GetFollowerPairParams{
		ProfileID:          uint64ToInt64(profileID),
		FollowingProfileID: uint64ToInt64(followingProfileID),
	})
	var approvedAt *time.Time
	if err == nil {
		if existing.Approved != nil && *existing.Approved {
			approved = true
			approvedAt = existing.ApprovedAt
			state = model.FollowerStateApproved
		}
	} else if !errors.Is(mapDBError(err), ErrNotFound) {
		return nil, mapDBError(err)
	}

	var actPtr *string
	if strings.TrimSpace(activityID) != "" {
		a := strings.TrimSpace(activityID)
		actPtr = &a
	}

	row, err := r.queries.UpsertFollower(ctx, sqlc.UpsertFollowerParams{
		CreatedAt:          &now,
		UpdatedAt:          &now,
		ProfileID:          uint64ToInt64(profileID),
		FollowingProfileID: uint64ToInt64(followingProfileID),
		Approved:           &approved,
		ApprovedAt:         approvedAt,
		RejectedAt:         nil,
		FollowActivityID:   actPtr,
		State:              state,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	f := mapFollowerFromSQLC(row)
	f.Profile = profile
	f.FollowingProfile = followingProfile
	return &f, nil
}

func (r *followerRepository) ensureRelatedProfile(ctx context.Context, profile *model.Profile) (*model.Profile, error) {
	if profile == nil {
		return nil, errors.New("profile is nil")
	}
	if profile.ID != 0 {
		return profile, nil
	}
	if profile.UserID != nil {
		return r.profileRepo.GetByUserID(ctx, *profile.UserID)
	}
	return r.profileRepo.UpsertRemote(ctx, profile)
}

func (r *followerRepository) hydrateFollowers(ctx context.Context, rows []sqlc.Follower, loadProfile, loadFollowing bool) ([]model.Follower, error) {
	out := make([]model.Follower, 0, len(rows))
	for _, row := range rows {
		f := mapFollowerFromSQLC(row)
		if loadProfile {
			if p, err := r.profileRepo.GetByID(ctx, f.ProfileID); err == nil {
				f.Profile = p
			}
		}
		if loadFollowing {
			if p, err := r.profileRepo.GetByID(ctx, f.FollowingProfileID); err == nil {
				f.FollowingProfile = p
			}
		}
		out = append(out, f)
	}
	return out, nil
}

func mapFollowerFromSQLC(row sqlc.Follower) model.Follower {
	approved := false
	if row.Approved != nil {
		approved = *row.Approved
	}
	return model.Follower{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		ProfileID:          int64ToUint64(row.ProfileID),
		FollowingProfileID: int64ToUint64(row.FollowingProfileID),
		Approved:           approved,
		ApprovedAt:         row.ApprovedAt,
		RejectedAt:         row.RejectedAt,
		FollowActivityID:   derefString(row.FollowActivityID),
		State:              row.State,
	}
}
