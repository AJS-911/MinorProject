export type MiraConfig = {
  apiUrl: string;
  siteKey: string;
  idleSeconds: number;
};

export const miraConfig: MiraConfig = {
  apiUrl: process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080",
  siteKey: process.env.NEXT_PUBLIC_MIRA_SITE_KEY ?? "pk_demo_store",
  idleSeconds: Number(process.env.NEXT_PUBLIC_MIRA_IDLE_SECONDS ?? "30"),
};

export function configureMira(changes: Partial<MiraConfig>) {
  Object.assign(miraConfig, changes);
}
