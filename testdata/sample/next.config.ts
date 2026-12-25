import type { NextConfig } from "next";

// No output setting here: shipcase has to turn standalone on by itself
const config: NextConfig = { serverExternalPackages: ["@libsql/client"] };
export default config;
