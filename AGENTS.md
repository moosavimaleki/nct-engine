# NCT engine development

## Pine compatibility

- Match the historical behavior of the Pine entry point. Go's node mode follows [node.pine](pinescript/node.pine) with [Lib_NCT/1](pinescript/Lib_NCT.pine). Go's complex mode follows [complex.pine](pinescript/complex.pine) with the [Range library](pinescript/nLib_Range_ex_2_developer.pine).
- Compare the two implementations with identical OHLC, chronological order, bar indices, chart end boundaries, and settings. Compare each candle's upward and downward nodes in order, including node numbers, pivot and correction indices, and prices. For Complex also check positions, exit ordering, TP/SL/FR counts, and displayed balance.
- Use the locked PineTS runtime for regression tests across settings. Use a matching original TradingView Pine Logs export to resolve questions about TradingView behavior. Confirm the source version and settings before interpreting a difference. The bundled native Complex capture uses the historical last-node correction, while the current seven-input version uses positional corrections.
- Preserve the original Pine sources, market data, and expected traces. Never regenerate expected results from the Go engine or adjust tolerances to hide a mismatch. When results differ, report the first candle, setting, field, and both values. Record any newly verified variant as a separate fixture.
- Scope all parity claims to the tested inputs, Pine version, runtime, and historical bars. Live intrabar behavior needs independent evidence.

## Before finishing an engine change

Run the Go tests, all 96 archived Complex cases, and the native TradingView capture. For changes to counting, rounding, input defaults, or trade rules, also run the fresh PineTS comparison and add or rerun the case covering the changed behavior.

Run the stress suite for changes involving settings, price gaps, chart boundaries, or logarithmic counting. Its logarithmic checks require the original Pine to produce a structural node difference when only that setting changes.

```bash
go test -race ./...
python3 parity/archived.py parity/fixtures/complex-pinets-matrix /tmp/nct-complex-matrix.json
python3 parity/native.py parity/fixtures/complex-tradingview-native/tradingview-original.csv.gz /tmp/nct-tradingview-native.json
npm ci --prefix parity/pinets
python3 parity/compare.py --output /tmp/nct-pinets-fresh.json
python3 parity/compare.py --stress --output /tmp/nct-pinets-stress.json
```

[Fixture locations, provenance, settings and reproduction steps](docs/PINE_PARITY.fa.md)
