package datamigration

import (
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"gorm.io/gorm/clause"
)

func EnsureDefaultData() error {
	db := dbconnect.Connect()
	seed := category.Entity{Name: "GooseForum", Desc: "🦢 大鹅栖息地 | 自由漫谈的江湖茶馆"}
	if err := db.Where("id = ?", 1).Attrs(seed).FirstOrCreate(&category.Entity{}).Error; err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pageConfig.Entity{
		PageType: pageConfig.FriendShipLinks,
		Config:   jsonopt.Encode(defaultconfig.GetDefaultFriendLinksConfig()),
	}).Error
}
