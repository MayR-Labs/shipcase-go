import { revalidatePath } from "next/cache";
import Image from "next/image";
import { db } from "../db";
import { Clicker } from "./clicker";

export const dynamic = "force-dynamic";

async function visit() {
  "use server";
  await db.execute({ sql: "insert into visits values (?)", args: [Date.now()] });
  revalidatePath("/");
}

export default async function Page() {
  const { rows } = await db.execute("select count(*) as n from visits");
  return (
    <main>
      <h1>Packed sample</h1>
      <p>Visits: {String(rows[0].n)}</p>
      <form action={visit}>
        <button type="submit">Visit</button>
      </form>
      <Clicker />
      <Image src="/photo.png" alt="A square" width={64} height={64} />
    </main>
  );
}
