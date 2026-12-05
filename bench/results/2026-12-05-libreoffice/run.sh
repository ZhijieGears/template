#!/bin/sh
# Opens every file the fill cases make with LibreOffice headless and converts it to PDF; a file without a PDF failed.
# Run from bench/: sh results/2026-12-05-libreoffice/run.sh <empty scratch folder>
set -eu
dir=$1
mkdir -p "$dir/in" "$dir/out"
go run ./dump "$dir/in" > "$dir/index.tsv"
soffice --version
soffice -env:UserInstallation="file://$dir/profile" --headless --norestore --convert-to pdf --outdir "$dir/out" "$dir"/in/*
failed=0
for f in "$dir"/in/*; do
  b=$(basename "${f%.*}")
  if [ ! -s "$dir/out/$b.pdf" ]; then echo "FAILED $b"; failed=$((failed + 1)); fi
done
echo "opened $(ls "$dir/in" | wc -l) files, $failed failed"
