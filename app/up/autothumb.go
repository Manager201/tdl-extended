package up

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/iyear/tdl/pkg/consts"
)

// Only these file types get an automatic thumbnail.
var thumbVideoExts = map[string]struct{}{
	".mp4":  {},
	".mkv":  {},
	".mov":  {},
	".webm": {},
}

// maxThumbSecond is where the thumbnail frame is taken (1.5 minutes).
// Shorter videos use their middle instead.
const maxThumbSecond = 90

// videoDuration asks ffprobe for the video length in seconds.
func videoDuration(path string) (float64, error) {
	out, err := exec.Command(
		"ffprobe", "-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// makeThumbs creates a thumbnail with ffmpeg for every video that does not
// already have a manual .thumb file. Thumbnails are written into dir (a temp
// folder), and f.Thumb is set so the normal upload code picks them up.
// If anything fails, that video is simply uploaded without a thumbnail.
func makeThumbs(files []*File, dir string) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		fmt.Println("ffmpeg not found: uploading without automatic thumbnails")
		return
	}

	fmt.Println("Making thumbnails...")

	for i, f := range files {
		// a manual .thumb file next to the video always wins
		if f.Thumb != "" {
			continue
		}
		// check for it ourselves too, so walk.go does not need to be touched
		manual := strings.TrimSuffix(f.File, filepath.Ext(f.File)) + consts.UploadThumbExt
		if _, err := os.Stat(manual); err == nil {
			f.Thumb = manual
			continue
		}
		if _, ok := thumbVideoExts[strings.ToLower(filepath.Ext(f.File))]; !ok {
			continue
		}

		// pick the frame: 90s in, or the middle of a shorter video
		at := 1.0
		if dur, err := videoDuration(f.File); err == nil && dur > 0 {
			at = dur / 2
			if at > maxThumbSecond {
				at = maxThumbSecond
			}
		}

		out := filepath.Join(dir, fmt.Sprintf("%d.jpg", i))

		cmd := exec.Command(
			"ffmpeg", "-y",
			"-ss", strconv.FormatFloat(at, 'f', 2, 64),
			"-i", f.File,
			"-frames:v", "1",
			"-vf", "scale=768:768:force_original_aspect_ratio=decrease",
			"-q:v", "3",
			out,
		)
		if err := cmd.Run(); err != nil {
			fmt.Printf("thumbnail failed for %s: %v\n", filepath.Base(f.File), err)
			continue
		}

		f.Thumb = out
	}
}

// autoThumbs makes the thumbnails right away and returns a function that
// deletes them again. It is meant to be used as a single line in up.go:
//
//	defer autoThumbs(files)()
func autoThumbs(files []*File) func() {
	dir, err := os.MkdirTemp("", "tdl-thumbs-")
	if err != nil {
		return func() {}
	}
	makeThumbs(files, dir)
	return func() { _ = os.RemoveAll(dir) }
}
