import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { LANGUAGE_NAMES, languageName, languageOptions, PLAIN_TEXT } from "./langnames.ts";
import { languageIds } from "./languages.ts";

describe("language names", () => {
  it("name exactly the languages the editor can load", () => {
    assert.deepEqual(Object.keys(LANGUAGE_NAMES).sort(), [...languageIds].sort());
  });

  it("list plain text first, then by name", () => {
    const names = languageOptions().map((o) => o.name);
    assert.equal(names[0], PLAIN_TEXT);
    const rest = names.slice(1);
    assert.deepEqual(
      rest,
      [...rest].sort((a, b) => a.localeCompare(b, "en", { sensitivity: "base" })),
    );
    assert.equal(languageOptions()[0].id, "");
  });

  it("call unknown ids plain text", () => {
    assert.equal(languageName("go"), "Go");
    assert.equal(languageName(""), PLAIN_TEXT);
    assert.equal(languageName("makefile"), PLAIN_TEXT);
  });
});
