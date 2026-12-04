"""Run independent PineTS and Go on shared OHLC and compare every bar."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import gzip
import hashlib
import json
import math
from pathlib import Path
import random
import re
import subprocess
from tempfile import TemporaryDirectory

from stress_cases import dataset_metrics, gapped_ranges, logarithmic_witnesses, stress_jobs, wide_minutes

def digest(text):
    return hashlib.sha256(text.encode()).hexdigest()


ROOT = Path(__file__).resolve().parents[1]
SCRIPT_PATH = ROOT / 'parity'
TRACE = (SCRIPT_PATH / 'trace.pine').read_text()
FIELDS = ('number_node', 'index_pre_node', 'index_node', 'index_correction',
          'low_pre_node', 'high_node', 'low_correction', 'amount_correction')


def literal(value):
    return json.dumps(value, ensure_ascii=False)


def set_default(source, name, value):
    expression = (rf"(^\s*{re.escape(name)}\s*=\s*input\.\w+\s*\(\s*)"
                  r"""(?:'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"|[^,]+)(,)""")
    text, count = re.subn(expression, lambda m: m[1]+literal(value)+m[2], source, count=1, flags=re.M)
    if count != 1:
        raise ValueError(f'Pine input missing: {name}')
    return text


def prepare_source(nct2, mode, settings, candles):
    source = (nct2/'pinescript'/f'{mode}.pine').read_text()
    trace = (SCRIPT_PATH / f'{mode}-trace.pine').read_text()
    if mode == 'node':
        local_library = nct2/'pinescript/Lib_NCT.pine'
        if local_library.is_file():
            library = local_library.read_text()
        else:
            original = (nct2/'nct_script_original.md').read_text()
            marker = '//#region ———————————————————— Example Code'
            library = original[original.index('//@version'):original.index(marker)]
        source = set_default(source, 'startPoint', settings.get('start_point', 2200))
        source = set_default(source, 'endTime', int(settings.get('end_time') or candles[-1]['openTime']+1))
        source = set_default(source, 'swCalcSimetry', settings.get('symmetry', True))
        source = set_default(source, 'swCalcLogarithm', settings.get('logarithmic', True))
        source = set_default(source, 'swPrintNodeJson', False)
        source = set_default(source, 'showLoggerStatusLabel', False)
        return source+'\n'+TRACE+'\n'+trace, library, 'aliarjxzbnm/Lib_NCT/1'
    library = (nct2/'pinescript/nLib_Range_ex_2_developer.pine').read_text()
    inputs = {
        'buy':'swBackTest_Buy','sell':'swBackTest_Sell','pattern':'swBackTest_xxx',
        'ratio_before':'isCheckPercentNode_0toNode_1','ratio_before_percent':'max_percent_Node_0toNode_1',
        'ratio_last':'isCheckPercentLastNodeToBeforNode','ratio_last_percent':'max_percent_lastNodeToBeforNode',
        'advanced':'useAdvancedRatioRules','advanced_rules':'advancedRatioRules',
        'symmetry_filter':'isCheckSimmetryDouble','sharp':'isCheckSharpNode1_2',
        'max_span_enabled':'isCheckMaxAmountNodes','max_span':'max_AmountNodes',
        'deposit':'deposit','risk':'risk','free_risk':'freeRisk','reward':'reward',
    }
    for key, name in inputs.items():
        if key in settings:
            source = set_default(source, name, settings[key])
    for key, prefix in (('correction_enabled','isCheckCorrection'),('correction_percent','max_percent_correction'),
                        ('min_candles','max_size_candles')):
        if key in settings:
            for suffix, value in zip(('Node_1','BeforLastNode','LastNode','Node_4','Node_5','Node_6','Node_7'),settings[key],strict=True):
                source = set_default(source, prefix+suffix, value)
    for key, tag in (('start_point','starting point'),('end_point','end point'),('symmetry','Calc Nodes with Simetry')):
        if key in settings:
            source,count = re.subn(r"(input(?:\.int)?\(\s*)[^,]+(,\s*'"+tag+"')",
                                   lambda m: m[1]+literal(settings[key])+m[2],source,count=1)
            if count!=1:
                raise ValueError(f'Pine input missing: {tag}')
    return source+'\n'+TRACE+'\n'+trace, library, 'aliarjxzbnm/nLib_Range_ex_2_developer/10'


def read_candles(path):
    opener = gzip.open if path.suffix=='.gz' else open
    with opener(path,'rt') as stream:
        return json.load(stream)


def go_request(mode, settings, candles):
    bars = [dict(time=int(c['openTime']), **{key:c[key] for key in ('open','high','low','close')})
            for c in candles]
    return dict(mode=mode, settings=dict(settings,numeric_mode='pinets'), bars=bars, trace=True)


def rounded_equal(a,b):
    if type(a) is list and type(b) is list:
        return len(a)==len(b) and all(rounded_equal(x,y) for x,y in zip(a,b))
    if type(a) in (float,int) and type(b) in (float,int):
        return math.isclose(a,b,abs_tol=1e-7,rel_tol=0.0)
    return type(a) is type(b) and a==b


def diagnostic(value):
    if isinstance(value, float) and not math.isfinite(value):
        return str(value)
    if isinstance(value, list):
        return [diagnostic(item) for item in value]
    return value


def mismatch_at(bar, actual, reference):
    if isinstance(actual, list) and isinstance(reference, list):
        first = next((i for i, (a, b) in enumerate(zip(actual, reference)) if not rounded_equal(a, b)),
                     min(len(actual), len(reference)))
        return dict(bar=bar, item=first, go_count=len(actual), pine_count=len(reference),
                    go=diagnostic(actual[first] if first < len(actual) else None),
                    pine=diagnostic(reference[first] if first < len(reference) else None))
    return dict(bar=bar, go=diagnostic(actual), pine=diagnostic(reference))


def go_projection(row,mode):
    result={name:[[node[k] for k in FIELDS] for node in row[name] or []] for name in ('up','down')}
    result['index']=row['index']
    if mode=='complex':
        stats=row['statistics']
        result.update(
            positions=[[pos[k] for k in ('side','entry','stop','amount','closed','free_risk')]
                       for pos in row['positions'] or []],
            counts=[stats[k] for k in ('tp','sl','fr')],
            profit={'positive_infinity':math.inf,'negative_infinity':-math.inf}.get(
                stats.get('profit_state'), stats['profit']),
        )
    return result


def compare(case, nct2, bundle, binary, work):
    name, mode, settings, candles, timeframe = case
    source,lib,import_name=prepare_source(nct2,mode,settings,candles)
    path=work/name
    path.mkdir()
    candle_json=json.dumps(candles)
    for file, value in (('candles.json',candle_json),('trace.pine',source),('library.pine',lib)):
        (path/file).write_text(value)
    command=['node',str(SCRIPT_PATH/'pine.mjs'),str(bundle),str(path/'candles.json'),
             str(path/'trace.pine'),str(path/'library.pine'),import_name,timeframe]
    with (path/'pine.jsonl').open('w+') as pine_trace, (path/'go.jsonl').open('w+') as go_trace:
        pine=subprocess.run(command,stdout=pine_trace,stderr=subprocess.PIPE,text=True,timeout=140)
        if pine.returncode:
            return dict(case=name,error=pine.stderr[-2200:])
        request=go_request(mode,settings,candles)
        go=subprocess.run([binary,'replay'],input=json.dumps(request),stdout=go_trace,
                          stderr=subprocess.PIPE,text=True,timeout=100)
        if go.returncode:
            return dict(case=name,error=go.stderr[-2200:])
        pine_trace.seek(0)
        go_trace.seek(0)
        differences={}
        expected=None
        row_count=0
        for line_ref,line_go in zip(pine_trace,go_trace,strict=True):
            expected=json.loads(line_ref)
            output=go_projection(json.loads(line_go),mode)
            row_count+=1
            for key in output:
                if not rounded_equal(output[key],expected[key]) and key not in differences:
                    differences[key] = mismatch_at(output['index'], output[key], expected[key])
        if row_count!=len(candles):
            return dict(case=name,error=f'rows: {row_count}, expected {len(candles)}')
    return dict(case=name, mode=mode, timeframe=timeframe, bars=row_count, differences=differences,
                settings=settings, candles_sha256=digest(candle_json),
                pine_sha256=digest(source), library_sha256=digest(lib),
                final_up=len(expected['up']),final_down=len(expected['down']),
                final_positions=len(expected.get('positions',[])), final_counts=expected.get('counts'))


def synthetic():
    generator=random.Random(501)
    price=40000
    bars=[]
    for i in range(250):
        if i%7==0:
            price+=generator.choice((-300,300))
        opening=price
        price+=generator.choice((-120,-80,-30,0,15,50,100))
        high=max(opening,price)+generator.choice((0,10,40))
        low=min(opening,price)-generator.choice((0,10,30))
        t=1767225600000+i*60000
        bars.append(dict(open=opening/100,high=high/100,low=low/100,close=price/100,
                         volume=1,openTime=t,closeTime=t+59999))
    return bars


def cases_for(fixtures, quick):
    datasets=[]
    for name,timeframe in [('range2026-w00-default','100R'),('range2026-w07-default','100R'),
                           ('m1blackbull2024-w00-default','1'),('m1blackbull2025-w02-default','1'),
                           ('m1mixed2026-w07-default','1')]:
        case=fixtures/name/'input'
        path=case/'candles.json'
        if not path.exists():
            path=path.with_suffix('.json.gz')
        candles=read_candles(path)
        datasets.append((name.split('-default')[0],timeframe,candles[-(180 if quick else 3000):]))
    if quick: datasets=datasets[::2]
    datasets.append(('synthetic','1',synthetic()))
    clear=dict(correction_enabled=[False]*7,min_candles=[0]*7,ratio_before=False,
               ratio_last=False,symmetry_filter=False,sharp=False,max_span_enabled=False)
    for name,timeframe,candles in datasets:
        for i,settings in enumerate([
            dict(start_point=min(2200,len(candles)),end_time=None,symmetry=True,logarithmic=True),
            dict(start_point=min(350,len(candles)),end_time=None,symmetry=False,logarithmic=False),
            dict(start_point=min(700,len(candles)),end_time=int(candles[-32]['openTime']),symmetry=False,logarithmic=True),
            dict(start_point=min(1500,len(candles)),end_time=int(candles[-120]['openTime'])+1,symmetry=True,logarithmic=False),
        ]):
            yield f'{name}-node-{i}', 'node', settings, candles, timeframe
        for i, settings in enumerate([
            {},
            dict(clear, pattern=8888, start_point=min(2200,len(candles)), free_risk=100),
            dict(clear, pattern=1211, start_point=min(1200,len(candles)), end_point=18,
                 symmetry=False, correction_enabled=[False,False,True,False,False,False,False],
                 correction_percent=[50,50,86,50,50,50,50],min_candles=[0,0,4,0,0,0,0], risk=1),
            dict(clear, pattern=888, buy=False, advanced=True,advanced_rules='1<3:10',reward=1.5),
            dict(clear, pattern=88, sell=False, sharp=True,max_span_enabled=True,max_span=15),
            dict(clear, pattern=8, ratio_before=True,ratio_last=True, ratio_before_percent=20,ratio_last_percent=10),
        ]):
            yield f'{name}-complex-{i}', 'complex', settings, candles, timeframe


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--nct2',type=Path,default=ROOT,
                        help='Pine source root (defaults to this repository)')
    parser.add_argument('--pinets',type=Path,default=SCRIPT_PATH/'pinets')
    parser.add_argument('--fixtures',type=Path,default=SCRIPT_PATH/'fixtures'/'complex-pinets-matrix')
    parser.add_argument('--output',type=Path,required=True)
    suite = parser.add_mutually_exclusive_group()
    suite.add_argument('--quick',action='store_true')
    suite.add_argument('--stress',action='store_true',help='Test gapped OHLC, wide prices and additional settings.')
    parser.add_argument('--workers',type=int,default=2)
    args=parser.parse_args()
    args.output.parent.mkdir(exist_ok=True,parents=True)
    version=json.loads((args.pinets/'node_modules/pinets/package.json').read_text())['version']
    if version!='0.13.1':
        raise ValueError(f'PineTS 0.13.1 fixture reference required, found {version}')
    report = {}
    with TemporaryDirectory(prefix='nct-go-parity-') as tmp:
        path=Path(tmp)
        binary=str(path/'nct-engine')
        subprocess.run(['go','build','-buildvcs=false','-o',binary,'./cmd/nct-engine'],check=True,cwd=ROOT)
        if args.stress:
            datasets = [('wide-m1', '1', wide_minutes()), ('gapped-100r', '100R', gapped_ranges())]
            jobs = stress_jobs(datasets)
        else:
            jobs = cases_for(args.fixtures,args.quick)
        with ThreadPoolExecutor(max_workers=args.workers) as pool:
            results=list(pool.map(lambda case:compare(case,args.nct2,args.pinets,binary,path),jobs))
        passed_cases = {row['case'] for row in results if not row.get('error') and not row.get('differences')}
        if args.stress:
            report['datasets'] = {name: dataset_metrics(candles) for name, _, candles in datasets}
            report['logarithmic_witnesses'] = logarithmic_witnesses(datasets, path, passed_cases)
    passed = len(passed_cases)
    report.update(cases=len(results), passed=passed, bars=sum(r.get('bars',0) for r in results),
                  pinets_version=version, results=results)
    args.output.write_text(json.dumps(report,indent=2)+'\n')
    print(f'{passed}/{len(results)} matched: {args.output}')
    for row in results:
        if row.get('error') or row.get('differences'):
            print(row['case'],row.get('error') or json.dumps(row['differences'])[:900])
    missing_witness = any(witness['difference'] is None for witness in report.get('logarithmic_witnesses', []))
    if missing_witness:
        print('Stress matrix did not establish a logarithmic node difference for every mode pair')
    return passed != len(results) or missing_witness


if __name__=='__main__':
    raise SystemExit(main())
