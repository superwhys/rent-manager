package mysql

import (
	"errors"
	"testing"

	appcore "github.com/superwhys/rent-manager/internal/app"
	appmeteritem "github.com/superwhys/rent-manager/internal/app/meteritem"
	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

func TestMeterItemRemovalAndRemark(t *testing.T) {
	db, ctx, target, _, cmd := tenantFixture(t)
	owner, _ := appcore.AccountIDFromContext(ctx)
	repo := NewMeterItemRepository(db)
	svc := appmeteritem.NewService(repo, nil, nil)
	item, err := svc.CreateMeterItem(
		ctx,
		&appmeteritem.CreateMeterItemCommand{Code: "水费", Unit: "吨", Remark: new("原备注")},
	)
	if err != nil {
		t.Fatal(err)
	}
	edit := &appmeteritem.UpdateMeterItemCommand{MeterItemID: item.ID, Code: "水费", Unit: "吨"}
	current, err := svc.UpdateMeterItem(ctx, edit)
	if err != nil || current.Remark == nil || *current.Remark != "原备注" {
		t.Fatalf("preserve=%+v %v", current, err)
	}
	edit.Remark = new(" ")
	current, err = svc.UpdateMeterItem(ctx, edit)
	if err != nil || current.Remark == nil || *current.Remark != "" {
		t.Fatalf("clear=%+v %v", current, err)
	}
	if err := svc.DeleteMeterItem(
		appcore.SetAccountIDToContext(ctx, target),
		item.ID,
	); !errors.Is(
		err,
		domainmeteritem.ErrNotFound,
	) {
		t.Fatal(err)
	}
	for _, binding := range []any{&models.UnitMeterItem{MeterItemID: item.ID, UnitID: cmd.UnitID}, &models.RoomMeterItem{MeterItemID: item.ID, RoomID: cmd.RoomID}} {
		if err := db.Create(binding).Error; err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteMeterItem(ctx, item.ID); !errors.Is(err, domainmeteritem.ErrInUse) {
			t.Fatal(err)
		}
		if err := db.Delete(binding).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.DeleteMeterItem(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, owner, item.ID); !errors.Is(err, domainmeteritem.ErrNotFound) {
		t.Fatal(err)
	}
	system := createUnitTestMeterItem(t, query.Use(db), owner, "系统")
	if err := db.Model(system).Update("is_system", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteMeterItem(ctx, system.ID); !errors.Is(err, domainmeteritem.ErrSystemItem) {
		t.Fatal(err)
	}
}
