# Shell preview

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

How an agent (Claude, ChatGPT, or anything that can run a command or speak MCP) sees a NEXIQ OS screen
without a TV: it describes a **scene**, and `nexiq-preview` answers with a PNG and a **layer tree**.

| File | What |
|---|---|
| [`schemas/scene.schema.json`](schemas/scene.schema.json) | The scene: screen id, a fixture or an inline state, focus, time, size, board, reduced motion |
| [`schemas/tree.schema.json`](schemas/tree.schema.json) | What is on screen: each layer's id, bounds, opacity, fill, text, focus, and whether it still moves |
| [`fixtures/`](fixtures) | Examples of both, validated by the shell's tests |

`nexiq-preview serve` and `nexiq-preview mcp` offer the same over HTTP sessions and as MCP tools, and a
development screen answers the same calls about itself (`shell/PREVIEW.md`).

Rendering is deterministic: the same scene gives the same bytes on the same machine. The shell's own
guide to previewing is [`shell/PREVIEW.md`](../../shell/PREVIEW.md).

Changes are additive, like the rest of `protocol/`: new optional fields, never a changed meaning.
