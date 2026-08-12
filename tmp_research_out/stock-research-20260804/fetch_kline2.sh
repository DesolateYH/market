#!/bin/bash
OUT=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260804/raw
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
UT='fa5fd1943c7b386f172d6893dbfba10b'
fetch() {
  local secid="$1" name="$2" f="${OUT}/kline_${2}.json"
  local url="https://push2his.eastmoney.com/api/qt/stock/kline/get?ut=${UT}&secid=${secid}&klt=101&fqt=1&lmt=170&end=20500101&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57"
  for try in 1 2 3 4 5; do
    curl -s --max-time 25 -A "$UA" -H 'Referer: https://quote.eastmoney.com/' "$url" -o "$f"
    if [ -s "$f" ]; then
      local sz; sz=$(wc -c < "$f" | tr -d ' ')
      if [ "$sz" -gt 500 ]; then echo "OK   ${name} ${sz}B"; return 0; fi
    fi
    echo "RETRY ${name} try=${try}"; sleep 12
  done
  echo "FAIL ${name} (${secid})"
}
while read -r secid name; do
  [ -z "$secid" ] && continue
  fetch "$secid" "$name"; sleep 7
done <<'EOF'
0.399006 CYB
101.GC00Y GOLD
1.515880 TONGXIN_ETF
0.159363 CYBAI_ETF
1.513310 ZHONGHAN_SEMI_ETF
1.588170 KCSEMI_ETF
0.159516 SEMIEQUIP_ETF
1.588200 KCCHIP_ETF
1.513120 HKINNOMED_ETF
1.588000 KC50_ETF
0.159915 CYB_ETF
1.513050 ZGHLW_ETF
0.159732 XFDZ_ETF
1.512800 BANK_ETF
1.512890 HLDB_ETF
1.512690 JIU_ETF
0.159512 AUTO_ETF
1.518880 GOLD_ETF
0.159611 POWER_ETF
0.159530 ROBOT_ETF
EOF
echo "=== kline batch2 done ==="
