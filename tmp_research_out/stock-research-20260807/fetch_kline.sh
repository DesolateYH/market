#!/bin/bash
cd "$(dirname "$0")"
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
fetch(){
  sid="$1"; gap="$2"; tries="$3"; back="$4"
  for i in $(seq 1 "$tries"); do
    curl -s -m 25 -A "$UA" -H 'Referer: https://data.eastmoney.com/' \
      "https://push2his.eastmoney.com/api/qt/stock/kline/get?ut=fa5fd1943c7b386f172d6893dbfba10b&secid=${sid}&klt=101&fqt=1&lmt=170&end=20500101&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57" \
      -o "kline/${sid}.json" 2>/dev/null
    sz=$(wc -c < "kline/${sid}.json" 2>/dev/null | tr -d ' ')
    [ -n "$sz" ] && [ "$sz" -gt 500 ] 2>/dev/null && { echo "OK $sid $sz"; sleep "$gap"; return; }
    echo "RETRY $sid ($i)"; sleep "$back"
  done
  echo "FAIL $sid"; sleep "$gap"
}
B1="1.000001 0.399006 1.000688 1.513120 1.515120 1.515880 1.513310 1.588170 0.159516 1.516150 0.159852 1.512000"
B2="1.512800 1.512890 1.518880 1.513050 1.513180 1.512400 0.159851 1.512170"
for s in $B1; do fetch "$s" 6 4 11; done
echo "--- batch1 done ---"; sleep 25
for s in $B2; do fetch "$s" 7 5 12; done
echo "--- ALL DONE ---"
