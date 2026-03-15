package repository

import (
	"database/sql"
	"fmt"
	"strings"
	"user-pagination/models"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// GetPaginatedUsers with dynamic filtering and sorting
func (r *Repository) GetPaginatedUsers(page, pageSize int, filters models.FilterOptions, sortOptions []models.SortOptions) (*models.PaginatedResponse, error) {
	offset := (page - 1) * pageSize

	// Build WHERE clause dynamically
	whereClause, args := r.buildWhereClause(filters)

	// Build ORDER BY clause dynamically
	orderByClause := r.buildOrderByClause(sortOptions)

	// Count total records
	countQuery := fmt.Sprintf(`
        SELECT COUNT(*) 
        FROM users 
        %s
    `, whereClause)

	var totalCount int
	err := r.db.QueryRow(countQuery, args...).Scan(&totalCount)
	if err != nil {
		return nil, err
	}

	// Fetch paginated records
	query := fmt.Sprintf(`
        SELECT id, name, email, gender, birth_date, deleted_at
        FROM users 
        %s
        %s
        LIMIT $%d OFFSET $%d
    `, whereClause, orderByClause, len(args)+1, len(args)+2)

	// Add pagination parameters to args
	paginatedArgs := append(args, pageSize, offset)

	rows, err := r.db.Query(query, paginatedArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		var u models.User
		var birthDate sql.NullTime
		var deletedAt sql.NullTime

		err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Gender, &birthDate, &deletedAt)
		if err != nil {
			return nil, err
		}

		if birthDate.Valid {
			u.BirthDate = &birthDate.Time
		}
		if deletedAt.Valid {
			u.DeletedAt = &deletedAt.Time
		}

		users = append(users, u)
	}

	// Generate next cursor for cursor pagination
	var nextCursor string
	if len(users) == pageSize {
		lastUser := users[len(users)-1]
		nextCursor = fmt.Sprintf("%s_%s", lastUser.ID.String(), lastUser.Name)
	}

	return &models.PaginatedResponse{
		Data:       users,
		TotalCount: totalCount,
		Page:       page,
		PageSize:   pageSize,
		NextCursor: nextCursor,
	}, nil
}

// GetCommonFriends using single query with JOIN to avoid N+1
func (r *Repository) GetCommonFriends(userID1, userID2 uuid.UUID) ([]models.User, error) {
	query := `
        SELECT DISTINCT u.id, u.name, u.email, u.gender, u.birth_date, u.deleted_at
        FROM users u
        INNER JOIN user_friends uf1 ON u.id = uf1.friend_id AND uf1.user_id = $1
        INNER JOIN user_friends uf2 ON u.id = uf2.friend_id AND uf2.user_id = $2
        WHERE u.deleted_at IS NULL
        ORDER BY u.name
    `

	rows, err := r.db.Query(query, userID1, userID2)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var friends []models.User
	for rows.Next() {
		var u models.User
		var birthDate sql.NullTime
		var deletedAt sql.NullTime

		err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Gender, &birthDate, &deletedAt)
		if err != nil {
			return nil, err
		}

		if birthDate.Valid {
			u.BirthDate = &birthDate.Time
		}
		if deletedAt.Valid {
			u.DeletedAt = &deletedAt.Time
		}

		friends = append(friends, u)
	}

	return friends, nil
}

// GetFriendRecommendations - Advanced feature
func (r *Repository) GetFriendRecommendations(userID uuid.UUID) ([]models.FriendRecommendation, error) {
	query := `
        WITH user_friends_cte AS (
            SELECT friend_id FROM user_friends WHERE user_id = $1
        ),
        friends_of_friends AS (
            SELECT DISTINCT uf.friend_id, COUNT(*) as mutual_count
            FROM user_friends uf
            WHERE uf.user_id IN (SELECT friend_id FROM user_friends_cte)
                AND uf.friend_id != $1
                AND uf.friend_id NOT IN (SELECT friend_id FROM user_friends_cte)
            GROUP BY uf.friend_id
        )
        SELECT u.id, u.name, u.email, u.gender, u.birth_date, u.deleted_at, fof.mutual_count
        FROM users u
        INNER JOIN friends_of_friends fof ON u.id = fof.friend_id
        WHERE u.deleted_at IS NULL
        ORDER BY fof.mutual_count DESC, u.name
        LIMIT 10
    `

	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recommendations []models.FriendRecommendation
	for rows.Next() {
		var u models.User
		var birthDate sql.NullTime
		var deletedAt sql.NullTime
		var mutualCount int

		err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Gender, &birthDate, &deletedAt, &mutualCount)
		if err != nil {
			return nil, err
		}

		if birthDate.Valid {
			u.BirthDate = &birthDate.Time
		}
		if deletedAt.Valid {
			u.DeletedAt = &deletedAt.Time
		}

		recommendations = append(recommendations, models.FriendRecommendation{
			User:          u,
			MutualFriends: mutualCount,
		})
	}

	return recommendations, nil
}

// SoftDeleteUser - Soft delete implementation
func (r *Repository) SoftDeleteUser(userID uuid.UUID) error {
	query := `UPDATE users SET deleted_at = CURRENT_TIMESTAMP WHERE id = $1 AND deleted_at IS NULL`
	result, err := r.db.Exec(query, userID)
	if err != nil {
		return err
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// RestoreUser - Restore soft deleted user
func (r *Repository) RestoreUser(userID uuid.UUID) error {
	query := `UPDATE users SET deleted_at = NULL WHERE id = $1`
	_, err := r.db.Exec(query, userID)
	return err
}

// AddFriendWithTransaction - Transactional friendship creation with bidirectional enforcement
func (r *Repository) AddFriendWithTransaction(userID, friendID uuid.UUID) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Check if users exist and are not deleted
	var count int
	err = tx.QueryRow(`
        SELECT COUNT(*) FROM users 
        WHERE id IN ($1, $2) AND deleted_at IS NULL
    `, userID, friendID).Scan(&count)
	if err != nil {
		return err
	}
	if count != 2 {
		return fmt.Errorf("one or both users not found or deleted")
	}

	// Insert friendship (trigger will handle bidirectional)
	_, err = tx.Exec(`
        INSERT INTO user_friends (user_id, friend_id)
        VALUES ($1, $2)
        ON CONFLICT (user_id, friend_id) DO NOTHING
    `, userID, friendID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// Helper function to build WHERE clause
func (r *Repository) buildWhereClause(filters models.FilterOptions) (string, []interface{}) {
	var conditions []string
	var args []interface{}
	argIndex := 1

	if filters.ID != "" {
		conditions = append(conditions, fmt.Sprintf("id = $%d", argIndex))
		args = append(args, filters.ID)
		argIndex++
	}

	if filters.Name != "" {
		conditions = append(conditions, fmt.Sprintf("name ILIKE $%d", argIndex))
		args = append(args, "%"+filters.Name+"%")
		argIndex++
	}

	if filters.Email != "" {
		conditions = append(conditions, fmt.Sprintf("email ILIKE $%d", argIndex))
		args = append(args, "%"+filters.Email+"%")
		argIndex++
	}

	if filters.Gender != "" {
		conditions = append(conditions, fmt.Sprintf("gender = $%d", argIndex))
		args = append(args, filters.Gender)
		argIndex++
	}

	if filters.BirthDate != nil {
		conditions = append(conditions, fmt.Sprintf("birth_date = $%d", argIndex))
		args = append(args, filters.BirthDate)
		argIndex++
	}

	// Handle soft delete filtering
	if !filters.IncludeDeleted {
		conditions = append(conditions, "deleted_at IS NULL")
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	return whereClause, args
}

// Helper function to build ORDER BY clause with whitelisting for SQL injection protection
func (r *Repository) buildOrderByClause(sortOptions []models.SortOptions) string {
	if len(sortOptions) == 0 {
		return "ORDER BY name ASC, id ASC" // Default sorting
	}

	// Whitelist of allowed columns
	allowedColumns := map[string]bool{
		"id": true, "name": true, "email": true,
		"gender": true, "birth_date": true, "created_at": true,
	}

	var sortClauses []string
	for _, opt := range sortOptions {
		if !allowedColumns[opt.Field] {
			continue // Skip invalid columns
		}

		direction := strings.ToUpper(opt.Direction)
		if direction != "ASC" && direction != "DESC" {
			direction = "ASC"
		}

		sortClauses = append(sortClauses, fmt.Sprintf("%s %s", opt.Field, direction))
	}

	if len(sortClauses) == 0 {
		return "ORDER BY name ASC, id ASC"
	}

	// Add id as tiebreaker to ensure consistent pagination
	sortClauses = append(sortClauses, "id ASC")

	return "ORDER BY " + strings.Join(sortClauses, ", ")
}
