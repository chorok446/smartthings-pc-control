//go:build linux || darwin

package wolscan

// Only the Windows scan looks up WoL settings via PowerShell.
func queryWoL() (output []byte, warning string) {
	return nil, "WoL status unavailable on this OS"
}
