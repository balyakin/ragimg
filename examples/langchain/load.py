import json

from langchain_core.documents import Document


documents = []
with open("chunks.jsonl", encoding="utf-8") as f:
    for line in f:
        chunk = json.loads(line)
        documents.append(Document(page_content=chunk["text"], metadata=chunk["metadata"]))

# Pass documents to your vector store, for example:
# vectorstore.add_documents(documents)
