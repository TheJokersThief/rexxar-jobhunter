// Package bge is the local embedder: bge-small-en-v1.5 on the pure-Go backend
// of hugot. It also downloads the model.
package bge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/useragent"
)

const revision = "5c38ec7c405ec4b44b94cc5a9bb96e735b38267a"

// ID names the model and the way that its input is prepared. Change the number
// at the end when the preparation changes.
const ID = "BAAI/bge-small-en-v1.5@" + revision + "+1"

const baseURL = "https://huggingface.co/BAAI/bge-small-en-v1.5/resolve/" + revision

// A download that gets no bytes for this long is stopped, and resumed later.
const stallTimeout = 2 * time.Minute

type file struct {
	name   string
	size   int64
	sha256 string
}

// files are the files of the model at revision.
var files = []file{
	{"onnx/model.onnx", 133093490, "828e1496d7fabb79cfa4dcd84fa38625c0d3d21da474a00f08db0f559940cf35"},
	{"tokenizer.json", 711396, "d241a60d5e8f04cc1b2b3e9ef7a4921b27bf526d9f6050ab90f9267a1f9e5c66"},
	{"config.json", 743, "094f8e891b932f2000c92cfc663bac4c62069f5d8af5b5278c4306aef3084750"},
	{"tokenizer_config.json", 366, "9261e7d79b44c8195c1cada2b453e55b00aeb81e907a6664974b4d7776172ab3"},
	{"special_tokens_map.json", 125, "b6d346be366a7d1d48332dbc9fdf3bf8960b5d879522b7799ddba59e76237ee3"},
	{"vocab.txt", 231508, "07eced375cec144d27c900241f3e339478dec958f92fddbc551f295c992038a3"},
	{"sentence_bert_config.json", 52, "84e39fda68ccbff05bfa723ae9c0e70e23e2ec373b76e0f8c6e71af72a693cbf"},
	{"1_Pooling/config.json", 190, "d1caf60c96f5fba2157c0c26b76d80818fad6cf0b8eb5e73ec372ff9818eba5c"},
}

// download makes dir hold every file with its pinned content. A file that is
// there already is only checked. An interrupted file continues where it was.
func download(ctx context.Context, client *http.Client, base, dir string, list []file) error {
	for _, f := range list {
		path := filepath.Join(dir, filepath.FromSlash(f.name))
		err := verify(path, f)
		if err == nil {
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("replace a model file", "file", f.name, "error", err)
		}
		if err := fetch(ctx, client, base+"/"+f.name, path, f); err != nil {
			return fmt.Errorf("download %s: %w", f.name, err)
		}
	}
	return nil
}

func verify(path string, f file) error {
	in, err := os.OpenInRoot(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(in, f.size+1))
	if err != nil {
		return err
	}
	if n != f.size || hex.EncodeToString(hash.Sum(nil)) != f.sha256 {
		return errors.New("the content is not the pinned one")
	}
	return nil
}

// fetch writes to a partial file and renames it only after its checksum is
// right, so that a file with the final name is never partial.
func fetch(ctx context.Context, client *http.Client, url, path string, f file) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	partial := path + ".part"
	var have int64
	if info, err := os.Stat(partial); err == nil {
		have = info.Size()
	}
	if have > f.size {
		have = 0
	}
	if have < f.size {
		if err := get(ctx, client, url, partial, have, f.size); err != nil {
			return err
		}
	}
	if err := verify(partial, f); err != nil {
		// All the bytes are there and wrong, so there is nothing to resume.
		return errors.Join(err, os.Remove(partial))
	}
	return os.Rename(partial, path)
}

// get adds the bytes of url from offset have to partial, and reads no more than
// the file is allowed to have. It returns nil when partial has size bytes.
func get(ctx context.Context, client *http.Client, url, partial string, have, size int64) (err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stalled := time.AfterFunc(stallTimeout, cancel)
	defer stalled.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", useragent.Value)
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()

	flags := os.O_WRONLY | os.O_CREATE
	switch {
	case res.StatusCode == http.StatusPartialContent && have > 0:
		flags |= os.O_APPEND
	case res.StatusCode == http.StatusOK:
		// The server sends the whole file.
		flags |= os.O_TRUNC
		have = 0
	default:
		return fmt.Errorf("unexpected status %s", res.Status)
	}
	out, err := os.OpenFile(filepath.Clean(partial), flags, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()

	body := &progress{r: res.Body, read: func() { stalled.Reset(stallTimeout) }}
	n, err := io.Copy(out, io.LimitReader(body, size-have+1))
	if err != nil {
		return err
	}
	if have+n > size {
		return errors.Join(errors.New("the server sends more than the pinned size"), os.Remove(partial))
	}
	if have+n < size {
		return io.ErrUnexpectedEOF
	}
	return out.Sync()
}

// progress calls read after each read that gives bytes.
type progress struct {
	r    io.Reader
	read func()
}

func (p *progress) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.read()
	}
	return n, err
}
