package service

import (
	"context"
	"fmt"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/scope"
)

type repositoryScopeResolver struct {
	ctx        context.Context
	repository dataScopeRepository
}

func (r repositoryScopeResolver) DescendantIDs(departmentID uint64) ([]uint64, error) {
	return r.repository.DepartmentDescendantIDs(r.ctx, departmentID)
}

type dataScopeRepository interface {
	RoleDataScopesByUserID(context.Context, uint64) ([]repository.RoleDataScope, error)
	DepartmentDescendantIDs(context.Context, uint64) ([]uint64, error)
}

func aggregateUserDataScope(ctx context.Context, repo dataScopeRepository, actor model.User) (scope.Constraint, error) {
	if actor.IsSuperAdmin {
		return scope.Constraint{All: true, UserID: actor.ID}, nil
	}
	roleScopes, err := repo.RoleDataScopesByUserID(ctx, actor.ID)
	if err != nil {
		return scope.Constraint{}, err
	}
	inputs := make([]scope.RoleScope, 0, len(roleScopes))
	for _, roleScope := range roleScopes {
		inputs = append(inputs, scope.RoleScope{Type: roleScope.Type, DepartmentIDs: roleScope.DepartmentIDs})
	}
	constraint, err := scope.Aggregate(
		actor.ID,
		actor.PrimaryDepartmentID,
		inputs,
		repositoryScopeResolver{ctx: ctx, repository: repo},
	)
	if err != nil {
		return scope.Constraint{}, fmt.Errorf("aggregate user data scope: %w", err)
	}
	return constraint, nil
}

func ensureRoleDataScopeAuthority(
	ctx context.Context,
	repo *repository.Repository,
	actor model.User,
	targetScope model.DataScope,
	targetDepartmentIDs []uint64,
) error {
	if actor.IsSuperAdmin {
		return nil
	}
	roleScopes, err := repo.RoleDataScopesByUserID(ctx, actor.ID)
	if err != nil {
		return err
	}
	canDepartment, canDepartmentChildren, canAll := false, false, false
	for _, roleScope := range roleScopes {
		switch roleScope.Type {
		case model.DataScopeAll:
			canAll = true
		case model.DataScopeDepartmentChild:
			canDepartmentChildren = true
			canDepartment = true
		case model.DataScopeDepartment:
			canDepartment = true
		}
	}
	switch targetScope {
	case model.DataScopeSelf:
		return nil
	case model.DataScopeAll:
		if canAll {
			return nil
		}
	case model.DataScopeDepartment:
		if canAll || canDepartment {
			return nil
		}
	case model.DataScopeDepartmentChild:
		if canAll || canDepartmentChildren {
			return nil
		}
	case model.DataScopeCustom:
		constraint, aggregateErr := aggregateUserDataScope(ctx, repo, actor)
		if aggregateErr != nil {
			return aggregateErr
		}
		if constraint.All {
			return nil
		}
		for _, departmentID := range uniqueUint64(targetDepartmentIDs) {
			if !containsUint64(constraint.DepartmentIDs, departmentID) {
				return ErrForbidden
			}
		}
		return nil
	}
	return ErrForbidden
}

func containsUint64(values []uint64, target uint64) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
