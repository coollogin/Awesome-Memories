package dsphoto

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

type libraryRoot struct {
	album models.Album
	label string
}

type library struct {
	authz        authorization.Authorizer
	db           *gorm.DB
	user         *models.User
	roots        []libraryRoot
	single       bool
	rootPosition map[int]int
	sharepaths   map[int]string
	albums       map[int]models.Album
}

type accessErrorKind string

const (
	accessNotFound accessErrorKind = "not_found"
	accessInvalid  accessErrorKind = "invalid"
)

type accessError struct {
	kind accessErrorKind
}

func (e *accessError) Error() string {
	switch e.kind {
	case accessNotFound:
		return "not found"
	case accessInvalid:
		return "invalid path"
	default:
		return "access error"
	}
}

func (h *handler) loadLibrary(user *models.User) (*library, error) {
	return h.loadLibraryWithPermission(user, authorization.PermissionRead)
}

func (h *handler) loadLibraryWithPermission(user *models.User, perm authorization.Permission) (*library, error) {
	var (
		roots []models.Album
		err   error
	)
	switch perm {
	case authorization.PermissionRead:
		roots, err = h.authz.AccessibleTopLevelAlbums(user)
	case authorization.PermissionDownload:
		roots, err = h.authz.AccessibleTopLevelAlbumsFor(user, perm)
	default:
		return nil, &accessError{kind: accessInvalid}
	}
	if err != nil {
		return nil, err
	}
	sort.SliceStable(roots, func(i, j int) bool { return roots[i].ID < roots[j].ID })
	rootPosition := make(map[int]int, len(roots))
	albums := make(map[int]models.Album, len(roots))
	for i := range roots {
		rootPosition[roots[i].ID] = i
		albums[roots[i].ID] = roots[i]
	}
	lib := &library{
		authz:        h.authz,
		db:           h.db,
		user:         user,
		roots:        make([]libraryRoot, len(roots)),
		single:       len(roots) == 1,
		rootPosition: rootPosition,
		sharepaths:   make(map[int]string),
		albums:       albums,
	}
	if lib.single {
		lib.roots[0] = libraryRoot{album: roots[0]}
		return lib, nil
	}
	used := make(map[string]bool, len(roots))
	for i := range roots {
		base := rootBaseLabel(&roots[i])
		label := base
		if used[label] {
			for n := 2; ; n++ {
				candidate := fmt.Sprintf("%s (%d)", base, n)
				if !used[candidate] {
					label = candidate
					break
				}
			}
		}
		used[label] = true
		lib.roots[i] = libraryRoot{album: roots[i], label: label}
	}
	return lib, nil
}

func rootBaseLabel(album *models.Album) string {
	title := strings.TrimSpace(album.Title)
	if title == "" || title == "." || title == ".." || strings.ContainsAny(title, "/\\") || strings.ContainsRune(title, 0) {
		return fmt.Sprintf("album_%d", album.ID)
	}
	return title
}

func (l *library) rootSharepath(i int) string {
	if l.single {
		return ""
	}
	if i < 0 || i >= len(l.roots) {
		return ""
	}
	return l.roots[i].label
}

func (l *library) albumSharepath(album *models.Album) (string, error) {
	if album == nil {
		return "", &accessError{kind: accessInvalid}
	}
	if sp, ok := l.sharepaths[album.ID]; ok {
		return sp, nil
	}
	rootIndex := -1
	current := *album
	visited := make(map[int]bool)
	for depth := 0; depth < 1000; depth++ {
		if visited[current.ID] {
			return "", &accessError{kind: accessInvalid}
		}
		visited[current.ID] = true
		if pos, ok := l.rootPosition[current.ID]; ok {
			rootIndex = pos
			break
		}
		if current.ParentAlbumID == nil {
			break
		}
		parentID := *current.ParentAlbumID
		if cached, ok := l.albums[parentID]; ok {
			current = cached
			continue
		}
		var parent models.Album
		err := l.db.First(&parent, parentID).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return "", &accessError{kind: accessInvalid}
			}
			return "", err
		}
		l.albums[parent.ID] = parent
		current = parent
	}
	if rootIndex < 0 {
		return "", &accessError{kind: accessInvalid}
	}
	root := &l.roots[rootIndex]
	rel, err := filepath.Rel(root.album.Path, album.Path)
	if err != nil {
		return "", &accessError{kind: accessInvalid}
	}
	relSlash := filepath.ToSlash(rel)
	if relSlash == "." {
		relSlash = ""
	} else if relSlash == ".." || strings.HasPrefix(relSlash, "../") || filepath.IsAbs(relSlash) || !validSharepath(relSlash) {
		return "", &accessError{kind: accessInvalid}
	}
	if l.single {
		l.sharepaths[album.ID] = relSlash
		return relSlash, nil
	}
	out := root.label
	if relSlash != "" {
		out = root.label + "/" + relSlash
	}
	l.sharepaths[album.ID] = out
	return out, nil
}

func (l *library) canAccessAlbum(album *models.Album, perm authorization.Permission) (bool, error) {
	switch perm {
	case authorization.PermissionRead:
		return l.authz.CanReadAlbum(l.user, album)
	case authorization.PermissionDownload:
		return l.authz.CanDownloadAlbum(l.user, album)
	default:
		return false, nil
	}
}

func (l *library) resolveAlbum(sharepath string, requireNonEmpty bool) (*models.Album, error) {
	return l.resolveAlbumFor(sharepath, requireNonEmpty, authorization.PermissionRead)
}

func (l *library) resolveAlbumFor(sharepath string, requireNonEmpty bool, perm authorization.Permission) (*models.Album, error) {
	if perm != authorization.PermissionRead && perm != authorization.PermissionDownload {
		return nil, &accessError{kind: accessNotFound}
	}
	if sharepath == "" {
		if l.single && !requireNonEmpty && len(l.roots) == 1 {
			root := l.roots[0].album
			ok, err := l.canAccessAlbum(&root, perm)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, &accessError{kind: accessNotFound}
			}
			return &root, nil
		}
		return nil, &accessError{kind: accessInvalid}
	}
	if !validSharepath(sharepath) {
		return nil, &accessError{kind: accessInvalid}
	}
	var root *libraryRoot
	var rel string
	if l.single {
		if len(l.roots) != 1 {
			return nil, &accessError{kind: accessInvalid}
		}
		root = &l.roots[0]
		rel = sharepath
	} else {
		first, rest, _ := strings.Cut(sharepath, "/")
		for i := range l.roots {
			if l.roots[i].label == first {
				root = &l.roots[i]
				break
			}
		}
		if root == nil {
			return nil, &accessError{kind: accessNotFound}
		}
		rel = rest
	}

	candidate := filepath.Join(root.album.Path, filepath.FromSlash(rel))
	relCheck, err := filepath.Rel(root.album.Path, candidate)
	if err != nil || filepath.IsAbs(relCheck) || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return nil, &accessError{kind: accessInvalid}
	}

	var album models.Album
	err = l.db.Where("path_hash = ?", models.MD5Hash(candidate)).First(&album).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &accessError{kind: accessNotFound}
		}
		return nil, err
	}
	ok, err := l.canAccessAlbum(&album, perm)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &accessError{kind: accessNotFound}
	}
	computed, err := l.albumSharepath(&album)
	if err != nil {
		var accessErr *accessError
		if errors.As(err, &accessErr) {
			return nil, &accessError{kind: accessNotFound}
		}
		return nil, err
	}
	if computed != sharepath {
		return nil, &accessError{kind: accessNotFound}
	}
	return &album, nil
}

func (l *library) resolveMedia(d decodedID) (*models.Media, error) {
	return l.resolveMediaFor(d, authorization.PermissionRead)
}

func (l *library) resolveMediaFor(d decodedID, perm authorization.Permission) (*models.Media, error) {
	if d.kind != idKindPhoto && d.kind != idKindVideo {
		return nil, &accessError{kind: accessInvalid}
	}
	if !validFilename(d.filename) {
		return nil, &accessError{kind: accessInvalid}
	}
	var album *models.Album
	if d.sharepath == "" {
		if !l.single || len(l.roots) != 1 {
			return nil, &accessError{kind: accessNotFound}
		}
		root := l.roots[0].album
		album = &root
	} else {
		resolved, err := l.resolveAlbumFor(d.sharepath, true, perm)
		if err != nil {
			return nil, err
		}
		album = resolved
	}

	candidate := filepath.Join(album.Path, d.filename)
	relCheck, err := filepath.Rel(album.Path, candidate)
	if err != nil || filepath.IsAbs(relCheck) || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return nil, &accessError{kind: accessInvalid}
	}

	var media models.Media
	err = l.db.Preload("MediaURL").Preload("Exif").Preload("VideoMetadata").Preload("Album").
		Where("path_hash = ? AND album_id = ?", models.MD5Hash(candidate), album.ID).
		First(&media).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &accessError{kind: accessNotFound}
		}
		return nil, err
	}
	if filepath.Base(media.Path) != d.filename {
		return nil, &accessError{kind: accessNotFound}
	}
	rel, err := filepath.Rel(album.Path, media.Path)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, &accessError{kind: accessNotFound}
	}
	if string(media.Type) != string(d.kind) {
		return nil, &accessError{kind: accessInvalid}
	}
	ok, err := l.canAccessAlbum(album, perm)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &accessError{kind: accessNotFound}
	}
	return &media, nil
}

func (l *library) readableAlbumThumbnail(album *models.Album) (*models.Media, error) {
	thumbnail, err := album.Thumbnail(l.db)
	if err != nil || thumbnail == nil {
		return thumbnail, err
	}
	var thumbnailAlbum models.Album
	if err := l.db.First(&thumbnailAlbum, thumbnail.AlbumID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	readable, err := l.authz.CanReadAlbum(l.user, &thumbnailAlbum)
	if err != nil {
		return nil, err
	}
	if !readable {
		return nil, nil
	}
	inSubtree, err := albumSubtreeContains(l.db, album.ID, &thumbnailAlbum)
	if err != nil {
		return nil, err
	}
	if !inSubtree {
		return nil, nil
	}
	return thumbnail, nil
}
