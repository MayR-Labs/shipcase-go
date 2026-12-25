'use strict';
// Turns scripts into V8 bytecode. Run by the same Node that the app will get:
//   node compile.cjs list.json
// where the list has [source, output] pairs.

const fs = require('node:fs');
const Module = require('node:module');
const v8 = require('node:v8');
const vm = require('node:vm');

// Every function has to be compiled now, with the positions that error
// messages show, because the source will not be there later
v8.setFlagsFromString('--no-lazy');
v8.setFlagsFromString('--no-enable-lazy-source-positions');
v8.setFlagsFromString('--no-flush-bytecode');

for (const [source, output] of JSON.parse(fs.readFileSync(process.argv[2], 'utf8'))) {
  const filename = require('node:path').basename(source);
  const code = Module.wrap(fs.readFileSync(source, 'utf8').replace(/\n?\/\/# sourceMappingURL=.*\s*$/, ''));
  const cachedData = new vm.Script(code, { filename }).createCachedData();
  if (new vm.Script(' '.repeat(code.length), { filename, cachedData }).cachedDataRejected) {
    throw new Error(`${source} could not be compiled`);
  }
  fs.writeFileSync(output, cachedData);
}
