//go:build windows

package platform

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func selectionCOMStub(t *testing.T, methods map[int]uintptr) uintptr {
	t.Helper()
	table := new([24]uintptr)
	for index, method := range methods {
		table[index] = method
	}
	table[2] = syscall.NewCallback(func(uintptr) uintptr { return 1 })
	object := new([1]uintptr)
	object[0] = uintptr(unsafe.Pointer(table))
	var pin runtime.Pinner
	pin.Pin(table)
	pin.Pin(object)
	t.Cleanup(pin.Unpin)
	return uintptr(unsafe.Pointer(object))
}

func selectionElementStub(t *testing.T, pid int32, reads *int, readablePID bool) uintptr {
	return selectionCOMStub(t, map[int]uintptr{
		20: syscall.NewCallback(func(_, out uintptr) uintptr {
			if !readablePID {
				return 0x80004005
			}
			*(*int32)(nativePointer(out)) = pid
			return 0
		}),
		16: syscall.NewCallback(func(_, _, _ uintptr) uintptr { *reads++; return 0x80004002 }),
	})
}

func TestSelectionCandidatesExcludeOwnAndUnknownSources(t *testing.T) {
	for _, test := range []struct {
		pid      int32
		readable bool
		want     int
	}{
		{int32(os.Getpid()), true, 0}, {int32(os.Getpid() + 1), true, 1}, {0, false, 0}, {0, true, 0},
	} {
		reads := 0
		element := selectionElementStub(t, test.pid, &reads, test.readable)
		var text string
		var bounds Rect
		best := error(ErrUnsupported)
		probeSelection(element, &text, &bounds, &best)
		if reads != test.want {
			t.Fatal("unexpected access to candidate text", test.pid, reads, test.want)
		}
	}
}

func TestSelectionParentAndDescendantsApplySourceFilter(t *testing.T) {
	ownReads, externalReads := 0, 0
	own := selectionElementStub(t, int32(os.Getpid()), &ownReads, true)
	external := selectionElementStub(t, int32(os.Getpid()+1), &externalReads, true)
	walker := selectionCOMStub(t, map[int]uintptr{3: syscall.NewCallback(func(_, current, out uintptr) uintptr {
		if current == external {
			*(*uintptr)(nativePointer(out)) = own
		} else {
			*(*uintptr)(nativePointer(out)) = 0
		}
		return 0
	})})
	var text string
	var bounds Rect
	best := error(ErrUnsupported)
	probeParents(walker, external, &text, &bounds, &best)
	if ownReads != 0 {
		t.Fatal("parent fallback read own text")
	}
	condition := selectionCOMStub(t, nil)
	elements := selectionCOMStub(t, map[int]uintptr{
		3: syscall.NewCallback(func(_, out uintptr) uintptr { *(*int32)(nativePointer(out)) = 2; return 0 }),
		4: syscall.NewCallback(func(_, index, out uintptr) uintptr {
			value := own
			if index == 1 {
				value = external
			}
			*(*uintptr)(nativePointer(out)) = value
			return 0
		}),
	})
	automation := selectionCOMStub(t, map[int]uintptr{23: syscall.NewCallback(func(_, _, _, out uintptr) uintptr {
		*(*uintptr)(nativePointer(out)) = condition
		return 0
	})})
	root := selectionCOMStub(t, map[int]uintptr{6: syscall.NewCallback(func(_, _, _, out uintptr) uintptr {
		*(*uintptr)(nativePointer(out)) = elements
		return 0
	})})
	probeTextPatternDescendants(automation, root, &text, &bounds, &best)
	if ownReads != 0 || externalReads != 1 {
		t.Fatal("descendant fallback ignored source filter or skipped external candidate", ownReads, externalReads)
	}
}

func TestSelectionSourceAccessDeniedKeepsPermissionRecovery(t *testing.T) {
	reads := 0
	element := selectionCOMStub(t, map[int]uintptr{
		20: syscall.NewCallback(func(_, _ uintptr) uintptr { return 0x80070005 }),
		16: syscall.NewCallback(func(_, _, _ uintptr) uintptr { reads++; return 0x80004002 }),
	})
	var text string
	var bounds Rect
	best := error(ErrUnsupported)
	probeSelection(element, &text, &bounds, &best)
	if reads != 0 || best != ErrPermission {
		t.Fatal("denied source lost permission guidance or was read", reads, best)
	}
}
