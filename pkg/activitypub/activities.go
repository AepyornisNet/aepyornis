package activitypub

import "time"

const activityStreamsContext = "https://www.w3.org/ns/activitystreams"

func NewFollowActivity(activityID, actorIRI, targetActorIRI string) map[string]any {
	return map[string]any{
		"@context": activityStreamsContext,
		"id":       activityID,
		"type":     "Follow",
		"actor":    actorIRI,
		"object":   targetActorIRI,
	}
}

func NewAcceptFollowActivity(activityID, actorIRI, followActivityID, followerIRI, targetIRI string) map[string]any {
	var obj any = map[string]any{
		"type":   "Follow",
		"actor":  followerIRI,
		"object": targetIRI,
	}
	if followActivityID != "" {
		obj = map[string]any{
			"id":     followActivityID,
			"type":   "Follow",
			"actor":  followerIRI,
			"object": targetIRI,
		}
	}
	return map[string]any{
		"@context": activityStreamsContext,
		"id":       activityID,
		"type":     "Accept",
		"actor":    actorIRI,
		"object":   obj,
	}
}

func NewRejectFollowActivity(activityID, actorIRI, followActivityID, followerIRI, targetIRI string) map[string]any {
	var obj any = map[string]any{
		"type":   "Follow",
		"actor":  followerIRI,
		"object": targetIRI,
	}
	if followActivityID != "" {
		obj = map[string]any{
			"id":     followActivityID,
			"type":   "Follow",
			"actor":  followerIRI,
			"object": targetIRI,
		}
	}
	return map[string]any{
		"@context": activityStreamsContext,
		"id":       activityID,
		"type":     "Reject",
		"actor":    actorIRI,
		"object":   obj,
	}
}

func NewUndoFollowActivity(activityID, actorIRI, followActivityID, targetActorIRI string) map[string]any {
	obj := map[string]any{
		"type":   "Follow",
		"actor":  actorIRI,
		"object": targetActorIRI,
	}
	if followActivityID != "" {
		obj["id"] = followActivityID
	}
	return map[string]any{
		"@context": activityStreamsContext,
		"id":       activityID,
		"type":     "Undo",
		"actor":    actorIRI,
		"object":   obj,
	}
}

func NewLikeActivity(activityID, actorIRI, objectIRI string) map[string]any {
	return map[string]any{
		"@context": activityStreamsContext,
		"id":       activityID,
		"type":     "Like",
		"actor":    actorIRI,
		"object":   objectIRI,
	}
}

func NewUndoLikeActivity(activityID, actorIRI, likeActivityID, objectIRI string) map[string]any {
	obj := map[string]any{
		"type":   "Like",
		"actor":  actorIRI,
		"object": objectIRI,
	}
	if likeActivityID != "" {
		obj["id"] = likeActivityID
	}
	return map[string]any{
		"@context": activityStreamsContext,
		"id":       activityID,
		"type":     "Undo",
		"actor":    actorIRI,
		"object":   obj,
	}
}

func NewCreateActivity(activityID, actorIRI string, object map[string]any, to, cc []string) map[string]any {
	return map[string]any{
		"@context":  activityStreamsContext,
		"id":        activityID,
		"type":      "Create",
		"actor":     actorIRI,
		"published": time.Now().UTC().Format(time.RFC3339),
		"to":        to,
		"cc":        cc,
		"object":    object,
	}
}

func NewUpdateActivity(activityID, actorIRI string, object map[string]any, to, cc []string) map[string]any {
	return map[string]any{
		"@context":  activityStreamsContext,
		"id":        activityID,
		"type":      "Update",
		"actor":     actorIRI,
		"published": time.Now().UTC().Format(time.RFC3339),
		"to":        to,
		"cc":        cc,
		"object":    object,
	}
}

func NewDeleteTombstoneActivity(activityID, actorIRI, objectIRI string, to, cc []string) map[string]any {
	return map[string]any{
		"@context": activityStreamsContext,
		"id":       activityID,
		"type":     "Delete",
		"actor":    actorIRI,
		"to":       to,
		"cc":       cc,
		"object": map[string]any{
			"id":   objectIRI,
			"type": "Tombstone",
		},
	}
}
