#!/bin/bash
# kline 接口限流很严：每个 secid 间隔 7s，失败重试 4 次，每次退避 11s
OUT=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260803/raw/kline
mkdir -p "$OUT"
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36'

SECIDS="1.000001 0.399006 1.000688 1.000300 1.588170 0.159516 1.513310 1.513050 1.513180 0.159326 0.159611 1.515790 0.159206 0.159530 1.515880 1.510880 1.513120 1.512800 0.159941 1.512660 100.NDX 100.HSI"

for sid in $SECIDS; do
  f="$OUT/${sid}.json"
  for try in 1 2 3 4; do
    curl -s -m 25 -A "$UA" -H 'Referer: https://quote.eastmoney.com/' \
      "https://push2his.eastmoney.com/api/qt/stock/kline/get?ut=fa5fd1943c7b386f172d6893dbfba10b&secid=${sid}&klt=101&fqt=1&lmt=160&end=20500101&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57" \
      -o "$f"
    sz=$(wc -c < "$f" | tr -d ' ')
    if [ "$sz" -gt 500 ]; then
      echo "OK   $sid  $sz"
      break
    fi
    echo "RETRY $sid try=$try size=$sz"
    sleep 11
  done
  sleep 7
done
echo KLINE_DONE
