package application

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

type UploadInput struct {
	ActorID      uuid.UUID
	OriginalName string
	Visibility   string
	Alt          string
	Title        string
	Data         []byte
}

func (s *Service) Upload(ctx context.Context, in UploadInput) (domain.Asset, error) {
	if in.ActorID == uuid.Nil {
		return domain.Asset{}, apperrors.Unauthorized("Authentication required")
	}
	if len(in.Data) == 0 {
		return domain.Asset{}, apperrors.Validation(apperrors.Detail{Field: "file", Code: "required"})
	}
	if int64(len(in.Data)) > s.maxUploadBytes {
		return domain.Asset{}, apperrors.PayloadTooLarge("")
	}

	visibility, err := domain.ParseVisibility(in.Visibility)
	if err != nil {
		return domain.Asset{}, visibilityValidation(err)
	}
	alt, err := domain.NormalizeAlt(in.Alt)
	if err != nil {
		return domain.Asset{}, textValidation("alt", err)
	}
	title, err := domain.NormalizeTitle(in.Title)
	if err != nil {
		return domain.Asset{}, textValidation("title", err)
	}
	name := domain.SanitizeFilename(in.OriginalName)
	if name == "" {
		name = "image"
	}

	release, err := s.acquire(ctx)
	if err != nil {
		return domain.Asset{}, apperrors.RequestTimeout("")
	}
	processed, err := s.processor.Process(ctx, in.Data)
	release()
	if err != nil {
		return domain.Asset{}, mapProcessorError(err)
	}

	assetID, err := uuid.NewV7()
	if err != nil {
		return domain.Asset{}, apperrors.Internal(err)
	}
	now := s.clock.Now()

	outputs := make([]ports.ImageOutput, 0, len(processed.Variants))
	outputs = append(outputs, processed.Original)
	for _, variant := range processed.Variants {
		if variant.Name == domain.VariantOriginal {
			continue
		}
		outputs = append(outputs, variant)
	}

	keys := make([]string, 0, len(outputs))
	for _, output := range outputs {
		keys = append(keys, storageKey(assetID, output.Name, output.MIME))
	}

	if err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		return store.Assets().InsertIntents(ctx, keys, now)
	}); err != nil {
		return domain.Asset{}, apperrors.Internal(err)
	}

	written := make([]string, 0, len(keys))
	for index, output := range outputs {
		if err := s.blobs.Put(ctx, keys[index], output.Data); err != nil {
			s.removeBlobs(context.WithoutCancel(ctx), written)
			s.removeIntents(context.WithoutCancel(ctx), keys)
			return domain.Asset{}, apperrors.Internal(err)
		}
		written = append(written, keys[index])
	}

	original := processed.Original
	asset := domain.Asset{
		ID:           assetID,
		OwnerID:      in.ActorID,
		Visibility:   visibility,
		MIME:         original.MIME,
		SizeBytes:    int64(len(original.Data)),
		Width:        original.Width,
		Height:       original.Height,
		Checksum:     checksum(original.Data),
		OriginalName: name,
		Alt:          alt,
		Title:        title,
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	variants := make([]domain.Variant, 0, len(outputs))
	for index, output := range outputs {
		variants = append(variants, domain.Variant{
			AssetID:    assetID,
			Name:       output.Name,
			MIME:       output.MIME,
			SizeBytes:  int64(len(output.Data)),
			Width:      output.Width,
			Height:     output.Height,
			Checksum:   checksum(output.Data),
			StorageKey: keys[index],
			CreatedAt:  now,
		})
	}
	asset.Variants = variants

	if err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		if err := store.Assets().Insert(ctx, asset, variants); err != nil {
			return err
		}
		return store.Assets().DeleteIntents(ctx, keys)
	}); err != nil {
		s.removeBlobs(context.WithoutCancel(ctx), written)
		s.removeIntents(context.WithoutCancel(ctx), keys)
		return domain.Asset{}, apperrors.Internal(err)
	}

	s.auditor.Record(ctx, ports.AuditEvent{
		Action:     ports.ActionAssetUploaded,
		Outcome:    ports.AuditOutcomeSuccess,
		ActorID:    in.ActorID,
		AssetID:    assetID,
		Version:    asset.Version,
		Visibility: asset.Visibility.String(),
	})

	return asset, nil
}

func (s *Service) removeBlobs(ctx context.Context, keys []string) {
	for _, key := range keys {
		if err := s.blobs.Delete(ctx, key); err != nil {
			s.logger(ctx).Warn("media: remove blob after failed upload", "error", err)
		}
	}
}

func (s *Service) removeIntents(ctx context.Context, keys []string) {
	if len(keys) == 0 {
		return
	}
	if err := s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		return store.Assets().DeleteIntents(ctx, keys)
	}); err != nil {
		s.logger(ctx).Warn("media: remove blob intents after failed upload", "error", err)
	}
}

func storageKey(assetID uuid.UUID, name, mime string) string {
	value := assetID.String()
	return fmt.Sprintf("assets/%s/%s/%s.%s", value[:2], value, name, extensionForMIME(mime))
}

func extensionForMIME(mime string) string {
	switch mime {
	case "image/png":
		return "png"
	default:
		return "jpg"
	}
}

func checksum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return append([]byte(nil), sum[:]...)
}
