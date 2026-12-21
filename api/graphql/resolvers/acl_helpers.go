package resolvers

import (
	"context"
	"errors"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
)

func (r *Resolver) ACL(ctx context.Context) *authorization.Service {
	return authorization.NewService(r.DB(ctx))
}

func (r *Resolver) CanReadAlbum(ctx context.Context, albumID int) (bool, error) {
	user := auth.UserFromContext(ctx)
	if user == nil {
		return false, nil
	}
	return r.ACL(ctx).Can(user, albumID, authorization.PermissionRead)
}

func (r *Resolver) CanReadMediaObject(ctx context.Context, media *models.Media) (bool, error) {
	return r.canReadMedia(ctx, media)
}

func shareStateFromAccess(access *models.ShareAccess) *authorization.ShareAccessState {
	if access == nil {
		return nil
	}
	return &authorization.ShareAccessState{
		Token:        access.Token,
		Owner:        access.Owner,
		ScopeAlbumID: access.ScopeAlbumID,
	}
}

func shareAccessFromState(state *authorization.ShareAccessState) *models.ShareAccess {
	if state == nil {
		return nil
	}
	return &models.ShareAccess{
		Token:        state.Token,
		Owner:        state.Owner,
		ScopeAlbumID: state.ScopeAlbumID,
	}
}

func (r *Resolver) canShareAlbum(ctx context.Context, access *models.ShareAccess, albumID int) (bool, error) {
	return r.ACL(ctx).CanShareToken(shareStateFromAccess(access), albumID, nil, authorization.PermissionRead)
}

func (r *Resolver) canShareMedia(ctx context.Context, access *models.ShareAccess, media *models.Media, perm authorization.Permission) (bool, error) {
	if media == nil {
		return false, nil
	}
	return r.ACL(ctx).CanShareToken(shareStateFromAccess(access), media.AlbumID, &media.ID, perm)
}

func (r *Resolver) canReadMedia(ctx context.Context, media *models.Media) (bool, error) {
	if media == nil {
		return false, nil
	}
	if media.ShareAccess != nil {
		return r.canShareMedia(ctx, media.ShareAccess, media, authorization.PermissionRead)
	}
	user := auth.UserFromContext(ctx)
	if user == nil {
		return false, nil
	}
	return r.ACL(ctx).CanMedia(user, media, authorization.PermissionRead)
}

func (r *Resolver) canDownloadMedia(ctx context.Context, media *models.Media) (bool, error) {
	if media == nil {
		return false, nil
	}
	if media.ShareAccess != nil {
		return r.canShareMedia(ctx, media.ShareAccess, media, authorization.PermissionDownload)
	}
	user := auth.UserFromContext(ctx)
	if user == nil {
		return false, nil
	}
	return r.ACL(ctx).CanMedia(user, media, authorization.PermissionDownload)
}

func forbiddenError() error {
	return errors.New("forbidden")
}

func requireAdminResolver(ctx context.Context) error {
	user := auth.UserFromContext(ctx)
	if user == nil || !user.Admin {
		return errors.New("user must be admin")
	}
	return nil
}

func permissionFromGraphQL(perms []models.AlbumPermission) (authorization.Permission, error) {
	names := make([]string, 0, len(perms))
	for _, perm := range perms {
		names = append(names, string(perm))
	}
	return authorization.ParsePermissions(names)
}

func permissionNames(perm authorization.Permission) []models.AlbumPermission {
	names := perm.Names()
	result := make([]models.AlbumPermission, 0, len(names))
	for _, name := range names {
		result = append(result, models.AlbumPermission(name))
	}
	return result
}

func cloneIntPtr(value *int) *int {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func decisionsToGraphQL(decisions []authorization.Decision) []*models.EffectiveAlbumPermission {
	result := make([]*models.EffectiveAlbumPermission, 0, len(decisions))
	for _, decision := range decisions {
		permissionNames := decision.Permission.Names()
		if len(permissionNames) == 0 {
			continue
		}
		var groupName *string
		if decision.GroupName != "" {
			name := decision.GroupName
			groupName = &name
		}
		result = append(result, &models.EffectiveAlbumPermission{
			Permission:  models.AlbumPermission(permissionNames[0]),
			Allowed:     decision.Allowed,
			Source:      string(decision.Source),
			RuleID:      cloneIntPtr(decision.RuleID),
			GroupID:     cloneIntPtr(decision.GroupID),
			GroupName:   groupName,
			RuleAlbumID: cloneIntPtr(decision.RuleAlbumID),
			Inherited:   decision.Inherited,
		})
	}
	return result
}

func shareValidationError(err error) error {
	if errors.Is(err, authorization.ErrShareExpired) {
		return errors.New("share expired")
	}
	return errors.New("share not found")
}

func sharePassword(password *string) string {
	if password == nil {
		return ""
	}
	return *password
}
