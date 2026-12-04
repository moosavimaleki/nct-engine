"""Reproducible OHLC and settings for Pine parity at gaps and price extremes."""

import json
import random


START_MS = 1767225600000
MINUTE_MS = 60_000


def candle(opening, high, low, close, start, duration):
    return dict(open=opening / 100, high=high / 100, low=low / 100, close=close / 100,
                volume=1, openTime=start, closeTime=start + duration - 1)


def wide_minutes():
    """Five price regimes with separate price jumps and skipped minutes."""
    rng = random.Random(261204)
    anchors = (2800, 17000, 115000, 920000, 2500000)
    close = anchors[0]
    timestamp = START_MS
    bars = []
    for i in range(5120):
        if i and i % 467 == 0:
            timestamp += (61 if i % 2 else 2880) * MINUTE_MS
        anchor = anchors[i // 1024]
        opening = anchor if i % 1024 == 0 else close
        if i % 43 == 7:
            opening = opening * (118 if (i // 43) % 2 == 0 else 81) // 100
        drift = (anchor - opening) // 27
        change = rng.choice((-47, -38, -27, -13, -7, 0, 9, 19, 32, 45, 50))
        close = opening if i % 37 == 0 else opening + drift + opening * change // 1000
        wick = max(1, opening // 300)
        high = max(opening, close) + wick * rng.randrange(4)
        low = min(opening, close) - wick * rng.randrange(4)
        bars.append(candle(opening, high, low, close, timestamp, MINUTE_MS))
        timestamp += MINUTE_MS
    return bars


def gapped_ranges():
    """Fixed one-dollar bars with price gaps, dojis and equal timestamps."""
    rng = random.Random(100261204)
    timestamp = START_MS
    close = 400000
    bars = []
    for i in range(2400):
        if i:
            timestamp += rng.choice((0, 1000, 3000, 9000, 22000))
        if i % 331 == 330:
            timestamp += 65 * MINUTE_MS
        opening = close
        if i % 29 == 15:
            opening += 630 if (i // 29) % 2 == 0 else -570
        sign = rng.choice((-1, 1))
        wick = rng.choice((0, 0, 5, 23, 58, 80))
        low = opening - (wick if sign == 1 else 100 - wick)
        high = low + 100
        close = opening if i % 17 == 0 else (high if sign == 1 else low)
        bars.append(candle(opening, high, low, close, timestamp, 1))
    return bars


def dataset_metrics(bars):
    pairs = list(zip(bars, bars[1:]))
    gaps = [round(current['open'] - previous['close'], 2) for previous, current in pairs]
    return dict(
        bars=len(bars),
        low=min(bar['low'] for bar in bars),
        high=max(bar['high'] for bar in bars),
        max_gap_up=max(gaps),
        max_gap_down=min(gaps),
        separated_ranges_up=sum(b['low'] > a['high'] for a, b in pairs),
        separated_ranges_down=sum(b['high'] < a['low'] for a, b in pairs),
        timestamp_gaps_over_minute=sum(b['openTime'] - a['openTime'] > MINUTE_MS for a, b in pairs),
        same_timestamps=sum(b['openTime'] == a['openTime'] for a, b in pairs),
        dojis=sum(bar['open'] == bar['close'] for bar in bars),
    )


def node_profiles(candles):
    full_window = min(5000, len(candles))
    for symmetry in (False, True):
        for logarithmic in (False, True):
            name = ('log' if logarithmic else 'linear') + ('-sym' if symmetry else '-plain')
            yield name, dict(start_point=full_window, end_time=None,
                             symmetry=symmetry, logarithmic=logarithmic)
    # Use a window whose end can actually be inside a timestamp gap, or exactly
    # on the opening timestamp of the first bar after it.
    tail = candles[-790:]
    before, after = next((a['openTime'], b['openTime']) for a, b in zip(tail, tail[1:])
                         if b['openTime'] - a['openTime'] > MINUTE_MS)
    yield 'end-in-gap', dict(start_point=790, end_time=(before + after) // 2, symmetry=True, logarithmic=True)
    yield 'end-after-gap', dict(start_point=790, end_time=after, symmetry=True, logarithmic=True)
    yield 'before-chart', dict(start_point=300, end_time=candles[0]['openTime'] - 1, symmetry=False, logarithmic=False)
    yield 'after-chart', dict(start_point=300, end_time=candles[-1]['openTime'] + MINUTE_MS, symmetry=False, logarithmic=False)
    yield 'one-bar', dict(start_point=1, end_time=None, symmetry=True, logarithmic=False)


def complex_profiles(candles):
    clear = dict(start_point=710, pattern=8888, correction_enabled=[False] * 7,
                 min_candles=[0] * 7, ratio_before=False, ratio_last=False,
                 symmetry_filter=False, sharp=False, max_span_enabled=False)
    yield 'long-window', dict(start_point=min(len(candles), 5000))
    yield 'wildcard', clear
    yield 'no-symmetry', dict(clear, symmetry=False)
    yield 'buy-only', dict(clear, sell=False, reward=0.75, free_risk=75, risk=1)
    yield 'sell-only', dict(clear, buy=False, reward=2, free_risk=200, risk=2.5)
    yield 'neither-side', dict(clear, buy=False, sell=False)
    yield 'reward-double', dict(clear, reward=2)
    yield 'one-bar', dict(clear, start_point=1, pattern=8)
    yield 'end-offset', dict(clear, end_point=47, reward=1.5, free_risk=100)
    yield '1211-c', dict(clear, pattern=1211, correction_enabled=[False, False, True, False, False, False, False],
                         correction_percent=[50, 50, 86, 50, 50, 50, 50], min_candles=[0, 0, 4, 0, 0, 0, 0])
    yield '1211-d', dict(clear, pattern=1211, correction_enabled=[False, False, False, True, False, False, False],
                         correction_percent=[50, 50, 50, 86, 50, 50, 50], min_candles=[0, 0, 0, 4, 0, 0, 0])
    seven = dict(clear, pattern=8888888, correction_enabled=[True] * 7)
    yield 'seven-loose', dict(seven, correction_percent=[5, 10, 5, 10, 5, 8, 5],
                             min_candles=[1, 2, 3, 4, 5, 6, 7])
    yield 'seven-strict', dict(seven, correction_percent=[30, 50, 86, 101, 75, 120, 45],
                              min_candles=[1, 2, 4, 7, 10, 14, 21])
    yield 'advanced-ratios', dict(clear, advanced=True, advanced_rules='4<1:40|3<2:20')
    ratio_filters = dict(clear, pattern=888, ratio_before=True, ratio_last=True)
    yield 'legacy-ratios-loose', dict(ratio_filters, ratio_before_percent=-120.5, ratio_last_percent=-95)
    yield 'legacy-ratios-strict', dict(ratio_filters, ratio_before_percent=45.5, ratio_last_percent=90)
    yield 'sharp-span', dict(clear, pattern=88, sharp=True, max_span_enabled=True, max_span=7.25)
    yield 'double-symmetry', dict(clear, pattern=888, symmetry_filter=True)


def stress_jobs(datasets):
    for name, timeframe, candles in datasets:
        for mode, profiles in (('node', node_profiles(candles)), ('complex', complex_profiles(candles))):
            for label, settings in profiles:
                yield f'{name}-{mode}-{label}', mode, settings, candles, timeframe


def first_structural_difference(linear, logarithmic):
    """Find a bar where the original Pine produces genuinely different nodes."""
    with linear.open() as linear_trace, logarithmic.open() as log_trace:
        for a, b in zip(linear_trace, log_trace, strict=True):
            before, after = json.loads(a), json.loads(b)
            for side in ('up', 'down'):
                nodes_linear = [node[:4] for node in before[side]]
                nodes_log = [node[:4] for node in after[side]]
                if nodes_linear != nodes_log:
                    return dict(bar=before['index'], side=side, linear=nodes_linear, logarithmic=nodes_log)
    return None


def logarithmic_witnesses(datasets, work, passed):
    witnesses = []
    for name, _, candles in datasets:
        for symmetry in ('plain', 'sym'):
            linear = f'{name}-node-linear-{symmetry}'
            logarithmic = f'{name}-node-log-{symmetry}'
            difference = None
            if linear in passed and logarithmic in passed:
                difference = first_structural_difference(work / linear / 'pine.jsonl',
                                                         work / logarithmic / 'pine.jsonl')
                if difference:
                    difference['open_time_ms'] = candles[difference['bar']]['openTime']
            witnesses.append(dict(dataset=name, symmetry=symmetry == 'sym', difference=difference))
    return witnesses
