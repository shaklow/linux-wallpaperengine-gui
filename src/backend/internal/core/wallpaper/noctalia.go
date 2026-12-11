package wallpaper

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"linux-wallpaperengine-gui/src/backend/internal/logger"
)

// Sync the stills before launching or handing off the live wallpapers.
func syncNoctaliaWallpapers(wallpapers []wallpaperPreview) {
	if len(wallpapers) == 0 {
		return
	}
	noctalia, err := exec.LookPath("noctalia")
	if err != nil {
		logger.Printf("Noctalia color sync skipped: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, wallpaper := range wallpapers {
		preview := wallpaperPreviewPath(wallpaper.id)
		if preview == "" {
			continue
		}
		current, err := exec.CommandContext(ctx, noctalia, "msg", "wallpaper-get", wallpaper.screen).Output()
		if err == nil && strings.TrimSpace(string(current)) == preview {
			continue
		}

		result, err := exec.CommandContext(ctx, noctalia, "msg", "wallpaper-set", wallpaper.screen, preview).CombinedOutput()
		if err != nil || strings.TrimSpace(string(result)) != "ok" {
			logger.Printf("Noctalia wallpaper-set failed for %s: %v %s", wallpaper.screen, err, strings.TrimSpace(string(result)))
		}
		if ctx.Err() != nil {
			return
		}
	}
}
