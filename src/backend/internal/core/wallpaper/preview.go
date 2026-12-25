package wallpaper

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type wallpaperPreview struct {
	screen string
	id     string
}

func readWallpaperProject(dir string) (WallpaperProjectData, error) {
	var project WallpaperProjectData
	data, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		return project, err
	}
	err = json.Unmarshal(data, &project)
	return project, err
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
