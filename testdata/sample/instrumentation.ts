export async function register() {
  if (process.env.NEXT_RUNTIME === "nodejs") {
    const { db } = await import("./db");
    await db.execute("create table if not exists visits (at integer)");
    console.log("migrated");
  }
}
