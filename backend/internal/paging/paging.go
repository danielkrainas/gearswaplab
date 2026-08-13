// Package paging encodes the keyset cursors the list endpoints hand out.
//
// Every paged listing here walks (updated_at, id) descending, so one cursor
// format serves all of them. Cursors are opaque to clients but need no
// secrecy: they carry a timestamp and an id the holder could already see.
// Signing them would buy nothing; validating the shape is enough to keep a
// malformed one from reaching SQL.
package paging

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrInvalidCursor means the cursor was not one we issued.
var ErrInvalidCursor = errors.New("paging: invalid cursor")

// Position is where a page continues from: the last row of the page before.
type Position struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

// Encode renders a position as the opaque string clients pass back.
func Encode(position Position) string {
	raw := fmt.Sprintf("%d:%s", position.UpdatedAt.UTC().UnixNano(), position.ID)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// Decode reads a cursor. An empty string means the first page, and reports no
// position and no error.
func Decode(encoded string) (*Position, error) {
	if encoded == "" {
		return nil, nil
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	nanos, id, found := strings.Cut(string(raw), ":")
	if !found {
		return nil, ErrInvalidCursor
	}

	unixNano, err := strconv.ParseInt(nanos, 10, 64)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	return &Position{UpdatedAt: time.Unix(0, unixNano).UTC(), ID: parsedID}, nil
}
