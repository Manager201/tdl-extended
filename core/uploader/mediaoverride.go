package uploader

import (
	"strings"
	"time"
)

// This file only adds small helpers next to MediaInfo (see media.go), so the
// code that decides how a file is sent can be overridden from outside.

// IsVideo reports whether the file will be sent as a video.
func (m MediaInfo) IsVideo() bool {
	return m.kind == mediaVideo
}

// mediaForceFile is a document that Telegram must not turn into a video.
const mediaForceFile mediaKind = 100

// AsFile returns a copy that will be sent as a plain file (document).
func (m MediaInfo) AsFile() MediaInfo {
	m.kind = mediaForceFile
	m.duration, m.width, m.height = 0, 0, 0
	return m
}

// AsVideo returns a copy that will be sent as a video with the given details.
func (m MediaInfo) AsVideo(duration time.Duration, width, height int) MediaInfo {
	m.kind = mediaVideo
	m.duration, m.width, m.height = duration, width, height
	if !strings.HasPrefix(m.mime, "video/") {
		m.mime = "video/mp4"
	}
	return m
}
