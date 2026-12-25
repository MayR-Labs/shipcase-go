import { appendFileSync, readFileSync } from "node:fs";

// Writes in a folder that has to outlive an update
export default defineEventHandler(() => {
  appendFileSync("data/visits", "x");
  return { setting: process.env.SAMPLE_SETTING, visits: readFileSync("data/visits", "utf8").length };
});
