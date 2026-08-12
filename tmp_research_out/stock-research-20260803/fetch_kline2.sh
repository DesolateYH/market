#!/bin/bash
OUT=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260803/raw/kline
mkdir -p "$OUT"
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36'
for sid in 0.159992 0.159892 1.588130 0.159502 1.512010 0.159570; do
  f="$OUT/${sid}.json"
  for try in 1 2 3 4 5; do
    curl -s -m 25 -A "$UA" -H 'Referer: https://quote.eastmoney.com/' \
      "https://push2his.eastmoney.com/api/qt/stock/kline/get?ut=fa5fd1943c7b386f172d6893dbfba10b&secid=${sid}&klt=101&fqt=1&lmt=160&end=20500101&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57" -o "$f"
    sz=$(wc -c < "$f" 2>/dev/null | tr -d ' '); sz=${sz:-0}
    if [ "$sz" -gt 500 ]; then echo "OK $sid $sz"; break; fi
    echo "RETRY $sid $try"; sleep 11
  done
  sleep 7
done
echo KLINE2_DONE
