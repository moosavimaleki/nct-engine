import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';

const [bundle, candles, main, library, importName, timeframe] = process.argv.slice(2);
const require = createRequire(path.join(bundle, 'package.json'));
const { PineTS } = require('pinets');
const data = JSON.parse(fs.readFileSync(candles, 'utf8'));
const source = fs.readFileSync(main, 'utf8');
const libSource = fs.readFileSync(library, 'utf8');
const original = console.log;
console.log = (...args) => {
  const text = args.map(String).join(' ');
  const prefix = 'GO_NCT_TRACE|';
  const position = text.indexOf(prefix);
  if (position >= 0) original(text.slice(position + prefix.length));
};
const runtime = new PineTS(data, 'XAUUSD', timeframe, data.length);
runtime.setImportResolver((name) => {
  if (name !== importName) throw new Error('Unexpected Pine library: ' + name);
  return libSource;
});
try {
  await runtime.run(source);
} finally {
  console.log = original;
}
