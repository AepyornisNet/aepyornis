package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type Notification interface {
	Create(ctx context.Context, n *model.Notification) error
	GetUnread(ctx context.Context, user *model.User) ([]model.Notification, error)
	MarkAsRead(ctx context.Context, user *model.User, ids []uint64) error
	MarkAllAsRead(ctx context.Context, user *model.User) error

	GetAllUserSettings(ctx context.Context, user *model.User) ([]model.UserNotificationSettings, error)
	GetUserSettings(ctx context.Context, nType string, user *model.User) (*model.UserNotificationSettings, error)
	UpsertUserSettings(ctx context.Context, settings *model.UserNotificationSettings) error

	ListWebpushSubscriptions(ctx context.Context, userID uint64) ([]model.UserWebpushSubscription, error)
	UpsertWebpushSubscription(ctx context.Context, sub *model.UserWebpushSubscription) error
	DeleteWebpushSubscription(ctx context.Context, userID uint64, endpoint string) error
	DeleteAllWebpushSubscriptions(ctx context.Context, userID uint64) error
}

type notificationRepository struct {
	queries *sqlc.Queries
}

func NewNotification(injector do.Injector) (Notification, error) {
	return &notificationRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *notificationRepository) Create(ctx context.Context, n *model.Notification) error {
	if n == nil {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	var meta json.RawMessage
	if n.Meta != nil {
		meta = *n.Meta
	}
	row, err := r.queries.CreateNotification(ctx, sqlc.CreateNotificationParams{
		CreatedAt: &now,
		UpdatedAt: &now,
		UserID:    uint64ToInt64(n.UserID),
		Type:      stringPtr(n.Type),
		Meta:      meta,
		ReadAt:    n.ReadAt,
		Subject:   stringPtr(n.Subject),
		Msg:       stringPtr(n.Msg),
	})
	if err != nil {
		return mapDBError(err)
	}
	n.ID = int64ToUint64(row.ID)
	n.CreatedAt = derefTime(row.CreatedAt)
	n.UpdatedAt = derefTime(row.UpdatedAt)
	return nil
}

func (r *notificationRepository) GetUnread(ctx context.Context, user *model.User) ([]model.Notification, error) {
	rows, err := r.queries.ListUnreadNotifications(ctx, sqlc.ListUnreadNotificationsParams{
		UserID: uint64ToInt64(user.ID),
		Limit:  200,
		Offset: 0,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]model.Notification, 0, len(rows))
	for _, row := range rows {
		var meta *json.RawMessage
		if len(row.Meta) > 0 {
			raw := row.Meta
			meta = &raw
		}
		out = append(out, model.Notification{
			Model: model.Model{
				ID:        int64ToUint64(row.ID),
				CreatedAt: derefTime(row.CreatedAt),
				UpdatedAt: derefTime(row.UpdatedAt),
			},
			UserID:  int64ToUint64(row.UserID),
			Type:    derefString(row.Type),
			Meta:    meta,
			ReadAt:  row.ReadAt,
			Subject: derefString(row.Subject),
			Msg:     derefString(row.Msg),
		})
	}
	return out, nil
}

func (r *notificationRepository) MarkAsRead(ctx context.Context, user *model.User, ids []uint64) error {
	now := time.Now().UTC()
	if len(ids) == 0 {
		_, err := r.queries.MarkAllNotificationsAsRead(ctx, sqlc.MarkAllNotificationsAsReadParams{
			UserID: uint64ToInt64(user.ID),
			ReadAt: &now,
		})
		return mapDBError(err)
	}
	for _, id := range ids {
		if _, err := r.queries.MarkNotificationAsRead(ctx, sqlc.MarkNotificationAsReadParams{
			UserID: uint64ToInt64(user.ID),
			ID:     uint64ToInt64(id),
			ReadAt: &now,
		}); err != nil {
			return mapDBError(err)
		}
	}
	return nil
}

func (r *notificationRepository) MarkAllAsRead(ctx context.Context, user *model.User) error {
	return r.MarkAsRead(ctx, user, nil)
}

func (r *notificationRepository) GetAllUserSettings(ctx context.Context, user *model.User) ([]model.UserNotificationSettings, error) {
	rows, err := r.queries.ListUserNotificationSettings(ctx, uint64ToInt64(user.ID))
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]model.UserNotificationSettings, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapNotificationSettingsFromSQLC(row))
	}
	return out, nil
}

func (r *notificationRepository) GetUserSettings(ctx context.Context, nType string, user *model.User) (*model.UserNotificationSettings, error) {
	row, err := r.queries.GetUserNotificationSettings(ctx, sqlc.GetUserNotificationSettingsParams{
		UserID: uint64ToInt64(user.ID),
		Method: &nType,
	})
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return nil, nil
		}
		return nil, mapDBError(err)
	}
	s := mapNotificationSettingsFromSQLC(row)
	return &s, nil
}

func (r *notificationRepository) UpsertUserSettings(ctx context.Context, settings *model.UserNotificationSettings) error {
	if settings == nil {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	var methodSettings []byte
	if settings.MethodSettings != nil {
		methodSettings = *settings.MethodSettings
	}
	row, err := r.queries.UpsertUserNotificationSettings(ctx, sqlc.UpsertUserNotificationSettingsParams{
		CreatedAt:      &now,
		UpdatedAt:      &now,
		UserID:         uint64ToInt64(settings.UserID),
		Method:         stringPtr(settings.Method),
		MethodSettings: methodSettings,
		FollowRequest:  &settings.FollowRequest,
		WorkoutLike:    &settings.WorkoutLike,
		WorkoutReply:   &settings.WorkoutReply,
	})
	if err != nil {
		return mapDBError(err)
	}
	*settings = mapNotificationSettingsFromSQLC(row)
	return nil
}

func (r *notificationRepository) ListWebpushSubscriptions(ctx context.Context, userID uint64) ([]model.UserWebpushSubscription, error) {
	rows, err := r.queries.ListWebpushSubscriptionsByUserID(ctx, uint64ToInt64(userID))
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]model.UserWebpushSubscription, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapWebpushSubscriptionFromSQLC(row))
	}
	return out, nil
}

func (r *notificationRepository) UpsertWebpushSubscription(ctx context.Context, sub *model.UserWebpushSubscription) error {
	if sub == nil {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	row, err := r.queries.UpsertWebpushSubscription(ctx, sqlc.UpsertWebpushSubscriptionParams{
		UserID:    uint64ToInt64(sub.UserID),
		Endpoint:  sub.Endpoint,
		P256dh:    sub.P256dh,
		Auth:      sub.Auth,
		UserAgent: stringPtr(sub.UserAgent),
		CreatedAt: &now,
		UpdatedAt: &now,
	})
	if err != nil {
		return mapDBError(err)
	}
	*sub = mapWebpushSubscriptionFromSQLC(row)
	return nil
}

func (r *notificationRepository) DeleteWebpushSubscription(ctx context.Context, userID uint64, endpoint string) error {
	_, err := r.queries.DeleteWebpushSubscription(ctx, sqlc.DeleteWebpushSubscriptionParams{
		UserID:   uint64ToInt64(userID),
		Endpoint: endpoint,
	})
	return mapDBError(err)
}

func (r *notificationRepository) DeleteAllWebpushSubscriptions(ctx context.Context, userID uint64) error {
	_, err := r.queries.DeleteAllWebpushSubscriptionsByUserID(ctx, uint64ToInt64(userID))
	return mapDBError(err)
}

func mapNotificationSettingsFromSQLC(row sqlc.UserNotificationSetting) model.UserNotificationSettings {
	var ms *json.RawMessage
	if len(row.MethodSettings) > 0 {
		raw := json.RawMessage(row.MethodSettings)
		ms = &raw
	}
	follow := true
	if row.FollowRequest != nil {
		follow = *row.FollowRequest
	}
	like := true
	if row.WorkoutLike != nil {
		like = *row.WorkoutLike
	}
	reply := true
	if row.WorkoutReply != nil {
		reply = *row.WorkoutReply
	}
	return model.UserNotificationSettings{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		UserID:         int64ToUint64(row.UserID),
		Method:         derefString(row.Method),
		MethodSettings: ms,
		FollowRequest:  follow,
		WorkoutLike:    like,
		WorkoutReply:   reply,
	}
}

func mapWebpushSubscriptionFromSQLC(row sqlc.UserWebpushSubscription) model.UserWebpushSubscription {
	return model.UserWebpushSubscription{
		ID:        int64ToUint64(row.ID),
		UserID:    int64ToUint64(row.UserID),
		Endpoint:  row.Endpoint,
		P256dh:    row.P256dh,
		Auth:      row.Auth,
		UserAgent: derefString(row.UserAgent),
		CreatedAt: derefTime(row.CreatedAt),
		UpdatedAt: derefTime(row.UpdatedAt),
	}
}
