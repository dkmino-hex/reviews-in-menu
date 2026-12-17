package httpapi

import (
	"bytes"
	"crypto/rand"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

var photoKey = regexp.MustCompile(`^[A-Z2-7]{26}\.(jpeg|png)$`)

func (s server) photo(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !photoKey.MatchString(key) {
		http.NotFound(w, r)
		return
	}
	active, err := s.photos.PhotoVisible(r.Context(), key, sessionHash(r))
	if err != nil {
		internal(w, err)
		return
	}
	if !active {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	f, err := s.catalog.Files.Open(key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	http.ServeContent(w, r, key, time.Time{}, f)
}

func (s server) changePhoto(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	version, err := strconv.Atoi(r.URL.Query().Get("version"))
	if err != nil || version < 1 {
		fail(w, 400, "Укажите версию записи")
		return
	}
	var key *string
	var raw []byte
	if r.Method == http.MethodPut {
		raw, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
		if err != nil {
			fail(w, 413, "Фото должно быть не больше 5 МБ")
			return
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || (format != "jpeg" && format != "png") {
			fail(w, 400, "Выберите изображение в формате JPEG или PNG")
			return
		}
		if config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 {
			fail(w, 400, "Изображение больше 4096 × 4096 пикселей")
			return
		}
		if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
			fail(w, 400, "Файл изображения повреждён")
			return
		}
		name := rand.Text() + "." + format

		key = &name
	}
	if err := s.catalog.ChangePhoto(r.Context(), u.ID, id, version, key, raw); err != nil {
		catalogError(w, err)
		return
	}
	w.WriteHeader(204)
}
