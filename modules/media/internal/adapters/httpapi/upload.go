package httpapi

import (
	stderrors "errors"
	"io"
	"net/http"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/media/internal/application"
)

const (
	maxParts       = 8
	maxTextField   = 4 << 10
	uploadFilePart = "file"
)

type uploadForm struct {
	file       []byte
	filename   string
	alt        string
	title      string
	visibility string
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	identity, ok := h.identity(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	form, err := h.readUpload(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	asset, err := h.service.Upload(r.Context(), application.UploadInput{
		ActorID:      identity.UserID,
		OriginalName: form.filename,
		Visibility:   form.visibility,
		Alt:          form.alt,
		Title:        form.title,
		Data:         form.file,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(asset.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, http.StatusCreated, h.assetToResponse(asset))
}

func (h *Handler) readUpload(r *http.Request) (uploadForm, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		if stderrors.Is(err, http.ErrNotMultipart) {
			return uploadForm{}, apperrors.UnsupportedMediaType("Content-Type must be multipart/form-data")
		}
		return uploadForm{}, apperrors.InvalidRequest("Malformed multipart body").WithCause(err)
	}

	var form uploadForm
	seenFile := false
	parts := 0
	for {
		part, err := reader.NextPart()
		if stderrors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return uploadForm{}, multipartError(err)
		}
		parts++
		if parts > maxParts {
			_ = part.Close()
			return uploadForm{}, apperrors.Validation(apperrors.Detail{Field: "form", Code: "too_many_parts"})
		}

		name := part.FormName()
		switch name {
		case uploadFilePart:
			if seenFile {
				_ = part.Close()
				return uploadForm{}, apperrors.Validation(apperrors.Detail{Field: "file", Code: "duplicate"})
			}
			seenFile = true
			form.filename = part.FileName()

			data, err := io.ReadAll(io.LimitReader(part, h.maxUploadBytes+1))
			if err != nil {
				_ = part.Close()
				return uploadForm{}, multipartError(err)
			}
			if int64(len(data)) > h.maxUploadBytes {
				_ = part.Close()
				return uploadForm{}, apperrors.PayloadTooLarge("")
			}
			if len(data) == 0 {
				_ = part.Close()
				return uploadForm{}, apperrors.Validation(apperrors.Detail{Field: "file", Code: "required"})
			}
			form.file = data
		case "alt", "title", "visibility":
			value, tooLarge, err := readTextPart(part)
			if err != nil {
				_ = part.Close()
				return uploadForm{}, err
			}
			if tooLarge {
				_ = part.Close()
				return uploadForm{}, apperrors.Validation(apperrors.Detail{Field: name, Code: "max"})
			}
			switch name {
			case "alt":
				form.alt = value
			case "title":
				form.title = value
			case "visibility":
				form.visibility = value
			}
		default:
			_ = part.Close()
			field := strings.TrimSpace(name)
			if field == "" {
				field = "form"
			}
			return uploadForm{}, apperrors.Validation(apperrors.Detail{Field: field, Code: "unknown"})
		}
		_ = part.Close()
	}

	if !seenFile {
		return uploadForm{}, apperrors.Validation(apperrors.Detail{Field: "file", Code: "required"})
	}
	return form, nil
}

func readTextPart(part io.Reader) (string, bool, error) {
	data, err := io.ReadAll(io.LimitReader(part, maxTextField+1))
	if err != nil {
		return "", false, multipartError(err)
	}
	if len(data) > maxTextField {
		return "", true, nil
	}
	return strings.TrimSpace(string(data)), false, nil
}

func multipartError(err error) error {
	var maxBytes *http.MaxBytesError
	if stderrors.As(err, &maxBytes) {
		return apperrors.PayloadTooLarge("")
	}
	return apperrors.InvalidRequest("Malformed multipart body").WithCause(err)
}
