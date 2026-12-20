#!/usr/bin/env bash
set -euo pipefail

binary=${1:?uso: bash tests/smoke.sh /caminho/loginguard}

v1=$("$binary" compare -events data/fixtures/eventos.jsonl -truth data/fixtures/gabarito.json)
grep -Fq '18 eventos | 4 unidades' <<<"$v1"
grep -Fq 'A | incidentes detectados 1 | falsos positivos 1 | falsos negativos 0' <<<"$v1"
grep -Fq 'B | incidentes detectados 1 | falsos positivos 0 | falsos negativos 0' <<<"$v1"

v2=$("$binary" mission -truth data/fixtures/gabarito-soc.json -simulate)
grep -Fq '25 eventos | 6 unidades' <<<"$v2"
grep -Fq 'A | VP 1 | FP 1 | FN 1 | VN 3 | eventos legítimos abrangidos 4' <<<"$v2"
grep -Fq 'Adaptativa | VP 2 | FP 0 | FN 0 | VN 4 | eventos legítimos abrangidos 1' <<<"$v2"
grep -Fq 'contenção simulada ativa' <<<"$v2"
printf '%s\n' 'Smoke V1/V2 passou.'
