package models

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	Name      string     `json:"name" db:"name"`
	Email     string     `json:"email" db:"email"`
	Gender    string     `json:"gender" db:"gender"`
	BirthDate *time.Time `json:"birth_date" db:"birth_date"`
	DeletedAt *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}

type PaginatedResponse struct {
	Data       []User `json:"data"`
	TotalCount int    `json:"totalCount"`
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type FilterOptions struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Email          string     `json:"email"`
	Gender         string     `json:"gender"`
	BirthDate      *time.Time `json:"birth_date"`
	IncludeDeleted bool       `json:"include_deleted"`
}

type SortOptions struct {
	Field     string `json:"field"`
	Direction string `json:"direction"` // ASC or DESC
}

type FriendRecommendation struct {
	User          User `json:"user"`
	MutualFriends int  `json:"mutual_friends"`
}
