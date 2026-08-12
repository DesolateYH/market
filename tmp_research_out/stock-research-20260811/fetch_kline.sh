#!/bin/bash
cd "$(dirname "$0")"
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
SYMS="sh000001 sz399001 sz399006 sh000688 sh000300 sh000016 sh000905 sh000852 sh518880 sh513120 sz159865 sz516150 sh512170 sh512400 sz159516 sh588170 sh513310 sh512690 sh512660 sz159611 sh515880 sz159852 sz159851 sh512000 sh512800 sh512890 sh517520 sh515120 sh512980 sh513180 sh513050 sz159792 sh513130 sh513330 sh515220 sh512890 sz159995 sh515050"
for s in $SYMS; do
  ok=0
  for try in 1 2 3 4 5; do
    curl -s -m 20 -A "$UA" "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=${s},day,,,300,qfq" -o "k/${s}.json"
    if grep -q '"code":0' "k/${s}.json" 2>/dev/null; then ok=1; break; fi
    echo "RETRY $s try$try" >> klog.txt; sleep 8
  done
  [ $ok -eq 1 ] && echo "OK $s" >> klog.txt || echo "FAIL $s" >> klog.txt
  sleep 1
done
echo "DONE" >> klog.txt
