package wallpaper

import (
	"os"
	"path/filepath"
)

type wallpaperPreview struct {
	screen string
	id     string
}

func wallpaperPreviewPath(id string) string {
	dir := ResolveWallpaperDir(id)
	project, err := readWallpaperProject(dir)
	if err != nil {
		return ""
	}
	preview := project.Preview
	if preview == "" {
		preview = "preview.jpg"
	}
	path, err := filepath.Abs(filepath.Join(dir, preview))
	if err != nil {
		return ""
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path
	}
	return ""
}
