//go:build unix

package termcolors

import (
	"errors"
	"os"
	"time"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"
)

// Query writes the colour queries to the controlling terminal and collects
// the answers, waiting at most timeout.
//
// Waiting uses select(2) rather than read deadlines: macOS can't poll
// terminal devices, so deadlines on /dev/tty aren't supported there.
func Query(timeout time.Duration) (Colors, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return Colors{}, err
	}
	defer func() { _ = tty.Close() }()
	fd := int(tty.Fd())

	state, err := term.MakeRaw(uintptr(fd))
	if err != nil {
		return Colors{}, err
	}
	defer func() { _ = term.Restore(uintptr(fd), state) }()

	if _, err := unix.Write(fd, queries()); err != nil {
		return Colors{}, err
	}

	deadline := time.Now().Add(timeout)
	var reply []byte
	buf := make([]byte, 1024)
	for !complete(reply) {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break // use whatever arrived
		}
		var fds unix.FdSet
		fds.Set(fd)
		wait := unix.NsecToTimeval(remaining.Nanoseconds())
		n, err := unix.Select(fd+1, &fds, nil, nil, &wait)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil || n == 0 {
			break
		}
		// select said the terminal is readable, so this read won't block;
		// nothing is left pending to swallow the app's first keypresses.
		read, err := unix.Read(fd, buf)
		if read > 0 {
			reply = append(reply, buf[:read]...)
		}
		if err != nil && !errors.Is(err, unix.EINTR) && !errors.Is(err, unix.EAGAIN) {
			break
		}
	}
	return Parse(reply), nil
}
