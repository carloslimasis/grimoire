// Display names for the platform directory slugs grimoire sync writes
// (internal/reader/catalog.go's platformSlugs).
const PLATFORM_LABELS: Record<string, string> = {
  manning: "Manning",
  pragprog: "Pragprog",
  "casa-do-codigo": "Casa do Código",
  "humble-bundle": "Humble Bundle",
  leanpub: "Leanpub",
};

export function platformLabel(slug: string): string {
  return PLATFORM_LABELS[slug] ?? slug;
}
