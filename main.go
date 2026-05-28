package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Customer struct {
	ID            int       `json:"id"`
	CompanyName   string    `json:"company_name"`
	ContactEmail  string    `json:"contact_email"`
	PlanType      string    `json:"plan_type"`
	DailyLimit    int       `json:"daily_limit"`
	CreatedAt     time.Time `json:"created_at"`
}

type APIKey struct {
	ID           int       `json:"id"`
	CustomerID   int       `json:"customer_id"`
	Key          string    `json:"key"`
	CreatedAt    time.Time `json:"created_at"`
	IsActive     bool      `json:"is_active"`
}

type CallLog struct {
	ID         int       `json:"id"`
	APIKey     string    `json:"api_key"`
	Endpoint   string    `json:"endpoint"`
	CalledAt   time.Time `json:"called_at"`
	Success    bool      `json:"success"`
}

type KeyStats struct {
	Key           string  `json:"key"`
	CustomerName  string  `json:"customer_name"`
	PlanType      string  `json:"plan_type"`
	DailyLimit    int     `json:"daily_limit"`
	TodayCalls    int     `json:"today_calls"`
	TotalCalls    int     `json:"total_calls"`
	SuccessCount  int     `json:"success_count"`
	SuccessRate   float64 `json:"success_rate"`
	IsOverLimit   bool    `json:"is_over_limit"`
}

var db *sql.DB

const (
	FreeLimit    = 100
	BasicLimit   = 1000
	ProLimit     = 10000
	timeFormat   = "2006-01-02 15:04:05"
)

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./api_manager.db?_loc=Auto")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	err = initDB()
	if err != nil {
		log.Fatal(err)
	}

	http.HandleFunc("/api/customers", handleCustomers)
	http.HandleFunc("/api/customers/", handleCustomer)
	http.HandleFunc("/api/keys", handleKeys)
	http.HandleFunc("/api/keys/", handleKeyStats)
	http.HandleFunc("/api/log", handleLog)
	http.HandleFunc("/", handleFrontend)

	log.Println("Server starting on :9991")
	log.Fatal(http.ListenAndServe(":9991", nil))
}

func initDB() error {
	schema := `
	CREATE TABLE IF NOT EXISTS customers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		company_name TEXT NOT NULL,
		contact_email TEXT NOT NULL,
		plan_type TEXT NOT NULL,
		daily_limit INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS api_keys (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		customer_id INTEGER NOT NULL,
		key TEXT NOT NULL UNIQUE,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		is_active INTEGER DEFAULT 1,
		FOREIGN KEY (customer_id) REFERENCES customers(id)
	);

	CREATE TABLE IF NOT EXISTS call_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		api_key TEXT NOT NULL,
		endpoint TEXT NOT NULL,
		called_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		success INTEGER NOT NULL,
		FOREIGN KEY (api_key) REFERENCES api_keys(key)
	);

	CREATE INDEX IF NOT EXISTS idx_call_logs_api_key ON call_logs(api_key);
	CREATE INDEX IF NOT EXISTS idx_call_logs_called_at ON call_logs(called_at);
	`
	_, err := db.Exec(schema)
	return err
}

func getPlanLimit(planType string) int {
	switch planType {
	case "free":
		return FreeLimit
	case "basic":
		return BasicLimit
	case "pro":
		return ProLimit
	default:
		return FreeLimit
	}
}

func generateAPIKey() (string, error) {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return "sk-" + hex.EncodeToString(b), nil
}

func handleFrontend(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/" {
		path = "/index.html"
	}
	filePath := "./frontend" + path
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filePath)
}

func handleCustomers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		getCustomers(w, r)
	case "POST":
		createCustomer(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func handleCustomer(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/customers/")
	parts := strings.Split(path, "/")
	
	if len(parts) == 1 && r.Method == "POST" && parts[0] != "" {
		if parts[0] != "" {
			generateKeyForCustomer(w, r, parts[0])
			return
		}
	}
	
	if len(parts) == 2 && parts[1] == "keys" && r.Method == "GET" {
		getCustomerKeys(w, r, parts[0])
		return
	}

	http.Error(w, "Invalid endpoint", http.StatusBadRequest)
}

func handleKeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rows, err := db.Query(`
		SELECT ak.key, c.company_name, c.plan_type, c.daily_limit
		FROM api_keys ak
		JOIN customers c ON ak.customer_id = c.id
		WHERE ak.is_active = 1
		ORDER BY ak.created_at DESC
	`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var statsList []KeyStats
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Format(timeFormat)
	tomorrowStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1).Format(timeFormat)

	for rows.Next() {
		var ks KeyStats
		err := rows.Scan(&ks.Key, &ks.CustomerName, &ks.PlanType, &ks.DailyLimit)
		if err != nil {
			continue
		}

		row := db.QueryRow(`
			SELECT 
				COALESCE(SUM(CASE WHEN called_at >= ? AND called_at < ? THEN 1 ELSE 0 END), 0) as today_calls,
				COUNT(*) as total_calls,
				COALESCE(SUM(CASE WHEN success = 1 THEN 1 ELSE 0 END), 0) as success_count
			FROM call_logs
			WHERE api_key = ?
		`, todayStart, tomorrowStart, ks.Key)
		err = row.Scan(&ks.TodayCalls, &ks.TotalCalls, &ks.SuccessCount)
		if err != nil {
			ks.TodayCalls = 0
			ks.TotalCalls = 0
			ks.SuccessCount = 0
		}

		if ks.TotalCalls > 0 {
			ks.SuccessRate = float64(ks.SuccessCount) / float64(ks.TotalCalls) * 100
		}
		ks.IsOverLimit = ks.TodayCalls > ks.DailyLimit

		statsList = append(statsList, ks)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(statsList)
}

func handleKeyStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	key := strings.TrimPrefix(r.URL.Path, "/api/keys/")
	if key == "" {
		http.Error(w, "Key is required", http.StatusBadRequest)
		return
	}

	var ks KeyStats
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Format(timeFormat)
	tomorrowStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1).Format(timeFormat)

	err := db.QueryRow(`
		SELECT ak.key, c.company_name, c.plan_type, c.daily_limit
		FROM api_keys ak
		JOIN customers c ON ak.customer_id = c.id
		WHERE ak.key = ? AND ak.is_active = 1
	`, key).Scan(&ks.Key, &ks.CustomerName, &ks.PlanType, &ks.DailyLimit)
	if err != nil {
		http.Error(w, "Key not found", http.StatusNotFound)
		return
	}

	err = db.QueryRow(`
		SELECT 
			COALESCE(SUM(CASE WHEN called_at >= ? AND called_at < ? THEN 1 ELSE 0 END), 0) as today_calls,
			COUNT(*) as total_calls,
			COALESCE(SUM(CASE WHEN success = 1 THEN 1 ELSE 0 END), 0) as success_count
		FROM call_logs
		WHERE api_key = ?
	`, todayStart, tomorrowStart, key).Scan(&ks.TodayCalls, &ks.TotalCalls, &ks.SuccessCount)
	if err != nil {
		ks.TodayCalls = 0
		ks.TotalCalls = 0
		ks.SuccessCount = 0
	}

	if ks.TotalCalls > 0 {
		ks.SuccessRate = float64(ks.SuccessCount) / float64(ks.TotalCalls) * 100
	}
	ks.IsOverLimit = ks.TodayCalls > ks.DailyLimit

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ks)
}

func getCustomers(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT id, company_name, contact_email, plan_type, daily_limit, created_at
		FROM customers
		ORDER BY created_at DESC
	`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var customers []Customer
	for rows.Next() {
		var c Customer
		err := rows.Scan(&c.ID, &c.CompanyName, &c.ContactEmail, &c.PlanType, &c.DailyLimit, &c.CreatedAt)
		if err != nil {
			continue
		}
		customers = append(customers, c)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(customers)
}

func createCustomer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CompanyName  string `json:"company_name"`
		ContactEmail string `json:"contact_email"`
		PlanType     string `json:"plan_type"`
	}

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.CompanyName == "" || req.ContactEmail == "" || req.PlanType == "" {
		http.Error(w, "All fields are required", http.StatusBadRequest)
		return
	}

	if req.PlanType != "free" && req.PlanType != "basic" && req.PlanType != "pro" {
		http.Error(w, "Invalid plan type", http.StatusBadRequest)
		return
	}

	dailyLimit := getPlanLimit(req.PlanType)

	now := time.Now().Format(timeFormat)
	result, err := db.Exec(`
		INSERT INTO customers (company_name, contact_email, plan_type, daily_limit, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, req.CompanyName, req.ContactEmail, req.PlanType, dailyLimit, now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()

	customer := Customer{
		ID:           int(id),
		CompanyName:  req.CompanyName,
		ContactEmail: req.ContactEmail,
		PlanType:     req.PlanType,
		DailyLimit:   dailyLimit,
		CreatedAt:    time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(customer)
}

func generateKeyForCustomer(w http.ResponseWriter, r *http.Request, customerIDStr string) {
	customerID, err := strconv.Atoi(customerIDStr)
	if err != nil {
		http.Error(w, "Invalid customer ID", http.StatusBadRequest)
		return
	}

	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM customers WHERE id = ?", customerID).Scan(&count)
	if err != nil || count == 0 {
		http.Error(w, "Customer not found", http.StatusNotFound)
		return
	}

	key, err := generateAPIKey()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	now := time.Now().Format(timeFormat)
	result, err := db.Exec(`
		INSERT INTO api_keys (customer_id, key, is_active, created_at)
		VALUES (?, ?, 1, ?)
	`, customerID, key, now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()

	apiKey := APIKey{
		ID:         int(id),
		CustomerID: customerID,
		Key:        key,
		CreatedAt:  time.Now(),
		IsActive:   true,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(apiKey)
}

func getCustomerKeys(w http.ResponseWriter, r *http.Request, customerIDStr string) {
	customerID, err := strconv.Atoi(customerIDStr)
	if err != nil {
		http.Error(w, "Invalid customer ID", http.StatusBadRequest)
		return
	}

	rows, err := db.Query(`
		SELECT id, customer_id, key, created_at, is_active
		FROM api_keys
		WHERE customer_id = ?
		ORDER BY created_at DESC
	`, customerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var keys []APIKey
	for rows.Next() {
		var k APIKey
		err := rows.Scan(&k.ID, &k.CustomerID, &k.Key, &k.CreatedAt, &k.IsActive)
		if err != nil {
			continue
		}
		keys = append(keys, k)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(keys)
}

func handleLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		APIKey   string `json:"api_key"`
		Endpoint string `json:"endpoint"`
		Success  bool   `json:"success"`
	}

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.APIKey == "" || req.Endpoint == "" {
		http.Error(w, "api_key and endpoint are required", http.StatusBadRequest)
		return
	}

	now := time.Now().Format(timeFormat)
	_, err = db.Exec(`
		INSERT INTO call_logs (api_key, endpoint, success, called_at)
		VALUES (?, ?, ?, ?)
	`, req.APIKey, req.Endpoint, req.Success, now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
