package adminpolicyservice

import (
	"context"

	"github.com/leancodebox/GooseForum/app/models/forum/adminwrite"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/permission"
)

var ErrNoUsableAdministrator = adminwrite.ErrNoUsableAdministrator

func SaveSecuritySettings(settings pageConfig.SecurityAndRegistration) error {
	err := adminwrite.SaveSecuritySettings(settings, permission.Admin.Id())
	if err == nil {
		return hotdataserve.PageConfigsChanged(context.Background())
	}
	return err
}
