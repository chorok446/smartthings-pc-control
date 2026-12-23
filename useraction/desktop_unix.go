//go:build linux || darwin

package useraction

// Linux is headless and macOS handles audio directly in its agent.
// The package still builds for the shared protocol types and preset rules.
// Only the audio handler stays registered,
// and it answers "unsupported"; the media, notify, preset and screen
// handlers are Windows files, so those actions answer "unsupported" too.

import "strings"

// openDefaultEndpoint has no Windows playback endpoint to open here; withAudio
// answers "unsupported" for it.
func openDefaultEndpoint() (audioEndpoint, error) {
	return nil, errNoPlaybackDevice
}

// withCOM just runs f: there is no COM apartment to set up.
func withCOM(f func() error) error { return f() }

// openCurrentSession has no Windows media session API here; the readers
// answer "unsupported" for it.
func openCurrentSession() (mediaSession, error) {
	return nil, errNoMediaSessionAPI
}

// windowsBase is the last element of a Windows path, as filepath.Base
// splits it on Windows: trailing backslashes dropped, then what follows
// the last one (or a drive's colon).
func windowsBase(p string) string {
	p = strings.TrimRight(p, `\`)
	if i := strings.LastIndexAny(p, `\:`); i >= 0 {
		p = p[i+1:]
	}
	if p == "" {
		return `\`
	}
	return p
}

// displayLanguageKorean is false: the Windows display language is the only
// one this name localisation follows.
func displayLanguageKorean() bool { return false }
