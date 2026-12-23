//go:build linux || darwin

package config

// privateFilesOn is PrivateFilesOn on Unix: always. A 0600 file
// stays readable by the user who wrote it, so nobody locks themselves out.
func privateFilesOn() bool { return true }
