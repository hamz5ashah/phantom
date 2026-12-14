package server

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hamz5ashah/phantom/internal/store"
)

var invalidFileChars = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// Import a user-selected file without granting the browser access to arbitrary
// server paths. The original file stays where it is. Only the copy is managed.
func (s *Server) importGGUF(w http.ResponseWriter, r *http.Request) {
	if !s.loopbackOnly() || r.Header.Get("Content-Type") != "application/octet-stream" {
		writeErr(w, http.StatusForbidden, errors.New("file import is available only on the local server"))
		return
	}
	file := r.URL.Query().Get("name")
	ext := filepath.Ext(file)
	slug := strings.Trim(invalidFileChars.ReplaceAllString(strings.TrimSuffix(file, ext), "-"), "-_")
	if !strings.EqualFold(ext, ".gguf") || slug == "" || len(slug) > 160 || strings.ContainsAny(file, "/\\") {
		writeErr(w, 400, errors.New("choose a single .gguf model with a valid file name"))
		return
	}
	reader := bufio.NewReader(r.Body)
	header, err := reader.Peek(24)
	if err != nil || string(header[:4]) != "GGUF" || binary.LittleEndian.Uint32(header[4:]) < 2 || binary.LittleEndian.Uint32(header[4:]) > 3 || binary.LittleEndian.Uint64(header[8:]) == 0 || binary.LittleEndian.Uint64(header[16:]) == 0 {
		writeErr(w, 400, errors.New("this file is not a GGUF v2 or v3 model with weights"))
		return
	}
	name, err := s.saveImport(slug, reader)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, map[string]string{"model": name})
}

func (s *Server) saveImport(slug string, r io.Reader) (string, error) {
	tmp, err := os.CreateTemp(filepath.Join(s.Store.Dir, "blobs"), ".import-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hash), r)
	closeErr := tmp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	name, err := store.ParseName("local/model-" + slug + ":" + digest[:12])
	if err != nil {
		return "", err
	}
	layer := store.Layer{MediaType: store.MediaModel, Digest: "sha256:" + digest, Size: size}
	dst, err := s.Store.BlobPath(layer.Digest)
	if err != nil {
		return "", err
	}
	if fi, e := os.Stat(dst); e != nil || fi.Size() != size {
		if err := os.Rename(tmp.Name(), dst); err != nil {
			return "", err
		}
	}
	return name.String(), s.Store.SaveManifest(name, &store.Manifest{SchemaVersion: 2, Layers: []store.Layer{layer}})
}
