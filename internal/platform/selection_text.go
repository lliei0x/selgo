package platform

import "strings"

func readCFText(length int64, read func([]byte) (converted, used int64)) (string, error) {
	if length < 0 {
		return "", ErrIncompleteSelection
	}
	if length > 16384 {
		return strings.Repeat("x", 3001), nil
	}
	if length == 0 {
		return "", nil
	}
	buffer := make([]byte, length*4)
	converted, used := read(buffer)
	if converted != length || used <= 0 || used > int64(len(buffer)) {
		return "", ErrIncompleteSelection
	}
	return string(buffer[:used]), nil
}
