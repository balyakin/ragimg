import json

from llama_index.core import Document, VectorStoreIndex


documents = []
with open("chunks.jsonl", encoding="utf-8") as f:
    for line in f:
        chunk = json.loads(line)
        documents.append(Document(text=chunk["text"], metadata=chunk["metadata"]))

index = VectorStoreIndex.from_documents(documents)
