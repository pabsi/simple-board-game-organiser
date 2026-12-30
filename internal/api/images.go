package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/pabsi/simple-board-game-organiser/internal/db/sqlc"
	"github.com/pabsi/simple-board-game-organiser/internal/images"
)

// settingDownloadImages is the "Download pictures and serve them from here" switch: on unless stored "false".
const settingDownloadImages = "download_images"

// downloadImageTimeout bounds downloading one picture.
const downloadImageTimeout = 20 * time.Second

// downloadImage is replaced in tests, so they do not reach the internet.
// shortcut: a package-level test hook, as findImage.
var downloadImage = images.Download

// imageURL is the picture to show: the local copy when there is one, else the external URL.
func imageURL(image, file sql.NullString) *string {
	if file.Valid {
		u := "/images/" + file.String
		return &u
	}
	return stringPtr(image)
}

func (s *server) downloadImagesOn(ctx context.Context) (bool, error) {
	v, err := getSetting(ctx, s.q, settingDownloadImages)
	return v != "false", err
}

// extendWriteDeadline gives a request time to download pictures beyond the server's 15s WriteTimeout.
func extendWriteDeadline(w http.ResponseWriter, d time.Duration) {
	// Error ignored: without deadline support the server's WriteTimeout applies.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d))
}

// storeGameImage downloads g's picture and serves it from here from then on, when
// downloads are on and g has an external picture without a local copy. It reports
// whether a download was tried and failed: the game then keeps showing the external URL.
func (s *server) storeGameImage(ctx context.Context, g *sqlc.Game) (failed bool) {
	if !g.Image.Valid || g.ImageFile.Valid {
		return false
	}
	on, err := s.downloadImagesOn(ctx)
	if err != nil {
		slog.Warn("download game image: read settings", "err", err)
		return false
	}
	if !on {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, downloadImageTimeout)
	defer cancel()
	data, ext, err := downloadImage(ctx, g.Image.String)
	if err != nil {
		slog.Warn("download game image", "game_id", g.ID, "url", g.Image.String, "err", err)
		return true
	}

	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	name, err := s.images.Save(data, ext)
	if err != nil {
		slog.Error("download game image: save file", "game_id", g.ID, "err", err)
		return true
	}
	file := sql.NullString{String: name, Valid: true}
	n, err := s.q.SetGameImageFile(ctx, sqlc.SetGameImageFileParams{ImageFile: file, ID: g.ID, Image: g.Image})
	if err != nil || n == 0 { // n == 0: the picture changed or the game was deleted meanwhile
		if err != nil {
			slog.Error("download game image: save", "game_id", g.ID, "err", err)
		}
		s.removeIfUnusedLocked(ctx, name)
		return err != nil
	}
	g.ImageFile = file
	return false
}

// removeIfUnused deletes the stored picture name unless a game still uses it.
func (s *server) removeIfUnused(ctx context.Context, name sql.NullString) {
	if !name.Valid {
		return
	}
	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	s.removeIfUnusedLocked(ctx, name.String)
}

// removeIfUnusedLocked is removeIfUnused for callers holding imagesMu, which keeps a
// file from being deleted between another download saving it and recording it.
func (s *server) removeIfUnusedLocked(ctx context.Context, name string) {
	n, err := s.q.CountGamesWithImageFile(ctx, sql.NullString{String: name, Valid: true})
	if err == nil && n == 0 {
		err = s.images.Remove(name)
	}
	if err != nil {
		slog.Error("remove unused game image", "file", name, "err", err)
	}
}

// dropAllImageFiles forgets every local copy and deletes the files: the games show
// their external pictures again. Used when downloads are turned off.
func (s *server) dropAllImageFiles(ctx context.Context) error {
	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	if err := s.q.ClearAllGameImageFiles(ctx); err != nil {
		return err
	}
	names, err := s.images.Names()
	if err != nil {
		return err
	}
	for _, name := range names {
		s.removeIfUnusedLocked(ctx, name)
	}
	return nil
}

// forgetMissingImages drops local copies whose file is gone, e.g. after restoring a
// database without its pictures, so those games show their external picture again
// and can be downloaded anew.
func (s *server) forgetMissingImages(ctx context.Context) error {
	names, err := s.q.ListGameImageFiles(ctx)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !s.images.Exists(name.String) {
			slog.Warn("game image file missing; showing the external picture", "file", name.String)
			if err := s.q.ClearGameImageFile(ctx, name); err != nil {
				return err
			}
		}
	}
	return nil
}

// downloadGameImage stores a game's external picture locally: POST /api/games/{id}/download-image.
func (s *server) downloadGameImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	g, err := s.q.GetGame(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "game_not_found", "game not found")
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	on, err := s.downloadImagesOn(r.Context())
	switch {
	case err != nil:
		writeInternal(w, r, err)
		return
	case !on:
		writeError(w, http.StatusConflict, "image_download_disabled", "downloading pictures is turned off in the admin settings")
		return
	case !g.Image.Valid:
		writeError(w, http.StatusConflict, "game_has_no_image", "the game has no picture")
		return
	}
	extendWriteDeadline(w, downloadImageTimeout+5*time.Second)
	if s.storeGameImage(r.Context(), &g) {
		writeError(w, http.StatusBadGateway, "image_download_failed", "could not download the picture")
		return
	}
	writeJSON(w, http.StatusOK, map[string]*string{"image": imageURL(g.Image, g.ImageFile)})
}
