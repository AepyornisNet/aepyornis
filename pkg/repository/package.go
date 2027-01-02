package repository

import (
	"github.com/samber/do/v2"
)

var Package = do.Package(
	do.Lazy(NewAdmin),
	do.Lazy(NewAPModeration),
	do.Lazy(NewAPStatus),
	do.Lazy(NewAPOutbox),
	do.Lazy(NewAPStatusDelivery),
	do.Lazy(NewAuthSession),
	do.Lazy(NewConfig),
	do.Lazy(NewEquipment),
	do.Lazy(NewFollower),
	do.Lazy(NewHammerhead),
	do.Lazy(NewMeasurement),
	do.Lazy(NewNotification),
	do.Lazy(NewProfile),
	do.Lazy(NewRouteSegment),
	do.Lazy(NewStatistics),
	do.Lazy(NewTour),
	do.Lazy(NewUser),
	do.Lazy(NewWorkout),
	do.Lazy(NewWorkoutLike),
	do.Lazy(NewWorkoutReply),
)
