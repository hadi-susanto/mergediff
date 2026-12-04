// Modal dialogs built on <dialog>, so they look the same on every webview.

let dialogCount = 0;

/** A modal whose message is its accessible name (aria-labelledby). */
function makeDialog(message: string): HTMLDialogElement {
  const dialog = document.createElement("dialog");
  dialog.className = "md-dialog";
  const text = document.createElement("p");
  text.id = `md-dialog-${++dialogCount}`;
  text.textContent = message;
  dialog.setAttribute("aria-labelledby", text.id);
  dialog.appendChild(text);
  return dialog;
}

function makeButton(label: string, cls: string, onClick: () => void): HTMLButtonElement {
  const b = document.createElement("button");
  b.className = `btn ${cls}`;
  b.textContent = label;
  b.addEventListener("click", onClick);
  return b;
}

/** Shows an error message; onClose runs after it is dismissed. */
export function showError(message: string, onClose: () => void = () => {}): void {
  const dialog = makeDialog(message);
  const row = document.createElement("div");
  row.className = "md-dialog-buttons";
  row.appendChild(makeButton("Close", "btn-primary", () => dialog.close()));
  dialog.appendChild(row);
  dialog.addEventListener("close", () => {
    dialog.remove();
    onClose();
  });
  document.body.appendChild(dialog);
  dialog.showModal();
}

/**
 * Asks a yes/no question. Resolves true for the confirm button, false for
 * the cancel button or Escape.
 */
export function confirmDialog(message: string, confirmLabel: string, cancelLabel: string): Promise<boolean> {
  return new Promise((resolve) => {
    const dialog = makeDialog(message);
    let result = false;
    const row = document.createElement("div");
    row.className = "md-dialog-buttons";
    row.append(
      makeButton(cancelLabel, "", () => dialog.close()),
      makeButton(confirmLabel, "btn-primary", () => {
        result = true;
        dialog.close();
      }),
    );
    dialog.appendChild(row);
    dialog.addEventListener("close", () => {
      dialog.remove();
      resolve(result);
    });
    document.body.appendChild(dialog);
    dialog.showModal();
  });
}

/**
 * Asks a question with several answers, laid out left to right (the last
 * is the primary button). Resolves the chosen label, or null for Escape.
 */
/**
 * Asks about a file's unsaved edits: "Save", "Discard", or null (Cancel,
 * Esc). The question every editable window asks before letting a file go.
 */
export async function askSave(name: string): Promise<"Save" | "Discard" | null> {
  const choice = await choiceDialog(`Save changes to ${name}?`, ["Cancel", "Discard", "Save"]);
  return choice === "Save" || choice === "Discard" ? choice : null;
}

export function choiceDialog(message: string, labels: readonly string[]): Promise<string | null> {
  return new Promise((resolve) => {
    const dialog = makeDialog(message);
    let result: string | null = null;
    const row = document.createElement("div");
    row.className = "md-dialog-buttons";
    labels.forEach((label, i) =>
      row.appendChild(
        makeButton(label, i === labels.length - 1 ? "btn-primary" : "", () => {
          result = label;
          dialog.close();
        }),
      ),
    );
    dialog.appendChild(row);
    dialog.addEventListener("close", () => {
      dialog.remove();
      resolve(result);
    });
    document.body.appendChild(dialog);
    dialog.showModal();
  });
}
