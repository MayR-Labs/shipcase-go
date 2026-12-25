'use strict';
// Runs before the app, in the packed program.

const { isMainThread } = require('node:worker_threads');

// The launcher holds the other end of stdin. When it closes, the launcher
// was asked to stop, or is gone, so the app stops too.
if (isMainThread && !process.env.SHIPCASE_CHILD) {
  process.env.SHIPCASE_CHILD = '1'; // programs the app starts have their own stdin
  const stop = () => {
    if (process.listenerCount('SIGTERM') === 0) process.exit(0);
    process.emit('SIGTERM', 'SIGTERM');
  };
  process.stdin.on('end', stop).on('close', stop).on('error', stop);
  process.stdin.resume();
  process.stdin.unref?.();
}

// Server code packed as bytecode calls this instead of having source.
const vm = require('node:vm');
let currentFlags;

globalThis.__shipcase = (module, exports, require_, filename, dirname) => {
  const v8 = require('node:v8');
  const data = require('node:fs').readFileSync(filename + 'c');
  if (!currentFlags) {
    v8.setFlagsFromString('--no-flush-bytecode'); // it can't be compiled again
    currentFlags = new vm.Script('0').createCachedData().subarray(12, 16);
  }
  // V8 only takes bytecode made with the same settings, which it compares
  // here. The ones that differ only say when to compile.
  currentFlags.copy(data, 12);
  const script = new vm.Script(' '.repeat(data.readUInt32LE(8) & 0x7fffffff), {
    filename,
    cachedData: data,
    importModuleDynamically: vm.constants.USE_MAIN_CONTEXT_DEFAULT_LOADER,
  });
  if (script.cachedDataRejected) {
    throw new Error(`${filename} was packed for another version of Node than ${process.version}`);
  }
  script.runInThisContext().call(exports, exports, require_, module, filename, dirname);
};

// Node warns once that the loader setting above is experimental, which would
// only worry the people who run the app
const warn = process.emitWarning;
process.emitWarning = function (warning, ...rest) {
  if (!String(warning).includes('USE_MAIN_CONTEXT_DEFAULT_LOADER')) warn.call(process, warning, ...rest);
};
