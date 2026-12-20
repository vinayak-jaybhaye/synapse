#!/bin/bash
set +x
set -e

echo "=== 1. Register User ==="
REG_RESP=$(curl -q -fsS -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"test_user_upload_4","email":"test_user_upload_4@synapse.chat","password":"password123","device_id":"upload-smoke-test","platform":"web"}')

TOKEN=$(printf "%s" "$REG_RESP" | jq -er .token)

echo -e "\n=== 2. Create Guild & Channel ==="
GUILD_RESP=$(curl -q -fsS -X POST http://localhost:8080/api/v1/guilds \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Test Guild"}')
GUILD_ID=$(printf "%s" "$GUILD_RESP" | jq -er .id)

CH_RESP=$(curl -q -fsS -X POST http://localhost:8080/api/v1/guilds/$GUILD_ID/channels \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"general","type":0}')
CHANNEL_ID=$(printf "%s" "$CH_RESP" | jq -er .id)
echo "CHANNEL_ID=$CHANNEL_ID"

echo -e "\n=== 3. Generate Upload URL ==="
UPL_RESP=$(curl -q -fsS -X POST http://localhost:8080/api/v1/channels/$CHANNEL_ID/attachments/upload-url \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"category":"attachments","extension":".png","file_name":"test.png","size":123,"content_type":"image/png"}')
UPLOAD_ID=$(printf "%s" "$UPL_RESP" | jq -er .upload_id)
UPLOAD_URL=$(printf "%s" "$UPL_RESP" | jq -er .upload_url)
echo "UPLOAD_ID=$UPLOAD_ID"

echo -e "\n=== 4. Upload File to S3 ==="
curl -q -fsS -o /dev/null -w "%{http_code}\n" -X PUT "$UPLOAD_URL" -d "fake file content"

echo -e "\n=== 5. Mark Upload Complete ==="
curl -q -fsS -o /dev/null -w "%{http_code}\n" -X POST http://localhost:8080/api/v1/media/uploads/$UPLOAD_ID/complete \
  -H "Authorization: Bearer $TOKEN"

echo -e "\n=== 6. Send Message ==="
curl -q -fsS -o /dev/null -w "%{http_code}\n" -X POST http://localhost:8080/api/v1/channels/$CHANNEL_ID/messages \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{\"content\":\"hello\",\"attachment_upload_ids\":[\"$UPLOAD_ID\"]}"

echo -e "\n=== Message sent successfully ==="
