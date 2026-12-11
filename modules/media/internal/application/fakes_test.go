package application

import (
	"context"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

type fakeStore struct {
	repo *fakeAssetRepository
}

func (s *fakeStore) Assets() ports.AssetRepository { return s.repo }

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	return fn(ctx, s)
}

type fakeAssetRepository struct {
	assets      map[uuid.UUID]domain.Asset
	intents     map[string]time.Time
	inserted    []domain.Asset
	updated     []ports.MetadataUpdate
	deleted     []uuid.UUID
	softDeleted map[uuid.UUID]bool
	insertErr   error
	updateErr   error
	listFn      func(ports.ListFilter) ([]domain.Asset, error)
}

func newFakeStore() *fakeStore {
	return &fakeStore{repo: &fakeAssetRepository{
		assets:      make(map[uuid.UUID]domain.Asset),
		intents:     make(map[string]time.Time),
		softDeleted: make(map[uuid.UUID]bool),
	}}
}

func (r *fakeAssetRepository) Insert(_ context.Context, asset domain.Asset, variants []domain.Variant) error {
	if r.insertErr != nil {
		return r.insertErr
	}
	asset.Variants = variants
	r.assets[asset.ID] = asset
	r.inserted = append(r.inserted, asset)
	return nil
}

func (r *fakeAssetRepository) Get(_ context.Context, id uuid.UUID) (domain.Asset, error) {
	asset, ok := r.assets[id]
	if !ok || r.softDeleted[id] {
		return domain.Asset{}, ports.ErrNotFound
	}
	return asset, nil
}

func (r *fakeAssetRepository) List(_ context.Context, filter ports.ListFilter) ([]domain.Asset, error) {
	if r.listFn != nil {
		return r.listFn(filter)
	}
	result := make([]domain.Asset, 0, len(r.assets))
	for _, asset := range r.assets {
		result = append(result, asset)
	}
	return result, nil
}

func (r *fakeAssetRepository) UpdateMetadata(_ context.Context, id uuid.UUID, expectedVersion int64, update ports.MetadataUpdate, at time.Time) (domain.Asset, error) {
	if r.updateErr != nil {
		return domain.Asset{}, r.updateErr
	}
	asset, ok := r.assets[id]
	if !ok || r.softDeleted[id] {
		return domain.Asset{}, ports.ErrNotFound
	}
	if asset.Version != expectedVersion {
		return domain.Asset{}, ports.ErrConflict
	}
	asset.Alt = update.Alt
	asset.Title = update.Title
	asset.Visibility = update.Visibility
	asset.Version++
	asset.UpdatedAt = at
	r.assets[id] = asset
	r.updated = append(r.updated, update)
	return asset, nil
}

func (r *fakeAssetRepository) SoftDelete(_ context.Context, id uuid.UUID, _ time.Time) (bool, error) {
	if _, ok := r.assets[id]; !ok || r.softDeleted[id] {
		return false, nil
	}
	r.softDeleted[id] = true
	r.deleted = append(r.deleted, id)
	return true, nil
}

func (r *fakeAssetRepository) DeletedBefore(_ context.Context, _ time.Time, _ int) ([]domain.Asset, error) {
	result := make([]domain.Asset, 0)
	for id, asset := range r.assets {
		if r.softDeleted[id] {
			result = append(result, asset)
		}
	}
	return result, nil
}

func (r *fakeAssetRepository) HardDelete(_ context.Context, id uuid.UUID) error {
	delete(r.assets, id)
	delete(r.softDeleted, id)
	return nil
}

func (r *fakeAssetRepository) InsertIntents(_ context.Context, keys []string, at time.Time) error {
	for _, key := range keys {
		r.intents[key] = at
	}
	return nil
}

func (r *fakeAssetRepository) DeleteIntents(_ context.Context, keys []string) error {
	for _, key := range keys {
		delete(r.intents, key)
	}
	return nil
}

func (r *fakeAssetRepository) ExpiredIntents(_ context.Context, before time.Time, limit int) ([]string, error) {
	result := make([]string, 0, limit)
	for key, at := range r.intents {
		if at.Before(before) {
			result = append(result, key)
		}
	}
	return result, nil
}

type fakeBlobs struct {
	mu      sync.Mutex
	data    map[string][]byte
	deleted []string
	putErr  error
}

func newFakeBlobs() *fakeBlobs {
	return &fakeBlobs{data: make(map[string][]byte)}
}

func (b *fakeBlobs) Put(_ context.Context, key string, data []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.putErr != nil {
		return b.putErr
	}
	b.data[key] = append([]byte(nil), data...)
	return nil
}

func (b *fakeBlobs) Open(_ context.Context, key string) (io.ReadSeekCloser, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	data, ok := b.data[key]
	if !ok {
		return nil, ports.ErrBlobNotFound
	}
	return &readSeekCloser{Reader: strings.NewReader(string(data))}, nil
}

func (b *fakeBlobs) Delete(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.data, key)
	b.deleted = append(b.deleted, key)
	return nil
}

type readSeekCloser struct {
	*strings.Reader
}

func (r *readSeekCloser) Close() error { return nil }

type fakeProcessor struct {
	result ports.ProcessedImage
	err    error
}

func (p *fakeProcessor) Process(context.Context, []byte) (ports.ProcessedImage, error) {
	return p.result, p.err
}

type fakeAuditor struct {
	events []ports.AuditEvent
}

func (a *fakeAuditor) Record(_ context.Context, event ports.AuditEvent) {
	a.events = append(a.events, event)
}
