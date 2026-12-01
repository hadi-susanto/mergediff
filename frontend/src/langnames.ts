// Display names of the languages the editor can highlight, by the ids the
// backend detects (internal/session.DetectLanguage). DOM-free: the language
// picker and tests use it. languages.ts has a loader for every id here, and
// a Go test checks every id the backend returns is listed.

/** Language id → display name. "" is plain text. */
export const LANGUAGE_NAMES: Readonly<Record<string, string>> = {
  cpp: "C/C++",
  csharp: "C#",
  css: "CSS",
  dockerfile: "Dockerfile",
  go: "Go",
  groovy: "Groovy",
  html: "HTML",
  java: "Java",
  javascript: "JavaScript",
  json: "JSON",
  kotlin: "Kotlin",
  markdown: "Markdown",
  php: "PHP",
  python: "Python",
  ruby: "Ruby",
  rust: "Rust",
  shell: "Shell",
  sql: "SQL",
  swift: "Swift",
  toml: "TOML",
  typescript: "TypeScript",
  xml: "XML",
  yaml: "YAML",
};

export const PLAIN_TEXT = "Plain text";

/** The display name of id; unknown ids and "" are plain text. */
export function languageName(id: string): string {
  return LANGUAGE_NAMES[id] ?? PLAIN_TEXT;
}

/** The picker's options: plain text first, then the languages by name. */
export function languageOptions(): { id: string; name: string }[] {
  const langs = Object.entries(LANGUAGE_NAMES)
    .map(([id, name]) => ({ id, name }))
    .sort((a, b) => a.name.localeCompare(b.name, "en", { sensitivity: "base" }));
  return [{ id: "", name: PLAIN_TEXT }, ...langs];
}
