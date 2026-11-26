package helpers

import (
	"crypto/rand"
	"fmt"
)

// NewUUID returns a random (version 4) UUID, used to group the change-history rows
// of one save (change_id) and of one upload (batch_id).
//
// An id that cannot be generated must not silently become empty: change_id is
// NOT NULL, so panicking here fails the save rather than writing it unattributed.
func NewUUID() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}

	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}
