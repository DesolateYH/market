#!/bin/bash
cd "$(dirname "$0")"
mkdir -p k
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
SYMS="sh000001 sz399001 sz399006 sh000688 sh000300 sh000016 sh000905 sh000852 sh516150 sh512170 sh513120 sh512400 sz159852 sz159851 sh512000 sh512800 sh512890 sh518880 sh515880 sz159516 sh588170 sh513310 sh515120 sh510880 sh512690 sh515170 sh512660 sz159611 sh517520 sh512980"
for s in $SYMS; do
  for try in 1 2 3 4; do
    curl -sS -m 20 -A "$UA" "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=$s,day,,,300,qfq" -o "k/$s.json" 2>>klog.txt
    if grep -q '"code":0' "k/$s.json" 2>/dev/null; then echo "OK $s" >> klog.txt; break; fi
    echo "RETRY $s ($try)" >> klog.txt; sleep 8
  done
  sleep 1.2
done
echo "DONE" >> klog.txt
