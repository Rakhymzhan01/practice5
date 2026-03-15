package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"user-pagination/models"
	"user-pagination/repository"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type UserHandler struct {
	repo *repository.Repository
}

func NewUserHandler(repo *repository.Repository) *UserHandler {
	return &UserHandler{repo: repo}
}

// GetUsers handler with filtering, sorting, and pagination
func (h *UserHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	// Parse pagination parameters
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	// Parse filters
	filters := models.FilterOptions{
		ID:             r.URL.Query().Get("id"),
		Name:           r.URL.Query().Get("name"),
		Email:          r.URL.Query().Get("email"),
		Gender:         r.URL.Query().Get("gender"),
		IncludeDeleted: r.URL.Query().Get("include_deleted") == "true",
	}

	// Parse birth_date filter
	if birthDateStr := r.URL.Query().Get("birth_date"); birthDateStr != "" {
		if birthDate, err := time.Parse("2006-01-02", birthDateStr); err == nil {
			filters.BirthDate = &birthDate
		}
	}

	// Parse sorting options
	var sortOptions []models.SortOptions
	if sortParam := r.URL.Query().Get("sort"); sortParam != "" {
		// Format: field1:asc,field2:desc
		for _, part := range strings.Split(sortParam, ",") {
			parts := strings.Split(part, ":")
			if len(parts) == 2 {
				sortOptions = append(sortOptions, models.SortOptions{
					Field:     parts[0],
					Direction: parts[1],
				})
			}
		}
	}

	result, err := h.repo.GetPaginatedUsers(page, pageSize, filters, sortOptions)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// GetCommonFriends handler
func (h *UserHandler) GetCommonFriends(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	userID1, err := uuid.Parse(vars["userId"])
	if err != nil {
		http.Error(w, "Invalid user1 ID", http.StatusBadRequest)
		return
	}

	userID2, err := uuid.Parse(vars["user2"])
	if err != nil {
		http.Error(w, "Invalid user2 ID", http.StatusBadRequest)
		return
	}

	commonFriends, err := h.repo.GetCommonFriends(userID1, userID2)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(commonFriends)
}

// GetFriendRecommendations handler
func (h *UserHandler) GetFriendRecommendations(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	userID, err := uuid.Parse(vars["userId"])
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	recommendations, err := h.repo.GetFriendRecommendations(userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(recommendations)
}

// AddFriend handler with transaction
func (h *UserHandler) AddFriend(w http.ResponseWriter, r *http.Request) {
	var request struct {
		UserID   string `json:"user_id"`
		FriendID string `json:"friend_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	userID, err := uuid.Parse(request.UserID)
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	friendID, err := uuid.Parse(request.FriendID)
	if err != nil {
		http.Error(w, "Invalid friend ID", http.StatusBadRequest)
		return
	}

	err = h.repo.AddFriendWithTransaction(userID, friendID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": "Friendship created successfully"})
}

// SoftDeleteUser handler
func (h *UserHandler) SoftDeleteUser(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	userID, err := uuid.Parse(vars["userId"])
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	err = h.repo.SoftDeleteUser(userID)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "User not found or already deleted", http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "User soft deleted successfully"})
}
