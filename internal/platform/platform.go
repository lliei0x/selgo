package platform

import (
	"context"
	"errors"
)

var (
	ErrNoSelection         = errors.New("未检测到选中文字")
	ErrUnsupported         = errors.New("当前应用未提供可读取的选区")
	ErrPermission          = errors.New("请先授予辅助功能权限，或在普通权限应用中重试")
	ErrTimeout             = errors.New("读取选区超时，请重试")
	ErrOwnWindow           = errors.New("请在其他应用中选择文字")
	ErrIncompleteSelection = errors.New("未能完整读取选中文字，请选择一段连续文字后重试")
)

type Point struct{ X, Y int }
type Rect struct{ X, Y, Width, Height int }

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.Width && p.Y < r.Y+r.Height
}

type Snapshot struct {
	Text      string
	Bounds    Rect
	Cursor    Point
	Source    uintptr
	ProcessID int
}

type EventKind uint8

const (
	PointerDown EventKind = iota
	PointerUp
	Scroll
	Key
	Escape
	Foreground
	SelectionChanged
)

type Event struct {
	Kind      EventKind
	Point     Point
	Window    uintptr
	ProcessID int
}

type Desktop interface {
	Start(func(Event)) error
	Close()
	Capture(context.Context) (Snapshot, error)
	IsOwnWindow(uintptr) bool

	InputStillActive(uintptr) bool
	ButtonWindow(uintptr)
	WindowAt(Point) uintptr
	Cursor() Point
	Permission() bool
}
