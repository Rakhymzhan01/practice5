package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"user-pagination/handlers"
	"user-pagination/repository"

	"github.com/google/uuid"
	gorillaHandlers "github.com/gorilla/handlers"
	"github.com/gorilla/mux"
	_ "github.com/lib/pq"
)

func main() {
	// Database connection
	dbHost := os.Getenv("DB_HOST")
	if dbHost == "" {
		dbHost = "localhost"
	}

	connStr := fmt.Sprintf("host=%s port=5432 user=postgres password=postgres dbname=user_pagination sslmode=disable", dbHost)
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}
	defer db.Close()

	// Test connection
	if err := db.Ping(); err != nil {
		log.Fatal("Failed to ping database:", err)
	}

	// Initialize repository and handlers
	repo := repository.NewRepository(db)
	userHandler := handlers.NewUserHandler(repo)

	// Seed database with test data
	if err := seedDatabase(db); err != nil {
		log.Printf("Warning: Failed to seed database: %v", err)
	}

	// Setup router
	router := mux.NewRouter()

	// API routes
	api := router.PathPrefix("/api/v1").Subrouter()
	api.HandleFunc("/users", userHandler.GetUsers).Methods("GET")
	api.HandleFunc("/users/{userId}/friends/common/{user2}", userHandler.GetCommonFriends).Methods("GET")
	api.HandleFunc("/users/{userId}/recommendations", userHandler.GetFriendRecommendations).Methods("GET")
	api.HandleFunc("/friends", userHandler.AddFriend).Methods("POST")
	api.HandleFunc("/users/{userId}/soft-delete", userHandler.SoftDeleteUser).Methods("DELETE")

	// CORS middleware
	corsHandler := gorillaHandlers.CORS(
		gorillaHandlers.AllowedOrigins([]string{"*"}),
		gorillaHandlers.AllowedMethods([]string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}),
		gorillaHandlers.AllowedHeaders([]string{"Content-Type", "Authorization"}),
	)

	// Start server
	port := ":8080"
	fmt.Printf("Server starting on port %s\n", port)
	log.Fatal(http.ListenAndServe(port, corsHandler(router)))
}

func seedDatabase(db *sql.DB) error {
	// Check if users already exist
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return err
	}

	if count >= 20 {
		fmt.Println("Database already seeded with", count, "users")
		return nil
	}

	fmt.Println("Seeding database with test data...")

	// Create 20 users
	users := []struct {
		name      string
		email     string
		gender    string
		birthDate string
	}{
		{"John Doe", "john@example.com", "male", "1990-01-15"},
		{"Jane Smith", "jane@example.com", "female", "1992-03-20"},
		{"Bob Johnson", "bob@example.com", "male", "1988-07-10"},
		{"Alice Brown", "alice@example.com", "female", "1991-11-25"},
		{"Charlie Wilson", "charlie@example.com", "male", "1989-05-30"},
		{"Diana Prince", "diana@example.com", "female", "1993-09-12"},
		{"Edward Norton", "edward@example.com", "male", "1987-12-03"},
		{"Fiona Apple", "fiona@example.com", "female", "1994-02-28"},
		{"George Clooney", "george@example.com", "male", "1986-08-17"},
		{"Helen Mirren", "helen@example.com", "female", "1985-04-22"},
		{"Ian McKellen", "ian@example.com", "male", "1984-06-05"},
		{"Julia Roberts", "julia@example.com", "female", "1995-10-14"},
		{"Kevin Spacey", "kevin@example.com", "male", "1983-01-09"},
		{"Laura Linney", "laura@example.com", "female", "1996-07-19"},
		{"Matt Damon", "matt@example.com", "male", "1982-11-08"},
		{"Nicole Kidman", "nicole@example.com", "female", "1997-03-25"},
		{"Oscar Isaac", "oscar@example.com", "male", "1981-12-12"},
		{"Penelope Cruz", "penelope@example.com", "female", "1998-08-03"},
		{"Quentin Tarantino", "quentin@example.com", "male", "1980-04-29"},
		{"Rachel Weisz", "rachel@example.com", "female", "1999-09-30"},
	}

	userIDs := make([]uuid.UUID, 0)

	for _, u := range users {
		var id uuid.UUID
		err := db.QueryRow(`
            INSERT INTO users (id, name, email, gender, birth_date)
            VALUES (gen_random_uuid(), $1, $2, $3, $4)
            RETURNING id
        `, u.name, u.email, u.gender, u.birthDate).Scan(&id)

		if err != nil {
			return fmt.Errorf("failed to insert user %s: %v", u.name, err)
		}

		userIDs = append(userIDs, id)
	}

	// Create friendships (ensuring at least 2 users have 3 common friends)
	friendships := [][]int{
		{0, 1}, {0, 2}, {0, 3}, // User 0 friends with 1,2,3
		{1, 2}, {1, 3}, {1, 4}, // User 1 friends with 2,3,4
		{2, 3}, {2, 4}, {2, 5}, // User 2 friends with 3,4,5
		{3, 4}, {3, 5}, {3, 6}, // User 3 friends with 4,5,6
		{4, 5}, {4, 6}, {4, 7}, // Additional friendships
		{5, 6}, {5, 7}, {5, 8},
		{6, 7}, {6, 8}, {6, 9},
		{7, 8}, {7, 9}, {7, 10},
		{8, 9}, {8, 10}, {8, 11},
	}

	for _, f := range friendships {
		_, err := db.Exec(`
            INSERT INTO user_friends (user_id, friend_id)
            VALUES ($1, $2)
            ON CONFLICT (user_id, friend_id) DO NOTHING
        `, userIDs[f[0]], userIDs[f[1]])

		if err != nil {
			return fmt.Errorf("failed to insert friendship: %v", err)
		}
	}

	fmt.Println("Database seeded successfully with 20 users and friendships")
	return nil
}
