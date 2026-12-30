package adminpolicyservice

import (
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/service/permission"
)

type Snapshot struct {
	AdminRoleIDs             []uint64
	EmailVerificationEnabled bool
}

// ReadSnapshot is for read-only checks. Policy writes check again inside adminwrite.
func ReadSnapshot() (Snapshot, error) {
	adminRoles, err := rolePermissionRs.RolesWithPermission(permission.Admin.Id())
	if err != nil {
		return Snapshot{}, err
	}
	settings, err := pageConfig.SecuritySettingsForPolicy(defaultconfig.GetDefaultSecuritySettingsConfig())
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{AdminRoleIDs: adminRoles, EmailVerificationEnabled: settings.EnableEmailVerification}, nil
}
