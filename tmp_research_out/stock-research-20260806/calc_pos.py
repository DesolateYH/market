import json,glob,os
NAME={'1.000001':'上证综指','1.000300':'沪深300','0.399006':'创业板指','0.399001':'深证成指',
'1.000688':'科创50','100.HSI':'恒生指数','100.NDX':'纳斯达克100','100.SPX':'标普500',
'1.513180':'恒生科技ETF华夏','1.512480':'半导体ETF国联安','1.588200':'科创芯片ETF嘉实',
'1.512800':'银行ETF华宝','1.512170':'医疗ETF','0.159992':'创新药ETF','1.515790':'光伏ETF华泰柏瑞',
'1.512400':'有色金属ETF南方','1.510880':'红利ETF','1.512690':'酒ETF','1.512660':'军工ETF',
'0.159611':'电力ETF广发','1.515030':'新能车ETF','1.516160':'?','1.515220':'煤炭ETF国泰',
'0.159516':'半导体设备ETF国泰','1.588170':'科创半导体ETF华夏','1.515880':'通信ETF国泰',
'1.517520':'黄金股ETF永赢','1.512890':'红利低波ETF华泰柏瑞','0.159792':'港股通互联网ETF富国',
'0.159131':'港股通信息技术ETF华宝','1.510720':'红利国企ETF国泰','0.159852':'软件ETF嘉实',
'1.512880':'证券ETF国泰'}
rows=[]
for f in sorted(glob.glob('kline/*.json')):
    sec=os.path.basename(f)[:-5]
    if os.path.getsize(f)<500: continue
    try: d=json.load(open(f))['data']
    except: continue
    if not d or not d.get('klines'): continue
    ks=[k.split(',') for k in d['klines']]
    last=ks[-1]; lastdate=last[0]; close=float(last[2])
    y=[k for k in ks if k[0]>='2026-01-01']
    if not y: continue
    # 年内首个交易日的前收 = 上一根K线收盘
    i0=ks.index(y[0])
    base=float(ks[i0-1][2]) if i0>0 else float(y[0][1])
    ytd=(close/base-1)*100
    hi=max(float(k[3]) for k in y); hidate=[k[0] for k in y if float(k[3])==hi][0]
    lo=min(float(k[4]) for k in y); lodate=[k[0] for k in y if float(k[4])==lo][0]
    dd=(close/hi-1)*100
    up=(close/lo-1)*100
    rows.append((NAME.get(sec,sec),sec,lastdate,close,ytd,dd,hidate,up,lodate))
rows.sort(key=lambda r:-r[4])
print(f"{'名称':<20}{'代码':<11}{'末日':<12}{'收盘':>9}{'年初至今%':>10}{'距年内高%':>10}{'高点日':>12}{'距年内低%':>10}{'低点日':>12}")
for r in rows:
    print(f"{r[0]:<20}{r[1]:<11}{r[2]:<12}{r[3]:>9.3f}{r[4]:>10.2f}{r[5]:>10.2f}{r[6]:>12}{r[7]:>10.2f}{r[8]:>12}")
