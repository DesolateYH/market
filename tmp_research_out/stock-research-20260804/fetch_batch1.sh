#!/bin/bash
OUT=/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260804/raw
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
EM_REF='https://data.eastmoney.com/'
g() { curl -s --max-time 20 -A "$UA" -H "Referer: ${EM_REF}" "$1" -o "$2"; echo "$(wc -c < "$2" | tr -d ' ')B  $2"; }

# 1. 指数/汇率/商品实时行情
g 'https://push2.eastmoney.com/api/qt/ulist.np/get?fltt=2&secids=1.000001,1.000300,0.399001,0.399006,1.000688,1.000852,1.000016,100.HSI,124.HSTECH,100.SPX,100.NDX,100.DJIA,133.USDCNH,100.UDI,101.GC00Y,102.CL00Y&fields=f1,f2,f3,f4,f5,f6,f12,f13,f14' "${OUT}/idx_quotes.json"
sleep 3

# 2. 申万行业主力资金流 —— 净流入 TOP20
g 'https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=1&pz=20&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:2&fields=f12,f14,f3,f62,f184' "${OUT}/flow_ind_in.json"
sleep 3
# 3. 申万行业主力资金流 —— 净流出 TOP20
g 'https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=0&pz=20&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:2&fields=f12,f14,f3,f62,f184' "${OUT}/flow_ind_out.json"
sleep 3
# 4. 概念板块资金流 —— 净流入 TOP25
g 'https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=1&pz=25&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:3&fields=f12,f14,f3,f62,f184' "${OUT}/flow_con_in.json"
sleep 3
# 5. 概念板块资金流 —— 净流出 TOP25
g 'https://push2delay.eastmoney.com/api/qt/clist/get?fid=f62&po=0&pz=25&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:3&fields=f12,f14,f3,f62,f184' "${OUT}/flow_con_out.json"
sleep 3
# 6. 涨跌家数分布
g 'https://push2ex.eastmoney.com/getTopicZDFenBu?ut=7eea3edcaed734bea9cbfc24409ed989&dpt=wzfscj' "${OUT}/zdfenbu.json"
sleep 3
# 7. ETF 涨幅榜 TOP30
g 'https://push2delay.eastmoney.com/api/qt/clist/get?pn=1&pz=30&po=1&np=1&fltt=2&invt=2&fid=f3&fs=b:MK0021,b:MK0022,b:MK0023,b:MK0024&fields=f2,f3,f6,f12,f14' "${OUT}/etf_top.json"
sleep 3
# 8. ETF 跌幅榜 TOP30
g 'https://push2delay.eastmoney.com/api/qt/clist/get?pn=1&pz=30&po=0&np=1&fltt=2&invt=2&fid=f3&fs=b:MK0021,b:MK0022,b:MK0023,b:MK0024&fields=f2,f3,f6,f12,f14' "${OUT}/etf_bottom.json"
sleep 3
# 9. ETF 成交额榜 TOP30（看资金聚集在哪）
g 'https://push2delay.eastmoney.com/api/qt/clist/get?pn=1&pz=30&po=1&np=1&fltt=2&invt=2&fid=f6&fs=b:MK0021,b:MK0022,b:MK0023,b:MK0024&fields=f2,f3,f6,f12,f14' "${OUT}/etf_amount.json"
sleep 2
# 10. 财经快讯（两融余额/见闻历/杀跌原因）
curl -s --max-time 20 -A "$UA" 'https://api-one.wallstcn.com/apiv1/content/lives?channel=global-channel&client=pc&limit=100' -o "${OUT}/news1.json"; echo "$(wc -c < "${OUT}/news1.json" | tr -d ' ')B  news1"
echo "=== batch1 done ==="
