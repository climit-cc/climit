# Lossless textarea

This package configures the Bubbles textarea for lossless text editing.
The editor implementation lives in the yaml/bubbles fork, based on v2.2.2.
The wrapper enables byte-preserving input, unlimited document size, and
two-column tab arrows, and adapts navigation names used by the TUI.

The fork keeps input sanitization enabled by default.
Its opt-in input preservation, safe display, cursor positioning, and scrolling
APIs are intended for upstream submission.
Byte preservation, selection, grapheme handling, wrapping, and cursor tests live
in the fork's textarea package.
The tests here verify that the wrapper enables lossless input and paste.

The wrapper requires the fork directly as `github.com/yaml/bubbles/v2`.
