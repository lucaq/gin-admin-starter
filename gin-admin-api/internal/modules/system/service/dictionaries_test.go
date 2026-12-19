package service

import (
	"context"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

func newDictionaryServiceFixture(t *testing.T) (*DictionaryService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, dbErr := db.DB(); dbErr != nil {
		t.Fatal(dbErr)
	} else {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(&model.DictionaryType{}, &model.DictionaryItem{}); err != nil {
		t.Fatal(err)
	}
	return NewDictionaryService(repository.New(db)), db
}

func TestDictionaryLifecycleAndActiveLookup(t *testing.T) {
	service, _ := newDictionaryServiceFixture(t)
	ctx := context.Background()
	dictionaryType, err := service.CreateType(ctx, DictionaryTypeInput{
		Code: "order_source", Name: "订单来源", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.CreateItem(ctx, dictionaryType.ID, DictionaryItemInput{
		Label: "微信", Value: "wechat", Sort: 20, Color: "#07C160", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateItem(ctx, dictionaryType.ID, DictionaryItemInput{
		Label: "线下", Value: "offline", Sort: 10, Default: true, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	items, err := service.ActiveItems(ctx, "order_source")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != second.ID || items[1].ID != first.ID || !items[0].Default {
		t.Fatalf("items = %+v", items)
	}
	enabled, err := service.ValueEnabled(ctx, "order_source", "wechat")
	if err != nil || !enabled {
		t.Fatalf("ValueEnabled() = %t, %v", enabled, err)
	}
}

func TestDictionaryRejectsDuplicateValueAndDeletingTypeWithItems(t *testing.T) {
	service, _ := newDictionaryServiceFixture(t)
	ctx := context.Background()
	dictionaryType, err := service.CreateType(ctx, DictionaryTypeInput{Code: "customer_level", Name: "客户等级", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	input := DictionaryItemInput{Label: "普通", Value: "normal", Enabled: true}
	if _, err := service.CreateItem(ctx, dictionaryType.ID, input); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateItem(ctx, dictionaryType.ID, input); !errors.Is(err, ErrDictionaryConflict) {
		t.Fatalf("duplicate error = %v", err)
	}
	if err := service.DeleteType(ctx, dictionaryType.ID); !errors.Is(err, ErrDictionaryReferenced) {
		t.Fatalf("delete type error = %v", err)
	}
}

func TestSystemDictionaryIsProtected(t *testing.T) {
	service, db := newDictionaryServiceFixture(t)
	item := model.DictionaryType{Code: "sys_user_gender", Name: "用户性别", Status: model.StatusEnabled, IsSystem: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteType(context.Background(), item.ID); !errors.Is(err, ErrSystemDictionaryProtected) {
		t.Fatalf("delete error = %v", err)
	}
	_, err := service.UpdateType(context.Background(), item.ID, DictionaryTypeInput{Code: item.Code, Name: item.Name, Enabled: false})
	if !errors.Is(err, ErrSystemDictionaryProtected) {
		t.Fatalf("disable error = %v", err)
	}
}

func TestRequiredSystemDictionaryItemsAreProtected(t *testing.T) {
	service, db := newDictionaryServiceFixture(t)
	dictionaryType := model.DictionaryType{Code: "sys_user_gender", Name: "用户性别", Status: model.StatusEnabled, IsSystem: true}
	if err := db.Create(&dictionaryType).Error; err != nil {
		t.Fatal(err)
	}
	item := model.DictionaryItem{TypeID: dictionaryType.ID, Label: "男", Value: "男", Status: model.StatusEnabled}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := service.DeleteItem(ctx, item.ID); !errors.Is(err, ErrSystemDictionaryProtected) {
		t.Fatalf("delete item error = %v", err)
	}
	_, err := service.UpdateItem(ctx, item.ID, DictionaryItemInput{Label: "男", Value: "male", Enabled: true})
	if !errors.Is(err, ErrSystemDictionaryProtected) {
		t.Fatalf("change item value error = %v", err)
	}
	_, err = service.UpdateItem(ctx, item.ID, DictionaryItemInput{Label: "男性", Value: "男", Enabled: true})
	if err != nil {
		t.Fatalf("change item label: %v", err)
	}
}

func TestDictionaryValidatesCodeColorAndImmutableCode(t *testing.T) {
	service, _ := newDictionaryServiceFixture(t)
	ctx := context.Background()
	if _, err := service.CreateType(ctx, DictionaryTypeInput{Code: "Bad Code", Name: "坏字典", Enabled: true}); !errors.Is(err, ErrDictionaryValidation) {
		t.Fatalf("invalid code error = %v", err)
	}
	dictionaryType, err := service.CreateType(ctx, DictionaryTypeInput{Code: "notice_type", Name: "通知类型", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateItem(ctx, dictionaryType.ID, DictionaryItemInput{Label: "系统", Value: "system", Color: "red", Enabled: true}); !errors.Is(err, ErrDictionaryValidation) {
		t.Fatalf("invalid color error = %v", err)
	}
	_, err = service.UpdateType(ctx, dictionaryType.ID, DictionaryTypeInput{Code: "other", Name: dictionaryType.Name, Enabled: true})
	if !errors.Is(err, ErrDictionaryCodeImmutable) {
		t.Fatalf("immutable code error = %v", err)
	}
}

func TestUserGenderUsesEnabledDictionaryValues(t *testing.T) {
	_, db := newDictionaryServiceFixture(t)
	dictionaryType := model.DictionaryType{Code: "sys_user_gender", Name: "用户性别", Status: model.StatusEnabled, IsSystem: true}
	if err := db.Create(&dictionaryType).Error; err != nil {
		t.Fatal(err)
	}
	item := model.DictionaryItem{TypeID: dictionaryType.ID, Label: "自定义", Value: "自定义", Status: model.StatusEnabled}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	userService := NewUserService(repository.New(db), 10, nil)
	if err := userService.validateGender(context.Background(), "自定义"); err != nil {
		t.Fatalf("enabled dictionary value rejected: %v", err)
	}
	if err := userService.validateGender(context.Background(), "不存在"); !errors.Is(err, ErrUserValidation) {
		t.Fatalf("unknown dictionary value error = %v", err)
	}
}
