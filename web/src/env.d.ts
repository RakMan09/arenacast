// Minimal typing for Vite's import.meta.env (we only use BASE_URL).
interface ImportMeta {
  readonly env: {
    readonly BASE_URL: string;
  };
}
