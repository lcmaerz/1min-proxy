#!/usr/bin/env bash
set -euo pipefail

for dep in curl jq; do
  if ! command -v "${dep}" >/dev/null 2>&1; then
    echo "Missing dependency: ${dep}"
    exit 1
  fi
done

if [[ -z "${API_KEY:-}" ]]; then
  echo "Set API_KEY to your 1min.ai key"
  exit 1
fi

BASE_URL="${BASE_URL:-http://localhost:8080/v1}"
PASS=0
FAIL=0

pass() { echo "  PASS: $1"; PASS=$((PASS+1)); }
fail() { echo "  FAIL: $1"; FAIL=$((FAIL+1)); }

echo "== Models (dynamic) =="
MODELS=$(curl -sS -X GET "${BASE_URL}/models")
if echo "${MODELS}" | jq -e '.data | length > 0' >/dev/null 2>&1; then
  pass "dynamic models list is non-empty"
  echo "${MODELS}" | jq '.data | length'
else
  fail "dynamic models list is empty or malformed"
fi
if echo "${MODELS}" | jq -e '.object == "list"' >/dev/null 2>&1; then
  pass "models.object is list"
else
  fail "models.object is not list"
fi

echo "== CORS preflight =="
CORS=$(curl -sS -i -X OPTIONS "${BASE_URL}/chat/completions" \
  -H "Origin: http://localhost:3000" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: Authorization,Content-Type,User-Agent,X-Conversation-ID" 2>&1)
if echo "${CORS}" | grep -qi "Access-Control-Allow-Origin"; then
  pass "CORS headers present"
else
  fail "CORS headers missing"
fi
if echo "${CORS}" | grep -qi "User-Agent"; then
  pass "CORS allows User-Agent (browser compatibility)"
else
  fail "CORS Allow-Headers missing User-Agent"
fi

echo "== Auth failure =="
AUTH_RESP=$(curl -sS -o /dev/null -w "%{http_code}" -X POST "${BASE_URL}/chat/completions" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hello"}]}')
if [[ "${AUTH_RESP}" == "401" ]]; then
  pass "missing auth returns 401"
else
  fail "expected 401, got ${AUTH_RESP}"
fi

echo "== Unknown model rejection =="
UNKNOWN=$(curl -sS -X POST "${BASE_URL}/chat/completions" \
  -H "Authorization: Bearer ${API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model":"banana-model","messages":[{"role":"user","content":"hello"}]}')
if echo "${UNKNOWN}" | jq -e '.error.code == "model_not_found"' >/dev/null 2>&1; then
  pass "unknown model returns model_not_found"
else
  fail "expected model_not_found for unknown model"
  echo "${UNKNOWN}" | jq .
fi

echo "== Unknown image model rejection =="
UNKNOWN_IMG=$(curl -sS -X POST "${BASE_URL}/images/generations" \
  -H "Authorization: Bearer ${API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model":"not-real","prompt":"test"}')
if echo "${UNKNOWN_IMG}" | jq -e '.error.code == "model_not_found"' >/dev/null 2>&1; then
  pass "unknown image model returns model_not_found"
else
  fail "expected model_not_found for unknown image model"
fi

echo "== Text chat =="
CHAT=$(curl -sS -X POST "${BASE_URL}/chat/completions" \
  -H "Authorization: Bearer ${API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{
    "model":"gpt-4o-mini",
    "messages":[{"role":"user","content":"Say hello in one sentence."}]
  }')
if echo "${CHAT}" | jq -e '.object == "chat.completion"' >/dev/null 2>&1; then
  pass "chat response object is chat.completion"
else
  fail "chat response shape unexpected"
  echo "${CHAT}" | jq .
fi
if echo "${CHAT}" | jq -e '.choices[0].finish_reason == "stop"' >/dev/null 2>&1; then
  pass "chat finish_reason is stop"
else
  fail "chat finish_reason unexpected"
fi
echo "${CHAT}" | jq .

echo "== Streaming chat =="
STREAM=$(curl -sS -N -X POST "${BASE_URL}/chat/completions" \
  -H "Authorization: Bearer ${API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{
    "model":"gpt-4o-mini",
    "stream":true,
    "messages":[{"role":"user","content":"Count to 3."}]
  }')
if echo "${STREAM}" | grep -q '"role":"assistant"'; then
  pass "stream includes role announcement chunk"
else
  fail "stream missing role announcement"
fi
if echo "${STREAM}" | grep -q 'data: \[DONE\]'; then
  pass "stream terminates with [DONE]"
else
  fail "stream missing [DONE]"
fi
echo "${STREAM}"
echo ""

echo "== Chat with extra fields =="
EXTRA=$(curl -sS -X POST "${BASE_URL}/chat/completions" \
  -H "Authorization: Bearer ${API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{
    "model":"gpt-4o-mini",
    "messages":[{"role":"user","content":"hi"}],
    "frequency_penalty":0.5,
    "presence_penalty":0.3,
    "seed":42,
    "n":1,
    "response_format":{"type":"json_object"}
  }')
if echo "${EXTRA}" | jq -e '.object == "chat.completion"' >/dev/null 2>&1; then
  pass "extra fields do not cause errors"
else
  fail "extra fields caused an error"
  echo "${EXTRA}" | jq .
fi

echo "== Image generation =="
IMG=$(curl -sS -X POST "${BASE_URL}/images/generations" \
  -H "Authorization: Bearer ${API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{
    "model":"dall-e-3",
    "prompt":"A minimal blue mountain logo",
    "size":"1024x1024",
    "n":1
  }')
if echo "${IMG}" | jq -e '.data[0].url' >/dev/null 2>&1; then
  pass "image generation returned a URL"
else
  fail "image generation response unexpected"
fi
echo "${IMG}" | jq .

echo "== TTS =="
curl -sS -X POST "${BASE_URL}/audio/speech" \
  -H "Authorization: Bearer ${API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{
    "model":"tts-1",
    "voice":"alloy",
    "input":"hello from the proxy",
    "response_format":"mp3"
  }' > /tmp/proxy-tts.mp3
if [[ -s /tmp/proxy-tts.mp3 ]]; then
  pass "TTS returned non-empty audio"
else
  fail "TTS returned empty audio"
fi
echo "Saved /tmp/proxy-tts.mp3"

echo "== STT =="
STT=$(curl -sS -X POST "${BASE_URL}/audio/transcriptions" \
  -H "Authorization: Bearer ${API_KEY}" \
  -F "model=whisper-1" \
  -F "file=@/tmp/proxy-tts.mp3;type=audio/mpeg")
if echo "${STT}" | jq -e '.text' >/dev/null 2>&1; then
  pass "STT returned text"
else
  fail "STT response unexpected"
fi
echo "${STT}" | jq .

echo ""
echo "==============================="
echo "Results: ${PASS} passed, ${FAIL} failed"
echo "==============================="

if [[ "${FAIL}" -gt 0 ]]; then
  exit 1
fi
