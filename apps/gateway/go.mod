module github.com/synapse/gateway

go 1.26.4

replace github.com/synapse/permissions => ../../packages/permissions

replace github.com/synapse/httpauth => ../../packages/httpauth

replace github.com/synapse/safelog => ../../packages/safelog

replace github.com/synapse/ratelimit => ../../packages/ratelimit

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2
	github.com/google/uuid v1.6.0
	github.com/gorilla/websocket v1.5.3
	github.com/joho/godotenv v1.5.1
	github.com/lib/pq v1.10.9
	github.com/redis/go-redis/v9 v9.21.0
	github.com/synapse/httpauth v0.0.0
	github.com/synapse/permissions v0.0.0
	github.com/synapse/ratelimit v0.0.0
	github.com/synapse/safelog v0.0.0
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	go.uber.org/atomic v1.11.0 // indirect
)
