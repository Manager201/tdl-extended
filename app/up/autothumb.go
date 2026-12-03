package up

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/iyear/tdl/core/uploader"
	"github.com/iyear/tdl/pkg/consts"
)

// Set by the --thumb and --thumb-at flags (registered in cmd/up.go).
var (
	// ThumbImage is a JPG/PNG used as the thumbnail for every video.
	ThumbImage string
	// ThumbAt is the time of the video frame to use: 90, 01:30 or 00:01:30.
	ThumbAt string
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

// Images bigger than this (on the long side) are scaled down a little.
// Smaller images are left as they are.
const maxImageSide = 1280

// parseTimestamp reads "90", "01:30" or "00:01:30" and returns seconds.
func parseTimestamp(text string) (float64, error) {
	parts := strings.Split(strings.TrimSpace(text), ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("bad time %q (use seconds, mm:ss or hh:mm:ss)", text)
	}

	total := 0.0
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v < 0 {
			return 0, fmt.Errorf("bad time %q (use seconds, mm:ss or hh:mm:ss)", text)
		}
		total = total*60 + v
	}
	return total, nil
}

// prepareImage converts any image (JPG, PNG, ...) to a JPEG in dir.
// Only images bigger than maxImageSide are scaled down; the rest is untouched.
func prepareImage(src, dir string) (string, error) {
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("file not found")
	}

	out := filepath.Join(dir, "custom.jpg")
	scale := fmt.Sprintf(
		"scale=w='min(%d,iw)':h='min(%d,ih)':force_original_aspect_ratio=decrease",
		maxImageSide, maxImageSide,
	)

	cmd := exec.Command(
		"ffmpeg", "-y",
		"-i", src,
		"-frames:v", "1",
		"-vf", scale,
		"-q:v", "3",
		out,
	)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ffmpeg could not read it as an image")
	}
	return out, nil
}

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

	// --thumb: your own image, used for every video (optional)
	customImage := ""
	if imagePath := strings.Trim(strings.TrimSpace(ThumbImage), `"`); imagePath != "" {
		if img, err := prepareImage(imagePath, dir); err != nil {
			fmt.Printf("--thumb %q could not be used (%v): making frames from the videos instead\n",
				imagePath, err)
		} else {
			customImage = img
			if strings.TrimSpace(ThumbAt) != "" {
				fmt.Println("--thumb and --thumb-at were both given: using the image, ignoring --thumb-at")
			}
		}
	}

	// --thumb-at: a fixed time for the video frame (optional)
	fixedAt := -1.0
	if text := strings.TrimSpace(ThumbAt); text != "" && customImage == "" {
		if sec, err := parseTimestamp(text); err != nil {
			fmt.Printf("--thumb-at ignored: %v\n", err)
		} else {
			fixedAt = sec
		}
	}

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

		// your own image (--thumb) is used for every video
		if customImage != "" {
			f.Thumb = customImage
			continue
		}

		// pick the frame: your time (--thumb-at), otherwise 90s in,
		// or the middle of a shorter video
		at := 1.0
		if dur, err := videoDuration(f.File); err == nil && dur > 0 {
			at = dur / 2
			if at > maxThumbSecond {
				at = maxThumbSecond
			}
			if fixedAt >= 0 && fixedAt < dur {
				at = fixedAt
			}
		} else if fixedAt >= 0 {
			at = fixedAt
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
//
// When everything has finished (after the progress bars are gone), the
// returned function also prints one plain line for every file that was sent:
//
//	Uploaded: chat_id=-1001234567890 message_id=456 topic_id=113
func autoThumbs(files []*File) func() {
	dir, err := os.MkdirTemp("", "tdl-thumbs-")
	if err == nil {
		makeThumbs(files, dir)
	}

	return func() {
		for _, s := range uploader.TakeSent() {
			fmt.Printf("Uploaded: chat_id=%d message_id=%d topic_id=%d\n",
				s.ChatID, s.MessageID, s.TopicID)
		}
		if err == nil {
			_ = os.RemoveAll(dir)
		}
	}
}
