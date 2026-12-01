#!/usr/bin/env bash
# Демонстрация user flow через gateway: несколько сдач и сводка по заданию.
# Использование: scripts/demo.sh [GATEWAY_URL]   (по умолчанию http://localhost:8080)
set -euo pipefail
GW="${1:-http://localhost:8080}"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# 1. Корректный Go-проект
mkdir -p "$WORK/go-ok/cmd/app"
printf 'module hw3\n\ngo 1.27\n' > "$WORK/go-ok/go.mod"
printf 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("hi") }\n' > "$WORK/go-ok/cmd/app/main.go"
(cd "$WORK/go-ok" && zip -qr ../go-ok.zip .)

# 2. Go без go.mod
mkdir -p "$WORK/go-bad"
printf 'package main\n\nfunc main() {}\n' > "$WORK/go-bad/main.go"
(cd "$WORK/go-bad" && zip -qr ../go-bad.zip .)

# 3. Архив из одного README
mkdir -p "$WORK/readme"
echo "# Моя домашка" > "$WORK/readme/README.md"
(cd "$WORK/readme" && zip -qr ../readme.zip .)

# 4. Пустой файл
: > "$WORK/empty.zip"

submit() { # student file
  echo "--- $1: $(basename "$2")"
  curl -s -w '\nHTTP %{http_code}\n' -X POST "$GW/submissions" \
    -F "student=$1" -F "assignment_id=hw-3" -F "file=@$2"
}

submit "Иванов Иван" "$WORK/go-bad.zip"
submit "Иванов Иван" "$WORK/go-ok.zip"      # вторая попытка — зелёная
submit "Петров Пётр" "$WORK/readme.zip"
submit "Сидоров Сидор" "$WORK/empty.zip"

echo "--- сводка по заданию"
curl -s -w '\nHTTP %{http_code}\n' "$GW/assignments/hw-3/reports"
echo "Дашборд: $GW/assignments/hw-3/dashboard"
