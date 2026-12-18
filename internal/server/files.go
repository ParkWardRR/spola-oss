package server

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ParkWardRR/spola-oss/internal/bunny"
	"github.com/ParkWardRR/spola-oss/internal/slug"
)

func fileID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request, _ identity) {
	files, err := s.db.ListFiles()
	if err != nil {
		s.log.Error("list files", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not list files")
		return
	}
	writeJSON(w, http.StatusOK, files)
}

func (s *Server) handleGetFile(w http.ResponseWriter, r *http.Request, _ identity) {
	f, err := s.db.GetFile(r.PathValue("id"))
	if err != nil {
		s.log.Error("get file", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not read file")
		return
	}
	if f == nil {
		writeErr(w, http.StatusNotFound, "no file with that id")
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) handleCreateUpload(w http.ResponseWriter, r *http.Request, who identity) {
	if s.s3 == nil {
		writeErr(w, http.StatusServiceUnavailable, "file uploads are not configured")
		return
	}

	var body struct {
		Name        string `json:"name"`
		Size        int64  `json:"size"`
		ContentType string `json:"contentType"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the request")
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, "name is required")
		return
	}
	if body.Size <= 0 {
		writeErr(w, http.StatusBadRequest, "size must be positive")
		return
	}
	if body.Size > s.cfg.MaxUploadBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file too large (max %d MB)", s.cfg.MaxUploadBytes/1_000_000))
		return
	}
	if body.ContentType == "" {
		body.ContentType = "application/octet-stream"
	}

	id := fileID()
	theSlug := ""
	candidates := slug.GenerateN(5)
	for _, c := range candidates {
		exists, err := s.db.SlugExists(c)
		if err != nil {
			s.log.Error("check slug", "err", err)
			writeErr(w, http.StatusInternalServerError, "could not check slug availability")
			return
		}
		if !exists {
			theSlug = c
			break
		}
	}
	if theSlug == "" {
		writeErr(w, http.StatusConflict, "could not generate a unique slug after 5 attempts")
		return
	}

	storagePath := fmt.Sprintf("f/%s/%s", id, body.Name)

	upload, err := s.db.CreateUpload(id, body.Name, body.Size, body.ContentType, storagePath, theSlug)
	if err != nil {
		s.log.Error("create upload", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not create upload ticket")
		return
	}

	putURL := s.s3.PresignPUT(storagePath, body.ContentType, 15*time.Minute)

	s.db.Audit(who.User, "upload.create", id, map[string]string{
		"name": body.Name, "size": fmt.Sprintf("%d", body.Size), "slug": theSlug,
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"upload": upload,
		"putUrl": putURL,
		"slug":   theSlug,
	})
}

func (s *Server) handleCompleteUpload(w http.ResponseWriter, r *http.Request, who identity) {
	uploadID := r.PathValue("id")
	upload, err := s.db.GetUpload(uploadID)
	if err != nil {
		s.log.Error("get upload", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not read upload")
		return
	}
	if upload == nil {
		writeErr(w, http.StatusNotFound, "no upload with that id")
		return
	}
	if upload.CompletedAt != nil {
		writeErr(w, http.StatusConflict, "upload already completed")
		return
	}

	if s.publisher != nil {
		actualSize, _, err := s.publisher.Storage.HeadObject(upload.StoragePath)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "file not found in storage — upload may not have finished")
			return
		}
		if upload.Size > 0 && actualSize != upload.Size {
			s.log.Warn("upload size mismatch", "id", uploadID, "expected", upload.Size, "actual", actualSize)
		}
	}

	completed, err := s.db.CompleteUpload(uploadID)
	if err != nil {
		s.log.Error("complete upload", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not complete upload")
		return
	}

	file, err := s.db.CreateFile(uploadID, upload.Slug, upload.Name, upload.Size, upload.ContentType, upload.StoragePath)
	if err != nil {
		s.log.Error("create file", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not create file record")
		return
	}

	s.publishFileRecord(file.ID, file.Slug, file.Name, file.StoragePath, file.Size, file.CreatedAt)

	s.db.Audit(who.User, "upload.complete", uploadID, map[string]string{
		"slug": upload.Slug, "name": upload.Name,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"file":   file,
		"upload": completed,
	})
}

func (s *Server) handleRevokeFile(w http.ResponseWriter, r *http.Request, who identity) {
	id := r.PathValue("id")
	revoked, err := s.db.RevokeFile(id)
	if err != nil {
		s.log.Error("revoke file", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not revoke file")
		return
	}
	if !revoked {
		writeErr(w, http.StatusNotFound, "no file with that id")
		return
	}

	file, _ := s.db.GetFile(id)
	if file != nil {
		s.unpublishLink(file.Slug)
	}

	s.db.Audit(who.User, "file.revoke", id, nil)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "revoked"})
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request, who identity) {
	id := r.PathValue("id")
	file, err := s.db.GetFile(id)
	if err != nil || file == nil {
		writeErr(w, http.StatusNotFound, "no file with that id")
		return
	}

	if s.publisher != nil {
		_ = s.publisher.Storage.DeleteObject(file.StoragePath)
	}
	s.unpublishLink(file.Slug)

	deleted, err := s.db.DeleteFile(id)
	if err != nil || !deleted {
		s.log.Error("delete file", "err", err)
		writeErr(w, http.StatusInternalServerError, "could not delete file")
		return
	}

	s.db.Audit(who.User, "file.delete", id, map[string]string{"slug": file.Slug})
	writeJSON(w, http.StatusOK, map[string]string{"ok": "deleted"})
}

func (s *Server) publishFileRecord(id, theSlug, name, storagePath string, size int64, createdAt string) {
	if s.publisher == nil {
		return
	}
	rec := bunny.LinkRecord{
		Type:      "file",
		Path:      "/" + storagePath,
		Name:      name,
		Size:      size,
		Slug:      theSlug,
		CreatedAt: parseTime(createdAt),
		UpdatedAt: parseTime(createdAt),
	}
	if err := s.publisher.PublishLink(rec); err != nil {
		s.log.Error("publish file to bunny", "id", id, "slug", theSlug, "err", err)
	}
}
