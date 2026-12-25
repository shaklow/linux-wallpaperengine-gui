package wallpaper

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func syncDenialWallpapers(wallpapers []wallpaperPreview) error {
	previews := make(map[string]string, len(wallpapers))
	for _, wallpaper := range wallpapers {
		if path := wallpaperPreviewPath(wallpaper.id); path != "" {
			previews[wallpaper.screen] = "file:" + path
		}
	}
	if len(previews) == 0 {
		return nil
	}

	stateHome := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(stateHome) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		stateHome = filepath.Join(home, ".local", "state")
	}
	dir := filepath.Join(stateHome, "denial")
	path := filepath.Join(dir, "wallpaper")

	// Denial reloads this state file when it sees an atomic rename. Merge only
	// the selected outputs so its own fallback and per-output settings survive.
	state := make(map[string]json.RawMessage)
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if value := string(bytes.TrimSpace(data)); value != "" {
		switch {
		case strings.HasPrefix(value, "{"):
			if err := json.Unmarshal(data, &state); err != nil {
				return fmt.Errorf("read Denial wallpaper state: %w", err)
			}
		case strings.HasPrefix(value, "file:") || strings.HasPrefix(value, "asset:"):
			state["all"], _ = json.Marshal(value)
		default:
			return fmt.Errorf("unrecognized Denial wallpaper state in %s", path)
		}
	}

	outputs := make(map[string]json.RawMessage)
	if raw, ok := state["outputs"]; ok {
		if err := json.Unmarshal(raw, &outputs); err != nil {
			return fmt.Errorf("read Denial wallpaper outputs: %w", err)
		}
		if outputs == nil {
			outputs = make(map[string]json.RawMessage)
		}
	}

	changed := false
	for output, preview := range previews {
		var current string
		if json.Unmarshal(outputs[output], &current) == nil && current == preview {
			continue
		}
		outputs[output], _ = json.Marshal(preview)
		changed = true
	}
	if !changed {
		return nil
	}
	state["outputs"], err = json.Marshal(outputs)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".wallpaper-*")
	if err != nil {
		return err
	}
	defer func() {
		_ = os.Remove(temp.Name())
	}()
	writeErr := json.NewEncoder(temp).Encode(state)
	closeErr := temp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), path)
}
