import { CodeBlock } from "./CodeBlock";

// The exporter resolves charts. Quoted examples remain source.
export function ViewSpecChart({ text }: { text: string }) {
  return <CodeBlock lang="json" text={text} />;
}
