import { build } from "esbuild";

await build({
  entryPoints: ["src/lib/mira/embed.ts"],
  bundle: true,
  minify: true,
  format: "iife",
  target: "es2020",
  outfile: "public/mira.js",
  define: {
    "process.env.NEXT_PUBLIC_API_URL": JSON.stringify(process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080"),
    "process.env.NEXT_PUBLIC_MIRA_SITE_KEY": JSON.stringify(""),
    "process.env.NEXT_PUBLIC_MIRA_IDLE_SECONDS": JSON.stringify(process.env.NEXT_PUBLIC_MIRA_IDLE_SECONDS ?? "30"),
  },
});
