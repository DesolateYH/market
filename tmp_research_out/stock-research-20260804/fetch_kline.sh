#!/bin/bash
# kline 接口限流严：每个 secid 间隔 7s，失败退避重试，后台跑
OUT=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260804/raw
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
UT='fa5fd1943c7b386f172d6893dbfba10b'

fetch() {
  local secid="$1" name="$2"
  local url="https://push2his.eastmoney.com/api/qt/stock/kline/get?ut=${UT}&secid=${secid}&klt=101&fqt=1&lmt=170&end=20500101&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57"
  for try in 1 2 3 4; do
    curl -s --max-time 25 -A "$UA" -H 'Referer: https://quote.eastmoney.com/' "$url" -o "${OUT}/kline_${name}.json"
    local sz
    sz=$(wc -c < "${OUT}/kline_${name}.json" 2>/dev/null | tr -d ' ')
    if [ -n "$sz" ] && [ "$sz" -gt 500 ] 2>/dev/null; then
      echo "OK   ${name} (${secid}) ${sz}B"
      return 0
    fi
    echo "RETRY ${name} try=${try} size=${sz}"
    sleep 11
  done
  echo "FAIL ${name} (${secid})"
}

while read -r secid name; do
  [ -z "$secid" ] && continue
  fetch "$secid" "$name"
  sleep 7
done <<'EOF'
1.000001 SHCOMP
1.000300 HS300
0.399006 CYB
0.399001 SZCZ
1.000688 KC50
1.000852 ZZ1000
100.HSI HSI
1.513180 HSTECH_ETF
100.NDX NDX
100.SPX SPX
101.GC00Y GOLD
102.CL00Y OIL
100.UDI USDIDX
EOF
echo "=== kline batch1 done ==="
