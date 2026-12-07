import "@/test/codemirror";

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import LatexEditor, { type EditorHandle, replacement, type TextSource } from "./latex-editor";

// FR-12.3: the LaTeX editor has line numbers, LaTeX highlighting, undo and redo, find and
// replace, Ctrl/Cmd+S, read-only mode and soft wrap. These tests drive it over REST (the
// Autosaver's TextSource); the Yjs binding is covered by the collab tests.

const doc = "\\documentclass{article}\n% a comment\n\\section{Intro}\nHello $x^2$.";

function restSource(text: string) {
  const edits: string[] = [];
  const source: TextSource & { edits: string[] } = {
    text,
    edits,
    edit: (read) => edits.push(read()),
  };
  return source;
}

function setup(props: Partial<{ readOnly: boolean; wrap: boolean; label: string }> = {}) {
  const source = restSource(doc);
  const onSave = jest.fn();
  let handle: EditorHandle | null = null;
  const onReady = jest.fn((h: EditorHandle | null) => {
    handle = h;
  });
  const view = render(
    <LatexEditor
      source={{ kind: "rest", source }}
      label={props.label ?? "main.tex"}
      readOnly={props.readOnly ?? false}
      wrap={props.wrap ?? false}
      onSave={onSave}
      onReady={onReady}
    />,
  );
  const content = () => view.container.querySelector<HTMLElement>(".cm-content")!;
  const text = () =>
    Array.from(view.container.querySelectorAll(".cm-line"))
      .map((l) => l.textContent)
      .join("\n");
  return { view, source, onSave, onReady, content, text, handle: () => handle! };
}

it("shows the file with a line number for every line", () => {
  const { view, text } = setup();
  expect(text()).toBe(doc);
  const numbers = Array.from(view.container.querySelectorAll(".cm-lineNumbers .cm-gutterElement"))
    .map((g) => g.textContent)
    .filter((n) => n !== "");
  expect(numbers).toEqual(expect.arrayContaining(["1", "2", "3", "4"]));
});

it("highlights LaTeX: commands and comments are marked apart from plain text", async () => {
  const { view } = setup();
  const lines = () => Array.from(view.container.querySelectorAll(".cm-line"));
  await waitFor(() => expect(lines()[0].querySelector("span[class]")).not.toBeNull());
  const command = Array.from(lines()[0].querySelectorAll("span[class]")).find((s) => s.textContent === "\\documentclass");
  const comment = lines()[1].querySelector("span[class]");
  expect(command).toBeTruthy();
  expect(comment?.textContent).toBe("% a comment");
  expect(command!.className).not.toBe(comment!.className);
  // Plain words are not marked.
  expect(Array.from(lines()[3].querySelectorAll("span[class]")).some((s) => s.textContent === "Hello ")).toBe(false);
});

it("undoes and redoes this member's edits, telling the saver each time", () => {
  const { handle, text, source } = setup();
  act(() => handle().applyText(doc + "\nMore."));
  expect(text()).toBe(doc + "\nMore.");
  expect(source.edits.at(-1)).toBe(doc + "\nMore.");

  act(() => handle().undo());
  expect(text()).toBe(doc);
  expect(source.edits.at(-1)).toBe(doc);

  act(() => handle().redo());
  expect(text()).toBe(doc + "\nMore.");
  expect(source.edits).toHaveLength(3);
});

it("shows the server's text without saving it as an edit", () => {
  const { handle, text, source } = setup();
  act(() => handle().replaceText("from the server"));
  expect(text()).toBe("from the server");
  expect(source.edits).toHaveLength(0);
});

it("opens find and replace", () => {
  const { handle, view } = setup();
  expect(view.container.querySelector(".cm-search")).toBeNull();
  act(() => handle().openFind());
  const panel = view.container.querySelector<HTMLElement>(".cm-search");
  expect(panel).not.toBeNull();
  expect(panel!.querySelector("input[name=search]")).not.toBeNull();
  expect(panel!.querySelector("input[name=replace]")).not.toBeNull();
});

it("saves on Ctrl+S and keeps Ctrl+Enter from typing a line", () => {
  const { content, onSave, text } = setup();
  const notCancelled = fireEvent.keyDown(content(), { key: "s", code: "KeyS", keyCode: 83, ctrlKey: true });
  expect(onSave).toHaveBeenCalledTimes(1);
  expect(notCancelled).toBe(false); // the browser's save dialog never opens
  fireEvent.keyDown(content(), { key: "Enter", code: "Enter", keyCode: 13, ctrlKey: true });
  expect(text()).toBe(doc);
});

it("moves to a line, clamped to the file", () => {
  const { handle, view } = setup();
  const active = () => view.container.querySelector(".cm-activeLine")?.textContent;
  act(() => handle().goToLine(3));
  expect(active()).toBe("\\section{Intro}");
  act(() => handle().goToLine(99));
  expect(active()).toBe("Hello $x^2$.");
  act(() => handle().goToLine(0));
  expect(active()).toBe("\\documentclass{article}");
});

it("applies an assistant's fix as one undoable edit, or says why not", () => {
  const { handle, text } = setup();
  const fix = { fromLine: 3, toLine: 3, original: "\\section{Intro}", replacement: "\\section{Introduction}" };
  let result = "";
  act(() => {
    result = handle().applyFix(fix);
  });
  expect(result).toBe("applied");
  expect(text()).toContain("\\section{Introduction}");
  act(() => {
    result = handle().applyFix(fix);
  });
  expect(result).toBe("stale");
  act(() => handle().undo());
  expect(text()).toBe(doc);
});

it("is read-only for a viewer, and editable once that changes", () => {
  const source = restSource(doc);
  let handle: EditorHandle | null = null;
  const props = { source: { kind: "rest" as const, source }, label: "main.tex", wrap: false, onSave: jest.fn() };
  const { container, rerender } = render(<LatexEditor {...props} readOnly onReady={(h) => (handle = h)} />);
  const content = () => container.querySelector<HTMLElement>(".cm-content")!;
  expect(content().getAttribute("aria-readonly")).toBe("true");
  expect(content().getAttribute("contenteditable")).toBe("false");
  expect(handle!.applyFix({ fromLine: 1, toLine: 1, original: "\\documentclass{article}", replacement: "x" })).toBe("readOnly");

  rerender(<LatexEditor {...props} readOnly={false} onReady={(h) => (handle = h)} />);
  expect(content().getAttribute("aria-readonly")).toBeNull();
  expect(content().getAttribute("contenteditable")).toBe("true");
});

it("names the text box after the file and wraps long lines when asked", () => {
  const source = { kind: "rest" as const, source: restSource(doc) };
  const { rerender } = render(<LatexEditor source={source} label="main.tex" readOnly={false} wrap={false} onSave={jest.fn()} />);
  const box = screen.getByRole("textbox", { name: "main.tex" });
  expect(box.classList.contains("cm-lineWrapping")).toBe(false);
  rerender(<LatexEditor source={source} label="intro.tex" readOnly={false} wrap onSave={jest.fn()} />);
  expect(screen.getByRole("textbox", { name: "intro.tex" }).classList.contains("cm-lineWrapping")).toBe(true);
});

it("gives its handle back when it goes", () => {
  const { view, onReady } = setup();
  view.unmount();
  expect(onReady).toHaveBeenLastCalledWith(null);
});

it("replacement keeps the common start and end", () => {
  expect(replacement("hello world", "hello brave world")).toEqual({ from: 6, to: 6, insert: "brave " });
  expect(replacement("abc", "abc")).toEqual({ from: 3, to: 3, insert: "" });
  expect(replacement("aXa", "aa")).toEqual({ from: 1, to: 2, insert: "" });
});
