package unitypackage

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode/utf8"
)

type Asset struct {
	Path    string `json:"path"`
	GUID    string `json:"guid"`
	Kind    string `json:"kind"`
	Bytes   int64  `json:"bytes"`
	HasMeta bool   `json:"hasMeta"`
}

type Report struct {
	Path   string  `json:"path"`
	Bytes  int64   `json:"bytes"`
	SHA256 string  `json:"sha256"`
	Assets []Asset `json:"assets"`
}

// Inspect lists the stored Unity assets without writing archive members to disk.
func Inspect(ctx context.Context, name string) (Report, error) {
	file, err := os.Open(name)
	if err != nil {
		return Report{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Report{}, err
	}
	if !info.Mode().IsRegular() {
		return Report{}, fmt.Errorf("expected a regular .unitypackage file")
	}
	digest := sha256.New()
	stream, err := gzip.NewReader(io.TeeReader(file, digest))
	if err != nil {
		return Report{}, fmt.Errorf("read .unitypackage gzip header: %w", err)
	}
	defer stream.Close()
	readable := contextReader{ctx: ctx, reader: stream}
	assets, err := readAssets(tar.NewReader(readable))
	if err != nil {
		return Report{}, err
	}
	// tar stops at its end markers. Read through the gzip trailer to check its
	// checksum and finish hashing the compressed file.
	if _, err := io.Copy(io.Discard, readable); err != nil {
		return Report{}, fmt.Errorf("read .unitypackage gzip trailer: %w", err)
	}
	return Report{
		Path: name, Bytes: info.Size(), SHA256: hex.EncodeToString(digest.Sum(nil)), Assets: assets,
	}, nil
}

func readAssets(reader *tar.Reader) ([]Asset, error) {
	type record struct {
		Asset
		hasPayload bool
	}
	records := map[string]*record{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read .unitypackage tar: %w", err)
		}
		guid, member, ok := strings.Cut(strings.TrimPrefix(header.Name, "./"), "/")
		if !ok || (member != "pathname" && member != "asset.meta" && member != "asset") {
			continue
		}
		decoded, err := hex.DecodeString(guid)
		if err != nil || len(decoded) != 16 || header.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("invalid Unity asset member %q", header.Name)
		}
		guid = strings.ToLower(guid)
		entry := records[guid]
		if entry == nil {
			entry = &record{Asset: Asset{GUID: guid, Kind: "folder"}}
			records[guid] = entry
		}
		switch member {
		case "pathname":
			if entry.Path != "" {
				return nil, fmt.Errorf("duplicate pathname for GUID %s", guid)
			}
			path, err := readPath(reader, header.Size)
			if err != nil {
				return nil, fmt.Errorf("invalid pathname for GUID %s: %w", guid, err)
			}
			entry.Path = path
		case "asset.meta":
			if entry.HasMeta {
				return nil, fmt.Errorf("duplicate asset.meta for GUID %s", guid)
			}
			entry.HasMeta = true
		case "asset":
			if entry.hasPayload {
				return nil, fmt.Errorf("duplicate asset for GUID %s", guid)
			}
			entry.hasPayload, entry.Kind, entry.Bytes = true, "asset", header.Size
		}
	}
	if len(records) == 0 {
		return nil, errors.New("no Unity asset entries found in .unitypackage")
	}
	assets := make([]Asset, 0, len(records))
	paths := make(map[string]string, len(records))
	for _, entry := range records {
		if entry.Path == "" || (!entry.hasPayload && !entry.HasMeta) {
			return nil, fmt.Errorf("incomplete Unity asset entry for GUID %s", entry.GUID)
		}
		if prior, ok := paths[entry.Path]; ok {
			return nil, fmt.Errorf("duplicate project path %q for GUIDs %s and %s", entry.Path, prior, entry.GUID)
		}
		paths[entry.Path] = entry.GUID
		assets = append(assets, entry.Asset)
	}
	sort.Slice(assets, func(i, j int) bool { return assets[i].Path < assets[j].Path })
	return assets, nil
}

func readPath(reader io.Reader, size int64) (string, error) {
	// A pathname member is metadata. Keep it bounded independently of the
	// streamed asset payloads, which can be much larger.
	if size <= 0 || size > 32*1024 {
		return "", errors.New("unexpected pathname size")
	}
	value, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	name := strings.TrimPrefix(string(value), "\ufeff")
	name = strings.TrimRight(name, "\r\n")
	if !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00\r\n") {
		return "", errors.New("expected a UTF-8 project-relative path")
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", errors.New("expected a project-relative path")
		}
	}
	return name, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}
