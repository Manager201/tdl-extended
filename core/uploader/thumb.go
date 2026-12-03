package uploader

import (
	"context"
	"io"

	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"
)

// attachThumb uploads the element's thumbnail (if it has one) and attaches it
// to the document.
//
// The thumbnail is read into memory and uploaded with a known size. Uploading
// it as a stream of unknown size made Telegram accept the upload but ignore
// the thumbnail. If anything goes wrong, the file is simply sent without one.
func attachThumb(
	ctx context.Context,
	client *tg.Client,
	elem Elem,
	doc *message.UploadedDocumentBuilder,
) *message.UploadedDocumentBuilder {
	thumb, ok := elem.Thumb()
	if !ok {
		return doc
	}

	data, err := io.ReadAll(thumb)
	if err != nil {
		return doc
	}

	thumbFile, err := uploader.NewUploader(client).FromBytes(ctx, "thumb.jpg", data)
	if err != nil {
		return doc
	}

	return doc.Thumb(thumbFile)
}
