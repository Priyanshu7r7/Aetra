#!/bin/bash
export PORT=8088
go build -o test_server ./cmd/server/main.go
./test_server &
SERVER_PID=$!

# Wait for server to start
sleep 2

echo "Sending 6 rapid login requests..."
for i in {1..6}; do
  STATUS=$(curl -s -o /dev/null -w "%{http_code}" -X POST http://localhost:8088/api/auth/login -H "Content-Type: application/json" -d '{"email":"test@test.com","password":"wrong"}')
  echo "Request $i: HTTP Status $STATUS"
done

kill $SERVER_PID
rm test_server
