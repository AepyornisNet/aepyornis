package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/templatehelpers"
	"github.com/codingsince1985/geo-golang"
	"github.com/google/uuid"
	"github.com/restayway/gogis"
	"github.com/samber/do/v2"
)

type RouteSegmentStats struct {
	TotalEfforts   int64
	UniqueAthletes int64
	CourseRecord   *model.RouteSegmentMatch
	AvgDuration    float64
	AvgSpeed       float64
}

type RouteSegmentMapRow struct {
	ID            uint64
	Name          string
	Category      string
	Difficulty    model.RouteSegmentDifficulty
	AddressString string
	GeoAddress    *geo.Address
	Center        model.MapCenter
	TotalDistance float64
	TotalUp       float64
	Bidirectional bool
	Circular      bool
	CenterLat     float64
	CenterLng     float64
	PointsGeoJSON string
}

func (r RouteSegmentMapRow) Address() string {
	if r.AddressString != "" && r.AddressString != model.UnknownLocation {
		return r.AddressString
	}
	if r.GeoAddress != nil {
		return r.GeoAddress.FormattedAddress
	}
	return ""
}

type RouteSegment interface {
	GetByID(ctx context.Context, id uint64) (*model.RouteSegment, error)
	GetByPublicUUID(ctx context.Context, publicUUID uuid.UUID) (*model.RouteSegment, error)
	GetByRemoteIRI(ctx context.Context, remoteIRI string) (*model.RouteSegment, error)
	GetCoverImage(ctx context.Context, id uint64) ([]byte, string, error)
	CanRead(ctx context.Context, viewer *model.User, segmentID uint64) (bool, error)
	Count(ctx context.Context, viewer *model.User, filters *model.RouteSegmentFilters) (int64, error)
	List(ctx context.Context, viewer *model.User, filters *model.RouteSegmentFilters, limit int, offset int) ([]*model.RouteSegment, error)
	MatchCounts(ctx context.Context, segmentIDs []uint64, viewer *model.User) (map[uint64]int, error)
	ListForMap(ctx context.Context, viewer *model.User, filters *model.RouteSegmentFilters, includeGeometry bool, simplifyTolerance float64, limit int) ([]RouteSegmentMapRow, error)
	CreateFromContent(ctx context.Context, profileID uint64, notes string, filename string, content []byte) (*model.RouteSegment, error)
	Save(ctx context.Context, routeSegment *model.RouteSegment) error
	Delete(ctx context.Context, routeSegment *model.RouteSegment) error
	Like(ctx context.Context, routeSegmentID uint64, profileID uint64) error
	Unlike(ctx context.Context, routeSegmentID uint64, profileID uint64) error
	HasLiked(ctx context.Context, routeSegmentID uint64, profileID uint64) (bool, error)
	CountLikes(ctx context.Context, routeSegmentID uint64) (int64, error)
	GetLikers(ctx context.Context, routeSegmentID uint64) ([]*model.Profile, error)
	GetLikes(ctx context.Context, routeSegmentID uint64) ([]model.APStatusLike, error)
	GetMatches(ctx context.Context, routeSegmentID uint64, viewer *model.User, sortBy string, limit int, offset int) ([]*model.RouteSegmentMatch, int64, error)
	GetStats(ctx context.Context, routeSegmentID uint64, viewer *model.User) (*RouteSegmentStats, error)
	RematchRouteSegment(ctx context.Context, segmentID uint64) error
	RematchWorkout(ctx context.Context, workoutID uint64) error
	CountReplies(ctx context.Context, segmentID uint64) (int64, error)
	ListReplies(ctx context.Context, segmentID uint64, limit, offset int) ([]model.APStatus, error)
	GetReplyByID(ctx context.Context, segmentID, replyID uint64) (*model.APStatus, error)
	CreateReply(ctx context.Context, segmentID, profileID uint64, content, objectID string) (*model.APStatus, error)
	DeleteReply(ctx context.Context, segmentID, replyID uint64) error
}

type routeSegmentRepository struct {
	queries     *sqlc.Queries
	txm         db.TxManager
	profileRepo Profile
}

func NewRouteSegment(injector do.Injector) (RouteSegment, error) {
	return &routeSegmentRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		txm:         do.MustInvoke[db.TxManager](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func viewerInfo(viewer *model.User) (int64, bool) {
	if viewer == nil || viewer.IsAnonymous() {
		return 0, false
	}
	return uint64ToInt64(viewer.Profile.ID), viewer.Admin
}

func (r *routeSegmentRepository) GetByID(ctx context.Context, id uint64) (*model.RouteSegment, error) {
	row, err := r.queries.GetRouteSegmentByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	rs := mapRouteSegmentFromSQLC(
		row.ID, row.CreatedAt, row.UpdatedAt, row.ProfileID,
		row.Category, row.Visibility, row.Description, row.Difficulty,
		row.GeoAddress, row.Name, row.Notes, row.AddressString, row.Filename,
		row.PointsEwkt, row.Content, row.Checksum, row.Center,
		row.TotalDistance, row.MinElevation, row.MaxElevation, row.TotalUp, row.TotalDown,
		row.Bidirectional, row.Circular, row.Dirty,
		row.PublicUuid, row.IsRemote, row.RemoteIri, row.RemoteUrl, row.ApStatusID,
		row.Subcategory, row.EstimatedDuration, row.Tags, row.CoverImageContentType,
	)
	if rs.ProfileID != 0 {
		if p, pErr := r.profileRepo.GetByID(ctx, rs.ProfileID); pErr == nil {
			rs.Profile = p
		}
	}
	matches, _, err := r.GetMatches(ctx, rs.ID, &model.User{UserData: model.UserData{Admin: true}}, "oldest", 10000, 0)
	if err == nil {
		rs.RouteSegmentMatches = matches
	}
	return rs, nil
}

func (r *routeSegmentRepository) GetByPublicUUID(ctx context.Context, publicUUID uuid.UUID) (*model.RouteSegment, error) {
	row, err := r.queries.GetRouteSegmentByPublicUUID(ctx, publicUUID)
	if err != nil {
		return nil, mapDBError(err)
	}
	rs := mapRouteSegmentFromSQLC(
		row.ID, row.CreatedAt, row.UpdatedAt, row.ProfileID,
		row.Category, row.Visibility, row.Description, row.Difficulty,
		row.GeoAddress, row.Name, row.Notes, row.AddressString, row.Filename,
		row.PointsEwkt, row.Content, row.Checksum, row.Center,
		row.TotalDistance, row.MinElevation, row.MaxElevation, row.TotalUp, row.TotalDown,
		row.Bidirectional, row.Circular, row.Dirty,
		row.PublicUuid, row.IsRemote, row.RemoteIri, row.RemoteUrl, row.ApStatusID,
		row.Subcategory, row.EstimatedDuration, row.Tags, row.CoverImageContentType,
	)
	if img, ct, iErr := r.GetCoverImage(ctx, rs.ID); iErr == nil && len(img) > 0 {
		rs.CoverImage = img
		rs.CoverImageContentType = ct
	}
	if rs.ProfileID != 0 {
		if p, pErr := r.profileRepo.GetByID(ctx, rs.ProfileID); pErr == nil {
			rs.Profile = p
		}
	}
	return rs, nil
}

func (r *routeSegmentRepository) GetByRemoteIRI(ctx context.Context, remoteIRI string) (*model.RouteSegment, error) {
	iri := strings.TrimSpace(remoteIRI)
	if iri == "" {
		return nil, ErrInvalidInput
	}
	row, err := r.queries.GetRouteSegmentByRemoteIRI(ctx, &iri)
	if err != nil {
		return nil, mapDBError(err)
	}
	rs := mapRouteSegmentFromSQLC(
		row.ID, row.CreatedAt, row.UpdatedAt, row.ProfileID,
		row.Category, row.Visibility, row.Description, row.Difficulty,
		row.GeoAddress, row.Name, row.Notes, row.AddressString, row.Filename,
		row.PointsEwkt, row.Content, row.Checksum, row.Center,
		row.TotalDistance, row.MinElevation, row.MaxElevation, row.TotalUp, row.TotalDown,
		row.Bidirectional, row.Circular, row.Dirty,
		row.PublicUuid, row.IsRemote, row.RemoteIri, row.RemoteUrl, row.ApStatusID,
		row.Subcategory, row.EstimatedDuration, row.Tags, row.CoverImageContentType,
	)
	return rs, nil
}

func (r *routeSegmentRepository) GetCoverImage(ctx context.Context, id uint64) ([]byte, string, error) {
	row, err := r.queries.GetRouteSegmentCoverImageByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, "", mapDBError(err)
	}
	if len(row.CoverImage) == 0 {
		return nil, "", ErrNotFound
	}
	return row.CoverImage, row.CoverImageContentType, nil
}

func (r *routeSegmentRepository) CountReplies(ctx context.Context, segmentID uint64) (int64, error) {
	n, err := r.queries.CountRepliesByRouteSegmentID(ctx, uint64PtrToInt64Ptr(&segmentID))
	return n, mapDBError(err)
}

func (r *routeSegmentRepository) ListReplies(ctx context.Context, segmentID uint64, limit, offset int) ([]model.APStatus, error) {
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.queries.ListRepliesByRouteSegmentID(ctx, sqlc.ListRepliesByRouteSegmentIDParams{
		RouteSegmentID: uint64PtrToInt64Ptr(&segmentID),
		Limit:          int32(limit),
		Offset:         int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]model.APStatus, 0, len(rows))
	for _, row := range rows {
		st := mapAPStatusFromSQLC(row)
		if st.ProfileID != nil {
			if p, pErr := r.profileRepo.GetByID(ctx, *st.ProfileID); pErr == nil {
				st.Profile = p
			}
		}
		out = append(out, st)
	}
	return out, nil
}

func (r *routeSegmentRepository) GetReplyByID(ctx context.Context, segmentID, replyID uint64) (*model.APStatus, error) {
	if segmentID == 0 || replyID == 0 {
		return nil, ErrInvalidInput
	}
	row, err := r.queries.GetAPStatusByID(ctx, uint64ToInt64(replyID))
	if err != nil {
		return nil, mapDBError(err)
	}
	if row.DeletedAt != nil || row.StatusType != model.APStatusTypeReply || row.RouteSegmentID == nil || int64ToUint64(*row.RouteSegmentID) != segmentID {
		return nil, ErrNotFound
	}
	st := mapAPStatusFromSQLC(row)
	if st.ProfileID != nil {
		if p, pErr := r.profileRepo.GetByID(ctx, *st.ProfileID); pErr == nil {
			st.Profile = p
		}
	}
	return &st, nil
}

func (r *routeSegmentRepository) CreateReply(ctx context.Context, segmentID, profileID uint64, content, objectID string) (*model.APStatus, error) {
	if segmentID == 0 || profileID == 0 || strings.TrimSpace(content) == "" {
		return nil, ErrInvalidInput
	}
	sanitized := templatehelpers.SanitizeReplyHTML(content)
	if sanitized == "" {
		return nil, ErrInvalidInput
	}
	now := time.Now().UTC()
	id := uuid.New()
	if strings.TrimSpace(objectID) == "" {
		objectID = "local-rs-reply:" + id.String()
	}
	origin := "local"
	if strings.HasPrefix(objectID, "http://") || strings.HasPrefix(objectID, "https://") {
		origin = "remote"
	}
	pid := uint64ToInt64(profileID)
	rsID := uint64ToInt64(segmentID)
	var parentObjPtr *string
	if parent, pErr := r.queries.GetRouteSegmentStatusBySegmentID(ctx, &rsID); pErr == nil {
		parentObjPtr = &parent.ObjectID
	}
	row, err := r.queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt:         &now,
		UpdatedAt:         &now,
		PublicUuid:        id,
		ProfileID:         &pid,
		RouteSegmentID:    &rsID,
		StatusType:        model.APStatusTypeReply,
		Origin:            origin,
		ActivityID:        objectID,
		ObjectID:          objectID,
		InReplyToObjectID: parentObjPtr,
		Activity:          json.RawMessage(`{}`),
		Content:           &sanitized,
		PublishedAt:       &now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	st := mapAPStatusFromSQLC(row)
	if p, pErr := r.profileRepo.GetByID(ctx, profileID); pErr == nil {
		st.Profile = p
	}
	return &st, nil
}

func (r *routeSegmentRepository) DeleteReply(ctx context.Context, segmentID, replyID uint64) error {
	if _, err := r.GetReplyByID(ctx, segmentID, replyID); err != nil {
		return err
	}
	now := time.Now().UTC()
	return mapDBError(r.queries.SoftDeleteAPStatusByID(ctx, sqlc.SoftDeleteAPStatusByIDParams{
		ID:        uint64ToInt64(replyID),
		DeletedAt: &now,
	}))
}

func (r *routeSegmentRepository) CanRead(ctx context.Context, viewer *model.User, segmentID uint64) (bool, error) {
	vid, isAdmin := viewerInfo(viewer)
	ok, err := r.queries.CanReadRouteSegment(ctx, sqlc.CanReadRouteSegmentParams{
		SegmentID:       uint64ToInt64(segmentID),
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
	})
	return ok, mapDBError(err)
}

func (r *routeSegmentRepository) Count(ctx context.Context, viewer *model.User, filters *model.RouteSegmentFilters) (int64, error) {
	vid, isAdmin := viewerInfo(viewer)
	var ownerID *int64
	var cat, diff, search *string
	if filters != nil {
		if filters.OwnerProfileID != nil && *filters.OwnerProfileID > 0 {
			oid := int64(*filters.OwnerProfileID)
			ownerID = &oid
		} else if filters.Owner == "mine" && vid > 0 {
			ownerID = &vid
		}
		if filters.Category != "" {
			c := filters.Category
			cat = &c
		}
		if filters.Difficulty != "" {
			d := string(filters.Difficulty)
			diff = &d
		}
		if filters.Query != "" {
			q := filters.Query
			search = &q
		}
	}
	count, err := r.queries.CountRouteSegments(ctx, sqlc.CountRouteSegmentsParams{
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
		OwnerProfileID:  ownerID,
		Category:        cat,
		Difficulty:      diff,
		Search:          search,
	})
	return count, mapDBError(err)
}

func (r *routeSegmentRepository) List(ctx context.Context, viewer *model.User, filters *model.RouteSegmentFilters, limit int, offset int) ([]*model.RouteSegment, error) {
	vid, isAdmin := viewerInfo(viewer)
	var ownerID *int64
	var cat, diff, search *string
	if filters != nil {
		if filters.OwnerProfileID != nil && *filters.OwnerProfileID > 0 {
			oid := int64(*filters.OwnerProfileID)
			ownerID = &oid
		} else if filters.Owner == "mine" && vid > 0 {
			ownerID = &vid
		}
		if filters.Category != "" {
			c := filters.Category
			cat = &c
		}
		if filters.Difficulty != "" {
			d := string(filters.Difficulty)
			diff = &d
		}
		if filters.Query != "" {
			q := filters.Query
			search = &q
		}
	}
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.queries.ListRouteSegments(ctx, sqlc.ListRouteSegmentsParams{
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
		OwnerProfileID:  ownerID,
		Category:        cat,
		Difficulty:      diff,
		Search:          search,
		LimitRows:       int32(limit),
		OffsetRows:      int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	profileCache := make(map[uint64]*model.Profile)
	out := make([]*model.RouteSegment, 0, len(rows))
	for _, row := range rows {
		rs := mapRouteSegmentFromSQLC(
			row.ID, row.CreatedAt, row.UpdatedAt, row.ProfileID,
			row.Category, row.Visibility, row.Description, row.Difficulty,
			row.GeoAddress, row.Name, row.Notes, row.AddressString, row.Filename,
			"", nil, row.Checksum, row.Center,
			row.TotalDistance, row.MinElevation, row.MaxElevation, row.TotalUp, row.TotalDown,
			row.Bidirectional, row.Circular, row.Dirty,
			row.PublicUuid, row.IsRemote, row.RemoteIri, row.RemoteUrl, row.ApStatusID,
			row.Subcategory, row.EstimatedDuration, row.Tags, row.CoverImageContentType,
		)
		if rs.ProfileID != 0 {
			if cached, ok := profileCache[rs.ProfileID]; ok {
				rs.Profile = cached
			} else if p, pErr := r.profileRepo.GetByID(ctx, rs.ProfileID); pErr == nil {
				profileCache[rs.ProfileID] = p
				rs.Profile = p
			}
		}
		out = append(out, rs)
	}
	return out, nil
}

func (r *routeSegmentRepository) MatchCounts(ctx context.Context, segmentIDs []uint64, viewer *model.User) (map[uint64]int, error) {
	out := make(map[uint64]int, len(segmentIDs))
	if len(segmentIDs) == 0 {
		return out, nil
	}
	vid, isAdmin := viewerInfo(viewer)
	rows, err := r.queries.CountMatchesBySegmentIDsVisible(ctx, sqlc.CountMatchesBySegmentIDsVisibleParams{
		SegmentIds:      uint64SliceToInt64(segmentIDs),
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	for _, row := range rows {
		out[int64ToUint64(row.RouteSegmentID)] = int(row.MatchCount)
	}
	return out, nil
}

func (r *routeSegmentRepository) ListForMap(ctx context.Context, viewer *model.User, filters *model.RouteSegmentFilters, includeGeometry bool, simplifyTolerance float64, limit int) ([]RouteSegmentMapRow, error) {
	vid, isAdmin := viewerInfo(viewer)
	var cat, diff, search *string
	var minLon, minLat, maxLon, maxLat *float64
	if filters != nil {
		if filters.Category != "" {
			c := filters.Category
			cat = &c
		}
		if filters.Difficulty != "" {
			d := string(filters.Difficulty)
			diff = &d
		}
		if filters.Query != "" {
			q := filters.Query
			search = &q
		}
		if filters.HasBoundingBox() {
			minLon, minLat, maxLon, maxLat = filters.MinLng, filters.MinLat, filters.MaxLng, filters.MaxLat
		}
	}
	if limit <= 0 {
		limit = 200
	}
	tol := simplifyTolerance
	if tol <= 0 {
		tol = 0.0001
	}
	rows, err := r.queries.ListRouteSegmentsForMap(ctx, sqlc.ListRouteSegmentsForMapParams{
		Tolerance:       tol,
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
		Category:        cat,
		Difficulty:      diff,
		Search:          search,
		MinLon:          minLon,
		MinLat:          minLat,
		MaxLon:          maxLon,
		MaxLat:          maxLat,
		LimitRows:       int32(limit),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]RouteSegmentMapRow, 0, len(rows))
	for _, row := range rows {
		geom := ""
		if includeGeometry {
			geom = row.GeometryJson
		}
		out = append(out, RouteSegmentMapRow{
			ID:            int64ToUint64(row.ID),
			Name:          row.Name,
			Category:      row.Category,
			Difficulty:    model.RouteSegmentDifficulty(row.Difficulty),
			TotalDistance: row.TotalDistance,
			TotalUp:       row.TotalUp,
			AddressString: row.AddressString,
			Bidirectional: row.Bidirectional,
			Circular:      row.Circular,
			CenterLat:     row.CenterLat,
			CenterLng:     row.CenterLng,
			PointsGeoJSON: geom,
		})
	}
	return out, nil
}

func (r *routeSegmentRepository) CreateFromContent(ctx context.Context, profileID uint64, notes string, filename string, content []byte) (*model.RouteSegment, error) {
	rs, err := model.NewRouteSegment(notes, filename, content)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", model.ErrInvalidData, err)
	}
	rs.ProfileID = profileID
	if err := r.Save(ctx, rs); err != nil {
		return nil, err
	}
	return rs, nil
}

func (r *routeSegmentRepository) Save(ctx context.Context, rs *model.RouteSegment) error {
	if rs == nil {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	geoAddrJSON := marshalNullableJSON(rs.GeoAddress)
	centerJSON := marshalNullableJSON(rs.Center)
	ewkt := formatLineStringEWKT(rs.Points)
	vis := string(rs.Visibility)
	diff := string(rs.Difficulty)

	if rs.ID == 0 {
		if rs.PublicUUID == uuid.Nil {
			rs.PublicUUID = uuid.New()
		}
		tags := rs.Tags
		if tags == nil {
			tags = []string{}
		}
		row, err := r.queries.CreateRouteSegment(ctx, sqlc.CreateRouteSegmentParams{
			CreatedAt:             &now,
			UpdatedAt:             &now,
			ProfileID:             uint64ToInt64(rs.ProfileID),
			Category:              stringPtr(rs.Category),
			Visibility:            vis,
			Description:           stringPtr(rs.Description),
			Difficulty:            stringPtr(diff),
			GeoAddress:            geoAddrJSON,
			Name:                  rs.Name,
			Notes:                 stringPtr(rs.Notes),
			AddressString:         stringPtr(rs.AddressString),
			Filename:              stringPtr(rs.Filename),
			Column13:              ewkt,
			Content:               rs.Content,
			Checksum:              rs.Checksum,
			Center:                centerJSON,
			TotalDistance:         &rs.TotalDistance,
			MinElevation:          &rs.MinElevation,
			MaxElevation:          &rs.MaxElevation,
			TotalUp:               &rs.TotalUp,
			TotalDown:             &rs.TotalDown,
			Bidirectional:         &rs.Bidirectional,
			Circular:              &rs.Circular,
			Dirty:                 &rs.Dirty,
			PublicUuid:            rs.PublicUUID,
			IsRemote:              rs.IsRemote,
			RemoteIri:             stringPtr(rs.RemoteIRI),
			RemoteUrl:             stringPtr(rs.RemoteURL),
			ApStatusID:            uint64PtrToInt64Ptr(rs.APStatusID),
			Subcategory:           rs.Subcategory,
			EstimatedDuration:     rs.EstimatedDuration,
			Tags:                  tags,
			CoverImage:            rs.CoverImage,
			CoverImageContentType: rs.CoverImageContentType,
		})
		if err != nil {
			return mapDBError(err)
		}
		rs.ID = int64ToUint64(row.ID)
		rs.PublicUUID = row.PublicUuid
		rs.CreatedAt = derefTime(row.CreatedAt)
		rs.UpdatedAt = derefTime(row.UpdatedAt)
		return nil
	}

	tags := rs.Tags
	if tags == nil {
		tags = []string{}
	}
	row, err := r.queries.UpdateRouteSegment(ctx, sqlc.UpdateRouteSegmentParams{
		ID:                    uint64ToInt64(rs.ID),
		UpdatedAt:             &now,
		Category:              stringPtr(rs.Category),
		Visibility:            vis,
		Description:           stringPtr(rs.Description),
		Difficulty:            stringPtr(diff),
		GeoAddress:            geoAddrJSON,
		Name:                  rs.Name,
		Notes:                 stringPtr(rs.Notes),
		AddressString:         stringPtr(rs.AddressString),
		Filename:              stringPtr(rs.Filename),
		Column12:              ewkt,
		Content:               rs.Content,
		Checksum:              rs.Checksum,
		Center:                centerJSON,
		TotalDistance:         &rs.TotalDistance,
		MinElevation:          &rs.MinElevation,
		MaxElevation:          &rs.MaxElevation,
		TotalUp:               &rs.TotalUp,
		TotalDown:             &rs.TotalDown,
		Bidirectional:         &rs.Bidirectional,
		Circular:              &rs.Circular,
		Dirty:                 &rs.Dirty,
		IsRemote:              rs.IsRemote,
		RemoteIri:             stringPtr(rs.RemoteIRI),
		RemoteUrl:             stringPtr(rs.RemoteURL),
		ApStatusID:            uint64PtrToInt64Ptr(rs.APStatusID),
		Subcategory:           rs.Subcategory,
		EstimatedDuration:     rs.EstimatedDuration,
		Tags:                  tags,
		CoverImage:            rs.CoverImage,
		CoverImageContentType: rs.CoverImageContentType,
	})
	if err != nil {
		return mapDBError(err)
	}
	rs.UpdatedAt = derefTime(row.UpdatedAt)
	return nil
}

func (r *routeSegmentRepository) Delete(ctx context.Context, rs *model.RouteSegment) error {
	if rs == nil || rs.ID == 0 {
		return ErrInvalidInput
	}
	_, err := r.queries.DeleteRouteSegment(ctx, uint64ToInt64(rs.ID))
	return mapDBError(err)
}

func (r *routeSegmentRepository) routeSegmentStatusID(ctx context.Context, routeSegmentID uint64) (int64, error) {
	segID := uint64ToInt64(routeSegmentID)
	existing, err := r.queries.GetRouteSegmentStatusBySegmentID(ctx, &segID)
	if err == nil {
		return existing.ID, nil
	}
	if !errors.Is(mapDBError(err), ErrNotFound) {
		return 0, mapDBError(err)
	}

	now := time.Now().UTC()
	created, err := r.queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt:      &now,
		UpdatedAt:      &now,
		PublicUuid:     uuid.New(),
		RouteSegmentID: &segID,
		StatusType:     model.APStatusTypeRouteSegment,
		Origin:         "local",
		ActivityID:     fmt.Sprintf("local:route_segment:%d:activity", routeSegmentID),
		ObjectID:       fmt.Sprintf("local:route_segment:%d:object", routeSegmentID),
		Activity:       json.RawMessage(`{}`),
		PublishedAt:    &now,
	})
	if err != nil {
		if errors.Is(mapDBError(err), ErrConflict) {
			refetched, rErr := r.queries.GetRouteSegmentStatusBySegmentID(ctx, &segID)
			if rErr != nil {
				return 0, mapDBError(rErr)
			}
			return refetched.ID, nil
		}
		return 0, mapDBError(err)
	}
	return created.ID, nil
}

func (r *routeSegmentRepository) Like(ctx context.Context, routeSegmentID uint64, profileID uint64) error {
	statusID, err := r.routeSegmentStatusID(ctx, routeSegmentID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	profID := uint64ToInt64(profileID)
	return mapDBError(r.queries.InsertAPStatusLike(ctx, sqlc.InsertAPStatusLikeParams{
		CreatedAt: &now,
		UpdatedAt: &now,
		StatusID:  statusID,
		ProfileID: &profID,
	}))
}

func (r *routeSegmentRepository) Unlike(ctx context.Context, routeSegmentID uint64, profileID uint64) error {
	statusID, err := r.routeSegmentStatusID(ctx, routeSegmentID)
	if err != nil {
		return err
	}
	profID := uint64ToInt64(profileID)
	_, err = r.queries.DeleteAPStatusLike(ctx, sqlc.DeleteAPStatusLikeParams{
		StatusID:  statusID,
		ProfileID: &profID,
	})
	return mapDBError(err)
}

func (r *routeSegmentRepository) HasLiked(ctx context.Context, routeSegmentID uint64, profileID uint64) (bool, error) {
	if profileID == 0 {
		return false, nil
	}
	segID := uint64ToInt64(routeSegmentID)
	profID := uint64ToInt64(profileID)
	ok, err := r.queries.HasLikedRouteSegment(ctx, sqlc.HasLikedRouteSegmentParams{
		RouteSegmentID: &segID,
		ProfileID:      &profID,
	})
	return ok, mapDBError(err)
}

func (r *routeSegmentRepository) CountLikes(ctx context.Context, routeSegmentID uint64) (int64, error) {
	segID := uint64ToInt64(routeSegmentID)
	count, err := r.queries.CountRouteSegmentLikes(ctx, &segID)
	return count, mapDBError(err)
}

func (r *routeSegmentRepository) GetLikers(ctx context.Context, routeSegmentID uint64) ([]*model.Profile, error) {
	likes, err := r.GetLikes(ctx, routeSegmentID)
	if err != nil {
		return nil, err
	}
	profiles := make([]*model.Profile, 0, len(likes))
	for _, l := range likes {
		if l.Profile != nil {
			profiles = append(profiles, l.Profile)
		}
	}
	return profiles, nil
}

func (r *routeSegmentRepository) GetLikes(ctx context.Context, routeSegmentID uint64) ([]model.APStatusLike, error) {
	segID := uint64ToInt64(routeSegmentID)
	rows, err := r.queries.ListRouteSegmentLikes(ctx, &segID)
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]model.APStatusLike, 0, len(rows))
	for _, row := range rows {
		like := model.APStatusLike{
			Model: model.Model{
				ID:        int64ToUint64(row.ID),
				CreatedAt: derefTime(row.CreatedAt),
				UpdatedAt: derefTime(row.UpdatedAt),
			},
			StatusID:  int64ToUint64(row.StatusID),
			ProfileID: int64PtrToUint64Ptr(row.ProfileID),
		}
		if like.ProfileID != nil {
			if p, pErr := r.profileRepo.GetByID(ctx, *like.ProfileID); pErr == nil {
				like.Profile = p
			}
		}
		out = append(out, like)
	}
	return out, nil
}

func (r *routeSegmentRepository) GetMatches(ctx context.Context, routeSegmentID uint64, viewer *model.User, sortBy string, limit int, offset int) ([]*model.RouteSegmentMatch, int64, error) {
	vid, isAdmin := viewerInfo(viewer)
	total, err := r.queries.CountRouteSegmentMatchesVisible(ctx, sqlc.CountRouteSegmentMatchesVisibleParams{
		SegmentID:       uint64ToInt64(routeSegmentID),
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.queries.ListRouteSegmentMatchesVisible(ctx, sqlc.ListRouteSegmentMatchesVisibleParams{
		SegmentID:       uint64ToInt64(routeSegmentID),
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
		SortBy:          sortBy,
		LimitRows:       int32(limit),
		OffsetRows:      int32(offset),
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}
	profileCache := make(map[uint64]*model.Profile)
	out := make([]*model.RouteSegmentMatch, 0, len(rows))
	for _, row := range rows {
		pid := int64ToUint64(row.WorkoutProfileID)
		prof, ok := profileCache[pid]
		if !ok {
			if p, pErr := r.profileRepo.GetByID(ctx, pid); pErr == nil {
				prof = p
				profileCache[pid] = p
			}
		}
		w := &model.Workout{
			Model:      model.Model{ID: int64ToUint64(row.WorkoutID)},
			ProfileID:  pid,
			Profile:    prof,
			Date:       row.WorkoutDate,
			Name:       row.WorkoutName,
			Type:       model.AsWorkoutType(derefString(row.WorkoutType)),
			Visibility: model.WorkoutVisibility(derefString(row.WorkoutVisibility)),
		}
		out = append(out, &model.RouteSegmentMatch{
			ID:             int64ToUint64(row.ID),
			RouteSegmentID: int64ToUint64(row.RouteSegmentID),
			WorkoutID:      int64ToUint64(row.WorkoutID),
			Workout:        w,
			FirstID:        int(derefInt64(row.FirstID)),
			LastID:         int(derefInt64(row.LastID)),
			Distance:       derefFloat64(row.Distance),
			Duration:       time.Duration(derefInt64(row.Duration)),
		})
	}
	return out, total, nil
}

func (r *routeSegmentRepository) GetStats(ctx context.Context, routeSegmentID uint64, viewer *model.User) (*RouteSegmentStats, error) {
	vid, isAdmin := viewerInfo(viewer)
	agg, err := r.queries.GetRouteSegmentStatsVisible(ctx, sqlc.GetRouteSegmentStatsVisibleParams{
		SegmentID:       uint64ToInt64(routeSegmentID),
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	var avgDuration, avgSpeed float64
	if agg.TotalEfforts > 0 && agg.AvgDuration > 0 {
		avgDuration = agg.AvgDuration / float64(time.Second)
		if avgDuration > 0 {
			avgSpeed = agg.AvgDistance / avgDuration
		}
	}
	var courseRecord *model.RouteSegmentMatch
	if agg.TotalEfforts > 0 {
		if matches, _, mErr := r.GetMatches(ctx, routeSegmentID, viewer, "fastest", 1, 0); mErr == nil && len(matches) > 0 {
			courseRecord = matches[0]
		}
	}
	return &RouteSegmentStats{
		TotalEfforts:   agg.TotalEfforts,
		UniqueAthletes: agg.UniqueAthletes,
		CourseRecord:   courseRecord,
		AvgDuration:    avgDuration,
		AvgSpeed:       avgSpeed,
	}, nil
}

func (r *routeSegmentRepository) RematchRouteSegment(ctx context.Context, segmentID uint64) error {
	segID := uint64ToInt64(segmentID)
	candidates, err := r.queries.FindCandidateWorkoutsForRouteSegment(ctx, sqlc.FindCandidateWorkoutsForRouteSegmentParams{
		SegmentID:     segID,
		BboxExpansion: model.RouteSegmentBoundingBoxExpansionDegrees,
	})
	if err != nil {
		return mapDBError(err)
	}
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.DeleteRouteSegmentMatchesBySegmentID(txCtx, segID); err != nil {
			return mapDBError(err)
		}
		for i := 0; i < len(candidates); i += model.RouteSegmentWorkoutBatchSize {
			end := min(i+model.RouteSegmentWorkoutBatchSize, len(candidates))
			matches, mErr := q.MatchRouteSegmentBatched(txCtx, sqlc.MatchRouteSegmentBatchedParams{
				SegmentID:         segID,
				WorkoutIds:        candidates[i:end],
				BboxExpansion:     model.RouteSegmentBoundingBoxExpansionDegrees,
				ZoneBufferM:       model.RouteSegmentZoneBufferMeters,
				MinPointInterval:  model.RouteSegmentMinPointInterval,
				MinLengthFraction: model.RouteSegmentMinLengthFraction,
				MaxHausdorffM:     model.RouteSegmentMaxHausdorffDistance,
			})
			if mErr != nil {
				return mapDBError(mErr)
			}
			for _, m := range matches {
				first := m.StartSort
				last := m.EndSort
				dist := m.TrackLength
				dur := matchDurationNanos(m.StartTime, m.EndTime)
				if _, iErr := q.InsertRouteSegmentMatch(txCtx, sqlc.InsertRouteSegmentMatchParams{
					RouteSegmentID: segID,
					WorkoutID:      m.WorkoutID,
					FirstID:        &first,
					LastID:         &last,
					Distance:       &dist,
					Duration:       &dur,
				}); iErr != nil {
					return mapDBError(iErr)
				}
			}
		}
		now := time.Now().UTC()
		dirty := false
		return mapDBError(q.SetRouteSegmentDirty(txCtx, sqlc.SetRouteSegmentDirtyParams{
			ID:        segID,
			Dirty:     &dirty,
			UpdatedAt: &now,
		}))
	})
}

func (r *routeSegmentRepository) RematchWorkout(ctx context.Context, workoutID uint64) error {
	wid := uint64ToInt64(workoutID)
	segIDs, err := r.queries.FindCandidateSegmentsForWorkout(ctx, sqlc.FindCandidateSegmentsForWorkoutParams{
		WorkoutID:     wid,
		BboxExpansion: model.RouteSegmentBoundingBoxExpansionDegrees,
	})
	if err != nil {
		return mapDBError(err)
	}
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.DeleteRouteSegmentMatchesByWorkoutID(txCtx, wid); err != nil {
			return mapDBError(err)
		}
		for _, segID := range segIDs {
			matches, mErr := q.MatchRouteSegmentBatched(txCtx, sqlc.MatchRouteSegmentBatchedParams{
				SegmentID:         segID,
				WorkoutIds:        []int64{wid},
				BboxExpansion:     model.RouteSegmentBoundingBoxExpansionDegrees,
				ZoneBufferM:       model.RouteSegmentZoneBufferMeters,
				MinPointInterval:  model.RouteSegmentMinPointInterval,
				MinLengthFraction: model.RouteSegmentMinLengthFraction,
				MaxHausdorffM:     model.RouteSegmentMaxHausdorffDistance,
			})
			if mErr != nil {
				return mapDBError(mErr)
			}
			for _, m := range matches {
				first := m.StartSort
				last := m.EndSort
				dist := m.TrackLength
				dur := matchDurationNanos(m.StartTime, m.EndTime)
				if _, iErr := q.InsertRouteSegmentMatch(txCtx, sqlc.InsertRouteSegmentMatchParams{
					RouteSegmentID: segID,
					WorkoutID:      m.WorkoutID,
					FirstID:        &first,
					LastID:         &last,
					Distance:       &dist,
					Duration:       &dur,
				}); iErr != nil {
					return mapDBError(iErr)
				}
			}
		}
		return nil
	})
}

func matchDurationNanos(start, end any) int64 {
	st, ok1 := start.(time.Time)
	et, ok2 := end.(time.Time)
	if !ok1 || !ok2 {
		return 0
	}
	return int64(et.Sub(st))
}

func marshalNullableJSON(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return raw
}

func formatLineStringEWKT(ls gogis.LineString) string {
	if len(ls.Points) < 2 {
		return "SRID=4326;LINESTRING EMPTY"
	}
	var b strings.Builder
	b.WriteString("SRID=4326;LINESTRING(")
	for i, pt := range ls.Points {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(pt.Lng, 'f', -1, 64))
		b.WriteByte(' ')
		b.WriteString(strconv.FormatFloat(pt.Lat, 'f', -1, 64))
	}
	b.WriteByte(')')
	return b.String()
}

func parseLineStringEWKT(ewkt string) gogis.LineString {
	idx := strings.Index(ewkt, "(")
	end := strings.LastIndex(ewkt, ")")
	if idx < 0 || end <= idx+1 {
		return gogis.LineString{}
	}
	parts := strings.Split(ewkt[idx+1:end], ",")
	pts := make([]gogis.Point, 0, len(parts))
	for _, part := range parts {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) < 2 {
			continue
		}
		lng, err1 := strconv.ParseFloat(fields[0], 64)
		lat, err2 := strconv.ParseFloat(fields[1], 64)
		if err1 == nil && err2 == nil {
			pts = append(pts, gogis.Point{Lat: lat, Lng: lng})
		}
	}
	return gogis.LineString{Points: pts}
}

func mapRouteSegmentFromSQLC(
	id int64, createdAt, updatedAt *time.Time, profileID int64,
	category *string, visibility string, description, difficulty *string,
	geoAddress json.RawMessage, name string, notes, addressString, filename *string,
	pointsEWKT string, content, checksum []byte, center json.RawMessage,
	totalDist, minEle, maxEle, totalUp, totalDown *float64,
	bidirectional, circular, dirty *bool,
	publicUUID uuid.UUID, isRemote bool, remoteIRI, remoteURL *string, apStatusID *int64,
	subcategory string, estimatedDuration float64, tags []string, coverImageContentType string,
) *model.RouteSegment {
	var geoAddr *geo.Address
	if len(geoAddress) > 0 && string(geoAddress) != "null" {
		var a geo.Address
		if err := json.Unmarshal(geoAddress, &a); err == nil {
			geoAddr = &a
		}
	}
	var ctr model.MapCenter
	if len(center) > 0 && string(center) != "null" {
		_ = json.Unmarshal(center, &ctr)
	}
	return &model.RouteSegment{
		Model: model.Model{
			ID:        int64ToUint64(id),
			CreatedAt: derefTime(createdAt),
			UpdatedAt: derefTime(updatedAt),
		},
		ProfileID:             int64ToUint64(profileID),
		Category:              derefString(category),
		Visibility:            model.WorkoutVisibility(visibility),
		Description:           derefString(description),
		Difficulty:            model.RouteSegmentDifficulty(derefString(difficulty)),
		GeoAddress:            geoAddr,
		Name:                  name,
		Notes:                 derefString(notes),
		AddressString:         derefString(addressString),
		Filename:              derefString(filename),
		Points:                parseLineStringEWKT(pointsEWKT),
		Content:               content,
		Checksum:              checksum,
		Center:                ctr,
		TotalDistance:         derefFloat64(totalDist),
		MinElevation:          derefFloat64(minEle),
		MaxElevation:          derefFloat64(maxEle),
		TotalUp:               derefFloat64(totalUp),
		TotalDown:             derefFloat64(totalDown),
		Bidirectional:         derefBool(bidirectional),
		Circular:              derefBool(circular),
		Dirty:                 derefBool(dirty),
		PublicUUID:            publicUUID,
		IsRemote:              isRemote,
		RemoteIRI:             derefString(remoteIRI),
		RemoteURL:             derefString(remoteURL),
		APStatusID:            int64PtrToUint64Ptr(apStatusID),
		Subcategory:           subcategory,
		EstimatedDuration:     estimatedDuration,
		Tags:                  tags,
		CoverImageContentType: coverImageContentType,
	}
}
