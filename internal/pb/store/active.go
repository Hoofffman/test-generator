package store

import "fmt"

// IsActive converts a numeric active flag to a boolean.
func IsActive(value uint32) (bool, error) {
	switch value {
	case 0:
		return false, nil
	case 1:
		return true, nil
	default:
		return false, fmt.Errorf("invalid active value: %d (must be 0 or 1)", value)
	}
}
