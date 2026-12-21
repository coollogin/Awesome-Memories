package dsphoto

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf8"
)

const maxIDDecodedBytes = 4096

type idKind string

const (
	idKindAlbum idKind = "album"
	idKindPhoto idKind = "photo"
	idKindVideo idKind = "video"
)

type decodedID struct {
	kind      idKind
	sharepath string
	filename  string
}

var errInvalidID = errors.New("invalid id")

func encodeAlbumID(sharepath string) string {
	return "album_" + hex.EncodeToString([]byte(sharepath))
}

func encodeMediaID(kind idKind, albumSharepath, filename string) string {
	return string(kind) + "_" + hex.EncodeToString([]byte(albumSharepath)) + "_" + hex.EncodeToString([]byte(filename))
}

func decodeID(raw string) (decodedID, error) {
	var (
		kind idKind
		rest string
	)
	switch {
	case strings.HasPrefix(raw, "album_"):
		kind = idKindAlbum
		rest = raw[len("album_"):]
	case strings.HasPrefix(raw, "photo_"):
		kind = idKindPhoto
		rest = raw[len("photo_"):]
	case strings.HasPrefix(raw, "video_"):
		kind = idKindVideo
		rest = raw[len("video_"):]
	default:
		return decodedID{}, errInvalidID
	}

	var shareHex, fileHex string
	if kind == idKindAlbum {
		if rest == "" || strings.Contains(rest, "_") {
			return decodedID{}, errInvalidID
		}
		shareHex = rest
	} else {
		if strings.Count(rest, "_") != 1 {
			return decodedID{}, errInvalidID
		}
		shareHex, fileHex, _ = strings.Cut(rest, "_")
		if fileHex == "" {
			return decodedID{}, errInvalidID
		}
	}
	if len(shareHex)%2 != 0 || len(fileHex)%2 != 0 {
		return decodedID{}, errInvalidID
	}
	if len(shareHex)/2+len(fileHex)/2 > maxIDDecodedBytes {
		return decodedID{}, errInvalidID
	}
	shareBytes, err := decodeHexSegment(shareHex)
	if err != nil {
		return decodedID{}, errInvalidID
	}
	fileBytes, err := decodeHexSegment(fileHex)
	if err != nil {
		return decodedID{}, errInvalidID
	}
	if !validIDBytes(shareBytes) || !validIDBytes(fileBytes) {
		return decodedID{}, errInvalidID
	}

	sharepath := string(shareBytes)
	if kind == idKindAlbum {
		if !validSharepath(sharepath) {
			return decodedID{}, errInvalidID
		}
		return decodedID{kind: kind, sharepath: sharepath}, nil
	}
	if sharepath != "" && !validSharepath(sharepath) {
		return decodedID{}, errInvalidID
	}
	filename := string(fileBytes)
	if !validFilename(filename) {
		return decodedID{}, errInvalidID
	}
	return decodedID{kind: kind, sharepath: sharepath, filename: filename}, nil
}

func decodeHexSegment(s string) ([]byte, error) {
	if len(s)%2 != 0 {
		return nil, errInvalidID
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return nil, errInvalidID
		}
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, errInvalidID
	}
	return b, nil
}

func validIDBytes(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	if bytes.IndexByte(b, 0) >= 0 || bytes.IndexByte(b, '\\') >= 0 {
		return false
	}
	return true
}

func validSharepath(s string) bool {
	if s == "" || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || strings.Contains(s, "\\") || strings.ContainsRune(s, 0) {
		return false
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func validFilename(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\") && !strings.ContainsRune(s, 0)
}
