package display

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"linux-wallpaperengine-gui/src/backend/internal/config"
)

func IsWaylandSession() bool {
	return strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != ""
}

func GetScreens() ([]string, error) {
	preferWayland := false
	if IsWaylandSession() {
		appConfig, err := config.ReadConfig()
		preferWayland = err == nil && appConfig.SyncNoctaliaColors
	}
	screens, _, err := GetScreensWithSource(preferWayland)
	return screens, err
}

// GetScreensWithSource reports whether the names came from native Wayland outputs.
func GetScreensWithSource(preferWayland bool) ([]string, bool, error) {
	if preferWayland && IsWaylandSession() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "wayland-info").Output(); err == nil {
			if screens := waylandOutputNames(string(out)); len(screens) > 0 {
				return screens, true, nil
			}
		}
	}

	out, err := exec.Command("xrandr", "--query").Output()
	if err != nil {
		return nil, false, err
	}

	lines := strings.Split(string(out), "\n")
	var screens []string
	for _, line := range lines {
		if strings.Contains(line, " connected") {
			parts := strings.Split(line, " ")
			if len(parts) > 0 {
				screens = append(screens, parts[0])
			}
		}
	}

	return screens, false, nil
}

func waylandOutputNames(info string) []string {
	var names []string
	var output bool
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "interface:") {
			output = strings.HasPrefix(line, "interface: 'wl_output'")
		}
		if output {
			if name, ok := strings.CutPrefix(strings.TrimSpace(line), "name:"); ok {
				if name = strings.TrimSpace(name); name != "" {
					names = append(names, name)
				}
				output = false
			}
		}
	}
	return names
}

func StartWatcher(callback func()) {
	go func() {
		lastScreens, _ := GetScreens()
		for {
			time.Sleep(2 * time.Second)
			currentScreens, err := GetScreens()
			if err != nil {
				continue
			}

			if !equal(lastScreens, currentScreens) {
				lastScreens = currentScreens
				callback()
			}
		}
	}()
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
