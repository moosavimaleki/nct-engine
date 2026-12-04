"""Verify the Go engine against the stored independent 96-case PineTS matrix."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import gzip
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory, TemporaryFile

from compare import ROOT, diagnostic, go_projection, go_request, read_candles, rounded_equal


def stored(path):
    if path.exists():
        return path
    return path.with_suffix(path.suffix+'.gz')


def compare_case(path,binary):
    settings=json.loads((path/'input/settings.json').read_text())
    assert settings.pop('commission')==3.5
    candles=read_candles(stored(path/'input/candles.json'))
    trace=stored(path/'pinets/pinets-trace.log')
    opener=gzip.open if trace.suffix=='.gz' else open
    with TemporaryFile(mode='w+') as go_trace, opener(trace,'rt') as pine_trace:
        subprocess.run([binary,'replay'],input=json.dumps(go_request('complex',settings,candles)),
                       stdout=go_trace,stderr=subprocess.PIPE,text=True,check=True,timeout=140)
        go_trace.seek(0)
        expected_lines=(line.split('NCT_COMPAT|',1)[1] for line in pine_trace if 'NCT_COMPAT|' in line)
        first={}
        row_count=0
        expected=None
        for observed_line,expected_line in zip(go_trace,expected_lines,strict=True):
            expected=json.loads(expected_line)
            view=go_projection(json.loads(observed_line),'complex')
            target=dict(index=expected['bar'],up=expected['up'],down=expected['down'],
                        positions=expected['positions'],counts=expected['counts'][1:],profit=expected['profit'])
            row_count+=1
            for key in view:
                if key not in first and not rounded_equal(view[key],target[key]):
                    first[key]=dict(bar=view['index'],go=diagnostic(view[key]),pine=diagnostic(target[key]))
    assert row_count==len(candles),path
    return dict(case=path.name,bars=row_count,positions=len(expected['positions']),differences=first)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('matrix',type=Path)
    parser.add_argument('output',type=Path)
    parser.add_argument('--workers',type=int,default=3)
    args=parser.parse_args()
    cases=sorted(p for p in args.matrix.iterdir() if (p/'input/settings.json').is_file())
    if not cases:
        raise ValueError('No archived fixture directories')
    with TemporaryDirectory(prefix='nct-go-archived-') as tmp:
        binary=str(Path(tmp)/'nct-engine')
        subprocess.run(['go','build','-buildvcs=false','-o',binary,'./cmd/nct-engine'],check=True,cwd=ROOT)
        with ThreadPoolExecutor(max_workers=args.workers) as pool:
            result=list(pool.map(lambda p:compare_case(p,binary),cases))
    report=dict(cases=len(result),passed=sum(not r['differences'] for r in result),
                bars=sum(r['bars'] for r in result),results=result)
    args.output.write_text(json.dumps(report,indent=2)+'\n')
    print(f"{report['passed']}/{len(result)} equal across {report['bars']} candles")
    for row in result:
        if row['differences']:
            print(row['case'],json.dumps(row['differences'])[:700])
    return report['passed']!=len(result)


if __name__=='__main__':
    raise SystemExit(main())
