package activitypub

const (
	ActivityStreamsContextURI = "https://www.w3.org/ns/activitystreams"
	SecurityContextURI        = "https://w3id.org/security/v1"
	PublicCollectionIRI       = "https://www.w3.org/ns/activitystreams#Public"
	AEPYNamespaceURL          = "https://joinaepyornis.org/ns#"
)

func WorkoutNoteContext() []any {
	return []any{
		ActivityStreamsContextURI,
		map[string]string{
			"aepy": AEPYNamespaceURL,
		},
	}
}
