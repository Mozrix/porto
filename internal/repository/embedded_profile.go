package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/mozrix/portfolio/internal/domain"
)

// EmbeddedProfileRepository loads profile data from an embedded filesystem.
type EmbeddedProfileRepository struct {
	fsys fs.FS
	path string
}

// NewEmbeddedProfileRepository constructs a ProfileRepository backed by embed.FS.
func NewEmbeddedProfileRepository(fsys fs.FS, path string) *EmbeddedProfileRepository {
	return &EmbeddedProfileRepository{
		fsys: fsys,
		path: path,
	}
}

// GetProfile reads and unmarshals the embedded profile JSON document.
func (r *EmbeddedProfileRepository) GetProfile(ctx context.Context) (domain.Profile, error) {
	if err := ctx.Err(); err != nil {
		return domain.Profile{}, err
	}

	raw, err := fs.ReadFile(r.fsys, r.path)
	if err != nil {
		return domain.Profile{}, fmt.Errorf("read embedded profile %q: %w", r.path, err)
	}

	var profile domain.Profile
	if err := json.Unmarshal(raw, &profile); err != nil {
		return domain.Profile{}, fmt.Errorf("unmarshal embedded profile %q: %w", r.path, err)
	}

	return profile, nil
}
