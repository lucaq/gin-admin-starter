package scope

import (
	"reflect"
	"testing"

	"gin-admin-api/internal/modules/system/model"
)

type resolverStub map[uint64][]uint64

func (r resolverStub) DescendantIDs(id uint64) ([]uint64, error) { return r[id], nil }

func TestAggregateDataScopes(t *testing.T) {
	constraint, err := Aggregate(9, 2, []RoleScope{
		{Type: model.DataScopeSelf},
		{Type: model.DataScopeDepartmentChild},
		{Type: model.DataScopeCustom, DepartmentIDs: []uint64{8, 2}},
	}, resolverStub{2: {3, 4}})
	if err != nil {
		t.Fatalf("Aggregate() error = %v", err)
	}
	if !constraint.Self || constraint.All || constraint.UserID != 9 {
		t.Fatalf("constraint = %+v", constraint)
	}
	if !reflect.DeepEqual(constraint.DepartmentIDs, []uint64{2, 3, 4, 8}) {
		t.Fatalf("DepartmentIDs = %v", constraint.DepartmentIDs)
	}
}

func TestAllScopeOverridesOthers(t *testing.T) {
	constraint, err := Aggregate(9, 2, []RoleScope{{Type: model.DataScopeSelf}, {Type: model.DataScopeAll}}, nil)
	if err != nil {
		t.Fatalf("Aggregate() error = %v", err)
	}
	if !constraint.All || constraint.UserID != 9 {
		t.Fatalf("constraint = %+v", constraint)
	}
}
