#!/usr/bin/env bash

# 遇到错误立即停止
set -euo pipefail

BASE_URL="http://127.0.0.1:8080/api/v1"
RECEIVER_URL="http://127.0.0.1:8081"

# 保证每次联调使用不同的测试数据
RUN_ID="$(date +%s)-$$"
EVENT_ID="event-${RUN_ID}"
EVENT_TYPE="order.created"

# ==============================
# 1. 创建应用
# ==============================

echo "[1/5] 创建应用"

APP_RESPONSE=$(curl -fsS -X POST \
    "$BASE_URL/applications" \
    -H "Content-Type: application/json" \
    -d "{
        \"name\": \"smoke-test-${RUN_ID}\",
        \"description\": \"自动化联调测试\"
    }")

# 从响应中提取应用 ID 和 API Key
APP_ID=$(echo "$APP_RESPONSE" | jq -er '.data.id')
API_KEY=$(echo "$APP_RESPONSE" | jq -er '.data.api_key')

echo "Application ID: $APP_ID"

# ==============================
# 2. 创建订阅
# ==============================

echo "[2/5] 创建订阅"

for SCENARIO in success failure timeout; do

    curl -fsS -X POST \
        "$BASE_URL/subscriptions" \
        -H "Content-Type: application/json" \
        -H "X-API-Key: $API_KEY" \
        -d "{
            \"name\": \"test-${SCENARIO}\",
            \"event_type\": \"$EVENT_TYPE\",
            \"endpoint\": \"$RECEIVER_URL/webhook/$SCENARIO\",
            \"enabled\": true,
            \"timeout_ms\": 5000,
            \"max_attempts\": 1
        }" | jq -e 'select(.code == 0)'

done

# ==============================
# 3. 发布事件
# ==============================

echo "[3/5] 发布事件"

EVENT_BODY="{
    \"event_id\": \"$EVENT_ID\",
    \"type\": \"$EVENT_TYPE\",
    \"data\": {
        \"order_id\": 10001,
        \"amount\": 99.99
    }
}"

EVENT_RESPONSE=$(curl -fsS -X POST \
    "$BASE_URL/events" \
    -H "Content-Type: application/json" \
    -H "X-API-Key: $API_KEY" \
    -d "$EVENT_BODY")

echo "$EVENT_RESPONSE" | jq .

EVENT_DB_ID=$(echo "$EVENT_RESPONSE" | jq -er '.data.id')

# ==============================
# 4. 重复发布，验证幂等性
# ==============================

echo "[4/5] 验证事件幂等性"

REPEAT_RESPONSE=$(curl -fsS -X POST \
    "$BASE_URL/events" \
    -H "Content-Type: application/json" \
    -H "X-API-Key: $API_KEY" \
    -d "$EVENT_BODY")

REPEAT_ID=$(echo "$REPEAT_RESPONSE" | jq -er '.data.id')

if [ "$EVENT_DB_ID" = "$REPEAT_ID" ]; then
    echo "事件 ID 一致，验证通过"
else
    echo "事件幂等性验证失败"
    exit 1
fi

# ==============================
# 5. 查询接收记录
# ==============================

echo "[5/5] 等待 Worker 投递"

sleep 10

curl -fsS "$RECEIVER_URL/webhook/records" \
    | jq --arg id "$EVENT_ID" \
    '[.[] | select(.payload.event_id == $id)]'

echo "================================"
echo "Application ID: $APP_ID"
echo "Event DB ID: $EVENT_DB_ID"
echo "External Event ID: $EVENT_ID"
echo "================================"