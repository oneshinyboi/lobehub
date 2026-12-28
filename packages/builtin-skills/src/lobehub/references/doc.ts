const content = `# lh doc - Document Management

Manage documents (text content that can be standalone or in knowledge bases).

## Subcommands

- \`lh doc list [-L <limit>] [--file-type <type>] [--source-type <type>]\` - List documents
- \`lh doc view <id>\` - View document content
- \`lh doc create -t <title> [-b <body> | -F <filePath>] [--file-type <type>] [--kb <kbId>] [--parent <folderId>]\` - Create document
- \`lh doc batch-create <jsonFile>\` - Batch create documents from JSON file
- \`lh doc edit <id> [-t <title>] [-b <body> | -F <filePath>] [--file-type <type>]\` - Edit document
- \`lh doc delete <ids...> [--yes]\` - Delete documents
- \`lh doc parse <fileId> [--with-pages]\` - Parse uploaded file into document
- \`lh doc link-topic <docId> <topicId>\` - Associate document with topic
- \`lh doc topic-docs <topicId> [--type <type>]\` - List documents for a topic

## Docs HTML pages

A Docs HTML page is a document with \`--file-type custom/html\` whose content is one self-contained HTML file:

- Create: \`lh doc create -t "<title>" --file-type custom/html -F <file>\` — prints the document id and link
- Update: \`lh doc edit <id> -F <file>\` — replaces the HTML in place; the document id and its stored data stay

The page's own scripts can keep per-document data with \`window.storage\` (async \`get/set/delete/list(key, shared?)\`, string values up to 64 KB, \`shared\` defaults to \`false\`). It exists only where the page renders as a live Docs document in the app (Docs page, document portal, goal report) — not in a public share view — so feature-detect it. The artifacts skill documents the full API, quotas and error codes.

## Tips

- Use \`-F <filePath>\` instead of \`-b\` to read body content from a file
- \`lh doc parse\` extracts text from uploaded files (PDF, DOCX, etc.)
`;

export default content;
