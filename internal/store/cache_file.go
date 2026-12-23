package store

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	cacheDirName   = "~cache"
	packedCacheExt = ".json.gz"
	plainCacheExt  = ".json"
	maxCacheBody   = 128 << 20
	maxCacheHead   = 1 << 20
)

type fileCacheRecord struct {
	Key string `json:"key"`
	model.CacheEntry
}

var cachePackers = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed)
	return zw
}}

func packCache(w io.Writer, key string, e model.CacheEntry) error {
	body := e.Body
	if len(body) > maxCacheBody {
		return fmt.Errorf("an answer of %d bytes is too large to keep", len(body))
	}
	e.Body = nil
	head, err := json.Marshal(fileCacheRecord{Key: key, CacheEntry: e})
	if err != nil {
		return err
	}
	if len(head) >= maxCacheHead {
		return errors.New("the address of an answer is too long to keep")
	}
	zw, _ := cachePackers.Get().(*gzip.Writer)
	defer func() {
		zw.Reset(nil)
		cachePackers.Put(zw)
	}()
	zw.Reset(w)
	for _, part := range [][]byte{append(head, '\n'), body} {
		if _, err := zw.Write(part); err != nil {
			return err
		}
	}
	return zw.Close()
}

func unpackCache(r io.Reader, maxBody int64) (rec fileCacheRecord, ok bool) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return rec, false
	}
	limited := &io.LimitedReader{R: zr, N: maxCacheHead + maxBody + 1}
	br := bufio.NewReader(limited)
	head, err := br.ReadBytes('\n')
	if err != nil || json.Unmarshal(head, &rec) != nil {
		return rec, false
	}
	rec.Body, err = io.ReadAll(br)
	return rec, err == nil && limited.N > 0
}

func readPackedCache(raw []byte) (fileCacheRecord, bool) {
	return unpackCache(bytes.NewReader(raw), maxCacheBody)
}

func readPlainCache(raw []byte) (rec fileCacheRecord, ok bool) {
	return rec, json.Unmarshal(raw, &rec) == nil
}

func (f *fileStore) cachePath(kind, key string) (string, error) {
	if !validCacheKind(kind) {
		return "", ErrInvalidRef
	}
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(f.dir, cacheDirName, kind, hex.EncodeToString(sum[:])), nil
}

func (f *fileStore) readCache(path, key string, read func([]byte) (fileCacheRecord, bool)) (model.CacheEntry, bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return model.CacheEntry{}, false, nil
	}
	if err != nil {
		return model.CacheEntry{}, false, err
	}
	rec, ok := read(raw)
	if !ok || rec.Key != key {
		return model.CacheEntry{}, false, nil
	}
	if info, err := os.Stat(path); err == nil {
		f.touch(path, info)
	}
	return rec.CacheEntry, true, nil
}

// GetCache returns the entry stored under kind and key, also one that an older version wrote unpacked.
func (f *fileStore) GetCache(_ context.Context, kind, key string) (model.CacheEntry, bool, error) {
	path, err := f.cachePath(kind, key)
	if err != nil {
		return model.CacheEntry{}, false, err
	}
	e, ok, err := f.readCache(path+packedCacheExt, key, readPackedCache)
	if ok || err != nil {
		return e, ok, err
	}
	return f.readCache(path+plainCacheExt, key, readPlainCache)
}

// PutCache packs e and stores it under kind and key with an atomic file replace.
func (f *fileStore) PutCache(_ context.Context, kind, key string, e model.CacheEntry) error {
	path, err := f.cachePath(kind, key)
	if err != nil {
		return err
	}
	var packed bytes.Buffer
	if err := packCache(&packed, key, e); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	if err := replaceFile(path+packedCacheExt, func(w io.Writer) error {
		_, err := w.Write(packed.Bytes())
		return err
	}); err != nil {
		return err
	}
	if err := os.Remove(path + plainCacheExt); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
