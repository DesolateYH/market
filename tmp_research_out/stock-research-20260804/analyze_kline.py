#!/usr/bin/env python3
"""从 kline json 算：最新收盘、年初至今涨跌幅、距年内最高回撤、近5日涨跌、年内最低以来涨幅"""
import json, glob, os, sys

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'raw')

def analyze(path):
    try:
        d = json.load(open(path))
    except Exception as e:
        return None
    dd = d.get('data')
    if not dd or not dd.get('klines'):
        return None
    rows = []
    for k in dd['klines']:
        p = k.split(',')
        rows.append({'date': p[0], 'close': float(p[2]), 'high': float(p[3]), 'low': float(p[4])})
    name = dd.get('name', '?')
    cur = rows[-1]
    # 年内数据（2026 年）
    ytd = [r for r in rows if r['date'].startswith('2026')]
    if not ytd:
        return None
    # 年初基准 = 2025 年最后一个交易日收盘（若有），否则年内首日开盘
    prev = [r for r in rows if r['date'] < '2026-01-01']
    base = prev[-1]['close'] if prev else ytd[0]['close']
    hi = max(ytd, key=lambda r: r['high'])
    lo = min(ytd, key=lambda r: r['low'])
    d5 = rows[-6]['close'] if len(rows) >= 6 else rows[0]['close']
    d20 = rows[-21]['close'] if len(rows) >= 21 else rows[0]['close']
    return {
        'name': name, 'date': cur['date'], 'close': cur['close'],
        'ytd_pct': (cur['close'] / base - 1) * 100,
        'ytd_base': base,
        'high': hi['high'], 'high_date': hi['date'],
        'drawdown_pct': (cur['close'] / hi['high'] - 1) * 100,
        'low': lo['low'], 'low_date': lo['date'],
        'from_low_pct': (cur['close'] / lo['low'] - 1) * 100,
        'd5_pct': (cur['close'] / d5 - 1) * 100,
        'd20_pct': (cur['close'] / d20 - 1) * 100,
        'bars': len(rows),
    }

if __name__ == '__main__':
    pats = sys.argv[1:] or ['kline_*.json']
    res = {}
    for pat in pats:
        for f in sorted(glob.glob(os.path.join(OUT, pat))):
            key = os.path.basename(f)[6:-5]
            r = analyze(f)
            if r:
                res[key] = r
            else:
                print(f"  !! {key} 数据为空/解析失败")
    print(f"\n{'标的':<20}{'名称':<20}{'K线末日':<12}{'收盘':>10}{'年初至今':>10}{'距年内高':>10}{'年内低以来':>11}{'近5日':>9}{'近20日':>9}")
    print('-' * 120)
    for k, r in res.items():
        print(f"{k:<20}{r['name']:<20}{r['date']:<12}{r['close']:>10.2f}{r['ytd_pct']:>9.2f}%{r['drawdown_pct']:>9.2f}%{r['from_low_pct']:>10.2f}%{r['d5_pct']:>8.2f}%{r['d20_pct']:>8.2f}%")
    print('-' * 120)
    print("\n年内高点/低点明细：")
    for k, r in res.items():
        print(f"  {k:<18} 年内高 {r['high']:>9.2f} ({r['high_date']})   年内低 {r['low']:>9.2f} ({r['low_date']})   年初基准 {r['ytd_base']:.2f}")
    json.dump(res, open(os.path.join(os.path.dirname(OUT), 'kline_summary.json'), 'w'), ensure_ascii=False, indent=1)
