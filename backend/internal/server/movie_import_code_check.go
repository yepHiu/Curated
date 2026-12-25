package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/library/importcheck"
	"curated-backend/internal/library/moviecode"
	"go.uber.org/zap"
)

// handleCheckImportMovieCodes 返回番号匹配及分片登记状态，供导入预览使用。
func (h *Handler) handleCheckImportMovieCodes(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "library store is not configured")
		return
	}
	var body contracts.CheckImportMovieCodesRequest
	if err := decodeImportCodeCheckJSON(w, r, &body); err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "invalid import code-check body")
		return
	}
	if msg := importcheck.ValidateNames(body.Names); msg != "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, msg)
		return
	}
	index, err := h.store.ListActiveMovieCodeIndex(r.Context())
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("list movie code index failed", zap.Error(err))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to check catalog codes")
		return
	}
	rows := make([]importcheck.IndexItem, 0, len(index))
	for _, item := range index {
		rows = append(rows, importcheck.IndexItem{ID: item.ID, Code: item.Code, Title: item.Title, PartIndexes: item.PartIndexes})
	}
	checked := importcheck.Check(body.Names, rows)
	out := contracts.ImportMovieCodeCheckDTO{
		Items: make([]contracts.ImportMovieCodeCheckItemDTO, 0, len(checked)),
	}
	for _, item := range checked {
		dto := contracts.ImportMovieCodeCheckItemDTO{
			LtxAuto:       moviecode.IsLTX(item.Name),
			Name:          item.Name,
			FileStatus:    item.FileStatus,
			ExtractedCode: item.ExtractedCode,
			Matches:       make([]contracts.ImportMovieCodeMatchDTO, 0, len(item.Matches)),
		}
		for _, match := range item.Matches {
			dto.Matches = append(dto.Matches, contracts.ImportMovieCodeMatchDTO{
				MovieID:   match.MovieID,
				Code:      match.Code,
				Title:     match.Title,
				MatchKind: match.MatchKind,
			})
		}
		if len(dto.Matches) > 0 {
			out.MatchedCount++
		}
		out.Items = append(out.Items, dto)
	}
	// 仅在默认库根内预览重名。无默认路径时仍然提供番号检查。
	if _, target, err := h.loadDefaultImportTarget(r.Context()); err == nil {
		if root, err := os.OpenRoot(target); err == nil {
			defer root.Close()
			suggestMovieImportCopies(root, out.Items)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func decodeImportCodeCheckJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err == nil {
		return errors.New("multiple json values")
	} else if !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// suggestMovieImportCopies 仅预览可选的新名称，不预创建文件。提交时仍须排他发布。
func suggestMovieImportCopies(root *os.Root, items []contracts.ImportMovieCodeCheckItemDTO) {
	reserved := make(map[string]bool, len(items))
	for i, item := range items {
		path := sanitizeImportRelativePath(item.Name, filepath.Base(item.Name))
		if !isSupportedImportVideoPath(path) {
			continue
		}
		ext := filepath.Ext(path)
		for n := 1; n <= 256; n++ {
			candidate := path
			if n > 1 {
				candidate = fmt.Sprintf("%s (copy %d)%s", strings.TrimSuffix(path, ext), n, ext)
			}
			key := movieImportUploadDestinationKey(candidate)
			if reserved[key] {
				continue
			}
			if _, err := root.Lstat(candidate); err == nil {
				continue
			} else if !errors.Is(err, os.ErrNotExist) {
				break
			}
			reserved[key] = true
			if n > 1 {
				items[i].SuggestedPath = filepath.ToSlash(candidate)
			}
			break
		}
	}
}
