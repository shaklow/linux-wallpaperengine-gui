package wallpaper

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"linux-wallpaperengine-gui/src/backend/internal/config"
	"linux-wallpaperengine-gui/src/backend/internal/platform/process"
)

func TestApplyWallpapersSyncsNoctaliaBeforeStartingEngine(t *testing.T) {
	root := t.TempDir()
	oldConfigPath, oldWorkshopPath, oldEnginePath := config.ConfigPath, config.WorkshopPath, config.WallpaperEnginePath
	config.ConfigPath = filepath.Join(root, "config.json")
	config.WorkshopPath = root
	config.WallpaperEnginePath = ""
	t.Cleanup(func() {
		config.ConfigPath, config.WorkshopPath, config.WallpaperEnginePath = oldConfigPath, oldWorkshopPath, oldEnginePath
	})
	t.Setenv("PATH", root)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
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
	enginePath := filepath.Join(root, "test-engine")
	writeFile(enginePath, `#!/bin/sh
[ "$1" != --whoareyou ] || exit 1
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
		if strings.Count(calls, "\n") >= 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	want := fmt.Sprintf("still DP-1 %s\nstill eDP-1 %s\nengine %s --screen-span DP-1,eDP-1 -f 60 --volume 100 --scaling default --clamp clamp --layer bottom\n",
		previewPath, previewPath, wallpaperDir)
	if calls != want {
		t.Fatalf("wallpaper commands:\n%s\nwant:\n%s", calls, want)
	}
}
