package render

import (
	"container/list"
	"runtime"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const DefaultMaxTextureVRAM = 64 * 1024 * 1024 // 64 MB

type cachedTexture struct {
	key      uint64
	tex      rl.Texture2D
	vramSize int64
	refCount int
	lruElem  *list.Element
}

// TextureCache gerencia texturas na VRAM com política LRU (uso exclusivo na thread principal).
type TextureCache struct {
	maxBytes  int64
	usedBytes int64
	entries   map[uint64]*cachedTexture
	lru       *list.List // frente = mais recentemente usado
}

func NewTextureCache(maxBytes int64) *TextureCache {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxTextureVRAM
	}
	return &TextureCache{
		maxBytes: maxBytes,
		entries:  make(map[uint64]*cachedTexture),
		lru:      list.New(),
	}
}

// Acquire retorna uma textura já carregada no cache e incrementa seu refCount.
func (cache *TextureCache) Acquire(key uint64) (rl.Texture2D, bool) {
	if key == 0 {
		return rl.Texture2D{}, false
	}
	entry, ok := cache.entries[key]
	if !ok {
		return rl.Texture2D{}, false
	}
	entry.refCount++
	cache.lru.MoveToFront(entry.lruElem)
	return entry.tex, true
}

// Upload envia pixels RGBA8 para a GPU e registra a textura no cache.
func (cache *TextureCache) Upload(key uint64, pixels []byte, width, height int) rl.Texture2D {
	if tex, ok := cache.Acquire(key); ok {
		return tex
	}

	rlImg := rl.NewImage(pixels, int32(width), int32(height), 1, rl.UncompressedR8g8b8a8)
	tex := rl.LoadTextureFromImage(rlImg)
	rl.SetTextureFilter(tex, rl.FilterBilinear)
	runtime.KeepAlive(pixels)

	vram := int64(width * height * 4)
	entry := &cachedTexture{
		key:      key,
		tex:      tex,
		vramSize: vram,
		refCount: 1,
	}
	entry.lruElem = cache.lru.PushFront(entry)
	cache.entries[key] = entry
	cache.usedBytes += vram
	cache.evictIfNeeded()

	return tex
}

// Release decrementa a contagem de referências da textura.
func (cache *TextureCache) Release(key uint64) {
	entry, ok := cache.entries[key]
	if !ok {
		return
	}
	if entry.refCount > 0 {
		entry.refCount--
	}
	cache.evictIfNeeded()
}

func (cache *TextureCache) evictIfNeeded() {
	if cache.usedBytes <= cache.maxBytes {
		return
	}
	for elem := cache.lru.Back(); elem != nil && cache.usedBytes > cache.maxBytes; {
		prev := elem.Prev()
		entry := elem.Value.(*cachedTexture)
		if entry.refCount == 0 {
			rl.UnloadTexture(entry.tex)
			cache.lru.Remove(elem)
			delete(cache.entries, entry.key)
			cache.usedBytes -= entry.vramSize
		}
		elem = prev
	}
}

// UnloadAll libera todas as texturas da GPU.
func (cache *TextureCache) UnloadAll() {
	for _, entry := range cache.entries {
		rl.UnloadTexture(entry.tex)
	}
	cache.entries = make(map[uint64]*cachedTexture)
	cache.lru.Init()
	cache.usedBytes = 0
}
