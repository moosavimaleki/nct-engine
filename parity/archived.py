"""Verify Complex against the frozen 96-case PineTS matrix, with optional fresh PineTS."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import gzip
import json
import lzma
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory, TemporaryFile

from compare import ROOT, SCRIPT_PATH, diagnostic, go_projection, go_request, read_candles, rounded_equal


PREFIX = 'NCT_COMPAT|'
IMPORT = 'aliarjxzbnm/nLib_Range_ex_2_developer/10'


def stored(path):
    for suffix in ('', '.gz', '.xz'):
        candidate = path.with_suffix(path.suffix+suffix)
        if candidate.is_file():
            return candidate
    raise FileNotFoundError(path)


def open_trace(path):
    opener = {'.xz': lzma.open, '.gz': gzip.open}.get(path.suffix, open)
    return opener(path, 'rt', encoding='utf-8')


def project_pine(row):
    return dict(index=row['bar'], up=row['up'], down=row['down'],
                positions=row['positions'], counts=row['counts'][1:], profit=row['profit'])


def compare_rows(observed_lines, expected_lines, projection):
    mismatches = {}
    count = 0
    last = None
    for observed_line, expected_line in zip(observed_lines, expected_lines, strict=True):
        expected = json.loads(expected_line)
        view = projection(json.loads(observed_line))
        target = project_pine(expected)
        for key in view:
            if key not in mismatches and not rounded_equal(view[key], target[key]):
                mismatches[key] = dict(bar=target['index'], actual=diagnostic(view[key]),
                                       reference=diagnostic(target[key]))
        last = expected
        count += 1
    return count, last, mismatches


def reference_lines(trace):
    return (line.split(PREFIX, 1)[1] for line in trace if PREFIX in line)


def rerun_pine(case, bundle, trace_path):
    with TemporaryDirectory(prefix='nct-go-matrix-pine-') as tmp:
        temp = Path(tmp)
        candle_path = temp/'candles.json'
        with open_trace(stored(case/'input/candles.json')) as stream:
            candle_path.write_text(stream.read(), encoding='utf-8')
        source = temp/'executed.pine'
        with open_trace(stored(case/'pinets/executed.pine')) as stream:
            source.write_text(stream.read(), encoding='utf-8')
        library = case.parent/'reference/source-library.pine'
        if not library.is_file():
            library = case/'input/source-library.pine'
        market = json.loads((case/'input/market.json').read_text())
        cmd = ['node', str(SCRIPT_PATH/'pine.mjs'), str(bundle), str(candle_path), str(source),
               str(library.resolve()), IMPORT, market['pinets_timeframe'], PREFIX]
        with TemporaryFile(mode='w+') as fresh, open_trace(trace_path) as archived:
            subprocess.run(cmd, stdout=fresh, stderr=subprocess.PIPE, text=True, check=True, timeout=180)
            fresh.seek(0)
            count, _, differences = compare_rows(fresh, reference_lines(archived), project_pine)
    return count, differences


def compare_case(path, binary, pinets=None):
    settings = json.loads((path/'input/settings.json').read_text())
    if settings.pop('commission') != 3.5:
        raise ValueError(f'Unexpected commission in {path.name}')
    candles = read_candles(stored(path/'input/candles.json'))
    trace = stored(path/'pinets/pinets-trace.log')
    with TemporaryFile(mode='w+') as go_trace, open_trace(trace) as pine_trace:
        request = json.dumps(go_request('complex', settings, candles))
        subprocess.run([binary, 'replay'], input=request, stdout=go_trace,
                       stderr=subprocess.PIPE, text=True, check=True, timeout=140)
        go_trace.seek(0)
        count, last, differences = compare_rows(go_trace, reference_lines(pine_trace),
                                                 lambda row: go_projection(row, 'complex'))
    if count != len(candles) or last is None:
        raise ValueError(f'{path.name}: expected {len(candles)} rows, compared {count}')
    result = dict(case=path.name, bars=count, positions=len(last['positions']), differences=differences)
    if pinets is not None:
        fresh_count, fresh_differences = rerun_pine(path, pinets, trace)
        if count != fresh_count:
            raise ValueError(f'{path.name}: fresh PineTS compared {fresh_count} rows, expected {count}')
        result['fresh_pinets_differences'] = fresh_differences
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('matrix', type=Path)
    parser.add_argument('output', type=Path)
    parser.add_argument('--workers', type=int, default=3)
    parser.add_argument('--case', action='append', help='Run one exact case ID; repeat for more cases.')
    parser.add_argument('--rerun-pine', action='store_true', help='Also regenerate the original PineTS trace.')
    parser.add_argument('--pinets', type=Path, default=SCRIPT_PATH/'pinets')
    args = parser.parse_args()
    cases = {p.name: p for p in sorted(args.matrix.iterdir()) if (p/'input/settings.json').is_file()}
    manifest = args.matrix/'manifest.json'
    if manifest.is_file():
        ids = {case['id'] for case in json.loads(manifest.read_text())['cases']}
        if ids != cases.keys():
            parser.error('Fixture directories differ from the matrix manifest')
    if not cases:
        parser.error('No archived fixture directories')
    if args.case and not set(args.case).issubset(cases):
        parser.error('Unknown case ID')
    selected = list(cases) if not args.case else list(dict.fromkeys(args.case))
    bundle = args.pinets.resolve() if args.rerun_pine else None
    if bundle is not None:
        version = bundle/'node_modules/pinets/package.json'
        if not version.is_file() or json.loads(version.read_text())['version'] != '0.13.1':
            parser.error('Install the locked PineTS 0.13.1 dependency under --pinets')
    with TemporaryDirectory(prefix='nct-go-archived-') as tmp:
        binary = str(Path(tmp)/'nct-engine')
        subprocess.run(['go', 'build', '-buildvcs=false', '-o', binary, './cmd/nct-engine'],
                       check=True, cwd=ROOT)
        with ThreadPoolExecutor(max_workers=args.workers) as pool:
            result = list(pool.map(lambda name: compare_case(cases[name], binary, bundle), selected))
    failures = [r for r in result if r['differences'] or r.get('fresh_pinets_differences')]
    report = dict(cases=len(result), passed=len(result)-len(failures), bars=sum(r['bars'] for r in result),
                  reran_pine=args.rerun_pine, results=result)
    args.output.write_text(json.dumps(report, indent=2)+'\n')
    print(f"{report['passed']}/{len(result)} equal across {report['bars']} candles")
    for row in failures:
        print(row['case'], json.dumps(row['differences'] or row['fresh_pinets_differences'])[:700])
    return bool(failures)


if __name__ == '__main__':
    raise SystemExit(main())
