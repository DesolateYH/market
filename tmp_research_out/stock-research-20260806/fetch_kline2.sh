#!/bin/bash
sleep 25
D=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260806/kline
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36'
SECIDS="1.515220 0.159516 1.588170 1.515880 1.517520 1.512890 0.159792 0.159131 1.510720 0.159852 1.512880 1.512400"
for s in $SECIDS; do
  ok=0
  for try in 1 2 3 4 5; do
    out="$D/${s}.json"
    curl -s -m 25 -A "$UA" -H 'Referer: https://quote.eastmoney.com/' \
      "https://push2his.eastmoney.com/api/qt/stock/kline/get?ut=fa5fd1943c7b386f172d6893dbfba10b&secid=${s}&klt=101&fqt=1&lmt=170&end=20500101&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57" \
      > "$out" 2>/dev/null
    sz=$(wc -c < "$out" 2>/dev/null | tr -d ' ')
    if [ -n "$sz" ] && [ "$sz" -gt 500 ] 2>/dev/null; then ok=1; echo "OK $s $sz"; break; fi
    echo "RETRY $s try=$try sz=$sz"; sleep 12
  done
  [ "$ok" = 0 ] && echo "FAIL $s"
  sleep 7
done
echo "BATCH2 DONE"
