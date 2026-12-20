// Package service contains application services that compose repositories,
// configuration, and framework integrations.
package service

import "github.com/samber/do/v2"

var Package = do.Package(
	do.Lazy(NewActivityPubRequestService),
	do.Lazy(NewActivityPubActorService),
	do.Lazy(NewActivityPubDeliveryService),
	do.Lazy(NewActivityPubInboxService),
	do.Lazy(NewActivityPubProfileService),
	do.Lazy(NewActivityPubRouteSegmentService),
	do.Lazy(NewActivityPubWorkoutService),
	do.Lazy(NewFediverseAuthService),
	do.Lazy(NewNotificationService),
	do.Lazy(NewTokenService),
	do.Lazy(NewWorkoutService),
)
