package service

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
	"github.com/nuonuo/nuonetdisk/pkg/nullable"
)

type TeamService struct {
	teamRepo      *repository.TeamRepository
	userRepo      *repository.UserRepository
	fileRepo      *repository.FileRepository
	folderRepo    *repository.FolderRepository
	searchRepo    *repository.SearchRepository
	fileService   *FileService
	folderService *FolderService
	recycleBin    *RecycleBinService
	shareService  *ShareService
	activity      *repository.ActivityRepository
}

func NewTeamService(
	teamRepo *repository.TeamRepository,
	userRepo *repository.UserRepository,
	fileRepo *repository.FileRepository,
	folderRepo *repository.FolderRepository,
	searchRepo *repository.SearchRepository,
	fileService *FileService,
	folderService *FolderService,
	recycleBin *RecycleBinService,
	shareService *ShareService,
	activity *repository.ActivityRepository,
) *TeamService {
	return &TeamService{
		teamRepo: teamRepo, userRepo: userRepo, fileRepo: fileRepo, folderRepo: folderRepo,
		searchRepo: searchRepo, fileService: fileService, folderService: folderService,
		recycleBin: recycleBin, shareService: shareService, activity: activity,
	}
}

type TeamSpaceDTO struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	OwnerUserID  string  `json:"owner_user_id"`
	RootFolderID *string `json:"root_folder_id"`
	Role         string  `json:"role"`
	IsDeleted    bool    `json:"is_deleted"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

type TeamFolderDTO struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	ParentFolderID     *string `json:"parent_folder_id"`
	IsTeamRoot         bool    `json:"is_team_root"`
	InheritPermissions bool    `json:"inherit_permissions"`
	IsDeleted          bool    `json:"is_deleted"`
	DeletedAt          *string `json:"deleted_at,omitempty"`
	ExpiresAt          *string `json:"expires_at,omitempty"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}

type TeamFolderPermissionMemberDTO struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

type TeamFolderPermissionsDTO struct {
	InheritPermissions bool                            `json:"inherit_permissions"`
	Members            []TeamFolderPermissionMemberDTO `json:"members"`
}

func (s *TeamService) CreateSpace(ctx context.Context, actor uuid.UUID, name, description string) (*TeamSpaceDTO, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" || len(name) > 200 || len(description) > 1000 {
		return nil, model.ErrInvalidInput
	}
	space, err := s.teamRepo.CreateSpace(ctx, actor, name, description)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "space_create", ResourceType: "team_space",
		ResourceID: &space.ID, ResourceName: space.Name,
	})
	dto := teamSpaceToDTO(space, model.TeamRoleOwner)
	return &dto, nil
}

func (s *TeamService) ListSpaces(ctx context.Context, actor uuid.UUID, offset, limit int) ([]TeamSpaceDTO, int, error) {
	spaces, roles, total, err := s.teamRepo.ListSpaces(ctx, actor, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]TeamSpaceDTO, len(spaces))
	for i := range spaces {
		dtos[i] = teamSpaceToDTO(&spaces[i], roles[i])
	}
	return dtos, total, nil
}

func (s *TeamService) GetSpace(ctx context.Context, actor, spaceID uuid.UUID) (*TeamSpaceDTO, error) {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	dto := teamSpaceToDTO(space, role)
	return &dto, nil
}

func (s *TeamService) UpdateSpace(ctx context.Context, actor, spaceID uuid.UUID, name, description *string) (*TeamSpaceDTO, error) {
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if trimmed == "" || len(trimmed) > 200 {
			return nil, model.ErrInvalidInput
		}
		name = &trimmed
	}
	if description != nil {
		trimmed := strings.TrimSpace(*description)
		if len(trimmed) > 1000 {
			return nil, model.ErrInvalidInput
		}
		description = &trimmed
	}
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	if role != model.TeamRoleOwner {
		return nil, model.ErrForbidden
	}
	updated, err := s.teamRepo.UpdateSpace(ctx, spaceID, space.OwnerUserID, name, description)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "space_update", ResourceType: "team_space",
		ResourceID: &spaceID, ResourceName: updated.Name,
	})
	dto := teamSpaceToDTO(updated, model.TeamRoleOwner)
	return &dto, nil
}

func (s *TeamService) DeleteSpace(ctx context.Context, actor, spaceID uuid.UUID) error {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return err
	}
	if role != model.TeamRoleOwner {
		return model.ErrForbidden
	}
	if err := s.teamRepo.SoftDeleteSpace(ctx, spaceID, space.OwnerUserID); err != nil {
		return err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "space_delete", ResourceType: "team_space",
		ResourceID: &spaceID, ResourceName: space.Name,
	})
	return nil
}

func (s *TeamService) ListMembers(ctx context.Context, actor, spaceID uuid.UUID, offset, limit int) ([]model.TeamMember, int, error) {
	if _, _, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor); err != nil {
		return nil, 0, err
	}
	return s.teamRepo.ListMembers(ctx, spaceID, offset, limit)
}

func (s *TeamService) AddMember(ctx context.Context, actor, spaceID uuid.UUID, email string, role model.TeamRole) (*model.TeamMember, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || (role != model.TeamRoleEditor && role != model.TeamRoleViewer) {
		return nil, model.ErrInvalidInput
	}
	space, currentRole, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	if currentRole != model.TeamRoleOwner {
		return nil, model.ErrForbidden
	}
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user.ID == space.OwnerUserID || user.IsAdmin {
		return nil, model.ErrForbidden
	}
	member, err := s.teamRepo.AddMember(ctx, spaceID, space.OwnerUserID, user.ID, role)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "member_add", ResourceType: "team_space",
		ResourceID: &spaceID, ResourceName: member.Email,
	})
	return &member, nil
}

func (s *TeamService) UpdateMember(ctx context.Context, actor, spaceID, userID uuid.UUID, role model.TeamRole) (*model.TeamMember, error) {
	if role != model.TeamRoleEditor && role != model.TeamRoleViewer {
		return nil, model.ErrInvalidInput
	}
	space, currentRole, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	if currentRole != model.TeamRoleOwner {
		return nil, model.ErrForbidden
	}
	member, err := s.teamRepo.UpdateMember(ctx, spaceID, space.OwnerUserID, userID, role)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "member_update", ResourceType: "team_space",
		ResourceID: &spaceID, ResourceName: member.Email,
	})
	return &member, nil
}

func (s *TeamService) RemoveMember(ctx context.Context, actor, spaceID, userID uuid.UUID) error {
	space, currentRole, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return err
	}
	if actor != userID && currentRole != model.TeamRoleOwner {
		return model.ErrForbidden
	}
	if err := s.teamRepo.RemoveMember(ctx, spaceID, space.OwnerUserID, userID); err != nil {
		return err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "member_remove", ResourceType: "team_space",
		ResourceID: &spaceID, ResourceName: "",
	})
	return nil
}

func (s *TeamService) ListFolders(ctx context.Context, actor, spaceID uuid.UUID, parentID *uuid.UUID, offset, limit int) ([]TeamFolderDTO, int, error) {
	folders, err := s.authorizeFolderList(ctx, actor, spaceID, parentID, model.TeamRoleViewer)
	if err != nil {
		return nil, 0, err
	}
	visible := make([]model.Folder, 0)
	for _, folder := range folders {
		if _, err := s.folderRole(ctx, actor, folder); err == nil {
			visible = append(visible, *folder)
		} else if !errors.Is(err, model.ErrForbidden) {
			return nil, 0, err
		}
	}
	start, end := pageSlice(len(visible), offset, limit)
	dtos := make([]TeamFolderDTO, 0, end-start)
	for i := start; i < end; i++ {
		dtos = append(dtos, teamFolderToDTO(&visible[i]))
	}
	return dtos, len(visible), nil
}

func (s *TeamService) CreateFolder(ctx context.Context, actor, spaceID uuid.UUID, name string, parentID *uuid.UUID) (*TeamFolderDTO, error) {
	name = strings.TrimSpace(name)
	if !ValidUploadName(name) {
		return nil, model.ErrInvalidInput
	}
	space, _, err := s.authorizeFolder(ctx, actor, spaceID, parentID, model.TeamRoleEditor)
	if err != nil {
		return nil, err
	}
	if parentID == nil {
		parentID = space.RootFolderID
	}
	folder := &model.Folder{
		UserID: space.OwnerUserID, Name: name, ParentFolderID: parentID,
		SpaceID: &spaceID, InheritPermissions: true,
	}
	if err := s.folderRepo.Insert(ctx, folder); err != nil {
		return nil, err
	}
	dto := teamFolderToDTO(folder)
	return &dto, nil
}

func (s *TeamService) UpdateFolder(ctx context.Context, actor, spaceID, folderID uuid.UUID, name *string, parentID nullable.UUID) (*TeamFolderDTO, error) {
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if !ValidUploadName(trimmed) {
			return nil, model.ErrInvalidInput
		}
		name = &trimmed
	}
	_, folder, err := s.authorizeFolder(ctx, actor, spaceID, &folderID, model.TeamRoleEditor)
	if err != nil {
		return nil, err
	}
	if folder.IsTeamRoot {
		return nil, model.ErrInvalidInput
	}
	if parentID.Valid {
		if _, _, err := s.authorizeFolder(ctx, actor, spaceID, parentID.UUID, model.TeamRoleEditor); err != nil {
			return nil, err
		}
		folder.ParentFolderID = parentID.UUID
	} else if parentID.Valid && parentID.UUID == nil {
		return nil, model.ErrInvalidInput
	}
	if name != nil {
		folder.Name = *name
	}
	if err := s.folderRepo.Update(ctx, folder); err != nil {
		return nil, err
	}
	dto := teamFolderToDTO(folder)
	return &dto, nil
}

func (s *TeamService) DeleteFolder(ctx context.Context, actor, spaceID, folderID uuid.UUID) error {
	_, folder, err := s.authorizeFolder(ctx, actor, spaceID, &folderID, model.TeamRoleEditor)
	if err != nil {
		return err
	}
	if folder.IsTeamRoot {
		return model.ErrInvalidInput
	}
	return s.folderService.Delete(ctx, folderID, folder.UserID)
}

func (s *TeamService) GetFolderPermissions(ctx context.Context, actor, spaceID, folderID uuid.UUID) (*TeamFolderPermissionsDTO, error) {
	_, folder, err := s.authorizeFolder(ctx, actor, spaceID, &folderID, model.TeamRoleOwner)
	if err != nil {
		return nil, err
	}
	if folder == nil {
		return nil, model.ErrForbidden
	}
	permissions, err := s.teamRepo.ListFolderPermissions(ctx, folderID)
	if err != nil {
		return nil, err
	}
	settings, err := s.teamRepo.GetFolder(ctx, spaceID, folderID)
	if err != nil {
		return nil, err
	}
	dto := &TeamFolderPermissionsDTO{
		InheritPermissions: settings.InheritPermissions,
		Members:            make([]TeamFolderPermissionMemberDTO, 0, len(permissions)),
	}
	for _, permission := range permissions {
		dto.Members = append(dto.Members, TeamFolderPermissionMemberDTO{
			UserID: permission.UserID.String(), Role: string(permission.Role),
		})
	}
	return dto, nil
}

func (s *TeamService) SetFolderPermissions(ctx context.Context, actor, spaceID, folderID uuid.UUID, inherit bool, members []TeamFolderPermissionMemberDTO) (*TeamFolderPermissionsDTO, error) {
	space, folder, err := s.authorizeFolder(ctx, actor, spaceID, &folderID, model.TeamRoleOwner)
	if err != nil {
		return nil, err
	}
	if folder.IsTeamRoot && !inherit {
		return nil, model.ErrInvalidInput
	}
	permissions := make([]model.TeamFolderPermission, 0, len(members))
	seen := make(map[uuid.UUID]bool)
	for _, member := range members {
		userID, err := uuid.Parse(member.UserID)
		if err != nil || seen[userID] ||
			(member.Role != string(model.TeamRoleEditor) && member.Role != string(model.TeamRoleViewer)) {
			return nil, model.ErrInvalidInput
		}
		seen[userID] = true
		role := model.TeamRole(member.Role)
		if userID == space.OwnerUserID {
			return nil, model.ErrInvalidInput
		}
		if _, _, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, userID); err != nil {
			return nil, err
		}
		permissions = append(permissions, model.TeamFolderPermission{
			FolderID: folderID, UserID: userID, Role: role,
		})
	}
	if !inherit && len(permissions) == 0 {
		return nil, model.ErrInvalidInput
	}
	if err := s.teamRepo.SetFolderPermissions(ctx, space.OwnerUserID, folderID, inherit, permissions); err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "team_folder_permissions", ResourceType: "folder",
		ResourceID: &folderID, ResourceName: folder.Name,
	})
	return s.GetFolderPermissions(ctx, actor, spaceID, folderID)
}

func (s *TeamService) ListFiles(ctx context.Context, actor, spaceID uuid.UUID, parentID *uuid.UUID, offset, limit int) ([]FileDTO, int, error) {
	space, _, err := s.authorizeFolder(ctx, actor, spaceID, parentID, model.TeamRoleViewer)
	if err != nil {
		return nil, 0, err
	}
	if parentID == nil {
		parentID = space.RootFolderID
	}
	files, total, err := s.fileRepo.ListByFolder(ctx, space.OwnerUserID, parentID, offset, limit, "name", "asc")
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]FileDTO, len(files))
	for i, file := range files {
		dtos[i] = fileToDTO(file)
	}
	return dtos, total, nil
}

func (s *TeamService) Upload(ctx context.Context, actor, spaceID uuid.UUID, parentID *uuid.UUID, name string, reader io.Reader, size int64) (*FileDTO, error) {
	if parentID == nil || !ValidUploadName(name) {
		return nil, model.ErrInvalidInput
	}
	space, _, err := s.authorizeFolder(ctx, actor, spaceID, parentID, model.TeamRoleEditor)
	if err != nil {
		return nil, err
	}
	key, _, err := s.fileService.ReserveTeamUpload(ctx, space.OwnerUserID, spaceID, size)
	if err != nil {
		return nil, err
	}
	attempted := false
	defer func() { s.fileService.ReleaseUpload(ctx, key, attempted) }()
	attempted = true
	file, err := s.fileService.Upload(ctx, space.OwnerUserID, key, name, reader, size, parentID)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "team_upload", ResourceType: "file",
		ResourceID: &file.ID, ResourceName: file.Name,
	})
	return file, nil
}

func (s *TeamService) GetFile(ctx context.Context, actor, spaceID, fileID uuid.UUID) (*FileDTO, error) {
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleViewer)
	if err != nil {
		return nil, err
	}
	result, err := s.fileService.GetFile(ctx, fileID, space.OwnerUserID)
	if err != nil || result == nil {
		return nil, err
	}
	return result, nil
}

func (s *TeamService) Download(ctx context.Context, actor, spaceID, fileID uuid.UUID) (io.ReadSeekCloser, string, int64, error) {
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleViewer)
	if err != nil {
		return nil, "", 0, err
	}
	return s.fileService.Download(ctx, fileID, space.OwnerUserID)
}

func (s *TeamService) Preview(ctx context.Context, actor, spaceID, fileID uuid.UUID) (io.ReadSeekCloser, string, int64, string, error) {
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleViewer)
	if err != nil {
		return nil, "", 0, "", err
	}
	return s.fileService.Preview(ctx, fileID, space.OwnerUserID)
}

func (s *TeamService) UpdateFile(ctx context.Context, actor, spaceID, fileID uuid.UUID, name *string, parentID nullable.UUID) (*FileDTO, error) {
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if !ValidUploadName(trimmed) {
			return nil, model.ErrInvalidInput
		}
		name = &trimmed
	}
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleEditor)
	if err != nil {
		return nil, err
	}
	if parentID.Valid {
		if _, _, err := s.authorizeFolder(ctx, actor, spaceID, parentID.UUID, model.TeamRoleEditor); err != nil {
			return nil, err
		}
	} else if parentID.Valid && parentID.UUID == nil {
		return nil, model.ErrInvalidInput
	}
	return s.fileService.Update(ctx, fileID, space.OwnerUserID, name, parentID)
}

func (s *TeamService) DeleteFile(ctx context.Context, actor, spaceID, fileID uuid.UUID) error {
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleEditor)
	if err != nil {
		return err
	}
	return s.fileService.Delete(ctx, fileID, space.OwnerUserID)
}

func (s *TeamService) ListVersions(ctx context.Context, actor, spaceID, fileID uuid.UUID, offset, limit int) ([]model.FileVersion, error) {
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleViewer)
	if err != nil {
		return nil, err
	}
	return s.fileService.ListVersions(ctx, space.OwnerUserID, fileID, offset, limit)
}

func (s *TeamService) UploadVersion(ctx context.Context, actor, spaceID, fileID uuid.UUID, reader io.Reader, size int64) (*model.FileVersion, error) {
	space, file, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleEditor)
	if err != nil {
		return nil, err
	}
	key, _, err := s.fileService.ReserveTeamUpload(ctx, space.OwnerUserID, spaceID, size)
	if err != nil {
		return nil, err
	}
	attempted := false
	defer func() { s.fileService.ReleaseUpload(ctx, key, attempted) }()
	attempted = true
	version, err := s.fileService.UploadVersion(ctx, space.OwnerUserID, fileID, key, file.Name, reader, size)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "team_upload", ResourceType: "file",
		ResourceID: &fileID, ResourceName: file.Name,
	})
	return version, nil
}

func (s *TeamService) DownloadVersion(ctx context.Context, actor, spaceID, fileID uuid.UUID, number int) (io.ReadSeekCloser, string, int64, error) {
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleViewer)
	if err != nil {
		return nil, "", 0, err
	}
	return s.fileService.DownloadVersion(ctx, space.OwnerUserID, fileID, number)
}

func (s *TeamService) RestoreVersion(ctx context.Context, actor, spaceID, fileID uuid.UUID, number int) (*model.FileVersion, error) {
	space, _, err := s.authorizeFile(ctx, actor, spaceID, fileID, model.TeamRoleEditor)
	if err != nil {
		return nil, err
	}
	version, err := s.fileService.RestoreVersion(ctx, space.OwnerUserID, fileID, number)
	if err != nil {
		return nil, err
	}
	return &version, nil
}

func (s *TeamService) MaxUploadSize() int64 {
	return s.fileService.MaxUploadSize()
}

func (s *TeamService) authorizeFolderList(ctx context.Context, actor, spaceID uuid.UUID, parentID *uuid.UUID, required model.TeamRole) ([]*model.Folder, error) {
	if parentID == nil {
		space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
		if err != nil {
			return nil, err
		}
		if !role.AtLeast(required) {
			return nil, model.ErrForbidden
		}
		if space.RootFolderID == nil {
			return nil, model.ErrNotFound
		}
		return s.teamRepo.ListFolders(ctx, spaceID, space.RootFolderID)
	}
	if _, _, err := s.authorizeFolder(ctx, actor, spaceID, parentID, required); err != nil {
		return nil, err
	}
	return s.teamRepo.ListFolders(ctx, spaceID, parentID)
}

func (s *TeamService) authorizeFolder(ctx context.Context, actor, spaceID uuid.UUID, folderID *uuid.UUID, required model.TeamRole) (*model.TeamSpace, *model.Folder, error) {
	space, membershipRole, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, nil, err
	}
	if folderID == nil {
		if space.RootFolderID == nil {
			return nil, nil, model.ErrNotFound
		}
		id := *space.RootFolderID
		folderID = &id
	}
	folder, err := s.teamRepo.GetFolder(ctx, spaceID, *folderID)
	if err != nil {
		return nil, nil, err
	}
	role := s.effectiveFolderRole(ctx, space, membershipRole, folder, actor)
	if !role.AtLeast(required) {
		return space, folder, model.ErrForbidden
	}
	return space, folder, nil
}

func (s *TeamService) authorizeFile(ctx context.Context, actor, spaceID, fileID uuid.UUID, required model.TeamRole) (*model.TeamSpace, *model.File, error) {
	space, _, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, nil, err
	}
	file, err := s.fileRepo.GetByID(ctx, fileID, space.OwnerUserID)
	if err != nil || file.IsDeleted || file.ParentFolderID == nil {
		return nil, nil, model.ErrNotFound
	}
	if _, err := s.teamRepo.GetFolder(ctx, spaceID, *file.ParentFolderID); err != nil {
		return nil, nil, model.ErrNotFound
	}
	folder := &model.Folder{ID: *file.ParentFolderID, SpaceID: &spaceID}
	role, err := s.folderRole(ctx, actor, folder)
	if err != nil {
		return nil, nil, model.ErrForbidden
	}
	if !role.AtLeast(required) {
		return nil, nil, model.ErrForbidden
	}
	return space, file, nil
}

func (s *TeamService) folderRole(ctx context.Context, actor uuid.UUID, folder *model.Folder) (model.TeamRole, error) {
	space, membershipRole, err := s.teamRepo.GetSpaceForUser(ctx, *folder.SpaceID, actor)
	if err != nil {
		return "", err
	}
	role := s.effectiveFolderRole(ctx, space, membershipRole, folder, actor)
	if role == "" {
		return "", model.ErrForbidden
	}
	return role, nil
}

func (s *TeamService) effectiveFolderRole(ctx context.Context, space *model.TeamSpace, membershipRole model.TeamRole, folder *model.Folder, actor uuid.UUID) model.TeamRole {
	if actor == space.OwnerUserID {
		return model.TeamRoleOwner
	}
	chain, err := s.teamRepo.FolderChain(ctx, space.ID, folder.ID)
	if err != nil {
		return ""
	}
	for _, node := range chain {
		if node.InheritPermissions {
			continue
		}
		permission, err := s.teamRepo.FolderPermission(ctx, node.ID, actor)
		if err != nil {
			return ""
		}
		return permission.Role
	}
	return membershipRole
}

func teamSpaceToDTO(space *model.TeamSpace, role model.TeamRole) TeamSpaceDTO {
	dto := TeamSpaceDTO{
		ID: space.ID.String(), Name: space.Name, Description: space.Description,
		OwnerUserID: space.OwnerUserID.String(), Role: string(role),
		IsDeleted: space.IsDeleted, CreatedAt: space.CreatedAt.Format(time.RFC3339),
		UpdatedAt: space.UpdatedAt.Format(time.RFC3339),
	}
	if space.RootFolderID != nil {
		id := space.RootFolderID.String()
		dto.RootFolderID = &id
	}
	return dto
}

func teamFolderToDTO(folder *model.Folder) TeamFolderDTO {
	dto := TeamFolderDTO{
		ID: folder.ID.String(), Name: folder.Name,
		IsTeamRoot: folder.IsTeamRoot, InheritPermissions: folder.InheritPermissions,
		IsDeleted: folder.IsDeleted,
		CreatedAt: folder.CreatedAt.Format(time.RFC3339), UpdatedAt: folder.UpdatedAt.Format(time.RFC3339),
	}
	if folder.ParentFolderID != nil {
		id := folder.ParentFolderID.String()
		dto.ParentFolderID = &id
	}
	if folder.DeletedAt != nil {
		value := folder.DeletedAt.Format(time.RFC3339)
		dto.DeletedAt = &value
	}
	return dto
}

func pageSlice(length, offset, limit int) (start, end int) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	start = min(offset, length)
	end = min(start+limit, length)
	return start, end
}

func (s *TeamService) Search(ctx context.Context, actor, spaceID uuid.UUID, input SearchInput) ([]SearchResultDTO, int, error) {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, 0, err
	}
	if err := validateSearchInput(&input); err != nil {
		return nil, 0, err
	}
	visible, ids, err := s.visibleFolderIDs(ctx, spaceID, actor, role, model.TeamRoleViewer)
	if err != nil {
		return nil, 0, err
	}

	rows, total, err := s.searchRepo.SearchTeam(ctx, repository.SearchParams{
		UserID:        space.OwnerUserID,
		FolderIDs:     ids,
		Query:         strings.TrimSpace(input.Query),
		ItemType:      input.Type,
		Category:      input.Category,
		SizeMin:       input.SizeMin,
		SizeMax:       input.SizeMax,
		UpdatedAfter:  input.UpdatedAfter,
		UpdatedBefore: input.UpdatedBefore,
		Sort:          input.Sort,
		Order:         input.Order,
		TagID:         input.TagID,
		Offset:        input.Offset,
		Limit:         input.Limit,
	})
	if err != nil {
		return nil, 0, err
	}

	parentIDs := make([]uuid.UUID, 0, len(rows))
	seenParents := make(map[uuid.UUID]struct{})
	for _, row := range rows {
		if row.ParentFolderID == nil {
			continue
		}
		if _, exists := seenParents[*row.ParentFolderID]; exists {
			continue
		}
		seenParents[*row.ParentFolderID] = struct{}{}
		parentIDs = append(parentIDs, *row.ParentFolderID)
	}
	paths, err := s.folderRepo.GetFolderPaths(ctx, space.OwnerUserID, parentIDs)
	if err != nil {
		return nil, 0, err
	}

	spaceIDValue := spaceID.String()
	results := make([]SearchResultDTO, len(rows))
	for i, row := range rows {
		location := "Team space"
		if row.ParentFolderID != nil {
			if _, canSeeParent := visible[*row.ParentFolderID]; canSeeParent {
				if path := paths[*row.ParentFolderID]; path != "" {
					location = path
				}
			} else {
				location = "Restricted location"
			}
		}
		mimeType := ""
		if row.MimeType != nil {
			mimeType = *row.MimeType
		}
		results[i] = SearchResultDTO{
			Type: row.ItemType, SpaceID: &spaceIDValue, ID: row.ID, Name: row.Name,
			Size: row.Size, MimeType: mimeType, ParentFolderID: row.ParentFolderID,
			Location: location, CreatedAt: row.CreatedAt.Format(time.RFC3339),
			UpdatedAt: row.UpdatedAt.Format(time.RFC3339),
		}
	}
	return results, total, nil
}

func (s *TeamService) ListMedia(ctx context.Context, actor, spaceID uuid.UUID, mediaType string, offset, limit int) ([]FileDTO, int, error) {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, 0, err
	}
	_, ids, err := s.visibleFolderIDs(ctx, spaceID, actor, role, model.TeamRoleViewer)
	if err != nil {
		return nil, 0, err
	}
	files, total, err := s.fileRepo.ListTeamMedia(ctx, space.OwnerUserID, ids, mediaType, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]FileDTO, len(files))
	for i, file := range files {
		dtos[i] = fileToDTO(file)
	}
	return dtos, total, nil
}

func (s *TeamService) Storage(ctx context.Context, actor, spaceID uuid.UUID) (model.StorageUsage, error) {
	if _, _, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor); err != nil {
		return model.StorageUsage{}, err
	}
	return s.teamRepo.Usage(ctx, spaceID)
}

func (s *TeamService) ListDeletedFiles(ctx context.Context, actor, spaceID uuid.UUID, offset, limit int) ([]FileDTO, int, error) {
	_, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, 0, err
	}
	if !role.AtLeast(model.TeamRoleEditor) {
		return nil, 0, model.ErrForbidden
	}
	files, total, err := s.teamRepo.ListDeletedFiles(ctx, spaceID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]FileDTO, len(files))
	for i, file := range files {
		dtos[i] = fileToDTO(file)
		dtos[i].ExpiresAt = s.recycleBin.Expiration(file.DeletedAt)
	}
	return dtos, total, nil
}

func (s *TeamService) ListDeletedFolders(ctx context.Context, actor, spaceID uuid.UUID, offset, limit int) ([]TeamFolderDTO, int, error) {
	_, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, 0, err
	}
	if !role.AtLeast(model.TeamRoleEditor) {
		return nil, 0, model.ErrForbidden
	}
	folders, total, err := s.teamRepo.ListDeletedFolders(ctx, spaceID, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	dtos := make([]TeamFolderDTO, len(folders))
	for i, folder := range folders {
		dtos[i] = teamFolderToDTO(folder)
		dtos[i].ExpiresAt = s.recycleBin.Expiration(folder.DeletedAt)
	}
	return dtos, total, nil
}

func (s *TeamService) RestoreFile(ctx context.Context, actor, spaceID, fileID uuid.UUID) (*FileDTO, error) {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	if !role.AtLeast(model.TeamRoleEditor) {
		return nil, model.ErrForbidden
	}
	deleted, err := s.teamRepo.GetDeletedFile(ctx, spaceID, fileID)
	if err != nil {
		return nil, err
	}
	result, err := s.recycleBin.RestoreFile(ctx, fileID, space.OwnerUserID)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "team_restore", ResourceType: "file",
		ResourceID: &fileID, ResourceName: deleted.Name,
	})
	return result, nil
}

func (s *TeamService) RestoreFolder(ctx context.Context, actor, spaceID, folderID uuid.UUID) (*TeamFolderDTO, error) {
	_, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	if !role.AtLeast(model.TeamRoleEditor) {
		return nil, model.ErrForbidden
	}
	deleted, err := s.teamRepo.GetDeletedFolder(ctx, spaceID, folderID)
	if err != nil {
		return nil, err
	}
	if _, err := s.recycleBin.RestoreFolder(ctx, folderID, deleted.UserID); err != nil {
		return nil, err
	}
	restored, err := s.teamRepo.GetFolder(ctx, spaceID, folderID)
	if err != nil {
		return nil, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "team_restore", ResourceType: "folder",
		ResourceID: &folderID, ResourceName: deleted.Name,
	})
	dto := teamFolderToDTO(restored)
	return &dto, nil
}

func (s *TeamService) Purge(ctx context.Context, actor, spaceID, id uuid.UUID, kind model.ResourceType) (bool, error) {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return false, err
	}
	if role != model.TeamRoleOwner {
		return false, model.ErrForbidden
	}
	var name string
	switch kind {
	case model.ResourceTypeFile:
		item, err := s.teamRepo.GetDeletedFile(ctx, spaceID, id)
		if err != nil {
			return false, err
		}
		name = item.Name
	case model.ResourceTypeFolder:
		item, err := s.teamRepo.GetDeletedFolder(ctx, spaceID, id)
		if err != nil {
			return false, err
		}
		name = item.Name
	default:
		return false, model.ErrInvalidInput
	}
	pending, err := s.recycleBin.Purge(ctx, space.OwnerUserID, id, kind)
	if err != nil {
		return false, err
	}
	s.activity.Record(ctx, model.DriveActivity{
		UserID: actor, Action: "team_purge", ResourceType: string(kind),
		ResourceID: &id, ResourceName: name,
	})
	return pending, nil
}

type TeamShareInput struct {
	ResourceType model.ResourceType
	ResourceID   uuid.UUID
	ExpiresAt    *time.Time
	Password     string
	MaxDownloads *int
}

func (s *TeamService) ListShares(ctx context.Context, actor, spaceID uuid.UUID) ([]ShareLinkDTO, error) {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	if role != model.TeamRoleOwner {
		return nil, model.ErrForbidden
	}
	folderIDs, err := s.teamFolderIDSet(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	shares, err := s.shareService.ListByUser(ctx, space.OwnerUserID)
	if err != nil {
		return nil, err
	}
	result := make([]ShareLinkDTO, 0)
	for _, share := range shares {
		if s.shareInTeamFolderSet(ctx, share, folderIDs) {
			result = append(result, share)
		}
	}
	return result, nil
}

func (s *TeamService) CreateShare(ctx context.Context, actor, spaceID uuid.UUID, input TeamShareInput) (*ShareLinkDTO, error) {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, err
	}
	if role != model.TeamRoleOwner {
		return nil, model.ErrForbidden
	}
	if input.ResourceType != model.ResourceTypeFile && input.ResourceType != model.ResourceTypeFolder {
		return nil, model.ErrInvalidInput
	}
	switch input.ResourceType {
	case model.ResourceTypeFolder:
		if _, err := s.teamRepo.GetFolder(ctx, spaceID, input.ResourceID); err != nil {
			return nil, err
		}
	case model.ResourceTypeFile:
		file, err := s.fileRepo.GetByID(ctx, input.ResourceID, space.OwnerUserID)
		if err != nil || file.IsDeleted || file.ParentFolderID == nil {
			return nil, model.ErrNotFound
		}
		if _, err := s.teamRepo.GetFolder(ctx, spaceID, *file.ParentFolderID); err != nil {
			return nil, err
		}
	}
	return s.shareService.CreateShareLink(ctx, CreateShareInput{
		UserID:       space.OwnerUserID,
		ResourceType: input.ResourceType,
		ResourceID:   input.ResourceID,
		Permission:   model.SharePermissionRead,
		ExpiresAt:    input.ExpiresAt,
		Password:     input.Password,
		MaxDownloads: input.MaxDownloads,
	})
}

func (s *TeamService) RevokeShare(ctx context.Context, actor, spaceID, shareID uuid.UUID) error {
	space, role, err := s.teamRepo.GetSpaceForUser(ctx, spaceID, actor)
	if err != nil {
		return err
	}
	if role != model.TeamRoleOwner {
		return model.ErrForbidden
	}
	share, err := s.shareService.GetOwnedShare(ctx, shareID, space.OwnerUserID)
	if err != nil {
		return err
	}
	folderIDs, err := s.teamFolderIDSet(ctx, spaceID)
	if err != nil {
		return err
	}
	if !s.shareInTeamFolderSet(ctx, *share, folderIDs) {
		return model.ErrNotFound
	}
	return s.shareService.Revoke(ctx, shareID, space.OwnerUserID)
}

func (s *TeamService) visibleFolderIDs(ctx context.Context, spaceID, actor uuid.UUID, membershipRole model.TeamRole, required model.TeamRole) (map[uuid.UUID]struct{}, []uuid.UUID, error) {
	folders, err := s.teamRepo.ListAllFolders(ctx, spaceID)
	if err != nil {
		return nil, nil, err
	}
	if actor != uuid.Nil && membershipRole == model.TeamRoleOwner {
		ids := make([]uuid.UUID, len(folders))
		visible := make(map[uuid.UUID]struct{}, len(folders))
		for i, folder := range folders {
			ids[i] = folder.ID
			visible[folder.ID] = struct{}{}
		}
		return visible, ids, nil
	}

	permissions, err := s.teamRepo.ListFolderPermissionsForUser(ctx, spaceID, actor)
	if err != nil {
		return nil, nil, err
	}
	permissionByFolder := make(map[uuid.UUID]model.TeamRole, len(permissions))
	for _, permission := range permissions {
		permissionByFolder[permission.FolderID] = permission.Role
	}
	byID := make(map[uuid.UUID]*model.Folder, len(folders))
	for _, folder := range folders {
		byID[folder.ID] = folder
	}

	visible := make(map[uuid.UUID]struct{})
	ids := make([]uuid.UUID, 0)
	for _, folder := range folders {
		role := effectiveRoleFromFolderMap(byID, permissionByFolder, membershipRole, folder)
		if role.AtLeast(required) {
			visible[folder.ID] = struct{}{}
			ids = append(ids, folder.ID)
		}
	}
	return visible, ids, nil
}

func effectiveRoleFromFolderMap(
	folders map[uuid.UUID]*model.Folder,
	permissions map[uuid.UUID]model.TeamRole,
	membershipRole model.TeamRole,
	folder *model.Folder,
) model.TeamRole {
	current := folder
	for depth := 0; current != nil && depth < 256; depth++ {
		if !current.InheritPermissions {
			if role, ok := permissions[current.ID]; ok {
				return role
			}
			return ""
		}
		if current.ParentFolderID == nil {
			break
		}
		current = folders[*current.ParentFolderID]
	}
	return membershipRole
}

func (s *TeamService) teamFolderIDSet(ctx context.Context, spaceID uuid.UUID) (map[uuid.UUID]struct{}, error) {
	folders, err := s.teamRepo.ListAllFoldersIncludingDeleted(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	ids := make(map[uuid.UUID]struct{}, len(folders))
	for _, folder := range folders {
		ids[folder.ID] = struct{}{}
	}
	return ids, nil
}

func (s *TeamService) shareInTeamFolderSet(ctx context.Context, share ShareLinkDTO, folderIDs map[uuid.UUID]struct{}) bool {
	if share.ResourceType == model.ResourceTypeFolder {
		_, ok := folderIDs[share.ResourceID]
		return ok
	}
	if share.ResourceID == uuid.Nil {
		return false
	}
	// A file share belongs to the team when its parent folder is in the team.
	// The owner-facing share DTO does not expose parent IDs, so query metadata
	// only when a file share is otherwise a plausible team candidate.
	file, err := s.fileRepo.GetByID(ctx, share.ResourceID, share.UserID)
	if err != nil || file.ParentFolderID == nil {
		return false
	}
	_, ok := folderIDs[*file.ParentFolderID]
	return ok
}
