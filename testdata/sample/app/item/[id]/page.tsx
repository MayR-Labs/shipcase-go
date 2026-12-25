export function generateStaticParams() {
  return [{ id: "one" }];
}

export default async function Item({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { shout } = await import("../../../shout");
  return <h1>{shout(id)}</h1>;
}
