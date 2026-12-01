//go:build !windows && !darwin

package platform

import "context"

type unsupportedDesktop struct{}

func New() Desktop                                 { return unsupportedDesktop{} }
func (unsupportedDesktop) Start(func(Event)) error { return ErrUnsupported }
func (unsupportedDesktop) Close()                  {}
func (unsupportedDesktop) Capture(context.Context) (Snapshot, error) {
	return Snapshot{}, ErrUnsupported
}
func (unsupportedDesktop) IsOwnWindow(uintptr) bool      { return false }
func (unsupportedDesktop) InputStillActive(uintptr) bool { return false }
func (unsupportedDesktop) ButtonWindow(uintptr)          {}
func (unsupportedDesktop) WindowAt(Point) uintptr        { return 0 }
func (unsupportedDesktop) Cursor() Point                 { return Point{} }
func (unsupportedDesktop) Permission() bool              { return false }
