"""Verify the Go Complex implementation against a native TradingView CSV log."""

import argparse
import csv
import gzip
import hashlib
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

from compare import ROOT, FIELDS, go_projection, rounded_equal


SETTING_FIELDS = (
    'start_point', 'end_point', 'symmetry', 'pattern', 'buy', 'sell',
    'correction_enabled', 'correction_percent', 'min_candles', 'ratio_before',
    'ratio_before_percent', 'ratio_last', 'ratio_last_percent', 'advanced',
    'advanced_rules', 'symmetry_filter', 'sharp', 'max_span_enabled', 'max_span',
    'deposit', 'risk', 'free_risk', 'reward', 'commission',
)


def capture(path):
    bars, entries, exits = {}, [], []
    opener=gzip.open if path.suffix=='.gz' else open
    with opener(path,'rt',encoding='utf-8-sig',newline='') as stream:
        for record in csv.DictReader(stream):
            msg=record['Message']
            for prefix in ('NCT_COMPAT|','NCT_DEBUG_EVENT|'):
                if prefix not in msg:
                    continue
                row=json.loads(msg.split(prefix,1)[1])
                if prefix=='NCT_COMPAT|':
                    prior=bars.setdefault(row['bar'],row)
                    if prior!=row:
                        raise ValueError(f"Conflicting rows for bar {row['bar']}")
                elif row['kind']=='ENTRY':
                    entries.append(row)
                elif row['kind']=='EXIT':
                    exits.append(row)
    return bars,entries,exits


def audit(path, binary):
    rows,entries,exits=capture(path)
    if not rows:
        raise ValueError('No NCT_COMPAT rows in the TradingView CSV')
    first,last=min(rows),max(rows)
    if sorted(rows)!=list(range(first,last+1)):
        raise ValueError('TradingView CSV is missing bars inside the recorded range')
    config=rows[first]['config']
    if any(row['last']!=last or row['config']!=config for row in rows.values()):
        raise ValueError('TradingView CSV has mixed settings or misses the confirmed chart end')
    settings=dict(zip(SETTING_FIELDS,config,strict=True))
    if settings.pop('commission')!=3.5:
        raise ValueError('TradingView CSV uses a different commission')
    # In this recording the omitted bars are all outside the active window.
    # Two past OHLC rows used by the first examined pivot are present.
    if (first and first+2 > last-settings['start_point']+1) or rows[first]['up'] or rows[first]['down']:
        raise ValueError('TradingView CSV needs the full active window and its pivot warm-up')
    prefix=dict(zip(('open','high','low','close'),rows[first]['ohlc'],strict=True))
    prefix['time']=round(rows[first]['time']*1000)
    bars=[prefix]*first
    bars.extend(dict(time=round(rows[i]['time']*1000),
                     **dict(zip(('open','high','low','close'),rows[i]['ohlc'],strict=True)))
                for i in range(first,last+1))
    request=dict(mode='complex', settings=settings, trace=True, bars=bars)
    result=subprocess.run([binary,'replay'],input=json.dumps(request),capture_output=True,text=True,check=True)
    actual=[json.loads(line) for line in result.stdout.splitlines()][first:]
    mismatches=[]
    for got,idx in zip(actual,range(first,last+1),strict=True):
        expected=rows[idx]
        view=go_projection(got,'complex')
        target=dict(index=idx,up=expected['up'],down=expected['down'],positions=expected['positions'],
                    profit=expected['profit'],counts=expected['counts'][1:])
        different=[key for key,v in target.items() if not rounded_equal(view[key],v)]
        if different:
            mismatches.append(dict(bar=idx,fields=different))
    final=actual[-1]
    expected_entries=[[row[k] for k in ('position','bar','side','entry','sl','tp','pivot_bar','correction_bar','nodes')]
                      for row in entries]
    observed_entries=[[idx, p['entry_bar'],p['side'],p['entry'],p['stop'],p['target'],p['index_node'],
                       p['index_correction'],[[n[k] for k in FIELDS] for n in p['nodes']]]
                      for idx,p in enumerate(final['positions'] or [])]
    expected_exits=[[row[k] for k in ('position','bar','outcome')] for row in exits]
    observed_exits=[[row[k] for k in ('position','bar','kind')] for row in final['exits'] or []]
    csv_bytes=gzip.decompress(path.read_bytes()) if path.suffix=='.gz' else path.read_bytes()
    return dict(bars=len(actual), differences=mismatches, first_bar=first, last_bar=last,
                csv_sha256=hashlib.sha256(csv_bytes).hexdigest(),
                entries=len(entries), exits=len(exits),
                entries_equal=rounded_equal(observed_entries,expected_entries),
                exits_equal=rounded_equal(observed_exits,expected_exits))


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('csv',type=Path)
    parser.add_argument('output',type=Path)
    args=parser.parse_args()
    with TemporaryDirectory(prefix='nct-go-native-') as tmp:
        binary=str(Path(tmp)/'nct-engine')
        subprocess.run(['go','build','-buildvcs=false','-o',binary,'./cmd/nct-engine'],check=True,cwd=ROOT)
        result=audit(args.csv,binary)
    args.output.write_text(json.dumps(result,indent=2)+'\n')
    print(json.dumps({**result,'differences':result['differences'][:8]}))
    return bool(result['differences']) or not result['entries_equal'] or not result['exits_equal']


if __name__=='__main__':
    raise SystemExit(main())
