package catalog

// WorkloadID is deterministic and intentionally hot-key skewed: 80% hot, 20% spread.
// Use identical ordered IDs for every mode. No artificial latency is injected.
func WorkloadID(i int) int {
	if i%5 != 4 {
		return 95000 + (i*17)%HotKeys
	}
	return 1 + (i*7919)%Rows
}
