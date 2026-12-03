package up

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/iyear/tdl/core/uploader"
)

// Set by the --as-video and --as-file flags (registered in cmd/up.go).
var (
	// AsVideo sends files as videos, even if tdl cannot read them itself.
	AsVideo bool
	// AsFile sends files as plain files, even if they are videos.
	AsFile bool
)

// forceMedia changes how a file is sent when --as-video or --as-file is used.
// Without those flags it returns the media unchanged, so Telegram and tdl
// behave exactly as before.
func forceMedia(media uploader.MediaInfo, path string) uploader.MediaInfo {
	switch {
	case AsFile:
		return media.AsFile()

	case AsVideo:
		if media.IsVideo() {
			return media // tdl could already read this video, nothing to do
		}

		// tdl could not read the file (for example AV1), so ask ffprobe
		duration, width, height, err := probeVideo(path)
		if err != nil {
			fmt.Printf("--as-video: could not read %s with ffprobe (%v): sending it the normal way\n",
				filepath.Base(path), err)
			return media
		}
		return media.AsVideo(duration, width, height)
	}

	return media
}

// probeVideo asks ffprobe for the length, width and height of a video.
func probeVideo(path string) (time.Duration, int, int, error) {
	out, err := exec.Command(
		"ffprobe", "-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height:format=duration",
		"-of", "json",
		path,
	).Output()
	if err != nil {
		return 0, 0, 0, err
	}

	var data struct {
		Streams []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &data); err != nil {
		return 0, 0, 0, err
	}
	if len(data.Streams) == 0 {
		return 0, 0, 0, fmt.Errorf("no video stream found")
	}

	seconds, err := strconv.ParseFloat(data.Format.Duration, 64)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("no duration found")
	}

	return time.Duration(seconds * float64(time.Second)),
		data.Streams[0].Width, data.Streams[0].Height, nil
}
