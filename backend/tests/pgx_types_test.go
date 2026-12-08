package tests

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// These tests guard the parameter types used by the search and archive
// queries against pgx encoding surprises (notably UUID arrays).
func TestPgxEncodesUUIDArray(t *testing.T) {
	values := []uuid.UUID{uuid.New(), uuid.New()}
	plan := pgtype.NewMap().PlanEncode(pgtype.UUIDArrayOID, pgtype.BinaryFormatCode, values)
	if plan == nil {
		t.Fatal("pgx cannot encode []uuid.UUID for a uuid[] parameter")
	}
	if _, err := plan.Encode(values, nil); err != nil {
		t.Fatalf("failed to encode []uuid.UUID: %v", err)
	}
}

func TestPgxEncodesNullableFilterParameters(t *testing.T) {
	pgMap := pgtype.NewMap()

	var size *int64
	if plan := pgMap.PlanEncode(pgtype.Int8OID, pgtype.BinaryFormatCode, size); plan == nil {
		t.Fatal("pgx cannot encode a nil *int64 parameter")
	} else if _, err := plan.Encode(size, nil); err != nil {
		t.Fatalf("failed to encode nil *int64: %v", err)
	}

	sizeValue := int64(42)
	if plan := pgMap.PlanEncode(pgtype.Int8OID, pgtype.BinaryFormatCode, &sizeValue); plan == nil {
		t.Fatal("pgx cannot encode a *int64 parameter")
	}

	var updatedAt *time.Time
	if plan := pgMap.PlanEncode(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, updatedAt); plan == nil {
		t.Fatal("pgx cannot encode a nil *time.Time parameter")
	} else if _, err := plan.Encode(updatedAt, nil); err != nil {
		t.Fatalf("failed to encode nil *time.Time: %v", err)
	}
}
