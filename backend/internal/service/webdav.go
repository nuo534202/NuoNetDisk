package service

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/net/webdav"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/internal/storage"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

type WebDAVService struct {
	fileService   *FileService
	folderService *FolderService
	fileRepo      *repository.FileRepository
	folderRepo    *repository.FolderRepository
	objectStorage storage.FileStorage
	maxSize       int64
}

func NewWebDAVService(
	fileService *FileService,
	folderService *FolderService,
	fileRepo *repository.FileRepository,
	folderRepo *repository.FolderRepository,
	objectStorage storage.FileStorage,
	maxSize int64,
) *WebDAVService {
	return &WebDAVService{
		fileService: fileService, folderService: folderService, fileRepo: fileRepo,
		folderRepo: folderRepo, objectStorage: objectStorage, maxSize: maxSize,
	}
}

type webdavNode struct {
	Name     string
	ParentID *uuid.UUID
	Folder   *model.Folder
	File     *model.File
}

func (s *WebDAVService) Mkdir(ctx context.Context, name string, _ os.FileMode) error {
	userID, err := webdavUser(ctx)
	if err != nil {
		return err
	}
	if _, err := s.resolve(ctx, userID, name); err == nil {
		return os.ErrExist
	} else if !os.IsNotExist(err) {
		return err
	}
	segments, parentID, err := s.pathTarget(ctx, userID, name)
	if err != nil {
		return err
	}
	if len(segments) != 1 || !ValidUploadName(segments[0]) {
		return os.ErrInvalid
	}
	_, err = s.folderService.Create(ctx, userID, segments[0], parentID)
	return webdavError(err)
}

func (s *WebDAVService) OpenFile(ctx context.Context, name string, flag int, _ os.FileMode) (webdav.File, error) {
	userID, err := webdavUser(ctx)
	if err != nil {
		return nil, err
	}
	if flag&os.O_WRONLY == 0 && flag&os.O_RDWR == 0 {
		node, err := s.resolve(ctx, userID, name)
		if err != nil {
			return nil, err
		}
		var folderID *uuid.UUID
		var modTime time.Time
		if node.Folder != nil {
			id := node.Folder.ID
			folderID = &id
			modTime = node.Folder.UpdatedAt
		}
		folders, err := s.folderRepo.ListByParent(ctx, userID, folderID)
		if err != nil {
			return nil, webdavError(err)
		}
		files, _, err := s.fileRepo.ListByFolder(ctx, userID, folderID, 0, 100000, "name", "asc")
		if err != nil {
			return nil, webdavError(err)
		}
		entries := make([]os.FileInfo, 0, len(folders)+len(files))
		for _, folder := range folders {
			entries = append(entries, webdavFileInfo{name: folder.Name, mode: os.ModeDir | 0555, modTime: folder.UpdatedAt})
		}
		for _, file := range files {
			entries = append(entries, webdavFileInfo{name: file.Name, size: file.Size, mode: 0444, modTime: file.UpdatedAt})
		}
		if node.File == nil {
			return &webdavDirectoryFile{
				info:    webdavFileInfo{name: node.Name, mode: os.ModeDir | 0555, modTime: modTime},
				entries: entries,
			}, nil
		}
		reader, err := s.objectStorage.Download(ctx, node.File.ObjectKey)
		if err != nil {
			return nil, webdavError(err)
		}
		info := webdavFileInfo{name: node.File.Name, size: node.File.Size, mode: 0444, modTime: node.File.UpdatedAt}
		return &webdavReadFile{reader: reader, info: info}, nil
	}

	if flag&os.O_CREATE == 0 || flag&os.O_TRUNC == 0 {
		return nil, os.ErrInvalid
	}
	segments, parentID, err := s.pathTarget(ctx, userID, name)
	if err != nil {
		return nil, err
	}
	if len(segments) != 1 || !ValidUploadName(segments[0]) {
		return nil, os.ErrInvalid
	}
	fileName := segments[0]
	var existingFolder *model.Folder
	if parentID == nil {
		existingFolder, err = s.folderRepo.GetByName(ctx, userID, fileName)
	} else {
		existingFolder, err = s.folderRepo.GetByNameAndParent(ctx, userID, fileName, *parentID)
	}
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, webdavError(err)
	}
	if existingFolder != nil {
		return nil, os.ErrInvalid
	}

	existing, err := s.fileRepo.GetByNameAndParent(ctx, userID, fileName, parentID)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, webdavError(err)
	}
	if existing != nil && existing.IsDeleted {
		existing = nil
	}

	expectedSize := s.maxSize
	if size, ok := ctx.Value(webdavUploadSizeKey{}).(int64); ok && size >= 0 {
		expectedSize = size
	}
	key, _, err := s.fileService.ReserveUpload(ctx, userID, expectedSize, false)
	if err != nil {
		return nil, webdavError(err)
	}
	temp, err := os.CreateTemp("", "nuonetdisk-webdav-*")
	if err != nil {
		s.fileService.ReleaseUpload(ctx, key, false)
		return nil, err
	}
	info := webdavFileInfo{name: fileName, mode: 0644, modTime: time.Now()}
	return &webdavWriteFile{
		service: s, ctx: ctx, userID: userID, key: key, parentID: parentID,
		name: fileName, existing: existing, temp: temp, info: info, maxSize: s.maxSize,
		expectedSize: expectedSize,
	}, nil
}

func (s *WebDAVService) RemoveAll(ctx context.Context, name string) error {
	userID, err := webdavUser(ctx)
	if err != nil {
		return err
	}
	node, err := s.resolve(ctx, userID, name)
	if err != nil {
		return err
	}
	if node.Folder != nil {
		return webdavError(s.folderService.Delete(ctx, node.Folder.ID, userID))
	}
	if node.File != nil {
		return webdavError(s.fileService.Delete(ctx, node.File.ID, userID))
	}
	return os.ErrInvalid
}

func (s *WebDAVService) Rename(ctx context.Context, oldName, newName string) error {
	userID, err := webdavUser(ctx)
	if err != nil {
		return err
	}
	source, err := s.resolve(ctx, userID, oldName)
	if err != nil {
		return err
	}
	segments, parentID, err := s.pathTarget(ctx, userID, newName)
	if err != nil {
		return err
	}
	if len(segments) != 1 || !ValidUploadName(segments[0]) {
		return os.ErrInvalid
	}
	destinationName := segments[0]
	if source.Folder != nil {
		_, err = s.folderService.Update(ctx, source.Folder.ID, userID, &destinationName, nullable.UUID{Valid: true, UUID: parentID})
		return webdavError(err)
	}
	if source.File != nil {
		_, err = s.fileService.Update(ctx, source.File.ID, userID, &destinationName, nullable.UUID{Valid: true, UUID: parentID})
		return webdavError(err)
	}
	return os.ErrInvalid
}

func (s *WebDAVService) Stat(ctx context.Context, name string) (os.FileInfo, error) {
	userID, err := webdavUser(ctx)
	if err != nil {
		return nil, err
	}
	node, err := s.resolve(ctx, userID, name)
	if err != nil {
		return nil, err
	}
	if node.Folder != nil {
		return webdavFileInfo{name: node.Name, mode: os.ModeDir | 0555, modTime: node.Folder.UpdatedAt}, nil
	}
	if node.File != nil {
		return webdavFileInfo{name: node.File.Name, size: node.File.Size, mode: 0444, modTime: node.File.UpdatedAt}, nil
	}
	return webdavFileInfo{name: "", mode: os.ModeDir | 0555}, nil
}

func (s *WebDAVService) resolve(ctx context.Context, userID uuid.UUID, name string) (*webdavNode, error) {
	segments := splitWebDAVPath(name)
	if len(segments) == 0 {
		return &webdavNode{Name: ""}, nil
	}

	parentID := (*uuid.UUID)(nil)
	for index, segment := range segments {
		var folder *model.Folder
		var err error
		if parentID == nil {
			folder, err = s.folderRepo.GetByName(ctx, userID, segment)
		} else {
			folder, err = s.folderRepo.GetByNameAndParent(ctx, userID, segment, *parentID)
		}
		if err == nil && !folder.IsDeleted {
			if index == len(segments)-1 {
				return &webdavNode{Name: segment, ParentID: parentID, Folder: folder}, nil
			}
			parentID = &folder.ID
			continue
		}
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, webdavError(err)
		}

		file, err := s.fileRepo.GetByNameAndParent(ctx, userID, segment, parentID)
		if err == nil && !file.IsDeleted {
			if index != len(segments)-1 {
				return nil, os.ErrNotExist
			}
			return &webdavNode{Name: segment, ParentID: parentID, File: file}, nil
		}
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, webdavError(err)
		}
		return nil, os.ErrNotExist
	}
	return nil, os.ErrNotExist
}

func (s *WebDAVService) pathTarget(ctx context.Context, userID uuid.UUID, name string) ([]string, *uuid.UUID, error) {
	segments := splitWebDAVPath(name)
	if len(segments) == 0 {
		return nil, nil, os.ErrInvalid
	}
	parentSegments := segments[:len(segments)-1]
	parentID := (*uuid.UUID)(nil)
	for _, segment := range parentSegments {
		var folder *model.Folder
		var err error
		if parentID == nil {
			folder, err = s.folderRepo.GetByName(ctx, userID, segment)
		} else {
			folder, err = s.folderRepo.GetByNameAndParent(ctx, userID, segment, *parentID)
		}
		if err != nil || folder.IsDeleted {
			return nil, nil, os.ErrNotExist
		}
		parentID = &folder.ID
	}
	return segments[len(segments)-1:], parentID, nil
}

func splitWebDAVPath(name string) []string {
	cleaned := path.Clean("/" + strings.TrimPrefix(name, "/"))
	if cleaned == "/" {
		return nil
	}
	return strings.Split(strings.TrimPrefix(cleaned, "/"), "/")
}

type webdavUserKey struct{}
type webdavUploadSizeKey struct{}
type webdavBodyStateKey struct{}

// WebDAVBodyReader verifies that a PUT body matches its declared length
// before the WebDAV layer commits the spooled file.
type WebDAVBodyReader struct {
	reader   io.Reader
	expected int64
	read     int64
	invalid  bool
}

func NewWebDAVBodyReader(reader io.Reader, expected int64) *WebDAVBodyReader {
	return &WebDAVBodyReader{reader: reader, expected: expected}
}

func (r *WebDAVBodyReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.read += int64(n)
	}
	if r.read > r.expected {
		r.invalid = true
		return n, os.ErrInvalid
	}
	if errors.Is(err, io.EOF) && r.read != r.expected {
		r.invalid = true
		return n, io.ErrUnexpectedEOF
	}
	if err != nil && !errors.Is(err, io.EOF) {
		r.invalid = true
	}
	return n, err
}

func (r *WebDAVBodyReader) Invalid() bool {
	return r.invalid
}

func (r *WebDAVBodyReader) Close() error {
	if closer, ok := r.reader.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func WithWebDAVBodyState(ctx context.Context, state *WebDAVBodyReader) context.Context {
	return context.WithValue(ctx, webdavBodyStateKey{}, state)
}

func WithWebDAVUser(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, webdavUserKey{}, userID)
}

func WithWebDAVUploadSize(ctx context.Context, size int64) context.Context {
	return context.WithValue(ctx, webdavUploadSizeKey{}, size)
}

func webdavUser(ctx context.Context) (uuid.UUID, error) {
	value := ctx.Value(webdavUserKey{})
	userID, ok := value.(uuid.UUID)
	if !ok || userID == uuid.Nil {
		return uuid.Nil, os.ErrPermission
	}
	return userID, nil
}

func webdavError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, model.ErrNotFound):
		return os.ErrNotExist
	case errors.Is(err, model.ErrDuplicate), errors.Is(err, model.ErrConflict):
		return os.ErrExist
	case errors.Is(err, model.ErrInvalidInput), errors.Is(err, model.ErrForbidden):
		return os.ErrInvalid
	default:
		return err
	}
}

type webdavFileInfo struct {
	name    string
	size    int64
	mode    os.FileMode
	modTime time.Time
}

func (info webdavFileInfo) Name() string       { return info.name }
func (info webdavFileInfo) Size() int64        { return info.size }
func (info webdavFileInfo) Mode() os.FileMode  { return info.mode }
func (info webdavFileInfo) ModTime() time.Time { return info.modTime }
func (info webdavFileInfo) IsDir() bool        { return info.mode.IsDir() }
func (info webdavFileInfo) Sys() any           { return nil }

type webdavReadFile struct {
	reader io.ReadSeekCloser
	info   webdavFileInfo
}

func (f *webdavReadFile) Read(p []byte) (int, error) { return f.reader.Read(p) }
func (f *webdavReadFile) Seek(offset int64, whence int) (int64, error) {
	return f.reader.Seek(offset, whence)
}
func (f *webdavReadFile) Stat() (os.FileInfo, error)           { return f.info, nil }
func (f *webdavReadFile) Readdir(_ int) ([]os.FileInfo, error) { return nil, os.ErrInvalid }
func (f *webdavReadFile) Close() error                         { return f.reader.Close() }
func (f *webdavReadFile) Write(_ []byte) (int, error)          { return 0, os.ErrInvalid }

type webdavDirectoryFile struct {
	info    webdavFileInfo
	entries []os.FileInfo
	pos     int
}

func (f *webdavDirectoryFile) Read(_ []byte) (int, error) { return 0, os.ErrInvalid }
func (f *webdavDirectoryFile) Seek(offset int64, _ int) (int64, error) {
	if offset < 0 {
		return 0, os.ErrInvalid
	}
	f.pos = int(offset)
	return int64(f.pos), nil
}
func (f *webdavDirectoryFile) Stat() (os.FileInfo, error)  { return f.info, nil }
func (f *webdavDirectoryFile) Close() error                { return nil }
func (f *webdavDirectoryFile) Write(_ []byte) (int, error) { return 0, os.ErrInvalid }
func (f *webdavDirectoryFile) Readdir(count int) ([]os.FileInfo, error) {
	if count <= 0 {
		entries := f.entries[f.pos:]
		f.pos = len(f.entries)
		return entries, nil
	}
	if f.pos >= len(f.entries) {
		return nil, io.EOF
	}
	end := min(f.pos+count, len(f.entries))
	entries := f.entries[f.pos:end]
	f.pos = end
	return entries, nil
}

type webdavWriteFile struct {
	service      *WebDAVService
	ctx          context.Context
	userID       uuid.UUID
	key          string
	parentID     *uuid.UUID
	name         string
	existing     *model.File
	temp         *os.File
	info         webdavFileInfo
	maxSize      int64
	size         int64
	expectedSize int64
	closed       bool
}

func (f *webdavWriteFile) Write(p []byte) (int, error) {
	if f.size+int64(len(p)) > f.maxSize {
		return 0, os.ErrInvalid
	}
	n, err := f.temp.Write(p)
	f.size += int64(n)
	return n, err
}

func (f *webdavWriteFile) Stat() (os.FileInfo, error) {
	info := f.info
	info.size = f.size
	return info, nil
}

func (f *webdavWriteFile) Read(_ []byte) (int, error)           { return 0, os.ErrInvalid }
func (f *webdavWriteFile) Seek(_ int64, _ int) (int64, error)   { return 0, os.ErrInvalid }
func (f *webdavWriteFile) Readdir(_ int) ([]os.FileInfo, error) { return nil, os.ErrInvalid }

func (f *webdavWriteFile) Close() error {
	if f.expectedSize >= 0 && f.size != f.expectedSize {
		if !f.closed {
			_ = f.temp.Close()
			_ = os.Remove(f.temp.Name())
			f.closed = true
		}
		f.service.fileService.ReleaseUpload(f.ctx, f.key, true)
		return os.ErrInvalid
	}
	if body, ok := f.ctx.Value(webdavBodyStateKey{}).(*WebDAVBodyReader); ok && body.Invalid() {
		if !f.closed {
			_ = f.temp.Close()
			_ = os.Remove(f.temp.Name())
			f.closed = true
		}
		f.service.fileService.ReleaseUpload(f.ctx, f.key, true)
		return os.ErrInvalid
	}
	if f.closed {
		return nil
	}
	f.closed = true
	defer func() {
		_ = f.temp.Close()
		_ = os.Remove(f.temp.Name())
	}()
	if _, err := f.temp.Seek(0, io.SeekStart); err != nil {
		f.service.fileService.ReleaseUpload(f.ctx, f.key, true)
		return err
	}

	var err error
	if f.existing == nil {
		_, err = f.service.fileService.Upload(f.ctx, f.userID, f.key, f.name, f.temp, f.size, f.parentID)
	} else {
		_, err = f.service.fileService.UploadVersion(f.ctx, f.userID, f.existing.ID, f.key, f.name, f.temp, f.size)
	}
	if err != nil {
		f.service.fileService.ReleaseUpload(f.ctx, f.key, true)
		return webdavError(err)
	}
	f.info.size = f.size
	f.info.modTime = time.Now()
	return nil
}
