import { shout } from "../../../shout";

class Greeter {
  #name: string;
  constructor(name: string) {
    this.#name = name;
  }
  async *words() {
    yield "hello";
    yield shout(this.#name);
  }
}

export async function GET(request: Request) {
  const name = new URL(request.url).searchParams.get("name") ?? "world";
  const words: string[] = [];
  for await (const word of new Greeter(name).words()) words.push(word);
  return Response.json({ words, node: process.version, setting: process.env.SAMPLE_SETTING ?? null });
}
