package out

import "fmt"

// NumericActiveToStatus converts a numeric active flag to a Status enum.
func NumericActiveToStatus(active uint32) (Status, error) {
	switch active {
	case 0:
		return Status_STATUS_INACTIVE, nil
	case 1:
		return Status_STATUS_ACTIVE, nil
	default:
		return 0, fmt.Errorf("invalid active value: %d (must be 0 or 1)", active)
	}
}
