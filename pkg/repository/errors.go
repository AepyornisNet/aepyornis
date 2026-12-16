package repository

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrNotFound     = errors.New("record not found")
	ErrConflict     = errors.New("record conflict")
	ErrInvalidInput = errors.New("invalid input")
)

const (
	pgErrUniqueViolation     = "23505"
	pgErrForeignKeyViolation = "23503"
)

func mapDBError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgErrUniqueViolation:
			return fmt.Errorf("%w: %w", ErrConflict, err)
		case pgErrForeignKeyViolation:
			return fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
	}

	return err
}

func marshalJSON(v any) (json.RawMessage, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func unmarshalJSON[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 || string(raw) == "null" {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, err
	}
	return v, nil
}

func marshalOptionalJSON(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	return marshalJSON(v)
}

func uint64ToInt64(v uint64) int64 {
	return int64(v)
}

func int64ToUint64(v int64) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v)
}

func timePtrToTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil || t.IsZero() {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func stringPtr(s string) *string {
	return &s
}

// encodeEWKBPoint encodes a WGS84 (SRID 4326) point in PostGIS binary EWKB format for pgx.CopyFrom.
func encodeEWKBPoint(lat, lng float64) []byte {
	buf := make([]byte, 25)
	buf[0] = 1                                          // little-endian (NDR)
	binary.LittleEndian.PutUint32(buf[1:5], 0x20000001) // Point | SRID flag
	binary.LittleEndian.PutUint32(buf[5:9], 4326)       // WGS84 SRID
	binary.LittleEndian.PutUint64(buf[9:17], math.Float64bits(lng))
	binary.LittleEndian.PutUint64(buf[17:25], math.Float64bits(lat))
	return buf
}

func uint64SliceToInt64(vals []uint64) []int64 {
	out := make([]int64, len(vals))
	for i, v := range vals {
		out[i] = int64(v)
	}
	return out
}

func uint64PtrToInt64Ptr(v *uint64) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v)
	return &n
}

func int64PtrToUint64Ptr(v *int64) *uint64 {
	if v == nil {
		return nil
	}
	n := uint64(*v)
	return &n
}

func ptrString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ptrBool(b bool) *bool {
	return &b
}

func ptrFloat64(f float64) *float64 {
	return &f
}

func ptrTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t
	return &u
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefBool(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

func derefFloat64(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func derefInt64(n *int64) int64 {
	if n == nil {
		return 0
	}
	return *n
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func timePtrToModelDatePtr(t *time.Time) *model.Date {
	if t == nil {
		return nil
	}
	d := model.DateFromTime(*t)
	return &d
}

func modelDatePtrToTimePtr(d *model.Date) *time.Time {
	if d == nil || d.IsZero() {
		return nil
	}
	t := d.Time()
	return &t
}

func nonZeroLimit(limit int) int32 {
	if limit <= 0 {
		return 0
	}
	return int32(limit)
}

func nonZeroOffset(offset int) int32 {
	if offset <= 0 {
		return 0
	}
	return int32(offset)
}
