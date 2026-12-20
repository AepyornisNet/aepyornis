package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type AdminFederationController interface {
	GetFederationOverview(c *echo.Context) error
	ListInstances(c *echo.Context) error
	ListDomainBlocks(c *echo.Context) error
	CreateDomainBlock(c *echo.Context) error
	UpdateDomainBlock(c *echo.Context) error
	DeleteDomainBlock(c *echo.Context) error
	ListDeliveries(c *echo.Context) error
	RetryDelivery(c *echo.Context) error
	RetryAllFailedDeliveries(c *echo.Context) error
	PurgeDeadLetterDeliveries(c *echo.Context) error
	ListInboxEvents(c *echo.Context) error
	RefreshRemoteProfile(c *echo.Context) error
}

type adminFederationController struct {
	cfg          *config.Config
	modRepo      repository.APModeration
	deliveryRepo repository.APStatusDelivery
	userRepo     repository.User
	deliverySvc  service.ActivityPubDeliveryService
	apProfileSvc service.ActivityPubProfileService
}

func NewAdminFederationController(injector do.Injector) AdminFederationController {
	deliverySvc, _ := do.Invoke[service.ActivityPubDeliveryService](injector)
	apProfileSvc, _ := do.Invoke[service.ActivityPubProfileService](injector)
	return &adminFederationController{
		cfg:          do.MustInvoke[*config.Config](injector),
		modRepo:      do.MustInvoke[repository.APModeration](injector),
		deliveryRepo: do.MustInvoke[repository.APStatusDelivery](injector),
		userRepo:     do.MustInvoke[repository.User](injector),
		deliverySvc:  deliverySvc,
		apProfileSvc: apProfileSvc,
	}
}

func (fc *adminFederationController) GetFederationOverview(c *echo.Context) error {
	ctx := c.Request().Context()
	out := dto.AdminFederationOverviewResponse{
		ActivityPubEnabled:         fc.cfg.IsActivityPubEnabled(),
		ActivityPubAuthorizedFetch: fc.cfg.ActivityPubAuthorizedFetch,
		ActivityPubAllowlistMode:   fc.cfg.ActivityPubAllowlistMode,
		InstanceName:               fc.cfg.InstanceName,
		InstanceDescription:        fc.cfg.InstanceDescription,
	}

	if users, err := fc.userRepo.GetAll(ctx); err == nil {
		for _, u := range users {
			if u.ActivityPub {
				out.LocalAPUsers++
			}
		}
	}

	if blocks, err := fc.modRepo.ListDomainBlocks(ctx); err == nil {
		out.DomainBlocksCount = int64(len(blocks))
	}

	if instances, err := fc.modRepo.ListFederatedInstances(ctx, "", 1000, 0); err == nil {
		out.KnownInstances = int64(len(instances))
		for _, inst := range instances {
			out.RemoteProfiles += inst.ActorsCount
		}
	}

	_, out.DeliveriesPending, _ = fc.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusPending, "", 1, 0)
	_, out.DeliveriesDelivered, _ = fc.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusDelivered, "", 1, 0)
	_, out.DeliveriesFailed, _ = fc.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusFailed, "", 1, 0)
	_, out.DeliveriesDeadLetter, _ = fc.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusDeadLetter, "", 1, 0)

	cutoff := time.Now().UTC().Add(-24 * time.Hour)
	if events, _, err := fc.modRepo.ListInboxEvents(ctx, "", "", 500, 0); err == nil {
		for _, ev := range events {
			if ev.ReceivedAt.Before(cutoff) {
				continue
			}
			out.InboxEvents24h++
			if ev.Status == model.APInboxEventFailed || ev.Status == model.APInboxEventRejected {
				out.InboxErrors24h++
			}
		}
	}

	return c.JSON(http.StatusOK, dto.Response[dto.AdminFederationOverviewResponse]{Results: out})
}

func (fc *adminFederationController) ListInstances(c *echo.Context) error {
	ctx := c.Request().Context()
	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	q := strings.TrimSpace(c.QueryParam("q"))
	all, err := fc.modRepo.ListFederatedInstances(ctx, q, 1000, 0)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	blocksByDomain := make(map[string]model.APDomainBlock)
	if blocks, bErr := fc.modRepo.ListDomainBlocks(ctx); bErr == nil {
		for _, b := range blocks {
			blocksByDomain[strings.ToLower(b.Domain)] = b
		}
	}

	totalCount := int64(len(all))
	start := min(pagination.GetOffset(), len(all))
	end := min(start+pagination.PerPage, len(all))
	slice := all[start:end]

	results := make([]dto.AdminFederatedInstanceResponse, 0, len(slice))
	for _, inst := range slice {
		item := dto.AdminFederatedInstanceResponse{
			Domain:         inst.Domain,
			ActorsCount:    inst.ActorsCount,
			DeliveredCount: inst.DeliveredCount,
			FailedCount:    inst.FailedCount,
			LastSeenAt:     inst.LastSeenAt,
		}
		if b, ok := blocksByDomain[strings.ToLower(inst.Domain)]; ok {
			item.Policy = b.Policy
			item.PublicComment = b.PublicComment
		}
		results = append(results, item)
	}

	return c.JSON(http.StatusOK, dto.PaginatedResponse[dto.AdminFederatedInstanceResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	})
}

func (fc *adminFederationController) ListDomainBlocks(c *echo.Context) error {
	blocks, err := fc.modRepo.ListDomainBlocks(c.Request().Context())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	results := make([]dto.AdminDomainBlockResponse, 0, len(blocks))
	for _, b := range blocks {
		results = append(results, mapDomainBlockDTO(b))
	}
	return c.JSON(http.StatusOK, dto.Response[[]dto.AdminDomainBlockResponse]{Results: results})
}

func (fc *adminFederationController) CreateDomainBlock(c *echo.Context) error {
	var req struct {
		Domain         string `json:"domain"`
		Policy         string `json:"policy"`
		PublicComment  string `json:"public_comment"`
		PrivateComment string `json:"private_comment"`
	}
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	if domain == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("domain is required"))
	}
	if !isValidDomainPolicy(req.Policy) {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid policy"))
	}

	localHost := strings.ToLower(strings.TrimSpace(fc.cfg.Host))
	if localHost == "" {
		localHost = strings.ToLower(strings.TrimSpace(c.Request().Host))
	}
	if domain == localHost {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot moderate own instance domain"))
	}

	user := currentUser(c)
	var createdBy *uint64
	if user != nil && user.ID != 0 {
		createdBy = &user.ID
	}

	saved, err := fc.modRepo.UpsertDomainBlock(c.Request().Context(), &model.APDomainBlock{
		Domain:          domain,
		Policy:          req.Policy,
		PublicComment:   strings.TrimSpace(req.PublicComment),
		PrivateComment:  strings.TrimSpace(req.PrivateComment),
		CreatedByUserID: createdBy,
	})
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	return c.JSON(http.StatusCreated, dto.Response[dto.AdminDomainBlockResponse]{Results: mapDomainBlockDTO(*saved)})
}

func (fc *adminFederationController) UpdateDomainBlock(c *echo.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	existing, err := fc.modRepo.GetDomainBlockByID(c.Request().Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	var req struct {
		Policy         string `json:"policy"`
		PublicComment  string `json:"public_comment"`
		PrivateComment string `json:"private_comment"`
	}
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if req.Policy != "" {
		if !isValidDomainPolicy(req.Policy) {
			return renderApiError(c, http.StatusBadRequest, errors.New("invalid policy"))
		}
		existing.Policy = req.Policy
	}
	existing.PublicComment = strings.TrimSpace(req.PublicComment)
	existing.PrivateComment = strings.TrimSpace(req.PrivateComment)

	saved, err := fc.modRepo.UpsertDomainBlock(c.Request().Context(), existing)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	return c.JSON(http.StatusOK, dto.Response[dto.AdminDomainBlockResponse]{Results: mapDomainBlockDTO(*saved)})
}

func (fc *adminFederationController) DeleteDomainBlock(c *echo.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := fc.modRepo.DeleteDomainBlock(c.Request().Context(), id); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "Domain block removed"},
	})
}

func (fc *adminFederationController) ListDeliveries(c *echo.Context) error {
	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	status := strings.TrimSpace(c.QueryParam("status"))
	domain := strings.TrimSpace(c.QueryParam("domain"))
	rows, totalCount, err := fc.deliveryRepo.ListAdmin(c.Request().Context(), status, domain, pagination.PerPage, pagination.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.AdminAPDeliveryResponse, 0, len(rows))
	for _, r := range rows {
		lastErr := ""
		if r.LastError != nil {
			lastErr = *r.LastError
		}
		results = append(results, dto.AdminAPDeliveryResponse{
			ID:             r.ID,
			APStatusID:     r.APStatusID,
			TargetInboxURL: r.TargetInboxURL,
			TargetDomain:   r.TargetDomain,
			Status:         r.Status,
			Attempts:       r.Attempts,
			HTTPStatus:     r.HTTPStatus,
			LastError:      lastErr,
			LastAttemptAt:  r.LastAttemptAt,
			NextRetryAt:    r.NextRetryAt,
			DeliveredAt:    r.DeliveredAt,
			CreatedAt:      r.CreatedAt,
		})
	}

	return c.JSON(http.StatusOK, dto.PaginatedResponse[dto.AdminAPDeliveryResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	})
}

func (fc *adminFederationController) RetryDelivery(c *echo.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	ctx := c.Request().Context()
	if err := fc.deliveryRepo.RetryByID(ctx, id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if fc.deliverySvc != nil {
		_ = fc.deliverySvc.EnqueueDeliveryJob(ctx, id)
	}
	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "Delivery queued for retry"},
	})
}

func (fc *adminFederationController) RetryAllFailedDeliveries(c *echo.Context) error {
	ctx := c.Request().Context()
	count, err := fc.deliveryRepo.RetryAllFailed(ctx)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if fc.deliverySvc != nil && count > 0 {
		if rows, _, lErr := fc.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusPending, "", 500, 0); lErr == nil {
			for _, r := range rows {
				_ = fc.deliverySvc.EnqueueDeliveryJob(ctx, r.ID)
			}
		}
	}
	return c.JSON(http.StatusOK, dto.Response[map[string]int64]{
		Results: map[string]int64{"requeued_count": count},
	})
}

func (fc *adminFederationController) PurgeDeadLetterDeliveries(c *echo.Context) error {
	deleted, err := fc.deliveryRepo.PurgeDeadLetter(c.Request().Context())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	return c.JSON(http.StatusOK, dto.Response[map[string]int64]{
		Results: map[string]int64{"deleted_count": deleted},
	})
}

func (fc *adminFederationController) ListInboxEvents(c *echo.Context) error {
	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	status := strings.TrimSpace(c.QueryParam("status"))
	domain := strings.TrimSpace(c.QueryParam("domain"))
	rows, totalCount, err := fc.modRepo.ListInboxEvents(c.Request().Context(), status, domain, pagination.PerPage, pagination.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.AdminInboxEventResponse, 0, len(rows))
	for _, ev := range rows {
		results = append(results, dto.AdminInboxEventResponse{
			ID:           ev.ID,
			ActivityID:   ev.ActivityID,
			ActivityType: ev.ActivityType,
			ActorIRI:     ev.ActorIRI,
			ActorDomain:  ev.ActorDomain,
			ObjectID:     ev.ObjectID,
			Status:       ev.Status,
			ErrorMessage: ev.ErrorMessage,
			CreatedAt:    ev.ReceivedAt,
		})
	}

	return c.JSON(http.StatusOK, dto.PaginatedResponse[dto.AdminInboxEventResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	})
}

func (fc *adminFederationController) RefreshRemoteProfile(c *echo.Context) error {
	if fc.apProfileSvc == nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("profile service unavailable"))
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	profile, err := fc.apProfileSvc.RefreshByID(c.Request().Context(), id)
	if err != nil {
		return renderApiError(c, http.StatusBadGateway, err)
	}
	return c.JSON(http.StatusOK, dto.Response[*dto.UserSummaryResponse]{
		Results: dto.NewUserSummaryResponseFromProfile(profile),
	})
}

func isValidDomainPolicy(policy string) bool {
	switch policy {
	case model.APDomainPolicySuspend, model.APDomainPolicySilence, model.APDomainPolicyRejectMedia, model.APDomainPolicyAllow:
		return true
	default:
		return false
	}
}

func mapDomainBlockDTO(b model.APDomainBlock) dto.AdminDomainBlockResponse {
	return dto.AdminDomainBlockResponse{
		ID:              b.ID,
		Domain:          b.Domain,
		Policy:          b.Policy,
		PublicComment:   b.PublicComment,
		PrivateComment:  b.PrivateComment,
		CreatedByUserID: b.CreatedByUserID,
		CreatedAt:       b.CreatedAt,
		UpdatedAt:       b.UpdatedAt,
	}
}
