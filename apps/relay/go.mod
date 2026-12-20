module github.com/synapse/relay

go 1.26.4

replace github.com/synapse/safelog => ../../packages/safelog

require (
	github.com/joho/godotenv v1.5.1
	github.com/lib/pq v1.12.3
	github.com/redis/go-redis/v9 v9.21.0
	github.com/synapse/safelog v0.0.0
)

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-redis/redismock/v9 v9.2.0 // indirect
	go.uber.org/atomic v1.11.0 // indirect
)
