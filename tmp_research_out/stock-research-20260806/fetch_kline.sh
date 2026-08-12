#!/bin/bash
D=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260806/kline
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36'
SECIDS="1.000001 1.000300 0.399006 0.399001 1.000688 100.HSI 100.NDX 100.SPX 1.513180 1.512480 1.588200 1.512800 1.512170 0.159992 1.515790 1.512400 1.510880 1.512690 1.512660 0.159611 1.515030 1.516160"
for s in $SECIDS; do
  ok=0
  for try in 1 2 3 4; do
    out="$D/${s}.json"
    curl -s -m 25 -A "$UA" -H 'Referer: https://quote.eastmoney.com/' \
      "https://push2his.eastmoney.com/api/qt/stock/kline/get?ut=fa5fd1943c7b386f172d6893dbfba10b&secid=${s}&klt=101&fqt=1&lmt=170&end=20500101&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57" \
      > "$out" 2>/dev/null
    sz=$(wc -c < "$out" 2>/dev/null | tr -d ' ')
    if [ -n "$sz" ] && [ "$sz" -gt 500 ] 2>/dev/null; then ok=1; echo "OK $s $sz"; break; fi
    echo "RETRY $s try=$try sz=$sz"; sleep 11
  done
  [ "$ok" = 0 ] && echo "FAIL $s"
  sleep 6
done
echo "ALL DONE"
