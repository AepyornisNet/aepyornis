package app

import (
	"github.com/AepyornisNet/aepyornis/pkg/controller"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func (a *App) registerWellKnownController(e *echo.Echo) {
	wfc := controller.NewWellKnownController(a.injector)
	wellKnownGroup := e.Group("/.well-known")
	wellKnownGroup.Use(middleware.CORS("*"))
	wellKnownGroup.Use(a.ActivityPubEnabledMiddleware)
	wellKnownGroup.GET("/webfinger", wfc.WebFinger)
	wellKnownGroup.GET("/host-meta", wfc.HostMeta)
	wellKnownGroup.GET("/nodeinfo", wfc.NodeInfoWellKnown)

	e.GET("/nodeinfo/2.0", wfc.NodeInfo20, middleware.CORS("*"), a.ActivityPubEnabledMiddleware)
}

func (a *App) registerActivityPubController(e *echo.Group) {
	auc := controller.NewApUserController(a.injector)
	aic := controller.NewApInboxController(a.injector)
	aoc := controller.NewApOutboxController(a.injector)
	inboxLimiter := newRateLimiter(20, 40)
	apGroup := e.Group("/ap")
	apGroup.Use(middleware.CORS("*"))
	apGroup.Use(a.ActivityPubEnabledMiddleware)
	apGroup.Use(a.RequestingActorMiddleware)
	apGroup.POST("/inbox", aic.SharedInbox, inboxLimiter)
	apGroup.GET("/users/:username", auc.GetUser)
	apGroup.POST("/users/:username/inbox", aic.Inbox, inboxLimiter)
	apGroup.GET("/users/:username/outbox", aoc.Outbox)
	apGroup.GET("/users/:username/outbox/:id", aoc.OutboxItem)
	apGroup.GET("/users/:username/outbox/:id/fit", aoc.OutboxFit)
	apGroup.GET("/users/:username/outbox/:id/route-image", aoc.OutboxRouteImage)
	apGroup.GET("/users/:username/outbox/:id/attachments/:attachment_id", aoc.OutboxAttachment)
	apGroup.GET("/users/:username/outbox/:id/replies", aoc.OutboxReplies)
	apGroup.GET("/users/:username/following", auc.Following)
	apGroup.GET("/users/:username/followers", auc.Followers)

	arsc := controller.NewApRouteSegmentController(a.injector)
	v1Group := e.Group("/api/v1")
	v1Group.Use(middleware.CORS("*"))
	v1Group.Use(a.ActivityPubEnabledMiddleware)
	v1Group.Use(a.RequestingActorMiddleware)
	v1Group.GET("/trail/:uuid", arsc.GetTrail)
	v1Group.GET("/activitypub/trail/:uuid", arsc.GetActivityPubTrail)
	v1Group.GET("/files/trails/:uuid/:filename", arsc.GetTrailFile)
}

func (a *App) registerUserController(apiGroupPublic, apiGroupOptional, apiGroup *echo.Group) {
	uc := controller.NewUserController(a.injector)

	apiGroupPublic.GET("/users/:username/avatar", uc.GetUserAvatar)
	apiGroup.GET("/whoami", uc.GetWhoami)
	apiGroupOptional.GET("/user-profile", uc.GetUserProfileByHandle)
	apiGroupOptional.GET("/user-profile/followers", uc.GetUserFollowersByHandle)
	apiGroupOptional.GET("/user-profile/following", uc.GetUserFollowingByHandle)
	apiGroup.GET("/user-profile/search", uc.SearchProfiles)
	apiGroup.POST("/user-profile/follow", uc.FollowUserByHandle)
	apiGroup.POST("/user-profile/unfollow", uc.UnfollowUserByHandle)
	apiGroupOptional.GET("/totals", uc.GetTotals)
	apiGroupOptional.GET("/records", uc.GetRecords)
	apiGroup.GET("/records/climbs/ranking", uc.GetClimbRecordsRanking)
	apiGroup.GET("/records/ranking", uc.GetRecordsRanking)
}

func (a *App) registerNotificationController(apiGroup *echo.Group) {
	hc := controller.NewNotificationController(a.injector)

	apiGroup.GET("/notifications", hc.GetNotifications)
	apiGroup.POST("/notifications/read", hc.MarkAsRead)
	apiGroup.GET("/notifications/settings", hc.GetConfig)
	apiGroup.GET("/notifications/webpush/subscriptions", hc.GetWebpushSubscriptions)
	apiGroup.POST("/notifications/webpush/subscribe", hc.SubscribeWebpush)
	apiGroup.POST("/notifications/webpush/unsubscribe", hc.UnsubscribeWebpush)
	apiGroup.POST("/notifications/:type", hc.UpdateConfig)
}

func (a *App) registerAuthController(apiGroupPublic, apiGroup *echo.Group, sessionMiddleware echo.MiddlewareFunc) {
	ac := controller.NewAuthController(a.injector)
	authLimiter := newRateLimiter(1, 15)

	authGroup := apiGroupPublic.Group("/auth")
	authGroup.Use(a.csrfProtectionMiddleware())
	authGroup.Use(sessionMiddleware)
	authGroup.POST("/signin", ac.SignIn, authLimiter)
	authGroup.POST("/refresh", ac.Refresh)
	authGroup.POST("/register", ac.Register, authLimiter)
	authGroup.POST("/signout", ac.SignOut)
	authGroup.POST("/fediverse/start", ac.FediverseStart, authLimiter)
	authGroup.GET("/fediverse/callback", ac.FediverseCallback)

	authProtected := apiGroup.Group("/auth")
	authProtected.Use(sessionMiddleware)
	authProtected.GET("/sessions", ac.ListSessions)
	authProtected.DELETE("/sessions/:id", ac.RevokeSession)
	authProtected.POST("/fediverse/link", ac.FediverseStart, authLimiter)
	authProtected.DELETE("/identities/:id", ac.UnlinkIdentity)
}

func (a *App) registerOAuthController(publicGroup, apiGroup *echo.Group) {
	oc := controller.NewOAuthController(a.injector)
	dcrLimiter := newRateLimiter(0.5, 10)
	oauthCORS := middleware.CORS("*")

	publicGroup.GET("/.well-known/oauth-authorization-server", oc.AuthorizationServerMetadata, oauthCORS)

	oauthGroup := publicGroup.Group("/oauth")
	oauthGroup.Use(oauthCORS)
	oauthGroup.POST("/register", oc.RegisterClient, dcrLimiter)
	oauthGroup.GET("/authorize", oc.AuthorizeGet)
	oauthGroup.POST("/token", oc.Token)
	oauthGroup.POST("/revoke", oc.Revoke)

	apiOAuth := apiGroup.Group("/oauth")
	apiOAuth.GET("/client", oc.GetClientInfo)
	apiOAuth.POST("/authorize", oc.AuthorizeApprove)
}

func (a *App) registerHammerheadPublicController(apiGroupPublic *echo.Group) {
	hc := controller.NewHammerheadController(a.injector)

	apiGroupPublic.POST("/webhooks/hammerhead/activity", hc.Webhook)
	apiGroupPublic.GET("/profile/apps/hammerhead/callback", hc.Callback)
}

func (a *App) registerStatisticsController(apiGroup *echo.Group) {
	sc := controller.NewStatisticsController(a.injector)

	apiGroup.GET("/statistics", sc.GetStatistics)
	apiGroup.GET("/statistics/insights", sc.GetInsights)
}

func (a *App) registerProfileController(apiGroup *echo.Group) {
	pc := controller.NewProfileController(a.injector)
	hc := controller.NewHammerheadController(a.injector)

	profileGroup := apiGroup.Group("/profile")
	profileGroup.GET("", pc.GetProfile)
	profileGroup.PUT("", pc.UpdateProfile)
	profileGroup.POST("/avatar", pc.UploadAvatar)
	profileGroup.DELETE("/avatar", pc.DeleteAvatar)
	profileGroup.POST("/change-password", pc.ChangePassword)
	profileGroup.POST("/reset-api-key", pc.ResetAPIKey)
	profileGroup.POST("/enable-activity-pub", pc.EnableActivityPub)
	profileGroup.PUT("/activity-pub", pc.UpdateActivityPubSettings)
	profileGroup.GET("/follow-requests", pc.ListFollowRequests)
	profileGroup.POST("/follow-requests/:id/accept", pc.AcceptFollowRequest)
	profileGroup.POST("/follow-requests/:id/reject", pc.RejectFollowRequest)
	profileGroup.GET("/followers", pc.ListFollowers)
	profileGroup.DELETE("/followers/:id", pc.RemoveFollower)
	profileGroup.GET("/following", pc.ListFollowing)
	profileGroup.GET("/blocks", pc.ListBlocks)
	profileGroup.POST("/blocks", pc.CreateBlock)
	profileGroup.DELETE("/blocks/:id", pc.DeleteBlock)
	profileGroup.POST("/update-version", pc.UpdateVersion)
	profileGroup.POST("/apply-metric-preferences", pc.ApplyMetricPreferences)
	profileGroup.GET("/apps/hammerhead", hc.GetConnection)
	profileGroup.POST("/apps/hammerhead/connect", hc.Connect)
	profileGroup.DELETE("/apps/hammerhead", hc.Disconnect)
}

func (a *App) registerAdminController(apiGroup *echo.Group) {
	ac := controller.NewAdminController(
		a.injector,
		a.ResetConfiguration,
	)

	adminGroup := apiGroup.Group("/admin")
	adminGroup.Use(a.ValidateAdminMiddleware)

	adminGroup.GET("/overview", ac.GetOverview)
	adminGroup.GET("/users", ac.GetUsers)
	adminGroup.POST("/users", ac.CreateUser)
	adminGroup.GET("/users/:id", ac.GetUser)
	adminGroup.PUT("/users/:id", ac.UpdateUser)
	adminGroup.POST("/users/:id/rotate-ap-key", ac.RotateUserAPKey)
	adminGroup.DELETE("/users/:id", ac.DeleteUser)
	adminGroup.DELETE("/users/:id/sessions", ac.RevokeUserSessions)
	adminGroup.POST("/users/:id/refresh-workouts", ac.RefreshUserWorkouts)
	adminGroup.POST("/workouts/refresh", ac.RefreshAllWorkouts)
	adminGroup.GET("/oauth-clients", ac.GetOAuthClients)
	adminGroup.DELETE("/oauth-clients/:clientId", ac.DeleteOAuthClient)
	adminGroup.DELETE("/jobs/failed", ac.CleanupFailedJobs)
	adminGroup.POST("/jobs/requeue", ac.RequeueFailedJobs)
	adminGroup.GET("/security", ac.GetSecurityStatus)
	adminGroup.POST("/security/logout-all", ac.LogoutAllUsers)
	adminGroup.PUT("/config", ac.UpdateConfig)

	fc := controller.NewAdminFederationController(a.injector)
	fedGroup := adminGroup.Group("/federation")
	fedGroup.GET("/overview", fc.GetFederationOverview)
	fedGroup.GET("/instances", fc.ListInstances)
	fedGroup.GET("/domain-blocks", fc.ListDomainBlocks)
	fedGroup.POST("/domain-blocks", fc.CreateDomainBlock)
	fedGroup.PUT("/domain-blocks/:id", fc.UpdateDomainBlock)
	fedGroup.DELETE("/domain-blocks/:id", fc.DeleteDomainBlock)
	fedGroup.GET("/deliveries", fc.ListDeliveries)
	fedGroup.POST("/deliveries/:id/retry", fc.RetryDelivery)
	fedGroup.POST("/deliveries/retry-failed", fc.RetryAllFailedDeliveries)
	fedGroup.DELETE("/deliveries/dead-letter", fc.PurgeDeadLetterDeliveries)
	fedGroup.GET("/inbox-events", fc.ListInboxEvents)
	fedGroup.POST("/profiles/:id/refresh", fc.RefreshRemoteProfile)
}

func (a *App) registerEquipmentController(apiGroup *echo.Group) {
	ec := controller.NewEquipmentController(a.injector)

	apiGroup.GET("/equipment", ec.GetEquipmentList)
	apiGroup.GET("/equipment/:id", ec.GetEquipment)
	apiGroup.POST("/equipment", ec.CreateEquipment)
	apiGroup.PUT("/equipment/:id", ec.UpdateEquipment)
	apiGroup.DELETE("/equipment/:id", ec.DeleteEquipment)
}

func (a *App) registerWorkoutController(apiGroupOptional, apiGroup *echo.Group) {
	wc := controller.NewWorkoutController(a.injector)

	workoutOptionalGroup := apiGroupOptional.Group("/workouts")
	workoutOptionalGroup.GET("/recent", wc.GetRecentWorkouts)
	workoutOptionalGroup.GET("/calendar", wc.GetWorkoutCalendar)
	workoutOptionalGroup.GET("/:id", wc.GetWorkout)
	workoutOptionalGroup.GET("/:id/likes", wc.GetWorkoutLikes)
	workoutOptionalGroup.GET("/:id/breakdown", wc.GetWorkoutBreakdown)
	workoutOptionalGroup.GET("/:id/stats-range", wc.GetWorkoutRangeStats)
	workoutOptionalGroup.GET("/:id/replies", wc.GetWorkoutReplies)
	workoutOptionalGroup.GET("/:id/download", wc.DownloadWorkout)
	workoutOptionalGroup.GET("/:id/attachments/:attachment_id", wc.DownloadWorkoutAttachment)

	workoutGroup := apiGroup.Group("/workouts")
	workoutGroup.GET("", wc.GetWorkouts)
	workoutGroup.GET("/filter-options", wc.GetWorkoutFilterOptions)
	workoutGroup.POST("", wc.CreateWorkout)
	workoutGroup.POST("/preview", wc.PreviewWorkout)
	workoutGroup.POST("/:id/like", wc.LikeWorkout)
	workoutGroup.DELETE("/:id/like", wc.UnlikeWorkout)
	workoutGroup.POST("/like", wc.LikeWorkoutByObject)
	workoutGroup.POST("/:id/replies", wc.CreateReply)
	workoutGroup.PUT("/:id/replies/:replyId", wc.UpdateReply)
	workoutGroup.DELETE("/:id/replies/:replyId", wc.DeleteReply)
	workoutGroup.GET("/download-zip", wc.DownloadWorkoutsZip)
	workoutGroup.POST("/add-equipment", wc.AddEquipmentToWorkouts)
	workoutGroup.PUT("/:id", wc.UpdateWorkout)
	workoutGroup.POST("/:id/toggle-lock", wc.ToggleWorkoutLock)
	workoutGroup.POST("/:id/refresh", wc.RefreshWorkout)
	workoutGroup.POST("/:id/republish", wc.RepublishWorkout)
	workoutGroup.POST("/:id/attachments", wc.UploadWorkoutAttachments)
	workoutGroup.DELETE("/:id/attachments/:attachment_id", wc.DeleteWorkoutAttachment)
	workoutGroup.DELETE("/:id", wc.DeleteWorkout)
}

func (a *App) registerTourController(apiGroup *echo.Group) {
	tourC := controller.NewTourController(a.injector)

	toursGroup := apiGroup.Group("/tours")
	toursGroup.GET("", tourC.GetTours)
	toursGroup.GET("/statistics", tourC.GetTourStatistics)
	toursGroup.POST("", tourC.CreateTour)
	toursGroup.GET("/:id", tourC.GetTour)
	toursGroup.PUT("/:id", tourC.UpdateTour)
	toursGroup.DELETE("/:id", tourC.DeleteTour)
	toursGroup.GET("/:id/workouts", tourC.GetTourWorkouts)
	toursGroup.POST("/:id/workouts", tourC.AddTourWorkouts)
	toursGroup.POST("/:id/workouts/remove", tourC.RemoveTourWorkouts)
	toursGroup.GET("/:id/tracks", tourC.GetTourTracks)
	toursGroup.GET("/:id/stats", tourC.GetTourStats)
}

func (a *App) registerHeatmapController(apiGroup *echo.Group) {
	hc := controller.NewHeatmapController(a.injector)

	apiGroup.GET("/workouts/coordinates", hc.GetWorkoutCoordinates)
	apiGroup.GET("/workouts/centers", hc.GetWorkoutCenters)
	apiGroup.GET("/workouts/tracks", hc.GetWorkoutTracks)
}

func (a *App) registerMeasurementController(apiGroup *echo.Group) {
	mc := controller.NewMeasurementController(a.injector)

	apiGroup.GET("/measurements", mc.GetMeasurements)
	apiGroup.POST("/measurements", mc.CreateMeasurement)
	apiGroup.DELETE("/measurements/:date", mc.DeleteMeasurement)
}

func (a *App) registerRouteSegmentController(apiGroupOptional, apiGroup *echo.Group) {
	rsc := controller.NewRouteSegmentController(a.injector)

	routeSegmentsOptional := apiGroupOptional.Group("/route-segments")
	routeSegmentsOptional.GET("", rsc.GetRouteSegments)
	routeSegmentsOptional.GET("/map", rsc.GetRouteSegmentsMap)
	routeSegmentsOptional.GET("/:id", rsc.GetRouteSegment)
	routeSegmentsOptional.GET("/:id/matches", rsc.GetRouteSegmentMatches)
	routeSegmentsOptional.GET("/:id/preview", rsc.GetPreview)
	routeSegmentsOptional.GET("/:id/replies", rsc.GetReplies)
	routeSegmentsOptional.GET("/:id/likes", rsc.GetRouteSegmentLikers)
	routeSegmentsOptional.GET("/:id/download", rsc.DownloadRouteSegment)

	routeSegmentsGroup := apiGroup.Group("/route-segments")
	routeSegmentsGroup.POST("", rsc.CreateRouteSegment)
	routeSegmentsGroup.PUT("/:id", rsc.UpdateRouteSegment)
	routeSegmentsGroup.DELETE("/:id", rsc.DeleteRouteSegment)
	routeSegmentsGroup.POST("/:id/refresh", rsc.RefreshRouteSegment)
	routeSegmentsGroup.POST("/:id/matches", rsc.FindRouteSegmentMatches)
	routeSegmentsGroup.POST("/:id/replies", rsc.CreateReply)
	routeSegmentsGroup.DELETE("/:id/replies/:replyId", rsc.DeleteReply)
	routeSegmentsGroup.POST("/:id/like", rsc.LikeRouteSegment)
	routeSegmentsGroup.DELETE("/:id/like", rsc.UnlikeRouteSegment)
	apiGroup.POST("/workouts/:id/route-segment", rsc.CreateRouteSegmentFromWorkout)
}
