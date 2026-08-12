import json, glob, os

NAMES = {
    '1.000001': '上证指数', '0.399006': '创业板指', '1.000688': '科创50', '1.000300': '沪深300',
    '1.588170': '科创半导体ETF华夏(588170)', '0.159516': '半导体设备ETF国泰(159516)',
    '1.513310': '中韩半导体ETF华泰柏瑞(513310)', '1.513050': '中概互联网ETF易方达(513050)',
    '1.513180': '恒生科技ETF华夏(513180)', '0.159326': '电网设备ETF华夏(159326)',
    '0.159611': '电力ETF广发(159611)', '1.515790': '光伏ETF华泰柏瑞(515790)',
    '0.159206': '卫星ETF永赢(159206)', '0.159530': '机器人ETF易方达(159530)',
    '1.515880': '通信ETF国泰(515880)', '1.510880': '红利ETF华泰柏瑞(510880)',
    '1.513120': '港股创新药ETF广发(513120)', '1.512800': '银行ETF华宝(512800)',
    '0.159941': '纳指ETF广发(159941)', '1.512660': '军工ETF国泰(512660)',
    '100.NDX': '纳斯达克100', '100.HSI': '恒生指数',
}

print(f"{'标的':<32}{'最新':>10}{'年初至今':>10}{'距年内高':>10}{'年内高点日':>12}{'近5日':>9}{'近20日':>9}{'距年内低':>10}")
rows = []
for f in sorted(glob.glob('raw/kline/*.json')):
    sid = os.path.basename(f)[:-5]
    try:
        d = json.load(open(f, encoding='utf-8'))
    except Exception:
        print(sid, 'PARSE-FAIL'); continue
    dat = (d or {}).get('data')
    if not dat or not dat.get('klines'):
        print(sid, 'EMPTY'); continue
    ks = [k.split(',') for k in dat['klines']]
    # 每行: 日期,开,收,高,低,成交量,成交额
    ys = [k for k in ks if k[0] >= '2026-01-01']
    if not ys:
        print(sid, 'NO-YTD'); continue
    prev_year_close = None
    for k in ks:
        if k[0] < '2026-01-01':
            prev_year_close = float(k[2])
    base = prev_year_close if prev_year_close else float(ys[0][1])
    last = float(ys[-1][2])
    hi = max(float(k[3]) for k in ys)
    hi_day = [k[0] for k in ys if float(k[3]) == hi][0]
    lo = min(float(k[4]) for k in ys)
    ytd = (last / base - 1) * 100
    from_hi = (last / hi - 1) * 100
    from_lo = (last / lo - 1) * 100
    d5 = (last / float(ys[-6][2]) - 1) * 100 if len(ys) > 6 else float('nan')
    d20 = (last / float(ys[-21][2]) - 1) * 100 if len(ys) > 21 else float('nan')
    name = NAMES.get(sid, sid)
    print(f"{name:<32}{last:>10.3f}{ytd:>+10.2f}{from_hi:>+10.2f}{hi_day:>12}{d5:>+9.2f}{d20:>+9.2f}{from_lo:>+10.2f}")
    rows.append(dict(sid=sid, name=name, last=last, ytd=ytd, from_hi=from_hi, hi_day=hi_day, d5=d5, d20=d20, from_lo=from_lo, last_date=ys[-1][0]))
json.dump(rows, open('kline_summary.json', 'w', encoding='utf-8'), ensure_ascii=False, indent=1)
print('\n最后一根K线日期样本:', rows[0]['last_date'] if rows else 'NA')
