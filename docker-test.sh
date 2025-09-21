#!/bin/bash
# Docker verification script

echo "=== Docker Build Test ==="
echo "1. Checking if required files exist..."

if [ -f "go.mod" ] && [ -f "go.sum" ]; then
    echo "✓ Go modules files present"
else
    echo "✗ Missing go.mod or go.sum"
    exit 1
fi

if [ -f "cmd/avis/main.go" ]; then
    echo "✓ Main application file present"
else
    echo "✗ Missing cmd/avis/main.go"
    exit 1
fi

if [ -d "configs" ] && [ -f "configs/config.yaml" ] && [ -f "configs/roles.json" ]; then
    echo "✓ Configuration files present"
else
    echo "✗ Missing configuration files"
    exit 1
fi

echo ""
echo "2. Testing Go build command..."
if go build -o test-binary ./cmd/avis; then
    echo "✓ Go build successful"
    rm -f test-binary
else
    echo "✗ Go build failed"
    exit 1
fi

echo ""
echo "=== All Docker prerequisites satisfied! ==="
echo "The following Docker commands should work:"
echo "  docker build -t avis ."
echo "  docker compose up"
echo "  docker stack deploy -c compos.stack.yml avis"