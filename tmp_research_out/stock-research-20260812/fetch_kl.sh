#!/bin/bash
cd "$(dirname "$0")"
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36'
SYMS="sh000001 sz399001 sz399006 sh000688 sh000300 sh000016 sh000905 sh000852 sh518880 sh513120 sz159865 sh512170 sh512400 sh516150 sz159852 sz159851 sh512000 sh512800 sh512890 sh515880 sh515050 sz159995 sz159516 sh588170 sh513310 sh512660 sh512690 sz159611 sh517520 sh515120 sh512980 sh515220"
for s in $SYMS; do
  ok=0
  for try in 1 2 3 4 5; do
    curl -s -m 25 -A "$UA" "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=${s},day,,,300,qfq" -o "kl/${s}.json"
    if [ -f "kl/${s}.json" ] && grep -q '"code":0' "kl/${s}.json"; then ok=1; break; fi
    echo "RETRY $s ($try)"; sleep 12
  done
  [ $ok -eq 1 ] && echo "OK $s" || echo "FAIL $s"
  sleep 6
done
echo "ALLDONE"
