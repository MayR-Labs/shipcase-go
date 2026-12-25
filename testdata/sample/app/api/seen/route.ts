// What the page was last opened with, so that a script can tell that a
// window really showed it
let browser = "";

export async function POST(request: Request) {
  browser = request.headers.get("user-agent") ?? "";
  return new Response(null, { status: 204 });
}

export async function GET() {
  return Response.json({ browser });
}
