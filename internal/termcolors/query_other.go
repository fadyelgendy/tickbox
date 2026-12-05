//go:build !unix

package termcolors

import (
	"errors"
	"time"
)

// Query isn't supported on this platform; callers fall back to a built-in
// palette.
func Query(time.Duration) (Colors, error) {
	return Colors{}, errors.New("terminal colour queries are not supported on this platform")
}
