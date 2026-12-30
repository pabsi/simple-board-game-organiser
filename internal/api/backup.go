package api

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pabsi/simple-board-game-organiser/internal/db"
	"github.com/pabsi/simple-board-game-organiser/internal/images"
)

const (
	// maxBackupBytes caps both an uploaded backup and its unpacked contents.
	maxBackupBytes = 100 << 20
	backupTimeout  = 5 * time.Minute
	backupDBName   = "database.sqlite"
	backupImages   = "images/"
)

// dataDir holds the database and the pictures; temporary files go there too, so
// they stay on the same disk (the container's /tmp may be small or missing).
func (s *server) dataDir() string { return filepath.Dir(s.images.Dir) }

// exportBackup streams the database and every picture as a .tar.gz: GET /api/admin/backup.
func (s *server) exportBackup(w http.ResponseWriter, r *http.Request) {
	extendWriteDeadline(w, backupTimeout)
	tmp, err := os.CreateTemp(s.dataDir(), ".backup-*.sqlite")
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	if err := db.Backup(r.Context(), s.db, tmp.Name()); err != nil { // VACUUM INTO accepts an empty file
		writeInternal(w, r, err)
		return
	}
	names, err := s.images.Names()
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="board-games-%s.tar.gz"`, time.Now().Format("2006-01-02")))
	w.Header().Set("Cache-Control", "no-store")
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	err = addFile(tw, backupDBName, tmp.Name())
	for _, name := range names {
		if err != nil {
			break
		}
		err = addFile(tw, backupImages+name, filepath.Join(s.images.Dir, name))
		if errors.Is(err, os.ErrNotExist) { // deleted since listed: no game uses it any more
			err = nil
		}
	}
	if err == nil {
		err = tw.Close()
	}
	if err == nil {
		err = gz.Close()
	}
	if err != nil {
		slog.Error("export backup", "err", err)
		panic(http.ErrAbortHandler) // cut the download, so the browser does not keep a truncated file
	}
}

func addFile(tw *tar.Writer, name, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

// restoreBackup replaces the database and all pictures with those of a backup made by
// exportBackup, sent as the request body: POST /api/admin/restore. Everything is checked
// before anything changes.
func (s *server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(backupTimeout)) // errors ignored: the server's timeouts then apply
	extendWriteDeadline(w, backupTimeout)
	tmp, err := os.CreateTemp(s.dataDir(), ".restore-*.sqlite")
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	pictures, err := readBackup(http.MaxBytesReader(w, r.Body, maxBackupBytes), tmp.Name())
	if err == nil {
		err = db.CheckBackup(r.Context(), tmp.Name())
	}
	if err == nil {
		err = checkGameLinks(r.Context(), tmp.Name())
	}
	if errors.Is(err, db.ErrBackupTooNew) {
		writeError(w, http.StatusUnprocessableEntity, "backup_too_new", err.Error())
		return
	}
	if err != nil {
		slog.Warn("restore backup: invalid file", "err", err)
		writeError(w, http.StatusUnprocessableEntity, "invalid_backup", err.Error())
		return
	}

	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	// Pictures first: if the database cannot be restored, the clean-up below removes them again.
	for name, data := range pictures {
		if _, err = s.images.Save(data, filepath.Ext(name)[1:]); err != nil {
			break
		}
	}
	if err == nil {
		err = db.Restore(r.Context(), s.db, tmp.Name())
	}
	// Whatever happened, keep files and database in step: forget missing files, delete unused ones.
	if cerr := s.forgetMissingImages(r.Context()); cerr != nil {
		slog.Error("restore backup: check pictures", "err", cerr)
	}
	if names, nerr := s.images.Names(); nerr == nil {
		for _, name := range names {
			s.removeIfUnusedLocked(r.Context(), name)
		}
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	slog.Info("backup restored", "pictures", len(pictures))
	w.WriteHeader(http.StatusNoContent)
}

// readBackup unpacks a .tar.gz from exportBackup: the database goes to dbPath and the
// pictures, verified, are returned by name. Anything else in it is refused.
// shortcut: pictures are held in memory (at most maxBackupBytes); stream them to disk if backups outgrow that.
func readBackup(body io.Reader, dbPath string) (map[string][]byte, error) {
	gz, err := gzip.NewReader(body)
	if err != nil {
		return nil, fmt.Errorf("not a .tar.gz file: %w", err)
	}
	tr := tar.NewReader(gz)
	pictures := map[string][]byte{}
	var total int64
	hasDB := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("not a .tar.gz file: %w", err)
		}
		if hdr.Typeflag == tar.TypeDir && hdr.Name == backupImages {
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("unexpected entry %q", hdr.Name)
		}
		if total += hdr.Size; total > maxBackupBytes {
			return nil, fmt.Errorf("contents larger than %d MB", maxBackupBytes>>20)
		}
		switch name, isPicture := strings.CutPrefix(hdr.Name, backupImages); {
		case hdr.Name == backupDBName && !hasDB:
			hasDB = true
			if err := writeFile(dbPath, tr); err != nil {
				return nil, err
			}
		case isPicture && images.ValidName(name) && pictures[name] == nil:
			data, err := io.ReadAll(tr)
			if err != nil {
				return nil, err
			}
			if err := images.Verify(name, data); err != nil {
				return nil, err
			}
			pictures[name] = data
		default:
			return nil, fmt.Errorf("unexpected entry %q", hdr.Name)
		}
	}
	if !hasDB {
		return nil, fmt.Errorf("no %s in the file", backupDBName)
	}
	return pictures, nil
}

// checkGameLinks refuses games whose links or pictures the app would not accept when
// saving a game: the pages make links clickable, and a javascript: URL would run.
// Columns are read by name, as an older backup may lack the newer ones.
func checkGameLinks(ctx context.Context, path string) error {
	conn, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=trusted_schema(0)")
	if err != nil {
		return err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, "SELECT * FROM games")
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	vals := make([]sql.NullString, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		for i, col := range cols {
			v := vals[i]
			bad := false
			switch col {
			case "link", "online_game_url", "image":
				bad = v.Valid && !isHTTPSURL(v.String)
			case "image_file":
				bad = v.Valid && !images.ValidName(v.String)
			}
			if bad {
				return fmt.Errorf("game with an invalid %s: %q", col, v.String)
			}
		}
	}
	return rows.Err()
}

func writeFile(path string, r io.Reader) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
