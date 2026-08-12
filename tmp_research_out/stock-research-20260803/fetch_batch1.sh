#!/bin/bash
# 批量抓取东财/新浪/华尔街见闻公开接口，落盘到 raw/
OUT=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260803/raw
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36'
REF='https://data.eastmoney.com/'

g() { # g <name> <url>
  curl -s -m 20 -A "$UA" -H "Referer: $REF" "$2" -o "$OUT/$1.json"
  printf '%-28s %8s bytes\n' "$1" "$(wc -c < "$OUT/$1.json" | tr -d ' ')"
}

# 1) 指数实时行情（A股/港股/美股/美元指数）
g idx_a "https://push2.eastmoney.com/api/qt/ulist.np/get?fltt=2&secids=1.000001,0.399001,0.399006,1.000300,1.000688,0.399905,1.000016&fields=f1,f2,f3,f4,f5,f6,f12,f14"
sleep 2
g idx_hk_us "https://push2.eastmoney.com/api/qt/ulist.np/get?fltt=2&secids=100.HSI,100.HSTECH,124.HSCEI,100.NDX,100.SPX,100.DJIA,100.UDI&fields=f1,f2,f3,f4,f5,f6,f12,f14"
sleep 2

# 2) 申万行业主力资金流（流入/流出各 15）
g flow_ind_in "https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=1&pz=15&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:2&fields=f12,f14,f3,f62,f184"
sleep 3
g flow_ind_out "https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=0&pz=15&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:2&fields=f12,f14,f3,f62,f184"
sleep 3

# 3) 概念板块主力资金流（流入/流出各 20）
g flow_con_in "https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=1&pz=20&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:3&fields=f12,f14,f3,f62,f184"
sleep 3
g flow_con_out "https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=0&pz=20&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:3&fields=f12,f14,f3,f62,f184"
sleep 3

# 4) ETF 涨跌幅榜
g etf_up "https://push2delay.eastmoney.com/api/qt/clist/get?pn=1&pz=25&po=1&np=1&fltt=2&invt=2&fid=f3&fs=b:MK0021,b:MK0022,b:MK0023,b:MK0024&fields=f2,f3,f6,f12,f14"
sleep 3
g etf_down "https://push2delay.eastmoney.com/api/qt/clist/get?pn=1&pz=25&po=0&np=1&fltt=2&invt=2&fid=f3&fs=b:MK0021,b:MK0022,b:MK0023,b:MK0024&fields=f2,f3,f6,f12,f14"
sleep 3

# 5) 涨跌家数分布
g zdfenbu "https://push2ex.eastmoney.com/getTopicZDFenBu?ut=7eea3edcaed734bea9cbfc24409ed989&dpt=wzfscj"
sleep 2

# 6) 华尔街见闻快讯（找当日主线与两融/见闻历）
curl -s -m 20 -A "$UA" 'https://api-one.wallstcn.com/apiv1/content/lives?channel=global-channel&client=pc&limit=100' -o "$OUT/news1.json"
printf '%-28s %8s bytes\n' news1 "$(wc -c < "$OUT/news1.json" | tr -d ' ')"
echo DONE
