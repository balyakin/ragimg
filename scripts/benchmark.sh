#!/usr/bin/env sh
set -eu

bin="${RAGIMG_BIN:-ragimg}"
"$bin" index --docs testdata/demo-docs --output /tmp/ragimg-demo.jsonl --dry-run --no-cache --provider openai
