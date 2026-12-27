package mount

import "fmt"

// BlockDevice describes a raw block device reported by Linux in /sys/block.
type BlockDevice struct {
	Path  string `json:"path"`
	Size  string `json:"size"`
	Model string `json:"model,omitempty"`
}

// FormatSizeBytes formats a byte count into a short human-readable string.
func FormatSizeBytes(b uint64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
		tb = 1024 * gb
	)
	switch {
	case b >= tb:
		return fmt.Sprintf("%.1f TB", float64(b)/float64(tb))
	case b >= gb:
		return fmt.Sprintf("%.1f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.0f MB", float64(b)/float64(mb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
