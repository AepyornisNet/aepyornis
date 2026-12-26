package controller

import (
	"net/http"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type StatisticsController interface {
	GetStatistics(c *echo.Context) error
	GetInsights(c *echo.Context) error
}

type statisticsController struct {
	statsRepo repository.Statistics
}

func NewStatisticsController(injector do.Injector) StatisticsController {
	return &statisticsController{
		statsRepo: do.MustInvoke[repository.Statistics](injector),
	}
}

// GetStatistics returns user's workout statistics
// @Summary      Get workout statistics
// @Tags         statistics
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Param        since         query  string false "Relative start (e.g. '1 year', 'ytd', '7 days')"
// @Param        per           query  string false "Aggregation period (day|week|month|year)"
// @Param        workout_type  query  string false "Filter by workout type"
// @Success      200  {object}  dto.Response[dto.StatisticsResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /statistics [get]
func (sc *statisticsController) GetStatistics(c *echo.Context) error {
	user := currentUser(c)

	var req dto.StatisticsRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	since := req.Since
	if since == "" {
		since = "1 year"
	}

	per := req.Per
	if per == "" {
		per = "month"
	}

	statistics, err := sc.statsRepo.GetStatistics(c.Request().Context(), user, model.StatConfig{
		Since:       since,
		Per:         per,
		WorkoutType: req.WorkoutType,
	})
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.StatisticsResponse]{
		Results: dto.NewStatisticsResponse(statistics),
	}

	return c.JSON(http.StatusOK, resp)
}

// GetInsights returns period summaries, consistency/streaks, weekday totals, YTD comparison, and active equipment usage
// @Summary      Get workout statistics insights
// @Tags         statistics
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Param        since         query  string false "Relative start (e.g. '1 year', 'ytd', '7 days')"
// @Param        workout_type  query  string false "Filter by workout type"
// @Success      200  {object}  dto.Response[dto.StatisticsInsightsResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /statistics/insights [get]
func (sc *statisticsController) GetInsights(c *echo.Context) error {
	user := currentUser(c)

	var req dto.StatisticsRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	since := req.Since
	if since == "" {
		since = "1 year"
	}

	insights, err := sc.statsRepo.GetInsights(c.Request().Context(), user, since, req.WorkoutType)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	daily := make([]dto.DailyActivityResponse, 0, len(insights.DailyActivity))
	for _, d := range insights.DailyActivity {
		daily = append(daily, dto.DailyActivityResponse{
			Date:            d.Date,
			Workouts:        d.Workouts,
			Distance:        d.Distance,
			DurationSeconds: d.DurationSeconds,
			Up:              d.Up,
		})
	}

	weekdays := make([]dto.WeekdaySummaryResponse, 0, len(insights.WeekdayTotals))
	for _, w := range insights.WeekdayTotals {
		weekdays = append(weekdays, dto.WeekdaySummaryResponse{
			Weekday:         w.Weekday,
			Workouts:        w.Workouts,
			Distance:        w.Distance,
			DurationSeconds: w.DurationSeconds,
			Up:              w.Up,
		})
	}

	yearly := make([]dto.YearlyComparisonResponse, 0, len(insights.YearlyComparison))
	for _, y := range insights.YearlyComparison {
		months := make([]dto.YearlyMonthResponse, 0, len(y.Months))
		for _, m := range y.Months {
			months = append(months, dto.YearlyMonthResponse{
				Month:           m.Month,
				Workouts:        m.Workouts,
				Distance:        m.Distance,
				DurationSeconds: m.DurationSeconds,
				Up:              m.Up,
			})
		}
		yearly = append(yearly, dto.YearlyComparisonResponse{
			Year:   y.Year,
			Months: months,
		})
	}

	equip := make([]dto.ActiveEquipmentUsageResponse, 0, len(insights.ActiveEquipment))
	for _, e := range insights.ActiveEquipment {
		equip = append(equip, dto.ActiveEquipmentUsageResponse{
			ID:              e.ID,
			Name:            e.Name,
			Workouts:        e.Workouts,
			Distance:        e.Distance,
			DurationSeconds: e.DurationSeconds,
		})
	}

	var prev *dto.PeriodSummaryResponse
	if insights.Previous != nil {
		prev = &dto.PeriodSummaryResponse{
			Workouts:        insights.Previous.Workouts,
			Distance:        insights.Previous.Distance,
			DurationSeconds: insights.Previous.DurationSeconds,
			Up:              insights.Previous.Up,
			ActiveDays:      insights.Previous.ActiveDays,
		}
	}

	return c.JSON(http.StatusOK, dto.Response[dto.StatisticsInsightsResponse]{
		Results: dto.StatisticsInsightsResponse{
			Current: dto.PeriodSummaryResponse{
				Workouts:        insights.Current.Workouts,
				Distance:        insights.Current.Distance,
				DurationSeconds: insights.Current.DurationSeconds,
				Up:              insights.Current.Up,
				ActiveDays:      insights.Current.ActiveDays,
			},
			Previous:          prev,
			CurrentStreakDays: insights.CurrentStreakDays,
			LongestStreakDays: insights.LongestStreakDays,
			DailyActivity:     daily,
			WeekdayTotals:     weekdays,
			YearlyComparison:  yearly,
			ActiveEquipment:   equip,
		},
	})
}
