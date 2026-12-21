package authorization

import (
	"errors"
	"fmt"
	"strings"
)

type Permission uint8

const (
	PermissionRead Permission = 1 << iota
	PermissionDownload
	PermissionWrite
	PermissionShare
	PermissionManage

	PermissionAll = PermissionRead | PermissionDownload | PermissionWrite | PermissionShare | PermissionManage
)

var ErrUnknownPermission = errors.New("unknown album permission")

var permissionOrder = []struct {
	value Permission
	name  string
}{
	{PermissionRead, "read"},
	{PermissionDownload, "download"},
	{PermissionWrite, "write"},
	{PermissionShare, "share"},
	{PermissionManage, "manage"},
}

func ParsePermissions(names []string) (Permission, error) {
	var result Permission
	for _, name := range names {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "read":
			result |= PermissionRead
		case "download":
			result |= PermissionDownload
		case "write":
			result |= PermissionWrite
		case "share":
			result |= PermissionShare
		case "manage":
			result |= PermissionManage
		default:
			return 0, fmt.Errorf("%w: %q", ErrUnknownPermission, name)
		}
	}
	return result, nil
}

func (p Permission) Names() []string {
	names := make([]string, 0, len(permissionOrder))
	for _, item := range permissionOrder {
		if p&item.value != 0 {
			names = append(names, item.name)
		}
	}
	return names
}

func (p Permission) Has(need Permission) bool {
	if need == 0 || !need.Valid() {
		return false
	}
	return p&need == need
}

func (p Permission) Valid() bool {
	return p != 0 && p&^PermissionAll == 0
}
