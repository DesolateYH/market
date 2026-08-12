#!/bin/bash
OUT=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260804/raw
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
# ETF 全量列表：pz 上限 100，须翻页
for pn in $(seq 1 17); do
  curl -s --max-time 20 -A "$UA" -H 'Referer: https://data.eastmoney.com/' \
    "https://push2delay.eastmoney.com/api/qt/clist/get?pn=${pn}&pz=100&po=1&np=1&fltt=2&invt=2&fid=f6&fs=b:MK0021,b:MK0022,b:MK0023,b:MK0024&fields=f2,f3,f6,f12,f14" \
    -o "${OUT}/etf_all_p${pn}.json"
  echo "p${pn}: $(wc -c < "${OUT}/etf_all_p${pn}.json" | tr -d ' ')B"
  sleep 1
done
# 场外基金代码库（必须 https）
curl -s --max-time 60 -A "$UA" 'https://fund.eastmoney.com/js/fundcode_search.js' -o "${OUT}/fundcode_search.js"
echo "fundcode: $(wc -c < "${OUT}/fundcode_search.js" | tr -d ' ')B"
echo "=== lists done ==="
