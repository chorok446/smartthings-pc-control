//go:build linux || darwin

package secret

import "errors"

// Linux stores the Telegram token in an owner-only config.json. The Mac
// client has no Telegram configuration. The GUI keeps the hub secret in
// Keychain and passes it directly to the helper over a pipe.

// Protect returns plain unchanged on Unix: the file's mode protects it.
func Protect(plain string) (string, error) {
	return plain, nil
}

// Unprotect returns a plaintext value unchanged. A "dpapi:" value comes
// from a Windows config.json and cannot be decrypted here; the error never
// contains the stored value.
func Unprotect(stored string) (string, error) {
	if !IsProtected(stored) {
		return stored, nil
	}
	return "", errors.New("secret: a DPAPI value cannot be decrypted on this platform")
}
