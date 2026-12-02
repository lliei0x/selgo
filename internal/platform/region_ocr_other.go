//go:build !windows

package platform

func NewRegionOCR() RegionOCR { return nil }
