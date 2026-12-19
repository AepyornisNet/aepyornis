package repository

import (
	"context"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type User interface {
	GetAll(ctx context.Context) ([]*model.User, error)
	GetByID(ctx context.Context, userID uint64) (*model.User, error)
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	GetByHandle(ctx context.Context, handle, localHost string) (*model.User, error)
	GetByIdentity(ctx context.Context, provider, instance, subject string) (*model.User, error)
	SearchProfiles(ctx context.Context, query string) ([]*model.User, error)
	GetByAPIKey(ctx context.Context, key string) (*model.User, error)

	Create(ctx context.Context, user *model.User) error
	Save(ctx context.Context, user *model.User) error
	Delete(ctx context.Context, userID uint64) error

	ExistsAny(ctx context.Context) (bool, error)
	Count(ctx context.Context) (int64, error)
	CountActive(ctx context.Context) (int64, error)
	CountAPIActive(ctx context.Context) (int64, error)
	ListIDs(ctx context.Context) ([]uint64, error)
	EnsureAPIKeys(ctx context.Context) error
}

type userRepository struct {
	queries *sqlc.Queries
	txm     db.TxManager
}

func NewUser(injector do.Injector) (User, error) {
	return &userRepository{
		queries: do.MustInvoke[*sqlc.Queries](injector),
		txm:     do.MustInvoke[db.TxManager](injector),
	}, nil
}

func (r *userRepository) GetAll(ctx context.Context) ([]*model.User, error) {
	rows, err := r.queries.ListUsers(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateUsers(ctx, rows)
}

func (r *userRepository) GetByID(ctx context.Context, userID uint64) (*model.User, error) {
	row, err := r.queries.GetUserByID(ctx, uint64ToInt64(userID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateUser(ctx, row)
}

func (r *userRepository) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	row, err := r.queries.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateUser(ctx, row)
}

func (r *userRepository) GetByHandle(ctx context.Context, handle, localHost string) (*model.User, error) {
	username, err := normalizeLocalHandle(handle, localHost)
	if err != nil {
		return nil, err
	}
	return r.GetByUsername(ctx, username)
}

func (r *userRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, ErrNotFound
	}

	row, err := r.queries.GetUserByEmail(ctx, &email)
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateUser(ctx, row)
}

func (r *userRepository) GetByIdentity(ctx context.Context, provider, instance, subject string) (*model.User, error) {
	row, err := r.queries.GetUserByIdentity(ctx, sqlc.GetUserByIdentityParams{
		Provider:        provider,
		Instance:        instance,
		ProviderSubject: subject,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateUser(ctx, row)
}

func (r *userRepository) GetByAPIKey(ctx context.Context, key string) (*model.User, error) {
	row, err := r.queries.GetUserByAPIKey(ctx, &key)
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateUser(ctx, row)
}

func (r *userRepository) SearchProfiles(ctx context.Context, query string) ([]*model.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(query))
	if normalized == "" {
		return []*model.User{}, nil
	}

	likeQuery := "%" + normalized + "%"
	rows, err := r.queries.SearchActiveAPUsers(ctx, likeQuery)
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateUsers(ctx, rows)
}

func (r *userRepository) Create(ctx context.Context, user *model.User) error {
	if user == nil {
		return ErrInvalidInput
	}
	if err := user.PrepareForSave(); err != nil {
		return err
	}

	now := time.Now().UTC()

	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		params, err := userCreateParams(user, now)
		if err != nil {
			return err
		}

		created, err := q.CreateUser(txCtx, params)
		if err != nil {
			return mapDBError(err)
		}

		mapped, err := mapUserFromSQLC(created)
		if err != nil {
			return err
		}

		user.ID = mapped.ID
		user.CreatedAt = mapped.CreatedAt
		user.UpdatedAt = mapped.UpdatedAt

		user.Profile.UserID = &user.ID
		user.Profile.User = user
		user.Profile.Local = true
		user.Profile.Normalize()

		createdProfile, err := q.CreateProfile(txCtx, profileCreateParams(&user.Profile, now))
		if err != nil {
			return mapDBError(err)
		}

		user.Profile = *mapProfileFromSQLC(createdProfile)
		user.Profile.User = user

		defaults := user.DefaultNotificationSettings()
		if err := q.InsertDefaultUserNotificationSettings(txCtx, sqlc.InsertDefaultUserNotificationSettingsParams{
			CreatedAt:     &now,
			UpdatedAt:     &now,
			UserID:        uint64ToInt64(user.ID),
			Method:        ptrString(defaults.Method),
			FollowRequest: ptrBool(defaults.FollowRequest),
			WorkoutLike:   ptrBool(defaults.WorkoutLike),
			WorkoutReply:  ptrBool(defaults.WorkoutReply),
		}); err != nil {
			return mapDBError(err)
		}

		return nil
	})
}

func (r *userRepository) Save(ctx context.Context, user *model.User) error {
	if user == nil || user.ID == 0 {
		return ErrInvalidInput
	}
	if err := user.PrepareForSave(); err != nil {
		return err
	}

	now := time.Now().UTC()

	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		params, err := userUpdateParams(user, now)
		if err != nil {
			return err
		}

		updated, err := q.UpdateUser(txCtx, params)
		if err != nil {
			return mapDBError(err)
		}

		user.UpdatedAt = derefTime(updated.UpdatedAt)

		if user.Profile.ID != 0 {
			user.Profile.UserID = &user.ID
			user.Profile.User = user
			user.Profile.Normalize()

			updatedProfile, err := q.UpdateProfile(txCtx, profileUpdateParams(&user.Profile, now))
			if err != nil {
				return mapDBError(err)
			}
			user.Profile = *mapProfileFromSQLC(updatedProfile)
			user.Profile.User = user
		}

		return nil
	})
}

func (r *userRepository) Delete(ctx context.Context, userID uint64) error {
	if userID == 0 {
		return ErrInvalidInput
	}
	return mapDBError(r.queries.DeleteUser(ctx, uint64ToInt64(userID)))
}

func (r *userRepository) ExistsAny(ctx context.Context) (bool, error) {
	exists, err := r.queries.HasAnyUser(ctx)
	if err != nil {
		return false, mapDBError(err)
	}
	return exists, nil
}

func (r *userRepository) Count(ctx context.Context) (int64, error) {
	count, err := r.queries.CountUsers(ctx)
	if err != nil {
		return 0, mapDBError(err)
	}
	return count, nil
}

func (r *userRepository) CountActive(ctx context.Context) (int64, error) {
	count, err := r.queries.CountActiveUsers(ctx)
	if err != nil {
		return 0, mapDBError(err)
	}
	return count, nil
}

func (r *userRepository) CountAPIActive(ctx context.Context) (int64, error) {
	count, err := r.queries.CountAPIActiveUsers(ctx)
	if err != nil {
		return 0, mapDBError(err)
	}
	return count, nil
}

func (r *userRepository) ListIDs(ctx context.Context) ([]uint64, error) {
	rows, err := r.queries.ListAllUserIDs(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}
	ids := make([]uint64, len(rows))
	for i, id := range rows {
		ids[i] = uint64(id)
	}
	return ids, nil
}

func (r *userRepository) EnsureAPIKeys(ctx context.Context) error {
	rows, err := r.queries.ListUsersWithoutAPIKey(ctx)
	if err != nil {
		return mapDBError(err)
	}

	now := time.Now().UTC()
	for _, row := range rows {
		u := &model.User{}
		u.GenerateAPIKey(true)
		if err := r.queries.SetUserAPIKey(ctx, sqlc.SetUserAPIKeyParams{
			ID:        row.ID,
			ApiKey:    ptrString(u.APIKey),
			UpdatedAt: &now,
		}); err != nil {
			return mapDBError(err)
		}
	}

	return nil
}

func (r *userRepository) hydrateUser(ctx context.Context, row sqlc.User) (*model.User, error) {
	user, err := mapUserFromSQLC(row)
	if err != nil {
		return nil, err
	}

	uid := uint64ToInt64(user.ID)
	if profileRow, pErr := r.queries.GetProfileByUserID(ctx, &uid); pErr == nil {
		user.Profile = *mapProfileFromSQLC(profileRow)
		user.Profile.User = user
	} else if !isNotFound(pErr) {
		return nil, mapDBError(pErr)
	}

	identityRows, err := r.queries.ListUserIdentitiesByUserID(ctx, uid)
	if err != nil {
		return nil, mapDBError(err)
	}
	user.Identities = make([]model.UserIdentity, len(identityRows))
	for i, idRow := range identityRows {
		user.Identities[i] = *mapUserIdentityFromSQLC(idRow)
	}

	return user, nil
}

func (r *userRepository) hydrateUsers(ctx context.Context, rows []sqlc.User) ([]*model.User, error) {
	if len(rows) == 0 {
		return []*model.User{}, nil
	}

	users := make([]*model.User, len(rows))
	userIDs := make([]int64, len(rows))
	userByID := make(map[uint64]*model.User, len(rows))

	for i, row := range rows {
		u, err := mapUserFromSQLC(row)
		if err != nil {
			return nil, err
		}
		users[i] = u
		userIDs[i] = row.ID
		userByID[u.ID] = u
	}

	profileRows, err := r.queries.GetProfilesByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, mapDBError(err)
	}
	for _, pRow := range profileRows {
		if pRow.UserID == nil {
			continue
		}
		if u, ok := userByID[uint64(*pRow.UserID)]; ok {
			u.Profile = *mapProfileFromSQLC(pRow)
			u.Profile.User = u
		}
	}

	identityRows, err := r.queries.ListUserIdentitiesByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, mapDBError(err)
	}
	for _, idRow := range identityRows {
		if u, ok := userByID[uint64(idRow.UserID)]; ok {
			u.Identities = append(u.Identities, *mapUserIdentityFromSQLC(idRow))
		}
	}

	return users, nil
}

func isNotFound(err error) bool {
	return mapDBError(err) == ErrNotFound
}

func userCreateParams(u *model.User, now time.Time) (sqlc.CreateUserParams, error) {
	unitsJSON, err := marshalJSON(u.PreferredUnits)
	if err != nil {
		return sqlc.CreateUserParams{}, err
	}
	prefsJSON, err := marshalOptionalJSON(u.DefaultMetricPreferences)
	if err != nil {
		return sqlc.CreateUserParams{}, err
	}

	return sqlc.CreateUserParams{
		CreatedAt:                 &now,
		UpdatedAt:                 &now,
		LastVersion:               ptrString(u.LastVersion),
		PreferredUnits:            unitsJSON,
		Language:                  ptrString(u.Language),
		Theme:                     ptrString(u.Theme),
		MapStyle:                  ptrString(u.MapStyle),
		TotalsShow:                ptrString(string(u.TotalsShow)),
		Tz:                        ptrString(u.TZ),
		AutoImportDirectory:       ptrString(u.AutoImportDirectory),
		DefaultWorkoutVisibility:  ptrString(string(u.DefaultWorkoutVisibility)),
		StoreOriginalFile:         ptrBool(u.StoreOriginalFile),
		DefaultMetricPreferences:  prefsJSON,
		PreferFullDate:            ptrBool(u.PreferFullDate),
		ApiActive:                 ptrBool(u.APIActive),
		ActivityPub:               ptrBool(u.ActivityPub),
		Active:                    ptrBool(u.Active),
		Admin:                     ptrBool(u.Admin),
		ManuallyApprovesFollowers: u.ManuallyApprovesFollowers,
		Bio:                       u.Bio,
		Email:                     ptrString(u.Email),
		Password:                  ptrString(u.Password),
		Salt:                      u.Salt,
		ApiKey:                    ptrString(u.APIKey),
	}, nil
}

func userUpdateParams(u *model.User, now time.Time) (sqlc.UpdateUserParams, error) {
	unitsJSON, err := marshalJSON(u.PreferredUnits)
	if err != nil {
		return sqlc.UpdateUserParams{}, err
	}
	prefsJSON, err := marshalOptionalJSON(u.DefaultMetricPreferences)
	if err != nil {
		return sqlc.UpdateUserParams{}, err
	}

	return sqlc.UpdateUserParams{
		ID:                        uint64ToInt64(u.ID),
		UpdatedAt:                 &now,
		LastVersion:               ptrString(u.LastVersion),
		PreferredUnits:            unitsJSON,
		Language:                  ptrString(u.Language),
		Theme:                     ptrString(u.Theme),
		MapStyle:                  ptrString(u.MapStyle),
		TotalsShow:                ptrString(string(u.TotalsShow)),
		Tz:                        ptrString(u.TZ),
		AutoImportDirectory:       ptrString(u.AutoImportDirectory),
		DefaultWorkoutVisibility:  ptrString(string(u.DefaultWorkoutVisibility)),
		StoreOriginalFile:         ptrBool(u.StoreOriginalFile),
		DefaultMetricPreferences:  prefsJSON,
		PreferFullDate:            ptrBool(u.PreferFullDate),
		ApiActive:                 ptrBool(u.APIActive),
		ActivityPub:               ptrBool(u.ActivityPub),
		Active:                    ptrBool(u.Active),
		Admin:                     ptrBool(u.Admin),
		ManuallyApprovesFollowers: u.ManuallyApprovesFollowers,
		Bio:                       u.Bio,
		Email:                     ptrString(u.Email),
		Password:                  ptrString(u.Password),
		Salt:                      u.Salt,
		ApiKey:                    ptrString(u.APIKey),
	}, nil
}

func mapUserFromSQLC(row sqlc.User) (*model.User, error) {
	units, err := unmarshalJSON[model.UserPreferredUnits](row.PreferredUnits)
	if err != nil {
		return nil, err
	}
	prefs, err := unmarshalJSON[model.MetricPreferences](row.DefaultMetricPreferences)
	if err != nil {
		return nil, err
	}

	return &model.User{
		UserData: model.UserData{
			Model: model.Model{
				ID:        uint64(row.ID),
				CreatedAt: derefTime(row.CreatedAt),
				UpdatedAt: derefTime(row.UpdatedAt),
			},
			LastVersion:               derefString(row.LastVersion),
			PreferredUnits:            units,
			Language:                  derefString(row.Language),
			Theme:                     derefString(row.Theme),
			MapStyle:                  derefString(row.MapStyle),
			TotalsShow:                model.WorkoutType(derefString(row.TotalsShow)),
			TZ:                        derefString(row.Tz),
			AutoImportDirectory:       derefString(row.AutoImportDirectory),
			DefaultWorkoutVisibility:  model.WorkoutVisibility(derefString(row.DefaultWorkoutVisibility)),
			StoreOriginalFile:         derefBool(row.StoreOriginalFile),
			DefaultMetricPreferences:  prefs,
			PreferFullDate:            derefBool(row.PreferFullDate),
			APIActive:                 derefBool(row.ApiActive),
			ActivityPub:               derefBool(row.ActivityPub),
			Active:                    derefBool(row.Active),
			Admin:                     derefBool(row.Admin),
			ManuallyApprovesFollowers: row.ManuallyApprovesFollowers,
			Bio:                       row.Bio,
		},
		UserSecrets: model.UserSecrets{
			Email:    derefString(row.Email),
			Password: derefString(row.Password),
			Salt:     row.Salt,
			APIKey:   derefString(row.ApiKey),
		},
	}, nil
}

func normalizeLocalHandle(handle, localHost string) (string, error) {
	trimmed := strings.TrimSpace(handle)
	if trimmed == "" {
		return "", ErrNotFound
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return "", ErrNotFound
		}
		if localHost != "" && !strings.EqualFold(u.Host, strings.TrimSpace(localHost)) {
			return "", ErrNotFound
		}
		base := strings.TrimSpace(path.Base(strings.TrimRight(u.Path, "/")))
		if base == "" || base == "/" || base == "." {
			return "", ErrNotFound
		}
		return base, nil
	}
	trimmed = strings.TrimPrefix(trimmed, "@")
	parts := strings.Split(trimmed, "@")
	if len(parts) > 2 {
		return "", ErrNotFound
	}
	username := strings.TrimSpace(parts[0])
	if username == "" {
		return "", ErrNotFound
	}
	if len(parts) == 2 {
		host := strings.TrimSpace(parts[1])
		if host != "" && !strings.EqualFold(host, strings.TrimSpace(localHost)) {
			return "", ErrNotFound
		}
	}
	return username, nil
}
