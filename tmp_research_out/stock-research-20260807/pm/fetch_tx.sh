#!/bin/bash
cd "$(dirname "$0")"; mkdir -p k
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36'
for s in sh000001 sz399006 sh000688 sh000300 sh516150 sh512400 sh512170 sh513120 sh515880 sh515050 sz159516 sh588170 sh515120 sh589720 sh512800 sh512890 sh512000 sz159852 sz159851 sh518880 sh513310 sh513050 sz159995 sh510880; do
  [ -s k/${s}.json ] && grep -q '"code":0' k/${s}.json && grep -q 'day' k/${s}.json && { echo "SKIP $s"; continue; }
  for try in 1 2 3 4; do
    curl -sS -A "$UA" "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=${s},day,,,300,qfq" -o k/${s}.json 2>>err.log
    if [ -s k/${s}.json ] && grep -q '"code":0' k/${s}.json; then echo "OK $s"; break; fi
    echo "RETRY $s $try"; sleep 6
  done
  sleep 1
done
echo DONE
