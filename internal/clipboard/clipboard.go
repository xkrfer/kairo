package clipboard

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xkrfer/kairo/internal/capture"
)

// Kind classifies a history entry.
type Kind string

const (
	KindText  Kind = "text"
	KindImage Kind = "image"
	KindFile  Kind = "file"
)

// Entry is one clipboard history item. Text never leaves encrypted storage
// nor error messages.
type Entry struct {
	ID          string    `json:"id"`
	Kind        Kind      `json:"kind"`
	Text        string    `json:"text,omitempty"`
	BlobHash    string    `json:"blobHash,omitempty"`
	URLs        []string  `json:"urls,omitempty"`
	FileNames   []string  `json:"fileNames,omitempty"`
	ContentHash string    `json:"contentHash"`
	SourceApp   string    `json:"sourceApp,omitempty"`
	SourceName  string    `json:"sourceName,omitempty"`
	Pinned      bool      `json:"pinned"`
	CreatedAt   time.Time `json:"createdAt"`
	LastUsedAt  time.Time `json:"lastUsedAt"`
}

// Sample is the raw data sampled from NSPasteboard for one change.
type Sample struct {
	Kind       Kind
	Text       string
	ImagePNG   []byte
	URLs       []string
	Types      []string
	SourceApp  string
	SourceName string
	Internal   bool
}

const (
	defaultMaxEntries = 1000
	minMaxEntries     = 100
	maxMaxEntries     = 2000
	DefaultMaxAgeDays = 90
	maxTextBytes      = 2 << 20
	maxImageBytes     = 25 << 20
	maxSearchBytes    = 4096
	thumbMaxEdge      = 160
	indexVersion      = "kairo-clip:v1:"
	indexFileName     = "index.enc"
)

// DefaultIgnoreApps covers password managers and system credential UIs.
var DefaultIgnoreApps = []string{
	"com.agilebits.onepassword7",
	"com.agilebits.onepassword8",
	"org.bitwarden.desktop",
	"com.bitwarden.desktop",
	"org.keepassxc.keepassxc",
	"com.apple.Passwords",
	"com.apple.keychainaccess",
}

// NormalizeMaxEntries clamps the configured retention count.
func NormalizeMaxEntries(n int) int {
	if n <= 0 {
		return defaultMaxEntries
	}
	if n < minMaxEntries {
		return minMaxEntries
	}
	if n > maxMaxEntries {
		return maxMaxEntries
	}
	return n
}

// HashBytes returns a lowercase hex SHA-256 of data.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ContentHash derives the dedupe hash for a freshly sampled entry.
func ContentHash(s Sample) string {
	h := sha256.New()
	h.Write([]byte(s.Kind))
	h.Write([]byte{0})
	switch s.Kind {
	case KindText:
		h.Write([]byte(s.Text))
	case KindImage:
		h.Write(s.ImagePNG)
	case KindFile:
		for _, u := range s.URLs {
			h.Write([]byte(u))
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// newID is a stable identifier derived from kind and content hash.
func newID(kind Kind, hash string) string {
	sum := sha256.Sum256([]byte(string(kind) + ":" + hash))
	return hex.EncodeToString(sum[:])[:32]
}

// Store is the encrypted in-memory clipboard history index with blob files.
type Store struct {
	mu        sync.RWMutex
	dir       string
	aead      cipher.AEAD
	maxCount  int
	maxAge    time.Duration
	entries   []Entry
	byID      map[string]int
	byContent map[string]int
	thumbs    *thumbCache
	now       func() time.Time
}

// Options configure a Store.
type Options struct {
	Dir        string
	Key        []byte // 32-byte AES key from the local credential material
	MaxEntries int
	MaxAgeDays int
	Now        func() time.Time
}

// NewStore opens (or creates) the encrypted index under dir. It fails
// closed when key material is unavailable: never fall back to plaintext.
func NewStore(o Options) (*Store, error) {
	if o.Dir == "" || len(o.Key) != 32 {
		return nil, errors.New("clipboard: store unavailable")
	}
	block, err := aes.NewCipher(o.Key)
	if err != nil {
		return nil, errors.New("clipboard: store unavailable")
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, errors.New("clipboard: store unavailable")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	maxAge := time.Duration(0)
	if d := o.MaxAgeDays; d > 0 {
		maxAge = time.Duration(d) * 24 * time.Hour
	}
	s := &Store{
		dir:       o.Dir,
		aead:      aead,
		maxCount:  NormalizeMaxEntries(o.MaxEntries),
		maxAge:    maxAge,
		byID:      make(map[string]int),
		byContent: make(map[string]int),
		thumbs:    newThumbCache(128),
		now:       now,
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// Dir returns the store directory.
func (s *Store) Dir() string { return s.dir }

// Configure updates retention limits and persists the eviction result.
func (s *Store) Configure(maxEntries, maxAgeDays int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maxCount = NormalizeMaxEntries(maxEntries)
	if maxAgeDays > 0 {
		s.maxAge = time.Duration(maxAgeDays) * 24 * time.Hour
	}
	s.evictLocked(s.now())
	_ = s.persistLocked()
}

// Entries returns a snapshot sorted most-recent-first.
func (s *Store) Entries() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Entry, len(s.entries))
	for i, e := range s.entries {
		e.URLs = append([]string(nil), e.URLs...)
		e.FileNames = append([]string(nil), e.FileNames...)
		out[i] = e
	}
	return out
}

// Entry returns one entry by ID.
func (s *Store) Entry(id string) (Entry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	i, ok := s.byID[id]
	if !ok {
		return Entry{}, false
	}
	e := s.entries[i]
	e.URLs = append([]string(nil), e.URLs...)
	e.FileNames = append([]string(nil), e.FileNames...)
	return e, true
}

// Add inserts a sample or refreshes the matching entry. Image blobs are
// written before the index is persisted.
func (s *Store) Add(sample Sample) (Entry, bool) {
	if sample.Internal || len(sample.Text) > maxTextBytes || len(sample.ImagePNG) > maxImageBytes {
		return Entry{}, false
	}
	switch sample.Kind {
	case KindText:
		if strings.TrimSpace(sample.Text) == "" {
			return Entry{}, false
		}
	case KindFile:
		if len(sample.URLs) == 0 {
			return Entry{}, false
		}
	case KindImage:
		// Empty PNG is rejected below.
	default:
		return Entry{}, false
	}
	hash := ContentHash(sample)
	id := newID(sample.Kind, hash)
	now := s.now()

	var blobHash string
	var pngData []byte
	if sample.Kind == KindImage {
		if len(sample.ImagePNG) == 0 {
			return Entry{}, false
		}
		blobHash = HashBytes(sample.ImagePNG)
		pngData = sample.ImagePNG
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if idx, ok := s.byContent[string(sample.Kind)+":"+hash]; ok && idx >= 0 && idx < len(s.entries) {
		s.entries[idx].LastUsedAt = now
		s.moveToFrontLocked(idx)
		_ = s.persistLocked()
		return s.entries[0], true
	}

	entry := Entry{
		ID:          id,
		Kind:        sample.Kind,
		Text:        sample.Text,
		BlobHash:    blobHash,
		URLs:        append([]string(nil), sample.URLs...),
		ContentHash: hash,
		SourceApp:   sample.SourceApp,
		SourceName:  sample.SourceName,
		CreatedAt:   now,
		LastUsedAt:  now,
	}
	if sample.Kind == KindFile {
		for _, u := range sample.URLs {
			// Folder URLs end in "/", which would yield an empty name.
			trimmed := strings.TrimRight(u, "/")
			name := trimmed
			if i := strings.LastIndex(trimmed, "/"); i >= 0 {
				name = trimmed[i+1:]
			}
			if unescaped, err := url.PathUnescape(name); err == nil {
				name = unescaped
			}
			entry.FileNames = append(entry.FileNames, name)
		}
	}
	if blobHash != "" {
		if err := s.writeBlobLocked(blobHash, pngData); err != nil {
			return Entry{}, false
		}
	}
	s.entries = append([]Entry{entry}, s.entries...)
	s.rebuildLocked()
	s.evictLocked(now)
	_ = s.persistLocked()
	if idx, ok := s.byID[entry.ID]; ok && idx >= 0 && idx < len(s.entries) {
		got := s.entries[idx]
		got.URLs = append([]string(nil), got.URLs...)
		got.FileNames = append([]string(nil), got.FileNames...)
		return got, true
	}
	return Entry{}, false
}

// Touch refreshes last_used_at and moves the entry to the front.
func (s *Store) Touch(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.byID[id]
	if !ok {
		return false
	}
	s.entries[idx].LastUsedAt = s.now()
	s.moveToFrontLocked(idx)
	_ = s.persistLocked()
	return true
}

// SetPinned toggles the favorite flag without changing order.
func (s *Store) SetPinned(id string, pinned bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.byID[id]
	if !ok {
		return false
	}
	s.entries[idx].Pinned = pinned
	_ = s.persistLocked()
	return true
}

// Delete removes an entry and collects orphaned blobs.
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.byID[id]
	if !ok {
		return false
	}
	s.entries = append(s.entries[:idx], s.entries[idx+1:]...)
	s.rebuildLocked()
	s.gcBlobsLocked()
	_ = s.persistLocked()
	return true
}

// Clear removes every entry (or all but pinned when keepPinned).
func (s *Store) Clear(keepPinned bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.entries[:0]
	for _, e := range s.entries {
		if keepPinned && e.Pinned {
			kept = append(kept, e)
		}
	}
	s.entries = kept
	s.rebuildLocked()
	s.gcBlobsLocked()
	s.thumbs.clear()
	_ = s.persistLocked()
}

// Search filters entries by kind filter and space-separated AND keywords.
// kind "" or "all" matches every kind; "pinned" matches favorites only.
func (s *Store) Search(kind, query string) []Entry {
	terms := splitQuery(query)
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Entry, 0, len(s.entries))
	for _, e := range s.entries {
		switch kind {
		case "", "all":
		case "pinned":
			if !e.Pinned {
				continue
			}
		case "text", "image", "file":
			if string(e.Kind) != kind {
				continue
			}
		}
		if !matchesAll(e, terms) {
			continue
		}
		cp := e
		cp.URLs = append([]string(nil), e.URLs...)
		cp.FileNames = append([]string(nil), e.FileNames...)
		out = append(out, cp)
	}
	return out
}

func splitQuery(q string) []string {
	if len(q) > maxSearchBytes {
		q = q[:maxSearchBytes]
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	return strings.Fields(strings.ToLower(q))
}

func matchesAll(e Entry, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	hay := strings.ToLower(e.Text + "\x00" + strings.Join(e.FileNames, "\x00") + "\x00" + e.SourceName + "\x00" + e.SourceApp)
	for _, t := range terms {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	return true
}

// BlobPath returns the on-disk path of an image blob.
func (s *Store) BlobPath(hash string) string {
	return filepath.Join(s.dir, "blobs", hash+".png")
}

// Thumbnail returns a cached downscaled image (longest edge <= 160px).
func (s *Store) Thumbnail(hash string) *image.NRGBA {
	if hash == "" {
		return nil
	}
	if img := s.thumbs.get(hash); img != nil {
		return img
	}
	data, err := os.ReadFile(s.BlobPath(hash))
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	thumb := downscale(img, thumbMaxEdge)
	if thumb != nil {
		s.thumbs.put(hash, thumb)
	}
	return thumb
}

// Image returns the full-resolution image for preview/paste. Any decoded
// image type (NRGBA, RGBA, Paletted, YCbCr, …) is converted to *image.NRGBA.
func (s *Store) Image(hash string) *image.NRGBA {
	if hash == "" {
		return nil
	}
	data, err := os.ReadFile(s.BlobPath(hash))
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

// ImagePNG returns the stored PNG bytes for write-back.
func (s *Store) ImagePNG(hash string) []byte {
	if hash == "" {
		return nil
	}
	data, err := os.ReadFile(s.BlobPath(hash))
	if err != nil {
		return nil
	}
	return data
}

func downscale(img image.Image, maxEdge int) *image.NRGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	scale := maxEdge
	if w > scale || h > scale {
		if w >= h {
			scale = maxEdge * h / w
		} else {
			scale = maxEdge * w / h
		}
		if scale < 1 {
			scale = 1
		}
		var dw, dh int
		if w >= h {
			dw = maxEdge
			dh = scale
		} else {
			dh = maxEdge
			dw = scale
		}
		src := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				src.Pix[y*src.Stride+x*4] = uint8(r >> 8)
				src.Pix[y*src.Stride+x*4+1] = uint8(g >> 8)
				src.Pix[y*src.Stride+x*4+2] = uint8(bl >> 8)
				src.Pix[y*src.Stride+x*4+3] = uint8(a >> 8)
			}
		}
		return capture.ResizeImage(src, dw, dh)
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			out.Pix[y*out.Stride+x*4] = uint8(r >> 8)
			out.Pix[y*out.Stride+x*4+1] = uint8(g >> 8)
			out.Pix[y*out.Stride+x*4+2] = uint8(bl >> 8)
			out.Pix[y*out.Stride+x*4+3] = uint8(a >> 8)
		}
	}
	return out
}

// --- persistence ---------------------------------------------------------

func (s *Store) indexPath() string { return filepath.Join(s.dir, indexFileName) }

func (s *Store) load() error {
	if err := os.MkdirAll(filepath.Join(s.dir, "blobs"), 0o700); err != nil {
		return errors.New("clipboard: store unavailable")
	}
	_ = os.Chmod(s.dir, 0o700)
	_ = os.Chmod(filepath.Join(s.dir, "blobs"), 0o700)
	path := s.indexPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return errors.New("clipboard: store unavailable")
	}
	encoded, ok := strings.CutPrefix(string(data), indexVersion)
	if !ok {
		return errors.New("clipboard: store unavailable")
	}
	sealed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return errors.New("clipboard: store unavailable")
	}
	plain, err := s.aead.Open(nil, nil, sealed, []byte(indexVersion))
	if err != nil {
		return errors.New("clipboard: store unavailable")
	}
	var entries []Entry
	if err := json.Unmarshal(plain, &entries); err != nil {
		return errors.New("clipboard: store unavailable")
	}
	s.entries = entries
	s.rebuildLocked()
	return nil
}

func (s *Store) persistLocked() error {
	plain, err := json.Marshal(s.entries)
	if err != nil {
		return errors.New("clipboard: store unavailable")
	}
	sealed := s.aead.Seal(nil, nil, plain, []byte(indexVersion))
	body := indexVersion + base64.StdEncoding.EncodeToString(sealed)
	if err := os.MkdirAll(filepath.Join(s.dir, "blobs"), 0o700); err != nil {
		return errors.New("clipboard: store unavailable")
	}
	tmp, err := os.CreateTemp(s.dir, ".index-*.tmp")
	if err != nil {
		return errors.New("clipboard: store unavailable")
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return errors.New("clipboard: store unavailable")
	}
	if _, err := tmp.WriteString(body); err != nil {
		cleanup()
		return errors.New("clipboard: store unavailable")
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return errors.New("clipboard: store unavailable")
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("clipboard: store unavailable")
	}
	if err := os.Rename(tmpName, s.indexPath()); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("clipboard: store unavailable")
	}
	return nil
}

func (s *Store) writeBlobLocked(hash string, data []byte) error {
	path := s.BlobPath(hash)
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("clipboard: store unavailable")
	}
	tmp, err := os.CreateTemp(dir, ".blob-*.tmp")
	if err != nil {
		return errors.New("clipboard: store unavailable")
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return errors.New("clipboard: store unavailable")
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return errors.New("clipboard: store unavailable")
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return errors.New("clipboard: store unavailable")
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("clipboard: store unavailable")
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return errors.New("clipboard: store unavailable")
	}
	// Best-effort thumbnail generation.
	if img, err := png.Decode(bytes.NewReader(data)); err == nil {
		if thumb := downscale(img, thumbMaxEdge); thumb != nil {
			var buf bytes.Buffer
			if png.Encode(&buf, thumb) == nil {
				_ = os.WriteFile(filepath.Join(dir, hash+".thumb.png"), buf.Bytes(), 0o600)
			}
		}
	}
	return nil
}

func (s *Store) gcBlobsLocked() {
	refs := make(map[string]int)
	for _, e := range s.entries {
		if e.BlobHash != "" {
			refs[e.BlobHash]++
		}
	}
	files, err := os.ReadDir(filepath.Join(s.dir, "blobs"))
	if err != nil {
		return
	}
	for _, f := range files {
		name := f.Name()
		if strings.HasSuffix(name, ".png") {
			hash := strings.TrimSuffix(name, ".png")
			hash = strings.TrimSuffix(hash, ".thumb")
			if refs[hash] == 0 {
				_ = os.Remove(filepath.Join(s.dir, "blobs", name))
			}
		}
	}
}

func (s *Store) rebuildLocked() {
	s.byID = make(map[string]int, len(s.entries))
	s.byContent = make(map[string]int, len(s.entries))
	for i, e := range s.entries {
		s.byID[e.ID] = i
		s.byContent[string(e.Kind)+":"+e.ContentHash] = i
	}
}

func (s *Store) moveToFrontLocked(idx int) {
	if idx <= 0 {
		return
	}
	e := s.entries[idx]
	copy(s.entries[1:idx+1], s.entries[:idx])
	s.entries[0] = e
	s.rebuildLocked()
}

func (s *Store) evictLocked(now time.Time) {
	changed := false
	// Age eviction.
	if s.maxAge > 0 {
		cutoff := now.Add(-s.maxAge)
		kept := s.entries[:0]
		for _, e := range s.entries {
			if !e.Pinned && e.LastUsedAt.Before(cutoff) {
				changed = true
				continue
			}
			kept = append(kept, e)
		}
		if len(kept) != len(s.entries) {
			s.entries = kept
		}
	}
	// Count eviction: drop oldest non-pinned beyond the cap.
	for countNonPinned(s.entries) > s.maxCount {
		idx := -1
		for i := len(s.entries) - 1; i >= 0; i-- {
			if !s.entries[i].Pinned {
				idx = i
				break
			}
		}
		if idx < 0 {
			break
		}
		s.entries = append(s.entries[:idx], s.entries[idx+1:]...)
		changed = true
	}
	// Keep order stable: most recent first.
	sort.SliceStable(s.entries, func(i, j int) bool {
		return s.entries[i].LastUsedAt.After(s.entries[j].LastUsedAt)
	})
	if changed {
		s.rebuildLocked()
		s.gcBlobsLocked()
	}
}

func countNonPinned(entries []Entry) int {
	n := 0
	for _, e := range entries {
		if !e.Pinned {
			n++
		}
	}
	return n
}

// --- thumbnail LRU --------------------------------------------------------

type thumbCache struct {
	mu    sync.Mutex
	cap   int
	order []string
	m     map[string]*image.NRGBA
}

func newThumbCache(cap int) *thumbCache {
	return &thumbCache{cap: cap, m: make(map[string]*image.NRGBA)}
}

func (c *thumbCache) get(hash string) *image.NRGBA {
	c.mu.Lock()
	defer c.mu.Unlock()
	img, ok := c.m[hash]
	if !ok {
		return nil
	}
	// Promote to front.
	for i, h := range c.order {
		if h == hash {
			c.order = append([]string{hash}, append(c.order[:i], c.order[i+1:]...)...)
			break
		}
	}
	return img
}

func (c *thumbCache) put(hash string, img *image.NRGBA) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[hash]; !ok {
		c.order = append([]string{hash}, c.order...)
		for len(c.order) > c.cap {
			last := c.order[len(c.order)-1]
			c.order = c.order[:len(c.order)-1]
			delete(c.m, last)
		}
	}
	c.m[hash] = img
}

func (c *thumbCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = make(map[string]*image.NRGBA)
	c.order = nil
}

// --- privacy filter & suppression ----------------------------------------

// SensitiveTypes are pasteboard types that must never enter history.
var SensitiveTypes = []string{
	"org.nspasteboard.ConcealedType",
	"org.nspasteboard.TransientType",
	"org.nspasteboard.AutoGeneratedType",
}

// InternalTypes mark Kairo's own writes.
var InternalTypes = []string{
	"com.kairo.internal",
	"com.kairo.projected",
}

// IsSensitiveSample reports whether a sample must be skipped for privacy.
func IsSensitiveSample(s Sample, ignoreApps []string) bool {
	if s.Internal {
		return true
	}
	for _, t := range s.Types {
		for _, bad := range append(append([]string{}, SensitiveTypes...), InternalTypes...) {
			if t == bad {
				return true
			}
		}
	}
	return IsIgnoredApp(s.SourceApp, ignoreApps)
}

// IsIgnoredApp reports whether bundleID is in the ignore list (case-insensitive).
func IsIgnoredApp(bundleID string, ignore []string) bool {
	bundleID = strings.TrimSpace(bundleID)
	if bundleID == "" {
		return false
	}
	all := append(append([]string{}, DefaultIgnoreApps...), ignore...)
	for _, a := range all {
		if strings.EqualFold(bundleID, strings.TrimSpace(a)) {
			return true
		}
	}
	return false
}

// Filter holds the mutable ignore list.
type Filter struct {
	mu       sync.RWMutex
	ignore   []string
	disabled atomic.Bool
}

// NewFilter creates a filter with the given extra ignored bundle IDs.
func NewFilter(ignore []string) *Filter {
	f := &Filter{}
	f.SetIgnore(ignore)
	return f
}

// SetIgnore replaces the user ignore list (defaults always apply).
func (f *Filter) SetIgnore(ignore []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ignore = append([]string(nil), ignore...)
}

// IgnoreApps returns the user ignore list copy.
func (f *Filter) IgnoreApps() []string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return append([]string(nil), f.ignore...)
}

// SetEnabled pauses or resumes collection.
func (f *Filter) SetEnabled(enabled bool) { f.disabled.Store(!enabled) }

// Enabled reports whether collection is active.
func (f *Filter) Enabled() bool { return !f.disabled.Load() }

// Accept reports whether a sample may enter history.
func (f *Filter) Accept(s Sample) bool {
	if !f.Enabled() {
		return false
	}
	return !IsSensitiveSample(s, f.IgnoreApps())
}

// Suppressor serializes grabber suppression against the watcher.
// While depth > 0 samples are dropped but the baseline is synced.
type Suppressor struct {
	depth   atomic.Int64
	baseline atomic.Int64
}

// Begin increments suppression depth (selection fallback start).
func (s *Suppressor) Begin() { s.depth.Add(1) }

// Sync records the latest changeCount as the watcher baseline.
func (s *Suppressor) Sync(count int64) { s.baseline.Store(count) }

// End decrements suppression depth.
func (s *Suppressor) End() {
	for {
		d := s.depth.Load()
		if d <= 0 {
			s.depth.Store(0)
			return
		}
		if s.depth.CompareAndSwap(d, d-1) {
			return
		}
	}
}

// Suppressed reports whether suppression is active.
func (s *Suppressor) Suppressed() bool { return s.depth.Load() > 0 }

// Baseline returns the last synced changeCount.
func (s *Suppressor) Baseline() int64 { return s.baseline.Load() }

// ShouldDrop reports whether the watcher must drop a sample.
// When suppressed, the baseline advances to count and drop is true.
func (s *Suppressor) ShouldDrop(count int64) bool {
	if !s.Suppressed() {
		return false
	}
	// Advance baseline monotonically.
	for {
		b := s.baseline.Load()
		if count <= b {
			break
		}
		if s.baseline.CompareAndSwap(b, count) {
			break
		}
	}
	return true
}

// Ensure context import used by callers.
var _ = context.Background
var _ = fmt.Sprintf
var _ = rand.Read
