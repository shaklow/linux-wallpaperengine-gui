package wallpaper

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"linux-wallpaperengine-gui/src/backend/internal/config"
	"linux-wallpaperengine-gui/src/backend/internal/platform/process"
)

func TestApplyWallpapersSyncsColorsBeforeStartingEngine(t *testing.T) {
	for _, desktop := range []string{"Noctalia", "Denial"} {
		t.Run(desktop, func(t *testing.T) {
			testWallpaperColorSync(t, desktop)
		})
	}
}

func testWallpaperColorSync(t *testing.T, desktop string) {
	t.Helper()
	root := t.TempDir()
	oldConfigPath, oldWorkshopPath, oldEnginePath, oldExtraPaths := config.ConfigPath, config.WorkshopPath, config.WallpaperEnginePath, config.ExtraWallpaperPaths
	config.ConfigPath = filepath.Join(root, "config.json")
	config.WorkshopPath = root
	config.WallpaperEnginePath = ""
	config.ExtraWallpaperPaths = nil
	t.Cleanup(func() {
		config.ConfigPath, config.WorkshopPath, config.WallpaperEnginePath, config.ExtraWallpaperPaths = oldConfigPath, oldWorkshopPath, oldEnginePath, oldExtraPaths
	})
	t.Setenv("PATH", root)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("XDG_CURRENT_DESKTOP", desktop)
	t.Setenv("XDG_STATE_HOME", root)
	t.Setenv("TEST_DENIAL_STATE", "")
	logPath := filepath.Join(root, "calls")
	t.Setenv("TEST_CALL_LOG", logPath)

	writeFile := func(path, contents string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), mode); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(root, "wayland-info"), `#!/bin/sh
printf "%s\n" "interface: 'wl_output', version: 4, name: 5" "  name: DP-1" \
  "interface: 'wl_seat', version: 9, name: 6" "  name: seat0" \
  "interface: 'wl_output', version: 4, name: 7" "  name: eDP-1"
`, 0755)
	writeFile(filepath.Join(root, "noctalia"), `#!/bin/sh
[ "$1" = msg ] || exit 1
case "$2" in
  wallpaper-get) printf '%s\n' /old.jpg ;;
  wallpaper-set) [ "$#" -eq 4 ] || exit 1
    printf 'still %s %s\n' "$3" "$4" >> "$TEST_CALL_LOG"
    printf 'ok\n' ;;
  *) exit 1 ;;
esac
`, 0755)
	if desktop == "Denial" {
		dir := filepath.Join(root, "denial")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		state := filepath.Join(dir, "wallpaper")
		writeFile(state, `{"all":"asset:default.png","outputs":{"HDMI-A-1":"file:/other.jpg","DP-1":"file:/old.jpg"},"outputZooms":{"DP-1":1.5}}`, 0600)
		t.Setenv("TEST_DENIAL_STATE", state)
	}
	enginePath := filepath.Join(root, "test-engine")
	writeFile(enginePath, `#!/bin/sh
[ "$1" != --version ] || exit 1
if [ -n "$TEST_DENIAL_STATE" ]; then
  IFS= read -r state < "$TEST_DENIAL_STATE"
  printf 'state %s\n' "$state" >> "$TEST_CALL_LOG"
fi
printf 'engine %s\n' "$*" >> "$TEST_CALL_LOG"
`, 0755)

	id := "123"
	wallpaperDir := filepath.Join(root, id)
	if err := os.Mkdir(wallpaperDir, 0755); err != nil {
		t.Fatal(err)
	}
	preview := "壁纸's preview.jpg"
	previewPath := filepath.Join(wallpaperDir, preview)
	writeFile(filepath.Join(wallpaperDir, "project.json"), fmt.Sprintf(`{"preview": %q}`, preview), 0644)
	writeFile(previewPath, "preview", 0644)

	appConfig := config.NewDefaultConfig()
	appConfig.WorkshopDir = root
	appConfig.SteamPaths = []string{t.TempDir()}
	appConfig.SpanMode = true
	appConfig.GlobalWallpaper = &id
	appConfig.SyncNoctaliaColors = true
	appConfig.Layer = "background"
	appConfig.CustomExecutableLocation = enginePath
	if err := config.WriteConfig(appConfig); err != nil {
		t.Fatal(err)
	}
	if err := NewService(process.NewManager()).ApplyWallpapers(); err != nil {
		t.Fatal(err)
	}

	var calls string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(logPath)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		calls = string(data)
		if strings.Contains(calls, "\nengine ") && strings.HasSuffix(calls, "\n") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	engineCall := fmt.Sprintf("engine %s --screen-span DP-1,eDP-1 -f 60 --volume 100 --scaling default --clamp clamp --layer ", wallpaperDir)
	if desktop == "Noctalia" {
		want := fmt.Sprintf("still DP-1 %s\nstill eDP-1 %s\n", previewPath, previewPath) + engineCall + "bottom\n"
		if calls != want {
			t.Fatalf("wallpaper commands:\n%s\nwant:\n%s", calls, want)
		}
		return
	}

	state, engine, found := strings.Cut(calls, "\n")
	if !found || !strings.HasPrefix(state, "state ") || engine != engineCall+"background\n" {
		t.Fatalf("expected Denial state followed by the engine command, got:\n%s", calls)
	}
	var assignment struct {
		All         string
		Outputs     map[string]string
		OutputZooms map[string]float64
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(state, "state ")), &assignment); err != nil {
		t.Fatal(err)
	}
	if assignment.All != "asset:default.png" || assignment.OutputZooms["DP-1"] != 1.5 ||
		assignment.Outputs["DP-1"] != "file:"+previewPath || assignment.Outputs["eDP-1"] != "file:"+previewPath ||
		assignment.Outputs["HDMI-A-1"] != "file:/other.jpg" {
		t.Fatalf("Denial wallpaper state at engine launch: %s", state)
	}

	statePath := os.Getenv("TEST_DENIAL_STATE")
	before, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	previewUpdate := []wallpaperPreview{{screen: "DP-1", id: id}}
	if err := syncDenialWallpapers(previewUpdate); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("re-applying the same preview replaced Denial's wallpaper state")
	}

	const invalidState = `{"outputs":`
	writeFile(statePath, invalidState, 0600)
	if err := syncDenialWallpapers(previewUpdate); err == nil {
		t.Fatal("expected an error for malformed Denial wallpaper state")
	}
	if data, err := os.ReadFile(statePath); err != nil || string(data) != invalidState {
		t.Fatalf("malformed state changed: %q, %v", data, err)
	}
}
