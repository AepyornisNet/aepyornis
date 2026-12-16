package controller

import (
	"net/http"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/spf13/cast"
)

type EquipmentController interface {
	GetEquipmentList(c *echo.Context) error
	GetEquipment(c *echo.Context) error
	CreateEquipment(c *echo.Context) error
	UpdateEquipment(c *echo.Context) error
	DeleteEquipment(c *echo.Context) error
}

type equipmentController struct {
	equipmentRepo repository.Equipment
}

func NewEquipmentController(injector do.Injector) EquipmentController {
	return &equipmentController{
		equipmentRepo: do.MustInvoke[repository.Equipment](injector),
	}
}

func (ec *equipmentController) getEquipment(c *echo.Context) (*model.Equipment, error) {
	id, err := cast.ToUint64E(c.Param("id"))
	if err != nil {
		return nil, err
	}

	user := currentUser(c)
	profileID := user.Profile.ID

	e, err := ec.equipmentRepo.GetByProfileID(c.Request().Context(), profileID, id)
	if err != nil {
		return nil, err
	}

	return e, nil
}

// GetEquipmentList returns a paginated list of equipment for the current user
// @Summary      List equipment
// @Tags         equipment
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Param        page      query  int false "Page"
// @Param        per_page  query  int false "Items per page"
// @Success      200  {object}  dto.PaginatedResponse[dto.EquipmentResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /equipment [get]
func (ec *equipmentController) GetEquipmentList(c *echo.Context) error {
	user := currentUser(c)
	profileID := user.Profile.ID

	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	totalCount, err := ec.equipmentRepo.CountByProfileID(c.Request().Context(), profileID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	equipment, err := ec.equipmentRepo.ListByProfileID(c.Request().Context(), profileID, pagination.PerPage, pagination.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := dto.NewEquipmentListResponse(equipment)

	resp := dto.PaginatedResponse[dto.EquipmentResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetEquipment returns a single equipment by ID
// @Summary      Get equipment
// @Tags         equipment
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Equipment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.EquipmentResponse]
// @Failure      404  {object}  dto.Response[string]
// @Router       /equipment/{id} [get]
func (ec *equipmentController) GetEquipment(c *echo.Context) error {
	e, err := ec.getEquipment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	resp := dto.Response[dto.EquipmentResponse]{
		Results: dto.NewEquipmentDetailResponse(e),
	}

	return c.JSON(http.StatusOK, resp)
}

// CreateEquipment creates a new equipment
// @Summary      Create equipment
// @Tags         equipment
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      201  {object}  dto.Response[dto.EquipmentResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /equipment [post]
func (ec *equipmentController) CreateEquipment(c *echo.Context) error {
	user := currentUser(c)

	var req dto.EquipmentRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	var e model.Equipment
	req.Update(&e)
	e.ProfileID = user.Profile.ID

	if err := ec.equipmentRepo.Save(c.Request().Context(), &e); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.EquipmentResponse]{
		Results: dto.NewEquipmentResponse(&e),
	}

	return c.JSON(http.StatusCreated, resp)
}

// UpdateEquipment updates an existing equipment
// @Summary      Update equipment
// @Tags         equipment
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Equipment ID"
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[dto.EquipmentResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      403  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /equipment/{id} [put]
func (ec *equipmentController) UpdateEquipment(c *echo.Context) error {
	user := currentUser(c)

	e, err := ec.getEquipment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if e.ProfileID != user.Profile.ID {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	var req dto.EquipmentRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	req.Update(e)
	e.ProfileID = user.Profile.ID

	if err := ec.equipmentRepo.Save(c.Request().Context(), e); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.EquipmentResponse]{
		Results: dto.NewEquipmentResponse(e),
	}

	return c.JSON(http.StatusOK, resp)
}

// DeleteEquipment deletes an equipment
// @Summary      Delete equipment
// @Tags         equipment
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Equipment ID"
// @Success      204  "Deleted"
// @Failure      403  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /equipment/{id} [delete]
func (ec *equipmentController) DeleteEquipment(c *echo.Context) error {
	user := currentUser(c)

	e, err := ec.getEquipment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if e.ProfileID != user.Profile.ID {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	if err := ec.equipmentRepo.Delete(c.Request().Context(), e); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.NoContent(http.StatusNoContent)
}
