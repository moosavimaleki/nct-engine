import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';

const [bundle, candles, main, library, importName, timeframe, prefix = 'GO_NCT_TRACE|'] = process.argv.slice(2);
const require = createRequire(path.join(bundle, 'package.json'));
const { PineTS, Indicator } = require('pinets');
const data = JSON.parse(fs.readFileSync(candles, 'utf8'));
const source = fs.readFileSync(main, 'utf8');
const libSource = fs.readFileSync(library, 'utf8');
const original = console.log;
console.log = (...args) => {
  const text = args.map(String).join(' ');
  const position = text.indexOf(prefix);
  if (position >= 0) original(text.slice(position + prefix.length));
};
const runtime = new PineTS(data, 'XAUUSD', timeframe, data.length);
runtime.setImportResolver((name) => {
  if (name !== importName) throw new Error('Unexpected Pine library: ' + name);
  return libSource;
});
try {
  const script = prefix === 'NCT_COMPAT|'
    ? new Indicator(source, {
      'Export compatibility trace': true,
      'Every confirmed bar (can exceed log limits)': true,
    })
    : source;
  await runtime.run(script);
} finally {
  console.log = original;
}
