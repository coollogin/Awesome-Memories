package authorization

import (
	"errors"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

type DecisionSource string

const (
	SourceAnonymous   DecisionSource = "anonymous"
	SourceDefaultDeny DecisionSource = "default_deny"
	SourceSystemAdmin DecisionSource = "system_admin"
	SourceLegacyOwner DecisionSource = "legacy_owner"
	SourceDirect      DecisionSource = "direct"
	SourceGroup       DecisionSource = "group"
)

type Decision struct {
	Permission  Permission
	Allowed     bool
	Source      DecisionSource
	RuleID      *int
	GroupID     *int
	GroupName   string
	RuleAlbumID *int
	Inherited   bool
}

type AlbumAccessDecision struct {
	AlbumID  int
	Decision Decision
}

type Service struct {
	DB *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{DB: db}
}

type groupRuleRow struct {
	ID        int
	AlbumID   int
	GroupID   int
	AllowMask int
	DenyMask  int
	GroupName string
}

type pathNode struct {
	AlbumID    int
	Direct     *models.AlbumACLEntry
	Legacy     bool
	GroupRules []groupRuleRow
}

func withRuleAlbum(decision Decision, albumID, targetAlbumID int) Decision {
	ruleAlbumID := albumID
	decision.RuleAlbumID = &ruleAlbumID
	decision.Inherited = albumID != targetAlbumID
	return decision
}

func decideGroupRules(rules []groupRuleRow, perm Permission) (groupRuleRow, bool, bool) {
	var allowRule *groupRuleRow
	for i := range rules {
		rule := &rules[i]
		if Permission(rule.DenyMask)&perm != 0 {
			return *rule, false, true
		}
		if allowRule == nil && Permission(rule.AllowMask)&perm != 0 {
			allowRule = rule
		}
	}
	if allowRule != nil {
		return *allowRule, true, true
	}
	return groupRuleRow{}, false, false
}

func groupRuleDecision(rule groupRuleRow, perm Permission, allowed bool) Decision {
	ruleID := rule.ID
	groupID := rule.GroupID
	return Decision{
		Permission: perm,
		Allowed:    allowed,
		Source:     SourceGroup,
		RuleID:     &ruleID,
		GroupID:    &groupID,
		GroupName:  rule.GroupName,
	}
}

func (n pathNode) decide(perm Permission, targetAlbumID int) (Decision, bool) {
	if n.Direct != nil {
		mask := Permission(n.Direct.AllowMask | n.Direct.DenyMask)
		if mask&perm != 0 {
			ruleID := n.Direct.ID
			decision := Decision{
				Permission: perm,
				Allowed:    Permission(n.Direct.DenyMask)&perm == 0,
				Source:     SourceDirect,
				RuleID:     &ruleID,
			}
			return withRuleAlbum(decision, n.AlbumID, targetAlbumID), true
		}
	}
	if n.Legacy {
		decision := Decision{Permission: perm, Allowed: true, Source: SourceLegacyOwner}
		return withRuleAlbum(decision, n.AlbumID, targetAlbumID), true
	}
	if rule, allowed, decided := decideGroupRules(n.GroupRules, perm); decided {
		decision := withRuleAlbum(groupRuleDecision(rule, perm, allowed), n.AlbumID, targetAlbumID)
		return decision, true
	}
	return Decision{}, false
}

func evaluatePath(nodes []pathNode, perm Permission, targetAlbumID int) Decision {
	for _, node := range nodes {
		if decision, decided := node.decide(perm, targetAlbumID); decided {
			return decision
		}
	}
	return Decision{Permission: perm, Allowed: false, Source: SourceDefaultDeny}
}

func (s *Service) loadGroupIDs(userID int) ([]int, error) {
	groupIDs := make([]int, 0)
	err := s.DB.Model(&models.GroupMember{}).
		Where("user_id = ?", userID).
		Order("group_id ASC").
		Pluck("group_id", &groupIDs).Error
	return groupIDs, err
}

func (s *Service) loadGroupRules(albumIDs, groupIDs []int) ([]groupRuleRow, error) {
	rules := make([]groupRuleRow, 0)
	if len(albumIDs) == 0 || len(groupIDs) == 0 {
		return rules, nil
	}
	err := s.DB.Table("album_acl_entries").
		Select("album_acl_entries.id AS id, album_acl_entries.album_id AS album_id, album_acl_entries.group_id AS group_id, album_acl_entries.allow_mask AS allow_mask, album_acl_entries.deny_mask AS deny_mask, groups.name AS group_name").
		Joins("JOIN groups ON groups.id = album_acl_entries.group_id").
		Where("album_acl_entries.album_id IN ? AND album_acl_entries.group_id IN ?", albumIDs, groupIDs).
		Order("album_acl_entries.id ASC").
		Scan(&rules).Error
	return rules, err
}

func (s *Service) loadPathNodes(user *models.User, albumID int) ([]pathNode, error) {
	visited := map[int]bool{}
	albumIDs := make([]int, 0, 8)
	current := albumID
	for current != 0 {
		if visited[current] {
			break
		}
		visited[current] = true

		var row struct {
			ID            int
			ParentAlbumID *int
		}
		err := s.DB.Model(&models.Album{}).
			Select("id", "parent_album_id").
			Where("id = ?", current).
			Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if len(albumIDs) == 0 {
				return nil, nil
			}
			break
		}
		if err != nil {
			return nil, err
		}
		albumIDs = append(albumIDs, row.ID)
		if row.ParentAlbumID == nil {
			break
		}
		current = *row.ParentAlbumID
	}
	if len(albumIDs) == 0 {
		return nil, nil
	}

	entries := make([]models.AlbumACLEntry, 0)
	err := s.DB.Where("album_id IN ? AND user_id = ?", albumIDs, user.ID).Find(&entries).Error
	if err != nil {
		return nil, err
	}
	entryByAlbum := make(map[int]*models.AlbumACLEntry, len(entries))
	for i := range entries {
		entryByAlbum[entries[i].AlbumID] = &entries[i]
	}

	legacyIDs := make([]int, 0)
	err = s.DB.Table("user_albums").
		Where("user_id = ? AND album_id IN ?", user.ID, albumIDs).
		Pluck("album_id", &legacyIDs).Error
	if err != nil {
		return nil, err
	}
	legacySet := make(map[int]bool, len(legacyIDs))
	for _, id := range legacyIDs {
		legacySet[id] = true
	}

	groupIDs, err := s.loadGroupIDs(user.ID)
	if err != nil {
		return nil, err
	}
	groupRules, err := s.loadGroupRules(albumIDs, groupIDs)
	if err != nil {
		return nil, err
	}
	groupRulesByAlbum := make(map[int][]groupRuleRow, len(groupRules))
	for _, rule := range groupRules {
		groupRulesByAlbum[rule.AlbumID] = append(groupRulesByAlbum[rule.AlbumID], rule)
	}

	nodes := make([]pathNode, 0, len(albumIDs))
	for _, id := range albumIDs {
		nodes = append(nodes, pathNode{
			AlbumID:    id,
			Direct:     entryByAlbum[id],
			Legacy:     legacySet[id],
			GroupRules: groupRulesByAlbum[id],
		})
	}
	return nodes, nil
}

func (s *Service) Decide(user *models.User, albumID int, perm Permission) (Decision, error) {
	if !perm.Valid() {
		return Decision{Permission: perm}, ErrUnknownPermission
	}
	if user == nil {
		return Decision{Permission: perm, Allowed: false, Source: SourceAnonymous}, nil
	}
	if user.Admin {
		return Decision{Permission: perm, Allowed: true, Source: SourceSystemAdmin}, nil
	}

	nodes, err := s.loadPathNodes(user, albumID)
	if err != nil {
		return Decision{Permission: perm, Allowed: false, Source: SourceDefaultDeny}, err
	}
	return evaluatePath(nodes, perm, albumID), nil
}

func (s *Service) Can(user *models.User, albumID int, perm Permission) (bool, error) {
	decision, err := s.Decide(user, albumID, perm)
	if err != nil {
		return false, err
	}
	return decision.Allowed, nil
}

func (s *Service) CanMedia(user *models.User, media *models.Media, perm Permission) (bool, error) {
	if media == nil {
		return false, nil
	}
	albumID := media.AlbumID
	if albumID == 0 && media.ID != 0 {
		var loaded models.Media
		err := s.DB.Select("id", "album_id").First(&loaded, media.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		albumID = loaded.AlbumID
	}
	if albumID == 0 {
		return false, nil
	}
	return s.Can(user, albumID, perm)
}

func (s *Service) Effective(user *models.User, albumID int) ([]Decision, error) {
	if user == nil {
		decisions := make([]Decision, 0, len(permissionOrder))
		for _, item := range permissionOrder {
			decisions = append(decisions, Decision{Permission: item.value, Allowed: false, Source: SourceAnonymous})
		}
		return decisions, nil
	}
	if user.Admin {
		decisions := make([]Decision, 0, len(permissionOrder))
		for _, item := range permissionOrder {
			decisions = append(decisions, Decision{Permission: item.value, Allowed: true, Source: SourceSystemAdmin})
		}
		return decisions, nil
	}

	nodes, err := s.loadPathNodes(user, albumID)
	if err != nil {
		return nil, err
	}
	decisions := make([]Decision, 0, len(permissionOrder))
	for _, item := range permissionOrder {
		decisions = append(decisions, evaluatePath(nodes, item.value, albumID))
	}
	return decisions, nil
}

type aclEntryState struct {
	allow Permission
	deny  Permission
	id    int
}

func (s *Service) allAlbumDecisions(user *models.User, perm Permission) ([]models.Album, map[int]Decision, error) {
	if !perm.Valid() {
		return nil, nil, ErrUnknownPermission
	}
	albums := make([]models.Album, 0)
	decisions := make(map[int]Decision)
	if user == nil {
		return albums, decisions, nil
	}
	if user.Admin {
		if err := s.DB.Model(&models.Album{}).Order("id ASC").Find(&albums).Error; err != nil {
			return nil, nil, err
		}
		for _, album := range albums {
			decisions[album.ID] = Decision{Permission: perm, Allowed: true, Source: SourceSystemAdmin}
		}
		return albums, decisions, nil
	}

	var all []models.Album
	// Select only columns needed to avoid loading large associations.
	if err := s.DB.Select("id", "parent_album_id", "title", "path", "path_hash", "cover_id", "created_at", "updated_at").
		Order("id ASC").Find(&all).Error; err != nil {
		return nil, nil, err
	}
	legacyIDs := make([]int, 0)
	if err := s.DB.Table("user_albums").Where("user_id = ?", user.ID).Pluck("album_id", &legacyIDs).Error; err != nil {
		return nil, nil, err
	}
	legacySet := make(map[int]bool, len(legacyIDs))
	for _, id := range legacyIDs {
		legacySet[id] = true
	}
	entries := make([]models.AlbumACLEntry, 0)
	if err := s.DB.Where("user_id = ?", user.ID).Find(&entries).Error; err != nil {
		return nil, nil, err
	}
	entryByAlbum := make(map[int]aclEntryState, len(entries))
	for _, entry := range entries {
		entryByAlbum[entry.AlbumID] = aclEntryState{
			allow: Permission(entry.AllowMask),
			deny:  Permission(entry.DenyMask),
			id:    entry.ID,
		}
	}
	groupIDs, err := s.loadGroupIDs(user.ID)
	if err != nil {
		return nil, nil, err
	}
	allAlbumIDs := make([]int, 0, len(all))
	for _, album := range all {
		allAlbumIDs = append(allAlbumIDs, album.ID)
	}
	groupRules, err := s.loadGroupRules(allAlbumIDs, groupIDs)
	if err != nil {
		return nil, nil, err
	}
	groupRulesByAlbum := make(map[int][]groupRuleRow, len(groupRules))
	for _, rule := range groupRules {
		groupRulesByAlbum[rule.AlbumID] = append(groupRulesByAlbum[rule.AlbumID], rule)
	}

	byID := make(map[int]models.Album, len(all))
	for _, album := range all {
		byID[album.ID] = album
	}
	memo := make(map[int]Decision, len(all))
	var resolve func(albumID int, visiting map[int]bool) Decision
	resolve = func(albumID int, visiting map[int]bool) Decision {
		if decision, ok := memo[albumID]; ok {
			return decision
		}
		album, exists := byID[albumID]
		if !exists {
			return Decision{Permission: perm, Allowed: false, Source: SourceDefaultDeny}
		}
		if visiting[albumID] {
			return Decision{Permission: perm, Allowed: false, Source: SourceDefaultDeny}
		}
		visiting[albumID] = true
		defer delete(visiting, albumID)

		var decision Decision
		decided := false
		if entry, ok := entryByAlbum[albumID]; ok {
			if (entry.allow|entry.deny)&perm != 0 {
				ruleID := entry.id
				ruleAlbumID := albumID
				if entry.deny&perm != 0 {
					decision = Decision{Permission: perm, Allowed: false, Source: SourceDirect, RuleID: &ruleID, RuleAlbumID: &ruleAlbumID}
				} else {
					decision = Decision{Permission: perm, Allowed: true, Source: SourceDirect, RuleID: &ruleID, RuleAlbumID: &ruleAlbumID}
				}
				decided = true
			}
		}
		if !decided && legacySet[albumID] {
			ruleAlbumID := albumID
			decision = Decision{Permission: perm, Allowed: true, Source: SourceLegacyOwner, RuleAlbumID: &ruleAlbumID}
			decided = true
		}
		if !decided {
			if rule, allowed, groupDecided := decideGroupRules(groupRulesByAlbum[albumID], perm); groupDecided {
				decision = groupRuleDecision(rule, perm, allowed)
				ruleAlbumID := albumID
				decision.RuleAlbumID = &ruleAlbumID
				decided = true
			}
		}
		if !decided {
			if album.ParentAlbumID != nil {
				decision = resolve(*album.ParentAlbumID, visiting)
			} else {
				decision = Decision{Permission: perm, Allowed: false, Source: SourceDefaultDeny}
			}
		}
		memo[albumID] = decision
		return decision
	}

	for _, album := range all {
		resolve(album.ID, map[int]bool{})
	}
	return all, memo, nil
}

func (s *Service) accessibleAlbums(user *models.User, perm Permission) ([]models.Album, error) {
	all, decisions, err := s.allAlbumDecisions(user, perm)
	if err != nil {
		return nil, err
	}
	albums := make([]models.Album, 0)
	for _, album := range all {
		if decisions[album.ID].Allowed {
			albums = append(albums, album)
		}
	}
	return albums, nil
}

func (s *Service) EffectiveAlbumAccess(user *models.User) ([]AlbumAccessDecision, error) {
	all, decisions, err := s.allAlbumDecisions(user, PermissionRead)
	if err != nil {
		return nil, err
	}
	result := make([]AlbumAccessDecision, 0, len(all))
	for _, album := range all {
		decision, ok := decisions[album.ID]
		if !ok || !decision.Allowed {
			continue
		}
		if decision.RuleAlbumID != nil {
			decision.Inherited = *decision.RuleAlbumID != album.ID
		} else {
			decision.Inherited = false
		}
		result = append(result, AlbumAccessDecision{AlbumID: album.ID, Decision: decision})
	}
	return result, nil
}

func (s *Service) AccessibleAlbumIDs(user *models.User, perm Permission) ([]int, error) {
	albums, err := s.accessibleAlbums(user, perm)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(albums))
	for _, album := range albums {
		ids = append(ids, album.ID)
	}
	return ids, nil
}

func (s *Service) AccessibleTopLevelAlbums(user *models.User, perm Permission) ([]models.Album, error) {
	albums, err := s.accessibleAlbums(user, perm)
	if err != nil {
		return nil, err
	}
	accessible := make(map[int]bool, len(albums))
	for _, album := range albums {
		accessible[album.ID] = true
	}
	roots := make([]models.Album, 0)
	for _, album := range albums {
		if album.ParentAlbumID == nil || !accessible[*album.ParentAlbumID] {
			roots = append(roots, album)
		}
	}
	return roots, nil
}

func (s *Service) RestrictMediaQuery(query *gorm.DB, user *models.User, perm Permission) *gorm.DB {
	if query == nil {
		return nil
	}
	if user == nil {
		return query.Where("1 = 0")
	}
	if user.Admin {
		return query
	}
	ids, err := s.AccessibleAlbumIDs(user, perm)
	if err != nil || len(ids) == 0 {
		return query.Where("1 = 0")
	}
	return query.Where("album_id IN ?", ids)
}
