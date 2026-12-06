import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { HighlightStyle, StreamLanguage, bracketMatching, syntaxHighlighting } from '@codemirror/language';
import { lua } from '@codemirror/legacy-modes/mode/lua';
import { Compartment, EditorState, RangeSetBuilder } from '@codemirror/state';
import {
    Decoration,
    EditorView,
    drawSelection,
    highlightActiveLine,
    highlightActiveLineGutter,
    keymap,
    lineNumbers,
} from '@codemirror/view';
import { tags as t } from '@lezer/highlight';
import { forwardRef, useEffect, useImperativeHandle, useRef } from 'react';

export interface CodeEditorHandle {
    goTo: (line: number) => void;
}

const highlight = HighlightStyle.define([
    { tag: [t.keyword, t.controlKeyword, t.operatorKeyword], color: 'var(--accent-text)' },
    { tag: [t.comment, t.lineComment, t.blockComment], color: 'var(--mute)', fontStyle: 'italic' },
    { tag: [t.string, t.special(t.string)], color: 'var(--syn-string)' },
    { tag: [t.number, t.bool, t.null, t.atom], color: 'var(--syn-atom)' },
    { tag: [t.standard(t.variableName), t.special(t.variableName)], color: 'var(--syn-builtin)' },
]);

const theme = EditorView.theme({
    '&': { height: '100%', color: 'var(--fg)', backgroundColor: 'transparent' },
    '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'inherit', lineHeight: 'var(--text-body--line-height)' },
    '.cm-content': { padding: '0.75rem 0', caretColor: 'var(--accent)' },
    '.cm-line': { padding: '0 1rem' },
    '.cm-gutters': { backgroundColor: 'var(--bg)', color: 'var(--mute)', borderRight: '1px solid var(--line)' },
    '.cm-lineNumbers .cm-gutterElement': { padding: '0 0.75rem 0 1rem', minWidth: '3.5rem' },
    '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--soft)' },
    '.cm-cursor': { borderLeftColor: 'var(--accent)', borderLeftWidth: '2px' },
    // Same selector as CodeMirror's base theme, so this wins over its light-theme lavender.
    '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionLayer .cm-selectionBackground':
        { backgroundColor: 'color-mix(in srgb, var(--accent) 22%, transparent)' },
    '.cm-matchingBracket': { backgroundColor: 'var(--accent-soft)', outline: '1px solid var(--accent)' },
    '.cm-problemLine': { backgroundColor: 'color-mix(in srgb, var(--danger) 14%, transparent)' },
});

const problemLine = Decoration.line({ class: 'cm-problemLine' });

function problemMarks(lines: number[]) {
    return EditorView.decorations.of((view) => {
        const b = new RangeSetBuilder<Decoration>();
        const doc = view.state.doc;
        for (const n of [...new Set(lines)].filter((l) => l >= 1 && l <= doc.lines).sort((a, b) => a - b)) {
            b.add(doc.line(n).from, doc.line(n).from, problemLine);
        }
        return b.finish();
    });
}

export const CodeEditor = forwardRef<
    CodeEditorHandle,
    { value: string; onChange: (v: string) => void; onSave: () => void; problemLines: number[]; label: string }
>(function CodeEditor({ value, onChange, onSave, problemLines, label }, ref) {
    const host = useRef<HTMLDivElement>(null);
    const view = useRef<EditorView | null>(null);
    const marks = useRef(new Compartment());
    const handlers = useRef({ onChange, onSave });
    handlers.current = { onChange, onSave };

    useEffect(() => {
        const v = new EditorView({
            parent: host.current!,
            state: EditorState.create({
                doc: value,
                extensions: [
                    lineNumbers(),
                    highlightActiveLine(),
                    highlightActiveLineGutter(),
                    drawSelection(),
                    history(),
                    bracketMatching(),
                    StreamLanguage.define(lua),
                    syntaxHighlighting(highlight),
                    keymap.of([
                        { key: 'Mod-s', preventDefault: true, run: () => (handlers.current.onSave(), true) },
                        indentWithTab,
                        ...defaultKeymap,
                        ...historyKeymap,
                    ]),
                    EditorState.tabSize.of(2),
                    EditorView.contentAttributes.of({ 'aria-label': label, spellcheck: 'false' }),
                    EditorView.updateListener.of(
                        (u) => u.docChanged && handlers.current.onChange(u.state.doc.toString()),
                    ),
                    marks.current.of(problemMarks(problemLines)),
                    theme,
                ],
            }),
        });
        view.current = v;
        return () => v.destroy();
    }, []);

    useEffect(() => {
        const v = view.current;
        if (v && v.state.doc.toString() !== value) {
            v.dispatch({ changes: { from: 0, to: v.state.doc.length, insert: value } });
        }
    }, [value]);

    useEffect(() => {
        view.current?.dispatch({ effects: marks.current.reconfigure(problemMarks(problemLines)) });
    }, [problemLines]);

    useImperativeHandle(ref, () => ({
        goTo: (n) => {
            const v = view.current;
            if (!v || n < 1 || n > v.state.doc.lines) return;
            const line = v.state.doc.line(n);
            v.dispatch({
                selection: { anchor: line.from, head: line.to },
                effects: EditorView.scrollIntoView(line.from, { y: 'center' }),
            });
            v.focus();
        },
    }));

    return <div ref={host} className="h-full min-h-0" />;
});
