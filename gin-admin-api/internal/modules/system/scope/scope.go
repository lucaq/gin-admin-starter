package scope

import (
	"errors"
	"slices"

	"gin-admin-api/internal/modules/system/model"
)

type RoleScope struct {
	Type          model.DataScope
	DepartmentIDs []uint64
}

type Constraint struct {
	All           bool
	Self          bool
	UserID        uint64
	DepartmentIDs []uint64
}

type DescendantResolver interface {
	DescendantIDs(departmentID uint64) ([]uint64, error)
}

func Aggregate(userID, departmentID uint64, scopes []RoleScope, resolver DescendantResolver) (Constraint, error) {
	result := Constraint{UserID: userID}
	departmentSet := make(map[uint64]struct{})
	for _, roleScope := range scopes {
		switch roleScope.Type {
		case model.DataScopeAll:
			return Constraint{All: true, UserID: userID}, nil
		case model.DataScopeDepartment:
			departmentSet[departmentID] = struct{}{}
		case model.DataScopeDepartmentChild:
			departmentSet[departmentID] = struct{}{}
			if resolver == nil {
				return Constraint{}, errors.New("department descendant resolver is required")
			}
			descendants, err := resolver.DescendantIDs(departmentID)
			if err != nil {
				return Constraint{}, err
			}
			for _, id := range descendants {
				departmentSet[id] = struct{}{}
			}
		case model.DataScopeCustom:
			for _, id := range roleScope.DepartmentIDs {
				departmentSet[id] = struct{}{}
			}
		case model.DataScopeSelf:
			result.Self = true
		default:
			return Constraint{}, errors.New("unsupported data scope")
		}
	}
	result.DepartmentIDs = make([]uint64, 0, len(departmentSet))
	for id := range departmentSet {
		result.DepartmentIDs = append(result.DepartmentIDs, id)
	}
	slices.Sort(result.DepartmentIDs)
	return result, nil
}
