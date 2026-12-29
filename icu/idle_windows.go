//go:build windows

package icu

// ReleaseIdle releases the shared Windows WGC D3D11 device and clears WGC failure cooldowns.
func ReleaseIdle() {
	releaseSharedWGCDevice()
	globalWGCBackoff.Reset()
}
