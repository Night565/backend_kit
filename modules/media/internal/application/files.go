package application

import (
	"context"
	stderrors "errors"
	"io"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
)

func (s *Service) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	blob, err := s.blobs.Open(ctx, key)
	if err != nil {
		if stderrors.Is(err, ports.ErrBlobNotFound) {
			return nil, apperrors.NotFound("Asset file not found")
		}
		return nil, apperrors.Internal(err)
	}
	return blob, nil
}
