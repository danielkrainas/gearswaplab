// Package paging encodes the keyset cursors the list endpoints hand out.
//
// A paged listing walks (updated_at, id) descending, or, when it is ranked by
// how many stars a project has, (stars, updated_at, id) descending — the pair
// is what breaks a tie between projects on the same number of stars. One
// format carries both: the star count is written only when the listing is
// ordered by it.
//
// Cursors are opaque to clients but need no secrecy: they carry a timestamp,
// an id, and a count the holder could already see. Signing them would buy
// nothing; validating the shape is enough to keep a malformed one from
// reaching SQL.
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
	// Stars is how many stars that row had, and is set only on a listing
	// ranked by them.
	Stars *int
}

// Encode renders a position as the opaque string clients pass back.
func Encode(position Position) string {
	raw := fmt.Sprintf("%d:%s", position.UpdatedAt.UTC().UnixNano(), position.ID)
	if position.Stars != nil {
		raw = fmt.Sprintf("%s:%d", raw, *position.Stars)
	}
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
	parts := strings.Split(string(raw), ":")
	if len(parts) != 2 && len(parts) != 3 {
		return nil, ErrInvalidCursor
	}

	unixNano, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	parsedID, err := uuid.Parse(parts[1])
	if err != nil {
		return nil, ErrInvalidCursor
	}

	position := &Position{UpdatedAt: time.Unix(0, unixNano).UTC(), ID: parsedID}
	if len(parts) == 3 {
		stars, err := strconv.Atoi(parts[2])
		if err != nil || stars < 0 {
			return nil, ErrInvalidCursor
		}
		position.Stars = &stars
	}
	return position, nil
}
