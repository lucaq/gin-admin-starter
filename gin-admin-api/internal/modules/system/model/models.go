package model

import "time"

type UserStatus string

const (
	UserStatusActive   UserStatus = "ACTIVE"
	UserStatusDisabled UserStatus = "DISABLED"
	UserStatusLocked   UserStatus = "LOCKED"
	UserStatusLeft     UserStatus = "LEFT"
)

type CommonStatus string

const (
	StatusEnabled  CommonStatus = "ENABLED"
	StatusDisabled CommonStatus = "DISABLED"
)

type DataScope string

const (
	DataScopeAll             DataScope = "ALL"
	DataScopeDepartment      DataScope = "DEPT"
	DataScopeDepartmentChild DataScope = "DEPT_AND_CHILDREN"
	DataScopeSelf            DataScope = "SELF"
	DataScopeCustom          DataScope = "CUSTOM"
)

type PermissionType string

const (
	PermissionDirectory PermissionType = "DIRECTORY"
	PermissionMenu      PermissionType = "MENU"
	PermissionAction    PermissionType = "ACTION"
)

type User struct {
	ID                  uint64     `gorm:"primaryKey"`
	Username            string     `gorm:"size:64;not null;uniqueIndex"`
	PasswordHash        string     `json:"-" gorm:"size:255;not null"`
	EditRevision        uint64     `gorm:"not null;default:1"`
	Nickname            string     `gorm:"size:64;not null"`
	Gender              string     `gorm:"size:16;not null;default:''"`
	Phone               string     `gorm:"size:32;not null;default:''"`
	Email               string     `gorm:"size:191;not null;default:''"`
	Avatar              string     `gorm:"size:500;not null;default:''"`
	PrimaryDepartmentID uint64     `gorm:"not null;index"`
	Status              UserStatus `gorm:"size:16;not null;index"`
	IsSuperAdmin        bool       `gorm:"not null;default:false"`
	FailedLoginCount    uint32     `gorm:"not null;default:0"`
	LockedUntil         *time.Time
	PasswordChangedAt   *time.Time
	MustChangePassword  bool   `gorm:"not null;default:true"`
	AuthVersion         uint64 `gorm:"not null;default:1"`
	LastLoginAt         *time.Time
	CreatedBy           *uint64
	UpdatedBy           *uint64
	CreatedAt           time.Time
	UpdatedAt           time.Time
	DeletedAt           *time.Time `gorm:"index"`
}

func (User) TableName() string { return "admin_users" }

type Department struct {
	ID        uint64 `gorm:"primaryKey"`
	ParentID  *uint64
	Code      string       `gorm:"size:64;not null;uniqueIndex"`
	Name      string       `gorm:"size:100;not null"`
	Sort      int          `gorm:"not null;default:0"`
	Status    CommonStatus `gorm:"size:16;not null;index"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Department) TableName() string { return "admin_departments" }

type Job struct {
	ID          uint64       `gorm:"primaryKey"`
	Code        string       `gorm:"size:64;not null;uniqueIndex"`
	Name        string       `gorm:"size:100;not null"`
	Sort        int          `gorm:"not null;default:0"`
	Status      CommonStatus `gorm:"size:16;not null;index"`
	Description string       `gorm:"size:500;not null;default:''"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (Job) TableName() string { return "admin_jobs" }

type DictionaryType struct {
	ID          uint64       `gorm:"primaryKey"`
	Code        string       `gorm:"size:64;not null;uniqueIndex"`
	Name        string       `gorm:"size:100;not null"`
	Status      CommonStatus `gorm:"size:16;not null;index"`
	IsSystem    bool         `gorm:"not null;default:false"`
	Description string       `gorm:"size:500;not null;default:''"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (DictionaryType) TableName() string { return "admin_dictionary_types" }

type DictionaryItem struct {
	ID          uint64       `gorm:"primaryKey"`
	TypeID      uint64       `gorm:"not null;index;uniqueIndex:uk_dictionary_item_value,priority:1"`
	Label       string       `gorm:"size:100;not null"`
	Value       string       `gorm:"size:100;not null;uniqueIndex:uk_dictionary_item_value,priority:2"`
	Sort        int          `gorm:"not null;default:0"`
	Color       string       `gorm:"size:32;not null;default:''"`
	IsDefault   bool         `gorm:"not null;default:false"`
	Status      CommonStatus `gorm:"size:16;not null;index"`
	Description string       `gorm:"size:500;not null;default:''"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (DictionaryItem) TableName() string { return "admin_dictionary_items" }

type Role struct {
	ID          uint64       `gorm:"primaryKey"`
	Code        string       `gorm:"size:64;not null;uniqueIndex"`
	Name        string       `gorm:"size:100;not null"`
	Level       uint32       `gorm:"not null;index"`
	DataScope   DataScope    `gorm:"size:32;not null"`
	Status      CommonStatus `gorm:"size:16;not null;index"`
	IsSystem    bool         `gorm:"not null;default:false"`
	Description string       `gorm:"size:500;not null;default:''"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (Role) TableName() string { return "admin_roles" }

type PermissionNode struct {
	ID             uint64 `gorm:"primaryKey"`
	ParentID       *uint64
	Type           PermissionType `gorm:"size:16;not null;index"`
	Title          string         `gorm:"size:100;not null"`
	PermissionCode *string        `gorm:"size:100;uniqueIndex"`
	RouteName      *string        `gorm:"size:100;uniqueIndex"`
	Path           string         `gorm:"size:255;not null;default:''"`
	ComponentKey   string         `gorm:"size:100;not null;default:''"`
	Redirect       string         `gorm:"size:255;not null;default:''"`
	Icon           string         `gorm:"size:100;not null;default:''"`
	Sort           int            `gorm:"not null;default:0"`
	Hidden         bool           `gorm:"not null;default:false"`
	Cache          bool           `gorm:"not null;default:false"`
	Status         CommonStatus   `gorm:"size:16;not null;index"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (PermissionNode) TableName() string { return "admin_permission_nodes" }

type UserRole struct {
	UserID uint64 `gorm:"primaryKey"`
	RoleID uint64 `gorm:"primaryKey"`
}

func (UserRole) TableName() string { return "admin_user_roles" }

type UserJob struct {
	UserID uint64 `gorm:"primaryKey"`
	JobID  uint64 `gorm:"primaryKey"`
}

func (UserJob) TableName() string { return "admin_user_jobs" }

type RolePermission struct {
	RoleID           uint64 `gorm:"primaryKey"`
	PermissionNodeID uint64 `gorm:"primaryKey"`
}

func (RolePermission) TableName() string { return "admin_role_permissions" }

type RoleScopeDepartment struct {
	RoleID       uint64 `gorm:"primaryKey"`
	DepartmentID uint64 `gorm:"primaryKey"`
}

func (RoleScopeDepartment) TableName() string { return "admin_role_scope_departments" }

type Session struct {
	ID               string `gorm:"size:36;primaryKey"`
	FamilyID         string `gorm:"size:36;not null;index"`
	UserID           uint64 `gorm:"not null;index"`
	RefreshTokenHash string `json:"-" gorm:"size:64;not null;uniqueIndex"`
	AuthVersion      uint64 `gorm:"not null"`
	Device           string `gorm:"size:255;not null;default:''"`
	IPAddress        string `gorm:"size:64;not null;default:''"`
	UserAgent        string `gorm:"size:500;not null;default:''"`
	ExpiresAt        time.Time
	LastSeenAt       time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

func (Session) TableName() string { return "admin_sessions" }

type LoginLog struct {
	ID        uint64 `gorm:"primaryKey"`
	UserID    *uint64
	Username  string `gorm:"size:64;not null;index"`
	IPAddress string `gorm:"size:64;not null;default:''"`
	Location  string `gorm:"size:255;not null;default:''"`
	Device    string `gorm:"size:255;not null;default:''"`
	Status    string `gorm:"size:16;not null;index"`
	Message   string `gorm:"size:255;not null;default:''"`
	CreatedAt time.Time
}

func (LoginLog) TableName() string { return "admin_login_logs" }

type OperationLog struct {
	ID           uint64 `gorm:"primaryKey"`
	RequestID    string `gorm:"size:128;not null;index"`
	OperatorID   *uint64
	OperatorName string       `gorm:"size:64;not null;default:''"`
	Action       string       `gorm:"size:100;not null;index"`
	ResourceType string       `gorm:"size:100;not null;default:''"`
	ResourceID   string       `gorm:"size:100;not null;default:''"`
	Method       string       `gorm:"size:16;not null"`
	Route        string       `gorm:"size:255;not null"`
	IPAddress    string       `gorm:"size:64;not null;default:''"`
	Result       string       `gorm:"size:16;not null;index"`
	BeforeJSON   JSONDocument `gorm:"type:json"`
	AfterJSON    JSONDocument `gorm:"type:json"`
	Reason       string       `gorm:"size:500;not null;default:''"`
	CreatedAt    time.Time
}

func (OperationLog) TableName() string { return "admin_operation_logs" }
