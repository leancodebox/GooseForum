package userPoints

import (
	"errors"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/pointsRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
)

func TestRewardLedgerRollback(t *testing.T) {
	db := dbconnect.Connect()
	models := []any{&Entity{}, &users.EntityComplete{}, &pointsRecord.Entity{}}
	if err := db.Migrator().DropTable(models...); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatal(err)
	}
	user := users.EntityComplete{Id: 1, Username: "one"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	initial := pointsRecord.Entity{UserId: 1, Action: "init", PointsChange: 100}
	reward := pointsRecord.Entity{UserId: 1, Action: "topic_published", SourceID: new(uint64(1)), PointsChange: 10}
	if !errors.Is(Reward(reward), gorm.ErrRecordNotFound) {
		t.Fatal("rewarded missing balance")
	}
	failed := errors.New("ledger failure")
	fail := true
	if err := db.Callback().Create().Before("gorm:create").Register("test:ledger", func(tx *gorm.DB) {
		if fail && tx.Statement.Table == "points_record" {
			tx.AddError(failed)
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Create().Remove("test:ledger")
	if !errors.Is(Initialize(initial), failed) {
		t.Fatal("missing initialization error")
	}
	fail = false
	for range 2 {
		if err := Initialize(initial); err != nil {
			t.Fatal(err)
		}
	}
	fail = true
	if !errors.Is(Reward(reward), failed) {
		t.Fatal("missing reward error")
	}
	fail = false
	for range 2 {
		if err := Reward(reward); err != nil {
			t.Fatal(err)
		}
	}
	conflict := reward
	conflict.PointsChange++
	if err := Reward(conflict); err == nil {
		t.Fatal("accepted conflicting amount for the same source")
	}
	var balance Entity
	if err := db.First(&balance, 1).Error; err != nil {
		t.Fatal(err)
	}
	var records []pointsRecord.Entity
	if err := db.Order("id").Find(&records).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&user, 1).Error; err != nil {
		t.Fatal(err)
	}
	if balance.CurrentPoints != 110 || user.Prestige != 10 || len(records) != 2 || records[0].Action != initial.Action || records[1].Action != reward.Action {
		t.Fatalf("balance=%+v prestige=%d ledger=%+v", balance, user.Prestige, records)
	}
}
